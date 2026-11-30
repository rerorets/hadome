// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"strings"

	"github.com/rerorets/hadome/internal/facts"
)

// test reads one test; n is its (possibly decorated) definition, class the enclosing class's.
func (pf *pyFile) test(name string, n, class *node) facts.Test {
	f := pf.f
	def := definition(n)
	t := newTest(f, name, def)
	t.test.Declared = declaredBefore(f, def, docstringLines(f, def)...)
	context, inputs := pf.classInputs(class)
	nodes := append(inputs, n)
	t.fingerprint(nodes, append(pyNameOnly(f, nodes), def.ChildByFieldName("name")), context...)
	for _, d := range []*node{class, n} {
		if d != nil && d.Kind() == "decorated_definition" {
			pf.decorators(t, d)
		}
	}
	for _, m := range pf.mocks {
		t.fileHazard(facts.HazardMock, m)
	}
	for _, p := range pyParams(f, def) {
		if p == "mocker" {
			t.hazard(facts.HazardMock, def.ChildByFieldName("parameters"))
		}
	}
	pf.setupHazards(t, class)
	w := pf.testWalker(t, def, class)
	t.test.Drives = pf.receivesBrowser(def)
	w.tables(class, n)
	for _, p := range pyParams(f, def) {
		w.fixture(p)
		w.fixtureTable(p)
	}
	w.walk(w.body)
	return t.done()
}

// classInputs are what a test's class gives every test in it: the code of its autouse fixtures and
// setup methods, which runs before the test, and its decorators (@pytest.mark.parametrize), which
// give the test its inputs.
func (pf *pyFile) classInputs(class *node) (context []codeIn, inputs []*node) {
	if class == nil {
		return nil, nil
	}
	for _, c := range append(pf.classAutouse(class), pf.classSetups(class)...) {
		context = append(context, codeIn{c.pf.f, c.n})
	}
	if class.Kind() == "decorated_definition" {
		for _, c := range named(class) {
			if c.Kind() == "decorator" {
				inputs = append(inputs, c)
			}
		}
	}
	return context, inputs
}

// testWalker is the walker of a test's body, with what its class holds: whether it is a
// unittest.TestCase, and the names its body assigns.
func (pf *pyFile) testWalker(t *testFacts, def, class *node) *pyWalk {
	w := pf.walker(t, def.ChildByFieldName("body"), pf.given(def, class), map[string]bool{})
	w.unittest = class != nil && pf.unittestCase(class)
	w.classAliases = pf.classAliases(class)
	if class != nil {
		w.className = pf.f.field(definition(class), "name")
	}
	return w
}

func (pf *pyFile) decorators(t *testFacts, d *node) {
	for _, dec := range named(d) {
		if dec.Kind() != "decorator" || dec.NamedChildCount() == 0 {
			continue
		}
		e := dec.NamedChild(0)
		callee, args := pf.f.text(e), (*node)(nil)
		if e.Kind() == "call" {
			callee, args = pf.f.field(e, "function"), e.ChildByFieldName("arguments")
		}
		if pySkips[callee] {
			t.skip(pf.reason(args), dec)
		}
		if strings.HasSuffix(callee, "patch") || strings.Contains(callee, "patch.") {
			t.hazard(facts.HazardMock, dec)
		}
	}
}

// reason is the reason= argument of a skip, or else its first string argument.
func (pf *pyFile) reason(args *node) string {
	if args == nil {
		return ""
	}
	first := ""
	for _, a := range named(args) {
		if a.Kind() == "keyword_argument" && pf.f.field(a, "name") == "reason" {
			return unquote(pf.f.field(a, "value"))
		}
		if a.Kind() == "string" && first == "" {
			first = unquote(pf.f.text(a))
		}
	}
	return first
}
