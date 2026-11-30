// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the TypeScript reader
// A specifier that two packages' names begin resolves to the package with the longer name, whatever
// the order of their directories.
func TestTypeScriptLongestPackageNameWins(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"packages/a/package.json", `{ "name": "@acme/ui" }`,
		"packages/a/src/index.ts", "export function button() { return 1 }\n",
		"packages/b/package.json", `{ "name": "@acme/ui/icons" }`,
		"packages/b/src/index.ts", "export function icon() { return 1 }\n",
		"apps/web/src/view.test.ts", `import { button } from '@acme/ui'
import { icon } from '@acme/ui/icons'

it('button', () => { button() })
it('icon', () => { icon() })
`), `button calls=[packages/a/src.button×1] unresolved=0 reads=0 drives=false
icon calls=[packages/b/src.icon×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// When two package.json files give the same name, the name resolves to the one whose directory
// comes first in path order, on every run.
func TestTypeScriptDuplicatePackageNamesResolveTheSameEveryRun(t *testing.T) {
	files := []string{
		"libs/one/package.json", `{ "name": "store" }`,
		"libs/one/src/index.ts", "export function append(x: number) { return x }\n",
		"libs/two/package.json", `{ "name": "store" }`,
		"libs/two/src/index.ts", "export function append(x: number) { return x }\n",
		"libs/three/package.json", `{ "name": "other" }`,
		"libs/three/src/index.ts", "export function drain() { return 0 }\n",
		"apps/web/src/store.test.ts", "import { append } from 'store'\n\nit('appends', () => { append(1) })\n",
	}
	// The directories are read from a map; each run orders them afresh, so many runs would show an
	// order that depends on the run.
	for range 20 {
		expect(t, testReach(t, "typescript", files...), "appends calls=[libs/one/src.append×1] unresolved=0 reads=0 drives=false")
	}
}
