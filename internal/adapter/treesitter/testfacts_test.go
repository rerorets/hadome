// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/rerorets/hadome/internal/config"
	"github.com/rerorets/hadome/internal/facts"
)

// testReach renders what each test reaches: its call targets with how often each is called, how many
// calls it could not identify, how many product values it reads, and whether it drives the
// application from outside.
func testReach(t *testing.T, name string, files ...string) string {
	t.Helper()
	return reachLines(analyze(t, name, tree(files...)), false)
}

// testReachHazards renders what testReach does under a configuration, with the categories of each
// test's hazards.
func testReachHazards(t *testing.T, name string, c config.Analysis, files ...string) string {
	t.Helper()
	return reachLines(analyzeWith(t, name, tree(files...), c), true)
}

func reachLines(a *facts.Analysis, hazards bool) string {
	var out []string
	for _, ts := range a.Tests {
		var targets []string
		for _, c := range ts.Calls {
			targets = append(targets, fmt.Sprintf("%s×%d", c.Target, c.Times))
		}
		line := fmt.Sprintf("%s calls=%v unresolved=%d reads=%d drives=%t", ts.Name, targets, ts.Unresolved, ts.Reads, ts.Drives)
		if hazards {
			var cats []string
			for _, h := range ts.Hazards {
				cats = append(cats, string(h.Category))
			}
			line += fmt.Sprintf(" hazards=%v", cats)
		}
		out = append(out, line)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}
