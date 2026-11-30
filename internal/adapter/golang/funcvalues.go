// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package golang

import (
	"go/ast"
	"slices"
)

// What function values and the tables written as literals hold (docs/design/adapters.md,
// "What a test takes from outside its body"). A table-driven test ranges over a slice of structs
// whose fields hold the functions it calls: tests := []struct{ run func(int) int }{{store.Append},
// {store.Remove}}, and then tc.run(1) calls both. The rows are read from the literal itself, so a
// table built by a function stays unknown.

// literal returns t, the type of a composite literal e, with what the literal holds: the cells of a
// struct, or the rows of a slice, an array or a map.
func (s scope) literal(t *vtype, e *ast.CompositeLit, depth int) *vtype {
	shape, in := t.shape()
	if shape == nil {
		shape, in = e.Type, s // []struct{…}{…} written in place; resolve leaves the literal type as is
	}
	held := s.held(shape, in, e, depth)
	if held == nil {
		return t
	}
	out := held.over(t)
	return out
}

// held is what a composite literal of the literal type shape (written in scope in) holds, or nil
// when it holds no function value.
func (s scope) held(shape ast.Expr, in scope, e *ast.CompositeLit, depth int) *vtype {
	switch x := shape.(type) {
	case *ast.StructType:
		return s.cellsOf(x, e, depth)
	case *ast.ArrayType:
		return s.rowsOf(x.Elt, in, e, depth)
	case *ast.MapType:
		return s.rowsOf(x.Value, in, e, depth)
	}
	return nil
}

// cellsOf reads the fields a struct literal sets, by key or by position.
func (s scope) cellsOf(st *ast.StructType, e *ast.CompositeLit, depth int) *vtype {
	var names []string
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			names = append(names, embeddedName(f.Type))
		}
		for _, n := range f.Names {
			names = append(names, n.Name)
		}
	}
	out := &vtype{cells: map[string]*vtype{}}
	for i, elt := range e.Elts {
		name, v := "", elt
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*ast.Ident); ok {
				name = k.Name
			}
			v = kv.Value
		} else if i < len(names) {
			name = names[i]
		}
		if c := s.cell(v, depth); name != "" && c != nil {
			out.cells[name] = c
		}
	}
	if len(out.cells) == 0 {
		return nil
	}
	return out
}

// rowsOf reads the elements of a slice, array or map literal whose elements are of type elt,
// written in scope in. An element whose type the literal leaves out ({store.Append} in a slice of
// structs) has that type.
func (s scope) rowsOf(elt ast.Expr, in scope, e *ast.CompositeLit, depth int) *vtype {
	rows := &vtype{}
	for _, x := range e.Elts {
		if kv, ok := x.(*ast.KeyValueExpr); ok {
			x = kv.Value
		}
		var c *vtype
		if lit, ok := x.(*ast.CompositeLit); ok && lit.Type == nil {
			t := in.resolve(elt)
			shape, at := t.shape()
			if shape == nil {
				shape, at = elt, in
			}
			c = s.held(shape, at, lit, depth) // a level of the literal itself, which ends; cell bounds names
		} else {
			c = s.cell(x, depth)
		}
		rows.merge(c)
	}
	if len(rows.fns) == 0 && rows.cells == nil && rows.rows == nil {
		return nil // function literals alone: their calls are counted where the table is walked
	}
	return &vtype{rows: rows}
}

// cell is what one value written in a literal holds: a function or method value, a function
// literal, or a literal holding more of them; nil for a value whose type is unknown.
func (s scope) cell(v ast.Expr, depth int) *vtype {
	if depth > maxDepth {
		return nil
	}
	t := s.valueTypeAt(v, depth+1)
	switch {
	case t == nil:
		return nil
	case t.method != "":
		return &vtype{fns: []string{t.method}}
	}
	// A cell that holds nothing is laid over the declared type (over) and leaves it as it is.
	return &vtype{fns: t.fns, lit: t.lit, cells: t.cells, rows: t.rows}
}

// merge adds what another row holds.
func (t *vtype) merge(o *vtype) {
	if o == nil {
		return
	}
	for _, f := range o.fns {
		if !slices.Contains(t.fns, f) {
			t.fns = append(t.fns, f)
		}
	}
	t.lit = t.lit || o.lit
	for name, c := range o.cells {
		if t.cells == nil {
			t.cells = map[string]*vtype{}
		}
		if t.cells[name] == nil {
			t.cells[name] = &vtype{}
		}
		t.cells[name].merge(c)
	}
	if o.rows != nil {
		if t.rows == nil {
			t.rows = &vtype{}
		}
		t.rows.merge(o.rows)
	}
}

// over returns base, the declared type, holding what h holds. base may be nil.
func (h *vtype) over(base *vtype) *vtype {
	out := &vtype{}
	if base != nil {
		c := *base
		out = &c
	}
	out.fns, out.lit, out.cells, out.rows = h.fns, h.lit, h.cells, h.rows
	return out
}

// holdsFunc reports whether a value holds a function the adapter can name or a function literal of
// a table.
func (t *vtype) holdsFunc() bool {
	return t != nil && (t.method != "" || len(t.fns) > 0 || t.lit)
}

// callValue counts a call of a value holding functions: a method value as the method, the functions
// of a table's rows each as called. A function literal of a table is counted where the table is
// walked, so calling it is no unresolved call.
func (w *walker) callValue(t *vtype, c *ast.CallExpr) {
	if t.method != "" {
		w.methodValueCall(t.method, c)
	}
	for _, id := range t.fns {
		w.record(id, c)
	}
}

// funcValue is what a name called as a function holds, when it is a variable holding functions:
// a local, or a package-level variable of the test package (var build = store.Store{}.Build).
func (w *walker) funcValue(name string) *vtype {
	t, ok := w.lookup(name)
	if !ok && w.testKey != "" {
		if d, isVar := w.idx.testVars[w.testKey+"."+name]; isVar {
			t, ok = d.typeAt(0), true
		}
	}
	if ok && t.holdsFunc() {
		return t
	}
	return nil
}

// useTestVar walks the initial value of a package-level variable of the test package the first time
// the test uses it: what the value calls runs for the test (var shared = store.New()), and a table
// written there holds the calls in its function literals. The value is read in its own file.
func (w *walker) useTestVar(n *ast.Ident) {
	if w.testKey == "" || w.fields[n] || w.shadowed(n.Name) {
		return
	}
	key := w.testKey + "." + n.Name
	d, ok := w.idx.testVars[key]
	if !ok || d.value == nil || w.usedVars[key] {
		return
	}
	w.usedVars[key] = true
	prevScope, prevPath, prevTexts := w.scope, w.curPath, w.noTexts
	w.scope, w.curPath, w.noTexts = d.in, d.path, true
	w.local = newBlock(nil)
	ast.Inspect(d.value, w.visit)
	w.scope, w.curPath, w.noTexts = prevScope, prevPath, prevTexts
}
