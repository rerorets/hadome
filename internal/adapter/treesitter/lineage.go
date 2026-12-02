// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"slices"
	"sort"
	"strings"

	"github.com/rerorets/hadome/internal/facts"
)

// A method a class inherits is called on a value of the class under the class's name: a test that
// calls new TestStore().append() is read as calling TestStore.append, which no symbol is when
// TestStore extends Store and only Store declares it. lineage is what the language's reading found
// a type inherits from, and settle moves such calls to the method that runs, once every file is
// read (docs/design/adapters-treesitter.md, "Inherited methods").

// lineage holds, by type, the types it takes methods from, in the order they were written: the
// class it extends and the interfaces it implements, a Rust trait it implements or the type it
// dereferences to. An ID that is not one of the repository's types is one hadome cannot read.
type lineage struct {
	bases map[string][]string
	// c3 orders the lookup as Python does (C3); otherwise it is depth first, in written order.
	c3 bool
	// passUnread goes past a type hadome cannot read instead of stopping there. A Rust trait of
	// another crate cannot hide a method of the repository's of the same name: calling it would
	// be ambiguous, which does not compile.
	passUnread bool
}

// add records the types id takes methods from, after those already recorded.
func (l *lineage) add(id string, bases ...string) {
	if l.bases == nil {
		l.bases = map[string][]string{}
	}
	l.bases[id] = append(l.bases[id], bases...)
}

// method returns the ID of the method a call of id, <type>.<name>, runs when the type does not
// declare it but inherits it, or "". The types are looked up in the language's order; one hadome
// cannot read may declare it too, so the lookup stops there.
func (l lineage) method(id string, funcs, types map[string]bool) string {
	dot := strings.LastIndex(id, ".")
	if dot < 0 || !types[id[:dot]] {
		return ""
	}
	name := id[dot:]
	for _, t := range l.order(id[:dot], types) {
		if t == "" {
			return ""
		}
		if funcs[t+name] {
			return t + name
		}
	}
	return ""
}

// order lists the types a method of id is looked up in after id itself, "" for one hadome cannot
// read.
func (l lineage) order(id string, types map[string]bool) []string {
	if l.c3 {
		if m, ok := l.linear(id, types, map[string]bool{}); ok {
			return m[1:]
		}
		return nil // Python cannot make the class; nothing is assumed
	}
	var out []string
	seen := map[string]bool{}
	var visit func(t string)
	visit = func(t string) {
		for _, b := range l.bases[t] {
			switch {
			case !types[b]:
				if !l.passUnread {
					out = append(out, "")
				}
			case !seen[b]:
				seen[b] = true
				out = append(out, b)
				visit(b)
			}
		}
	}
	visit(id)
	return out
}

// linear is the C3 linearization of id, with "" for each base hadome cannot read, which the lineage
// holds as written (pyClass.lineage), so that one named twice is one class. It reports false
// when the bases admit none, or when a class is its own base.
func (l lineage) linear(id string, types map[string]bool, walking map[string]bool) ([]string, bool) {
	if walking[id] {
		return nil, false
	}
	walking[id] = true
	defer delete(walking, id)
	var seqs [][]string
	var direct []string
	for _, b := range l.bases[id] {
		if !types[b] {
			b = "\x00" + b // a class of its own, which no type's ID is
			seqs = append(seqs, []string{b})
		} else {
			m, ok := l.linear(b, types, walking)
			if !ok {
				return nil, false
			}
			seqs = append(seqs, m)
		}
		direct = append(direct, b)
	}
	merged, ok := c3(append(seqs, direct))
	if !ok {
		return nil, false
	}
	out := []string{id}
	for _, t := range merged {
		if strings.HasPrefix(t, "\x00") {
			t = ""
		}
		out = append(out, t)
	}
	return out, true
}

// c3 merges linearizations: it takes, each time, the first head that is in no other tail.
func c3(seqs [][]string) ([]string, bool) {
	var out []string
	for {
		seqs = slices.DeleteFunc(seqs, func(s []string) bool { return len(s) == 0 })
		if len(seqs) == 0 {
			return out, true
		}
		head := ""
		for _, s := range seqs {
			if !slices.ContainsFunc(seqs, func(o []string) bool { return slices.Contains(o[1:], s[0]) }) {
				head = s[0]
				break
			}
		}
		if head == "" {
			return nil, false
		}
		out = append(out, head)
		for i, s := range seqs {
			if s[0] == head {
				seqs[i] = s[1:]
			}
		}
	}
}

// settle moves the calls of inherited methods to the methods that run. A test keeps a call it
// cannot move, as it did before; the code of the product keeps only the calls of its functions and
// methods, so it drops one.
func (l lineage) settle(a *facts.Analysis) {
	funcs, types := map[string]bool{}, map[string]bool{}
	for _, s := range a.Symbols {
		switch s.Kind {
		case facts.SymbolFunction, facts.SymbolMethod:
			funcs[s.ID] = true
		case facts.SymbolType, facts.SymbolInterface:
			types[s.ID] = true
		}
	}
	// inherited returns what a call of id becomes: itself, the inherited method, or "" when id is a
	// member of one of the repository's types that neither it nor what it inherits declares.
	inherited := func(id string) string {
		if funcs[id] || types[id] {
			return id
		}
		if m := l.method(id, funcs, types); m != "" {
			return m
		}
		if dot := strings.LastIndex(id, "."); dot > 0 && types[id[:dot]] {
			return ""
		}
		return id
	}
	for i := range a.Tests {
		a.Tests[i].Calls = settleTestCalls(a.Tests[i].Calls, inherited)
	}
	for i := range a.Symbols {
		s := &a.Symbols[i]
		s.Calls, s.CallAt, s.Asserted = settleCalls(s.Calls, s.CallAt, s.Asserted, inherited)
	}
	for i := range a.Entries {
		e := &a.Entries[i]
		e.Calls, e.CallAt, e.Asserted = settleCalls(e.Calls, e.CallAt, e.Asserted, inherited)
	}
	for i := range a.Files {
		f := &a.Files[i]
		f.Calls, f.CallAt, f.Asserted = settleCalls(f.Calls, f.CallAt, f.Asserted, inherited)
	}
}

// settleTestCalls moves a test's calls, merging those that land on one method.
func settleTestCalls(calls []facts.Call, inherited func(string) string) []facts.Call {
	if !slices.ContainsFunc(calls, func(c facts.Call) bool { return inherited(c.Target) != c.Target }) {
		return calls
	}
	var out []facts.Call
	at := map[string]int{}
	for _, c := range calls {
		if m := inherited(c.Target); m != "" {
			c.Target = m
		}
		if i, ok := at[c.Target]; ok {
			out[i].Times += c.Times
			out[i].Scopes = max(out[i].Scopes, c.Scopes)
			continue
		}
		at[c.Target] = len(out)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Target < out[j].Target })
	return out
}

// settleCalls moves the calls of a piece of product code, with the lines they are first made at
// (at also holds the calls through a declared type, which stay) and those made only on values taken
// out by a cast. A call that lands on no method is dropped.
func settleCalls(calls []string, at map[string]int, asked []string, inherited func(string) string) ([]string, map[string]int, []string) {
	if !slices.ContainsFunc(calls, func(c string) bool { return inherited(c) != c }) {
		return calls, at, asked
	}
	outCalls := []string{}
	var outAt map[string]int
	for k, v := range at {
		if !slices.Contains(calls, k) {
			if outAt == nil {
				outAt = map[string]int{}
			}
			outAt[k] = v
		}
	}
	onlyAsked := map[string]bool{}
	for _, c := range calls {
		m := inherited(c)
		if m == "" {
			continue
		}
		if line, ok := at[c]; ok {
			if outAt == nil {
				outAt = map[string]int{}
			}
			if old, seen := outAt[m]; !seen || line < old {
				outAt[m] = line
			}
		}
		cast := slices.Contains(asked, c)
		if prev, seen := onlyAsked[m]; seen {
			onlyAsked[m] = prev && cast
			continue
		}
		onlyAsked[m] = cast
		outCalls = append(outCalls, m)
	}
	var outAsked []string
	for _, c := range outCalls {
		if onlyAsked[c] {
			outAsked = append(outAsked, c)
		}
	}
	sort.Strings(outCalls)
	sort.Strings(outAsked)
	return outCalls, outAt, outAsked
}
