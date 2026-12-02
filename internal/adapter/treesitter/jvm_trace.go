// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"slices"
	"strings"
	"unicode"

	"github.com/rerorets/hadome/internal/facts"
)

// What Java and Kotlin product code reaches, and its entry points (docs/design/suggest.md).

// jvmEntryAnnotations mark the methods that serve a request or run as a consumer or a scheduled
// job: Spring MVC, JAX-RS, Spring's message listeners and scheduler, Quarkus and MicroProfile.
var jvmEntryAnnotations = set("GetMapping", "PostMapping", "PutMapping", "PatchMapping", "DeleteMapping", "RequestMapping",
	"GET", "POST", "PUT", "PATCH", "DELETE", "KafkaListener", "RabbitListener", "JmsListener", "SqsListener",
	"Scheduled", "Incoming")

// traceBinds binds the classes of the file's package and what it imports: a class of the
// repository, a static import of one of its members, or a class of a package that does input or
// output.
func (j *jvm) traceBinds(f *file, t *tables, imports func(visit func(name string, wildcard bool, n *node))) map[string]tbind {
	out := map[string]tbind{}
	for c := range j.classes[f.unit] {
		out[c] = tbind{id: f.unit + "." + c, unit: f.unit}
	}
	imports(func(name string, wildcard bool, _ *node) {
		pkg, class, internal := j.resolve(name, wildcard)
		switch {
		case !internal && !wildcard:
			out[lastElem(name)] = tbind{io: t.isIO(name)}
		case !internal:
		case wildcard && class == "":
			for c := range j.classes[pkg] {
				out[c] = tbind{id: pkg + "." + c, unit: pkg}
			}
		case class != "":
			rest := name[len(pkg)+1:]
			out[lastElem(rest)] = tbind{id: pkg + "." + rest, unit: pkg}
		}
	})
	return out
}

// jvmClass returns how a written class name resolves in a file to one of the repository's classes.
func jvmClass(tr *tracing, classes map[string]bool) func(string) string {
	return func(w string) string {
		if id := tr.types(w).id; w != "" && classes[id] {
			return id
		}
		return ""
	}
}

// jvmClasses returns the IDs of the version's classes, interfaces aside: new Finder() { … } makes an
// anonymous class, and calls no code of the interface's unit.
func jvmClasses(a *facts.Analysis) map[string]bool {
	out := map[string]bool{}
	for _, s := range a.Symbols {
		if s.Kind == facts.SymbolType {
			out[s.ID] = true
		}
	}
	return out
}

func newJVMTracing(f *file, syn tsyntax, binds map[string]tbind, funcs map[string]bool) *tracing {
	return &tracing{f: f, syn: syn, binds: binds, values: map[string]*node{}, funcs: funcs,
		types: func(name string) tbind { return binds[simpleType(name)] }}
}

var javaSyntax = tsyntax{
	idents: set("identifier"),
	selves: set("this"),
	funcs:  set("method_declaration", "constructor_declaration"),
	bareCall: func(n *node) bool {
		p := n.Parent()
		return p != nil && p.Kind() == "method_invocation" && p.ChildByFieldName("object") == nil &&
			p.ChildByFieldName("name") != nil && p.ChildByFieldName("name").Id() == n.Id()
	},
	member: func(f *file, n *node) (*node, *node) {
		switch n.Kind() {
		case "method_invocation":
			if obj := n.ChildByFieldName("object"); obj != nil {
				return obj, n.ChildByFieldName("name")
			}
		case "field_access":
			return n.ChildByFieldName("object"), n.ChildByFieldName("field")
		}
		return nil, nil
	},
	built: func(f *file, n *node) string {
		if n.Kind() == "object_creation_expression" {
			return simpleType(f.field(n, "type"))
		}
		return ""
	},
	vars: func(f *file, n *node) map[string]string {
		switch n.Kind() {
		case "formal_parameter":
			return map[string]string{f.field(n, "name"): f.field(n, "type")}
		case "field_declaration", "local_variable_declaration":
			out := map[string]string{}
			for _, d := range named(n) {
				if d.Kind() == "variable_declarator" {
					out[f.field(d, "name")] = f.field(n, "type")
				}
			}
			return out
		}
		return nil
	},
}

func (j *java) trace(files []*file, t *tables, a *facts.Analysis) lineage {
	classes, sup, through := jvmClasses(a), supers{}, map[string]callLines{}
	defer func() {
		sup.fill(a)
		setThrough(a, through)
	}()
	traceFiles(files, a, func(f *file, funcs map[string]bool) ([]tfunc, *tracing, func() []facts.Entry) {
		tr := newJVMTracing(f, javaSyntax, j.traceBinds(f, t, func(v func(string, bool, *node)) { javaImports(f, v) }), funcs)
		var fns []tfunc
		var collect func(n *node, prefix string, outer []*node)
		collect = func(n *node, prefix string, outer []*node) {
			class := prefix + "." + f.field(n, "name")
			sup.add(class, javaSupertypes(f, n), tr.types)
			body := n.ChildByFieldName("body")
			for _, m := range named(body) {
				switch {
				case javaTypes[m.Kind()]:
					// A Java interface's classes are static unmarked.
					inner := m.Kind() == "class_declaration" && !modified(f, m, "static") && body.Kind() != "interface_body"
					collect(m, class, outerOf(inner, body, outer))
				case m.Kind() == "method_declaration" || m.Kind() == "constructor_declaration":
					fns = append(fns, tfunc{id: class + "." + f.field(m, "name"), class: class, own: class, decl: m,
						body: m.ChildByFieldName("body"), scope: body, outer: outer})
				}
			}
		}
		for _, n := range named(f.root) {
			if javaTypes[n.Kind()] {
				collect(n, f.unit, nil)
			}
		}
		for _, fn := range fns {
			through[fn.id] = madeInPlace(f, fn.body, javaMade, jvmClass(tr, classes))
		}
		tr.madeOutside = func(skip map[uintptr]bool) callLines { return madeIn(f, f.root, skip, javaMade, jvmClass(tr, classes)) }
		return fns, tr, func() []facts.Entry {
			var out []facts.Entry
			for _, fn := range fns {
				for name := range annotations(f, fn.decl) {
					if jvmEntryAnnotations[lastElem(name)] {
						out = append(out, facts.Entry{Path: f.path, Line: line(fn.decl), Symbol: fn.id})
						break
					}
				}
			}
			return out
		}
	})
	return lineage{bases: sup}
}

// modified reports whether a declaration has a modifier: static, inner.
func modified(f *file, decl *node, modifier string) bool {
	for _, c := range named(decl) {
		if c.Kind() == "modifiers" && slices.Contains(strings.Fields(f.text(c)), modifier) {
			return true
		}
	}
	return false
}

// outerOf returns the outer classes a class declared in another sees the fields of: the class
// around it and what that one sees when it is an inner class, none when it is a nested class, which
// has no outer object.
func outerOf(inner bool, around *node, outer []*node) []*node {
	if !inner {
		return nil
	}
	return append([]*node{around}, outer...)
}

var kotlinSyntax = tsyntax{
	idents: set("identifier"),
	selves: set("this_expression", "this"),
	funcs:  set("function_declaration"),
	bareCall: func(n *node) bool {
		p := n.Parent()
		return p != nil && p.Kind() == "call_expression" && p.NamedChild(0) != nil && p.NamedChild(0).Id() == n.Id()
	},
	member: func(f *file, n *node) (*node, *node) {
		if n.Kind() != "navigation_expression" || n.NamedChildCount() < 2 {
			return nil, nil
		}
		name := n.NamedChild(n.NamedChildCount() - 1)
		if name.Kind() != "identifier" {
			return nil, nil
		}
		// The grammar reads !repo.ok() and -repo.count() as (!repo).ok() and (-repo).count(), and
		// repo!!.ok() puts the receiver under !!: the receiver is the operand either way.
		obj := n.NamedChild(0)
		for obj.Kind() == "unary_expression" && obj.ChildByFieldName("argument") != nil {
			obj = obj.ChildByFieldName("argument")
		}
		return obj, name
	},
	built: func(f *file, n *node) string {
		if n.Kind() != "call_expression" || n.NamedChildCount() == 0 {
			return ""
		}
		callee := n.NamedChild(0)
		if name := f.text(callee); callee.Kind() == "identifier" && name != "" && unicode.IsUpper(rune(name[0])) {
			return name
		}
		return ""
	},
	vars: func(f *file, n *node) map[string]string {
		switch n.Kind() {
		case "class_parameter", "parameter", "variable_declaration":
			name, typ := "", ""
			for _, c := range named(n) {
				switch c.Kind() {
				case "identifier":
					if name == "" {
						name = f.text(c)
					}
				case "user_type", "nullable_type":
					typ = f.text(c)
				}
			}
			if name != "" {
				return map[string]string{name: typ}
			}
		}
		return nil
	},
}

// ktorRoutes are the calls of Ktor's routing that serve the lambda given to them.
var ktorRoutes = set("get", "post", "put", "patch", "delete", "head", "options")

func (k *kotlin) trace(files []*file, t *tables, a *facts.Analysis) lineage {
	classes, sup, through := jvmClasses(a), supers{}, map[string]callLines{}
	defer func() {
		sup.fill(a)
		setThrough(a, through)
	}()
	traceFiles(files, a, func(f *file, funcs map[string]bool) ([]tfunc, *tracing, func() []facts.Entry) {
		tr := newJVMTracing(f, kotlinSyntax, k.traceBinds(f, t, func(v func(string, bool, *node)) { ktImports(f, v) }), funcs)
		var fns []tfunc
		var collect func(n *node, prefix string, outer []*node)
		collect = func(n *node, prefix string, outer []*node) {
			class := prefix + "." + f.field(n, "name")
			sup.add(class, ktSupertypes(f, n), tr.types)
			for _, m := range ktMembers(n) {
				switch {
				case ktTypes[m.Kind()]:
					collect(m, class, outerOf(modified(f, m, "inner"), n, outer))
				case m.Kind() == "function_declaration":
					fns = append(fns, tfunc{id: class + "." + f.field(m, "name"), class: class, own: f.unit, decl: m,
						body: ktBody(m), scope: n, outer: outer})
				}
			}
		}
		for _, n := range named(f.root) {
			switch {
			case ktTypes[n.Kind()]:
				collect(n, f.unit, nil)
			case n.Kind() == "function_declaration":
				fns = append(fns, tfunc{id: f.unit + "." + f.field(n, "name"), own: f.unit, decl: n, body: ktBody(n)})
			case n.Kind() == "property_declaration":
				for _, c := range named(n) {
					if c.Kind() == "variable_declaration" {
						if v := n.NamedChild(n.NamedChildCount() - 1); v.Id() != c.Id() {
							tr.values[strings.TrimSpace(f.text(c.NamedChild(0)))] = v
						}
					}
				}
			}
		}
		for _, fn := range fns {
			through[fn.id] = madeInPlace(f, fn.body, kotlinMade, jvmClass(tr, classes))
		}
		tr.madeOutside = func(skip map[uintptr]bool) callLines {
			return madeIn(f, f.root, skip, kotlinMade, jvmClass(tr, classes))
		}
		return fns, tr, func() []facts.Entry { return k.entries(tr, fns) }
	})
	return lineage{bases: sup}
}

// entries lists the functions an annotation serves or runs, and the lambdas Ktor's routing serves:
// post("/orders") { … }.
func (k *kotlin) entries(tr *tracing, fns []tfunc) []facts.Entry {
	f := tr.f
	var out []facts.Entry
	for _, fn := range fns {
		anns := ktAnnotations(f, fn.decl)
		leading, _ := ktLeading(f, fn.decl)
		for name := range leading {
			anns[name] = nil
		}
		for name := range anns {
			if jvmEntryAnnotations[name] {
				out = append(out, facts.Entry{Path: f.path, Line: line(fn.decl), Symbol: fn.id})
				break
			}
		}
	}
	top := tfunc{own: f.unit}
	walk(f.root, func(n *node) bool {
		if n.Kind() != "call_expression" || n.NamedChildCount() < 2 {
			return true
		}
		lambda, callee := n.NamedChild(n.NamedChildCount()-1), n.NamedChild(0)
		path := true
		if callee.Kind() == "call_expression" && callee.NamedChildCount() == 2 { // post("/orders") { … }
			if args := named(callee.NamedChild(1)); len(args) > 0 {
				path = strings.HasPrefix(strings.TrimSpace(f.text(args[0])), `"`)
			}
			callee = callee.NamedChild(0)
		}
		if lambda.Kind() == "annotated_lambda" && ktorRoutes[f.text(callee)] && path {
			got := tr.reach(enclosing(fns, n, top), lambda)
			out = append(out, got.entry(f.path, line(n)))
		}
		return true
	})
	return out
}
