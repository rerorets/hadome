// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"slices"
	"strings"
)

// What a Python test takes from outside its body by name (docs/design/adapters-treesitter.md,
// "Tests"): the values at the top of its file, the rows of the parametrize tables of its decorators
// and its fixtures, and the modules it loads with importlib.

// bindValues records the names the file assigns once at its top, other than lambda helpers, and
// those of them that name functions of the repository: make = Store.make, or FNS = (append,
// remove). A name assigned twice is left out, since which value a test sees depends on the order.
func (pf *pyFile) bindValues() {
	f := pf.f
	var twice []string
	for _, n := range named(f.root) {
		as := n.NamedChild(0)
		if n.Kind() != "expression_statement" || as == nil || as.Kind() != "assignment" {
			continue
		}
		left, right := as.ChildByFieldName("left"), as.ChildByFieldName("right")
		if left == nil || left.Kind() != "identifier" || right == nil || right.Kind() == "lambda" {
			continue
		}
		name := f.text(left)
		if _, ok := pf.values[name]; ok {
			twice = append(twice, name)
		}
		pf.values[name] = right
		if mod := pf.importModule(right, pf.spaces); mod != "" {
			pf.spaces[name] = mod
		}
	}
	for _, name := range twice {
		delete(pf.values, name)
	}
	for name, v := range pf.values {
		if refs := pf.refs(v); len(refs) > 0 {
			pf.aliases[name] = refs
		}
	}
}

// ref names the function, class or method of the repository an expression names without calling
// it: append, Store.make, or store.append of an imported module; "" for anything else.
func (pf *pyFile) ref(n *node) string {
	f := pf.f
	switch n.Kind() {
	case "identifier":
		return pf.names[f.text(n)]
	case "attribute":
		obj, attr := n.ChildByFieldName("object"), f.field(n, "attribute")
		if obj.Kind() != "identifier" {
			return ""
		}
		if mod, ok := pf.spaces[f.text(obj)]; ok {
			return mod + "." + attr
		}
		if owner, ok := pf.names[f.text(obj)]; ok && !pf.r.kinds.importedValue(f.path, f.text(obj)).outside {
			return owner + "." + attr
		}
	}
	return ""
}

// refs are the functions of the repository a value names: itself, or the elements of a list, a
// tuple or a set written in place.
func (pf *pyFile) refs(v *node) []string {
	if r := pf.ref(v); r != "" {
		return []string{r}
	}
	var out []string
	switch v.Kind() {
	case "list", "tuple", "set", "expression_list":
		for _, e := range named(v) {
			if r := pf.ref(e); r != "" && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// classAliases are the names a test class assigns in its body that name functions of the
// repository: FNS = (append, remove), or make = staticmethod(Store.make). A test reaches them as
// self.FNS or as the class's attribute.
func (pf *pyFile) classAliases(class *node) map[string][]string {
	if class == nil {
		return nil
	}
	f := pf.f
	out := map[string][]string{}
	for _, n := range named(definition(class).ChildByFieldName("body")) {
		as := n.NamedChild(0)
		if n.Kind() != "expression_statement" || as == nil || as.Kind() != "assignment" {
			continue
		}
		left, right := as.ChildByFieldName("left"), as.ChildByFieldName("right")
		if left == nil || left.Kind() != "identifier" || right == nil {
			continue
		}
		if right.Kind() == "call" && f.field(right, "function") == "staticmethod" {
			if args := positional(right.ChildByFieldName("arguments")); len(args) == 1 {
				right = args[0]
			}
		}
		if refs := pf.refs(right); len(refs) > 0 {
			out[f.text(left)] = refs
		}
	}
	return out
}

// classRows are the functions an attribute node of the test's class names: self.FNS, cls.FNS, or
// TestStore.FNS.
func (w *pyWalk) classRows(attr *node) ([]string, bool) {
	f := w.pf.f
	obj := f.field(attr, "object")
	if obj != "self" && obj != "cls" && obj != w.className {
		return nil, false
	}
	rows, ok := w.classAliases[f.field(attr, "attribute")]
	return rows, ok
}

// useValue walks the value a name at the top of the file was assigned, the first time the test uses
// it: what the value calls runs for the test (shared = create_store()), and what it names is read.
func (w *pyWalk) useValue(name string) {
	v, ok := w.pf.values[name]
	if !ok || w.locals[name] || w.used[name] {
		return
	}
	w.used[name] = true
	w.walk(v)
}

// rowsOf are the functions a name the test calls holds: a parameter or loop variable bound to the
// rows of a table, or a name at the top of the file that names them. ok is false for any other name.
func (w *pyWalk) rowsOf(name string) ([]string, bool) {
	if rows, ok := w.rows[name]; ok {
		return rows, true
	}
	if rows, ok := w.pf.aliases[name]; ok && !w.locals[name] {
		return rows, true
	}
	return nil, false
}

// loopRows binds a loop variable to the functions of what the loop takes it out of: for fn in FNS,
// or for fn in (append, remove).
func (w *pyWalk) loopRows(left, right *node) {
	if left == nil || left.Kind() != "identifier" || right == nil {
		return
	}
	var rows []string
	switch right.Kind() {
	case "identifier":
		rows, _ = w.rowsOf(w.pf.f.text(right))
	case "attribute":
		rows, _ = w.classRows(right)
	default:
		rows = w.pf.refs(right)
	}
	if len(rows) > 0 {
		w.rows[w.pf.f.text(left)] = rows
	}
}

// pyTable is the table of a parametrize decorator, or of a fixture's params: the names it binds and
// its rows. rows is nil when the table is not written as a list or a tuple, here or at the top of the
// file.
type pyTable struct {
	names []string
	at    *node // the table as the decorator writes it, walked with the test
	rows  []*node
	read  bool
}

// parametrize reads a @pytest.mark.parametrize decorator: its argument names and its table. Any other
// decorator has an empty table, which binds nothing.
func (pf *pyFile) parametrize(dec *node) pyTable {
	f := pf.f
	e := dec.NamedChild(0)
	if e == nil || e.Kind() != "call" || !strings.HasSuffix(f.field(e, "function"), "mark.parametrize") {
		return pyTable{}
	}
	names, values := pf.parametrizeArgs(e.ChildByFieldName("arguments"))
	if names == nil || values == nil {
		return pyTable{}
	}
	t := pf.table(values)
	switch names.Kind() {
	case "string":
		for _, n := range strings.Split(unquote(f.text(names)), ",") {
			t.names = append(t.names, strings.TrimSpace(n))
		}
	case "tuple", "list":
		for _, n := range named(names) {
			t.names = append(t.names, unquote(f.text(n)))
		}
	}
	return t
}

// parametrizeArgs are the argument names and the table of parametrize, by keyword or by position.
func (pf *pyFile) parametrizeArgs(args *node) (names, values *node) {
	pos := 0
	for _, a := range arguments(args) {
		keyword := a.Kind() == "keyword_argument"
		switch {
		case keyword && pf.f.field(a, "name") == "argnames":
			names = a.ChildByFieldName("value")
		case keyword && pf.f.field(a, "name") == "argvalues":
			values = a.ChildByFieldName("value")
		case !keyword && pos == 0:
			names, pos = a, 1
		case !keyword && pos == 1:
			values, pos = a, 2
		}
	}
	return names, values
}

// table reads the rows of a table written in place or held by a name at the top of the file.
func (pf *pyFile) table(values *node) pyTable {
	t := pyTable{at: values}
	v := values
	if v.Kind() == "identifier" {
		v = pf.values[pf.f.text(v)]
	}
	if v != nil && (v.Kind() == "list" || v.Kind() == "tuple") {
		t.rows, t.read = named(v), true
	}
	return t
}

// bindTable binds the walker's names to the functions of the repository the rows of a table hold in
// their positions. A row of several names is a tuple or a list, or pytest.param(…) of the values.
// A name of a table that cannot be read holds what hadome cannot identify.
func (w *pyWalk) bindTable(t pyTable) {
	f := w.pf.f
	for _, name := range t.names {
		if !t.read {
			w.opaque[name] = true
		}
	}
	for _, row := range t.rows {
		cells := []*node{row}
		switch {
		case row.Kind() == "call" && strings.HasSuffix(f.field(row, "function"), "param"):
			cells = positional(row.ChildByFieldName("arguments"))
		case len(t.names) > 1 && (row.Kind() == "tuple" || row.Kind() == "list"):
			cells = named(row)
		}
		for i := 0; i < len(t.names) && i < len(cells); i++ {
			if r := w.pf.ref(cells[i]); r != "" && !slices.Contains(w.rows[t.names[i]], r) {
				w.rows[t.names[i]] = append(w.rows[t.names[i]], r)
			}
		}
	}
}

// tables reads the parametrize decorators of a test and of its class, and walks their tables with
// the test: they run with it, so the calls in their lambdas are the test's.
func (w *pyWalk) tables(decorated ...*node) {
	for _, d := range decorated {
		if d == nil || d.Kind() != "decorated_definition" {
			continue
		}
		for _, dec := range named(d) {
			if dec.Kind() == "decorator" {
				t := w.pf.parametrize(dec)
				w.walk(t.at)
				w.bindTable(t)
			}
		}
	}
}

// fixtureTable binds a parameter of the test to the rows of the params of the fixture it names, when
// the fixture returns or yields request.param: @pytest.fixture(params=[append, remove]). The table
// runs with the test.
func (w *pyWalk) fixtureTable(name string) {
	owner, def := w.pf.fixtureDef(name)
	if def == nil || def.Parent() == nil || def.Parent().Kind() != "decorated_definition" {
		return
	}
	of := owner.f
	var params *node
	for _, dec := range named(def.Parent()) {
		e := dec.NamedChild(0)
		if dec.Kind() != "decorator" || e == nil || e.Kind() != "call" || !strings.Contains(of.field(e, "function"), "fixture") {
			continue
		}
		for _, a := range arguments(e.ChildByFieldName("arguments")) {
			if a.Kind() == "keyword_argument" && of.field(a, "name") == "params" {
				params = a.ChildByFieldName("value")
			}
		}
	}
	if params == nil || !returnsParam(of, def.ChildByFieldName("body")) {
		return
	}
	w.in(owner, func(sub *pyWalk) {
		t := owner.table(params)
		t.names = []string{name}
		sub.walk(t.at)
		sub.bindTable(t)
		w.rows[name], w.opaque[name] = sub.rows[name], sub.opaque[name]
	})
}

// returnsParam reports whether a fixture's body returns or yields request.param.
func returnsParam(f *file, body *node) bool {
	found := false
	walk(body, func(n *node) bool {
		if n.Kind() == "function_definition" || n.Kind() == "lambda" {
			return false
		}
		if n.Kind() == "return_statement" || n.Kind() == "yield" {
			if v := value(n); v != nil && f.text(v) == "request.param" {
				found = true
			}
		}
		return !found
	})
	return found
}

// importModule is the module of the repository a value loads by name: importlib.import_module("a.b"),
// or importlib.reload(m) of a module already named, given the names spaces holds; "" for anything
// else.
func (pf *pyFile) importModule(v *node, spaces map[string]string) string {
	f := pf.f
	if v == nil || v.Kind() != "call" {
		return ""
	}
	args := positional(v.ChildByFieldName("arguments"))
	if len(args) != 1 {
		return ""
	}
	switch fn := f.field(v, "function"); {
	case pf.importlib(fn, "import_module") && args[0].Kind() == "string":
		if mod, _, ok := pf.r.resolve(f.path, unquote(f.text(args[0]))); ok {
			return mod
		}
	case pf.importlib(fn, "reload") && args[0].Kind() == "identifier":
		if mod, ok := spaces[f.text(args[0])]; ok {
			return mod
		}
		return pf.spaces[f.text(args[0])]
	case pf.importlib(fn, "reload"):
		return pf.importModule(args[0], spaces)
	}
	return ""
}

// importlib reports whether a callee is the function name of importlib: importlib.name, or name
// imported from it.
func (pf *pyFile) importlib(callee, name string) bool {
	return callee == "importlib."+name || pf.fromImportlib[callee] == name
}
