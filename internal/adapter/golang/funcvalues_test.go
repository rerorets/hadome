// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package golang

import (
	"testing"
	"testing/fstest"
)

const funcStore = `package store

// Store keeps rows.
type Store struct{}

// Build doubles x.
func (Store) Build(x int) int { return x * 2 }

// Append adds one.
func Append(x int) int { return x + 1 }

// Remove subtracts one.
func Remove(x int) int { return x - 1 }

// Cases builds a table.
func Cases() []func(int) int { return nil }
`

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "What a test takes from outside its body": a package-level variable of the test package that holds a
// function or method value is that function, and one that holds a list of them holds all of them:
// calling it, or an element ranged out of it, calls each. A local of the same name hides it.
func TestGoPackageVariablesHoldingFunctionsAreThoseFunctions(t *testing.T) {
	got := callsByTest(t, fstest.MapFS{
		"go.mod":         {Data: []byte("module example.com/app\n")},
		"store/store.go": {Data: []byte(funcStore)},
		"store/vars_test.go": {Data: []byte(`package store_test

import "example.com/app/store"

var build = store.Store{}.Build
var fns = []func(int) int{store.Append, store.Remove}
`)},
		"store/store_test.go": {Data: []byte(`package store_test

import "testing"

func TestAlias(t *testing.T) { _ = build(1) }

func TestRangeList(t *testing.T) {
	for _, fn := range fns {
		_ = fn(1)
	}
}

func TestShadowed(t *testing.T) {
	build := func(int) int { return 0 }
	_ = build(1)
}
`)},
	})
	expect(t, got, `TestAlias calls=[example.com/app/store.Store.Build×1] unresolved=0
TestRangeList calls=[example.com/app/store.Append×2 example.com/app/store.Remove×2] unresolved=0
TestShadowed calls=[] unresolved=0`)
}

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "What a test takes from outside its body": a table-driven test that ranges over a literal table and
// calls a field of the row calls the function every row holds there, matched by key or by position,
// in a slice or a map, local or at the package level. A function literal in a row is walked with
// the table, so its calls are the test's and calling the field is no unresolved call. A table built
// by a function is not read, so calling its field stays unresolved.
func TestGoTableDrivenTestsCallWhatTheRowsHold(t *testing.T) {
	got := callsByTest(t, fstest.MapFS{
		"go.mod":         {Data: []byte("module example.com/app\n")},
		"store/store.go": {Data: []byte(funcStore)},
		"store/store_test.go": {Data: []byte(`package store_test

import (
	"testing"

	"example.com/app/store"
)

var cases = []struct {
	name string
	run  func() int
}{
	{"a", func() int { return store.Append(1) }},
}

func TestPositional(t *testing.T) {
	tests := []struct {
		run func(int) int
	}{{store.Append}, {store.Remove}}
	for _, tc := range tests {
		_ = tc.run(1)
	}
}

func TestKeyedMap(t *testing.T) {
	tests := map[string]struct {
		name string
		run  func(int) int
	}{"a": {run: store.Remove}}
	for _, tc := range tests {
		_ = tc.run(1)
	}
}

func TestPackageLiterals(t *testing.T) {
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { _ = tc.run() })
	}
}

func TestBuilt(t *testing.T) {
	for _, run := range store.Cases() {
		_ = run(1)
	}
	tests := []struct{ run func(int) int }{}
	tests = append(tests, struct{ run func(int) int }{store.Append})
	var tc struct{ run func(int) int }
	_ = tc.run(1)
}
`)},
	})
	expect(t, got, `TestBuilt calls=[example.com/app/store.Cases×1] unresolved=1
TestKeyedMap calls=[example.com/app/store.Remove×2] unresolved=0
TestPackageLiterals calls=[example.com/app/store.Append×1] unresolved=0
TestPositional calls=[example.com/app/store.Append×2 example.com/app/store.Remove×2] unresolved=0`)
}

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "What a test takes from outside its body": a table is read whatever shape holds its rows.
// A named table or row type, a row whose type the literal leaves out, a method value in a row, a
// struct or a list nested in a row, and a list of lists all give the field or element the test
// calls the functions every row holds there. A list of function literals is walked where it is
// written, so calling an element is no unresolved call. A field holding no function keeps its
// declared type.
func TestGoTablesOfEveryShapeCallWhatTheRowsHold(t *testing.T) {
	got := callsByTest(t, fstest.MapFS{
		"go.mod":         {Data: []byte("module example.com/app\n")},
		"store/store.go": {Data: []byte(funcStore)},
		"store/store_test.go": {Data: []byte(`package store_test

import (
	"testing"

	"example.com/app/store"
)

type table []struct{ run func(int) int }

type row struct{ run func(int) int }

type inner struct{ run func(int) int }

func TestNamedTable(t *testing.T) {
	for _, tc := range (table{{store.Append}}) {
		_ = tc.run(1)
	}
}

func TestNamedRows(t *testing.T) {
	for _, tc := range []row{{store.Remove}, row{store.Append}} {
		_ = tc.run(1)
	}
}

func TestMethodValueRow(t *testing.T) {
	for _, tc := range []row{{store.Store{}.Build}} {
		_ = tc.run(1)
	}
}

func TestNestedStruct(t *testing.T) {
	tests := []struct{ in inner }{{in: inner{store.Append}}}
	for _, tc := range tests {
		_ = tc.in.run(1)
	}
}

func TestNestedList(t *testing.T) {
	tests := []struct{ fns []func(int) int }{{fns: []func(int) int{store.Remove}}}
	for _, tc := range tests {
		for _, fn := range tc.fns {
			_ = fn(1)
		}
	}
}

func TestValueField(t *testing.T) {
	tests := []struct {
		s   *store.Store
		run func(int) int
	}{{&store.Store{}, store.Append}}
	for _, tc := range tests {
		_ = tc.s.Build(tc.run(1))
	}
}

func TestListOfLiterals(t *testing.T) {
	tests := []func() int{func() int { return store.Remove(1) }}
	for _, fn := range tests {
		_ = fn()
	}
}

func TestListOfLists(t *testing.T) {
	for _, fns := range [][]func(int) int{{store.Append}, {store.Remove}} {
		for _, fn := range fns {
			_ = fn(1)
		}
	}
}
`)},
	})
	expect(t, got, `TestListOfLists calls=[example.com/app/store.Append×2 example.com/app/store.Remove×2] unresolved=0
TestListOfLiterals calls=[example.com/app/store.Remove×1] unresolved=0
TestMethodValueRow calls=[example.com/app/store.Store.Build×2] unresolved=0
TestNamedRows calls=[example.com/app/store.Append×2 example.com/app/store.Remove×2] unresolved=0
TestNamedTable calls=[example.com/app/store.Append×2] unresolved=0
TestNestedList calls=[example.com/app/store.Remove×2] unresolved=0
TestNestedStruct calls=[example.com/app/store.Append×2] unresolved=0
TestValueField calls=[example.com/app/store.Append×2 example.com/app/store.Store.Build×2] unresolved=0`)
}

// expect fails the test when got is not want, showing both.
func expect(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got:\n%s\n\nwant:\n%s", got, want)
	}
}
