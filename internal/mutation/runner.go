// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package mutation

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rerorets/hadome/internal/config"
	"github.com/rerorets/hadome/internal/facts"
)

// Outcome is what the tests did with one mutant.
type Outcome int

// Outcomes.
const (
	Caught Outcome = iota
	Survived
	// Unbuilt is a mutant in a file the build that runs the tests does not compile. No test is run
	// for it, so it is neither caught nor a survivor.
	Unbuilt
)

// The placeholders of the test command.
const (
	testsHole    = "{tests}"
	packagesHole = config.PackagesPlaceholder
	// allPackages is what {packages} becomes in the stages that run every package.
	allPackages = "./..."
)

// Runner runs the test command in a copy of one version. It never writes to the repository's
// working tree: only the copy is broken, and each mutant is restored before the next.
type Runner struct {
	Test []string // the configured command; an element may hold {tests}, or be {packages}
	Sep  string   // what joins test names in {tests}
	// Timeout is the configured limit of every run. Zero means a limit per command, worked out from
	// that command's run before anything is broken.
	Timeout time.Duration
	dir     string
	// marked are the files holding mutants, with how their language marks them. Each run before
	// breaking adds a mark to them, so that caches miss there as they do for a mutant, and the run is
	// not measured shorter than a mutant's.
	marked map[string]marker
	mark   string // unique to this runner, so that no two runs before breaking add the same mark
	runs   int
	before map[string]baseline // by command
	// skipped is told once of each narrowed command that fails with nothing broken.
	skipped func(cmd []string)
	// temp is the temporary directory the test command is given, emptied before and after each run
	// (TempFor). Empty means the command gets hadome's own.
	temp string
	// gocache is the Go build cache the test command is given (GoCacheFor). Empty means the command
	// gets hadome's own.
	gocache string
	// unemptied is told when temp could not be emptied, once per runner.
	unemptied func(error)
	warned    bool
	clock     clock
}

// baseline is what a command did with nothing broken.
type baseline struct {
	passed bool
	limit  time.Duration // of a run of this command with a mutant
	out    string
}

func newRunner(dir string, c config.Mutation, marked map[string]marker, skipped func([]string)) (*Runner, error) {
	var timeout time.Duration
	if c.Timeout != "" {
		var err error
		if timeout, err = time.ParseDuration(c.Timeout); err != nil {
			return nil, err
		}
	}
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return &Runner{Test: c.Test, Sep: c.TestsSeparator, Timeout: timeout, dir: dir, marked: marked, mark: hex.EncodeToString(b),
		before: map[string]baseline{}, skipped: skipped, clock: wallClock}, nil
}

// clean runs every test once on the unbroken copy. Failing tests make every mutant look caught, so
// they stop the run.
func (r *Runner) clean() error {
	b, err := r.baseline(fill(r.Test, r.Sep, nil, nil))
	if err != nil {
		return err
	}
	if !b.passed {
		return errors.New("the tests fail with nothing broken, so no mutant can be judged; fix the tests first:\n" + tail(b.out))
	}
	return nil
}

// try applies one mutant and runs the stages from the narrowest (see stages). A stage that fails
// catches the mutant; one whose command fails with nothing broken is passed over. The file is
// restored afterwards.
func (r *Runner) try(m facts.Mutant, sel picked) (Outcome, error) {
	p := filepath.Join(r.dir, filepath.FromSlash(m.Path))
	orig, err := os.ReadFile(p)
	if err != nil {
		return Caught, err
	}
	broken := append(append(append([]byte{}, orig[:m.Start]...), m.Replacement...), orig[m.End:]...)
	defer os.WriteFile(p, orig, 0o644)
	for _, cmd := range stages(r.Test, r.Sep, sel) {
		b, err := r.baseline(cmd)
		if err != nil {
			return Caught, err
		}
		if !b.passed {
			continue
		}
		if err := os.WriteFile(p, broken, 0o644); err != nil {
			return Caught, err
		}
		_, passed, timedOut, err := r.run(cmd, b.limit)
		// A timeout catches the mutant only against a confirmed limit: a run that went past it because
		// the machine got loaded runs again with the limit raised, a bounded number of times.
		for i := 0; err == nil && timedOut && r.Timeout == 0 && i < confirmations; i++ {
			raised, cerr := r.confirm(cmd, p, orig, broken)
			if cerr != nil {
				return Caught, cerr
			}
			if !raised {
				break
			}
			_, passed, timedOut, err = r.run(cmd, r.before[strings.Join(cmd, "\x00")].limit)
		}
		if err != nil || !passed {
			return Caught, err
		}
		// The next stage's run before breaking, when it has not run yet, needs the unbroken file.
		if err := os.WriteFile(p, orig, 0o644); err != nil {
			return Caught, err
		}
	}
	return Survived, nil
}

// baseline runs a command once with nothing broken, the first time it is asked for, with a mark
// added to every file that holds a mutant.
func (r *Runner) baseline(cmd []string) (baseline, error) {
	key := strings.Join(cmd, "\x00")
	if b, ok := r.before[key]; ok {
		return b, nil
	}
	m, err := r.measure(cmd)
	if err != nil {
		return baseline{}, err
	}
	b := baseline{passed: m.passed, limit: r.Timeout, out: m.out}
	if b.limit == 0 {
		b.limit = limitAfter(m.took)
	}
	r.before[key] = b
	if !b.passed && r.skipped != nil && key != strings.Join(fill(r.Test, r.Sep, nil, nil), "\x00") {
		r.skipped(cmd)
	}
	return b, nil
}

// addMarks appends a mark unique to this run to every file holding a mutant, and returns what takes
// them out again.
func (r *Runner) addMarks() (func() error, error) {
	r.runs++
	origs := map[string][]byte{}
	restore := func() error {
		var first error
		for p, data := range origs {
			if err := os.WriteFile(p, data, 0o644); err != nil && first == nil {
				first = err
			}
		}
		return first
	}
	files := make([]string, 0, len(r.marked))
	for f := range r.marked {
		files = append(files, f)
	}
	slices.Sort(files)
	id := fmt.Sprintf("%s-%d", r.mark, r.runs)
	for i, f := range files {
		p := filepath.Join(r.dir, filepath.FromSlash(f))
		data, err := os.ReadFile(p)
		if err != nil {
			restore()
			return nil, err
		}
		origs[p] = data
		marked := append([]byte{}, data...)
		if len(marked) > 0 && marked[len(marked)-1] != '\n' {
			marked = append(marked, '\n')
		}
		marked = append(marked, r.marked[f](id, i+1)...)
		if err := os.WriteFile(p, marked, 0o644); err != nil {
			restore()
			return nil, err
		}
	}
	return restore, nil
}

// marker writes the lines a run before breaking appends to a file: id is unique to the run, and n
// is the file's number among the files that run marks.
type marker func(id string, n int) string

// markers are how a language that has mutants marks a file; a language not in it takes a // comment.
var markers = map[string]marker{"go": goMark, "python": commentMark("#")}

// markerOf is how a file of the language is marked.
func markerOf(language string) marker {
	if m, ok := markers[language]; ok {
		return m
	}
	return commentMark("//")
}

// commentMark marks a file with a line comment that starts with prefix.
func commentMark(prefix string) marker {
	return func(id string, _ int) string { return prefix + " hadome mutate baseline " + id + "\n" }
}

// goMark marks a Go file with a package variable that an init function sets. A comment would not
// do: go test keys its cached results by the built test binary, and a comment is gone once
// compiled, as an unused declaration is once linked. The tests of the packages that depend on the
// marked one would then stay cached in the run before breaking but not with a mutant, making the
// limit too short, so that timeouts wrongly catch mutants. An assignment in init stays in every
// binary that links the package, and changes nothing it does. The variable's name holds n, so that
// two marked files of one package do not declare the same name; id is hex and digits, so the name
// is an identifier once its dash is an underscore.
func goMark(id string, n int) string {
	name := fmt.Sprintf("hadomeMutateBaseline_%s_%d", strings.ReplaceAll(id, "-", "_"), n)
	return fmt.Sprintf("var %s string\n\nfunc init() { %s = %q }\n", name, name, id)
}

// run starts a command in the copy and reports whether it passed, and whether it went past limit.
// A run that times out did not pass.
func (r *Runner) run(argv []string, limit time.Duration) (string, bool, bool, error) {
	ctx, cancel, seen := r.clock.deadline(argv, limit)
	defer cancel()
	var out bytes.Buffer
	var w io.Writer = &out
	if seen != nil {
		w = io.MultiWriter(&out, seen)
	}
	r.emptyTemp()
	passed, err := runTree(ctx, r.dir, scratch{r.temp, r.gocache}, argv, w)
	r.emptyTemp()
	return out.String(), passed, ctx.Err() != nil, err
}

// emptyTemp empties the test command's temporary directory. A directory that cannot be emptied
// changes no result, so it is only told of.
func (r *Runner) emptyTemp() {
	if r.temp == "" {
		return
	}
	if err := empty(r.temp); err != nil && !r.warned && r.unemptied != nil {
		r.warned = true
		r.unemptied(err)
	}
}

// runTree runs a command in dir until it ends or ctx is done, writing what it prints to out, and
// reports whether it passed. The command is given s (scratch.env), and an interrupt that ends hadome
// empties s.temp once the tree has ended. The command is the root of a tree of processes, such as go test and
// the test binaries it starts, and nothing of the tree outlives the run: ctx being done ends the
// whole tree, and whatever the command leaves running when it exits is ended without a word.
// Along with an error, it reports that the command did not pass.
func runTree(ctx context.Context, dir string, s scratch, argv []string, out io.Writer) (passed bool, err error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 5 * time.Second // a child that keeps the output open must not hang the run
	var last func()
	if s != (scratch{}) {
		cmd.Env = s.env()
	}
	if s.temp != "" {
		last = func() { empty(s.temp) }
	}
	tree, err := ownTree(cmd, last)
	if err != nil {
		return passed, err
	}
	defer tree.end()
	if err := cmd.Start(); err != nil {
		return passed, err // the command could not start: a configuration problem
	}
	if err := tree.started(); err != nil {
		return passed, err
	}
	err = cmd.Wait()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return false, nil
	case errors.As(err, &exit):
		return false, nil
	case errors.Is(err, exec.ErrWaitDelay):
		return true, nil // the command passed, and what kept its output open is ended with the tree
	case err != nil:
		return passed, err
	}
	return true, nil
}

func tail(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > 20 {
		lines = lines[len(lines)-20:]
	}
	return strings.Join(lines, "\n")
}
