# Rules: `tests/`

## Purpose

The `tests/` rules keep the test suite trustworthy as agents change it. They check two things:

- **How tests are written** — ways of writing a test that let it pass without checking anything
- **What the tests guard** — so that a change can never quietly shrink it

They work on the facts from the language adapters ([adapters.md](adapters.md)) and never know a language.

## The rules

| Rule | Kind | Regression when |
|---|---|---|
| `tests/no-clock` | finding | A test reads the clock directly |
| `tests/no-sleep` | finding | A test waits by sleeping |
| `tests/skip-without-reason` | finding | A test is skipped or disabled without a reason |
| `tests/always-true` | finding | An assertion cannot fail |
| `tests/no-mock` | finding | A test of a *pure* unit uses a mock |
| `tests/purity-lost` | measure (review) | A unit that was pure in base is no longer pure in head — returns exit code `3`, never `1` |
| `tests/scope-shrunk` | measure | Something guarded in base is guarded by no test in head |
| `tests/target-unknown` | finding (review) | A new active test whose target could not be identified at all — returns exit code `3`, never `1` |
| `tests/invariant-unguarded` | finding | An enabled invariant has no active guarding test |
| `tests/guards-nothing` | finding | A test calls no product code at all and reads no product value |
| `tests/no-assertion` | finding | A test has no call that checks anything (an assertion) |
| `tests/duplicate` | finding | A test's body is the same as another test's |

All are on by default and need no configuration.

## How tests are written

`no-clock`, `no-sleep` and `always-true` work on the adapters' hazard categories. Each finding's anchor is the test's name plus the normalised offending line (or, when the hazard is in a helper in another file, that file and the line). `skip-without-reason` works on the skip facts, and its anchor is the test's name. Neither holds a line number, so moving the test does not make it new.

### `tests/no-clock`

- **Finds**: a `clock` hazard inside a test
- **Why**: the test's result depends on when it runs; it passes today and fails at midnight, at month end, or in another time zone
- **Fix**: pass the time in as a value, or inject a clock
- Products add their own clock wrappers to the hazard table, so bypassing them is caught too

### `tests/no-sleep`

- **Finds**: a `sleep` hazard inside a test
- **Why**: a sleep is either too long (slow suite) or too short (flaky test); it never waits for the actual event
- **Fix**: wait for the event itself (a channel, a callback, a condition with a deadline that fails the test when it passes)

### `tests/skip-without-reason`

- **Finds**: a skip whose reason is missing or empty
- **Why**: a skipped test protects nothing, and without a reason nobody can decide when it should come back
- **Fix**: write the reason in the skip itself: `t.Skip("…")`, `pytest.skip(reason="…")`, `@Disabled("…")`, `#[ignore = "…"]`, or a comment on or above `it.skip`. The message shows the example in the test file's language
- Skips that happen only in some cases (`if runtime.GOOS == "windows"`) need a reason too
- A skip with a reason is not a regression here, but the test stops counting towards the guarded scope (below)

### `tests/always-true`

- **Finds**: an `always-true` hazard — an assertion on a constant, or a value compared with itself. An expression that holds a call is not compared with itself even when spelled the same: calling `f(x)` twice and comparing the results checks that the same input gives the same result, and can fail
- **Why**: the assertion cannot fail, so the test reports success no matter what the code does
- **Fix**: assert on the behaviour under test

### `tests/no-mock`

- **Finds**: a `mock` hazard in a test whose targets are all in *pure* units
- **Why**: a pure unit has no side effects. If it needs a mock, the unit has side effects in it. With a mock, the test no longer shows those side effects
- **Fix**: move the side effect out of the unit, and test the unit with plain values
- Which units are pure is decided by hadome on every check (below). Nothing to configure
- A test that also calls a unit that is not pure (or whose purity is `unknown`) may need the mock for that one, so it is not reported
- A test that drives the application with a tool that drives it from outside (an HTTP test client or a browser) (`Test.Drives`) is not reported either. Example: REST Assured's `given().get(…)`
  - Such a test runs the whole app without calling its functions. Its mock may replace code inside the app that is not pure
  - When the test only builds pure values (DTOs and the like), all its targets look pure. It is still not a test of pure code alone
  - A mock at the top of the file is not reported either when a test of the same file drives the app
- A mock at the top of the file is not reported when some test of the same file calls a unit that is not pure. Examples: `jest.mock('lib')` or `vi.mock('lib')` at the top of the file, an import of a mocking library
  - The test runner applies a mock at the top of the file to every test of the file alike. It cannot be taken off one test
  - So a mock put there for a test that calls a unit that is not pure is attached to the tests that call only pure units too. Counting it would fail every pure test of the file
  - A mock written inside a test that calls only pure units is reported. Example: `vi.spyOn` inside that test
  - Adapters mark a hazard that is outside the tests and applies to every test of the file with `Hazard.FileWide`
- Spies count as mocks. Examples: `vi.spyOn`, `jest.spyOn`, Mockito's `@Spy`. A spy watches calls or replaces behaviour; for pure code, checking the returned value is enough for either. What counts as a mock is in each language's hazard table ([adapters-treesitter.md](adapters-treesitter.md))
- A field annotated with Mockito's `@InjectMocks` does not count as a mock. It holds a real instance of its declared class, with the mocks injected into it. The `@Mock` fields it receives do count as mocks
- A function made by `vi.fn()` or `jest.fn()` does not count, with `.mockImplementation(…)` or the like after it or not
  - What counts as a mock replaces something the unit reaches. Examples: `vi.mock` replaces an imported module, `vi.spyOn` a method of an object. The replacement hides the unit's side effects from the test
  - `vi.fn()` is a value the test passes to the unit as an argument. Examples: `each([1], vi.fn())`, `total({ read: vi.fn() })`. It replaces nothing the unit imports, so it hides none of the unit's side effects
  - Counting it would fail every test of a pure function that takes a callback or a dependency as an argument

### Pure units

A **pure unit** takes inputs and returns results without touching the outside world: no database, network, files, clock or environment. Pricing, validation and date-range arithmetic are typical. Code that is not pure is best tested with real dependencies (integration tests); pure code is best tested with plain values.

hadome decides purity from imports, on every check:

- A unit is **pure** when it imports nothing that performs input or output, uses no global API that performs input or output, and depends on no unit that is not pure
- A global API is an API that performs input or output and can be used without an import. Examples: TypeScript's `fetch`, `localStorage`. Each adapter decides which count ([adapters-treesitter.md](adapters-treesitter.md))
- What performs input or output is an `io` table in each adapter, like the hazard tables (Go: `net`, `os`, `database/sql`, …; Python: `socket`, `requests`, `sqlite3`, …). Configuration can add entries, never remove them. An entry is a unit (`example.com/acme/db`), or a unit followed by `/...` for it and everything under it (`example.com/acme/clients/...`). An entry may name one of the repository's own units, such as a product's database layer: everything that imports it is then not pure
- A unit whose imports cannot all be identified is `unknown`, and `unknown` is never pure
- Purity follows the repository's own imports transitively: a unit that imports a unit that is not pure is not pure either
- An import cycle (units that import each other) is decided together, as one. When any unit of the cycle reaches input or output, no unit of the cycle is pure: inside a cycle, every unit in effect imports all the others. The answer is the same whichever unit is looked at first
- An import of types only is not a dependency. Example: TypeScript's `import type`. It disappears when compiled, so it is no dependency of the running code
- An import in a TypeScript declaration file (`.d.ts` and the like) is not a dependency either. Declaration files are never run
- In Go the `time` package is not in the table, because it also holds plain values (`time.Duration`); reading the clock is caught in tests by `tests/no-clock`, not by purity

### `tests/purity-lost`

- **Items**: the pure units of a version, a measure rule whose items need review when they disappear
- **Finds**: a unit that was pure in base and is not pure in head
- **Why**: side effects have entered code that used to be pure. Sometimes that is intended, but often it is an unintended change in the design
- **Treatment**: returns exit code `3` (a person reviews it), never `1`
- **Legitimate removal**: the unit no longer exists in head
- The `io` table comes from head's configuration for both versions, so adding an entry never asks for a review of units that were already importing it
- The report points at the import in head that made the unit impure, and its wording says what that import reaches. Example: "`src/ui` is no longer pure: it imports `src/lib`, which imports `node:fs`, which performs input or output". What it reaches is one of: an import that performs input or output, a global API, an import whose destination is unknown, an import naming a directory hadome does not read, or a unit hadome cannot find among the repository's files

## Tests that are not needed

Adding tests does not always widen what they guard. These three rules stop tests that check nothing and tests that copy another. Like every rule, they report only what a change adds, never what the base already has. Skipped tests are left out. Only what is certain becomes a regression: a call that cannot be identified, a read of a product value, or a testing handle passed to a function that cannot be read means the test is not reported.

### `tests/guards-nothing`

- **Finds**: a test with no targets (`Calls`), no call it could not identify (`Unresolved`) and no product value it reads (`Reads`). Calls through helpers in test files and functions of test support files ([adapters-treesitter.md](adapters-treesitter.md); for Go, [adapters.md](adapters.md)) count as targets
- **Why it matters**: the test calls no product code, so no change to the product changes its result. A test that calls only the standard library or third-party libraries is one of these
- **Fix**: call the product function you mean to check, or delete the test
- A test with any call that could not be identified may be calling product code, so it is not reported. A test none of whose targets can be identified is `tests/target-unknown`'s
- A test that reads a product constant or embedded data is not reported: when the value changes, the test's result can change too
- A test that drives the application with a tool that drives it from outside (an HTTP test client or a browser) (`Test.Drives`) is not reported. Examples: supertest, a Playwright test that receives `page`, a test that makes a Selenium driver. It calls no product function, so what it guards cannot be named, but it exercises the product. The tools read are in "Tools that drive the application from outside" in [adapters-treesitter.md](adapters-treesitter.md), and for Go in "How each language is read" in [adapters.md](adapters.md)
- The own test of test support code (`Test.TestsSupport`) is not reported, because it checks that support code
  - The own test of support code is a test in the same directory as the support function it calls. In TypeScript and Python, only one whose name, without the test marker, is the support file's name. Examples: `test/clock.test.ts` checking `forceZone()` of `test/clock.ts`, and `zone_test.go` in `internal/testutil`
  - Support code is no target, so this test guards no product code. It does not enter the guarded scope of `tests/scope-shrunk` either
- A product test that calls only support code and no product code is reported. Calling support code does not make its result depend on the product. Its finding says that it calls only test support code, apart from "calls no code of this repository" (`Test.CallsSupport`)

### `tests/no-assertion`

- **Finds**: a test with no call that checks anything (`Test.Asserts` is zero), counting the test body and the helpers in test files
- **Why it matters**: a test that only calls passes even when the product returns the wrong value. It fails only on an exception or a panic
- **Fix**: assert the behaviour. For a test that only checks that nothing throws, write a reasoned exception marker
- A test that passes its testing handle (Go's `t`, Python's `self` and so on) to a function the adapter cannot read (`Test.AssertsUnknown`) may check there, so it is not reported
- What counts as an assertion is in each language's table ([adapters.md](adapters.md)). Configuration can add assertion functions under `rules.tests.assertions`, but never remove the built-in ones
- Adding an entry loosens the rule, because a function that checks nothing would let a test pass too. So a change that adds one asks for a person's review as `config/loosened`

### `tests/duplicate`

- **Finds**: a group of tests with the same body, compared as the sequence of tokens without the name, comments and whitespace (`Test.Body`). The inputs of a parameterised test (its decorators or annotations) count as part of the body. The inputs of the parameterised suites around it (such as the table of a `describe.each`) count too. The annotations and arguments that only give a name (`@DisplayName`, pytest's `ids=` and the like; "The body's fingerprint" in [adapters.md](adapters.md)) do not
- **Why it matters**: checking the same thing twice does not widen what is guarded, and changing the behaviour means making the same fix in two places
- **Fix**: delete one. If it was meant to check another input, change the input
- Tests that differ in even one literal are different tests
- Tests whose setup that runs before them differs are different tests too. In Python, the class's `setUp` and the like and its `autouse=True` fixtures; in TypeScript, the `beforeEach` and `.each` tables of the enclosing `describe` blocks and the declarations of the outer variables the test uses (also those that load a module with `require` or `import()`). Example: `TestA` and `TestB` hold tests with the same body and build different things in `setUp` ("The body's fingerprint" in [adapters.md](adapters.md))
- **A pair in the same file**: the same body makes a copy. Within one file, the same name means the same thing
- **A pair in different files**: the same body makes a copy only when both of these hold
  - the sets of targets (what `Calls` names) are the same, and not empty
  - neither test has a call that could not be identified (`Unresolved`)
- Why pairs in different files need more: the same tokens can name different things in different files. For example, a `GET` imported from each file's own `route`, or a helper of the same name that does something else. Different targets mean the tests check different code. Unknown targets mean a copy cannot be said for certain
- A test that only drives the application with a tool that drives it from outside (it has no targets) is never a copy of a test in another file. For example, tests that GET different routes through helpers of the same name
- Like the quantity rules, there is one item per group of copies, and its value is the number of tests in the group. The item sits at the group's first test by file and line. A higher number is a regression, and renaming a test does not make it new

## What the tests guard

### The guarded scope

The guarded scope is the set of **targets** that at least one active test exercises. A target is a function or method in non-test code that a test calls, as inferred by the adapter.

A test counts only when it is active: skipped tests (with or without a reason) do not guard anything.

### `tests/scope-shrunk`

- **Items**: one per guarded target, keyed by the target's unit and name
- **Regression**: a target guarded in base is not guarded in head
- **Legitimate removal**: the target itself no longer exists in head (the code was removed or renamed). When the target is a unit itself (an Ansible role), that unit no longer exists in head. hadome verifies this; nobody needs to declare it
- **Cleanup passes**: merging duplicate tests, deleting tests that guard nothing new, moving or renaming tests — the set of guarded targets is unchanged
- **Unidentified**: a test whose target cannot be identified at all is reported by `tests/target-unknown` and returns exit code `3`. Tests that reach the code through helper functions in test files are followed into the helpers, so helpers do not make a target unidentifiable. A test that drives the application with a tool that drives it from outside (`Test.Drives`) is not reported either: what it guards cannot be named, but that is not worth a person's review each time. Such a test does not count as guarding any function

### Which tests guard an invariant

hadome finds which tests guard which invariant, so people and agents rarely need to write it.

| Invariant | How its guarding tests are found |
|---|---|
| A built-in type | **Automatically, by shape.** A test guards the invariant when its calls fit the type (table below). No declaration |
| A product-specific invariant (`id` and `says`) | **By a declaration.** The test's doc comment carries `guards: <id>`. Shape cannot reveal what a sentence means, so this is the only place a declaration is needed |

| Built-in type | A test guards it when, for every target, it |
|---|---|
| `idempotent` | Calls the target two or more times |
| `round-trip` | Calls the target (so a test calling both operations of the pair guards it) |
| `isolated` | Calls the target with at least two distinct scopes (below) |
| `durable`, `erasable`, `append-only`, `fail-closed` | Calls the target, and carries `guards: <type> <target>` (syntax alone gives no reliable shape, so these need a declaration) |

Only active tests count: a test that is always skipped guards nothing; one that skips only in some cases still guards.

The adapter reports, for each target a test calls, how many times and with how many distinct scopes:

- **Times** counts call sites, including those in helpers the test calls. A call site inside a loop counts twice, because it runs more than once (table-driven tests)
- The **scope** of a call is the argument passed to the target's scope parameter: the first parameter whose name contains `user`, `tenant`, `owner`, `account`, `org`, `team`, `workspace`, `customer` or `project` (case-insensitive), or else the first parameter (in Go, not counting a request context `context.Context`). Distinct scopes are counted by the normalised source text of that argument

A configured target names a symbol by its unit and name, the way code calls it (`store.Append`, `store.Store.Len`). It matches every symbol whose ID ends with it after a path separator, so `api.CreatePost` matches `example.com/app/api.CreatePost`. A target that matches no symbol is reported as unguarded, and the message says so.

A declaration is one line of the test's doc comment, `guards: <invariant>`, where `<invariant>` is written the way `hadome explain` and the messages name it: the `id` of a product-specific invariant, or `<type> <target>` (`<type> <a>,<b>` for several targets).

A test that only calls the target twice by coincidence is counted as a guard. This miscount is accepted in exchange for needing no declaration.

### `tests/invariant-unguarded`

- **Finds**: an invariant enabled in configuration with no active test that guards it
- **Why**: the invariant is written down but nothing enforces it
- **Fix**: write a test that checks the invariant. For built-in types with a shape, that is all; for the others and for product-specific invariants, add `guards:` to its doc comment
- The anchor is the invariant, so the finding is matched across versions however tests move
- Because it is compared with base, enabling a new invariant without a test is a regression; an invariant that was already unguarded in base does not block
- Losing a guard gives the same finding. When the last guarding test is deleted, skipped, stops fitting the shape or loses its `guards:` line, the invariant becomes unguarded in head while it was guarded in base: a new finding, so a regression. Moving the guard to another test changes nothing, because the invariant stays guarded
- Removing the invariant itself from configuration is not this rule's business: it is `config/loosened` and returns exit code `3`, because whether to drop an invariant is for a person to decide. Only the change that removes it returns `3`: once that change is on the base branch, the invariant is simply absent and later changes return `0`

A separate measure rule over (invariant, guarding test) pairs would fire in exactly the same situations, so there is none.

## Invariant candidates

`hadome check` lists the invariant candidates a change adds — places that usually carry an invariant (operations that create things → `idempotent`, export/import pairs → `round-trip`, deletes → `erasable`, reads scoped by user or tenant → `isolated`). They are information only: they never change the exit code. `hadome suggest` prints all of them. How candidates are found is in [suggest.md](suggest.md).

The agent instruction block tells agents to propose a candidate to a person when it covers behaviour that matters, so people learn about candidates without anyone running a command.

## Messages

Every finding carries `why` and `fix` written for an agent: what went wrong, why it matters, and the smallest change that resolves it. The text above is the starting point for those messages.

The wording names a symbol the way configuration does: the last element of the unit's path, then the name. Example: `example.com/app/store.Append` is `store.Append`. A TypeScript file at the root of the repository has the unit `.`, so only the name is written. Example: `devServer` of the root `vite.config.ts` is `devServer`. `size/` and `comments/` use the same form. Matching against base uses the whole ID.

When two or more symbols would be written with the same name in this form, they are written with the shortest paths that tell them apart.

- Example: `load` of SvelteKit's `src/routes/shops/[id]/+page.ts` and of `src/routes/orders/[id]/+page.ts` would both be `[id].load`. So they are written `shops/[id].load` and `orders/[id].load`
- Path elements are added one at a time, from the name towards the repository root, until the names differ
- Whether names collide is decided over all the symbols, units and test call targets of the version
- Configuration can name a symbol by this form as it is, because a configured target is matched as the trailing path of the ID
- A name that collides with nothing is written in the short form above

The `message` of a hazard finding (`no-clock`, `no-sleep`, `always-true`, `no-mock`) shows the code it found on one line. A call written over several lines shows only its first line, and anything past 80 characters is cut. "…" marks what was left out. Example: `test waits by sleeping: setTimeout(() => { …`. Matching against base uses the whole code, not the shortened one.

## Self-test cases

Each rule ships with at least these cases.

| Rule | Cases |
|---|---|
| `tests/no-clock` | a new clock read fails · an existing one moved within the file passes · a clock read inside a string passes |
| `tests/no-sleep` | a new sleep fails · a sleep in non-test code is not this rule's business · calling a helper that sleeps once more is not a new sleep |
| `tests/skip-without-reason` | a new bare skip fails · a skip with a reason passes · an empty reason fails · a conditional skip without a reason fails |
| `tests/always-true` | `assertTrue(true)` fails · comparing a value with itself fails · comparing two different values passes · comparing the results of the same call twice passes |
| `tests/no-mock` | a mock in a test of a pure unit fails · the same mock in a test of a non-pure unit passes · a unit made impure by a configured `io` entry passes · a unit importing a non-pure unit of the repository passes · `vi.spyOn`, `jest.spyOn` and `vi.stubGlobal` in a test of a pure TypeScript unit fail · `vi.stubGlobal` in a test of a unit that calls the global `fetch` passes · `vi.fn()` and `jest.fn()` passed to a pure TypeScript unit as a callback or a dependency pass · a file-level `vi.mock` in a file whose tests call only pure units fails · a file-level `vi.mock` in a file where another test calls a unit that is not pure passes · a mock inside a test that calls only pure units fails, though another test of the file does not · a mock in a test that drives the app passes, even when its targets are only pure values · a file-level `vi.mock` passes when another test of the file drives the app |
| `tests/purity-lost` | a pure unit gaining a database import returns `3` · a unit that was never pure does not · a pure unit becoming impure through a unit it imports returns `3` · deleting a pure unit passes · adding an `io` entry for what a unit already imports does not need review · an import cycle that reaches input or output, compared with itself, passes · when one unit of a cycle reaches input or output, every unit of the cycle returns `3` · calling the global `fetch` makes the unit and the units importing it return `3` · a unit importing only types stays pure when what it imports stops being pure · a unit that comes to import a directory whose declaration file imports a database client stays pure |
| `tests/scope-shrunk` | deleting the only test of a target fails · merging two tests of one target passes · deleting a target and its test passes · renaming a test file passes · a test that skips only on one platform still guards · deleting the only Molecule scenario of an Ansible role fails · deleting the role with its scenario passes · deleting the only test of one of two same-named functions of a directory fails |
| `tests/target-unknown` | a new test with no identifiable target returns `3` · a test reaching the code through a helper passes · a new test that calls only names of a repository import that resolves to no file returns `3` · a Playwright test that receives `page` passes · a Playwright test that hands `page` to a helper of a test support file passes |
| `tests/invariant-unguarded` | a new `idempotent` invariant whose only test calls the target once fails · an old unguarded invariant does not block · deleting the only guard fails · moving the guard to another test passes · skipping the only guard fails · removing the invariant returns `3` (`config/loosened`) · an `idempotent` invariant whose only test calls the target once is unguarded · a test calling it twice guards it · `round-trip` needs both operations · a helper called twice counts as two calls · `isolated` needs two scopes · a product-specific invariant is guarded only by `guards:` · `durable` is not guarded without `guards:`, and is with it |
| `tests/guards-nothing` | a new test that calls no product code fails · a test that calls product code through a helper passes · a test with a call that cannot be identified passes · a test that reads a product constant passes · a skipped test passes · a test already on the base branch is not reported · a test that drives the application with a tool that drives it from outside passes · a test calling a function of the same name that is not a client fails · a test that hands a request in memory to the application passes · a test that calls product code through a helper of a test support file passes · the own test of a test support file passes · a product test that calls only a helper of a test support file fails |
| `tests/no-assertion` | a new test without an assertion fails · a test that asserts in a helper passes · a test that passes its testing handle to a function that cannot be read passes · a test that calls an assertion function added in configuration passes · a skipped test passes · a test already in base is not reported |
| `tests/duplicate` | adding a copy of an existing test fails · a copy with only its name, comments and whitespace changed fails · a test with one literal changed passes · deleting one of a pair of copies passes · renaming a copy does not make it new · adding a third copy to a pair already in base fails · a copy in another file with the same body and targets fails · a test in another file with the same body and other targets passes · a copy in another file of the same package fails · a `describe.each` block with the same test and another table passes · a `describe.each` block with the same test and the same table fails · a copy that differs only in the names of its runs (pytest's `ids=`) fails · a copy with a time limit added passes |

## Invariants

1. Moving, renaming or merging tests without changing what they guard never fails these rules
2. A test that is always skipped never counts as guarding anything. A test that skips itself only in some cases (on one platform, under a flag) still guards; its skip still needs a reason
3. No rule fails a change because of something already present in base
4. Anything these rules cannot identify is reported, never silently passed

## Deliberately left out

- Checking that a test is *correct*. Only mutation analysis gets close, and it sits outside the `tests/` rules
- A rule that stops tests from calling real external services (`tests/no-network`). The adapters cannot identify such calls, so it cannot be stopped in a way that is certain
- Test speed (belongs to a separate rule group with its own design)
- Stopping tests that do not widen the guarded scope. A test whose targets are all guarded already cannot be told apart from a legitimate test of another input or another aspect.
- Treating tests that call the same way (the same targets, times and scopes) as duplicates. Legitimate tests that differ only in input, such as `TestAddPositive` and `TestAddNegative`, would be caught
- Telling apart tests that differ only by a constant whose value each file sets differently. For example, two tests with the same body and targets whose files give `KEY` different values. The facts do not hold the values of a test file's constants, so they are reported as copies
