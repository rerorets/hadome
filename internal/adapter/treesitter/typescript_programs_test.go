// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"testing"

	"github.com/rerorets/hadome/internal/config"
)

// tsScriptsTree is a package with one script that calls a function of the repository and one that
// calls none, for tests that run them in a child process.
func tsScriptsTree(test string) []string {
	return []string{
		"web/package.json", "{}\n",
		"web/src/store.ts", "export function append(x: number) { return x }\n",
		"web/scripts/build.mjs", "import { append } from '../src/store'\nappend(1)\n",
		"web/scripts/plain.mjs", "console.log('plain')\n",
		"web/test/run.test.ts", test,
	}
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Programs in a child process": a package that starts programs, taken with require() into
// a module object or into the names of its functions, starts the repository's scripts as an import
// of it does.
func TestTypeScriptRequiredChildProcessRunsScripts(t *testing.T) {
	expect(t, testReach(t, "typescript", tsScriptsTree(`const cp = require('node:child_process')
const { execFileSync } = require('child_process')

it('module', () => { cp.execFileSync('node', ['scripts/build.mjs']) })
it('named', () => { execFileSync('node', ['scripts/plain.mjs']) })
`)...), `module calls=[web/src.append×1] unresolved=0 reads=0 drives=false
named calls=[web/scripts×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Programs in a child process": the name of a script is read through dirname imported on
// its own, the pathname of a URL, and a template without substitutions. A path built from
// __dirname stays anchored at the test's file, so a cwd the call gives does not move it.
func TestTypeScriptScriptPathsReadThroughEachForm(t *testing.T) {
	expect(t, testReach(t, "typescript", tsScriptsTree(`import { execFileSync, fork } from 'node:child_process'
import path, { dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

it('dirname', () => { fork(path.join(dirname(fileURLToPath(import.meta.url)), '../scripts/plain.mjs')) })
it('pathname', () => { fork(new URL('../scripts/plain.mjs', import.meta.url).pathname) })
it('template', () => { fork(`+"`scripts/plain.mjs`"+`) })
it('anchored', () => { execFileSync('node', [path.join(__dirname, '../scripts/plain.mjs')], { cwd: 'scripts' }) })
`)...), `anchored calls=[web/scripts×1] unresolved=0 reads=0 drives=false
dirname calls=[web/scripts×1] unresolved=0 reads=0 drives=false
pathname calls=[web/scripts×1] unresolved=0 reads=0 drives=false
template calls=[web/scripts×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Programs in a child process": a path built from any part hadome cannot read is a call it
// cannot identify, even when the parts it can read name a script: a base of unknown value, a call
// it does not know, a join of such a base, a join with a part that is not a literal, and a template
// with a substitution, alone or as the base.
func TestTypeScriptScriptPathsWithUnreadPartsAreUnresolved(t *testing.T) {
	expect(t, testReach(t, "typescript", tsScriptsTree(`import { fork } from 'node:child_process'
import path from 'node:path'

let root = process.env.ROOT
const name = process.env.NAME

it('unknown base', () => { fork(path.join(root, 'scripts/plain.mjs')) })
it('unknown call', () => { fork(path.join(process.cwd(), 'scripts/plain.mjs')) })
it('nested join', () => { fork(path.join(path.join(process.cwd()), 'scripts/plain.mjs')) })
it('unread part', () => { fork(path.join(path.join(__dirname, name), 'scripts/plain.mjs')) })
it('substitution', () => { fork(`+"`scripts/${name}.mjs`"+`) })
it('substituted base', () => { fork(path.join(`+"`${name}`"+`, 'scripts/plain.mjs')) })
`)...), `nested join calls=[] unresolved=1 reads=0 drives=false
substituted base calls=[] unresolved=1 reads=0 drives=false
substitution calls=[] unresolved=1 reads=0 drives=false
unknown base calls=[] unresolved=1 reads=0 drives=false
unknown call calls=[] unresolved=1 reads=0 drives=false
unread part calls=[] unresolved=1 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Programs in a child process": a call that starts a program and is also a hazard the
// configuration names counts as both: the hazard, and the call of what the script it runs runs.
// One given no arguments counts the hazard alone.
func TestTypeScriptConfiguredHazardThatRunsAScriptCountsBoth(t *testing.T) {
	c := config.Analysis{Hazards: map[string][]string{"sleep": {"execSync", "execFileSync"}}}
	expect(t, testReachHazards(t, "typescript", c, tsScriptsTree(`import { execSync, execFileSync, fork } from 'node:child_process'

it('command', () => { execSync('node scripts/build.mjs') })
it('argv', () => { execFileSync('node', ['scripts/build.mjs']) })
it('bare', () => { execSync() })
it('not configured', () => { fork('scripts/build.mjs') })
`)...), `argv calls=[web/src.append×1] unresolved=0 reads=0 drives=false hazards=[sleep]
bare calls=[] unresolved=0 reads=0 drives=false hazards=[sleep]
command calls=[web/src.append×1] unresolved=0 reads=0 drives=false hazards=[sleep]
not configured calls=[web/src.append×1] unresolved=0 reads=0 drives=false hazards=[]`)
}
