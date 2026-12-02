// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"fmt"
	"testing"
)

// viewpoint: behaviour
// target: treesitter.settleCalls
// Settling a function's calls moves each inherited one to the method that runs and drops one that
// lands on none. Two calls landing on one method are one, first made at the earlier line, and made
// only on values taken out by a cast only when both were. The lines of the calls through a declared
// type stay, and what comes out is sorted.
func TestSettlingCallsMergesThoseLandingOnOneMethod(t *testing.T) {
	moved := map[string]string{"b.Sub.m": "b.Store.m", "c.Sub.gone": ""}
	inherited := func(id string) string {
		if m, ok := moved[id]; ok {
			return m
		}
		return id
	}
	calls := []string{"b.Sub.m", "z.Z.q", "a.Own.f", "c.Sub.gone", "b.Store.m"}
	at := map[string]int{"b.Sub.m": 3, "z.Z.q": 1, "a.Own.f": 5, "c.Sub.gone": 2, "b.Store.m": 7, "x.Port.through": 8}
	asked := []string{"b.Sub.m", "a.Own.f", "z.Z.q"}
	gotCalls, gotAt, gotAsked := settleCalls(calls, at, asked, inherited)
	got := fmt.Sprint(gotCalls, gotAt, gotAsked)
	want := "[a.Own.f b.Store.m z.Z.q] map[a.Own.f:5 b.Store.m:3 x.Port.through:8 z.Z.q:1] [a.Own.f z.Z.q]"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// viewpoint: behaviour
// target: treesitter.lineage.method
// An inherited method is the first declaration along the language's order. In Python's order (C3)
// a class named later can come before a base both inherit from; a base hadome cannot read stops the
// lookup where it comes, and one named twice is one class; a class whose bases admit no order, that
// is its own base, or that inherits from such a class, is left alone. Depth first, a base hadome
// cannot read stops the lookup unless it is passed, as Rust's traits of other crates are.
func TestInheritedMethodsFollowTheLanguagesOrder(t *testing.T) {
	types := map[string]bool{}
	for _, c := range []string{"Store", "Left", "Right", "Both", "Tangled", "Child", "Looped", "Back", "Mixed",
		"Later", "Twice", "Erasing", "Framed", "Plain", "Mid", "Sub", "Ring", "Back2", "Crate"} {
		types[c] = true
	}
	funcs := map[string]bool{"Store.m": true, "Right.m": true, "Tangled.close": true, "Back.m": true,
		"Erasing.erase": true, "Back2.m": true}
	python := lineage{c3: true, bases: map[string][]string{
		"Left": {"Store"}, "Right": {"Store"}, "Both": {"Left", "Right"}, "Tangled": {"Store", "Left"},
		"Child": {"Tangled"}, "Looped": {"Back"}, "Back": {"Looped"}, "Mixed": {"Mixin", "Store"},
		"Later": {"Store", "Mixin"}, "Twice": {"Mixin", "Left", "Mixin"},
	}}
	depth := lineage{bases: map[string][]string{
		"Framed": {"", "Erasing"}, "Plain": {"Erasing"}, "Mid": {"Store"}, "Sub": {"Mid"},
		"Ring": {"Back2"}, "Back2": {"Ring"},
	}}
	crate := lineage{passUnread: true, bases: map[string][]string{"Crate": {"", "Erasing"}}}
	cases := []struct {
		in        lineage
		call, got string
	}{
		{python, "Both.m", "Right.m"},
		{python, "Left.m", "Store.m"},
		{python, "Tangled.m", ""},
		{python, "Child.close", ""},
		{python, "Looped.m", ""},
		{python, "Mixed.m", ""},
		{python, "Later.m", "Store.m"},
		{python, "Twice.m", ""},
		{python, "Store.m", ""}, // declared, not inherited
		{depth, "Sub.m", "Store.m"},
		{depth, "Plain.erase", "Erasing.erase"},
		{depth, "Framed.erase", ""},
		{depth, "Ring.m", "Back2.m"},
		{depth, "Nowhere.m", ""},
		{depth, "m", ""},
		{crate, "Crate.erase", "Erasing.erase"},
	}
	for _, c := range cases {
		if got := c.in.method(c.call, funcs, types); got != c.got {
			t.Errorf("%s: got %q, want %q", c.call, got, c.got)
		}
	}
}
