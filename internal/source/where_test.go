// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package source_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rerorets/hadome/internal/source"
)

// revParse returns the commit a revision names in dir.
func revParse(t *testing.T, dir, rev string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", rev).Output()
	if err != nil {
		t.Fatalf("git rev-parse %s: %v", rev, err)
	}
	return strings.TrimSpace(string(out))
}

// commit writes name and commits it in dir.
func commit(t *testing.T, dir, name string) {
	t.Helper()
	write(t, dir, name, name+"\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", name)
}

// branched is a repository whose default branch, named branch, moved on after feature branched
// off it at the returned commit. The working tree is on feature.
func branched(t *testing.T, branch string) (dir, point string) {
	t.Helper()
	dir = t.TempDir()
	git(t, dir, "init", "-q", "-b", branch)
	commit(t, dir, "a.txt")
	point = revParse(t, dir, "HEAD")
	git(t, dir, "switch", "-q", "-c", "feature")
	commit(t, dir, "b.txt")
	git(t, dir, "switch", "-q", branch)
	commit(t, dir, "c.txt")
	git(t, dir, "switch", "-q", "feature")
	return dir, point
}

// viewpoint: behaviour
// target: source.Git.DefaultBase
// Integration: only real git shows where branches meet. The default base is where head branched off
// the default branch, not its tip, whether the default branch is main or master; with a revision
// as head, where that revision branched off.
func TestTheDefaultBaseIsWhereHeadBranchedOff(t *testing.T) {
	for _, branch := range []string{"main", "master"} {
		t.Run(branch, func(t *testing.T) {
			dir, point := branched(t, branch)
			base, found, err := source.Git{Root: dir}.DefaultBase("")
			if err != nil || found != branch || base != point {
				t.Fatalf("want the branch point %s of %s, got %q of %q, err=%v", point, branch, base, found, err)
			}
			git(t, dir, "switch", "-q", "--detach", branch)
			base, _, err = source.Git{Root: dir}.DefaultBase("feature")
			if err != nil || base != point {
				t.Fatalf("with feature as head, want the branch point %s, got %q err=%v", point, base, err)
			}
		})
	}
}

// viewpoint: behaviour
// target: source.Git.DefaultBase
// The remote's default branch (origin/HEAD) comes first, so a repository whose default branch is
// develop needs no setting, though it also has a main.
func TestTheRemotesDefaultBranchComesFirst(t *testing.T) {
	up := t.TempDir()
	git(t, up, "init", "-q", "-b", "main")
	commit(t, up, "a.txt")
	git(t, up, "switch", "-q", "-c", "develop")
	commit(t, up, "b.txt")
	develop := revParse(t, up, "HEAD")
	down := filepath.Join(t.TempDir(), "down")
	git(t, filepath.Dir(down), "clone", "-q", up, down)
	git(t, down, "switch", "-q", "-c", "feature")
	commit(t, down, "c.txt")
	base, found, err := source.Git{Root: down}.DefaultBase("")
	if err != nil || found != "origin/HEAD" || base != develop {
		t.Fatalf("want where feature left origin/HEAD (develop), %s, got %q of %q, err=%v", develop, base, found, err)
	}
}

// viewpoint: boundaries and errors
// target: source.Git.DefaultBase
// Without a default branch, base is HEAD and no branch is named, so that the caller can say only
// uncommitted changes are compared. A default branch that shares no history with head is base at
// its tip.
func TestTheDefaultBaseWithoutABranchPoint(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "trunk")
	commit(t, dir, "a.txt")
	base, found, err := source.Git{Root: dir}.DefaultBase("")
	if err != nil || found != "" || base != "HEAD" {
		t.Fatalf("want HEAD and no branch, got %q of %q, err=%v", base, found, err)
	}
	git(t, dir, "switch", "-q", "--orphan", "main")
	commit(t, dir, "z.txt")
	git(t, dir, "switch", "-q", "trunk")
	base, found, err = source.Git{Root: dir}.DefaultBase("")
	if err != nil || found != "main" || base != "main" {
		t.Fatalf("with unrelated histories, want main's tip, got %q of %q, err=%v", base, found, err)
	}
}

// viewpoint: boundaries and errors
// target: source.Git.Where
// Where tells the root from a folder below it as git sees them, also through a symbolic link to
// the root, and tells a folder outside any repository.
func TestWhereTellsTheRoot(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	if err := os.MkdirAll(filepath.Join(dir, "sub", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip("symbolic links are not available here:", err)
	}
	for _, c := range []struct{ root, prefix string }{{dir, ""}, {link, ""}, {filepath.Join(dir, "sub", "deep"), "sub/deep/"}} {
		top, prefix, inRepo := source.Git{Root: c.root}.Where()
		if !inRepo || prefix != c.prefix || top == "" {
			t.Errorf("%s: want prefix %q in a repository, got top %q prefix %q inRepo=%v", c.root, c.prefix, top, prefix, inRepo)
		}
	}
	if _, _, inRepo := (source.Git{Root: t.TempDir()}).Where(); inRepo {
		t.Errorf("a folder outside any repository is not in one")
	}
}
