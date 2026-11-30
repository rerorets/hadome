// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"testing"

	"github.com/rerorets/hadome/internal/config"
)

// viewpoint: behaviour
// target: the Python reader
// Design "Programs in a child process": subprocess running the Python interpreter on a script of the
// repository calls the functions the script's top-level code calls, or the script's unit when it
// calls none; python -m of a module runs the module or its package's __main__.py. A script named by
// a string is looked for from the nearest directory above the test with pytest's configuration and
// from the root, one built from __file__ from the test's file, and one relative to a cwd given so
// that hadome can read it from there. A script hadome cannot find, or
// cannot read the name of, is a call it cannot identify; another program, code given with -c, and a
// command run through a shell are not.
func TestPythonSubprocessRunsTheRepositorysScripts(t *testing.T) {
	expect(t, testReach(t, "python",
		"backend/pyproject.toml", "",
		"backend/app/__init__.py", "",
		"backend/app/store.py", "def append(x):\n    return x\n",
		"backend/app/cli/__init__.py", "",
		"backend/app/cli/__main__.py", "print('cli')\n",
		"backend/scripts/build.py", "from app.store import append\n\n\ndef main():\n    append(1)\n\n\nif __name__ == \"__main__\":\n    main()\n",
		"backend/scripts/plain.py", "print('plain')\n",
		"backend/tests/test_run.py", `import os
import subprocess
import sys
from pathlib import Path
from subprocess import check_output

ROOT = Path(__file__).resolve().parent.parent


def test_script():
    subprocess.run([sys.executable, "scripts/build.py"], check=True)


def test_plain():
    check_output(["python3", "-u", str(ROOT / "scripts" / "plain.py")])


def test_joined():
    subprocess.run([sys.executable, os.path.join(os.path.dirname(__file__), "..", "scripts", "plain.py")])


def test_module():
    subprocess.run([sys.executable, "-m", "app.cli"])


def test_cwd():
    subprocess.run([sys.executable, "plain.py"], cwd=ROOT / "scripts")


def test_missing():
    subprocess.run([sys.executable, "scripts/missing.py"])


def test_computed(tmp_path):
    subprocess.run([sys.executable, tmp_path / "x.py"])


def test_inline():
    subprocess.run([sys.executable, "-c", "print(1)"])


def test_git():
    subprocess.run(["git", "status"])


def test_shell():
    subprocess.run("python scripts/build.py", shell=True)
`), `test_computed calls=[] unresolved=1 reads=0 drives=false
test_cwd calls=[backend/scripts×1] unresolved=0 reads=0 drives=false
test_git calls=[] unresolved=0 reads=0 drives=false
test_inline calls=[] unresolved=0 reads=0 drives=false
test_joined calls=[backend/scripts×1] unresolved=0 reads=0 drives=false
test_missing calls=[] unresolved=1 reads=0 drives=false
test_module calls=[backend/app/cli×1] unresolved=0 reads=0 drives=false
test_plain calls=[backend/scripts×1] unresolved=0 reads=0 drives=false
test_script calls=[backend/scripts/build.main×1] unresolved=0 reads=0 drives=false
test_shell calls=[] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Programs in a child process": child_process or execa running node, tsx or process.execPath
// on a script of the repository calls the functions the script's top-level code calls, or the
// script's unit when it calls none; fork runs the script it is given. A script named by a string is
// looked for from the nearest directory above the test holding a package.json and from the root,
// one built from __dirname or import.meta.url, also through a variable declared outside the tests,
// from the test's file, and one relative to a cwd given so that hadome can read it from there. A
// command line in one string
// is read only when no shell would change it. A script hadome cannot find, or cannot read the name
// of, is a call it cannot identify; another program is not.
func TestTypeScriptChildProcessesRunTheRepositorysScripts(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"web/package.json", "{}\n",
		"web/src/store.ts", "export function append(x: number) { return x }\n",
		"web/scripts/build.mjs", "import { append } from '../src/store'\nappend(1)\n",
		"web/scripts/plain.mjs", "console.log('plain')\n",
		"web/test/run.test.ts", `import { execFileSync, fork } from 'node:child_process'
import * as cp from 'child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

it('script', () => { execFileSync('node', ['scripts/build.mjs']) })
it('dirname', () => { cp.spawnSync(process.execPath, ['--import', 'tsx', path.join(__dirname, '../scripts/plain.mjs')]) })
it('url', () => { execFileSync('tsx', [fileURLToPath(new URL('../scripts/plain.mjs', import.meta.url))]) })
it('fork', () => { fork('scripts/plain.mjs') })
it('line', () => { cp.execSync('node scripts/plain.mjs') })
it('shell', () => { cp.execSync('node scripts/plain.mjs | tee out') })
it('missing', () => { execFileSync('node', ['scripts/missing.mjs']) })
it('computed', () => { execFileSync('node', [process.env.SCRIPT!]) })
it('git', () => { execFileSync('git', ['status']) })
const SCRIPTS = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'scripts')
describe('outer', () => {
  const BUILD = path.join(SCRIPTS, 'build.mjs')
  it('const', () => { execFileSync('node', [BUILD]) })
  it('cwd', () => { execFileSync(process.execPath, ['plain.mjs'], { cwd: SCRIPTS }) })
})
`), `computed calls=[] unresolved=1 reads=0 drives=false
dirname calls=[web/scripts×1] unresolved=0 reads=0 drives=false
fork calls=[web/scripts×1] unresolved=0 reads=0 drives=false
git calls=[] unresolved=0 reads=0 drives=false
line calls=[web/scripts×1] unresolved=0 reads=0 drives=false
missing calls=[] unresolved=1 reads=0 drives=false
outer const calls=[web/src.append×1] unresolved=0 reads=0 drives=false
outer cwd calls=[web/scripts×1] unresolved=0 reads=0 drives=false
script calls=[web/src.append×1] unresolved=0 reads=0 drives=false
shell calls=[] unresolved=0 reads=0 drives=false
url calls=[web/scripts×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Rust reader
// Design "Programs in a child process": a test that runs a binary of its crate, by
// env!("CARGO_BIN_EXE_name") or assert_cmd's Command::cargo_bin("name") and cargo_bin!("name"),
// calls that binary's main: src/bin/<name>.rs, src/bin/<name>/main.rs, or src/main.rs for the
// package's own name. A binary hadome cannot find or name is a call it cannot identify; another
// program is not.
func TestRustTestsRunTheCratesBinaries(t *testing.T) {
	expect(t, testReach(t, "rust",
		"Cargo.toml", "[package]\nname = \"acme-cli\"\n",
		"src/main.rs", "fn main() {}\n",
		"src/bin/tool.rs", "fn main() {}\n",
		"src/bin/sync/main.rs", "fn main() {}\n",
		"tests/cli.rs", `use assert_cmd::Command;
use std::process;

#[test]
fn env_bin() {
    let _ = process::Command::new(env!("CARGO_BIN_EXE_tool")).output();
}

#[test]
fn cargo_bin() {
    Command::cargo_bin("acme-cli").unwrap().assert().success();
}

#[test]
fn cargo_bin_macro() {
    let _ = process::Command::new(assert_cmd::cargo::cargo_bin!("sync")).output();
}

#[test]
fn missing() {
    let _ = process::Command::new(env!("CARGO_BIN_EXE_gone")).output();
}

#[test]
fn computed() {
    Command::cargo_bin(NAME).unwrap();
}

#[test]
fn git() {
    let _ = process::Command::new("git").arg("status").output();
}
`), `cargo_bin calls=[src.main×1] unresolved=0 reads=0 drives=false
cargo_bin_macro calls=[src/bin/sync.main×1] unresolved=0 reads=0 drives=false
computed calls=[] unresolved=1 reads=0 drives=false
env_bin calls=[src/bin/tool.main×1] unresolved=0 reads=0 drives=false
git calls=[] unresolved=0 reads=0 drives=false
missing calls=[] unresolved=1 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Java and Kotlin readers
// Design "Programs in a child process": ProcessBuilder or Runtime.exec running java on a class of the
// repository, after its flags, calls the class's main, or the top-level main of a Kotlin file class
// (MainKt). A class hadome cannot find, a jar, or a class not written as a string is a call it cannot
// identify; another program is not.
func TestJVMProcessesRunTheRepositorysMain(t *testing.T) {
	t.Run("java", func(t *testing.T) {
		expect(t, testReach(t, "java",
			"src/main/java/acme/Main.java", "package acme;\n\npublic final class Main {\n  public static void main(String[] args) {}\n}\n",
			"src/test/java/acme/MainTest.java", `package acme;

import java.util.List;
import org.junit.jupiter.api.Test;

class MainTest {
  @Test
  void builder() throws Exception { new ProcessBuilder("java", "-cp", "build/classes", "acme.Main").start(); }

  @Test
  void list() throws Exception { new ProcessBuilder(List.of("java", "-Xmx1g", "acme.Main")).start(); }

  @Test
  void exec() throws Exception { Runtime.getRuntime().exec(new String[] {"java", "acme.Main"}); }

  @Test
  void missing() throws Exception { new ProcessBuilder("java", "acme.Gone").start(); }

  @Test
  void jar() throws Exception { new ProcessBuilder("java", "-jar", "app.jar").start(); }

  @Test
  void git() throws Exception { new ProcessBuilder("git", "status").start(); }
}
`), `MainTest.builder calls=[acme.Main.main×1] unresolved=0 reads=0 drives=false
MainTest.exec calls=[acme.Main.main×1] unresolved=0 reads=0 drives=false
MainTest.git calls=[] unresolved=0 reads=0 drives=false
MainTest.jar calls=[] unresolved=1 reads=0 drives=false
MainTest.list calls=[acme.Main.main×1] unresolved=0 reads=0 drives=false
MainTest.missing calls=[] unresolved=1 reads=0 drives=false`)
	})
	t.Run("kotlin", func(t *testing.T) {
		expect(t, testReach(t, "kotlin",
			"src/main/kotlin/acme/Main.kt", "package acme\n\nfun main() {}\n",
			"src/test/kotlin/acme/MainTest.kt", `package acme

import kotlin.test.Test

class MainTest {
    @Test
    fun runs() {
        ProcessBuilder("java", "-cp", "build", "acme.MainKt").start()
    }
}
`), `MainTest.runs calls=[acme.main×1] unresolved=0 reads=0 drives=false`)
	})
}

// viewpoint: behaviour
// target: the Python, Rust, Java and Kotlin readers
// Design "Programs in a child process": a call that starts a program of the repository and is also
// a hazard the configuration names counts as both: the hazard, and the call of what the program
// runs. The same call not named in the configuration counts the program alone.
func TestConfiguredHazardThatStartsAProgramCountsBoth(t *testing.T) {
	t.Run("python", func(t *testing.T) {
		c := config.Analysis{Hazards: map[string][]string{"sleep": {"subprocess.run"}}}
		expect(t, testReachHazards(t, "python", c,
			"app/__init__.py", "",
			"app/store.py", "def append(x):\n    return x\n",
			"scripts/build.py", "from app.store import append\n\nappend(1)\n",
			"tests/test_run.py", `import subprocess
import sys


def test_configured():
    subprocess.run([sys.executable, "scripts/build.py"])


def test_not_configured():
    subprocess.check_call([sys.executable, "scripts/build.py"])
`), `test_configured calls=[app/store.append×1] unresolved=0 reads=0 drives=false hazards=[sleep]
test_not_configured calls=[app/store.append×1] unresolved=0 reads=0 drives=false hazards=[]`)
	})
	t.Run("rust", func(t *testing.T) {
		c := config.Analysis{Hazards: map[string][]string{"sleep": {"Command::cargo_bin"}}}
		expect(t, testReachHazards(t, "rust", c,
			"Cargo.toml", "[package]\nname = \"acme\"\n",
			"src/bin/tool.rs", "fn main() {}\n",
			"tests/cli.rs", `use assert_cmd::Command;
use std::process;

#[test]
fn configured() { Command::cargo_bin("tool").unwrap(); }

#[test]
fn not_configured() { let _ = process::Command::new(env!("CARGO_BIN_EXE_tool")).output(); }
`), `configured calls=[src/bin/tool.main×1] unresolved=0 reads=0 drives=false hazards=[sleep]
not_configured calls=[src/bin/tool.main×1] unresolved=0 reads=0 drives=false hazards=[]`)
	})
	t.Run("java", func(t *testing.T) {
		c := config.Analysis{Hazards: map[string][]string{"sleep": {"new ProcessBuilder"}}}
		expect(t, testReachHazards(t, "java", c,
			"src/main/java/acme/Main.java", "package acme;\n\npublic final class Main {\n  public static void main(String[] args) {}\n}\n",
			"src/test/java/acme/MainTest.java", `package acme;

import org.junit.jupiter.api.Test;

class MainTest {
  @Test
  void configured() throws Exception { new ProcessBuilder("java", "acme.Main").start(); }

  @Test
  void notConfigured() throws Exception { Runtime.getRuntime().exec(new String[] {"java", "acme.Main"}); }
}
`), `MainTest.configured calls=[acme.Main.main×1] unresolved=0 reads=0 drives=false hazards=[sleep]
MainTest.notConfigured calls=[acme.Main.main×1] unresolved=0 reads=0 drives=false hazards=[]`)
	})
	t.Run("kotlin", func(t *testing.T) {
		c := config.Analysis{Hazards: map[string][]string{"sleep": {"ProcessBuilder"}}}
		expect(t, testReachHazards(t, "kotlin", c,
			"src/main/kotlin/acme/Main.kt", "package acme\n\nfun main() {}\n",
			"src/test/kotlin/acme/MainTest.kt", `package acme

import kotlin.test.Test

class MainTest {
    @Test
    fun runs() {
        ProcessBuilder("java", "acme.MainKt").start()
    }
}
`), `MainTest.runs calls=[acme.main×1] unresolved=0 reads=0 drives=false hazards=[sleep]`)
	})
}
