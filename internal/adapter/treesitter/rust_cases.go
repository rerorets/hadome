// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"slices"
	"strings"
)

// The cases of a Rust test (docs/design/adapters-treesitter.md, "Parameterized tables"): rstest's
// #[case] and #[values], and test-case's #[test_case], what they bind the test's parameters to, and
// whether they check a result or do not run.

// rustCells splits the arguments of an attribute or a macro at their top-level commas, up to a =>
// or a ; that ends the inputs of a test case. The first and last tokens of the token tree are its
// brackets; brackets inside it are nested token trees, so a comma in them is not top-level.
func rustCells(f *file, tt *node) []string {
	var out []string
	from, to := -1, uint(0)
	end := func() {
		if from >= 0 {
			out = append(out, string(f.src[from:to]))
		}
		from = -1
	}
	for i := uint(1); i+1 < tt.ChildCount(); i++ {
		c := tt.Child(i)
		switch c.Kind() {
		case ",":
			end()
			continue
		case "=>", ";":
			end()
			return out
		}
		if from < 0 {
			from = int(c.StartByte())
		}
		to = c.EndByte()
	}
	end()
	return out
}

// cases binds the parameters of a test to the functions of the repository its cases hold: rstest's
// #[case(…)] for the parameters marked #[case], in order, and #[values(…)] on a parameter, and
// test-case's #[test_case(…)] for all the parameters, in order. attrs are the attributes before the
// test, which run with it: the names of the repository in them are read.
func (w *rustWalk) cases(attrs []*node, fn *node) {
	f := w.sc.f
	all, caseParams := w.params(fn)
	for _, a := range attrs {
		if a.Kind() != "attribute_item" || a.NamedChildCount() == 0 {
			continue
		}
		attr := a.NamedChild(0)
		if attr.Kind() != "attribute" || attr.NamedChildCount() < 2 || attr.NamedChild(1).Kind() != "token_tree" {
			continue
		}
		var params []string
		switch strings.TrimPrefix(strings.TrimPrefix(f.text(attr.NamedChild(0)), "rstest::"), "test_case::") {
		case "case":
			params = caseParams
		case "test_case":
			params = all
		default:
			continue
		}
		w.macroNames(attr)
		for i, cell := range rustCells(f, attr.NamedChild(1)) {
			if i < len(params) {
				w.bindRow(params[i], cell)
			}
		}
	}
}

// params are the names of a test's parameters, and those of them marked #[case]. It binds a
// parameter marked #[values(…)] to the functions the values name.
func (w *rustWalk) params(fn *node) (all, caseParams []string) {
	f := w.sc.f
	pendingCase, pendingValues := false, (*node)(nil)
	for _, p := range named(fn.ChildByFieldName("parameters")) {
		switch p.Kind() {
		case "attribute_item":
			if p.NamedChildCount() == 0 || p.NamedChild(0).NamedChildCount() == 0 {
				continue
			}
			attr := p.NamedChild(0)
			switch f.text(attr.NamedChild(0)) {
			case "case":
				pendingCase = true
			case "values":
				if attr.NamedChildCount() > 1 {
					pendingValues = attr
				}
			}
		case "parameter":
			name := f.field(p, "pattern")
			all = append(all, name)
			if pendingCase {
				caseParams = append(caseParams, name)
			}
			if pendingValues != nil {
				w.macroNames(pendingValues)
				for _, cell := range rustCells(f, pendingValues.NamedChild(1)) {
					w.bindRow(name, cell)
				}
			}
			pendingCase, pendingValues = false, nil
		}
	}
	return all, caseParams
}

// bindRow binds a parameter to the function a cell names.
func (w *rustWalk) bindRow(name, cell string) {
	if r := w.sc.pathRef(cell); r != "" && !slices.Contains(w.rows[name], r) {
		w.rows[name] = append(w.rows[name], r)
	}
}

// testCases reads the test-case cases among the attributes before fn: their checked results, and
// the cases that do not run.
func (sc *rustScope) testCases(t *testFacts, attrs []*node, fn *node) {
	cases, ignored := 0, 0
	for _, a := range attrs {
		c, ok := rustTestCase(sc.f, a)
		if !ok {
			continue
		}
		cases++
		switch {
		case c.ignored:
			ignored++
			t.skipIf(c.reason, a)
		case c.expects:
			t.test.Asserts++ // the case fails unless the function returns what follows =>
		}
	}
	if cases > 0 && ignored == cases {
		t.skip(t.test.Skip.Reason, fn)
	}
}

// rustCase is one #[test_case(inputs => result ; "description")] of the test-case crate.
type rustCase struct {
	expects bool   // => names what the function must return or do
	ignored bool   // => ignore or => inconclusive: the case does not run
	reason  string // the reason of => ignore["reason"]
}

// rustTestCase reads an attribute item as a case of the test-case crate.
func rustTestCase(f *file, item *node) (rustCase, bool) {
	var c rustCase
	if item.Kind() != "attribute_item" || item.NamedChildCount() == 0 {
		return c, false
	}
	attr := item.NamedChild(0)
	args := rustCaseArgs(f, attr)
	if args == nil {
		return c, false
	}
	for i := uint(0); i+1 < args.ChildCount(); i++ {
		if args.Child(i).Kind() != "=>" {
			continue
		}
		c.expects = true
		if next := args.Child(i + 1); next.Kind() == "identifier" && (f.text(next) == "ignore" || f.text(next) == "inconclusive") {
			c.ignored = true
			if r := args.Child(i + 2); r != nil && r.Kind() == "token_tree" && r.NamedChildCount() > 0 {
				c.reason = unquote(f.text(r.NamedChild(0)))
			}
		}
		break
	}
	return c, true
}

// rustCaseArgs returns the arguments of a #[test_case(...)] attribute, or nil for any other one.
func rustCaseArgs(f *file, attr *node) *node {
	if attr.Kind() != "attribute" || attr.NamedChildCount() < 2 {
		return nil
	}
	if p := f.text(attr.NamedChild(0)); p != "test_case" && p != "test_case::test_case" {
		return nil
	}
	if args := attr.NamedChild(1); args.Kind() == "token_tree" {
		return args
	}
	return nil
}
