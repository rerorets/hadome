// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/rerorets/hadome/internal/config"
	"github.com/rerorets/hadome/internal/engine"
	"github.com/rerorets/hadome/internal/source"
)

// inspect lists the findings in one version: the working tree, a revision or a directory. It
// decides nothing, so findings never change its exit code.
func inspect(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("inspect", flag.ContinueOnError)
	fl.SetOutput(stderr)
	rev := fl.String("rev", "", "git revision to list (default: the working tree)")
	dir := fl.String("dir", "", "directory to list instead of git")
	format := fl.String("format", "text", "output format: text or json")
	lang := fl.String("lang", "", "language of the findings' wording and the summary: en or ja (default: messages in .hadome.yml, else en)")
	if err := fl.Parse(args); err != nil || (*lang != "" && !validLang(*lang, stderr)) {
		return engine.ExitConfig
	}
	if *rev != "" && *dir != "" {
		fmt.Fprintln(stderr, "hadome: list either a revision (--rev) or a directory (--dir), not both")
		return engine.ExitConfig
	}
	if *dir == "" && !atRoot(stderr) {
		return engine.ExitConfig
	}
	v, err := inspected(*rev, *dir)
	if err != nil {
		fmt.Fprintln(stderr, "hadome: could not read the version to list:", err)
		return engine.ExitConfig
	}
	// The working tree's configuration decides which gates may run, as for hadome self-test: the
	// configuration checked out here is the one the person running hadome trusts.
	trusted, err := config.Load(source.Tree("."), ".")
	if err != nil {
		fmt.Fprintln(stderr, "hadome: configuration of the working tree:", err)
		return engine.ExitConfig
	}
	e, closeGates := newEngineWithGates(stderr)
	defer closeGates()
	l, err := e.Inspect(v, trusted)
	if err != nil {
		fmt.Fprintln(stderr, "hadome: the findings could not be listed:", err)
		return engine.ExitConfig
	}
	language := pickLang(*lang, l.Messages)
	if *format == "json" {
		if err := engine.WriteInspectJSON(stdout, l, language); err != nil {
			return engine.ExitConfig
		}
	} else {
		engine.WriteInspectText(stdout, l, language)
	}
	return engine.ExitOK
}

// inspected reads the version to list: the directory dir, the revision rev, or the working tree.
func inspected(rev, dir string) (engine.Version, error) {
	if dir != "" {
		v, err := source.Dirs{HeadDir: dir}.Head()
		v.Label = dir
		return v, err
	}
	return source.Git{Root: ".", HeadRev: rev}.Head()
}
