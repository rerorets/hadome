// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// What a Python test runs from outside the code: the tools that drive the application, and the
// repository's scripts it runs in a child process (docs/design/adapters-treesitter.md, "Tools that
// drive the application from outside" and "Programs in a child process").

var (
	// pyDriverModules are the modules whose functions start a browser: a test that calls a name
	// imported from one drives the application from outside.
	pyDriverModules = []string{"playwright.sync_api", "playwright.async_api", "selenium"}
	// pyClientModules are the test clients of Django and Django REST framework, by module: a test
	// that makes one, or calls self.client in a test case of a file that imports the module, sends
	// requests to the application.
	pyClientModules = map[string]map[string]bool{
		"django.test":         set("Client", "AsyncClient"),
		"rest_framework.test": set("APIClient"),
	}
	// pyPlaywrightFixtures are the fixtures pytest-playwright hands a test that drive a browser.
	pyPlaywrightFixtures = set("page", "context", "browser", "new_context")
	// pyProcesses are the functions of subprocess that start a program.
	pyProcesses = set("run", "call", "check_call", "check_output", "Popen")
	// pyInterpreter matches a Python interpreter named as a program.
	pyInterpreter = regexp.MustCompile(`^python(3(\.\d+)?)?$`)
	// pyImportsPlaywright matches a file that imports Playwright or its pytest plugin.
	pyImportsPlaywright = regexp.MustCompile(`(?m)^\s*(from|import)\s+(pytest_)?playwright\b`)
	// pyConfigFiles mark a directory pytest may run from, and pyDependencyFiles list a project's
	// dependencies.
	pyConfigFiles     = []string{"pyproject.toml", "setup.cfg", "pytest.ini", "tox.ini"}
	pyDependencyFiles = []string{"pyproject.toml", "setup.cfg", "setup.py", "Pipfile", "requirements.txt",
		"requirements-dev.txt", "requirements-test.txt", "dev-requirements.txt", "test-requirements.txt"}
)

// readProject reads what the files of a directory say about the project: whether it holds pytest's
// configuration, and whether its dependencies name Playwright.
func (r *python) readProject(fsys fs.FS, dir string) {
	for _, name := range pyConfigFiles {
		if st, err := fs.Stat(fsys, path.Join(dir, name)); err == nil && !st.IsDir() {
			r.configDirs[dir] = true
		}
	}
	if r.playwright {
		return
	}
	for _, name := range pyDependencyFiles {
		if b, err := fs.ReadFile(fsys, path.Join(dir, name)); err == nil && strings.Contains(string(b), "playwright") {
			r.playwright = true
			return
		}
	}
}

// bindDrivers records the names of the file's imports that drive the application or start a child
// process: from selenium import webdriver, from django.test import Client, import subprocess.
func (pf *pyFile) bindDrivers(im pyImport) {
	for local, name := range im.names {
		for _, m := range pyDriverModules {
			if im.dotted == m || strings.HasPrefix(im.dotted, m+".") || name == "" && strings.HasPrefix(m, im.dotted+".") {
				pf.drivers[local] = true
			}
		}
		if clients, ok := pyClientModules[im.dotted]; ok {
			pf.django = true
			pf.drivers[local] = pf.drivers[local] || clients[name]
		}
		pf.bindRunner(im.dotted, local, name)
	}
}

// bindRunner records a name imported from the modules that start a child process or load a module
// later, or the name of the interpreter: import subprocess, from subprocess import run, from
// importlib import import_module, from sys import executable.
func (pf *pyFile) bindRunner(dotted, local, name string) {
	switch {
	case dotted == "subprocess" && name == "":
		pf.processes[local+"."] = true
	case dotted == "subprocess" && pyProcesses[name]:
		pf.processes[local] = true
	case dotted == "importlib" && name != "":
		pf.fromImportlib[local] = name
	case dotted == "sys" && name == "executable":
		pf.executable = local
	}
}

// drives reports whether a call drives the application from outside: it calls a name the file
// imports from a browser driver or a test client, or self.client in a test case of a file that
// imports Django's test client.
func (w *pyWalk) drives(fn *node) bool {
	f := w.pf.f
	callee := f.text(fn)
	if w.pf.django && w.unittest && (strings.HasPrefix(callee, "self.client.") || strings.HasPrefix(callee, "self.async_client.")) {
		return true
	}
	root := fn
	for root != nil && root.Kind() != "identifier" {
		switch root.Kind() {
		case "attribute":
			root = root.ChildByFieldName("object")
		case "call":
			root = root.ChildByFieldName("function")
		default:
			return false
		}
	}
	return root != nil && w.pf.drivers[f.text(root)] && !w.locals[f.text(root)]
}

// receivesBrowser reports whether a test takes a fixture of pytest-playwright, in a repository that
// uses it.
func (pf *pyFile) receivesBrowser(def *node) bool {
	if !pf.r.playwright {
		return false
	}
	for _, p := range pyParams(pf.f, def) {
		if pyPlaywrightFixtures[p] {
			return true
		}
	}
	return false
}

// process reads a call that runs a program through subprocess. When the program is a Python
// interpreter given a script or a module of the repository (subprocess.run([sys.executable,
// "scripts/build.py"]), or [sys.executable, "-m", "app.cli"]), the test calls what the script runs:
// the functions its top-level code calls, or else its unit. When the script or module is not written
// so that hadome can find exactly one file, the call is one it cannot identify.
func (w *pyWalk) process(fn *node, args *node) {
	f := w.pf.f
	callee := f.text(fn)
	dot := strings.LastIndex(callee, ".")
	if !w.pf.processes[callee] && !(dot > 0 && w.pf.processes[callee[:dot+1]] && pyProcesses[callee[dot+1:]]) {
		return
	}
	// Only a command given as a list or a tuple is read: one in a string runs through a shell, or
	// names a program alone.
	if pos := positional(args); len(pos) > 0 && (pos[0].Kind() == "list" || pos[0].Kind() == "tuple") {
		if argv := named(pos[0]); len(argv) > 0 && w.interpreter(argv[0]) {
			w.argv(argv[1:], keyword(f, args, "cwd"))
		}
	}
}

// argv reads the arguments given the interpreter: its flags, then a script or -m and a module. Code
// given with -c counts nothing.
func (w *pyWalk) argv(argv []*node, cwd *node) {
	f := w.pf.f
	for i, a := range argv {
		s := unquote(f.text(a))
		switch {
		case a.Kind() == "string" && s == "-c":
			return
		case a.Kind() == "string" && s == "-m" && i+1 < len(argv):
			w.script(w.pf.moduleScript(argv[i+1]))
			return
		case a.Kind() == "string" && strings.HasPrefix(s, "-"):
		default:
			w.script(w.pf.scriptPath(a, cwd))
			return
		}
	}
}

// keyword is the value of a keyword argument of a call, or nil.
func keyword(f *file, args *node, name string) *node {
	for _, a := range named(args) {
		if a.Kind() == "keyword_argument" && f.field(a, "name") == name {
			return a.ChildByFieldName("value")
		}
	}
	return nil
}

// interpreter reports whether a program is the Python interpreter: sys.executable, or python3
// named by a string.
func (w *pyWalk) interpreter(n *node) bool {
	text := w.pf.f.text(n)
	return text == "sys.executable" || (w.pf.executable != "" && text == w.pf.executable) ||
		(n.Kind() == "string" && pyInterpreter.MatchString(unquote(text)))
}

// script counts the run of a script of the repository: the functions its top-level code calls, or
// else its unit. "" is a script hadome could not find.
func (w *pyWalk) script(p string) {
	if p == "" {
		w.t.test.Unresolved++
		return
	}
	calls := w.pf.r.fileCalls[p]
	for _, c := range calls {
		w.t.call(c, nil)
	}
	if len(calls) == 0 {
		w.t.call(w.pf.r.files[p].unit, nil)
	}
}

// moduleScript is the file python -m runs for a module named by a string: the module itself, or the
// __main__.py of a package.
func (pf *pyFile) moduleScript(n *node) string {
	if n.Kind() != "string" {
		return ""
	}
	mod, _, ok := pf.r.resolve(pf.f.path, unquote(pf.f.text(n)))
	if !ok {
		return ""
	}
	for _, p := range []string{mod + ".py", mod + "/__main__.py"} {
		if pf.r.files[p] != nil {
			return p
		}
	}
	return ""
}

// scriptPath is the one file of the repository a script argument names: a string, or a path built
// from __file__ (Path(__file__).parent / "x.py", os.path.join(os.path.dirname(__file__), "x.py")).
// A path built from __file__ is anchored at the test's file, and one relative to the cwd the call
// gives, when hadome can read it, is taken from there; any other is looked for from the nearest
// directory above the test that holds a project's or pytest's configuration, and from the root. It
// is "" unless exactly one file is found.
func (pf *pyFile) scriptPath(n, cwd *node) string {
	rel, anchored, ok := pf.pathOf(n)
	if !ok {
		return ""
	}
	if cwd != nil && !anchored {
		if dir, dirAnchored, ok := pf.pathOf(cwd); ok {
			rel, anchored = path.Join(dir, rel), dirAnchored
		}
	}
	bases := pf.r.runFrom(pf.f.path)
	if anchored {
		bases = []string{"."}
	}
	var found []string // the bases are distinct directories, so no file is found twice
	for _, b := range bases {
		if p := path.Join(b, rel); pf.r.files[p] != nil {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// pathOf reads a path written as a string or built from __file__ with strings: the path, whether it
// is anchored at the test's file and so given from the root, and whether it could be read. The path
// and anchored mean nothing when it could not.
func (pf *pyFile) pathOf(n *node) (p string, anchored, ok bool) {
	f := pf.f
	switch n.Kind() {
	case "string":
		return unquote(f.text(n)), false, true
	case "call":
		return pf.callPath(n)
	case "attribute":
		switch f.field(n, "attribute") {
		case "parent":
			p, rel, ok := pf.pathOf(n.ChildByFieldName("object"))
			return path.Dir(p), rel, ok
		}
	case "identifier":
		if f.text(n) == "__file__" {
			return pf.f.path, true, true
		}
		if v, ok := pf.values[f.text(n)]; ok {
			return pf.pathOf(v) // ROOT = Path(__file__).parent at the top of the file
		}
	case "binary_operator":
		if l, r := n.ChildByFieldName("left"), n.ChildByFieldName("right"); l != nil && r != nil && strings.Contains(f.text(n), "/") {
			return pf.joined([]*node{l, r})
		}
	}
	return
}

// callPath reads a path a call builds: str(…), Path(…), .resolve(), os.path.dirname(…) and
// os.path.join(…).
func (pf *pyFile) callPath(n *node) (p string, anchored, ok bool) {
	fn, args := pf.f.field(n, "function"), positional(n.ChildByFieldName("arguments"))
	switch {
	case pyPathKeeps(fn) && len(args) <= 1:
		if len(args) == 1 {
			return pf.pathOf(args[0])
		}
		return pf.pathOf(n.ChildByFieldName("function").ChildByFieldName("object"))
	case (fn == "Path" || fn == "pathlib.Path" || fn == "os.path.abspath" || fn == "os.path.realpath") && len(args) == 1:
		return pf.pathOf(args[0])
	case fn == "os.path.dirname" && len(args) == 1:
		p, rel, ok := pf.pathOf(args[0])
		return path.Dir(p), rel, ok
	case fn == "os.path.join" && len(args) > 0:
		return pf.joined(args)
	}
	return
}

// pyPathKeeps reports whether a call keeps the path it is given or called on: str(p), os.fspath(p),
// p.resolve(), p.absolute().
func pyPathKeeps(fn string) bool {
	return fn == "str" || fn == "os.fspath" || strings.HasSuffix(fn, ".resolve") || strings.HasSuffix(fn, ".absolute")
}

// joined reads parts joined into one path; only the first may be built from __file__.
func (pf *pyFile) joined(parts []*node) (string, bool, bool) {
	p, anchored, ok := pf.pathOf(parts[0])
	for _, x := range parts[1:] {
		ok = ok && x.Kind() == "string"
		p = path.Join(p, unquote(pf.f.text(x)))
	}
	return p, anchored, ok
}

// runFrom are the directories a test may run a script from: the nearest one above it that holds a
// project's or pytest's configuration, and the root.
func (r *python) runFrom(test string) []string {
	out := []string{"."}
	for d := path.Dir(test); d != "."; d = path.Dir(d) {
		if r.configDirs[d] {
			return append(out, d)
		}
	}
	return out
}
