# Engine

## Responsibility

The engine decides whether a change made anything worse. It runs rules against two versions of a repository — the *base* (usually the main branch) and the *head* (the change) — and reports only what got worse.

It does:

- Obtain the base and head versions through a source
- Run the enabled rules on both versions
- Compare the results per rule and keep only regressions
- Apply exceptions that carry a written reason
- Produce a deterministic report and an exit code
- Run every rule's self-test cases
- Give the content of existing findings (`hadome check --existing`), and list the findings in one version without deciding anything (`hadome inspect`)

It does not:

- Know any language. Finding tests, reading imports and measuring size belong to language adapters
- Know any rule's logic. Rules produce results; the engine only compares them
- Modify the repository, talk to the network, or read the clock
- Post comments, open issues or call any hosting service. CI does that from the report if it wants to

## Two kinds of rules

Some rules find violations ("this test sleeps"). Others measure something ("the set of (viewpoint, target) pairs the tests guard"). They regress differently, so the engine treats them as two kinds.

| Kind | A rule returns | Regression means | Example |
|---|---|---|---|
| **Finding rule** | A set of findings | A finding in head that has no match in base | `tests/no-sleep`, `deps/not-in-diagram`, `size/function-lines` |
| **Measure rule** | A set of guarded items | An item in base that is missing from head, unless the rule confirms it was removed legitimately | `tests/scope-shrunk`, `tests/purity-lost` |

A measure rule decides what "removed legitimately" means (for `tests/scope-shrunk`: the target no longer exists in head). The engine only asks.

A missing item is normally reported as the base item. When the measure rule is also a `LossExplainer`, the engine calls its `Lost` before reporting. `Lost` looks at head and rewrites the item's file, line and wording. Example: `tests/purity-lost` points at the import in head that made the unit impure, and says what it reaches. The base item alone cannot say what changed in head.

An item marked `Review` that is missing from head goes to the reviews instead of the regressions, like a finding marked `Review`.

### Rules that find against base

Some finding rules decide from base whether something in head is a violation. Example: `deps/cycle` fails only imports of pairs base does not have. Looking at one version alone, it could not tell an import that was already there and has just joined a new cycle from a new violation.

Such a rule is a `BaseFindingRule` and has `FindAgainst(base, head Input)` instead of `Find`.

| Version | What the engine calls |
|---|---|
| base | Nothing. It has no findings |
| head | `FindAgainst(base, head)`. Its findings are suppressed by exception markers like any other, and become regressions or reviews |

- Base has no findings, so no head finding matches base, and each is a regression. Leaving out what was already there, by looking at base, is the rule's job
- An exception marker that suppressed such a finding suppresses nothing once the change is in base. It shows up as `engine/marker-unused` in both versions, which match, so it is no regression. It can be removed

## Matching findings across versions

A finding must be recognised as "the same one" in base and head even when lines move. Line numbers alone would make every edit above a finding look like a new violation.

A finding marked `Review` is never a regression: when it is new in head it goes to the report's reviews and makes the result exit code `3`. Rules use it for things that are uncertain or that a person should decide (for example, a test whose target could not be identified).

A finding carries a **fingerprint**:

- the rule id
- the file path, after following renames reported by the source
- a rule-chosen anchor that survives unrelated edits (for example the enclosing function's name, or the normalised text of the offending line)

Two findings with the same fingerprint are the same finding. When fingerprints collide within one file (the same violation written twice in one function), they are matched by count: head may have as many as base without regressing.

A finding about an amount (lines, parameters) also carries the measured value. A head finding that matches base but has a larger value is a regression: the violation got worse. One whose value stayed or shrank is not. The wording of a violation that got worse adds its value in base. Example: `store/store.go: lines 840, limit 500; grew from 812`

Line numbers are kept for display only.

## Exceptions

An exception is written where it applies:

```text
gate:allow <rule-id> reason: <text>
```

- It applies to the line it is on and to the next line
- A finding about a whole file is covered only by a marker at the top of the file. Today that is `size/file-lines` alone. A marker near the line the finding points at does not cover it
- A marker without `reason:` followed by text has no effect, and is itself reported as a finding (`engine/marker-without-reason`)
- A marker naming an unknown rule is reported as a finding (`engine/marker-unknown-rule`)
- A marker that suppresses nothing is reported as a finding (`engine/marker-unused`), so stale exceptions do not pile up
- The prefix is `gate:`, never the tool's name, so renaming hadome never forces users to edit their code
- An exception is new when it is in head and has no match in base, matched by rule id, file after renames and reason text. So an exception whose reason text changed counts as new, because the justification is what a person must review. Exceptions that were already in base are never reported again
- New exceptions do not fail the check, but they make the result need review (exit code `3`): no regressions, and at least one new exception for a person to look at. Who approves it is up to the workflow (a label, a reviewer, a decision queue)

How the marker is found inside a comment is the language adapter's job. The engine receives markers as data.

### A marker at the top of a file

A marker is at the top of its file when it is on a comment line and every line above it is one of these.

| Line | Example |
|---|---|
| A blank line | |
| A comment line; for a comment over several lines, every line to its end | A license header, `//go:build` |
| A line 1 that starts with `#!` | `#!/usr/bin/env python3` |
| A line that is only `---` | A YAML document separator |

A comment line is a line that starts with a comment: `//`, `/*` or `#`. From the second line of a comment over several lines on, a line may start with anything. A line with code before its comment is not a comment line.

- **At the top**: below a license header, below `//go:build`, below YAML's `---`
- **Not at the top**: below Go's or Kotlin's `package` line, below a Python module docstring, below an `import`
- **Why**: a marker at the top stays in place however the file's content grows or shrinks and whatever the limit is. And it is where a reader starts reading the file, so it is hard to miss.

A marker at the top follows the same rules as any other marker. One without a reason has no effect, and one that suppresses nothing is reported as `engine/marker-unused`.

## Sources

The engine never assumes git. A **source** provides the two versions.

| Source | Base | Head |
|---|---|---|
| `git` (default) | A revision (`--base`); when omitted, where head branched off the default branch ("The default base" below) | A revision (`--head`); the working tree when omitted |
| `dir` | A directory (`--base-dir`) | A directory (`--head-dir`) |

Giving both revisions and directories leaves it undecided which to compare, so the check stops with exit code `2`.

### The default base

Without `--base`, base is where head branched off the default branch (`git merge-base`), the same idea as `git diff origin/main...HEAD` with three dots.

**Finding the default branch**: the first of these that exists.

1. `origin/HEAD`, the remote's default branch, which `git clone` sets. A repository whose default branch on GitHub is `develop` gets it with nothing to configure
2. `origin/main`
3. `origin/master`
4. `main`
5. `master`

**Why the branch point**: compared with the tip of the default branch, the changes others merged into it later would count as part of this change. For example, after a fetch moves `origin/main` while the branch has not caught up, a test someone else added looks removed by this change, and `tests/scope-shrunk` appears. Compared with the branch point, only what this branch changed is compared, whether or not it was fetched, and without the network.

- With `--head REV`, it is where `REV` branched off the default branch
- When they share no ancestor (unrelated histories), the tip of the default branch is base
- When none is found, base is `HEAD`, and standard error says so, so that it is noticed that only uncommitted changes are compared
- With `--base`, base is that revision itself, not a branch point, so that a use such as `--base HEAD~1`, comparing with one point, keeps its meaning
- No `.hadome.yml` setting names the default branch. A change could rewrite it to compare with itself, so that nothing gets worse

### Where it runs

Inside a git repository, the commands that read the working tree must run at its root. Run anywhere else, they stop with exit code `2` and name the root on standard error.

- **Commands**: `check`, `mutate` and `inspect` (each when reading a git revision or the working tree), `self-test`, `config check`, `suggest`, `init`
- **Why stop**: run below the root, they read only that folder and not the root's `.hadome.yml`, compare a narrow tree with the built-in settings, and say exit code `0` without a word. For example, `check` run in hadome's own `internal/engine` counted 56 existing findings instead of the 17 at the root, and exited `0`
- **Why not move to the root**: walking up may check more than the person meant. For example, someone who keeps their home directory in git and runs it in an untracked folder would check the whole home directory
- **Telling the root**: by whether `git rev-parse --show-prefix` is empty, never by comparing path strings, so that symbolic links (macOS's `/tmp` and `/private/tmp`) and case-insensitive file systems cannot confuse it. In a worktree or a submodule it is empty at that tree's root
- **Outside git**: `self-test`, `config check`, `suggest` and `init` run in the current directory, as before. `check`, `mutate` and `inspect` reading git already stop with exit code `2`, since git finds no repository
- **Given directories (`--base-dir`, `--head-dir`, `--dir`)**: they do not stop. The directories given decide the trees read, not the current directory

The `git` source does not read a submodule as files of this repository, in a revision or in the working tree alike: its content belongs to another repository.

The `git` source reads the files of a revision in these steps:

- `git ls-tree -r -z` gives each file's path and object ID
- `git cat-file --batch` is given object IDs only, one per line, never paths. A file name holding a newline would split one request in two and shift the content of every file after it
- When an answer names another ID than the one asked for, or no answer comes, the file is not skipped: the check stops with exit code `2`

Every git command given a revision gets `--end-of-options` before it, so that a revision starting with `-` (`--output=<path>`, say) is never read as an option.

Each version is exposed as a read-only file system. Other version-control systems, or systems that are not git at all, plug in as further sources.

### Symbolic links and special files

No source follows a symbolic link. As git stores one, a link is read as a file whose content is the path it points to, in a revision, the working tree and a directory alike.

| What the version holds | How it is read |
|---|---|
| A regular file | Its content. A file over 128 MiB is left out of the version unread and goes to a person's review as `unknown/too-large` (exit code `3`). A file base already left out is not listed |
| A symbolic link | A file whose content is the path the link points to, whether that is a directory or nothing at all. On Windows, `\` between its parts becomes `/`, as git stores it |
| A path through a link (`link/file`) | Does not exist. Git does not make what is behind a link a file of the version either |
| A FIFO, a device and the like | Not a file of the version. Git does not store them either |

- **Why links are not followed**: whoever opens a change can make hadome read a file outside the repository by adding a link, `.hadome.yml -> /etc/passwd` say, or an input without end, `z.py -> /dev/zero` or a FIFO. Without following links, hadome reads only what the repository holds
- **Why a file over the limit goes to a person**: leaving it out silently would pass the file without judging it, and stopping would leave every other file unchecked over a single large data file. So the check goes on with the other files and tells a person what it did not read. 128 MiB is above the largest file GitHub accepts (100 MB), so ordinary repositories never reach it
- Commands that read the working tree (`hadome config check`, `hadome init`, `hadome suggest diagram` and others) read it the same way (`source.Tree`)

### Renames

Renames are detected by the engine, not by the source, so every source behaves the same:

- A file missing from head whose exact content appears at a path missing from base is a rename (matched by content hash; see "Content hashes" below)
- A source may report more renames it knows about (git does, including files whose content changed slightly); those are added on top
- Files that were renamed and changed, with a source that cannot tell, look like a removal and an addition. There is no similarity-based detection

### Content hashes

Both rename detection and the analyzer's reuse (see "Remembering only what head can hit" in [analysis-reuse.md](analysis-reuse.md)) use the hash of the content of every file of a version. So that no file is read and hashed twice, the engine wraps each version's file system in a type that remembers hashes before using it.

```mermaid
classDiagram
  class FS {
    <<interface, io/fs>>
    +Open(name string) (fs.File, error)
  }
  class summedFS {
    <<engine>>
    +Open(name string) (fs.File, error)
    +Sum(name string) ([32]byte, error)
  }
  class Version {
    <<engine>>
    +Label string
    +FS fs.FS
    +Root string
  }
  summedFS ..|> FS
  summedFS --> FS : the version before wrapping
  Version --> summedFS : held in FS
```

- **When it wraps.** Once the engine has a version from the source, it wraps its `FS` in `summedFS`, before rename detection and analysis. Rename detection and the analyzer receive the wrapped version
- **`Sum(name)`.** Returns the SHA-256 of the file's content. It reads and hashes a file only the first time it is asked about it, and remembers the answer. When the file cannot be read, it remembers that error and returns it
- **Operations as an `fs.FS`.** Opening, reading, looking at information and listing go straight to the file system before wrapping. Only hashes are remembered, never contents: holding contents would grow memory by the size of the version on a large repository
- **Rename detection.** It gets the hashes of every file of both versions with `Sum`
- **Concurrent calls.** `Sum` is safe to call concurrently. When the same file is asked about at once, it is read and hashed once, and every call gets the same answer
- **Answers do not change.** For the whole run, `Sum` returns the hash of the content a file had when it was first read. Even for a version that may change during the run, such as the working tree, rename detection and the analyzer's reuse use the same answer

## Analysing the two versions

- When the analyzer is a `PairAnalyzer`, the engine has it analyse both versions in one call to `AnalyzePair`. The analyzer can then use in head the results computed for base that it confirmed to be the same for head ([analysis-reuse.md](analysis-reuse.md))
- With an analyzer that is not a `PairAnalyzer`, the engine calls `Analyze` for each version
- Either way, each version's facts are the same. The engine applies the rules once it has the facts of both versions

## Determinism

- Same input, same output: findings and items are sorted; maps are never iterated for output
- No clock, no network, no environment-dependent paths in the report
- A rule that fails to run is treated as a configuration error (exit code `2`), never a pass. A rule that did not run checked nothing

## Output

| Format | For | Content |
|---|---|---|
| `text` | People | Regressions sorted by rule, then reviews and new exceptions, then invariant candidates, then the units where calls on values of unknown type grew, then, for a change that introduces hadome, the settings that differ from the built-in ones, then a one-line summary including how many existing findings were left untouched, when there are any |
| `json` | Agents and CI | A versioned schema: regressions and reviews (rule, file, line, message, why it matters, how to fix, value), new exceptions with reasons, invariant candidates, the units where calls on values of unknown type grew (`unfollowed`, [rules-deps.md](rules-deps.md), "How it is reported"), for a change that introduces hadome the settings that differ from the built-in ones (`introduced`: key, file, line, the built-in value, the configured value, whether it is looser), the count of existing findings, with `--existing` the existing findings (`existing`, "[Seeing existing findings](#seeing-existing-findings)"), the exit code |

The JSON schema has its own version number and changes only by adding fields.

When a value from the repository holds a character that cannot be shown, `text` writes that value quoted and escaped the way a Go string literal is. Example: `"x\n::error::y.py":3`.

- **Which values**: file names, rule IDs, exception reasons, gates' messages, invariant candidates, configuration values
- **Characters that cannot be shown**: control characters such as a newline or ESC, line separators, bidirectional overrides. Bytes that are not UTF-8 are treated the same
- **Why**: a newline in a value starts a new line, and a CI may read that line as a command. Example: GitHub Actions runs a line that starts with `::`. ESC reaches the terminal and rewrites what it shows
- **`json`**: `encoding/json` escapes the same characters, so it is left as it is

A finding about a whole file still has a line when there is one to point at. Example: `size/file-lines` points at the first line over the limit ([rules-size.md](rules-size.md)). Only a finding with no line to point at has none. Examples: `unknown/unread`, `tests/invariant-unguarded`. Then `text` writes only the file as its place, and `json` sets `line` to `0`.

| Exit code | Meaning |
|---|---|
| `0` | No regressions |
| `1` | At least one regression |
| `2` | Configuration error or a rule failed to run |
| `3` | No regressions, but something needs a person's review: a new exception, a change that loosens configuration, a gate not run (one the change adds, or whose command it changes), or something a rule sent for review (more unidentified facts than in base, and the like) |

When several apply, the highest-priority one wins: `2`, then `1`, then `3`, then `0`.

Exit code `3` is raised once, by the change that introduces the thing to review. Once that change reaches the base branch, it is part of the base, and later changes do not raise it again.

## Self-tests

Every rule ships with cases: a small base tree, a small head tree, and the expected regressions. `hadome self-test` runs all cases of all rules, including product-specific gates, and fails a rule without cases. The built-in rules' cases also run in hadome's own tests. When the analyzer is a `Reuser`, which reuses results across versions, every case runs twice, with reuse and without, and fails when the two reports' JSON differ byte for byte ([analysis-reuse.md](analysis-reuse.md)). Gates live only in the user's repository, so `hadome check` also runs a gate's self-test once before using it. If it fails, the check stops with exit code `2` without using the gate's results. It does not run the self-test of a gate it does not run (next section).

## Product-specific gates

A product adds its own gate as an **external command** declared in its configuration. The engine runs it once per version (base, then head) with a JSON request on standard input, reads findings or items as JSON on standard output, and compares them exactly like a built-in rule. The gate never compares versions itself; it only looks at one tree.

The full protocol is in [external-gates.md](../external-gates.md). Any language can implement a gate this way, and the product's knowledge stays in the product's repository.

The engine itself never starts a process. `Engine.ConfigRules` builds extra rules from head's configuration; `cmd/hadome` sets it to the gate package's builder ([gates.md](gates.md)). The engine passes `ConfigRules` only the gates base's configuration declares with the same `id` and the same `run`; it builds no rule for any other gate, and reports it for review as `config/gate-not-run` (exit code `3`), so that whether a command may run is never decided by the configuration in the change ([gates.md](gates.md), "Which gates may run"). A rule that returns an error could not run, and the check stops with exit code `2`. A rule that implements `SelfTester` tests itself instead of providing cases. Every built-in rule implements `Describer`: `About` returns what it finds, why that matters, how to fix it, and the configuration keys that tune it. `hadome explain <rule id>` prints that with the names of the rule's self-test cases. A finding's `why` and `fix` use the same text as `About` wherever they do not depend on what was found, so the explanation and the output never disagree.

## Seeing existing findings

`check` decides whether anything got worse, so it gives existing findings only as a count (`untouched`). There are two ways to see what they are. They differ in what the findings are compared with, so they are kept apart.

| Way | What it gives | Example |
|---|---|---|
| `hadome check --existing` | The findings on both base and head. Findings the change fixed or added are not in it | Reviewing a change, to see the findings already in the files it touched |
| `hadome inspect` | Every finding in one version | In a repository that has just taken up hadome, deciding where to start fixing |

### `check --existing`

- The head findings matched with base go into the report's `Existing`. Today only their count goes into `Untouched`
- The place is head's file and line. A finding that moved since base points where it is now
- The exit code does not change. Existing findings are neither regressions nor reviews, as before
- `json` gets `existing` only with the flag. Without it the output is as it is today
- `text` gets a section of existing findings before the summary

### `inspect`

`hadome inspect` runs the rules on one version and lists the findings without deciding anything. It compares with no base, so it is a command of its own, not part of `check`.

**The version listed**

| Given | Lists | Example |
|---|---|---|
| Nothing (default) | The working tree | `hadome inspect` |
| `--rev REV` | A git revision | `hadome inspect --rev origin/main` |
| `--dir DIR` | A directory | `hadome inspect --dir ../product-a` |

- Given both `--rev` and `--dir`, which to list is undecided, so it stops with exit code `2` (as in `check`'s "Sources")
- The configuration is the listed version's own `.hadome.yml`. There is no base, so neither `config.ForBase` nor the limits on `extends` apply

**The rules listed**

Whether a rule is listed depends on what it finds. A rule that finds what is there is listed; a rule that finds that something changed is not, since one version holds no change.

| Finds | Rules | Listed |
|---|---|---|
| What is there | `tests/*` (but the two below), `size/*`, `comments/*`, `deps/not-in-diagram`, `deps/diagram-stale`, `deps/layer`, `deps/call-not-in-diagram`, `code/config-literal`, `code/swallowed-error`, `unknown/*`, `engine/marker-*` | Yes |
| The cycles and copies that are there | `deps/cycle`, `code/duplicate` | Yes, run with an empty version as base |
| That one of two copies changed | `code/diverged-copy` | No |
| That tests stopped calling code | `tests/scope-shrunk` | No |
| That a unit stopped being pure | `tests/purity-lost` | No |
| That the configuration was loosened, or a gate added or changed | `config/loosened`, `config/gate-not-run` | No |

- A rule such as `code/config-literal`, where more than on base is a regression, itself returns the places in one version. The engine is what compares the counts, so listing gives every place there is
- `deps/cycle` and `code/duplicate` use base only to leave out the pairs that were already there. With an empty version as base nothing is left out, so every pair there is comes out
- The rules not listed are named in the output, so that the list is not taken for the result of every rule

In terms of types, the engine calls `Find` of a `FindingRule`, and `FindAgainst` of a `BaseFindingRule` with an empty base and the listed version. It lists no `MeasureRule`. A `BaseFindingRule` that finds a change (`code/diverged-copy`) implements `ChangeOnly` to tell the engine so, and the engine does not list it. This keeps a table of rule names out of the engine.

**Exceptions**

- Exception markers apply as in `check`. A suppressed finding is not in the list of findings
- The exceptions that suppress findings are listed separately, with their reasons. They are part of the inventory too; for example, to find exceptions whose reasons no longer hold
- The exceptions come in the order of file and line. The adapter sorts the comments by path, so the engine does not sort them again

**Gates**

`inspect` runs the gates in the working tree's `.hadome.yml`. As with `hadome self-test`, the configuration checked out locally is taken as trusted by the person running hadome.

`cmd/hadome` reads the working tree's configuration and passes it to `Inspect` as `trusted`. The engine splits the gates with the same `splitGates` as `check`, with `trusted` in place of base's configuration. Exception markers naming a rule not listed or a gate not run are left alone, as `check` does for `config/gate-not-run`: they suppress nothing here, so reporting them as `engine/marker-unused` would be wrong.

| Version listed | Gates run |
|---|---|
| The working tree (default) | Every gate in the configuration |
| `--rev`, `--dir` | Only the version's gates that the working tree's configuration declares with the same `id` and the same `run` |

- Before running them, it runs the gates' self-tests once, as `check` does. If one fails, the gates' results are not used and it stops with exit code `2`
- Only the results of gates that return findings are listed. A gate that returns items is not listed, like a measure rule
- The gates not run are named in the output by `id`
- Listing an unknown branch with `--rev` does not run the gates that branch added or whose `run` it changed

**Exit code**

| Exit code | Meaning |
|---|---|
| `0` | Listed. `0` even when there are findings |
| `2` | A configuration error, or a rule could not run |

- Findings never make it `1`. It decides nothing, so it is not meant to fail CI; failing is `check`'s job
- A finding with `Review` is listed like the others and marked `review`. It does not make the exit code `3`

**Output**

| Format | Content |
|---|---|
| `text` | Findings sorted by rule, then by file and line. Then the exceptions, the rules and gates not listed, and last a summary of counts per rule |
| `json` | A schema apart from `check`'s (`inspect`'s `schema`): findings (rule, file, line, message, why it matters, how to fix, value, `review`), exceptions (rule, file, line, reason), the rules and gates not listed, counts per rule |

- A finding's wording, `why` and `fix` are those of `check`, so that one finding is not worded differently by different commands
- Escaping of unprintable characters in `text`, `--lang`, and deterministic ordering are as in `check`

## Types and interfaces

```mermaid
classDiagram
  class Engine {
    +Analyzer Analyzer
    +Rules []Rule
    +Workdir string
    +Candidates func(Input) []Candidate
    +ConfigRules func(c config.Config) ([]Rule, error)
    +Check(src Source) (Report, error)
    +Inspect(v Version, trusted config.Config) (Listing, error)
    +SelfTest() []CaseResult
  }
  class Listing {
    +Findings []Finding
    +Exceptions []Marker
    +SkippedRules []string
    +SkippedGates []string
  }
  class Source {
    <<interface>>
    +Base() (Version, error)
    +Head() (Version, error)
    +Renames() (map~path,path~, error)
  }
  class Version {
    +Label string
    +FS fs.FS
    +Root string
  }
  class Analyzer {
    <<interface>>
    +Analyze(v Version, c config.Config) (*facts.Analysis, error)
  }
  class PairAnalyzer {
    <<interface>>
    +AnalyzePair(base Version, baseCfg config.Config, head Version, headCfg config.Config) (*facts.Analysis, *facts.Analysis, error)
  }
  class Reuser {
    <<interface>>
    +WithoutReuse() Analyzer
  }
  class Input {
    +Facts *facts.Analysis
    +Config config.Config
    +Version Version
  }
  class SelfTester {
    <<interface>>
    +SelfTest() error
  }
  class Describer {
    <<interface>>
    +About() About
  }
  class About {
    +Finds string
    +Why string
    +Fix string
    +Keys []string
    +Review bool
  }
  class Rule {
    <<interface>>
    +ID() string
    +Cases() []Case
  }
  class FindingRule {
    <<interface>>
    +Find(in Input) ([]Finding, error)
  }
  class BaseFindingRule {
    <<interface>>
    +FindAgainst(base Input, head Input) ([]Finding, error)
  }
  class ChangeOnly {
    <<interface>>
    +ChangeOnly()
  }
  class MeasureRule {
    <<interface>>
    +Measure(in Input) ([]Item, error)
    +RemovedLegitimately(it Item, head Input) (bool, error)
  }
  class LossExplainer {
    <<interface>>
    +Lost(it Item, head Input) Item
  }
  class Finding {
    +Rule string
    +File string
    +Line int
    +Anchor string
    +Message string
    +Why string
    +Fix string
    +Review bool
    +Value int
  }
  class Item {
    +Rule string
    +Key string
    +File string
    +Line int
    +Detail string
    +Why string
    +Fix string
    +Review bool
  }
  class Marker {
    +Rule string
    +Reason string
    +File string
    +Line int
  }
  class Report {
    +Regressions []Finding
    +Reviews []Finding
    +NewExceptions []Marker
    +Candidates []Candidate
    +Untouched int
    +Existing []Finding
    +ExitCode() int
  }
  class Case {
    +Name string
    +Base fs.FS
    +Head fs.FS
    +WantFail []string
    +WantReview []string
  }
  Engine --> Source
  Engine --> Analyzer
  Analyzer <|-- PairAnalyzer
  Engine --> Rule
  Source --> Version
  Rule <|-- FindingRule
  Rule <|-- BaseFindingRule
  Rule <|-- MeasureRule
  BaseFindingRule <|-- ChangeOnly
  MeasureRule <|-- LossExplainer
  FindingRule ..> Input
  BaseFindingRule ..> Input
  MeasureRule ..> Input
  FindingRule --> Finding
  BaseFindingRule --> Finding
  MeasureRule --> Item
  Engine --> Report
  Engine --> Listing
  Listing --> Finding
  Listing --> Marker
  Report --> Finding
  Report --> Marker
  Rule --> Case
```

`facts.Analysis` is what the language adapters provide (files, comments, symbols, tests); its design is in [adapters.md](adapters.md). `config.Config` is one version's configuration ([configuration.md](configuration.md)). A rule sees both through `Input` and nothing else.

### Configuration in a check

The engine loads the configuration of both versions before analysing anything. An invalid configuration in either version stops the check with exit code `2`.

- Head is analysed and judged with head's configuration
- Base is analysed with head's settings and tables (the hazard, io and assertion tables, built in plus what the configuration adds) (the hazard, io and assertion tables, built in plus what the configuration adds) but its own invariants and its own dependency diagram (`config.ForBase`), so tightening a setting never fails a change on code that was already there, while a new invariant without a guarding test still does
- Changes that loosen the configuration are reported as `config/loosened` reviews (exit code `3`). This is the engine's own check, not a rule, so no exception marker can silence it
- Head's configuration is read by `config.LoadHead`. Of the shared layers, only the files base's configuration lists in `extends` are read ([configuration.md](configuration.md), "Reading the shared layers")

## Invariants

1. A finding present in base never fails the check, wherever it moved
2. The same base, head and configuration always produce the same report, byte for byte
3. A marker without a reason never suppresses anything
4. A rule that cannot run makes the check fail with exit code `2`, never pass
5. The engine never writes to the repository and never opens a network connection
6. Every built-in rule has at least one self-test case, and all cases pass in a release. A gate is used by `check` only when its self-test passes
7. In the `text` output, no value from the repository starts a new line or writes a control character
8. The gates `check` runs are only those base's configuration declares with the same `id` and the same `run`
9. The gates `inspect` runs are only those the working tree's configuration declares with the same `id` and the same `run`. The rules and gates not listed are always named in the output
10. Existing findings never change the exit code of `inspect` or of `check --existing`
11. Run inside a git repository but not at its root, a command that reads the working tree gives no result and stops with exit code `2`

## Deliberately left out

- Language adapters and the contents of `facts.Analysis` (separate design)
- The individual rules (separate designs per group)
- Mutation-based scope (outside the engine)
- Caching across runs, and parallel execution
- Fixing findings automatically
- Listing, in `inspect`, the rules that find a change. All of them look at a change; guessing one inside a single version would call something changed that did not change
- Filtering in `inspect` (flags that pick rules or paths). Filtering the `json` with `jq` is enough
