// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package golang

import (
	"go/ast"
	"go/token"
	"path"
	"strconv"
	"strings"
)

// What a test runs from outside: a browser it drives, and the repository's programs it starts in a
// child process (docs/design/adapters.md, "What a test takes from outside its body" and
// "How each language is read").

// goDrivers are the functions of the libraries that drive a browser, by unversioned import path
// and name: a test that calls one drives the application from outside (Test.Drives).
var goDrivers = map[string]bool{
	"github.com/playwright-community/playwright-go.Run": true,
	"github.com/chromedp/chromedp.Run":                  true,
}

// goValueFlags are the flags of go run and go build written apart from their value (-o bin).
var goValueFlags = map[string]bool{"-o": true, "-tags": true, "-ldflags": true, "-gcflags": true, "-asmflags": true,
	"-mod": true, "-modfile": true, "-C": true, "-exec": true, "-p": true, "-pkgdir": true, "-overlay": true,
	"-buildmode": true, "-toolexec": true, "-pgo": true, "-coverpkg": true, "-covermode": true}

// runs reads a call of a package outside the repository that drives a browser, or that starts go
// run or go build of a package of the repository: that counts as a call of its main. A go run whose
// package is not written as a string, or names no package main of the repository, is a call hadome
// cannot identify. Any other program runs no code hadome reads.
func (w *walker) runs(c *ast.CallExpr, p, name string) {
	if goDrivers[unversioned(p)+"."+name] {
		w.test.Drives = true
	}
	args, ok := goCommand(c, p, name)
	if !ok {
		return
	}
	for i := 0; i < len(args); i++ {
		arg := stringLit(args[i])
		switch {
		case goValueFlags[arg]:
			i++
		case strings.HasPrefix(arg, "-"):
		default: // "" for an argument that is not a string literal, which names no package
			if id := w.mainOf(arg); id != "" {
				w.record(id, c)
			} else {
				w.test.Unresolved++
			}
			return
		}
	}
	w.test.Unresolved++ // go run with no package
}

// goCommand returns the arguments after go run or go build of a call of exec.Command or
// exec.CommandContext, and whether the call starts one.
func goCommand(c *ast.CallExpr, p, name string) ([]ast.Expr, bool) {
	if p != "os/exec" || (name != "Command" && name != "CommandContext") {
		return nil, false
	}
	args := c.Args
	if name == "CommandContext" && len(args) > 0 {
		args = args[1:]
	}
	if len(args) < 2 || stringLit(args[0]) != "go" {
		return nil, false
	}
	if sub := stringLit(args[1]); sub != "run" && sub != "build" {
		return nil, false
	}
	return args[2:], true
}

// mainOf returns the main function of the package go run is given: a directory or a file relative
// to the test's package, where go test runs, or an import path.
func (w *walker) mainOf(arg string) string {
	pkg := ""
	if strings.HasPrefix(arg, ".") || strings.HasSuffix(arg, ".go") {
		dir := path.Join(path.Dir(w.curPath), arg)
		if strings.HasSuffix(arg, ".go") {
			dir = path.Dir(dir)
		}
		pkg = w.idx.dirs[dir]
	} else {
		for _, p := range w.idx.dirs {
			if p == arg {
				pkg = p
			}
		}
	}
	if pkg == "" || !w.idx.funcs[pkg+".main"] {
		return ""
	}
	return pkg + ".main"
}

// stringLit is the value of a string literal, or "" for anything else.
func stringLit(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	if s, err := strconv.Unquote(lit.Value); err == nil {
		return s
	}
	return ""
}

// firstString is the value of the first argument of a call written as a literal, "" when it has no
// argument, and "(computed)" for anything else.
func firstString(c *ast.CallExpr) string {
	if len(c.Args) == 0 {
		return ""
	}
	if lit, ok := c.Args[0].(*ast.BasicLit); ok {
		if s, err := strconv.Unquote(lit.Value); err == nil {
			return s
		}
	}
	return "(computed)"
}
