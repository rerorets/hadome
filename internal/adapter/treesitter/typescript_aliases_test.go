// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the TypeScript reader
// A variable declared outside the tests that holds a method of an exported instance of a class of
// the repository names that method, so a test calling the variable calls it.
func TestTypeScriptAliasOfAnInstancesMethodCallsTheMethod(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"src/api.ts", "export class Api { get(id: string) { return id } }\nexport const api = new Api()\n",
		"src/api.test.ts", `import { api } from './api'

const fetchOne = api.get
it('alias', () => { fetchOne('a') })
`), `alias calls=[src.Api.get×1] unresolved=0 reads=1 drives=false`)
}
