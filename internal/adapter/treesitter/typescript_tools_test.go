// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"strings"
	"testing"

	"github.com/rerorets/hadome/internal/config"
)

// viewpoint: behaviour
// target: the TypeScript reader
// A test that loads a module with a bare await import('./m') runs what the module does when loaded,
// so it calls the module's unit; a module it loads into a name is not called for that alone.
func TestTypeScriptBareImportInATestCallsTheModule(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"src/boot/setup.ts", "console.log('ready')\n",
		"src/boot/other.ts", "console.log('other')\n",
		"src/run.test.ts", `it('loads', async () => { await import('./boot/setup') })
it('named', async () => { const m = await import('./boot/other'); expect(m).toBeDefined() })
`), `loads calls=[src/boot×1] unresolved=0 reads=0 drives=false
named calls=[] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// A call configuration names as a hazard is that hazard, and not also a call of the function of the
// repository it names.
func TestTypeScriptConfiguredHazardIsNotACall(t *testing.T) {
	a := analyzeWith(t, "typescript", tree(
		"src/util.ts", "export function wait(ms: number) { return ms }\nexport function twice(n: number) { return n * 2 }\n",
		"src/util.test.ts", `import { wait, twice } from './util'

it('waits', () => { wait(10); expect(twice(2)).toBe(4) })
`), config.Analysis{Hazards: map[string][]string{"sleep": {"wait"}}})
	var tests []string
	for _, line := range strings.Split(summary(a), "\n") {
		if strings.HasPrefix(line, "test ") {
			tests = append(tests, line)
		}
	}
	expect(t, strings.Join(tests, "\n"), `test "waits" calls=[src.twice×1/1] hazards=[sleep] skip=false:"" unresolved=0`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// test.skip(), test.fixme() and the fake timers are tools of the test, not calls: they count as no
// call hadome could not identify, even when test or vi comes from a file hadome cannot find.
func TestTypeScriptSkipsAndFakeTimersAreNotCalls(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"src/store.ts", "export function append(x: number) { return x }\n",
		"e2e/store.spec.ts", `import { append } from '../src/store'
import { test } from './fixtures'
import { vi } from './testing'

test('skip', () => { test.skip(); append(1) })
test('fixme', () => { test.fixme(); append(1) })
test('fake', () => { vi.useFakeTimers(); append(1) })
`), `fake calls=[src.append×1] unresolved=0 reads=0 drives=false
fixme calls=[src.append×1] unresolved=0 reads=0 drives=false
skip calls=[src.append×1] unresolved=0 reads=0 drives=false`)
}
