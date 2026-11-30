// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"strings"
)

// What a TypeScript test file sets up outside its tests: helpers, modules loaded with import(),
// variables of describe blocks, and HTTP test clients.

// tsLoaders load a module named by a string: import() and require(), and vi.importActual() and
// jest.requireActual(), which load the real module where a test mocks it.
var tsLoaders = set("import", "require", "vi.importActual", "jest.requireActual")

// dynamicImport returns the file a call loads when it is import() or require() of a file of the
// repository, named by a string, or the real module of a mocked one.
func (tf *tsFile) dynamicImport(call *node) string {
	if call == nil || call.Kind() != "call_expression" {
		return ""
	}
	if fn := tf.f.field(call, "function"); !tsLoaders[fn] {
		return ""
	}
	args := arguments(call.ChildByFieldName("arguments"))
	if len(args) != 1 || args[0].Kind() != "string" {
		return ""
	}
	if p, kind := tf.r.project.resolve(tf.f.path, unquote(tf.f.text(args[0]))); kind == tsFound {
		return p
	}
	return ""
}

// tsHelper is a function of a test file a test may call.
type tsHelper struct {
	body, params *node
	// scope is the block the helper is declared in: a call inside it reaches this helper.
	scope *node
	// unit is the one module of the repository the helper loads with import(), if it loads exactly
	// one: a test that takes names from what it returns calls that module. fn is the one function of
	// that module it returns, if it returns one: const fn = await load() then names that function.
	unit, fn string
}

// helper is the helper named name that a call at the node at reaches: the one declared in the
// innermost block that holds the call, as each describe block may declare its own of the same name.
// For a call no such block holds, or a call from another file (at is nil), it is the first of the
// name in the file.
func (tf *tsFile) helper(name string, at *node) (tsHelper, bool) {
	hs := tf.helpers[name]
	if len(hs) == 0 {
		return tsHelper{}, false
	}
	best, found := hs[0], false
	for _, h := range hs {
		if at != nil && h.scope != nil && encloses(h.scope, at) && (!found || encloses(best.scope, h.scope)) {
			best, found = h, true
		}
	}
	return best, true
}

// encloses reports whether the node outer holds the node inner.
func encloses(outer, inner *node) bool {
	return outer.StartByte() <= inner.StartByte() && inner.EndByte() <= outer.EndByte()
}

// tsBlock is the block a declaration at n belongs to: the nearest statement block or the program.
func tsBlock(n *node) *node {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == "statement_block" || p.Kind() == "program" {
			return p
		}
	}
	return nil
}

// bindLoaders finds the functions of the file, at any depth: declarations and functions held by a
// const (const renderPage = () => render(<Page />)), which test files often declare inside a
// describe block. Each is a helper a test may call. A function whose body loads exactly one module
// of the repository with import() is also a loader of that module: a helper that resets modules and
// loads a fresh copy is common.
func (tf *tsFile) bindLoaders() {
	f := tf.f
	walk(f.root, func(n *node) bool {
		name, body, params := "", (*node)(nil), (*node)(nil)
		switch n.Kind() {
		case "function_declaration":
			name, body, params = f.field(n, "name"), n.ChildByFieldName("body"), tsParams(n)
		case "variable_declarator":
			if v := n.ChildByFieldName("value"); v != nil && (v.Kind() == "arrow_function" || v.Kind() == "function_expression") {
				name, body, params = f.field(n, "name"), v.ChildByFieldName("body"), tsParams(v)
			} else if v != nil && v.Kind() == "object" {
				tf.objectHelpers(f.field(n, "name"), v)
			}
		}
		if name == "" || body == nil {
			return true
		}
		h := tsHelper{body: body, params: params, scope: tsBlock(n)}
		h.unit, h.fn = tf.loaderOf(body)
		tf.helpers[name] = append(tf.helpers[name], h)
		return true
	})
}

// loaderOf returns the one module of the repository a function's body loads with import(), if it
// loads exactly one, and the function of it the body returns.
func (tf *tsFile) loaderOf(body *node) (unit, fn string) {
	units := map[string]bool{}
	walk(body, func(x *node) bool {
		if u := tf.dynamicImport(x); u != "" {
			units[u] = true
		}
		return true
	})
	if len(units) != 1 {
		return "", ""
	}
	for u := range units {
		unit = u
	}
	return unit, tf.returnedFunction(body)
}

// returnedFunction is the function of a loaded module a loader's body returns, or "" unless every
// return names the same one: return m.append after const m = await import('./store'), return
// append after const { append } = await import('./store'), or an arrow returning
// (await import('./store')).append.
func (tf *tsFile) returnedFunction(body *node) string {
	modules, loaded := map[string]string{}, map[string]string{}
	var returned []*node
	if body.Kind() != "statement_block" {
		returned = append(returned, body)
	}
	walk(body, func(x *node) bool {
		switch x.Kind() {
		case "variable_declarator":
			tf.bindLoad(x.ChildByFieldName("name"), x.ChildByFieldName("value"), modules, loaded)
		case "return_statement":
			returned = append(returned, x.NamedChild(0))
		}
		return x == body || !tsFunctions[x.Kind()]
	})
	target := ""
	for _, e := range returned {
		t := tf.loadedFunction(tsUnwrap(e), modules, loaded)
		if t == "" || (target != "" && t != target) {
			return ""
		}
		target = t
	}
	return target
}

// loadedFunction is the function of a loaded module e names: a name taken from it, a member of a
// module object, or a member of import() itself.
func (tf *tsFile) loadedFunction(e *node, modules, loaded map[string]string) string {
	if e == nil {
		return ""
	}
	switch e.Kind() {
	case "identifier":
		return loaded[tf.f.text(e)]
	case "member_expression":
		obj, prop := tsUnwrap(e.ChildByFieldName("object")), tf.f.field(e, "property")
		if unit := tf.dynamicImport(obj); unit != "" {
			return tf.r.target(unit, prop)
		}
		if unit, ok := modules[tf.f.text(obj)]; ok && obj.Kind() == "identifier" {
			return tf.r.target(unit, prop)
		}
	}
	return ""
}

// bindLoaded records the names a declaration takes from a module loaded with import() or require(),
// directly or through a loader: const { send } = await import('./mail'), or const mail = await fresh().
func (w *tsWalk) bindLoaded(n *node) {
	w.tf.bindLoad(n.ChildByFieldName("name"), n.ChildByFieldName("value"), w.modules, w.loaded)
}

// loadedUnit is the file v loads with import() or require(), directly or through a loader, seen through await,
// parentheses and type assertions: (await import('./mail')) as Mail.
func (tf *tsFile) loadedUnit(v *node) string {
	v = tsUnwrap(v)
	if unit := tf.misreadLoad(v); unit != "" {
		return unit
	}
	unit := tf.dynamicImport(v)
	if unit == "" && v != nil && v.Kind() == "call_expression" {
		if h, ok := tf.helper(tf.f.field(v, "function"), v); ok {
			unit = h.unit
		}
	}
	return unit
}

// loaderFn is the one function of a module that value, a call of a loader, returns, or "".
func (tf *tsFile) loaderFn(value *node) string {
	v := tsUnwrap(value)
	if v == nil || v.Kind() != "call_expression" {
		return ""
	}
	h, _ := tf.helper(tf.f.field(v, "function"), v)
	return h.fn
}

// bindLoad records what pattern takes from value when value loads a module of the repository:
// the module object, or the names an object pattern takes from it.
func (tf *tsFile) bindLoad(pattern, value *node, modules, loaded map[string]string) {
	f := tf.f
	if v := tsUnwrap(value); v != nil && v.Kind() == "member_expression" && pattern != nil && pattern.Kind() == "identifier" {
		// (await import('./agg')).default names a function of the module
		if unit := tf.loadedUnit(v.ChildByFieldName("object")); unit != "" {
			loaded[f.text(pattern)] = tf.r.target(unit, f.field(v, "property"))
			return
		}
	}
	unit := tf.loadedUnit(value)
	if unit == "" || pattern == nil {
		return
	}
	switch pattern.Kind() {
	case "identifier":
		if fn := tf.loaderFn(value); fn != "" {
			loaded[f.text(pattern)] = fn // const fn = await load(), where load returns one function of a module
		} else {
			modules[f.text(pattern)] = unit
		}
	case "object_pattern":
		for _, p := range named(pattern) {
			switch p.Kind() {
			case "shorthand_property_identifier_pattern":
				loaded[f.text(p)] = tf.r.target(unit, f.text(p))
			case "pair_pattern":
				loaded[f.field(p, "value")] = tf.r.target(unit, f.field(p, "key"))
			}
		}
	}
}

// misreadLoad returns the file loaded by await vi.importActual<T>('./m'), which the grammar reads as
// comparisons, (await vi.importActual) < T > ('./m'), or "".
func (tf *tsFile) misreadLoad(v *node) string {
	f := tf.f
	if v == nil || v.Kind() != "binary_expression" || f.field(v, "operator") != ">" {
		return ""
	}
	left, spec := v.ChildByFieldName("left"), v.ChildByFieldName("right")
	if left == nil || left.Kind() != "binary_expression" || f.field(left, "operator") != "<" || spec == nil ||
		spec.Kind() != "parenthesized_expression" || spec.NamedChildCount() != 1 || spec.NamedChild(0).Kind() != "string" {
		return ""
	}
	if !tf.awaitsLoader(left.ChildByFieldName("left")) {
		return ""
	}
	if p, kind := tf.r.project.resolve(f.path, unquote(f.text(spec.NamedChild(0)))); kind == tsFound {
		return p
	}
	return ""
}

// awaitsLoader reports whether an expression awaits a loader: await vi.importActual.
func (tf *tsFile) awaitsLoader(n *node) bool {
	return n != nil && n.Kind() == "await_expression" && n.NamedChildCount() == 1 && tsLoaders[tf.f.text(n.NamedChild(0))]
}

// tsUnwrap is the expression under await, parentheses, and type and non-null assertions.
func tsUnwrap(v *node) *node {
	for v != nil {
		switch v.Kind() {
		case "await_expression", "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression":
			v = v.NamedChild(0)
		default:
			return v
		}
	}
	return v
}

// objectHelpers records the functions an object of the file holds, as helpers named obj.key:
// const helpers = { twice: (n) => double(n), build() { return new Store() } }.
func (tf *tsFile) objectHelpers(obj string, o *node) {
	f := tf.f
	for _, m := range named(o) {
		key, body := "", (*node)(nil)
		switch m.Kind() {
		case "pair":
			if v := m.ChildByFieldName("value"); v != nil && (v.Kind() == "arrow_function" || v.Kind() == "function_expression") {
				key, body = f.field(m, "key"), v.ChildByFieldName("body")
			}
		case "method_definition":
			key, body = f.field(m, "name"), m.ChildByFieldName("body")
		}
		if key != "" && body != nil {
			tf.helpers[obj+"."+key] = append(tf.helpers[obj+"."+key], tsHelper{body: body, scope: tsBlock(o)})
		}
	}
}

// bindOuter types the variables declared outside the tests: let store: Store, let store = new
// Store(), or store = new Store() in a beforeEach. A test that calls store.add() calls Store.add.
func (tf *tsFile) bindOuter() {
	f := tf.f
	note := func(name, class string) {
		if name == "" || class == "" {
			return
		}
		if had, ok := tf.outer[name]; ok && had != class {
			class = ""
		}
		tf.outer[name] = class
	}
	walk(f.root, func(n *node) bool {
		switch n.Kind() {
		case "variable_declarator":
			name := f.field(n, "name")
			if v := n.ChildByFieldName("value"); v != nil && v.Kind() == "new_expression" {
				note(name, tf.names[f.field(v, "constructor")])
			} else if typ := n.ChildByFieldName("type"); typ != nil {
				note(name, tf.names[tsTypeName(f.text(typ))])
			}
		case "assignment_expression":
			if r := n.ChildByFieldName("right"); r != nil && r.Kind() == "new_expression" {
				note(f.field(n, "left"), tf.names[f.field(r, "constructor")])
			}
		}
		return true
	})
}

// outerVars is a test's own copy of the typed outer variables.
func (tf *tsFile) outerVars() map[string]string {
	out := map[string]string{}
	for name, class := range tf.outer {
		if class != "" {
			out[name] = class
		}
	}
	return out
}

// tsTypeName is the class a type annotation names: ": Store | undefined" -> Store.
func tsTypeName(t string) string {
	t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), ":"))
	if i := strings.IndexAny(t, "|<[&"); i >= 0 {
		t = t[:i]
	}
	return strings.TrimSpace(t)
}
