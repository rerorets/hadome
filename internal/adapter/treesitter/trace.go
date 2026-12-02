// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"strings"

	"github.com/rerorets/hadome/internal/facts"
)

// What the functions of product code reach, and the entry points that can be retried
// (docs/design/suggest.md, "Conditions of idempotent"). TypeScript has its own reading
// (typescript_trace.go); Python, Java, Kotlin and Rust share this one.

// tracer is a reader that also fills in Symbol.Calls, Units and IO and lists Analysis.Entries. It
// returns what each type inherits methods from, which settles the calls of inherited methods once
// the tests are read too.
type tracer interface {
	trace(files []*file, t *tables, a *facts.Analysis) lineage
}

// tbind is what a name stands for in a file of product code.
type tbind struct {
	io   bool   // a package that does input or output
	id   string // the repository's function, class or module it names; a member of it is <id>.<name>
	unit string // the repository's unit it belongs to
}

// tfunc is a function of a file, to be traced.
type tfunc struct {
	id    string
	class string // the ID of its class or impl, whose members self and this name; "" outside one
	own   string // the prefix of the names its file declares at the top: <own>.<name>
	decl  *node  // the declaration: its parameters and annotations
	body  *node
	scope *node // the class or impl body whose fields it sees, or nil
	// outer are the classes around its class, innermost first, whose fields it also sees by name
	// where its own class has none of that name (Java and Kotlin's nested and inner classes).
	outer []*node
	binds map[string]tbind // the names it binds itself (a use declaration in a Rust function) over its file's; nil for none
}

// tsyntax is how a language writes what tracing reads.
type tsyntax struct {
	idents map[string]bool // kinds of identifier nodes
	selves map[string]bool // the names, or node kinds, of the object itself: self, this
	funcs  map[string]bool // kinds of function declarations
	// member returns the object and the member's name node of a member access (a.b), or nil.
	member func(f *file, n *node) (*node, *node)
	// built returns the class name a new object is made of (Store() in Python, new Store() in
	// Java), or "".
	built func(f *file, n *node) string
	// vars returns the variables a declaration types, by name: a parameter, a field, a local.
	vars func(f *file, n *node) map[string]string
	// bareCall reports whether an identifier is the method a call names without an object
	// (append() inside a class, which calls this.append()); nil where a bare name
	// never calls a method.
	bareCall func(n *node) bool
	// special reads a node the generic reading does not, such as Rust's a::b::f; it reports whether
	// it did.
	special func(tr *tracing, fn tfunc, n *node, got *reached) bool
}

// tracing reads the functions of one file.
type tracing struct {
	f      *file
	syn    tsyntax
	binds  map[string]tbind // names the file binds: imports, and its package's classes
	values map[string]*node // values declared at the top of the file, by name: their initial values
	funcs  map[string]bool  // the IDs of the version's functions and methods
	// classes are the IDs of the version's types. A call of a member of one that is none of funcs
	// may be of a method it inherits, which is settled when every file is read (lineage).
	classes map[string]bool
	types   func(name string) tbind // what a type name stands for in the file
	// member returns the ID a member of the repository's module stands for, when it is not
	// <module>.<name> (a name a Python package imports); nil when it always is.
	member func(mod, name string) string
	io     func(path string) bool // whether a whole path names something that does input or output
	locals map[string]string      // the variables of the function being read, and their types
	asked  map[string]bool        // those of its locals declared with a cast as their value
	fields map[string]string      // the fields of its class, and their types
	seen   map[string]bool        // the values at the top of the file already read for it
	// classFields are the fields of each class read so far, by the class's node: a class's methods
	// share them, so the class is walked once for all of them.
	classFields map[uintptr]map[string]string
	// skip are the nodes reading leaves out: while the code outside functions is read, the bodies
	// of the functions and the imports.
	skip map[uintptr]bool
	// madeOutside returns the objects the code outside functions makes in place, and the methods
	// called on them; nil for a language that reads none.
	madeOutside func(skip map[uintptr]bool) callLines
	// own is the prefix of the names the file declares at its top (tfunc.own), when it is not the
	// file's unit: Python names a function by its module.
	own string
}

// traceFiles fills in the facts of the functions each file lists, and appends the entry points
// each file declares or registers.
func traceFiles(files []*file, a *facts.Analysis, read func(f *file, funcs map[string]bool) ([]tfunc, *tracing, func() []facts.Entry)) {
	funcs, classes, fileAt := map[string]bool{}, map[string]bool{}, map[string]int{}
	for i, file := range a.Files {
		fileAt[file.Path] = i
	}
	at := map[string]int{}
	for i, s := range a.Symbols {
		switch s.Kind {
		case facts.SymbolFunction, facts.SymbolMethod:
			funcs[s.ID] = true
			at[s.ID] = i
		case facts.SymbolType, facts.SymbolInterface:
			classes[s.ID] = true
		}
	}
	for _, f := range files {
		if f.test || f.generatedGlob {
			continue
		}
		fns, tr, entries := read(f, funcs)
		tr.classes = classes
		for _, fn := range fns {
			i, ok := at[fn.id]
			if !ok || fn.body == nil {
				continue
			}
			got := tr.reach(fn, fn.body)
			s := &a.Symbols[i]
			s.IO, s.Calls, s.Asserted, s.CallAt, s.Units = got.io, got.ids(), got.askedIDs(), got.lines(), keys(got.units)
		}
		if i, ok := fileAt[f.path]; ok {
			tr.outside(&a.Files[i], fns)
		}
		a.Entries = append(a.Entries, entries()...)
	}
}

// reach reads what code of a function reaches.
func (tr *tracing) reach(fn tfunc, code *node) reached {
	got := newReached()
	tr.locals, tr.fields, tr.asked = map[string]string{}, map[string]string{}, map[string]bool{}
	if fn.binds != nil {
		file := tr.binds
		tr.binds = fn.binds
		defer func() { tr.binds = file }()
	}
	if tr.syn.vars != nil {
		if fn.scope != nil { // the class's fields, not the parameters of its other functions
			if cached, ok := tr.classFields[fn.scope.Id()]; ok {
				tr.fields = cached
			} else {
				tr.fields = tr.fieldsOf(fn.scope)
				for _, o := range fn.outer {
					for k, v := range tr.fieldsOf(o) {
						if _, own := tr.fields[k]; !own {
							tr.fields[k] = v
						}
					}
				}
				if tr.classFields == nil {
					tr.classFields = map[uintptr]map[string]string{}
				}
				tr.classFields[fn.scope.Id()] = tr.fields
			}
		}
		if fn.decl != nil {
			walk(fn.decl, func(n *node) bool {
				tr.declare(n)
				return true
			})
		}
	}
	tr.seen = map[string]bool{}
	tr.reachInto(fn, code, &got)
	return got
}

// classDeclarations are the kinds of the declarations of classes whose fields tracing reads.
var classDeclarations = set("class_declaration", "object_declaration", "interface_declaration", "enum_declaration",
	"record_declaration")

// fieldsOf returns the variables a class's code declares outside its functions and the classes it
// declares, by name.
func (tr *tracing) fieldsOf(class *node) map[string]string {
	out := map[string]string{}
	walk(class, func(n *node) bool {
		if tr.syn.funcs[n.Kind()] || n.Id() != class.Id() && classDeclarations[n.Kind()] {
			return false
		}
		for k, v := range tr.syn.vars(tr.f, n) {
			out[k] = v
		}
		return true
	})
	return out
}

func (tr *tracing) reachInto(fn tfunc, code *node, got *reached) {
	f := tr.f
	walk(code, func(n *node) bool {
		if tr.skip[n.Id()] {
			return false
		}
		got.read(n)
		if tr.syn.special != nil && tr.syn.special(tr, fn, n, got) {
			return false
		}
		if obj, name := tr.syn.member(f, n); obj != nil && name != nil {
			// A known name is read here; any other object is read further down.
			return !tr.memberOf(fn, obj, f.text(name), got)
		}
		if !tr.syn.idents[n.Kind()] || tr.memberName(n) {
			return true
		}
		tr.name(fn, n, got)
		return true
	})
}

// memberID returns the ID of member name of the repository's function, class or module id.
func (tr *tracing) memberID(id, name string) string {
	if tr.member != nil {
		return tr.member(id, name)
	}
	return id + "." + name
}

// self reports whether a node is the object itself: self, this.
func (tr *tracing) self(n *node) bool {
	return tr.syn.selves[n.Kind()] || tr.syn.selves[tr.f.text(n)]
}

// typed returns what a variable's written type stands for; nothing for a variable written without
// one.
func (tr *tracing) typed(t string) tbind {
	if t == "" {
		return tbind{}
	}
	return tr.types(t)
}

// named returns what a name used as an object stands for, and whether it is one the function
// knows: a variable, a name the file binds, or a field of its class.
func (tr *tracing) named(x string) (tbind, bool) {
	if t, isLocal := tr.locals[x]; isLocal {
		return tr.typed(t), true
	}
	if b, bound := tr.binds[x]; bound {
		return b, true
	}
	if t, isField := tr.fields[x]; isField {
		return tr.typed(t), true
	}
	return tbind{}, false
}

// object returns what an object of more than a name stands for: a field of the object itself, or
// a new object of a known class. Anything else stands for nothing known.
func (tr *tracing) object(fn tfunc, obj *node) tbind {
	f := tr.f
	if inner, field := tr.syn.member(f, obj); inner != nil && field != nil && tr.self(inner) {
		return tr.typed(tr.fields[f.text(field)])
	}
	if tr.syn.built != nil {
		if t := tr.syn.built(f, obj); t != "" {
			return tr.class(fn, t)
		}
	}
	return tbind{}
}

// enclosing returns the function whose declaration holds n, whose parameters and class code there
// sees, or top when n is outside every function. The functions listed never nest, so at most one
// holds n.
func enclosing(fns []tfunc, n *node, top tfunc) tfunc {
	for _, fn := range fns {
		if fn.decl.StartByte() <= n.StartByte() && n.EndByte() <= fn.decl.EndByte() {
			return fn
		}
	}
	return top
}

// class returns what a class name stands for: a class the file binds, or one it declares.
func (tr *tracing) class(fn tfunc, name string) tbind {
	if b, ok := tr.binds[name]; ok {
		return b
	}
	if b := tr.types(name); b.id != "" || b.io {
		return b
	}
	return tbind{id: fn.own + "." + name}
}

// simpleType reduces a written type to the simple name of its class: List<Order>? is List,
// &mut PgPool is PgPool, a.b.Store is Store.
func simpleType(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"&", "mut ", "dyn ", "impl "} {
		s = strings.TrimSpace(strings.TrimPrefix(s, p))
	}
	if i := strings.IndexAny(s, "<(["); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), "?")
	s = s[strings.LastIndexAny(s, ".:")+1:]
	return s
}

// handlers returns the entries a handler value is: the functions of the repository it names, or a
// function written in place, whose calls are listed.
func (tr *tracing) handlers(fn tfunc, a *node, inline map[string]bool) []facts.Entry {
	got := tr.reach(fn, a)
	if inline[a.Kind()] {
		return []facts.Entry{got.entry(tr.f.path, line(a))}
	}
	var out []facts.Entry
	for _, id := range got.ids() {
		out = append(out, facts.Entry{Path: tr.f.path, Line: line(a), Symbol: id})
	}
	return out
}
