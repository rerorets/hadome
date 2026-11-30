// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"slices"
	"strings"
)

// The rows of a parameterized Java or Kotlin test (docs/design/adapters-treesitter.md,
// "Parameterized tables"): the method @MethodSource names, or the field @FieldSource names, and the
// test's parameters they bind.

// sources binds the parameters of a parameterized test to the rows of its @MethodSource or
// @FieldSource: a method of the test's class (by name, or the test's own name when the annotation
// names none) or a field of it, whose value is a list, an array or a stream built in place of rows
// (Arguments.of(…) of several values, or one value). The method or field runs with the test, so the
// calls in its lambdas are the test's. The parameters of a source hadome cannot read hold "".
func (w *jvmWalk) sources(test *node, anns map[string]*node, params []string, follow func(*node)) {
	f := w.jf.f
	for kind, a := range anns {
		if kind != "MethodSource" && kind != "FieldSource" {
			continue
		}
		names := annotationStrings(f, a)
		if len(names) == 0 && kind == "MethodSource" {
			names = []string{f.field(test, "name")}
		}
		for _, name := range names {
			var value *node
			switch {
			case strings.ContainsAny(name, "#."):
			case kind == "MethodSource":
				if body := w.jf.sourceMethod(test, name); body != nil {
					w.walking[name] = true
					follow(body)
					delete(w.walking, name)
					value = returned(body)
				}
			default:
				if init := w.jf.fieldInit(test, name); init != nil {
					follow(init)
					value = init
				}
			}
			w.bindSource(value, params)
		}
	}
}

// bindSource binds the parameters to the rows of a source's value, or to "" when it cannot be read.
func (w *jvmWalk) bindSource(value *node, params []string) {
	callee, rows := w.jf.callOf(value)
	if !jvmLists[callee] {
		for _, p := range params {
			w.rows[p] = append(w.rows[p], "")
		}
		return
	}
	for _, row := range rows {
		cells := []*node{row}
		if c, args := w.jf.callOf(row); jvmRows[c] {
			cells = args
		}
		for i := 0; i < len(params) && i < len(cells); i++ {
			if r := w.jf.ref(cells[i]); r != "" && !slices.Contains(w.rows[params[i]], r) {
				w.rows[params[i]] = append(w.rows[params[i]], r)
			}
		}
	}
}

// returned is what the body of a source method returns: its expression body, or the value of its
// last return.
func returned(body *node) *node {
	if body.Kind() == "function_body" && body.NamedChildCount() == 1 && body.NamedChild(0).Kind() != "block" {
		return body.NamedChild(0) // Kotlin: fun cases() = listOf(…)
	}
	var out *node
	walk(body, func(n *node) bool {
		switch n.Kind() {
		case "return_statement":
			out = value(n)
		case "jump_expression":
			if n.NamedChildCount() > 0 {
				out = n.NamedChild(n.NamedChildCount() - 1)
			}
		case "lambda_expression", "lambda_literal", "class_body":
			return false
		}
		return true
	})
	return out
}

// annotationStrings are the strings an annotation is given: @MethodSource("cases") or
// @MethodSource({"a", "b"}).
func annotationStrings(f *file, a *node) []string {
	var out []string
	walk(a, func(x *node) bool {
		if x.Kind() == "string_literal" {
			out = append(out, unquote(f.text(x)))
			return false
		}
		return true
	})
	return out
}

// sourceMethod is the body of the method of a name that the class declaring the test method m
// holds, in Kotlin in its companion object too, other than m itself: @MethodSource names a factory
// that may share the test's name.
func (jf *jvmFile) sourceMethod(m *node, name string) *node {
	f := jf.f
	var out *node
	for body := m.Parent(); body != nil; body = body.Parent() {
		if body.Kind() != "class_body" {
			continue
		}
		walk(body, func(n *node) bool {
			switch n.Kind() {
			case "method_declaration":
				if n != m && f.field(n, "name") == name && out == nil {
					out = n.ChildByFieldName("body")
				}
				return false
			case "function_declaration":
				if n != m && f.field(n, "name") == name && out == nil {
					out = ktBody(n)
				}
				return false
			case "class_declaration", "object_declaration":
				return false
			}
			return true
		})
		return out
	}
	return nil
}

// fieldInit is the initializer of a field of the class that declares the test method m: one in the
// body that holds m.
func (jf *jvmFile) fieldInit(m *node, name string) *node {
	f := jf.f
	var out *node
	walk(m.Parent(), func(n *node) bool {
		switch n.Kind() {
		case "variable_declarator":
			if f.field(n, "name") == name && n.Parent().Kind() == "field_declaration" {
				out = n.ChildByFieldName("value")
			}
		case "property_declaration":
			if pn, init := ktPropertyInit(f, n); pn == name {
				out = init
			}
			return false
		case "method_declaration", "function_declaration":
			return false
		}
		return out == nil
	})
	return out
}

// ktPropertyInit is the name of a Kotlin property and its initializer, nil for none.
func ktPropertyInit(f *file, n *node) (string, *node) {
	name := ""
	for _, c := range named(n) {
		switch {
		case c.Kind() == "variable_declaration":
			name = f.text(c.NamedChild(0))
		case name != "" && !strings.Contains(c.Kind(), "comment") && c.Kind() != "property_delegate" && c.Kind() != "getter" && c.Kind() != "setter":
			return name, c
		}
	}
	return name, nil
}

// testParams are the names of a test method's parameters, in order.
func testParams(f *file, m *node) []string {
	var out []string
	for _, c := range named(m) {
		switch c.Kind() {
		case "formal_parameters":
			for _, p := range named(c) {
				if p.Kind() == "formal_parameter" {
					out = append(out, f.field(p, "name"))
				}
			}
		case "function_value_parameters":
			for _, p := range named(c) {
				if p.Kind() == "parameter" && p.NamedChildCount() > 0 {
					out = append(out, f.text(p.NamedChild(0)))
				}
			}
		}
	}
	return out
}
