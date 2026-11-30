// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package golang

import (
	"testing"
	"testing/fstest"

	"github.com/rerorets/hadome/internal/config"
)

const valueStore = `package store

// Store keeps rows.
type Store struct{}

// New makes a Store.
func New() *Store { return &Store{} }

// Add adds a row.
func (s *Store) Add(row string) int { return 1 }

// Named makes a Store with a name.
func Named(name string) *Store { return &Store{} }

// Loop names itself and has no type.
var Loop = Loop
`

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "How each language is read": the type of a value is read through a pointer it is taken
// from (*p), a channel it is received from (<-ch), an element of a map declared with its type
// (m["a"]), a part of a slice (list[1:]), and a field embedded by its type (h.Store).
func TestGoValueTypesAreReadThroughOperators(t *testing.T) {
	got := callsByTest(t, fstest.MapFS{
		"go.mod":         {Data: []byte("module example.com/app\n")},
		"store/store.go": {Data: []byte(valueStore)},
		"store/store_test.go": {Data: []byte(`package store_test

import (
	"testing"

	"example.com/app/store"
)

type holder struct {
	*store.Store
	n int
}

func TestDeref(t *testing.T) {
	var p **store.Store
	(*p).Add("x")
}

func TestReceive(t *testing.T) {
	var ch chan *store.Store
	(<-ch).Add("x")
}

func TestMapElement(t *testing.T) {
	var m map[string]*store.Store
	m["a"].Add("x")
}

func TestSliced(t *testing.T) {
	var list []*store.Store
	list[1:][0].Add("x")
}

func TestEmbedded(t *testing.T) {
	var h holder
	h.Store.Add("x")
}
`)},
	})
	expect(t, got, `TestDeref calls=[example.com/app/store.Store.Add×1] unresolved=0
TestEmbedded calls=[example.com/app/store.Store.Add×1] unresolved=0
TestMapElement calls=[example.com/app/store.Store.Add×1] unresolved=0
TestReceive calls=[example.com/app/store.Store.Add×1] unresolved=0
TestSliced calls=[example.com/app/store.Store.Add×1] unresolved=0`)
}

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "How each language is read": a package-level variable whose initial value refers to
// itself does not compile, through parentheses, a pointer, an address, a channel, an index, a
// slice, a field of it or a literal holding it, or of another variable that refers back to it. Reading its type
// stops: a method called on it is a call hadome cannot identify, and a table built from it holds
// no function.
func TestGoSelfReferringVariablesStopBeingRead(t *testing.T) {
	got := callsByTest(t, fstest.MapFS{
		"go.mod":         {Data: []byte("module example.com/app\n")},
		"store/store.go": {Data: []byte(valueStore)},
		"store/store_test.go": {Data: []byte(`package store_test

import (
	"testing"

	"example.com/app/store"
)

var paren = (paren)

var star = *star

var addr = &addr

var recv = <-recv

var index = index[0]

var slice = slice[1:]

var field = field.next

var pair, other = other, pair

var fns = []func(){fns}

var row = struct{ f func() }{row}

func TestParen(t *testing.T) { paren.Add("x") }

func TestStar(t *testing.T) { star.Add("x") }

func TestAddr(t *testing.T) { addr.Add("x") }

func TestRecv(t *testing.T) { recv.Add("x") }

func TestIndex(t *testing.T) { index.Add("x") }

func TestSlice(t *testing.T) { slice.Add("x") }

func TestField(t *testing.T) { field.Add("x") }

func TestPair(t *testing.T) { pair.Add("x") }

func TestRows(t *testing.T) {
	for _, fn := range fns {
		fn()
	}
}

func TestCells(t *testing.T) { row.f() }

func TestProduct(t *testing.T) { store.Loop.Add("x") }
`)},
	})
	expect(t, got, `TestAddr calls=[] unresolved=1
TestCells calls=[] unresolved=1
TestField calls=[] unresolved=1
TestIndex calls=[] unresolved=1
TestPair calls=[] unresolved=1
TestParen calls=[] unresolved=1
TestProduct calls=[] unresolved=1
TestRecv calls=[] unresolved=1
TestRows calls=[] unresolved=0
TestSlice calls=[] unresolved=1
TestStar calls=[] unresolved=1`)
}

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// Design "What a test takes from outside its body": the initial value of a package-level variable
// of the test package runs once for the test, however many times the test uses it, and the strings
// written in it are not the test's.
func TestGoPackageVariablesRunOnceWithoutTheirStrings(t *testing.T) {
	test := `package store_test

import (
	"testing"

	"example.com/app/store"
)

var shared = store.Named("SELECT 1")

func TestTwice(t *testing.T) {
	shared.Add("x")
	shared.Add("y")
}
`
	expect(t, callsByTest(t, fstest.MapFS{
		"go.mod":              {Data: []byte("module example.com/app\n")},
		"store/store.go":      {Data: []byte(valueStore)},
		"store/store_test.go": {Data: []byte(test)},
	}), `TestTwice calls=[example.com/app/store.Named×1 example.com/app/store.Store.Add×2] unresolved=0`)
	checkTexts(t, textsOf(t, config.Analysis{}, valueStore, test), []string{
		`TestTwice store/store_test.go:12 "x" holes=[] sink= dynamic=false ×1`,
		`TestTwice store/store_test.go:13 "y" holes=[] sink= dynamic=false ×1`,
	})
}
