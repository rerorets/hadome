// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// What a Rust test takes from outside its body by name, and what it runs from outside the code
// (docs/design/adapters-treesitter.md, "Tests"): the constants and statics of its module, the cases
// of rstest and test-case, the browser drivers, and the repository's binaries it runs.

// rustPath matches a path written as a cell of an attribute: append, or store::Store::build.
var rustPath = regexp.MustCompile(`^[A-Za-z_]\w*(::[A-Za-z_]\w*)*$`)

// rustDrivers are the crates that drive a browser: a test that calls into one drives the
// application from outside.
var rustDrivers = set("thirtyfour", "fantoccini")

// bindValues records the constants and statics a test module declares, by their value, and those of
// them that name functions of the repository: const FNS: [fn(i32) -> i32; 2] = [append, remove].
func (sc *rustScope) bindValues(body *node) {
	f := sc.f
	for _, c := range named(body) {
		if c.Kind() != "const_item" && c.Kind() != "static_item" {
			continue
		}
		v := c.ChildByFieldName("value")
		if v == nil {
			continue
		}
		name := f.field(c, "name")
		sc.values[name] = v
		if refs := sc.refs(v); len(refs) > 0 {
			sc.aliases[name] = refs
		}
	}
}

// ref names the function of the repository an expression names without calling it: append, or
// Store::build; "" for anything else.
func (sc *rustScope) ref(n *node) string {
	return sc.pathRef(sc.f.text(n))
}

// pathRef names the function of the repository a path names.
func (sc *rustScope) pathRef(p string) string {
	p = strings.TrimSpace(p)
	if !rustPath.MatchString(p) {
		return ""
	}
	i := strings.LastIndex(p, "::")
	if i < 0 {
		return sc.names[p]
	}
	w := &rustWalk{sc: sc}
	return w.scoped(p[:i], p[i+2:])
}

// refs are the functions of the repository a value names: itself, or the elements of an array or a
// vec![] written in place.
func (sc *rustScope) refs(v *node) []string {
	if r := sc.ref(v); r != "" {
		return []string{r}
	}
	var cells []string
	switch v.Kind() {
	case "array_expression":
		for _, e := range named(v) {
			cells = append(cells, sc.f.text(e))
		}
	case "macro_invocation":
		if sc.f.field(v, "macro") == "vec" {
			for _, args := range named(v) {
				if args.Kind() == "token_tree" {
					for _, cell := range rustCells(sc.f, args) {
						cells = append(cells, cell)
					}
				}
			}
		}
	}
	var out []string
	for _, c := range cells {
		if r := sc.pathRef(c); r != "" && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// useValue walks the value of a constant or static of the module the first time the test uses it.
func (w *rustWalk) useValue(name string) {
	v, ok := w.sc.values[name]
	if !ok || w.locals[name] || w.used[name] {
		return
	}
	w.used[name] = true
	w.walk(v)
}

// rowsOf are the functions a name the test calls holds: a parameter or loop variable bound to the
// rows of a table, or a constant or static of the module that names them.
func (w *rustWalk) rowsOf(name string) ([]string, bool) {
	if rows, ok := w.rows[name]; ok {
		return rows, true
	}
	if rows, ok := w.sc.aliases[name]; ok && !w.locals[name] {
		return rows, true
	}
	return nil, false
}

// loopRows binds the variable of a for loop to the functions what it loops over names: for f in
// FNS, or for f in FNS.iter().
func (w *rustWalk) loopRows(pattern, value *node) {
	f := w.sc.f
	if pattern == nil || pattern.Kind() != "identifier" || value == nil {
		return
	}
	for value.Kind() == "call_expression" || value.Kind() == "reference_expression" {
		if value.Kind() == "reference_expression" {
			value = value.ChildByFieldName("value")
			continue
		}
		fn := value.ChildByFieldName("function")
		if fn == nil || fn.Kind() != "field_expression" || !rustIterators[f.field(fn, "field")] {
			return
		}
		value = fn.ChildByFieldName("value")
	}
	var rows []string
	if value.Kind() == "identifier" {
		rows, _ = w.rowsOf(f.text(value))
	} else {
		rows = w.sc.refs(value)
	}
	if len(rows) > 0 {
		w.rows[f.text(pattern)] = rows
	}
}

// drives reports whether a call reaches into a crate that drives a browser: WebDriver::new of
// thirtyfour, or ClientBuilder of fantoccini.
func (w *rustWalk) drives(callee string) bool {
	root := strings.SplitN(strings.SplitN(callee, "::", 2)[0], ".", 2)[0]
	return rustDrivers[root] || w.sc.drivers[root]
}

// process reads a call that starts a binary of the crate: Command::new(env!("CARGO_BIN_EXE_tool")),
// or assert_cmd's Command::cargo_bin("tool") and cargo_bin!("tool"). It calls that binary's main.
// A binary hadome cannot name, or cannot find, is a call it cannot identify. It reports whether the
// call started one.
func (w *rustWalk) process(n *node) bool {
	f := w.sc.f
	callee := f.text(n.ChildByFieldName("function"))
	args := named(n.ChildByFieldName("arguments"))
	var bin *node
	switch {
	case strings.HasSuffix(callee, "Command::cargo_bin") && len(args) == 1:
		bin = args[0]
	case strings.HasSuffix(callee, "Command::new") && len(args) == 1 && args[0].Kind() == "macro_invocation":
		macro := f.field(args[0], "macro")
		switch macro[strings.LastIndex(macro, ":")+1:] {
		case "env":
			name := rustMacroString(f, args[0])
			if !strings.HasPrefix(name, "CARGO_BIN_EXE_") {
				return false
			}
			w.bin(strings.TrimPrefix(name, "CARGO_BIN_EXE_"))
			return true
		case "cargo_bin":
			bin = args[0]
		default:
			return false
		}
	default:
		return false
	}
	name := ""
	switch bin.Kind() {
	case "macro_invocation":
		name = rustMacroString(f, bin)
	case "string_literal":
		name = unquote(f.text(bin))
	}
	w.bin(name)
	return true
}

// rustMacroString is the one string a macro is given: env!("NAME"); "" when it is given anything
// else.
func rustMacroString(f *file, m *node) string {
	for _, c := range named(m) {
		if c.Kind() == "token_tree" && c.NamedChildCount() == 1 && c.NamedChild(0).Kind() == "string_literal" {
			return unquote(f.text(c.NamedChild(0)))
		}
	}
	return ""
}

// bin counts a call of the main of the crate's binary of a name: src/bin/<name>.rs,
// src/bin/<name>/main.rs, or src/main.rs for the package's own name. A binary of no name ("") is
// one hadome cannot name.
func (w *rustWalk) bin(name string) {
	r := w.sc.r
	if name != "" {
		for d := path.Dir(w.sc.f.path); ; d = path.Dir(d) {
			if r.crates[d] {
				src := path.Join(d, "src")
				units := []string{path.Join(src, "bin", name)} // src/bin/<name>.rs or src/bin/<name>/main.rs
				if strings.ReplaceAll(name, "-", "_") == r.names[d] {
					units = append(units, src)
				}
				for _, u := range units {
					if slices.Contains(r.defs[u], "main") {
						w.t.call(u+".main", nil)
						return
					}
				}
				break
			}
			if d == "." || d == "/" {
				break
			}
		}
	}
	w.t.test.Unresolved++
}
