// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func project(test string) map[string]string {
	return map[string]string{
		"go.mod":         "module example.com/app\n",
		"store/store.go": "package store\n\n// Append adds a row.\nfunc Append(row string) {}\n",
		"store/store_test.go": "package store_test\n\nimport (\n\t\"testing\"\n\t\"time\"\n\n\t\"example.com/app/store\"\n)\n\nvar _ = time.Second\n\n" +
			"func TestAppend(t *testing.T) {\n\tstore.Append(\"a\")\n" + test + "}\n",
	}
}

// viewpoint: external contract
// target: hadome check (command line)
// End to end: the exit code and the JSON shape are what agents and CI depend on.
func TestCheckExitCodesAndJSON(t *testing.T) {
	base := writeTree(t, project(""))
	cases := []struct {
		name string
		head string
		exit int
	}{
		{"no change passes", "", 0},
		{"a regression fails", "\t_ = time.Now()\n", 1},
		{"a new exception needs review", "\t// gate:allow tests/no-clock reason: measures wall time\n\t_ = time.Now()\n", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			head := writeTree(t, project(c.head))
			var out, errOut bytes.Buffer
			code := run([]string{"check", "--base-dir", base, "--head-dir", head, "--format", "json"}, &out, &errOut)
			if code != c.exit {
				t.Fatalf("want exit %d, got %d\n%s%s", c.exit, code, out.String(), errOut.String())
			}
			var report struct {
				Schema      int               `json:"schema"`
				ExitCode    int               `json:"exit_code"`
				Regressions []json.RawMessage `json:"regressions"`
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("output must be JSON: %v\n%s", err, out.String())
			}
			if report.Schema != 1 || report.ExitCode != c.exit || report.Regressions == nil {
				t.Fatalf("unexpected report: %s", out.String())
			}
		})
	}
}

// viewpoint: fail-closed
// target: hadome check (command line)
// guards: a check that cannot run never passes
func TestCheckThatCannotRunNeverPasses(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"check", "--base-dir", filepath.Join(t.TempDir(), "missing"), "--head-dir", t.TempDir()}, &out, &errOut)
	if code != 2 {
		t.Fatalf("want exit 2 when the base cannot be read, got %d", code)
	}
}

// viewpoint: invariant
// target: newEngine's rules
// Engine invariant 6: every built-in rule has self-test cases, and they all pass. A check never
// runs them, so this is where a rule without cases is stopped before it ships.
func TestEveryBuiltInRuleHasPassingCases(t *testing.T) {
	for _, f := range newEngine().SelfTest() {
		t.Errorf("%s: %s: %s", f.Rule, f.Name, f.Err)
	}
}

// viewpoint: failure handling
// target: hadome check (command line)
// Revisions and directories are two ways to name the versions; giving both is a mistake, not a choice.
func TestCheckRefusesRevisionsAndDirectoriesTogether(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"check", "--head", "main", "--base-dir", t.TempDir(), "--head-dir", t.TempDir()}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "not both") {
		t.Fatalf("got exit %d: %s", code, errOut.String())
	}
}

// viewpoint: failure handling
// target: hadome mutate (command line)
// mutate never guesses a test command: without mutation.test it stops with exit code 2 and says
// what to add.
func TestMutateWithoutConfigurationSaysWhatToAdd(t *testing.T) {
	base, head := writeTree(t, map[string]string{"a.txt": "a"}), writeTree(t, map[string]string{"a.txt": "a"})
	var out, errOut bytes.Buffer
	code := run([]string{"mutate", "--base-dir", base, "--head-dir", head}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "mutation.test") {
		t.Fatalf("got exit %d: %s", code, errOut.String())
	}
}

// viewpoint: external contract
// target: hadome check --existing (command line)
// --existing adds the findings already on base and changes nothing else: without it the JSON has
// no existing key, and the exit code is the same either way.
func TestCheckExistingAddsTheFindingsOnBase(t *testing.T) {
	base := writeTree(t, project("\t_ = time.Now()\n"))
	head := writeTree(t, project("\t_ = time.Now()\n"))
	for _, existing := range []bool{false, true} {
		args := []string{"check", "--base-dir", base, "--head-dir", head, "--format", "json"}
		if existing {
			args = append(args, "--existing")
		}
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 0 {
			t.Fatalf("existing=%v: want exit 0, got %d\n%s%s", existing, code, out.String(), errOut.String())
		}
		var r struct {
			Existing *[]struct{ Rule, File string } `json:"existing"`
		}
		if err := json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		switch {
		case !existing && r.Existing != nil:
			t.Errorf("without --existing there is no existing key, got %s", out.String())
		case existing && (r.Existing == nil || !hasRuleIn(*r.Existing, "tests/no-clock")):
			t.Errorf("with --existing the no-clock finding is listed, got %s", out.String())
		}
	}
}

// viewpoint: external contract
// target: hadome inspect (command line)
// inspect lists the findings of a directory and exits 0 though there are some; given a revision and
// a directory together, it stops with 2.
func TestInspectListsADirectory(t *testing.T) {
	dir := writeTree(t, project("\t_ = time.Now()\n"))
	var out, errOut bytes.Buffer
	if code := run([]string{"inspect", "--dir", dir, "--format", "json"}, &out, &errOut); code != 0 {
		t.Fatalf("want exit 0, got %d\n%s%s", code, out.String(), errOut.String())
	}
	var l struct {
		Findings []struct{ Rule, File string } `json:"findings"`
	}
	if err := json.Unmarshal(out.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if !hasRuleIn(l.Findings, "tests/no-clock") {
		t.Errorf("want the no-clock finding listed, got %s", out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := run([]string{"inspect", "--dir", dir, "--rev", "HEAD"}, &out, &errOut); code != 2 {
		t.Errorf("want exit 2 for a revision and a directory together, got %d", code)
	}
}

func hasRuleIn(fs []struct{ Rule, File string }, rule string) bool {
	for _, f := range fs {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

// failingWriter refuses every write, as a closed pipe does.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

// viewpoint: boundaries and errors
// target: hadome inspect (command line)
// inspect stops with 2, and says why on standard error, whenever it cannot list: a bad flag or
// language, a revision and a directory together, a directory it cannot read, a configuration it
// cannot load, or output it cannot write. Text is the default format, and --lang picks its language.
func TestInspectThatCannotListSaysWhy(t *testing.T) {
	good := writeTree(t, project("\t_ = time.Now()\n"))
	bad := writeTree(t, map[string]string{".hadome.yml": "schema: 1\nrules: [\n"})
	cases := []struct {
		name string
		args []string
		say  string
	}{
		{"unknown flag", []string{"--no-such-flag"}, "no-such-flag"},
		{"unknown language", []string{"--dir", good, "--lang", "fr"}, "fr"},
		{"revision and directory", []string{"--dir", good, "--rev", "HEAD"}, "not both"},
		{"missing directory", []string{"--dir", filepath.Join(good, "missing")}, "could not read the version to list"},
		{"broken configuration", []string{"--dir", bad}, "the findings could not be listed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if code := run(append([]string{"inspect"}, c.args...), &out, &errOut); code != 2 {
				t.Fatalf("want exit 2, got %d\n%s", code, out.String())
			}
			if !strings.Contains(errOut.String(), c.say) {
				t.Errorf("want %q on standard error, got %q", c.say, errOut.String())
			}
		})
	}
	var errOut bytes.Buffer
	if code := run([]string{"inspect", "--dir", good, "--format", "json"}, failingWriter{}, &errOut); code != 2 {
		t.Errorf("output that cannot be written stops with 2, got %d", code)
	}
	var out bytes.Buffer
	if code := run([]string{"inspect", "--dir", good, "--lang", "ja"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "ルール違反 ") {
		t.Errorf("want the Japanese text listing with exit 0, got %d %q", code, out.String())
	}
}

// viewpoint: boundaries and errors
// target: hadome inspect (command line)
// The working tree's configuration decides which gates run, so inspect stops with 2 when it cannot
// load it, whatever version it lists.
func TestInspectNeedsAWorkingTreeConfigurationItCanLoad(t *testing.T) {
	good := writeTree(t, project(""))
	t.Chdir(writeTree(t, map[string]string{".hadome.yml": "schema: 1\nrules: [\n"}))
	var out, errOut bytes.Buffer
	if code := run([]string{"inspect", "--dir", good}, &out, &errOut); code != 2 {
		t.Fatalf("want exit 2, got %d\n%s", code, out.String())
	}
	if !strings.Contains(errOut.String(), "configuration of the working tree") {
		t.Errorf("want the reason on standard error, got %q", errOut.String())
	}
}

// gitRepo commits files into a new repository on branch and returns its directory.
func gitRepo(t *testing.T, branch string, files map[string]string) string {
	t.Helper()
	dir := writeTree(t, files)
	for _, args := range [][]string{{"init", "-q", "-b", branch}, {"add", "-A"}, {"commit", "-q", "-m", "first"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

// viewpoint: boundaries and errors
// target: hadome check, mutate, inspect, self-test, config check, suggest, init (command line)
// Engine invariant 11: below the root of a git repository, every command that reads the working
// tree stops with 2 and names the root, instead of checking that folder alone without the root's
// .hadome.yml. Given directories, inspect still lists them.
func TestCommandsBelowTheRootStop(t *testing.T) {
	files := project("")
	files["store/sub/keep.txt"] = "x\n"
	repo := gitRepo(t, "main", files)
	t.Chdir(filepath.Join(repo, "store", "sub"))
	for _, args := range [][]string{{"check"}, {"mutate"}, {"inspect"}, {"self-test"}, {"config", "check"}, {"suggest"}, {"init"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 2 {
			t.Errorf("%v: want exit 2, got %d\n%s", args, code, out.String())
		}
		if !strings.Contains(errOut.String(), "run hadome from the repository root") || !strings.Contains(errOut.String(), "store/sub") {
			t.Errorf("%v: want the root and the folder on standard error, got %q", args, errOut.String())
		}
	}
	if _, err := os.Stat(".hadome.yml"); err == nil {
		t.Errorf("init below the root must not write a configuration")
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"inspect", "--dir", repo}, &out, &errOut); code != 0 {
		t.Errorf("inspect --dir does not depend on where it runs; got %d %q", code, errOut.String())
	}
}

// viewpoint: boundaries and errors
// target: hadome check (command line)
// Without a default branch, check compares with HEAD and says so on standard error: only what is
// not committed yet is compared.
func TestCheckWithoutADefaultBranchSaysSo(t *testing.T) {
	t.Chdir(gitRepo(t, "trunk", project("")))
	var out, errOut bytes.Buffer
	if code := run([]string{"check"}, &out, &errOut); code != 0 {
		t.Fatalf("want exit 0, got %d\n%s%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "no default branch") || !strings.Contains(errOut.String(), "compared with HEAD") {
		t.Errorf("want the fallback to HEAD on standard error, got %q", errOut.String())
	}
}

// viewpoint: boundaries and errors
// target: hadome check, self-test, suggest (command line)
// Each stops with 2 and says why when it cannot start: check when it cannot find where head
// branched off, self-test when a gate's timeout passes the configuration's pattern but overflows,
// suggest when the configuration does not load.
func TestCommandsThatCannotStartSayWhy(t *testing.T) {
	cases := []struct {
		name string
		dir  func(t *testing.T) string
		args []string
		say  string
	}{
		{"check with a head that does not exist", func(t *testing.T) string { return gitRepo(t, "main", project("")) },
			[]string{"check", "--head", "no-such-revision"}, "could not find the default base"},
		{"self-test with a timeout too long", func(t *testing.T) string {
			return writeTree(t, map[string]string{".hadome.yml": "schema: 1\ngates:\n  - id: acme/x\n    kind: finding\n    run: [gates/x]\n    timeout: 99999999999999999999s\n"})
		}, []string{"self-test"}, "acme/x"},
		{"suggest with a broken configuration", func(t *testing.T) string {
			return writeTree(t, map[string]string{".hadome.yml": "schema: 1\nrules: [\n"})
		}, []string{"suggest"}, ".hadome.yml"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(c.dir(t))
			var out, errOut bytes.Buffer
			if code := run(c.args, &out, &errOut); code != 2 {
				t.Fatalf("want exit 2, got %d\n%s%s", code, out.String(), errOut.String())
			}
			if !strings.Contains(errOut.String(), c.say) {
				t.Errorf("want %q on standard error, got %q", c.say, errOut.String())
			}
		})
	}
}
