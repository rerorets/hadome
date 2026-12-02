// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

// The names and members the code of a function uses, as tracing reads them.

// memberName reports whether an identifier is the member side of a member access.
func (tr *tracing) memberName(n *node) bool {
	p := n.Parent()
	if p == nil {
		return false
	}
	_, name := tr.syn.member(tr.f, p)
	return name != nil && name.Id() == n.Id()
}

// name records the use of a bare name.
func (tr *tracing) name(fn tfunc, n *node, got *reached) {
	x := tr.f.text(n)
	if _, local := tr.locals[x]; local {
		return
	}
	if b, ok := tr.binds[x]; ok {
		tr.use(b, got)
		return
	}
	switch {
	case fn.class != "" && (tr.funcs[fn.class+"."+x] || tr.classes[fn.class] && tr.syn.bareCall != nil && tr.syn.bareCall(n)):
		got.call(fn.class + "." + x)
	case tr.funcs[fn.own+"."+x]:
		got.call(fn.own + "." + x)
	default:
		if v, ok := tr.values[x]; ok && !tr.seen[x] { // a value made from another reaches what that one does
			tr.seen[x] = true
			held := got.held
			got.held = true
			tr.reachInto(fn, v, got)
			got.held = held
		}
	}
}

// use records the use of what a name binds.
func (tr *tracing) use(b tbind, got *reached) {
	switch {
	case b.io:
		got.io = true
	case tr.funcs[b.id]:
		got.call(b.id)
	case b.unit != "":
		got.units[b.unit] = true
	}
}

// memberOf records a.b where a is the object itself, a variable or field of a known type, a name
// the file binds, a field of the object itself or a new object of a known class. It reports
// whether a is the object itself or a name it knew, which then needs no reading of its own.
func (tr *tracing) memberOf(fn tfunc, obj *node, name string, got *reached) bool {
	if tr.self(obj) {
		if fn.class != "" && tr.callable(fn.class, fn.class+"."+name) {
			got.call(fn.class + "." + name)
		}
		return true
	}
	var b tbind
	known := tr.syn.idents[obj.Kind()]
	if known {
		if b, known = tr.named(tr.f.text(obj)); !known {
			return false
		}
	} else {
		b = tr.object(fn, obj)
	}
	cast := known && tr.asked[tr.f.text(obj)]
	switch {
	case b.io:
		got.io = true
	case b.id != "" && tr.funcs[tr.memberID(b.id, name)]:
		tr.callMember(tr.memberID(b.id, name), cast, got)
	default:
		if tr.classes[b.id] { // a method the type may inherit (lineage)
			tr.callMember(b.id+"."+name, cast, got)
		}
		if b.unit != "" {
			got.units[b.unit] = true
		}
	}
	return known
}

// callMember records a call of a member, on a value taken out by a cast or not.
func (tr *tracing) callMember(id string, cast bool, got *reached) {
	if cast {
		got.ask(id)
	} else {
		got.call(id)
	}
}

// callable reports whether id, a member of the repository's function, class or module of, may be a
// function or method: one of funcs, or a member of a type that may inherit it.
func (tr *tracing) callable(of, id string) bool { return tr.funcs[id] || tr.classes[of] }
