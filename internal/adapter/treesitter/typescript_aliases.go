// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "slices"

// What a variable declared outside a TypeScript test names (docs/design/adapters-treesitter.md,
// "Values at the top of the file"): const build = Store.build, or const FNS = [append, remove].
// Calling the variable, or an element a loop takes out of it, calls each function.

// tsAlias is the functions of the repository a variable names, and the program or describe body
// that declares it: only the tests in it see the variable.
type tsAlias struct {
	targets []string
	scope   *node
}

// bindAliases records the variables declared outside the tests whose initial value names functions
// of the repository, unless something else is assigned to them in the same scope.
func (tf *tsFile) bindAliases() {
	for name, setups := range tf.setups {
		for _, st := range setups {
			if !tsInitial(st.node) || tf.reassigned(name, st.scope) {
				continue
			}
			if refs := tf.refs(st.node); len(refs) > 0 {
				tf.aliases[name] = append(tf.aliases[name], tsAlias{refs, st.scope})
			}
		}
	}
}

// tsInitial reports whether a node is the initial value of a declaration.
func tsInitial(n *node) bool {
	p := n.Parent()
	return p != nil && p.Kind() == "variable_declarator" && isField(p, "value", n)
}

// reassigned reports whether a name declared outside the tests is assigned in the scope as well.
func (tf *tsFile) reassigned(name string, scope *node) bool {
	for _, st := range tf.setups[name] {
		if p := st.node.Parent(); st.scope == scope && p != nil && p.Kind() == "assignment_expression" {
			return true
		}
	}
	return false
}

// ref names the function or class of the repository an expression names without calling it:
// append, Store.build, or store.append of a namespace import; "" for anything else.
func (tf *tsFile) ref(n *node) string {
	f := tf.f
	n = tsUnwrap(n)
	if n == nil {
		return ""
	}
	switch n.Kind() {
	case "identifier", "shorthand_property_identifier":
		return tf.names[f.text(n)]
	case "member_expression":
		obj, prop := tsUnwrap(n.ChildByFieldName("object")), f.field(n, "property")
		if obj == nil || obj.Kind() != "identifier" {
			return ""
		}
		if p, ok := tf.spaces[f.text(obj)]; ok {
			return tf.r.target(p, prop)
		}
		if owner, ok := tf.names[f.text(obj)]; ok {
			switch k := tf.r.kinds.importedValue(f.path, f.text(obj)); {
			case k.repo != "":
				return k.repo + "." + prop // export const api = new Api(): api.get is Api.get
			case !k.known():
				return owner + "." + prop
			}
		}
	}
	return ""
}

// refs are the functions of the repository a value names: itself, or the elements of an array
// written in place.
func (tf *tsFile) refs(v *node) []string {
	if r := tf.ref(v); r != "" {
		return []string{r}
	}
	var out []string
	if v = tsUnwrap(v); v != nil && v.Kind() == "array" {
		for _, e := range arguments(v) {
			if r := tf.ref(e); r != "" && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	return out
}

// alias is what a variable declared outside the test names, when the test sees it.
func (w *tsWalk) alias(name string) []string {
	if w.locals[name] {
		return nil
	}
	for _, a := range w.tf.aliases[name] {
		if w.inScope(a.scope) {
			return a.targets
		}
	}
	return nil
}

// loopRows binds the variable of a for…of loop to the functions what it loops over names: for
// (const fn of FNS), or for (const fn of [append, remove]).
func (w *tsWalk) loopRows(n *node) {
	left, right := n.ChildByFieldName("left"), tsUnwrap(n.ChildByFieldName("right"))
	if left == nil || left.Kind() != "identifier" || right == nil {
		return
	}
	var rows []string
	switch right.Kind() {
	case "identifier":
		if r, ok := w.rows[w.tf.f.text(right)]; ok {
			rows = r
		} else {
			rows = w.alias(w.tf.f.text(right))
		}
	case "array":
		rows = w.tf.refs(right)
	}
	if len(rows) > 0 {
		w.rows[w.tf.f.text(left)] = rows
	}
}

// tableArray is the array a table of .each is written as: in place, or held by a variable declared
// outside the tests whose only value it is, in a scope that holds the declaration of the table;
// nil for anything else.
func (tf *tsFile) tableArray(table *node) *node {
	args := arguments(table)
	if table == nil || table.Kind() != "arguments" || len(args) != 1 {
		return nil
	}
	switch a := tsUnwrap(args[0]); {
	case a == nil:
	case a.Kind() == "array":
		return a
	case a.Kind() == "identifier":
		if v := tsUnwrap(tf.constValue(a)); v != nil && v.Kind() == "array" {
			return v
		}
	}
	return nil
}
