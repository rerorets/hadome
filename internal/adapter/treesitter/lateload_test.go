// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Python reader
// Design "Modules loaded later": importlib.import_module of a module of the repository named by a
// string, in the test or at the top of the file, and importlib.reload of such a module, are read as
// an import of it. A module named by anything but a string is not.
func TestPythonImportlibLoadsAModule(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"app/store.py", "def append(x):\n    return x\n",
		"tests/test_store.py", `import importlib
from importlib import import_module, reload

top = importlib.import_module("app.store")


def test_local():
    mod = importlib.import_module("app.store")
    assert mod.append(1)


def test_reload():
    mod = reload(import_module("app.store"))
    assert mod.append(1)


def test_top():
    assert top.append(1)


def test_computed():
    name = "app.store"
    mod = importlib.import_module(name)
    assert mod.append(1)
`), `test_computed calls=[] unresolved=1 reads=0 drives=false
test_local calls=[app/store.append×1] unresolved=0 reads=0 drives=false
test_reload calls=[app/store.append×1] unresolved=0 reads=0 drives=false
test_top calls=[app/store.append×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Modules loaded later": a member of what import() loads, (await import('./m')).name or
// .default, assigned in a hook names that export, and vi.importActual and jest.requireActual load
// the real module like import(), also when the grammar misreads their type argument.
func TestTypeScriptMembersOfLoadedModulesAndRealModules(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"src/agg.ts", "export default function aggregate(x: number) { return x }\nexport function named(x: number) { return x }\n",
		"src/agg.test.ts", `let aggregate: (x: number) => number
let named: (x: number) => number
beforeAll(async () => {
  aggregate = (await import('./agg')).default
  named = (await import('./agg')).named
})
it('default', () => { expect(aggregate(1)).toBe(1) })
it('named', () => { expect(named(1)).toBe(1) })
it('actual', async () => {
  const real = await vi.importActual<typeof import('./agg')>('./agg')
  expect(real.named(1)).toBe(1)
})
it('required', () => {
  const real = jest.requireActual('./agg')
  expect(real.named(1)).toBe(1)
})
`), `actual calls=[src.named×1] unresolved=0 reads=0 drives=false
default calls=[src.aggregate×1] unresolved=0 reads=0 drives=false
named calls=[src.named×1] unresolved=0 reads=0 drives=false
required calls=[src.named×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Modules loaded later": a module loaded into an outer variable by an assignment at the top
// of the file or directly in a describe block, not only in a hook, names that module, and a member
// of it taken there names that export.
func TestTypeScriptModulesAssignedOutsideAHook(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"src/agg.ts", "export default function aggregate(x: number) { return x }\nexport function named(x: number) { return x }\n",
		"src/agg.test.ts", `let mod: any
mod = await import('./agg')
let picked: (x: number) => number
picked = (await import('./agg')).named
describe('block', () => {
  let agg: any
  agg = require('./agg')
  it('block', () => { expect(agg.named(1)).toBe(1) })
})
it('top', () => { expect(mod.named(1)).toBe(1) })
it('member', () => { expect(picked(1)).toBe(1) })
`), `block block calls=[src.named×1] unresolved=0 reads=0 drives=false
member calls=[src.named×1] unresolved=0 reads=0 drives=false
top calls=[src.named×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader's test fingerprints
// Design "Modules loaded later": what a describe block or a hook loads with import() or require()
// runs for the tests that use what it binds, so it is part of their Body. Tests that differ only in
// which module it loads have different Bodies; tests that load the same one share theirs.
func TestTypeScriptWhatIsLoadedLaterIsPartOfTheBody(t *testing.T) {
	expect(t, bodies(t, "typescript", tree(
		"src/agg.ts", "export default function aggregate(x: number) { return x }\n",
		"src/other.ts", "export default function aggregate(x: number) { return x }\n",
		"src/agg.test.ts", `describe('declared', () => {
  const { default: aggregate } = require('./agg')
  it('agg', () => { expect(aggregate(1)).toBe(1) })
})
describe('declared again', () => {
  const { default: aggregate } = require('./agg')
  it('agg again', () => { expect(aggregate(1)).toBe(1) })
})
describe('declared other', () => {
  const { default: aggregate } = require('./other')
  it('other', () => { expect(aggregate(1)).toBe(1) })
})
describe('hook', () => {
  let aggregate: (x: number) => number
  beforeAll(async () => { aggregate = (await import('./agg')).default })
  it('hook agg', () => { expect(aggregate(1)).toBe(1) })
})
describe('hook other', () => {
  let aggregate: (x: number) => number
  beforeAll(async () => { aggregate = (await import('./other')).default })
  it('hook other', () => { expect(aggregate(1)).toBe(1) })
})
`)), `declared again agg again declared agg
declared other other
hook hook agg
hook other hook other`)
}
