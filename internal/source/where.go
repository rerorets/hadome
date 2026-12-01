// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

package source

import (
	"errors"
	"os/exec"
	"strings"
)

// defaultBranches name the default branch, in the order they are tried. origin/HEAD is the remote's
// default branch as git clone sets it, so a repository whose default branch is develop needs none
// of the others.
var defaultBranches = []string{"origin/HEAD", "origin/main", "origin/master", "main", "master"}

// DefaultBase returns what a check compares head with when no base is given: where head branched
// off the default branch. head is a revision, or "" for the working tree, which branches off where
// HEAD does. Comparing with the branch point, not the branch's tip, keeps out what others merged
// into the default branch later, whether or not it was fetched. Without a common ancestor the tip
// is base. branch is the default branch found, or "" when there is none, and base is then HEAD.
func (g Git) DefaultBase(head string) (base, branch string, err error) {
	if head == "" {
		head = "HEAD"
	}
	for _, b := range defaultBranches {
		if _, err := g.text("rev-parse", "--verify", "--quiet", "--end-of-options", b+"^{commit}"); err != nil {
			continue
		}
		point, err := g.text("merge-base", "--end-of-options", b, head)
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 { // no common ancestor
				return b, b, nil
			}
			return "", "", err
		}
		return point, b, nil
	}
	return "HEAD", "", nil
}

// Where returns the repository's root as an absolute path, and the path from it to Root, "" at the
// root. Whether Root is the root is the prefix being empty, as git sees it, so that symbolic links
// and case-insensitive file systems cannot make two names of one directory differ. inRepo is false
// when Root is in no git repository.
func (g Git) Where() (top, prefix string, inRepo bool) {
	out, err := g.lines("rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil || len(out) != 1 {
		return "", "", false
	}
	top, prefix, _ = strings.Cut(strings.TrimSuffix(out[0], "\n"), "\n")
	return top, prefix, true
}

// text runs git and returns its output without the trailing newline.
func (g Git) text(args ...string) (string, error) {
	out, err := g.lines(args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.Join(out, "")), nil
}
