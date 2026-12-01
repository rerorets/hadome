# hadome for agents

Exact procedures for agents working in a repository that uses hadome. Each one ends with the command that proves it worked. The short version belongs in the file your instructions come from; `hadome agents` prints it.

## Before finishing any change

```sh
hadome check --format json
```

| Exit code | Meaning | What you do |
|---|---|---|
| `0` | Nothing got worse | Finish |
| `1` | A regression | Fix each entry of `regressions`, then run the check again |
| `2` | The configuration is invalid, or the check could not run | Fix what standard error names (file, line, key, what is allowed, an example), then run the check again |
| `3` | A person must review something: an entry of `reviews`, or of `new_exceptions` | Stop. Tell the person what is listed and why. Do not change code to make it go away |

Each regression carries `rule`, `file`, `line`, `message`, `why` and `fix`. `fix` is the smallest change that resolves it. When `.hadome.yml` has `messages: ja`, or `--lang ja` is given, the values of `message`, `why` and `fix` are in Japanese; the keys, `rule` and the exit code stay the same. To learn about the rule itself, run `hadome explain <rule>` (for example `hadome explain tests/no-sleep`). `candidates` lists invariant candidates the change adds; they never change the exit code (see "Invariant candidates" below). With a call diagram (`rules.deps.calls`), `unfollowed` lists the units where calls on values of unknown type grew; it never changes the exit code either, and a type annotation makes those calls followable. In a change that adds `.hadome.yml` for the first time, `introduced` lists the settings that differ from the built-in ones. Such a change introduces hadome, so loosening a setting there does not return `3`; this list does not change the exit code either. Include it in what you report to the person.

Only regressions fail. A finding that was already on the base branch is counted in `untouched` and never blocks; you do not need to fix it, and fixing it is a separate change. To see what they are, run `hadome check --existing`: they are listed in `existing`, and the exit code does not change. `hadome inspect` lists every finding in one version.

Proved by: `hadome check` exits `0`.

## Trying mutations

Only when `.hadome.yml` has `mutation`. Run it once before finishing a change, after `hadome check` exits `0`.

```sh
hadome mutate --format json
```

| Exit code | Meaning | What to do |
|---|---|---|
| `0` | Every way of breaking the code the change touched failed a test | Finish |
| `1` | Some way of breaking it goes unnoticed by the tests | Add tests as each entry's `fix` in `regressions` says, and run it again |
| `2` | The tests failed with nothing broken, or the configuration is invalid | Fix the tests first. Do not remove the `mutation` setting |
| `3` | A person must review something (mutants beyond the limit went untried, and the like) | Stop. Tell the person what was listed |

- Do not change the code to make the tests pass. `1` says the tests are not enough
- Write `gate:allow mutation/survived reason: <reason>` only after confirming the replacement does not change behaviour (an equivalent mutant). The reason says why the result stays the same
- Do not remove or weaken the `mutation` setting for being slow. Such a change gives `3`

How to confirm: `hadome mutate` exits `0`.

## Asking a person to review

On `3`, a person judges what was listed. Give them what they need to judge, not the conclusion.

| Write | Example |
|---|---|
| What hadome listed: the rule, the file, the `why` | `config/loosened`: `rules.size.params` goes from 5 to 6 |
| Why you made that change | it reads better than grouping `judge`'s parameters into a type |
| The other way you would take if it is not accepted, and what it costs | group the two versions and their facts into one type; two places change, `judge` and its caller |

- Do not decide for the person, as in "this is fine" or "this was approved"
- Do not go on with the work that depends on it before they answer
- Write at least one other way you can actually take. If you see none, say so

Proved by: on the person's answer, you go on if it is accepted; if not, you make the other change you wrote and `hadome check` runs again.

## Writing an exception

Only when a rule truly does not apply to that line. Never to make a check pass.

```go
time.Sleep(d) // gate:allow tests/no-sleep reason: the OS file watcher offers no event to wait on
```

- The marker applies to its own line, or to the next line when it stands alone
- `reason:` must say why the rule does not apply here, specifically. A marker without a reason has no effect
- Every new marker makes the check return `3`, so a person sees it. Tell the person why you added it

Proved by: `hadome check` lists the marker under `new_exceptions` and no longer lists the finding.

## Adding an invariant

An invariant is a promise the product keeps. Add one only when a person asked for it, or after proposing it and getting a yes.

1. Read the type's meaning: `hadome explain invariants`, then `hadome explain <type>`
2. Add the entry to `.hadome.yml`:

   ```yaml
   invariants:
     - type: idempotent        # a built-in type and its target
       target: api.CreatePost
     - id: billing-1           # product-specific, only when no built-in type fits
       says: "Totals on the screen and in the API match"
   ```

   A target is the unit's last path element and the name, the way code calls it: `api.CreatePost`, `store.Store.Delete`.
3. Run `hadome config check`
4. Make sure a test guards it (next section). A new invariant with no guarding test is a regression

Proved by: `hadome config check` exits `0`, and `hadome check` reports no `tests/invariant-unguarded`.

## Making a test guard an invariant

| Type | What the test must do |
|---|---|
| `idempotent` | Call the target two or more times (a call in a loop counts as two) |
| `round-trip` | Call every target of the pair |
| `isolated` | Call the target with two different users or tenants: two different arguments for the parameter whose name says user, tenant, owner, account, org, team, workspace, customer or project |
| `durable`, `erasable`, `append-only`, `fail-closed` | Call the target, and say `guards: <type> <target>` in the test's doc comment |
| Product-specific (`id`) | Say `guards: <id>` in the test's doc comment |

```go
// guards: durable store.Save
func TestSavedRowsSurviveRestart(t *testing.T) {
```

In every language, write it in the comment right before the test (in Python, the docstring also works). The value after `guards:` is written exactly as the messages name the invariant: `<type> <target>`, `<type> <a>,<b>` for several targets, or the `id`. A skipped test guards nothing.

Calls made through helper functions in test files count. A test that has this shape does not necessarily check the invariant. Write a test that would fail if the invariant were broken.

Proved by: `hadome check` reports no `tests/invariant-unguarded` for it.

## Hitting a size limit

A `size/` regression means a file, function or interface of product code is over its limit, or one already over its limit in base got bigger. Split it along a line it already has: a function per step, a file per type, an interface per caller. Do not raise the limit in `.hadome.yml`: that returns `3`, because it loosens the rule for everyone.

Proved by: `hadome check` reports no `size/` regression.

## Comments

- A `TODO` says when or by whom, in the form `.hadome.yml` sets (`hadome explain rules.comments.todo`; by default `TODO(<when or who>): <what>`). `FIXME` and `XXX` are not accepted
- Every exported function, method and type of product code has a doc comment that starts with its name
- A Markdown file named in a comment must exist: write `docs/design/x.md` from the repository root, or `./x.md` from the commented file

Proved by: `hadome check` reports no `comments/` regression.

## Dependencies

When `.hadome.yml` names a diagram (`rules.deps.diagram`), an import between the repository's units must follow an arrow of it. On `deps/not-in-diagram`, change the code to depend on what the diagram allows, usually through an interface the importing unit declares. Do not draw a new arrow to make the check pass: that returns `3`, because it changes the design.

When it also names a call diagram (`rules.deps.calls`), a call between the repository's units must follow an arrow of that diagram. On `deps/call-not-in-diagram`, change the code to call through the layers the diagram allows. Do not mark a box `wiring` to make the check pass either: that returns `3` too.

With or without a diagram, an import that closes a new cycle between units fails `deps/cycle`. On it, decide which direction is right and remove the import going the other way. Do not add a pair to `rules.deps.cycles.allow` to make the check pass: that returns `3`.

When `.hadome.yml` lists layers (`rules.deps.layers`), an import from an inner layer to an outer one fails `deps/layer`. On it, let the inner layer declare an interface the outer layer implements. Do not rewrite the layers to make the check pass: that returns `3`.

When there is no diagram, draft them with `hadome suggest diagram` and `hadome suggest calls` and propose them to the person. A draft draws the imports and calls as they are, so configuring it fails none of today's code. How boxes are grouped (`--depth`) and which box gets `wiring` are for deciding with the person.

[Keeping design patterns](patterns.md) is a reference for writing down the design the repository already uses, as a diagram, layers or allowed pairs. It does not recommend rearranging code to fit a pattern.

- Read it when the person asks, or when the repository's documents (README, design documents, AGENTS.md) say it is built that way.
- Only when proposing the first diagram (`.hadome.yml` has neither `rules.deps.diagram` nor `rules.deps.layers`), ask lightly whether the code follows a design, or should. If the draft suggests a shape, say how it looks to you. If the answer is no, or undecided, recommend nothing further.
- When proposing to write a pattern down, count the arrows in the draft that go against it today. Violations already there do not fail, so that number is the line not to cross.
- Propose changing directories or imports to fit a pattern only when the person asks.

Proved by: `hadome check` reports no `deps/` regression.

## Invariant candidates

`hadome check` lists, under `candidates`, places the change adds that usually carry an invariant: things that create, delete, export and import, or read per user. When one covers behaviour that matters, propose it to the person. Do not add it yourself.

`hadome suggest` prints every candidate in the repository as configuration ready to paste.

## Teaching hadome about the product

Configuration can add entries to hadome's tables, never remove built-in ones. Removing an entry you added earlier returns `3`, because it loosens the rules. The functions that count as assertions (`rules.tests.assertions`) are the other way round: adding one returns `3`.

| To make hadome… | Add to `.hadome.yml` |
|---|---|
| treat the product's own clock wrapper like `time.Now` in tests | `rules.tests.hazards.clock: [example.com/acme/clock.Now]` |
| treat a helper as a sleep | `rules.tests.hazards.sleep: [example.com/acme/testutil.Wait]` |
| recognise a mocking library | `rules.tests.hazards.mock: [example.com/acme/fakes]` |
| treat a unit as performing input or output | `rules.tests.io: [example.com/acme/db]` (`/...` at the end includes everything under it) |

Read the key first: `hadome explain rules.tests.io`.

Proved by: `hadome config check` exits `0`.

## Adding a product-specific gate

A rule only this product has ("never write UPDATE in the log store") is a small command in the repository, in any language. The protocol is in [external-gates.md](external-gates.md).

1. Write the command. It reads one JSON request on standard input, looks only at the version whose root is its working directory, and prints findings (or items) as JSON. Each finding needs `file` and an `anchor` without a line number. It must answer `--self-test` by running its own cases
2. Declare it:

   ```yaml
   gates:
     - id: acme/log-append-only
       kind: finding
       run: [scripts/gates/log-append-only]   # from the repository root
       paths: ["internal/store/log/**"]       # optional
   ```

3. Run `hadome config check`, then `hadome self-test`

A gate that fails, prints anything but the protocol's JSON, or runs past its `timeout` stops the check with exit code `2`. Changing or removing a gate later returns `3`.

In the change that adds a gate, `hadome check` does not run it: it lists `config/gate-not-run` and ends with `3`, so that a command nobody has reviewed yet never runs on the strength of the change's own configuration. Ask the person to review it; once the change is on the base branch, later checks run the gate. Changing `run` works the same way.

Proved by: `hadome self-test` lists the gate's `id`, and `hadome check` lists that gate under `config/gate-not-run`.

## Stopping changes that must not be made

Which of a team's "changes that must not be made" hadome can stop, and how to write each. hadome stops only a change that makes things worse than the base. A rule like "a person looks at any change here" is therefore written as "the tests guarding this never shrink".

| To stop | Write | It stops with |
|---|---|---|
| SQL that rewrites production data (`UPDATE`, `DELETE`) | a gate (`kind: finding`) | `1` when one is added |
| A key, token or password in the code | a gate (`kind: finding`) | `1` when one is added |
| A new call to an external AI API | a gate (`kind: finding`) | `1` when one is added |
| A change that rewrites records already written | the built-in invariant `append-only` | `1` when no test guards it |
| An authentication or authorization change that lets broken credentials through | the built-in invariant `fail-closed` | `1` when no test guards it |
| A change that breaks a billing promise | a product-specific invariant | `1` when no test guards it |
| A change that loosens any of the above (removing a gate or an invariant, raising a limit) | nothing: it stops anyway | `3` |

```yaml
gates:
  - id: acme/no-data-rewrite
    kind: finding
    run: [scripts/gates/no-data-rewrite]
    paths: ["db/scripts/**"]
    options:
      forbidden: [UPDATE, DELETE]
  - id: acme/no-secrets
    kind: finding
    run: [scripts/gates/no-secrets]
  - id: acme/ai-calls
    kind: finding
    run: [scripts/gates/ai-calls]
    paths: ["src/**"]

invariants:
  - type: append-only
    target: audit.Append
  - type: fail-closed
    target: auth.Authorize
  - id: billing-1
    says: "An order is charged at most once"
```

```go
// guards: fail-closed auth.Authorize
func TestExpiredTokenIsRejected(t *testing.T) {
```

When writing the gates:

- **Return everything you see.** A gate looks at one version and returns every finding in it. hadome compares it with the base, so an `UPDATE` already there does not stop the check; only a new one does.
- **No line number in `anchor`.** Use the enclosing function's name or the statement with its spaces normalized, so the finding stays the same when lines move.
- **Never print the key.** A secrets gate puts no key value in `message` or `anchor`, because the output stays in CI logs. Use, for example, the kind of key and the variable's name as the `anchor`.
- **One gate per rule.** Then a `gate:allow <id> reason: …` exception also applies to one rule.

hadome cannot stop these:

| To stop | Why it cannot |
|---|---|
| A package listed in public vulnerability data (CVEs and the like) | Matching needs the network. Neither hadome nor a gate uses it |
| A rule that sends any change in a place to a person (schemas, infrastructure, environment variables) | hadome judges whether a change is worse than the base, not where it is. Use the hosting's required reviews by path |
| A new external endpoint | The dependency diagram (`rules.deps`) counts only imports between the repository's own units |
| An estimate of call counts or cost | Real counts and prices come from load at run time and price lists, not from the tree |

Proved by: `hadome config check` and `hadome self-test` end with `0`, and `hadome check` lists the added gates under `config/gate-not-run` and reports no `tests/invariant-unguarded`.

## Telling other agents

```sh
hadome agents --write AGENTS.md CLAUDE.md   # list the files to put it in; running it again updates the block in place
```

Proved by: running it twice leaves the file unchanged the second time.
