// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "strings"

// What a Java or Kotlin test runs from outside the code (docs/design/adapters-treesitter.md, "Tools
// that drive the application from outside" and "Programs in a child process"): the browser drivers
// it makes, and the repository's programs it starts with java.

var (
	// jvmBrowsers are the packages whose classes drive a browser: a test that makes one or calls a
	// function imported from one drives the application from outside.
	jvmBrowsers = []string{"com.microsoft.playwright", "org.openqa.selenium", "com.codeborne.selenide"}
	// javaValueFlags are the flags of java written apart from their value.
	javaValueFlags = set("-cp", "-classpath", "--class-path", "-p", "--module-path", "--add-modules", "--add-opens")
)

// noteBrowser records the names a file imports from a package that drives a browser.
func (jf *jvmFile) noteBrowser(name string) {
	for _, p := range jvmBrowsers {
		if strings.HasPrefix(name, p+".") {
			if jf.drivers == nil {
				jf.drivers = map[string]bool{}
			}
			jf.drivers[lastElem(name)] = true
		}
	}
}

// jvmWord is an argument of a program: its text, and whether it is written as a string.
type jvmWord struct {
	s       string
	literal bool
}

// process reads the start of a program: new ProcessBuilder(…) or ProcessBuilder(…), given the
// arguments, or Runtime.getRuntime().exec(…), given an array or a command line. When the program is
// java given a class of the repository, the test calls its main; one hadome cannot read or find is a
// call it cannot identify.
func (w *jvmWalk) process(args []*node) {
	argv := w.argv(args)
	if len(argv) == 0 || !argv[0].literal || argv[0].s != "java" {
		return
	}
	for i := 1; i < len(argv); i++ {
		switch a := argv[i]; {
		case a.literal && javaValueFlags[a.s]:
			i++
		case a.literal && a.s == "-jar":
			w.t.test.Unresolved++ // a jar holds no class hadome can name
			return
		case a.literal && strings.HasPrefix(a.s, "-"):
		case a.literal:
			w.javaMain(a.s)
			return
		default:
			w.t.test.Unresolved++
			return
		}
	}
	w.t.test.Unresolved++
}

// argv are the program and its arguments a start is given: the arguments themselves, a list or an
// array of them, or a command line split at spaces. A command line a shell reads gives none.
func (w *jvmWalk) argv(args []*node) []jvmWord {
	f := w.jf.f
	if len(args) == 1 {
		switch callee, items := w.jf.callOf(args[0]); {
		case jvmLists[callee]:
			args = items
		case args[0].Kind() == "array_creation_expression" && args[0].ChildByFieldName("value") != nil:
			args = arguments(args[0].ChildByFieldName("value"))
		case strings.Contains(args[0].Kind(), "string") && strings.Contains(f.text(args[0]), " "):
			line := unquote(f.text(args[0]))
			if strings.ContainsAny(line, "|&;<>$`\\\"'") {
				return nil
			}
			var argv []jvmWord
			for _, s := range strings.Fields(line) {
				argv = append(argv, jvmWord{s, true})
			}
			return argv
		}
	}
	var argv []jvmWord
	for _, a := range args {
		argv = append(argv, jvmWord{unquote(f.text(a)), strings.Contains(a.Kind(), "string") && a.NamedChildCount() <= 1})
	}
	return argv
}

// javaMain counts a call of the main of a class of the repository by its full name: a class that
// declares main, or the file class of a Kotlin file (MainKt) whose package declares a top-level main.
func (w *jvmWalk) javaMain(class string) {
	ids := []string{class + ".main"}
	if strings.HasSuffix(class, "Kt") && strings.Contains(class, ".") {
		ids = append(ids, packageOf(class)+".main")
	}
	for _, id := range ids {
		if _, ok := w.jf.j.scopes[id]; ok {
			w.t.call(id, nil)
			return
		}
	}
	w.t.test.Unresolved++
}
