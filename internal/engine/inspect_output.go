// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// InspectSchemaVersion is the version of hadome inspect's JSON. It is apart from the report's,
// and like it changes only by adding fields.
const InspectSchemaVersion = 1

type jsonListing struct {
	Schema       int             `json:"schema"`
	Findings     []jsonListed    `json:"findings"`
	Exceptions   []Marker        `json:"exceptions"`
	SkippedRules []string        `json:"skipped_rules"`
	SkippedGates []string        `json:"skipped_gates"`
	Counts       []jsonRuleCount `json:"counts"`
}

// jsonListed is a finding of a listing. Review is written out because a listing, unlike a report,
// keeps findings that need a person's review in the same list as the others.
type jsonListed struct {
	jsonFinding
	Review bool `json:"review"`
}

type jsonRuleCount struct {
	Rule  string `json:"rule"`
	Count int    `json:"count"`
}

// counts returns how many findings each rule has, in the order of the rules' IDs.
func counts(fs []Finding) []jsonRuleCount {
	out := []jsonRuleCount{}
	for _, f := range fs {
		if n := len(out); n > 0 && out[n-1].Rule == f.Rule {
			out[n-1].Count++
			continue
		}
		out = append(out, jsonRuleCount{Rule: f.Rule, Count: 1})
	}
	return out
}

// WriteInspectJSON writes a listing for agents and scripts. As in WriteJSON, only the values of
// message, why and fix depend on lang.
func WriteInspectJSON(w io.Writer, l Listing, lang string) error {
	out := jsonListing{Schema: InspectSchemaVersion, Findings: []jsonListed{}, Exceptions: l.Exceptions,
		SkippedRules: l.SkippedRules, SkippedGates: l.SkippedGates, Counts: counts(l.Findings)}
	for i, f := range jsonFindings(l.Findings, lang) {
		out.Findings = append(out.Findings, jsonListed{jsonFinding: f, Review: l.Findings[i].Review})
	}
	if out.Exceptions == nil {
		out.Exceptions = []Marker{}
	}
	if out.SkippedRules == nil {
		out.SkippedRules = []string{}
	}
	if out.SkippedGates == nil {
		out.SkippedGates = []string{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

var exceptionsHeading = T("Exceptions that suppress a finding:")

// WriteInspectText writes a listing for people: the findings, the exceptions, what was not listed,
// and a summary of the counts per rule. Every value that is not hadome's own wording goes through
// plain.
func WriteInspectText(w io.Writer, l Listing, lang string) {
	for _, f := range l.Findings {
		mark := "•"
		if f.Review {
			mark = "?"
		}
		fmt.Fprintf(w, "%s %-28s %s\n  %s\n  why: %s\n  fix: %s\n", mark, plain(f.Rule), plain(f.Message.In(lang)),
			location(f.File, f.Line), plain(f.Why.In(lang)), plain(f.Fix.In(lang)))
	}
	if len(l.Exceptions) > 0 {
		fmt.Fprintln(w, exceptionsHeading.In(lang))
		for _, m := range l.Exceptions {
			fmt.Fprintf(w, "  %-28s %s\n    %s:%d\n", plain(m.Rule), plain(m.Reason), plain(m.File), m.Line)
		}
	}
	if len(l.SkippedRules) > 0 {
		fmt.Fprintln(w, T("Not listed, since they find a change and one version has none: %s", plainList(l.SkippedRules)).In(lang))
	}
	if len(l.SkippedGates) > 0 {
		fmt.Fprintln(w, T("Gates not listed, since the working tree's .hadome.yml does not declare them with the same command, or they return items rather than findings: %s", plainList(l.SkippedGates)).In(lang))
	}
	fmt.Fprintln(w, inspectSummary(l).In(lang))
}

func plainList(ids []string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = plain(id)
	}
	return strings.Join(out, ", ")
}

// inspectSummary is the last line: how many findings, and how many of each rule.
func inspectSummary(l Listing) Text {
	if len(l.Findings) == 0 {
		return T("No findings.")
	}
	var per []string
	for _, c := range counts(l.Findings) {
		per = append(per, fmt.Sprintf("%s %d", plain(c.Rule), c.Count))
	}
	return T("%d finding(s): %s.", len(l.Findings), strings.Join(per, ", "))
}
