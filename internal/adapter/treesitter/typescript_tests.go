// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"maps"
	"strconv"
	"strings"

	"github.com/rerorets/hadome/internal/facts"
)

// tsFile is what a TypeScript test file binds: names imported from the repository, helper
// functions, file-level mocks and comments by line.
type tsFile struct {
	f      *file
	r      *typescript
	t      *tables
	names  map[string]string // local name -> target ("src/store.append", or "src/store.Store" for a class)
	spaces map[string]string // namespace import -> the file it names
	// via are the names imported from a test support file: local name -> the file and the name there.
	// A test that calls one is followed into it.
	via map[string][2]string
	// unresolved are the names imported from what looks like the repository's own code but names
	// no file of it. Calling one is a call hadome cannot identify.
	unresolved map[string]bool
	// helpers are the functions of the file a test may call, by name (see helper).
	helpers map[string][]tsHelper
	// external are the local names the file imports from outside the repository.
	external map[string]bool
	// outer types the variables declared outside the tests (in a describe block, set in beforeEach):
	// name -> class, by the class they are built with or declared as. A name given two classes is "".
	outer map[string]string
	mocks []*node // file-level evidence that the file mocks
	// drivers are the local names of the HTTP test clients the file imports (supertest's request),
	// whose calls drive the application from outside.
	drivers map[string]bool
	// browser is true when the file takes Playwright's test from @playwright/test, directly or
	// through a test support file that does.
	browser  bool
	comments map[int]string
	// setups are what sets up each variable declared outside the tests (see bindSetups), and
	// setupNodes the same nodes, by ID.
	setups     map[string][]tsSetup
	setupNodes map[uintptr]bool
	// outerLoaded and outerModules are the names outside the tests taken from a module loaded with
	// import(), like the walker's loaded and modules.
	outerLoaded  map[string]string
	outerModules map[string]string
	// sideEffects are the units the file loads with a bare await import('./m') outside its tests.
	sideEffects []string
	// processes are the local names of the functions that start a program, by the function's name,
	// and of the modules holding them followed by a dot (see bindProcess).
	processes map[string]string
	// fixtures are the fixtures of Playwright the file's tests may take that drive the application
	// from outside (see browserFixtures).
	fixtures map[string]bool
	// aliases are the variables declared outside the tests whose value names functions of the
	// repository (see bindAliases).
	aliases map[string][]tsAlias
}

var tsLoops = set("for_statement", "for_in_statement", "while_statement", "do_statement")

func (r *typescript) tests(f *file, t *tables) []facts.Test {
	if !f.test {
		return nil
	}
	tf := r.testFile(f, t)
	var out []facts.Test
	tf.suite(f.root, tsScope{}, &out)
	return out
}

func (tf *tsFile) bind() {
	f := tf.f
	for _, c := range comments(f, func(string) bool { return false }) {
		tf.comments[c.Line] = c.Text
	}
	for _, top := range named(f.root) {
		switch top.Kind() {
		case "import_statement":
			spec := unquote(f.field(top, "source"))
			if tf.t.isMock(spec) {
				tf.mocks = append(tf.mocks, top)
			}
			if spec == "supertest" {
				tf.bindDriver(top)
			}
			tf.bindProcess(top, spec)
			tf.browser = tf.browser || tf.playwright(spec)
			tf.bindImport(top, spec)
		case "lexical_declaration", "variable_declaration":
			for _, d := range named(top) {
				if spec := tf.required(d.ChildByFieldName("value")); spec != "" {
					tf.bindImport(d.ChildByFieldName("name"), spec)
					tf.bindProcess(d.ChildByFieldName("name"), spec)
				}
			}
		case "expression_statement":
			if call := top.NamedChild(0); call != nil && call.Kind() == "call_expression" {
				if cat, ok := tf.t.calls[f.field(call, "function")]; ok && cat == facts.HazardMock {
					tf.mocks = append(tf.mocks, call)
				}
			}
		}
	}
}

// tsWalk walks one test body, following helpers of the file.
type tsWalk struct {
	tf      *tsFile
	t       *testFacts
	at      *node             // the call that declares the test
	vars    map[string]string // local variable -> class target, for variables built with new
	locals  map[string]bool
	walking map[string]bool
	// loaded and modules are the names a test takes from a module it loads with import() or
	// require(): a name -> its target, and a module object -> its file.
	loaded  map[string]string
	modules map[string]string
	// used are the outer names whose setup the test has walked, and done the setup nodes walked,
	// so that a value set up once is counted once however often the test uses it.
	used map[string]bool
	done map[uintptr]bool
	// setup is above zero while a setup is walked: functions an object of it holds run only when
	// called, and are followed as helpers then.
	setup int
	// fake is true after the test turned on fake timers: Date and setTimeout then read the fake clock.
	fake bool
	// kinds are what the locals hold (see kindOf): a method of one that holds an outside value is
	// not the repository's.
	kinds map[string]vkind
	// rows are the parameters of a describe.each or it.each callback bound to functions of the
	// repository in its table: name -> the targets, one per row that holds one.
	rows map[string][]string
	// cwd is the directory the call that starts a program being read gives, or nil.
	cwd *node
}

func (w *tsWalk) walk(body *node) {
	w.t.bodyIn(w.tf.f, w.tf.t, body, func(kind string) bool { return tsLoops[kind] }, w.visit)
}

func (w *tsWalk) visit(n *node, kind string) bool {
	if w.walked(n) {
		return false
	}
	if p := n.Parent(); p != nil && p.Kind() == "for_in_statement" && p.ChildByFieldName("left") == n {
		w.loop(p) // the walk takes each of a loop's children on its own, the declared names first
	}
	switch kind {
	case "pair", "method_definition":
		return w.setup == 0 || !tsHeldFunction(n)
	case "variable_declarator":
		w.declare(n)
	case "assignment_expression":
		w.tf.bindLoad(n.ChildByFieldName("left"), n.ChildByFieldName("right"), w.modules, w.loaded)
	case "new_expression":
		w.construct(n)
	case "call_expression":
		w.call(n)
	case "jsx_opening_element", "jsx_self_closing_element":
		w.element(n)
	case "identifier", "shorthand_property_identifier": // a name in a type is a type_identifier, never an identifier
		w.name(n)
	}
	return true
}

// walked reports whether n sets up an outer variable and the test has walked it already.
func (w *tsWalk) walked(n *node) bool {
	if !w.tf.setupNodes[n.Id()] {
		return false
	}
	if w.done[n.Id()] {
		return true
	}
	w.done[n.Id()] = true
	return false
}

// declare records a local of the test, which shadows a variable of the same name outside it.
func (w *tsWalk) declare(n *node) {
	k := w.typeKind(n.ChildByFieldName("type")).or(func() vkind { return w.kindOf(n.ChildByFieldName("value")) })
	w.bindLocals(n.ChildByFieldName("name"), k)
	w.bindLoaded(n)
}

func (w *tsWalk) construct(n *node) {
	f := w.tf.f
	if f.text(n) == "new Date()" {
		if !w.fake {
			w.t.hazard(facts.HazardClock, n)
		}
	} else if target, ok := w.tf.names[f.field(n, "constructor")]; ok {
		w.t.call(target, nil)
	} else if w.tf.unresolved[f.field(n, "constructor")] || w.tf.via[f.field(n, "constructor")] != [2]string{} {
		w.t.test.Unresolved++ // a class hadome cannot find, or one of a support file
	}
}

// name records a read of a name of the repository, or runs the setup of an outer variable.
func (w *tsWalk) name(n *node) {
	text := w.tf.f.text(n)
	_, imported := w.tf.names[text]
	_, space := w.tf.spaces[text]
	if imported || space {
		w.t.readName(n, tsUses)
	} else {
		w.useOuter(text)
	}
}

var tsUses = useGrammar{
	members: map[string]string{"member_expression": "object"},
	callees: map[string][]string{"call_expression": {"function"}, "new_expression": {"constructor"}},
	types:   set("type_annotation", "type_arguments", "type_query"),
	wraps:   set("parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "type_assertion"),
}

func (w *tsWalk) call(n *node) {
	f := w.tf.f
	fn := n.ChildByFieldName("function")
	callee := f.text(fn)
	args := named(n.ChildByFieldName("arguments"))
	if w.tool(n, fn, callee, args) {
		return
	}
	if w.alwaysTrue(fn, args) {
		w.t.hazard(facts.HazardAlwaysTrue, n)
		return
	}
	switch fn.Kind() {
	case "identifier":
		if targets, ok := w.rows[callee]; ok {
			w.callRows(targets, args)
		} else if targets := w.alias(callee); targets != nil {
			w.callRows(targets, args)
		} else if target, ok := w.loaded[callee]; ok {
			w.t.call(target, scopeArg(w.tf.r.scopes, target, args))
		} else if target, ok := w.tf.names[callee]; ok {
			w.t.call(target, scopeArg(w.tf.r.scopes, target, args))
		} else if v, ok := w.tf.via[callee]; ok {
			w.followSupport(v[0], v[1], args)
		} else if w.tf.unresolved[callee] {
			w.t.test.Unresolved++
		} else {
			w.follow(callee, n, args)
		}
	case "member_expression":
		obj, k := w.receiver(fn.ChildByFieldName("object"))
		target := ""
		switch {
		case k.repo != "":
			target = k.repo + "." + f.field(fn, "property")
		case k.outside:
		default:
			target = w.memberTarget(fn, obj, f.field(fn, "property"), args)
		}
		if target != "" {
			w.t.call(target, scopeArg(w.tf.r.scopes, target, args))
		}
	}
}

// callRows records a call of a name bound to functions: each of them, or an unresolved call for
// what a table hadome cannot read holds ("").
func (w *tsWalk) callRows(targets []string, args []*node) {
	for _, target := range targets {
		if target == "" {
			w.t.test.Unresolved++
		} else {
			w.t.call(target, scopeArg(w.tf.r.scopes, target, args))
		}
	}
}

// memberTarget names what obj.prop() calls: a function of a module or a method of a class. Else
// it follows a function an object of the file holds, and a method of a local value of unknown type
// counts as unresolved, unless it holds an outside value (see kindOf). at is the call or element.
func (w *tsWalk) memberTarget(at *node, obj, prop string, args []*node) string {
	obj = strings.TrimSuffix(obj, "!") // store!.add(): the assertion that store is set
	for _, files := range []map[string]string{w.tf.spaces, w.modules} {
		if p, ok := files[obj]; ok {
			if sf := w.tf.r.files[p]; sf != nil && sf.support {
				file, decl := w.tf.r.declaring(p, prop)
				w.followSupport(file, decl, args)
				return ""
			}
			return w.tf.r.target(p, prop)
		}
	}
	if owner, ok := w.vars[obj]; ok {
		return owner + "." + prop
	}
	if owner, ok := w.tf.names[obj]; ok {
		switch k := w.tf.r.kinds.importedValue(w.tf.f.path, obj); {
		case k.repo != "":
			return k.repo + "." + prop
		case k.outside:
			w.t.test.Reads++ // FRAMES.map(…) of export const FRAMES: string[][] reads FRAMES
			return ""
		}
		return owner + "." + prop
	}
	if w.follow(obj+"."+prop, at, args) { // a function an object of the file holds
		return ""
	}
	if (w.locals[obj] && !w.kinds[obj].outside) || w.tf.unresolved[obj] {
		w.t.test.Unresolved++
	}
	return ""
}

// alwaysTrue recognises expect(x).toBe(x), expect(true).toBe(true) and assert(true).
func (w *tsWalk) alwaysTrue(fn *node, args []*node) bool {
	f := w.tf.f
	if f.text(fn) == "assert" || f.text(fn) == "assert.ok" {
		return len(args) == 1 && f.text(args[0]) == "true"
	}
	if fn.Kind() != "member_expression" || len(args) != 1 {
		return false
	}
	switch f.field(fn, "property") {
	case "toBe", "toEqual", "toStrictEqual":
	default:
		return false
	}
	inner := fn.ChildByFieldName("object")
	if inner == nil || inner.Kind() != "call_expression" || f.field(inner, "function") != "expect" {
		return false
	}
	actual := named(inner.ChildByFieldName("arguments"))
	return len(actual) == 1 && sameValue(f, actual[0], args[0])
}

// element records a JSX element of a component of the repository as a call: rendering <Page /> runs
// Page. Lowercase names are HTML elements.
func (w *tsWalk) element(n *node) {
	f := w.tf.f
	name := n.ChildByFieldName("name")
	if name == nil {
		return
	}
	target := ""
	switch name.Kind() {
	case "identifier":
		target = w.tf.names[f.text(name)]
		if targets, ok := w.rows[f.text(name)]; ok {
			w.callRows(targets, nil)
		} else if v, ok := w.tf.via[f.text(name)]; ok {
			w.followSupport(v[0], v[1], nil)
		} else if w.tf.unresolved[f.text(name)] {
			w.t.test.Unresolved++
		} else if target == "" {
			w.follow(f.text(name), n, nil) // a component the file declares: function Harness() { return <Form /> }
		}
	case "member_expression":
		target = w.memberTarget(name, f.field(name, "object"), f.field(name, "property"), nil)
	}
	if target != "" {
		w.t.call(target, nil)
	}
}

// follow walks a helper of the file the test calls at the node at with args, once per chain of
// calls, and reports whether there was one.
func (w *tsWalk) follow(name string, at *node, args []*node) bool {
	return w.followFrom(w, name, at, args)
}

// followFrom walks a helper called from the walker from, which binds its arguments (see bindArgs).
// at is the call, or nil for a call from another file.
func (w *tsWalk) followFrom(from *tsWalk, name string, at *node, args []*node) bool {
	h, ok := w.tf.helper(name, at)
	if !ok {
		return false
	}
	if key := w.tf.f.path + "#" + strconv.Itoa(int(h.body.StartByte())); !w.walking[key] {
		w.walking[key] = true
		locals := maps.Clone(w.locals)
		w.params(h.params)
		restore := w.bindArgs(from, h.params, args)
		w.defaults(h.params)
		w.walk(h.body)
		restore()
		w.locals = locals
		delete(w.walking, key)
	}
	return true
}
