// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// viewpoint: behaviour
// target: the Python reader
// Design "Programs in a child process": in a repository without any project's or pytest's
// configuration, a script named by a string is looked for from the root. The command may be a list
// or a tuple, and the interpreter sys.executable imported by its name. A path built from __file__
// is taken from the root even when the call gives a cwd. A path built from something hadome cannot
// read, at its start or in the middle, is a call it cannot identify, even when the rest of it names
// a script of the repository. -m with no module after it runs nothing of the repository.
func TestPythonSubprocessReadsHowTheScriptIsNamed(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"scripts/plain.py", "print('plain')\n",
		"tests/test_run.py", `import os
import subprocess
import sys
from pathlib import Path
from sys import executable

ROOT = Path(__file__).parent.parent


def make_dir():
    return "."


def test_root():
    subprocess.run([sys.executable, "scripts/plain.py"])


def test_tuple():
    subprocess.run((sys.executable, "scripts/plain.py"))


def test_executable():
    subprocess.run([executable, "scripts/plain.py"])


def test_flag_last():
    subprocess.run([sys.executable, "-m"])


def test_anchored_cwd():
    subprocess.run([sys.executable, str(ROOT / "scripts" / "plain.py")], cwd=ROOT / "scripts")


def test_unread_base(tmp_path):
    subprocess.run([sys.executable, os.path.join(tmp_path, "scripts", "plain.py")])


def test_unread_call():
    subprocess.run([sys.executable, os.path.join(make_dir(), "scripts", "plain.py")])


def test_unread_first(tmp_path):
    subprocess.run([sys.executable, os.path.join(tmp_path / "x", "scripts", "plain.py")])


def test_unread_part(tmp_path):
    subprocess.run([sys.executable, os.path.join(os.path.join("x", tmp_path), "scripts", "plain.py")])
`), `test_anchored_cwd calls=[scripts×1] unresolved=0 reads=0 drives=false
test_executable calls=[scripts×1] unresolved=0 reads=0 drives=false
test_flag_last calls=[] unresolved=0 reads=0 drives=false
test_root calls=[scripts×1] unresolved=0 reads=0 drives=false
test_tuple calls=[scripts×1] unresolved=0 reads=0 drives=false
test_unread_base calls=[] unresolved=1 reads=0 drives=false
test_unread_call calls=[] unresolved=1 reads=0 drives=false
test_unread_first calls=[] unresolved=1 reads=0 drives=false
test_unread_part calls=[] unresolved=1 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Python reader
// Design "Tools that drive the application from outside": a repository uses Playwright when a file
// at its root that lists its dependencies names it, so a test taking the page fixture drives the
// application though no file imports Playwright. A test that calls into a driver through the
// package it imports whole drives it too; a call on a value that is no name, such as a string's
// method, does not.
func TestPythonDriversFromTheRootAndWholePackages(t *testing.T) {
	got := func(files ...string) string {
		var out []string
		for _, ts := range analyze(t, "python", tree(files...)).Tests {
			out = append(out, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
		}
		sort.Strings(out)
		return strings.Join(out, "\n")
	}
	expect(t, got(
		"requirements.txt", "pytest-playwright==0.5\n",
		"app/__init__.py", "",
		"tests/test_pages.py", "def test_page(page):\n    page.goto(\"/\")\n",
	), "test_page drives=true")
	expect(t, got(
		"app/__init__.py", "",
		"tests/test_web.py", `import playwright


def test_whole_package():
    with playwright.sync_api.sync_playwright() as p:
        p.chromium.launch()


def test_string_method():
    assert ",".join(["a"]) == "a"
`,
	), "test_string_method drives=false\ntest_whole_package drives=true")
}
