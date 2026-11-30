// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"strings"

	"github.com/rerorets/hadome/internal/facts"
)

// pyFile is what a Python test file binds.
type pyFile struct {
	f      *file
	r      *python
	t      *tables
	names  map[string]string // local name -> target ("app/store.append")
	spaces map[string]string // local name of an imported module -> module path
	// via are the names imported from a test support module: local name -> the module's path and
	// the name there ("" for the module itself). A test that calls one is followed into it.
	via map[string][2]string
	// unresolved are the names imported from what looks like the repository's own module but
	// resolves to none. Calling one is a call hadome cannot identify.
	unresolved map[string]bool
	helpers    map[string]*node
	mocks      []*node
	// fixtures types the pytest fixtures of the file: name -> the class it returns or yields.
	fixtures map[string]string
	// fixtureDefs are the pytest fixtures of the file: name -> the function.
	fixtureDefs map[string]*node
	// autouse are the names of the file's pytest fixtures marked autouse=True, in file order.
	autouse []string
	// values are the names the file assigns once at its top, by their value, and aliases those of
	// them that name functions of the repository (see bindValues).
	values  map[string]*node
	aliases map[string][]string
	// drivers are the local names the file imports from a browser driver or a test client (see
	// bindDrivers); django is true when it imports Django's test client.
	drivers map[string]bool
	django  bool
	// processes are the local names of subprocess's functions that start a program, and of the
	// module itself followed by a dot; executable is the local name of sys.executable imported
	// alone, and fromImportlib the names imported from importlib.
	processes     map[string]bool
	executable    string
	fromImportlib map[string]string
}

var (
	pySkips = set("pytest.mark.skip", "pytest.mark.skipif", "unittest.skip", "unittest.skipIf", "unittest.skipUnless",
		"skip", "skipIf", "skipUnless", "pytest.skip")
	pyLoops      = set("for_statement", "while_statement")
	pyUses       = useGrammar{members: map[string]string{"attribute": "object"}, names: map[string]string{"attribute": "attribute"}, callees: map[string][]string{"call": {"function"}}, types: set("type")}
	pyConditions = set("if_statement", "elif_clause", "else_clause", "try_statement", "except_clause", "match_statement")
)

func (r *python) tests(f *file, t *tables) []facts.Test {
	// pytest collects tests only from files named like test files, not from conftest.py or helpers.
	if !f.test || (f.support && !f.testGlob && !pyTestFile.MatchString(f.path)) {
		return nil
	}
	pf := r.testFile(f, t)
	var out []facts.Test
	for _, n := range named(f.root) {
		def := definition(n)
		switch {
		case def.Kind() == "function_definition" && strings.HasPrefix(f.field(def, "name"), "test"):
			out = append(out, pf.test(f.field(def, "name"), n, nil))
		case def.Kind() == "class_definition" && pf.testClass(n):
			for _, m := range named(def.ChildByFieldName("body")) {
				if md := definition(m); md.Kind() == "function_definition" && strings.HasPrefix(f.field(md, "name"), "test") {
					out = append(out, pf.test(f.field(def, "name")+"."+f.field(md, "name"), m, n))
				}
			}
		}
	}
	return out
}

func (pf *pyFile) bind() {
	f := pf.f
	for _, im := range pf.r.parseImports(f) {
		if pf.t.isMock(im.dotted) || pf.importsMock(im) {
			pf.mocks = append(pf.mocks, im.at)
		}
		if im.missing {
			for local := range im.names {
				pf.unresolved[local] = true
			}
		}
		pf.bindDrivers(im)
		if im.internal {
			pf.bindImport(im)
		}
	}
	for _, n := range named(f.root) {
		if def := definition(n); def.Kind() == "function_definition" && !strings.HasPrefix(f.field(def, "name"), "test") {
			pf.helpers[f.field(def, "name")] = def.ChildByFieldName("body")
		}
	}
}

// bindImport binds the names an import of the repository takes: a module (from a import b, when
// b is one), or a name in a module. What comes from a test support module is followed instead.
func (pf *pyFile) bindImport(im pyImport) {
	for local, name := range im.names {
		mod, inner := im.mod, name
		if sub := im.mod + "/" + name; name != "" && (pf.r.exists[sub+".py"] || pf.r.dirs[sub]) {
			mod, inner = sub, ""
		}
		switch {
		case pf.r.support(mod):
			pf.via[local] = [2]string{mod, inner}
		case inner == "":
			pf.spaces[local] = mod
		default:
			pf.names[local] = mod + "." + inner
		}
	}
}

// importsMock reports "from unittest import mock" and the like: a name imported from a module that
// is itself a mocking module.
func (pf *pyFile) importsMock(im pyImport) bool {
	for _, name := range im.names {
		if name != "" && pf.t.isMock(im.dotted+"."+name) {
			return true
		}
	}
	return false
}

type pyWalk struct {
	body   *node // the test's own body; branches above it do not count
	pf     *pyFile
	t      *testFacts
	vars   map[string]string
	locals map[string]bool
	// kinds are what the locals hold (see kindOf): a method of one that holds an outside value is
	// not the repository's.
	kinds   map[string]vkind
	walking map[string]bool
	// rows are the names bound to functions of the repository by the rows of a table or a loop
	// over a list of them; opaque are the names bound by a table hadome cannot read, whose calls it
	// cannot identify.
	rows   map[string][]string
	opaque map[string]bool
	// used are the names at the top of the file whose value the walk has read (useValue), and
	// spaces the locals holding a module loaded with importlib.
	used   map[string]bool
	spaces map[string]string
	// unittest is true in a test of a unittest.TestCase class, whose self.client Django provides.
	unittest bool
	// className is the name of the test's class, and classAliases the attributes its body assigns
	// that name functions of the repository (see classAliases).
	className    string
	classAliases map[string][]string
}

// walker makes a walker of the file for a test, which shares walking with the walker it is made
// from, if any.
func (pf *pyFile) walker(t *testFacts, body *node, vars map[string]string, walking map[string]bool) *pyWalk {
	return &pyWalk{body: body, pf: pf, t: t, vars: vars, locals: map[string]bool{}, kinds: map[string]vkind{},
		walking: walking, rows: map[string][]string{}, opaque: map[string]bool{}, used: map[string]bool{},
		spaces: map[string]string{}}
}

func (w *pyWalk) walk(body *node) {
	w.t.bodyIn(w.pf.f, w.pf.t, body, func(kind string) bool { return pyLoops[kind] }, w.visit)
}

func (w *pyWalk) visit(n *node, kind string) bool {
	f := w.pf.f
	if p := n.Parent(); p != nil && p.Kind() == "for_statement" && p.ChildByFieldName("left") == n {
		// the walk takes each of a loop's children on its own, the declared names first
		w.bindLocals(n, w.kindOf(p.ChildByFieldName("right")).element())
		w.loopRows(n, p.ChildByFieldName("right"))
	}
	switch kind {
	case "assignment":
		left, right := n.ChildByFieldName("left"), n.ChildByFieldName("right")
		if left != nil {
			w.bindLocals(left, w.typeKind(n.ChildByFieldName("type")).or(func() vkind { return w.kindOf(right) }))
			if mod := w.pf.importModule(right, w.spaces); mod != "" && left.Kind() == "identifier" {
				w.spaces[f.text(left)] = mod
			}
		}
	case "as_pattern":
		w.withAs(n)

	case "assert_statement":
		w.t.test.Asserts++
		if alwaysTruePy(f, n) {
			w.t.hazard(facts.HazardAlwaysTrue, n)
		}
	case "call":
		w.call(n)
	case "identifier":
		w.identifier(n)
	}
	return true
}

// identifier records a read of a name of the repository, a module or a name bound to its functions,
// or walks the value of a name at the top of the file the test uses.
func (w *pyWalk) identifier(n *node) {
	name := w.pf.f.text(n)
	_, imported := w.pf.names[name]
	_, space := w.pf.spaces[name]
	_, local := w.spaces[name]
	_, rows := w.rows[name]
	if p := n.Parent(); p != nil && (p.Kind() == "for_statement" || p.Kind() == "assignment") && isField(p, "left", n) {
		return // the loop or the assignment binds it
	}
	switch {
	case imported || space || local || rows:
		w.t.readName(n, pyUses)
	case !w.locals[name]:
		w.useValue(name)
	}
}

func alwaysTruePy(f *file, n *node) bool {
	if n.NamedChildCount() == 0 {
		return false
	}
	e := n.NamedChild(0)
	if e.Kind() == "true" {
		return true
	}
	ops := named(e)
	return e.Kind() == "comparison_operator" && len(ops) == 2 && strings.Contains(f.text(e), "==") && sameValue(f, ops[0], ops[1])
}

func (w *pyWalk) call(n *node) {
	f := w.pf.f
	fn := n.ChildByFieldName("function")
	callee := f.text(fn)
	args := n.ChildByFieldName("arguments")
	if callee == "pytest.skip" {
		if conditional(n, w.body, pyConditions) {
			w.t.skipIf(w.pf.reason(args), n)
		} else {
			w.t.skip(w.pf.reason(args), n)
		}
		return
	}
	w.checks(callee, args)
	if w.drives(fn) {
		w.t.test.Drives = true
	}
	w.process(fn, args) // a program it starts can also be a hazard the configuration names, and counts as both
	if cat, ok := w.pf.t.calls[callee]; ok {
		w.t.hazard(cat, n)
		return
	}
	if target := w.target(fn); target != "" {
		w.t.call(target, scopeArg(w.pf.r.scopes, target, positional(args)))
	}
}

// target names what a call's function is when it is the product's. Else it follows a helper, a
// function of a test support module, or counts the call as unresolved when it cannot tell.
func (w *pyWalk) target(fn *node) string {
	f := w.pf.f
	switch fn.Kind() {
	case "identifier":
		name := f.text(fn)
		if tg, ok := w.pf.names[name]; ok {
			return tg
		}
		if rows, ok := w.rowsOf(name); ok {
			for _, r := range rows {
				w.t.call(r, nil)
			}
			return ""
		}
		if w.opaque[name] {
			w.t.test.Unresolved++
			return ""
		}
		if v, ok := w.pf.via[name]; ok && v[1] != "" {
			w.followSupport(v[0], v[1])
		} else if w.pf.unresolved[name] {
			w.t.test.Unresolved++
		} else {
			w.follow(name)
		}
	case "attribute":
		if rows, ok := w.classRows(fn); ok {
			for _, r := range rows {
				w.t.call(r, nil)
			}
			return ""
		}
		return w.attributeTarget(fn)
	}
	return ""
}

// attributeTarget names what obj.attr() calls: a method of a module, of the class of a value whose
// kind is known, or of a name imported from the repository. A method of a local of unknown kind is
// unresolved.
func (w *pyWalk) attributeTarget(fn *node) string {
	f := w.pf.f
	obj, attr := f.field(fn, "object"), f.field(fn, "attribute")
	// A method called on what a call returns at once (Store().append()) is read as one called on a
	// local that holds the result.
	if o := fn.ChildByFieldName("object"); o.Kind() == "call" {
		if k := w.callKind(o); k.repo != "" {
			return k.repo + "." + attr
		}
	}
	for _, owners := range []map[string]string{w.spaces, w.pf.spaces, w.vars} {
		if owner, ok := owners[obj]; ok {
			return owner + "." + attr
		}
	}
	if owner, ok := w.pf.names[obj]; ok {
		return w.importedMember(owner, obj, attr)
	}
	if v, ok := w.pf.via[obj]; ok && v[1] == "" {
		w.followSupport(v[0], attr)
	} else if w.pf.unresolved[obj] || (w.locals[obj] && !w.kinds[obj].outside) {
		w.t.test.Unresolved++
	}
	return ""
}

func positional(args *node) []*node {
	if args == nil {
		return nil
	}
	var out []*node
	for _, a := range named(args) {
		if a.Kind() != "keyword_argument" {
			out = append(out, a)
		}
	}
	return out
}

// scopeArg returns the argument at the target's scope position, or the first when unknown.
func scopeArg(scopes map[string]int, target string, args []*node) *node {
	pos, ok := scopes[target]
	if !ok {
		pos = 0
	}
	if pos >= 0 && pos < len(args) {
		return args[pos]
	}
	return nil
}

// checks counts a call that checks something. A method of the test's own class, or self handed on,
// may check something the adapter does not read.
func (w *pyWalk) checks(callee string, args *node) {
	switch {
	case pytestChecks[callee]:
		w.t.test.Asserts++
	case w.t.assertion(callee, w.pf.t.asserts):
	case strings.HasPrefix(callee, "self.") && strings.Count(callee, ".") == 1, passes(w.pf.f, args, "self"):
		w.t.test.AssertsUnknown = true
	}
}

// pytestChecks fail the test unless something happens.
var pytestChecks = set("pytest.raises", "pytest.fail", "pytest.warns")

// passes reports whether one of the arguments is the name itself.
func passes(f *file, args *node, name string) bool {
	if args == nil {
		return false
	}
	for _, a := range named(args) {
		if f.text(a) == name {
			return true
		}
	}
	return false
}

// docstringLines returns the lines of a function's docstring. Python's doc comment lives there
// rather than before the function.
func docstringLines(f *file, def *node) []string {
	if !docstring(def) {
		return nil
	}
	return strings.Split(strings.Trim(f.text(def.ChildByFieldName("body").NamedChild(0)), `"'`), "\n")
}
