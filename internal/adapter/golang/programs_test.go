// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package golang

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rerorets/hadome/internal/adapter/reuse"
	"github.com/rerorets/hadome/internal/config"
)

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "How each language is read": go run or go build of a package of the repository, written
// as a string, calls that program's main: a directory relative to the test's package, a file, or an
// import path, after any flags. When the package is not written as a string or names no package
// main, the call is one hadome cannot identify. Any other program, such as git, or another go
// command, such as go vet, calls nothing.
func TestGoRunOfTheRepositorysProgramCallsItsMain(t *testing.T) {
	got := callsByTest(t, fstest.MapFS{
		"go.mod":            {Data: []byte("module example.com/app\n")},
		"cmd/tool/main.go":  {Data: []byte("package main\n\nfunc main() {}\n")},
		"cmd/other/main.go": {Data: []byte("package main\n\nfunc main() {}\n")},
		"store/store.go":    {Data: []byte("package store\n\n// Append adds one.\nfunc Append(x int) int { return x + 1 }\n")},
		"cmd/tool/main_test.go": {Data: []byte(`package main_test

import (
	"context"
	"os/exec"
	"testing"
)

func TestHere(t *testing.T) { _ = exec.Command("go", "run", ".") }

func TestSibling(t *testing.T) {
	_ = exec.CommandContext(context.Background(), "go", "build", "-o", "bin", "-race", "../other")
}

func TestImportPath(t *testing.T) { _ = exec.Command("go", "run", "example.com/app/cmd/other", "-v") }

func TestFile(t *testing.T) { _ = exec.Command("go", "run", "main.go") }

func TestComputed(t *testing.T) {
	dir := "."
	_ = exec.Command("go", "run", dir)
}

func TestNotMain(t *testing.T) { _ = exec.Command("go", "run", "../../store") }

func TestOtherProgram(t *testing.T) { _ = exec.Command("git", "status") }

func TestOtherGoCommand(t *testing.T) { _ = exec.Command("go", "vet", ".") }
`)},
	})
	expect(t, got, `TestComputed calls=[] unresolved=1
TestFile calls=[example.com/app/cmd/tool.main×1] unresolved=0
TestHere calls=[example.com/app/cmd/tool.main×1] unresolved=0
TestImportPath calls=[example.com/app/cmd/other.main×1] unresolved=0
TestNotMain calls=[] unresolved=1
TestOtherGoCommand calls=[] unresolved=0
TestOtherProgram calls=[] unresolved=0
TestSibling calls=[example.com/app/cmd/other.main×1] unresolved=0`)
}

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "How each language is read": a test that runs playwright-go or chromedp drives
// the application from outside. A function of the same name of another package does not.
func TestGoBrowserDriversDriveTheApplication(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":     {Data: []byte("module example.com/app\n")},
		"web/web.go": {Data: []byte("package web\n\n// Run runs.\nfunc Run() {}\n")},
		"web/web_test.go": {Data: []byte(`package web_test

import (
	"context"
	"testing"

	"example.com/app/web"
	"github.com/chromedp/chromedp"
	"github.com/playwright-community/playwright-go"
)

func TestChromedp(t *testing.T) { _ = chromedp.Run(context.Background()) }

func TestPlaywright(t *testing.T) { _, _ = playwright.Run() }

func TestOwnRun(t *testing.T) { web.Run() }
`)},
	}
	a, err := Adapter{}.Analyze(reuse.Lone(tree), config.Analysis{}, []string{"web/web.go", "web/web_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ts := range a.Tests {
		got = append(got, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
	}
	sort.Strings(got)
	expect(t, strings.Join(got, "\n"), "TestChromedp drives=true\nTestOwnRun drives=false\nTestPlaywright drives=true")
}

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "Programs in a child process": a call that starts go run of a package of the repository
// and is also a hazard the configuration names counts as both: the hazard, and the call of that
// program's main.
func TestGoConfiguredHazardThatRunsAProgramCountsBoth(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":           {Data: []byte("module example.com/app\n")},
		"cmd/tool/main.go": {Data: []byte("package main\n\nfunc main() {}\n")},
		"cmd/tool/main_test.go": {Data: []byte(`package main_test

import (
	"os/exec"
	"testing"
)

func TestRun(t *testing.T) { _ = exec.Command("go", "run", ".") }
`)},
	}
	c := config.Analysis{Hazards: map[string][]string{"sleep": {"os/exec.Command"}}}
	a, err := Adapter{}.Analyze(reuse.Lone(tree), c, []string{"cmd/tool/main.go", "cmd/tool/main_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ts := range a.Tests {
		var calls, hazards []string
		for _, call := range ts.Calls {
			calls = append(calls, fmt.Sprintf("%s×%d", call.Target, call.Times))
		}
		for _, h := range ts.Hazards {
			hazards = append(hazards, string(h.Category))
		}
		got = append(got, fmt.Sprintf("%s calls=%v hazards=%v", ts.Name, calls, hazards))
	}
	expect(t, strings.Join(got, "\n"), "TestRun calls=[example.com/app/cmd/tool.main×1] hazards=[sleep]")
}
