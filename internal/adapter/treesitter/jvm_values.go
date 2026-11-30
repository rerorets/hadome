// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"slices"
	"strings"
)

// What a Java or Kotlin test takes from outside its body by name (docs/design/adapters-treesitter.md,
// "Values at the top of the file"): the fields and top-level values that hold references to the
// product's methods, and the names bound to them by a loop or by the rows of a table.

var (
	// jvmFunctional are the methods that call what a functional interface holds: f.applyAsInt(1)
	// calls the method f refers to. invoke is Kotlin's.
	jvmFunctional = set("apply", "applyAsInt", "applyAsLong", "applyAsDouble", "accept", "get", "getAsInt",
		"getAsLong", "getAsDouble", "getAsBoolean", "test", "run", "call", "invoke")
	// jvmLists build a list, an array or a stream of their arguments, and jvmRows a row of a
	// parameterized test's arguments.
	jvmLists = set("List.of", "Set.of", "Stream.of", "Arrays.asList", "Arrays.stream", "listOf", "setOf", "arrayOf",
		"mutableListOf", "sequenceOf", "streamOf")
	jvmRows = set("Arguments.of", "Arguments.arguments", "arguments", "argumentSet", "Arguments.argumentSet")
)

// ref names the method of the product a method reference names (Store::append, ::top), or "" for
// anything else, a lambda among them, whose calls are counted where it is written.
func (jf *jvmFile) ref(n *node) string {
	f := jf.f
	for n != nil && (n.Kind() == "cast_expression" || n.Kind() == "parenthesized_expression" || n.Kind() == "as_expression") {
		if v := n.ChildByFieldName("value"); v != nil {
			n = v
		} else {
			n = n.NamedChild(n.NamedChildCount() - 1)
			if n != nil && n.Kind() == "user_type" { // Kotlin: x as T
				n = n.Parent().NamedChild(0)
			}
		}
	}
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "method_reference", "navigation_expression", "callable_reference":
		text := strings.Join(strings.Fields(f.text(n)), "")
		owner, name, ok := strings.Cut(text, "::")
		if !ok || strings.Contains(name, ":") {
			return ""
		}
		if owner == "" {
			return jf.names[name]
		}
		if class := jf.names[owner]; class != "" {
			return class + "." + name
		}
	}
	return ""
}

// refs are the methods of the product a value refers to: itself, or the arguments of a list built
// in place (List.of(Store::append, Store::remove), listOf(Box::append)).
func (jf *jvmFile) refs(v *node) []string {
	if r := jf.ref(v); r != "" {
		return []string{r}
	}
	var out []string
	if callee, args := jf.callOf(v); jvmLists[callee] {
		for _, a := range args {
			if r := jf.ref(a); r != "" && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// callOf reads a call written in Java or Kotlin: what it calls, as written, and its arguments.
func (jf *jvmFile) callOf(n *node) (string, []*node) {
	f := jf.f
	if n == nil {
		return "", nil
	}
	switch n.Kind() {
	case "method_invocation":
		callee := f.field(n, "name")
		if obj := n.ChildByFieldName("object"); obj != nil {
			callee = f.text(obj) + "." + callee
		}
		return callee, arguments(n.ChildByFieldName("arguments"))
	case "call_expression":
		var args []*node
		for _, c := range named(n) {
			switch c.Kind() {
			case "value_arguments":
				for _, a := range arguments(c) {
					if v := ktArgumentValue(a); v != nil {
						args = append(args, v)
					}
				}
			case "annotated_lambda":
				args = append(args, c)
			}
		}
		return strings.Join(strings.Fields(f.text(n.NamedChild(0))), ""), args
	}
	return "", nil
}

// extension is the product's top-level Kotlin function of a name the file sees, which a call on a
// value that is not of the product's class names when it is an extension function
// (channel.awaitItem(), emptyChannel().takeItem()); "" for none, and in Java.
func (jf *jvmFile) extension(name string) string {
	if jf.kt == nil {
		return ""
	}
	if tg := jf.names[name]; tg != "" && strings.Contains(tg, ".") && slices.Contains(jf.kt.functions[packageOf(tg)], lastElem(tg)) {
		return tg
	}
	return ""
}

// noteAlias records a field or a top-level value whose initializer refers to methods of the product.
func (jf *jvmFile) noteAlias(name string, init *node) {
	if name == "" || init == nil {
		return
	}
	if refs := jf.refs(init); len(refs) > 0 {
		if jf.aliases == nil {
			jf.aliases = map[string][]string{}
		}
		jf.aliases[name] = refs
	}
}

// rowsOf are the methods a call of name on obj ("" for a bare call) runs when what it calls holds
// references to the product's methods: a parameter or a loop variable bound to the rows of a table,
// or a field or top-level value that refers to them, called by its functional method (f.applyAsInt(1))
// or, in Kotlin, as a function (f(1)).
func (w *jvmWalk) rowsOf(obj, name string) ([]string, bool) {
	holder := name
	if obj != "" {
		if !jvmFunctional[name] {
			return nil, false
		}
		holder = obj
	}
	if rows, ok := w.rows[holder]; ok {
		return rows, true
	}
	if rows, ok := w.jf.aliases[holder]; ok && !w.locals[holder] {
		return rows, true
	}
	return nil, false
}

// callRows records a call of each method a name holds, or an unresolved call for what a table
// hadome cannot read holds ("").
func (w *jvmWalk) callRows(rows []string, args []*node) {
	for _, r := range rows {
		if r == "" {
			w.t.test.Unresolved++
		} else {
			w.t.call(r, scopeArg(w.jf.j.scopes, r, args))
		}
	}
}

// loopRows binds the variable of a loop to the methods what it goes through refers to.
func (w *jvmWalk) loopRows(name string, over *node) {
	if over == nil || name == "" {
		return
	}
	text := w.jf.f.text(over)
	var rows []string
	if r, ok := w.rows[text]; ok {
		rows = r
	} else if r, ok := w.jf.aliases[text]; ok && !w.locals[text] {
		rows = r
	} else {
		rows = w.jf.refs(over)
	}
	if len(rows) > 0 {
		w.rows[name] = rows
	}
}
