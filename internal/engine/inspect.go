// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package engine

import (
	"fmt"
	"sort"
	"testing/fstest"

	"github.com/rerorets/hadome/internal/config"
)

// ChangeOnly is a BaseFindingRule that finds a change, such as one of two copies being edited.
// One version holds no change, so Inspect does not list it.
type ChangeOnly interface {
	BaseFindingRule
	ChangeOnly()
}

// Listing is every finding in one version, without deciding whether anything got worse.
type Listing struct {
	Findings []Finding
	// Exceptions are the markers that suppress a finding in the version.
	Exceptions []Marker
	// SkippedRules are the rules and engine checks that find a change, which one version does not
	// have. SkippedGates are the gates not run. Both are named so that the listing is not taken
	// for the result of every rule.
	SkippedRules []string
	SkippedGates []string
	Messages     string
}

// Inspect lists the findings in v. Gates run only when trusted, the configuration of the working
// tree, declares them with the same command: trusted stands where check puts base's configuration,
// since v may be a branch nobody has reviewed.
func (e *Engine) Inspect(v Version, trusted config.Config) (Listing, error) {
	v.FS = newSummedFS(v.FS)
	c, err := config.Load(v.FS, e.Workdir)
	if err != nil {
		return Listing{}, fmt.Errorf("configuration of %s:\n%w", v.Label, err)
	}
	all, held, err := e.rules(v, trusted, c)
	if err != nil {
		return Listing{}, err
	}
	// A rule that compares with base gets an empty version as base, so nothing counts as already
	// there and every cycle or copy in v comes out.
	empty := Version{Label: "empty", FS: newSummedFS(fstest.MapFS{})}
	ea, err := e.Analyzer.Analyze(empty, c)
	if err != nil {
		return Listing{}, fmt.Errorf("analysing an empty version: %w", err)
	}
	a, err := e.Analyzer.Analyze(v, c)
	if err != nil {
		return Listing{}, fmt.Errorf("analysing %s: %w", v.Label, err)
	}
	listed, skipped := listable(all)
	s, err := e.side(v, a, c, listed, &Input{Facts: ea, Config: c, Version: empty})
	if err != nil {
		return Listing{}, err
	}
	l := Listing{Findings: s.findings, Exceptions: s.used, Messages: c.Messages}
	l.Findings = append(l.Findings, tooLargeReviews(Version{}, v, nil)...)
	for _, g := range held {
		l.SkippedGates = append(l.SkippedGates, g.ID)
	}
	gates := map[string]bool{}
	for _, g := range c.Gates {
		gates[g.ID] = true
	}
	for _, id := range append(skipped, LoosenedID, GateNotRunID) {
		if gates[id] { // a gate that returns items
			l.SkippedGates = append(l.SkippedGates, id)
		} else {
			l.SkippedRules = append(l.SkippedRules, id)
		}
	}
	// The exceptions keep the order of the analysis's comments, which the adapter sorts by path.
	sortFindings(l.Findings)
	sort.Strings(l.SkippedRules)
	sort.Strings(l.SkippedGates)
	return l, nil
}

// listable keeps the rules that find what one version holds, and returns the IDs of the others.
// The skipped rules are held too, so that markers naming them are left alone.
func listable(rules ruleSet) (ruleSet, []string) {
	out := ruleSet{held: map[string]bool{}}
	for id := range rules.held {
		out.held[id] = true
	}
	var skipped []string
	for _, r := range rules.all {
		switch r.(type) {
		case ChangeOnly, MeasureRule:
			skipped = append(skipped, r.ID())
			out.held[r.ID()] = true
		default:
			out.all = append(out.all, r)
		}
	}
	return out, skipped
}
