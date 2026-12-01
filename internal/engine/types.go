// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

// Package engine compares two versions of a repository rule by rule and keeps only what got worse.
// It knows no language and no rule's logic: adapters provide facts, rules turn facts into findings
// or guarded items, and the engine matches them across versions.
//
// Design: docs/design/engine.md
package engine

import (
	"io/fs"
	"strings"

	"github.com/rerorets/hadome/internal/config"
	"github.com/rerorets/hadome/internal/facts"
)

// Version is one read-only version of a repository.
type Version struct {
	Label string
	FS    fs.FS
	// Root is the version's directory on disk, when it has one. Empty for versions read from history.
	Root string
	// TooLarge lists the files left out of FS because they are larger than hadome reads.
	TooLarge []string
}

// Source provides the two versions to compare.
type Source interface {
	Base() (Version, error)
	Head() (Version, error)
	// Renames maps a path in base to its path in head, for files that were renamed.
	Renames() (map[string]string, error)
}

// Analyzer turns a version into facts. In practice it is the set of language adapters. The
// configuration carries entries added to the adapters' tables.
type Analyzer interface {
	Analyze(v Version, c config.Config) (*facts.Analysis, error)
}

// PairAnalyzer is an analyzer that reads both versions in one call, so that it can use in head
// what it computed for base whenever head's input is the same. The facts are those Analyze would
// give each version. Its errors name the version they come from.
type PairAnalyzer interface {
	Analyzer
	AnalyzePair(base Version, baseCfg config.Config, head Version, headCfg config.Config) (*facts.Analysis, *facts.Analysis, error)
}

// Reuser is an analyzer that reuses results between versions, and can give the analyzer that
// never does, which must give the same facts. The self-test runs every case with both.
type Reuser interface {
	WithoutReuse() Analyzer
}

// Input is what a rule sees of one version: the adapters' facts and that version's configuration.
type Input struct {
	Facts  *facts.Analysis
	Config config.Config
	// Version is the version itself, for rules that need its files rather than facts about them.
	Version Version
}

// Rule is anything the engine can run. Every rule is either a FindingRule or a MeasureRule.
type Rule interface {
	ID() string
	// Cases are the rule's self-test cases. hadome self-test fails a rule without cases, unless the
	// rule is a SelfTester.
	Cases() []Case
}

// SelfTester is a rule that tests itself instead of providing cases, such as a product-specific
// gate, whose cases live with its command.
type SelfTester interface {
	SelfTest() error
}

// About is what a rule says about itself when a person or an agent asks (hadome explain <rule>).
// Findings carry the same Why and Fix wherever they do not depend on what was found.
type About struct {
	Finds Text     // what the rule reports
	Why   Text     // why that matters
	Fix   Text     // the usual way to resolve it
	Keys  []string // configuration keys that tune the rule
	// Review is true when what the rule reports asks for a person's review (exit code 3) instead
	// of failing the check.
	Review bool
}

// Describer is a rule that explains itself. Every built-in rule is one.
type Describer interface {
	About() About
}

// FindingRule finds violations in one version. A finding in head with no match in base is a regression.
// An error means the rule could not run, and a check that could not run never passes.
type FindingRule interface {
	Rule
	Find(in Input) ([]Finding, error)
}

// BaseFindingRule finds violations in head that depend on base as well, such as an import of a pair
// base does not have. The engine calls nothing on base, so each finding it returns is a regression
// unless a marker suppresses it; leaving out what base already had is the rule's job.
type BaseFindingRule interface {
	Rule
	FindAgainst(base, head Input) ([]Finding, error)
}

// MeasureRule reports what is guarded in one version. An item in base missing from head is a
// regression unless RemovedLegitimately says otherwise.
type MeasureRule interface {
	Rule
	Measure(in Input) ([]Item, error)
	RemovedLegitimately(it Item, head Input) (bool, error)
}

// LossExplainer is a MeasureRule that says what head shows about an item it lost, such as what made
// a unit stop being pure. Lost returns the item as the finding should report it: the base item with
// its File, Line and Detail taken from head. Without it, the finding reports the base item as it is.
type LossExplainer interface {
	MeasureRule
	Lost(it Item, head Input) Item
}

// Finding is one violation. Anchor must survive unrelated edits; it never contains a line number.
// Its wording is never part of how it is matched across versions, so the language changes nothing
// but what is written out. WriteJSON writes it with its wording as plain strings.
type Finding struct {
	Rule    string
	File    string
	Line    int
	Anchor  string
	Message Text
	Why     Text
	Fix     Text
	// Review marks findings that need a person's review instead of failing the check (exit code 3).
	Review bool
	// Value is what the rule measured, for findings about an amount (lines, parameters). A finding
	// that matches base but has a larger Value is a regression: the violation got worse.
	Value int
	// Whole marks a finding about a whole file: only an exception marker at the top of the file
	// covers it, wherever its Line points.
	Whole bool
}

// Item is one guarded thing reported by a measure rule.
type Item struct {
	Rule   string
	Key    string
	File   string
	Line   int
	Detail Text
	Why    Text
	Fix    Text
	// Review marks items whose disappearance needs a person's review instead of failing the check.
	Review bool
}

// Marker is one valid exception written in a comment.
type Marker struct {
	Rule   string `json:"rule"`
	Reason string `json:"reason"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	// Top is true when the marker is at the top of its file, where it covers whole-file findings.
	Top bool `json:"-"`
}

// Case is one self-test case: two small trees and the rule IDs expected to regress or need review.
type Case struct {
	Name       string
	Base       fs.FS
	Head       fs.FS
	WantFail   []string
	WantReview []string
}

// Candidate is a place that usually carries an invariant nobody has configured. It is information
// only and never changes the exit code.
type Candidate struct {
	Type    string   `json:"type"`
	Targets []string `json:"targets"`
	File    string   `json:"file"`
	Line    int      `json:"line"`
	Why     string   `json:"why"`
}

// Unfollowed is a unit where calls hadome cannot follow grew: the sums in base and head.
type Unfollowed struct {
	Unit string `json:"unit"`
	Base int    `json:"base"`
	Head int    `json:"head"`
}

// Key identifies the candidate across versions.
func (c Candidate) Key() string { return c.Type + " " + strings.Join(c.Targets, ",") }

// Report is the result of a check. All slices are sorted. WriteJSON and WriteText write it out.
type Report struct {
	Regressions   []Finding
	Reviews       []Finding
	NewExceptions []Marker
	// Candidates are the invariant candidates this change adds.
	Candidates []Candidate
	// Unfollowed lists the units of the call diagram where calls hadome cannot follow grew. It is
	// information only and never changes the exit code.
	Unfollowed []Unfollowed
	// Introduced lists the settings that differ from the built-in ones, when the change introduces
	// hadome by adding .hadome.yml. It is information only and never changes the exit code.
	Introduced []config.Change
	Untouched  int
	// Existing are the head findings that match base: the findings Untouched counts. Check always
	// sets it, empty when there are none; the writers leave it out when it is nil, which is how
	// hadome check without --existing keeps its output. It never changes the exit code.
	Existing []Finding
	// Messages is the language of wording that head's configuration asks for (`messages`).
	Messages string
}

// Exit codes of a check.
const (
	ExitOK         = 0
	ExitRegression = 1
	ExitConfig     = 2
	ExitReview     = 3
)

// ExitCode returns the exit code for the report. Configuration errors are returned as errors
// by Check and never reach a report.
func (r Report) ExitCode() int {
	switch {
	case len(r.Regressions) > 0:
		return ExitRegression
	case len(r.Reviews) > 0 || len(r.NewExceptions) > 0:
		return ExitReview
	default:
		return ExitOK
	}
}
