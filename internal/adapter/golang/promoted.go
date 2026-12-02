// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package golang

import (
	"go/ast"
	"strings"
)

// knownMethod returns the ID of the method a call of name on a value of t runs, when the repository
// declares it on t or on a type t embeds that Go promotes it from (b.Append() on a struct embedding
// *store.Store runs store.Store.Append). It is "" otherwise, a method of an embedded
// interface included.
func (s scope) knownMethod(t *vtype, name string) string {
	if t == nil || t.id == "" {
		return ""
	}
	if id, _ := s.dispatch(t, name); s.idx.methods[id] { // an interface's method is not indexed
		return id
	}
	return ""
}

// methodCall returns the ID of the method a call of name on a value of t runs (dispatch), when it is
// one of the repository's that the test may call. It is "" for any other call, a method promoted
// from an embedded interface included.
func (w *walker) methodCall(t *vtype, name string) string {
	if t == nil || t.id == "" {
		return ""
	}
	id, through := w.dispatch(t, name)
	if through {
		return ""
	}
	if ast.IsExported(name) || w.ownType(id[:strings.LastIndex(id, ".")]) {
		return id
	}
	return ""
}

// dispatch returns the ID of the method a call of name on a value of t, a type of the repository, runs:
// t's own, or the one promoted from a type t embeds. When it knows neither, it is t's under that
// name. through is true when the method is promoted from an embedded interface, so that the call
// runs whatever value the interface holds.
func (s scope) dispatch(t *vtype, name string) (id string, through bool) {
	own := t.id + "." + name
	if s.idx.methods[own] {
		return own, false
	}
	if e := s.promoted(t, name); e != nil {
		return e.id + "." + name, e.isInterface()
	}
	return own, false
}

// promoted returns the type t embeds that Go promotes name from, or nil. It looks level by level, as
// Go does: the shallowest level that has it wins. A level where an embedded type cannot be read (a
// type of another module, or one declared in a test file, whose methods are not indexed) may have it
// too, so the search stops there rather than guess a deeper one. Two at the same level do not
// compile, so the search stops there too. A level holds each type once, so that types embedding each
// other cannot make it grow.
func (s scope) promoted(t *vtype, name string) *vtype {
	level := map[string]*vtype{t.id: t}
	for depth := 0; depth < maxDepth && len(level) > 0; depth++ {
		next := map[string]*vtype{}
		var found []*vtype
		unknown := false
		for _, l := range level {
			for _, e := range l.embedded() {
				switch {
				case e == nil || e.id == "":
					unknown = true
				case s.idx.methods[e.id+"."+name]:
					found = append(found, e)
				case e.isInterface():
					switch e.lists(name) {
					case listed:
						found = append(found, e)
					case maybeListed:
						unknown = true
					}
				default:
					next[e.id] = e
				}
			}
		}
		switch {
		case len(found) == 1:
			return found[0]
		case len(found) > 1 || unknown:
			return nil
		}
		level = next
	}
	return nil
}

// embedded returns the types of a struct's embedded fields, nil for one the adapter cannot read.
func (t *vtype) embedded() []*vtype {
	e, in := t.shape()
	st, ok := e.(*ast.StructType)
	if !ok {
		return nil
	}
	var out []*vtype
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			out = append(out, in.resolve(f.Type))
		}
	}
	return out
}

type listing int

const (
	unlisted listing = iota
	listed
	maybeListed // by an interface the interface embeds
)

// lists reports whether an interface lists the method.
func (t *vtype) lists(name string) listing {
	e, _ := t.shape()
	it, ok := e.(*ast.InterfaceType)
	if !ok {
		return unlisted
	}
	out := unlisted
	for _, m := range it.Methods.List {
		for _, n := range m.Names {
			if n.Name == name {
				return listed
			}
		}
		if len(m.Names) == 0 {
			out = maybeListed
		}
	}
	return out
}
