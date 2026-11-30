// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package golang

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rerorets/hadome/internal/adapter/reuse"
	"github.com/rerorets/hadome/internal/config"
)

// viewpoint: behaviour
// target: golang.Adapter.Analyze
// A test that calls t.Skip gives the reason written as its first argument. A reason that is not a
// string literal is still a reason; a skip with no argument, or with an empty string, gives none.
func TestGoSkipsGiveTheirReason(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":         {Data: []byte("module example.com/app\n")},
		"store/store.go": {Data: []byte("package store\n\n// Append adds one.\nfunc Append(x int) int { return x + 1 }\n")},
		"store/store_test.go": {Data: []byte(`package store_test

import "testing"

func TestLiteral(t *testing.T) { t.Skip("slow on a laptop") }

func TestComputed(t *testing.T) {
	reason := "slow"
	t.Skip(reason)
}

func TestNone(t *testing.T) { t.Skip() }

func TestEmpty(t *testing.T) { t.Skip("") }
`)},
	}
	a, err := Adapter{}.Analyze(reuse.Lone(tree), config.Analysis{}, []string{"store/store.go", "store/store_test.go"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ts := range a.Tests {
		reason := ts.Skip.Reason
		if ts.Name == "TestComputed" && reason != "" {
			reason = "(any)"
		}
		got = append(got, fmt.Sprintf("%s skipped=%t reason=%q", ts.Name, ts.Skip.Skipped, reason))
	}
	sort.Strings(got)
	expect(t, strings.Join(got, "\n"), `TestComputed skipped=true reason="(any)"
TestEmpty skipped=true reason=""
TestLiteral skipped=true reason="slow on a laptop"
TestNone skipped=true reason=""`)
}
