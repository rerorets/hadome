// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package engine_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rerorets/hadome/internal/adapter"
	"github.com/rerorets/hadome/internal/config"
	"github.com/rerorets/hadome/internal/engine"
	"github.com/rerorets/hadome/internal/rules/code"
	"github.com/rerorets/hadome/internal/rules/tests"
)

// changed stands for a rule that finds a change: whenever it is called, it reports one.
type changed struct{}

func (changed) ID() string           { return "zz/changed" }
func (changed) Cases() []engine.Case { return nil }
func (changed) ChangeOnly()          {}
func (changed) FindAgainst(base, head engine.Input) ([]engine.Finding, error) {
	return []engine.Finding{{Rule: "zz/changed", File: "go.mod", Line: 1, Anchor: "x"}}, nil
}

func inspect(t *testing.T, v engine.Version, rules ...engine.Rule) engine.Listing {
	t.Helper()
	e := &engine.Engine{Analyzer: adapter.New(), Rules: rules}
	l, err := e.Inspect(v, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func rulesOf(fs []engine.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rule+" "+f.File)
	}
	return out
}

// viewpoint: behaviour
// target: engine.Engine.Inspect
// Inspect lists what one version holds: a finding rule's findings, and every finding of a rule that
// compares with base, since an empty base leaves nothing out. A rule that finds a change and a
// measure rule are not run, and are named instead, with the engine's own checks of a change.
func TestInspectListsWhatOneVersionHolds(t *testing.T) {
	var heads []string
	v := engine.Version{Label: "head", FS: module("\t_ = time.Now()\n")}
	l := inspect(t, v, append(tests.All(), newFiles{&heads}, changed{})...)
	got := rulesOf(l.Findings)
	for _, want := range []string{"tests/no-clock store/store_test.go", "zz/new-file go.mod", "zz/new-file store/store.go", "zz/new-file store/store_test.go"} {
		if !slices.Contains(got, want) {
			t.Errorf("want %q listed, got %v", want, got)
		}
	}
	for _, f := range l.Findings {
		if f.Rule == "zz/changed" {
			t.Errorf("a rule that finds a change must not be run, got %+v", f)
		}
	}
	want := []string{"config/gate-not-run", "config/loosened", "tests/purity-lost", "tests/scope-shrunk", "zz/changed"}
	if !slices.Equal(l.SkippedRules, want) {
		t.Errorf("want the rules not listed named as %v, got %v", want, l.SkippedRules)
	}
}

// viewpoint: behaviour
// target: engine.Engine.Inspect
// The copies a version holds are listed though they were already on base: code/duplicate is run
// against an empty base. code/diverged-copy, which finds one copy changing, is named instead.
func TestInspectListsTheCopiesAVersionHolds(t *testing.T) {
	body := "{\n\ttotal := 0\n\tfor _, r := range rows {\n\t\tif r > 0 {\n\t\t\ttotal += r * 2\n\t\t}\n\t}\n\treturn total\n}\n"
	v := engine.Version{Label: "head", FS: fstest.MapFS{
		"go.mod":      {Data: []byte("module example.com/app\n")},
		".hadome.yml": {Data: []byte("schema: 1\nrules:\n  code:\n    duplicate:\n      min-tokens: 10\n")},
		"a/sum.go":    {Data: []byte("package a\n\nfunc Sum(rows []int) int " + body)},
		"b/total.go":  {Data: []byte("package b\n\nfunc Total(rows []int) int " + body)},
	}}
	l := inspect(t, v, code.All()...)
	if got := rulesOf(l.Findings); !slices.Contains(got, "code/duplicate a/sum.go") {
		t.Errorf("want the two copies listed, got %v", got)
	}
	if !slices.Contains(l.SkippedRules, "code/diverged-copy") {
		t.Errorf("want code/diverged-copy named as not listed, got %v", l.SkippedRules)
	}
}

// viewpoint: behaviour
// target: engine.Engine.Inspect
// A reasoned exception keeps its finding out of the list and is listed itself; a marker naming a
// rule that is not listed suppresses nothing in one version, and is not reported as unused.
func TestInspectListsExceptionsApart(t *testing.T) {
	v := engine.Version{Label: "head", FS: module("\t// gate:allow tests/no-clock reason: measures wall time on purpose\n\t_ = time.Now()\n" +
		"\t// gate:allow tests/scope-shrunk reason: the old helper is gone\n")}
	l := inspect(t, v, tests.All()...)
	if len(l.Findings) != 0 {
		t.Errorf("want no findings, got %v", rulesOf(l.Findings))
	}
	if len(l.Exceptions) != 1 || l.Exceptions[0].Rule != "tests/no-clock" || l.Exceptions[0].Reason != "measures wall time on purpose" {
		t.Errorf("want the no-clock exception listed with its reason, got %+v", l.Exceptions)
	}
}

// viewpoint: state integrity
// target: engine.Engine.Inspect
// Engine invariant 2: the listing is in the same order whatever order the rules run in: findings by
// rule, file and line, exceptions by file and line.
func TestInspectListsInAFixedOrder(t *testing.T) {
	var heads []string
	v := engine.Version{Label: "head", FS: fstest.MapFS{
		"go.mod": {Data: []byte("module example.com/app\n")},
		"a.go":   {Data: []byte("// gate:allow zz/new-file reason: another go helper\npackage a\n")},
		"b.go":   {Data: []byte("// gate:allow zz/new-file reason: go helper\npackage b\n")},
		"c/c_test.go": {Data: []byte("package c\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\n" +
			"func TestC(t *testing.T) {\n\tif time.Now().IsZero() {\n\t\tt.Fatal(\"zero\")\n\t}\n}\n")},
	}}
	l := inspect(t, v, append([]engine.Rule{newFiles{&heads}}, tests.All()...)...)
	got := rulesOf(l.Findings)
	want := slices.Clone(got)
	slices.Sort(want)
	if !slices.Equal(got, want) || len(got) < 2 || !strings.HasPrefix(got[0], "tests/") {
		t.Errorf("want the findings sorted by rule, got %v", got)
	}
	if len(l.Exceptions) != 2 || l.Exceptions[0].File != "a.go" || l.Exceptions[1].File != "b.go" {
		t.Errorf("want the exceptions sorted by file, got %+v", l.Exceptions)
	}
}

// viewpoint: boundaries and errors
// target: engine.Engine.Inspect
// A file too large to read is listed for a person's review: no rule saw it.
func TestInspectListsFilesTooLargeToRead(t *testing.T) {
	v := engine.Version{Label: "head", FS: fstest.MapFS{"go.mod": {Data: []byte("module example.com/app\n")}}, TooLarge: []string{"data/dump.bin"}}
	l := inspect(t, v, tests.All()...)
	if len(l.Findings) != 1 || l.Findings[0].Rule != engine.TooLargeID || l.Findings[0].File != "data/dump.bin" || !l.Findings[0].Review {
		t.Fatalf("want data/dump.bin listed for review, got %+v", l.Findings)
	}
}

// viewpoint: external contract
// target: engine.WriteInspectJSON, engine.WriteInspectText
// The JSON carries every list, empty ones included, and the count per rule; the text ends with the
// same counts.
func TestInspectOutput(t *testing.T) {
	l := engine.Listing{
		Findings: []engine.Finding{
			{Rule: "size/params", File: "a.go", Line: 3, Message: engine.T("too many")},
			{Rule: "tests/no-clock", File: "a_test.go", Line: 5, Message: engine.T("clock")},
			{Rule: "tests/no-clock", File: "b_test.go", Line: 7, Message: engine.T("clock"), Review: true},
		},
		Exceptions:   []engine.Marker{{Rule: "size/params", Reason: "the interface fixes them", File: "b.go", Line: 2}},
		SkippedRules: []string{"code/diverged-copy"},
		SkippedGates: []string{"acme/coverage"},
	}
	var buf bytes.Buffer
	if err := engine.WriteInspectJSON(&buf, l, "en"); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"schema", "findings", "exceptions", "skipped_rules", "skipped_gates", "counts"} {
		if _, ok := got[key]; !ok {
			t.Errorf("want %q in the JSON, got %s", key, buf.String())
		}
	}
	if !strings.Contains(buf.String(), `"counts": [
    {
      "rule": "size/params",
      "count": 1
    },
    {
      "rule": "tests/no-clock",
      "count": 2
    }
  ]`) {
		t.Errorf("want counts per rule, got %s", buf.String())
	}
	for _, want := range []string{`"reason": "the interface fixes them"`, `"skipped_rules": [
    "code/diverged-copy"
  ]`, `"skipped_gates": [
    "acme/coverage"
  ]`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("want %s in the JSON, got %s", want, buf.String())
		}
	}
	if !strings.Contains(buf.String(), `"review": true`) {
		t.Errorf("a finding for review is marked, got %s", buf.String())
	}
	buf.Reset()
	engine.WriteInspectText(&buf, l, "en")
	if !strings.HasSuffix(buf.String(), "3 finding(s): size/params 1, tests/no-clock 2.\n") {
		t.Errorf("want the counts as the last line, got %q", buf.String())
	}
	text := buf.String()
	for _, want := range []string{
		"• size/params", "• tests/no-clock", "? tests/no-clock", // a finding for review is marked ?
		"Exceptions that suppress a finding:\n  size/params",
		"one version has none: code/diverged-copy\n",
		"return items rather than findings: acme/coverage\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("want %q in the text, got %q", want, text)
		}
	}
	buf.Reset()
	engine.WriteInspectText(&buf, engine.Listing{}, "en")
	if buf.String() != "No findings.\n" {
		t.Errorf("an empty listing is one line, got %q", buf.String())
	}
}

// viewpoint: behaviour
// target: engine.Engine.Check
// Check keeps the findings that match base in Existing: the ones Untouched counts. A finding the
// change adds is a regression and not existing; the exit code does not depend on Existing.
func TestCheckKeepsTheExistingFindings(t *testing.T) {
	base := module("\t_ = time.Now()\n")
	head := module("\n\n\t_ = time.Now()\n\t_ = time.Since(time.Time{})\n")
	r := check(t, treeSource{base: base, head: head})
	if len(r.Existing) != r.Untouched || len(r.Existing) != 1 {
		t.Fatalf("want one existing finding, counted by Untouched; got %d existing, %d untouched", len(r.Existing), r.Untouched)
	}
	if f := r.Existing[0]; f.Rule != "tests/no-clock" || f.Line != 16 {
		t.Errorf("want the existing finding where head has it now (line 16, two lines below base), got %+v", f)
	}
	if r.ExitCode() != engine.ExitRegression || len(r.Regressions) != 1 {
		t.Errorf("the new call is a regression; got exit %d, %+v", r.ExitCode(), r.Regressions)
	}
}

// viewpoint: external contract
// target: engine.WriteJSON, engine.WriteText
// Without Existing the output is as before: no "existing" key and no section. With it, both appear,
// and the exit code in the JSON stays the same.
func TestExistingFindingsAreWrittenOnlyWhenAsked(t *testing.T) {
	r := check(t, treeSource{base: module("\t_ = time.Now()\n"), head: module("\t_ = time.Now()\n")})
	shown, hidden := r, r
	hidden.Existing = nil
	var with, without bytes.Buffer
	if err := engine.WriteJSON(&with, shown, "en"); err != nil {
		t.Fatal(err)
	}
	if err := engine.WriteJSON(&without, hidden, "en"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(without.String(), `"existing"`) {
		t.Errorf("without Existing there is no existing key, got %s", without.String())
	}
	if !strings.Contains(with.String(), `"existing": [`) || !strings.Contains(with.String(), `"rule": "tests/no-clock"`) {
		t.Errorf("with Existing the findings are written, got %s", with.String())
	}
	if !strings.Contains(with.String(), `"exit_code": 0`) {
		t.Errorf("existing findings do not change the exit code, got %s", with.String())
	}
	with.Reset()
	without.Reset()
	engine.WriteText(&with, shown, "en")
	engine.WriteText(&without, hidden, "en")
	if strings.Contains(without.String(), "Existing findings") {
		t.Errorf("without Existing there is no section, got %q", without.String())
	}
	if !strings.Contains(with.String(), "Existing findings, already on base (not blocking):\n  tests/no-clock") {
		t.Errorf("with Existing the section lists them, got %q", with.String())
	}
}
