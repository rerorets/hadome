// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package gate_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rerorets/hadome/internal/adapter"
	"github.com/rerorets/hadome/internal/config"
	"github.com/rerorets/hadome/internal/engine"
	"github.com/rerorets/hadome/internal/gate"
)

// inspectWith lists head, trusting the gates of the configuration in trusted.
func inspectWith(t *testing.T, workdir string, trusted, head fs.FS) engine.Listing {
	t.Helper()
	tc, err := config.Load(trusted, workdir)
	if err != nil {
		t.Fatal(err)
	}
	var diag bytes.Buffer
	var closers []func() error
	e := &engine.Engine{Analyzer: adapter.New(), ConfigRules: func(c config.Config) ([]engine.Rule, error) {
		rules, closer, err := gate.Rules(c, workdir, &diag)
		if closer != nil {
			closers = append(closers, closer.Close)
		}
		return rules, err
	}}
	l, err := e.Inspect(engine.Version{Label: "head", FS: head}, tc)
	for _, c := range closers {
		if cerr := c(); cerr != nil {
			t.Errorf("removing the copies: %v", cerr)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// viewpoint: behaviour
// target: gate.Rules through engine.Engine.Inspect
// A gate the trusted configuration declares with the same command runs, after its self-test, and
// its findings are listed with the built-in rules' findings.
func TestInspectRunsTheGatesTheWorkingTreeDeclares(t *testing.T) {
	dir := script(t, "log", logGate)
	head := tree(logGateYML, "log/a.sql", "UPDATE rows", "log/b.sql", "INSERT")
	l := inspectWith(t, dir, head, head)
	if len(l.Findings) != 1 || l.Findings[0].Rule != "acme/log-append-only" || l.Findings[0].File != "log/a.sql" {
		t.Fatalf("want the gate's finding in log/a.sql listed, got %+v", l.Findings)
	}
	if len(l.SkippedGates) != 0 {
		t.Errorf("a trusted gate is not skipped, got %v", l.SkippedGates)
	}
}

// viewpoint: state integrity
// target: gate.Rules through engine.Engine.Inspect
// Engine invariant 9: a gate the listed version adds, or whose command it changes, does not run,
// not even for its self-test; it is named instead, and a marker naming it is not reported as unused.
func TestInspectDoesNotRunAGateTheWorkingTreeDoesNotDeclare(t *testing.T) {
	const evil = "  - id: evil/x\n    kind: finding\n    run: [gates/evil]\n"
	marked := []string{"a.go", "package a\n\n// gate:allow evil/x reason: the gate does not apply here\nfunc A() {}\n"}
	cases := map[string]fs.FS{
		"not declared":    tree("  []\n"),
		"command changed": tree("  - id: evil/x\n    kind: finding\n    run: [gates/other]\n"),
	}
	for name, trusted := range cases {
		t.Run(name, func(t *testing.T) {
			rec := t.TempDir()
			dir := script(t, "evil", recorder(rec))
			l := inspectWith(t, dir, trusted, tree(evil, marked...))
			if got := ran(t, rec); len(got) != 0 {
				t.Fatalf("the gate's command must not run, but it left %v", got)
			}
			if !slices.Equal(l.SkippedGates, []string{"evil/x"}) {
				t.Errorf("want evil/x named as not run, got %v", l.SkippedGates)
			}
			for _, f := range l.Findings {
				if strings.HasPrefix(f.Rule, "engine/marker") {
					t.Errorf("a marker naming a gate not run is left alone, got %+v", f)
				}
			}
		})
	}
}

// viewpoint: behaviour
// target: gate.Rules through engine.Engine.Inspect
// A trusted gate that returns items is named with the gates not listed, not with the rules: its
// items are not findings. The gates not listed are named in the order of their IDs.
func TestInspectNamesTheGatesItDoesNotList(t *testing.T) {
	rec := t.TempDir()
	dir := script(t, "coverage", coverageGate)
	if err := os.WriteFile(filepath.Join(dir, "gates", "evil"), []byte(recorder(rec)), 0o755); err != nil {
		t.Fatal(err)
	}
	const coverage = "  - id: acme/coverage\n    kind: measure\n    run: [gates/coverage]\n"
	const untrusted = "  - id: zz/late\n    kind: finding\n    run: [gates/evil]\n  - id: aa/early\n    kind: finding\n    run: [gates/evil]\n"
	l := inspectWith(t, dir, tree(coverage), tree(coverage+untrusted, "a.sql", "SELECT 1"))
	if want := []string{"aa/early", "acme/coverage", "zz/late"}; !slices.Equal(l.SkippedGates, want) {
		t.Errorf("want the gates not listed named as %v, got %v", want, l.SkippedGates)
	}
	if slices.Contains(l.SkippedRules, "acme/coverage") {
		t.Errorf("a gate is not named as a rule, got %v", l.SkippedRules)
	}
}
