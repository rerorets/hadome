// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package mutation

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rerorets/hadome/internal/config"
	"github.com/rerorets/hadome/internal/facts"
)

// viewpoint: behaviour
// target: mutation.stages
// The stages run from the narrowest: the tests that call the broken function in their packages;
// the tests that reach it, first those in the broken function's package and then all of them, their
// packages whole, or by name in every package when they cannot be narrowed by package; then every
// test ({tests} and the flag before it taken out). A stage-2 command is left out when it would run
// every test, and the broken function's package still runs when only the second one would. A
// placeholder the command lacks makes a stage the same as the one before, and it runs once.
func TestStagesGoFromTheCallersToTheTestsThatReachToEveryTest(t *testing.T) {
	t.Parallel()
	test := func(name, path string) facts.Test { return facts.Test{Name: name, Path: path} }
	a, b, c := test("TestA", "a/a_test.go"), test("TestB", "b/b_test.go"), test("TestC", "c/c_test.go")
	web := test("TestW", "web/w.test.ts")
	all := []facts.Test{a, b, c}
	both := []string{"go", "test", "{packages}", "-run", "^({tests})$"}
	for _, tc := range []struct {
		name                   string
		test                   []string
		calling, reaching, own []facts.Test
		all                    []facts.Test
		want                   [][]string
	}{
		{"both placeholders", both, []facts.Test{a}, []facts.Test{a, b}, []facts.Test{b}, all,
			[][]string{
				{"go", "test", "./a", "-run", "^(TestA)$"},
				{"go", "test", "./b"},
				{"go", "test", "./a", "./b"},
				{"go", "test", "./..."},
			}},
		{"no reaching test in the broken function's package", both, []facts.Test{a}, []facts.Test{a, b}, nil, all,
			[][]string{{"go", "test", "./a", "-run", "^(TestA)$"}, {"go", "test", "./a", "./b"}, {"go", "test", "./..."}}},
		{"tests only", []string{"go", "test", "./...", "-run", "{tests}"}, []facts.Test{a}, []facts.Test{a, b}, []facts.Test{b}, all,
			[][]string{{"go", "test", "./...", "-run", "TestA|TestB"}, {"go", "test", "./..."}}},
		{"packages only", []string{"go", "test", "{packages}"}, []facts.Test{a}, []facts.Test{a, b}, []facts.Test{b}, all,
			[][]string{{"go", "test", "./a"}, {"go", "test", "./b"}, {"go", "test", "./a", "./b"}, {"go", "test", "./..."}}},
		{"nothing calls or reaches", both, nil, nil, nil, all,
			[][]string{{"go", "test", "./..."}}},
		{"nothing calls, something reaches", both, nil, []facts.Test{b}, nil, all,
			[][]string{{"go", "test", "./b"}, {"go", "test", "./..."}}},
		{"the reaching tests are only the caller's package", both, []facts.Test{a}, []facts.Test{a}, nil, all,
			[][]string{{"go", "test", "./a", "-run", "^(TestA)$"}, {"go", "test", "./a"}, {"go", "test", "./..."}}},
		{"every reaching test is in the broken function's package", both, nil, []facts.Test{a}, []facts.Test{a}, all,
			[][]string{{"go", "test", "./a"}, {"go", "test", "./..."}}},
		{"a reaching test not narrowable by package", both, []facts.Test{a}, []facts.Test{a, web}, []facts.Test{a}, append(all, web),
			[][]string{{"go", "test", "./a", "-run", "^(TestA)$"}, {"go", "test", "./...", "-run", "^(TestA|TestW)$"}, {"go", "test", "./..."}}},
		{"a caller not narrowable by package", both, []facts.Test{a, web}, []facts.Test{a, web}, nil, append(all, web),
			[][]string{{"go", "test", "./...", "-run", "^(TestA|TestW)$"}, {"go", "test", "./..."}}},
		{"reaching every package", both, []facts.Test{a}, all, nil, all,
			[][]string{{"go", "test", "./a", "-run", "^(TestA)$"}, {"go", "test", "./..."}}},
		{"reaching every package from a narrower own package", both, []facts.Test{a}, all, []facts.Test{c}, all,
			[][]string{{"go", "test", "./a", "-run", "^(TestA)$"}, {"go", "test", "./c"}, {"go", "test", "./..."}}},
		{"reaching every test by name", []string{"go", "test", "./...", "-run", "{tests}"}, []facts.Test{a}, all, []facts.Test{c}, all,
			[][]string{{"go", "test", "./..."}}},
		{"neither placeholder", []string{"go", "test", "./..."}, []facts.Test{a}, []facts.Test{a, b}, []facts.Test{b}, all,
			[][]string{{"go", "test", "./..."}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := stages(tc.test, "|", picked{calling: tc.calling, reaching: tc.reaching, own: tc.own, all: tc.all})
			if !slices.EqualFunc(got, tc.want, slices.Equal[[]string]) {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

// viewpoint: behaviour
// target: mutation.goPackages
// The packages of Go tests are their directories as go test names them from where it runs: the
// root, or -C's directory. A test that is not a Go test, or is outside -C's directory, makes the
// tests not narrowable by package, since narrowing would leave it out.
func TestGoPackagesAreTheTestsDirectoriesSeenFromWhereGoRuns(t *testing.T) {
	t.Parallel()
	tests := func(paths ...string) []facts.Test {
		var out []facts.Test
		for _, p := range paths {
			out = append(out, facts.Test{Name: "TestX", Path: p})
		}
		return out
	}
	for _, tc := range []struct {
		name  string
		test  []string
		tests []facts.Test
		want  []string
	}{
		{"at the root", []string{"go", "test", "{packages}"},
			tests("worker/queue/q_test.go", "store/store_test.go", "store/more_test.go", "main_test.go"),
			[]string{".", "./store", "./worker/queue"}},
		{"under -C", []string{"go", "-C", "svc", "test", "{packages}"}, tests("svc/store/store_test.go", "svc/main_test.go"),
			[]string{".", "./store"}},
		{"under -C=", []string{"go", "-C=svc", "test", "{packages}"}, tests("svc/store/store_test.go"), []string{"./store"}},
		{"outside -C", []string{"go", "-C", "svc", "test", "{packages}"}, tests("svc/a_test.go", "tools/b_test.go"), nil},
		{"an absolute -C", []string{"go", "-C", "/srv/app", "test", "{packages}"}, tests("a/a_test.go"), nil},
		{"-C above the root", []string{"go", "-C", "../app", "test", "{packages}"}, tests("a/a_test.go"), nil},
		{"a test of another language", []string{"go", "test", "{packages}"}, tests("store/store_test.go", "web/store.test.ts"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := goPackages(tc.test, tc.tests); !slices.Equal(got, tc.want) {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

const (
	xGo = "package x\n\nvar ok = true\n"
	yPy = "ok = True\n"
)

// fakeRunner is a runner whose test command is the test binary standing in for the stages
// (StandInStages) with spec, in a copy holding x.go and y.py, with a mutant that turns ok into BROKEN
// in x.go.
func fakeRunner(t *testing.T, spec string, skipped func([]string)) (*Runner, facts.Mutant, string) {
	t.Helper()
	dir, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	for name, data := range map[string]string{"x.go": xGo, "y.py": yPy} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r, err := newRunner(dir, config.Mutation{Test: []string{self, StandInStages, log, spec, "{packages}", "-run", "{tests}"}, TestsSeparator: "|"},
		map[string]marker{"x.go": markerOf("go"), "y.py": markerOf("python")}, skipped)
	if err != nil {
		t.Fatal(err)
	}
	r.clock = scriptedClock(nil)
	at := strings.Index(xGo, "ok")
	return r, facts.Mutant{Path: "x.go", Start: at, End: at + len("ok"), Replacement: "BROKEN"}, log
}

// callerT1 picks T1 in ./a as the test that calls the broken function, and T1 and T2 in ./b as the
// tests that reach it, T1 being in the broken function's package, in a version with tests in ./c
// too: the stages are T1 in ./a, ./a whole, ./a and ./b whole, then every test.
var callerT1 = picked{
	calling:  []facts.Test{{Name: "T1", Path: "a/a_test.go"}},
	reaching: []facts.Test{{Name: "T1", Path: "a/a_test.go"}, {Name: "T2", Path: "b/b_test.go"}},
	own:      []facts.Test{{Name: "T1", Path: "a/a_test.go"}},
	all:      []facts.Test{{Name: "T1", Path: "a/a_test.go"}, {Name: "T2", Path: "b/b_test.go"}, {Name: "T3", Path: "c/c_test.go"}},
}

// scriptedClock is a clock that takes no account of the machine's load. The runs before breaking
// take the durations of took in turn, and no time once they are used up. A run times out exactly
// when the stand-in says it hangs (StandInStage), and never otherwise.
func scriptedClock(took []time.Duration) clock {
	return clock{
		start: func() func() time.Duration {
			var d time.Duration
			if len(took) > 0 {
				d, took = took[0], took[1:]
			}
			return func() time.Duration { return d }
		},
		deadline: func([]string, time.Duration) (context.Context, context.CancelFunc, io.Writer) {
			ctx, cancel := context.WithCancel(context.Background())
			return ctx, cancel, &lines{line: func(l string) {
				if l == hanging {
					cancel()
				}
			}}
		},
	}
}

// brokenRuns are the logged runs that saw the mutant, by their arguments.
func brokenRuns(lines []string) []string {
	var out []string
	for _, l := range lines {
		if args, seen, _ := strings.Cut(l, " | "); strings.HasPrefix(seen, "var BROKEN") {
			out = append(out, args)
		}
	}
	return out
}

// viewpoint: behaviour
// target: mutation.Runner.try
// A mutant runs the stages from the narrowest and is caught by the first that fails, timeouts
// included; only one that passes every stage survived. A stage whose command fails with nothing
// broken never catches it: the stage is passed over, and said once. The file is restored.
func TestAMutantIsCaughtByTheFirstStageThatFailsBecauseOfIt(t *testing.T) {
	t.Parallel()
	everyStage := []string{"./a -run T1", "./a", "./a ./b", "./..."}
	for _, tc := range []struct {
		name    string
		spec    string
		want    Outcome
		runs    []string // the stages the mutant ran in
		skipped []string // the stages passed over
	}{
		{"no stage notices", "", Survived, everyStage, nil},
		{"the narrowest notices", "catch=./a -run T1", Caught, everyStage[:1], nil},
		{"only the broken function's package notices", "catch=./a", Caught, everyStage[:2], nil},
		{"only every reaching package notices", "catch=./a ./b", Caught, everyStage[:3], nil},
		{"only every test notices", "catch=./...", Caught, everyStage, nil},
		{"a hang in the narrowest", "hang=./a -run T1", Caught, everyStage[:1], nil},
		{"the narrowest fails anyway", "fail=./a -run T1,catch=./a -run T1", Survived, everyStage[1:], []string{"./a -run T1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var skipped []string
			r, mu, log := fakeRunner(t, tc.spec, func(cmd []string) { skipped = append(skipped, strings.Join(cmd[4:], " ")) })
			if err := r.clean(); err != nil {
				t.Fatal(err)
			}
			for range 2 { // the second try reuses what the runs before breaking found
				got, err := r.try(mu, callerT1)
				if err != nil {
					t.Fatal(err)
				}
				if got != tc.want {
					t.Fatalf("want outcome %d, got %d", tc.want, got)
				}
			}
			runs := brokenRuns(standInLines(t, log))
			if want := append(append([]string{}, tc.runs...), tc.runs...); !slices.Equal(runs, want) {
				t.Errorf("want the mutant run in %q, got %q", want, runs)
			}
			if !slices.Equal(skipped, tc.skipped) {
				t.Errorf("want the stages %q passed over and said once, got %q", tc.skipped, skipped)
			}
			if data, _ := os.ReadFile(filepath.Join(r.dir, "x.go")); string(data) != xGo {
				t.Errorf("the broken file was not restored:\n%s", data)
			}
		})
	}
}

// viewpoint: behaviour
// target: mutation.Runner.clean, mutation.Runner.try
// Every run before breaking sees a mark of the file's language at the end of each file that holds a
// mutant, different in every run, so that caches miss as they do for a mutant: in Go an init
// function setting a variable, in Python a # comment. The mark is gone afterwards.
func TestRunsBeforeBreakingSeeAFreshMarkInEveryMarkedFile(t *testing.T) {
	t.Parallel()
	r, mu, log := fakeRunner(t, "", nil)
	if err := r.clean(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.try(mu, callerT1); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var before int
	for _, l := range standInLines(t, log) {
		parts := strings.Split(l, " | ")
		if strings.HasPrefix(parts[1], "var BROKEN") {
			continue
		}
		before++
		goMark, pyMark := parts[1], parts[2]
		if !strings.HasPrefix(goMark, "func init() { hadomeMutateBaseline_") || !strings.HasPrefix(pyMark, "# hadome mutate baseline ") {
			t.Errorf("want a mark of each file's language, got %q and %q", goMark, pyMark)
		}
		if seen[goMark] {
			t.Errorf("two runs before breaking saw the same mark %q", goMark)
		}
		seen[goMark] = true
	}
	if before != 4 {
		t.Errorf("want one run before breaking per stage, got %d", before)
	}
	for name, want := range map[string]string{"x.go": xGo, "y.py": yPy} {
		if data, _ := os.ReadFile(filepath.Join(r.dir, name)); string(data) != want {
			t.Errorf("%s keeps the mark:\n%s", name, data)
		}
	}
}

// viewpoint: behaviour
// target: mutation.markerOf
// Design "Running before breaking": the mark of the second file a run marks is, in Go, a package
// variable named after the run and the file that an init function sets to the run's identifier; in
// Python a # comment, and in the other languages a // comment, holding the identifier.
func TestEachLanguageMarksAFileAsTheDesignShows(t *testing.T) {
	t.Parallel()
	for language, want := range map[string]string{
		"go":         "var hadomeMutateBaseline_9c1e04d2_3_2 string\n\nfunc init() { hadomeMutateBaseline_9c1e04d2_3_2 = \"9c1e04d2-3\" }\n",
		"python":     "# hadome mutate baseline 9c1e04d2-3\n",
		"typescript": "// hadome mutate baseline 9c1e04d2-3\n",
		"rust":       "// hadome mutate baseline 9c1e04d2-3\n",
	} {
		if got := markerOf(language)("9c1e04d2-3", 2); got != want {
			t.Errorf("%s: want the mark %q, got %q", language, want, got)
		}
	}
}

// viewpoint: invariant
// target: mutation.Runner.baseline
// Invariant 22: in Go, a run before breaking misses the cached test results of the packages that
// depend on a marked package, as a run with a mutant does; a comment would leave them cached, since
// go test keys its results by the built test binary. Two marked files of one package still build.
func TestARunBeforeBreakingRunsTheTestsOfThePackagesThatDependOnAMarkedOne(t *testing.T) {
	NeedGo(t)
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.21\n",
		"store/a.go":      "package store\n\n// A is one.\nfunc A() int { return 1 }\n",
		"store/b.go":      "package store\n\n// B is two.\nfunc B() int { return 2 }",
		"api/api.go":      "package api\n\nimport \"example.com/m/store\"\n\n// Sum is three.\nfunc Sum() int { return store.A() + store.B() }\n",
		"api/api_test.go": "package api\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum() != 3 {\n\t\tt.Fatal(Sum())\n\t}\n}\n",
	}
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := []string{"go", "test", "./api"}
	r, err := newRunner(dir, config.Mutation{Test: cmd}, map[string]marker{"store/a.go": markerOf("go"), "store/b.go": markerOf("go")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.gocache = t.TempDir()
	r.clock = scriptedClock(nil)
	// The second of two runs of nothing but the code is cached: what the mark has to change.
	var out string
	for range 2 {
		var passed bool
		if out, passed, _, err = r.run(cmd, time.Hour); err != nil || !passed {
			t.Fatalf("the unmarked tests do not pass (%v):\n%s", err, out)
		}
	}
	if !strings.Contains(out, "(cached)") {
		t.Fatalf("the second unmarked run is not cached, so this case shows nothing:\n%s", out)
	}
	b, err := r.baseline(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if !b.passed {
		t.Fatalf("the marked package does not build:\n%s", b.out)
	}
	if strings.Contains(b.out, "(cached)") {
		t.Errorf("the run before breaking used the cached result of the dependent package:\n%s", b.out)
	}
	for _, name := range []string{"store/a.go", "store/b.go"} {
		if data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); string(data) != files[name] {
			t.Errorf("%s keeps the mark:\n%s", name, data)
		}
	}
}

// NeedGo stops a case that runs go where go is missing, instead of letting it pass.
func NeedGo(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatal("this case runs go, and go is not on PATH")
	}
}

// viewpoint: behaviour
// target: mutation.Runner.clean
// Invariant 1: when every test fails with nothing broken, no mutant can be judged.
func TestFailingTestsWithNothingBrokenStopTheRun(t *testing.T) {
	t.Parallel()
	r, _, _ := fakeRunner(t, "fail=./...", nil)
	if err := r.clean(); err == nil || !strings.Contains(err.Error(), "fail with nothing broken") {
		t.Fatalf("want the run stopped, got %v", err)
	}
}

// viewpoint: behaviour
// target: mutation.Runner.try
// Design "Confirming the limit": a run with a mutant that times out counts as caught only once the
// command's run before breaking, run again, does not call for a longer limit. A machine that got
// slower raises the limit and runs the mutant again, at most twice; a run before breaking that fails
// again confirms nothing; a configured timeout is the limit as written.
func TestATimeoutCatchesOnlyAgainstAConfirmedLimit(t *testing.T) {
	t.Parallel()
	const narrowest = "./a -run T1"
	for _, tc := range []struct {
		name       string
		spec       string
		took       []time.Duration // of the runs before breaking: every test, the narrowest, then its runs again
		timeout    time.Duration
		want       Outcome
		broken     int // runs of the narrowest stage with the mutant
		unbroken   int // runs of the narrowest stage before breaking
		everyStage bool
	}{
		{"a run only the slower machine stopped runs again and survives", "hangonce=" + narrowest,
			[]time.Duration{0, 0, time.Second}, 0, Survived, 2, 2, true},
		{"a hang against a confirmed limit is caught", "hang=" + narrowest,
			[]time.Duration{0, 0, 0}, 0, Caught, 1, 2, false},
		{"a hang on a machine that keeps slowing is caught after two more runs", "hang=" + narrowest,
			[]time.Duration{0, 0, time.Second, 2 * time.Second, 3 * time.Second}, 0, Caught, 3, 3, false},
		{"a run before breaking that fails again confirms nothing", "hang=" + narrowest + ",failagain=" + narrowest,
			[]time.Duration{0, 0, time.Second}, 0, Caught, 1, 2, false},
		{"a configured timeout is not confirmed", "hang=" + narrowest,
			[]time.Duration{0, 0, time.Second}, time.Hour, Caught, 1, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, mu, log := fakeRunner(t, tc.spec, nil)
			r.clock = scriptedClock(tc.took)
			r.Timeout = tc.timeout
			if err := r.clean(); err != nil {
				t.Fatal(err)
			}
			got, err := r.try(mu, callerT1)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("want outcome %d, got %d", tc.want, got)
			}
			lines := standInLines(t, log)
			broken := brokenRuns(lines)
			var unbroken int
			for _, l := range lines {
				if args, seen, _ := strings.Cut(l, " | "); args == narrowest && !strings.HasPrefix(seen, "var BROKEN") {
					unbroken++
				}
			}
			if n := countOf(broken, narrowest); n != tc.broken {
				t.Errorf("want the narrowest stage run %d times with the mutant, got the runs %q", tc.broken, broken)
			}
			if tc.everyStage != slices.Contains(broken, "./...") {
				t.Errorf("want every test run with the mutant: %v, got the runs %q", tc.everyStage, broken)
			}
			if unbroken != tc.unbroken {
				t.Errorf("want the narrowest stage run %d times before breaking, got %d", tc.unbroken, unbroken)
			}
		})
	}
}

func countOf(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

// viewpoint: behaviour
// target: mutation.Runner.try
// Design "The time limit": a run before breaking runs under an hour, and a run with a mutant under
// three times its command's run before breaking plus one second. A configured timeout is the limit
// of every run.
func TestTheLimitOfEveryRun(t *testing.T) {
	t.Parallel()
	const hour, seven, thirteen = time.Hour, 7 * time.Second, 13 * time.Second // 3 × 2s + 1s, 3 × 4s + 1s
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		want    []time.Duration
	}{
		// every test before breaking; then each stage before breaking and with the mutant, every test
		// already having run before breaking
		{"worked out", 0, []time.Duration{hour, hour, seven, hour, seven, hour, thirteen, seven}},
		{"configured", time.Minute, slices.Repeat([]time.Duration{time.Minute}, 8)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, mu, _ := fakeRunner(t, "", nil)
			r.Timeout = tc.timeout
			// every test, the narrowest stage, the broken function's package, every reaching package
			c := scriptedClock([]time.Duration{2 * time.Second, 2 * time.Second, 2 * time.Second, 4 * time.Second})
			var limits []time.Duration
			deadline := c.deadline
			c.deadline = func(argv []string, limit time.Duration) (context.Context, context.CancelFunc, io.Writer) {
				limits = append(limits, limit)
				return deadline(argv, limit)
			}
			r.clock = c
			if err := r.clean(); err != nil {
				t.Fatal(err)
			}
			if _, err := r.try(mu, callerT1); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(limits, tc.want) {
				t.Errorf("want the limits %v, got %v", tc.want, limits)
			}
		})
	}
}

// viewpoint: failure
// target: mutation.Runner.clean
// A test command that cannot start stops the run with why it could not: no mutant can be judged
// without it, and it is a problem of the configuration, not a failing test.
func TestATestCommandThatCannotStartStopsTheRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	r, err := newRunner(dir, config.Mutation{Test: []string{filepath.Join(dir, "no such command")}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Unix reports the missing file, Windows the failed lookup of the executable.
	err = r.clean()
	if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("want the run stopped because the command does not exist, got %v", err)
	}
	if err != nil && !strings.Contains(err.Error(), "no such command") {
		t.Errorf("want the error to name the command, got %v", err)
	}
}
