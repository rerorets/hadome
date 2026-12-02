<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/logo-dark.svg">
    <img src="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/logo-light.svg" alt="hadome" width="460">
  </picture>
</p>

<p align="center">
  <strong>Hand the work to AI agents without shrinking what your tests guard.</strong><br>
  A checker that reports the violations a change adds and the tests it weakens.
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
  <a href="https://github.com/rerorets/hadome/releases"><img alt="Release" src="https://img.shields.io/github/v/release/rerorets/hadome?include_prereleases&sort=semver"></a>
  <a href="https://github.com/rerorets/hadome/actions/workflows/ci.yml?query=branch%3Amain"><img alt="CI" src="https://github.com/rerorets/hadome/actions/workflows/ci.yml/badge.svg?branch=main&event=push"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/rerorets/hadome"><img alt="OpenSSF Scorecard" src="https://api.scorecard.dev/projects/github.com/rerorets/hadome/badge"></a>
  <a href="https://www.bestpractices.dev/projects/16919"><img alt="OpenSSF Best Practices" src="https://www.bestpractices.dev/projects/16919/badge"></a>
  <img alt="Languages" src="https://img.shields.io/badge/languages-TS%20%7C%20Python%20%7C%20Java%20%7C%20Kotlin%20%7C%20Go%20%7C%20Rust%20%7C%20Terraform%20%7C%20Ansible-555.svg">
</p>

<p align="center">
  English · <a href="README.ja.md">日本語</a>
</p>

<p align="center">
  <img src="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/demo.gif" alt="Deleting only a test stops with tests/scope-shrunk and exit code 1; deleting the code along with it passes as cleanup with exit code 0">
</p>

## Overview

hadome (歯止め) compares a change with main and reports the violations the change adds and the tests it weakens. Violations already on main are not reported.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/compare-dark.svg">
    <img src="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/compare-light.svg" alt="An example where the three violations already on main are not reported, and only the three the change adds are, with exit code 1" width="760">
  </picture>
</p>

It looks at how code is written (dependency direction, size, comments) and how tests are written. Tests are compared not by their number but by the functions they call. When deleting a test narrows that scope, it is reported as a regression.

It is meant for repositories where AI agents such as Claude Code and Codex write most of the code. It stops an agent from getting a task through by deleting a test, skipping one without a reason, or removing the assertions until the test checks nothing. The result is also available as JSON, which agents read to fix what it reports.

One binary reads TypeScript, Python, Java, Kotlin, Go, Rust, Terraform and Ansible.

## Example output

A change that deletes the only test of `store.Append`, adds a sleep to another test, and adds an import the dependency diagram does not draw:

```console
$ hadome check --base main
✗ deps/not-in-diagram          import not in the diagram: store → core (no arrow store --> core)
  store/store.go:3
  why: the diagram (docs/deps.md) is how people and agents know what may depend on what; an import it does not draw makes it wrong
  fix: depend on what the diagram allows, often through an interface the importing unit declares; if the design changed, draw the arrow, which a person reviews
✗ tests/no-sleep               test waits by sleeping: time.Sleep(10 * time.Millisecond)
  worker/worker_test.go:11
  why: a sleep is either too long (a slow suite) or too short (a flaky test); it never waits for the actual event
  fix: wait for the event itself: a channel, a callback, or a condition with a deadline that fails loudly
✗ tests/scope-shrunk           guarded scope shrank: example.com/app/store.Append is no longer exercised by any active test (was: TestAppendKeepsRows)
  store/store_test.go:9
  why: the behaviour of example.com/app/store.Append can now change without any test noticing
  fix: keep or restore a test that calls example.com/app/store.Append, or remove example.com/app/store.Append itself if it is no longer needed
3 regression(s).
```

The output is in English by default. With `--lang ja` it comes out in Japanese: the findings' wording (`message`, `why`, `fix`), `hadome explain <rule>` and the summary line. JSON keys, rule IDs and exit codes do not change. The setting that makes it Japanese without the flag is under "Configuration and exceptions" below.

A value from the repository, such as a file name or an exception's reason, that holds a control character (a newline, ESC) is written quoted and escaped the way a Go string literal is. That way a newline in a value cannot split the line and slip a command line into a CI log.

## Regression vs. cleanup

When three tests disappear, their number alone cannot tell cleanup from regression. hadome works out the functions and methods each test calls (its targets), and compares the set of targets that active tests reach: the guarded scope.

| What you did | Count | Guarded scope | Verdict |
|---|---|---|---|
| Merged three duplicate tests into one | Down | Unchanged | Cleanup |
| Deleted code together with its tests | Down | Gone with the targets | Cleanup |
| Deleted or weakened only the tests | Down or same | Narrower | Regression |

A behaviour you no longer need passes as cleanup when you delete the code along with its tests.

The background, thinking of tests in three layers (invariants, writing rules, check), is in [the model](docs/model.md).

## Quick start

Run every command at the root of the repository.

```sh
cd path/to/your-repo
```

### 1. Install

Open the one for your language. Each pins the version. Every way installs the same binary and reads the same `.hadome.yml` ([distribution](docs/design/distribution.md)).

From here on, commands are written as `hadome …`. Use the form for how you installed it, such as `npx hadome …` or `go tool hadome …`.

<details>
<summary>TypeScript / JavaScript</summary>

```sh
npm install --save-dev --save-exact hadome   # pnpm, yarn and bun work too (bun add -d -E hadome, then bunx hadome check)
npx hadome check
```

</details>

<details>
<summary>Python (uv, pip)</summary>

```sh
uv add --dev hadome==0.14.0                   # or pip install hadome==0.14.0
uv run hadome check
```

</details>

<details>
<summary>Java / Kotlin (Gradle)</summary>

```kotlin
// build.gradle.kts
plugins { id("io.github.rerorets.hadome") version "0.14.0" }
```

Run it with `./gradlew hadomeCheck`.

</details>

<details>
<summary>Java / Kotlin (Maven)</summary>

```xml
<!-- in pom.xml, under <build><plugins> -->
<plugin>
  <groupId>io.github.rerorets</groupId>
  <artifactId>hadome-maven-plugin</artifactId>
  <version>0.14.0</version>
</plugin>
```

Run it with `mvn hadome:check`.

</details>

<details>
<summary>Go (<code>go get -tool</code>)</summary>

```sh
go get -tool github.com/rerorets/hadome/cmd/hadome
go tool hadome check
```

Built from source. With a C compiler it reads all eight languages; without one, Go, Terraform and Ansible only.

`go get -tool` adds hadome's dependencies to your product's `go.mod`. Go picks one version of each dependency for the whole module, so your product's dependencies can move up to match hadome's. To avoid that, keep a separate `go.mod` for tools. Then pass `-modfile=tools.mod` on every call, and commit `tools.mod` and `tools.sum` as you do `go.mod`.

```sh
cp go.mod tools.mod
go get -modfile=tools.mod -tool github.com/rerorets/hadome/cmd/hadome
go tool -modfile=tools.mod hadome check
```

</details>

<details>
<summary>Rust (cargo binstall)</summary>

```sh
cargo binstall hadome@0.14.0
hadome check
```

</details>

<details>
<summary>Anything else (Homebrew, Windows, archives)</summary>

```sh
brew install rerorets/tap/hadome
hadome check
```

You can also install from an archive on the [releases](https://github.com/rerorets/hadome/releases) page. On Windows, which has no Homebrew, use this or the Python way. The steps below put `hadome` on PATH. On Windows, call it from a terminal opened after PATH is changed.

```powershell
# Windows (PowerShell); on an arm64 machine, use windows_arm64
Invoke-WebRequest https://github.com/rerorets/hadome/releases/latest/download/hadome_0.14.0_windows_amd64.zip -OutFile hadome.zip
Expand-Archive hadome.zip -DestinationPath "$HOME\hadome"
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$HOME\hadome", "User")
# open a new terminal, then:
hadome version
```

```sh
# macOS and Linux; linux_arm64, darwin_amd64 and darwin_arm64 are there too
curl -LO https://github.com/rerorets/hadome/releases/latest/download/hadome_0.14.0_linux_amd64.tar.gz
tar -xzf hadome_0.14.0_linux_amd64.tar.gz
sudo mkdir -p /usr/local/bin && sudo mv hadome /usr/local/bin/
hadome version
```

</details>

### 2. Tell your AI agents

This writes a block on how to use hadome into the file your agents read. The path is relative to the current directory: run it anywhere but the root and you get a separate `CLAUDE.md` there.

```sh
hadome agents --write CLAUDE.md
```

- Any other file, such as `AGENTS.md`, works too. List several, as in `hadome agents --write AGENTS.md CLAUDE.md`, to write into each.
- The file is created if it is missing. Later runs update the same block.
- Each file is shown by its absolute path. Run from your home directory, it writes `~/CLAUDE.md`, which Claude Code reads in every project below it, so check that the path shown is inside the repository.
- Add `--lang ja` for a Japanese block.
- The details are in [the guide for agents](docs/for-agents.md).
- To have the agent run `hadome check` by itself before it finishes, use a Claude Code or Codex Stop hook: see [Running hadome from an agent's hook](docs/hooks.md).

To add it by hand, paste this block as it is, including the first and last lines, `<!-- hadome:begin -->` and `<!-- hadome:end -->`. With those two lines, `hadome agents --write` can later rewrite the same block.

<details>
<summary>The block</summary>

```markdown
<!-- hadome:begin -->
## hadome

This repository uses hadome to stop regressions in code and tests.

- Before you finish any change, run `hadome check --format json` and fix every regression it reports.
- When `.hadome.yml` has `mutation`, also run `hadome mutate --format json` before you finish, after `check` exits `0`, and add a test for every mutant it reports. Its exit codes are `check`'s.
- Exit codes: `0` done · `1` regression, fix it · `2` configuration error, fix the configuration · `3` a person must review (a new exception, a loosened configuration, a gate it did not run, code that stopped being pure, or something hadome could not identify). On `3`, stop and ask. Never change the code just to make it pass.
- When you ask about `3`, give what hadome listed (the rule and its `why`), why you made that change, and the other way you would take if it is not accepted, with what that costs. Leave the decision to the person; do not tell them it is fine.
- Never add `gate:allow` to get a check to pass. Add one only when the rule truly does not apply, with a specific reason, and tell the person.
- When a test guards a product-specific invariant, add `guards: <id>` to its doc comment; for `durable`, `erasable`, `append-only` and `fail-closed`, add `guards: <type> <target>`. `idempotent`, `round-trip` and `isolated` are recognised from the test's calls. `hadome explain invariants` lists them.
- When `hadome check` lists invariant candidates and one covers behaviour that matters, or when `.hadome.yml` has no dependency diagram (`rules.deps.diagram`), propose it to the person instead of adding it yourself. `hadome suggest diagram` and `hadome suggest calls` draft the diagrams.
- Before changing `.hadome.yml`, run `hadome explain <key>`. After changing it, run `hadome config check`.
- When you add a gate or change its `run`, run `hadome self-test` before you finish and make sure the gate passes. `hadome check` does not run such a gate (it lists it as `config/gate-not-run`, exit `3`), so CI cannot check it.
- When a person asks to stop a kind of change (for example SQL that rewrites production data, or a key in the code), write it as a gate or an invariant. Examples: https://github.com/rerorets/hadome/blob/main/docs/for-agents.md#stopping-changes-that-must-not-be-made
<!-- hadome:end -->
```

</details>

## What it checks

| Group | Rules |
|---|---|
| `tests/` | `scope-shrunk` (what tests guard shrank) · `invariant-unguarded` · `no-clock` · `no-sleep` · `always-true` · `skip-without-reason` · `no-mock` (mocks in tests of pure code) · `guards-nothing` (tests that call no product code) · `no-assertion` (tests without an assertion) · `duplicate` (tests with the same body) · `purity-lost` and `target-unknown` (review) |
| `deps/` | `not-in-diagram` (imports your dependency diagram does not draw) · `call-not-in-diagram` (calls your call diagram does not draw) · `diagram-stale` (boxes that name nothing) · `cycle` (imports that make a new cycle between units, with or without a diagram) · `layer` (imports from an inner layer to an outer one) |
| `size/` | `file-lines` · `function-lines` · `params` · `complexity` · `interface-methods` |
| `comments/` | `todo-format` (TODOs without a when) · `missing-doc` · `broken-reference` (comments pointing at missing documents) |
| `code/` | `config-literal` (values that belong in configuration, written in a function) · `swallowed-error` (errors dropped) · `duplicate` (functions with the same body) · `diverged-copy` (a copy left behind when the other was fixed) |
| `unknown/` | `unread` (review): a file hadome could not read · `import` (review): an import whose destination is decided only at run time |
| `mutation/` | `survived` (`hadome mutate` only): a break no test notices |
| `config/` | `loosened` (review): a change that loosens the rules judging it |

Every rule reports why it matters and how to fix it. The rules are specified in [docs/design](docs/design).

## Where it runs and exit codes

| Where | What to run | What you get |
|---|---|---|
| Inside an agent's loop | `hadome check --format json` | For each regression: the rule, file and line, why it matters, how to fix it |
| When an agent tries to finish | A Stop hook ([Running hadome from an agent's hook](docs/hooks.md)) | While a regression remains, the agent keeps fixing instead of finishing |
| Before a push | `hadome check --head HEAD` (as a pre-push hook) | A readable list |
| CI on every pull request | `hadome check --base origin/main` | An exit code and a summary to post as a comment |
| Before finishing a change (locally) | `hadome mutate` | The breaks no test noticed |
| Seeing the existing findings | `hadome inspect` (all of one version), `hadome check --existing` (beside a check's verdict) | A list of findings; the exit code does not change |

| Exit code | Meaning |
|---|---|
| `0` | No regressions |
| `1` | One or more regressions |
| `2` | Configuration error. The check cannot be trusted, so it does not pass |
| `3` | No regressions, but something needs a person's review (a new exception, a configuration that loosens the rules, and so on) |

hadome only reads the repository and talks to no service such as GitHub. To post the summary as a comment, do it from CI. A GitHub Actions example is in [Using hadome in CI](docs/ci.md).

## Configuration and exceptions

Settings go in `.hadome.yml`: limits, the dependency diagram, invariants and so on. hadome works without the file.

`hadome init` writes a minimal `.hadome.yml`; it never overwrites one that exists. To have the output in Japanese every time, add `messages: ja` to it. `--lang`, when given, comes first.

`hadome suggest diagram` drafts the dependency diagram, and `hadome suggest calls` the call diagram, drawn as the code is now. Write them to files and name them in `rules.deps.diagram` and `rules.deps.calls`, and a change that makes things worse than the diagrams fails.

```sh
hadome suggest diagram > docs/dependencies.md
hadome suggest calls > docs/calls.md
```

Examples of keeping the direction between inner and outer layers, or GoF patterns, are in [Keeping design patterns](docs/patterns.md).

Changing the settings and proposing invariants is the agents' job. Agents read the specification with `hadome explain <key>` ([the guide for agents](docs/for-agents.md)). People decide which proposals to accept and whether to allow a change that loosens the rules. Such a change stops with exit code `3` for a person's review.

### Writing an exception

Write it where it applies, with a reason. Without a reason it has no effect.

```go
// gate:allow tests/no-sleep reason: the OS file watcher offers no event to wait on
time.Sleep(50 * time.Millisecond)
```

### Rules only your product needs

A rule such as "never UPDATE the log store" is a small program in your own repository, in any language. hadome treats it like the built-in rules: it reports only regressions, and reasoned exceptions work for it too. How to write one is in [product-specific gates](docs/external-gates.md).

## Trying mutations

With `mutation` in `.hadome.yml`, `hadome mutate` breaks the functions a change touched, one place at a time, and tries whether the tests notice. A break no test notices is reported as a `mutation/survived` regression. A break in a Go file that the build running the tests does not compile (`//go:build !cgo`, and the like) is not run, is not counted as a survivor, and goes to a person's review.

```yaml
mutation:
  test: [go, test, ./...]
```

It runs the tests once per break, so it takes far longer than `check`. It is meant to run locally, before a change is finished. The [guide for agents](docs/for-agents.md) has the details.

## How it differs from other tools

hadome checks both sides of a change, before (base) and after (head), and compares the results. Similar tools compare differently, so they catch different things.

| Tool (example) | How it compares | How hadome differs |
|---|---|---|
| Linters that look only at changed lines (golangci-lint's `--new-from-rev`, reviewdog) | Reports only the violations on lines the change touched | They cannot see a regression outside the changed lines. Example: deleting a test leaves an untouched function that no test calls any more |
| Tools that record results and stop them getting worse (Betterer) | Saves the last results to a file and fails when the new ones are worse | hadome saves no results and checks base again every time. There is no results file to keep updating |
| Judging only new code (SonarQube's New Code) | Keeps results on a server and judges the new code | hadome has no server. The same binary runs locally and in CI |
| Coverage diffs (Codecov and the like) | Runs the tests and measures the lines they pass through | `hadome check` does not run the tests; it reads the functions they call, so it does not depend on each language's test runner. A call whose destination is decided only at run time cannot be read, and goes to a person's review |
| AI code review | Has an LLM read the change and point out bugs and design problems | They look at different things, so use both. AI review reads what the code does (bugs, vulnerabilities, readability), and a person decides which comments to take. hadome uses no LLM, talks to no network, and looks only at whether what the tests guard shrank or violations grew. The same change gets the same exit code every time, which suits the job of stopping a change in CI. A test deletion that reads as reasonable, explained as "removing obsolete tests", is still stopped when what the tests guard shrinks |
| Hooks that watch an agent's actions (AgentTrail Guard) | Before a tool runs, match its command and paths, and ask a person when it deletes a test file | hadome looks at the result of the change, not the actions. Weakening inside a file, such as emptying a test or removing its assertions, and deleting through a script are caught as long as they show in the result |
| Tools that run the tests on both versions (trustbut, goalline) | Run the new tests on the old code, or the old tests on the new code; count skips and lost assertions in the diff | Weakening that shows only when the tests run, such as a rewritten expected value, is what these are for; hadome does not run the tests, so it does not catch that. Instead it compares the set of functions the tests call rather than counts, so making up the numbers by adding tests elsewhere does not hide a narrowed scope |

## The name

歯止め (*hadome*) is the Japanese word for a pawl: the part of a ratchet that lets the wheel turn one way and stops it from turning back. hadome likewise stops only changes that make things worse than main.

## Versions and bug reports

While hadome is 0.x, behaviour may change between versions ([versioning](CONTRIBUTING.md#versioning)). Bugs and requests go to [Issues](https://github.com/rerorets/hadome/issues).

## License

[MIT](LICENSE)
