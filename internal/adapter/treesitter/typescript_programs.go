// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"path"
	"strings"
)

// What a TypeScript test runs from outside the code: the fixtures of Playwright that drive a
// browser, and the repository's scripts it runs in a child process (docs/design/adapters-treesitter.md,
// "Tools that drive the application from outside" and "Programs in a child process").

var (
	// tsProcessModules are the packages whose functions start a program.
	tsProcessModules = set("child_process", "node:child_process", "execa")
	// tsArgv are the functions given the program and then an array of its arguments, tsScripts those
	// given the script alone, and tsCommands those given a command line in one string.
	tsArgv     = set("execFile", "execFileSync", "spawn", "spawnSync", "execa", "execaSync")
	tsScripts  = set("fork", "execaNode")
	tsCommands = set("exec", "execSync", "execaCommand", "execaCommandSync")
	// tsRunners are the programs that run a script of JavaScript or TypeScript, and tsRunnerFlags
	// their flags written apart from their value.
	tsRunners     = set("node", "tsx", "ts-node", "bun")
	tsRunnerFlags = set("-r", "--require", "--import", "--loader", "--experimental-loader", "-C", "--conditions")
	// tsJoins join parts of a path.
	tsJoins = set("join", "resolve", "path.join", "path.resolve", "path.posix.join", "path.posix.resolve")
)

// bindProcess records the names an import of a package that starts programs binds: a function by
// its name (import { execFileSync } from 'node:child_process'), or the module, followed by a dot
// (import * as cp from 'node:child_process').
func (tf *tsFile) bindProcess(n *node, spec string) {
	if !tsProcessModules[spec] || n == nil {
		return
	}
	f := tf.f
	module := func(local string) { tf.processes[local+"."] = "" }
	switch n.Kind() {
	case "identifier":
		module(f.text(n))
		return
	case "object_pattern":
		for _, c := range named(n) {
			switch c.Kind() {
			case "shorthand_property_identifier_pattern":
				tf.processes[f.text(c)] = f.text(c)
			case "pair_pattern":
				tf.processes[f.field(c, "value")] = f.field(c, "key")
			}
		}
		return
	}
	walk(n, func(x *node) bool {
		switch x.Kind() {
		case "import_specifier":
			local := f.field(x, "alias")
			if local == "" {
				local = f.field(x, "name")
			}
			tf.processes[strings.TrimSpace(local)] = f.field(x, "name")
		case "namespace_import":
			for _, id := range named(x) {
				module(f.text(id))
			}
		case "import_clause":
			if first := x.NamedChild(0); first != nil && first.Kind() == "identifier" {
				if spec == "execa" {
					tf.processes[f.text(first)] = "execa"
				} else {
					module(f.text(first))
				}
			}
		}
		return true
	})
}

// process reads a call that starts a program. When the program runs a script of the repository
// (execFileSync('node', ['scripts/build.mjs']), fork('./worker.js')), the test calls what the
// script runs: the functions its top-level code calls, or else its unit. When the script is not
// written so that hadome can find exactly one file, the call is one it cannot identify.
func (w *tsWalk) process(callee string, args []*node) {
	fn, ok := w.tf.processes[callee]
	if dot := strings.LastIndex(callee, "."); !ok && dot > 0 {
		if _, isModule := w.tf.processes[callee[:dot+1]]; isModule {
			fn, ok = callee[dot+1:], true
		}
	}
	if !ok || w.locals[callee] || len(args) == 0 {
		return
	}
	w.cwd = nil
	if last := args[len(args)-1]; last.Kind() == "object" {
		w.cwd = tsProperty(w.tf.f, last, "cwd")
	}
	switch {
	case tsScripts[fn]:
		w.script(args[0])
	case tsArgv[fn]:
		w.argv(args)
	case tsCommands[fn]:
		line, literal := tsLiteral(w.tf.f, args[0])
		if literal && !strings.ContainsAny(line, "|&;<>()$`\\\"'*?{}") { // else a shell reads the line
			w.words(strings.Fields(line))
		}
	}
}

// argv reads the program and the array of its arguments a call is given: a runner, its flags, then
// the script.
func (w *tsWalk) argv(args []*node) {
	if !w.runner(args[0]) || len(args) < 2 || args[1].Kind() != "array" {
		return
	}
	argv := arguments(args[1])
	for i := 0; i < len(argv); i++ {
		s, literal := tsLiteral(w.tf.f, argv[i])
		switch {
		case literal && tsRunnerFlags[s]:
			i++
		case literal && (strings.HasPrefix(s, "-") || s == "run"):
		default:
			w.script(argv[i])
			return
		}
	}
}

// words reads a command line of literal words: a runner, its flags, then the script.
func (w *tsWalk) words(words []string) {
	if len(words) == 0 || !tsRunners[words[0]] {
		return
	}
	for i := 1; i < len(words); i++ {
		switch s := words[i]; {
		case tsRunnerFlags[s]:
			i++
		case strings.HasPrefix(s, "-") || s == "run":
		default:
			w.scriptAt(s, false)
			return
		}
	}
}

// runner reports whether a program runs scripts: node, tsx, ts-node or bun named by a string, or
// process.execPath.
func (w *tsWalk) runner(n *node) bool {
	if w.tf.f.text(n) == "process.execPath" {
		return true
	}
	s, literal := tsLiteral(w.tf.f, n)
	return literal && tsRunners[s]
}

// script counts the run of the script an argument names (see scriptAt).
func (w *tsWalk) script(n *node) {
	p, ok := w.tf.pathOf(n)
	if !ok {
		w.t.test.Unresolved++
		return
	}
	w.scriptAt(p.p, p.anchored)
}

// tsProperty is the value of a property of an object written in place, or nil.
func tsProperty(f *file, o *node, key string) *node {
	for _, m := range named(o) {
		if m.Kind() == "pair" && unquote(f.field(m, "key")) == key {
			return m.ChildByFieldName("value")
		}
	}
	return nil
}

// scriptAt counts the run of a script of the repository: the functions its top-level code calls, or
// else its unit. A path anchored at the test's file is given from the root, and one relative to the
// cwd the call gives, when hadome can read it, is taken from there; any other is looked for from the
// nearest directory above the test that holds a package.json, and from the root. A script found not exactly
// once is a call hadome cannot identify.
func (w *tsWalk) scriptAt(p string, anchored bool) {
	bases := []string{"."}
	if dir, ok := w.tf.pathOf(w.cwd); ok && !anchored {
		p, anchored = path.Join(dir.p, p), dir.anchored
	}
	if !anchored {
		for d := path.Dir(w.tf.f.path); d != "."; d = path.Dir(d) {
			if w.tf.r.project.pkgDirs[d] {
				bases = append(bases, d)
				break
			}
		}
	}
	found := ""
	for _, b := range bases {
		if c := path.Join(b, p); w.tf.r.files[c] != nil && c != found {
			if found != "" {
				w.t.test.Unresolved++
				return
			}
			found = c
		}
	}
	if found == "" {
		w.t.test.Unresolved++
		return
	}
	calls := w.tf.r.fileCalls[found]
	for _, c := range calls {
		w.t.call(c, nil)
	}
	if len(calls) == 0 {
		w.t.call(w.tf.unitOf(found), nil)
	}
}

// tsPath is a path a test names a script by, and whether it is anchored at the test's file and so
// given from the root.
type tsPath struct {
	p        string
	anchored bool
}

// pathOf reads a path written as a string or built from the test's directory with strings
// (path.join(__dirname, '../scripts/build.mjs'), new URL('../x.mjs', import.meta.url)), and
// whether it could be read.
func (tf *tsFile) pathOf(n *node) (tsPath, bool) {
	f := tf.f
	if n = tsUnwrap(n); n != nil {
		if s, literal := tsLiteral(f, n); literal {
			return tsPath{p: s}, true
		}
		if p, ok := tsAnchor(f, f.text(n)); ok {
			return tsPath{p: p, anchored: true}, true
		}
		switch n.Kind() {
		case "identifier":
			if v := tf.constValue(n); v != nil {
				return tf.pathOf(v) // const SCRIPT = path.join(__dirname, 'build.mjs')
			}
		case "member_expression":
			if f.field(n, "property") == "pathname" {
				return tf.pathOf(n.ChildByFieldName("object"))
			}
		case "new_expression":
			args := arguments(n.ChildByFieldName("arguments"))
			if f.field(n, "constructor") == "URL" && len(args) == 2 {
				return tf.joined(args[1], args[:1], true)
			}
		case "call_expression":
			return tf.callPath(f.field(n, "function"), arguments(n.ChildByFieldName("arguments")))
		}
	}
	return tsPath{}, false
}

// tsAnchor is the path a name of the test's own file or directory stands for: __dirname,
// import.meta.url and the like.
func tsAnchor(f *file, name string) (string, bool) {
	switch name {
	case "__dirname", "import.meta.dirname":
		return path.Dir(f.path), true
	case "__filename", "import.meta.filename", "import.meta.url":
		return f.path, true
	}
	return "", false
}

// callPath reads a path a call of fn builds: fileURLToPath, dirname, or a join of parts.
func (tf *tsFile) callPath(fn string, args []*node) (tsPath, bool) {
	switch {
	case (fn == "fileURLToPath" || fn == "url.fileURLToPath") && len(args) == 1:
		return tf.pathOf(args[0])
	case (fn == "dirname" || fn == "path.dirname") && len(args) == 1:
		p, ok := tf.pathOf(args[0])
		p.p = path.Dir(p.p)
		return p, ok
	case tsJoins[fn] && len(args) > 0:
		return tf.joined(args[0], args[1:], false)
	}
	return tsPath{}, false
}

// joined reads a path base and the literal parts joined to it. A URL resolves its parts against the
// directory of its base.
func (tf *tsFile) joined(base *node, parts []*node, url bool) (tsPath, bool) {
	p, ok := tf.pathOf(base)
	if !ok {
		return tsPath{}, false
	}
	if url {
		p.p = path.Dir(p.p)
	}
	for _, a := range parts {
		s, literal := tsLiteral(tf.f, a)
		if !literal {
			return tsPath{}, false
		}
		p.p = path.Join(p.p, s)
	}
	return p, true
}

// constValue is the one value of the variable a name uses, declared outside the tests in a scope
// that holds the use and assigned nothing else there, or nil.
func (tf *tsFile) constValue(id *node) *node {
	var found *node
	for _, st := range tf.setups[tf.f.text(id)] {
		if !encloses(st.scope, id) {
			continue
		}
		if !tsInitial(st.node) || found != nil {
			return nil
		}
		found = st.node
	}
	return found
}

// tsLiteral is the value of a string or of a template without substitutions, and whether n is one.
func tsLiteral(f *file, n *node) (string, bool) {
	switch n.Kind() {
	case "string":
		return unquote(f.text(n)), true
	case "template_string":
		for _, c := range named(n) {
			if c.Kind() == "template_substitution" {
				return "", false
			}
		}
		return unquote(f.text(n)), true
	}
	return "", false
}
