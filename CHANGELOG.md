# Changelog

The changes to hadome that its users can see, per version. How to write it and how the version goes up are in [docs/maintaining/releasing.md](docs/maintaining/releasing.md).

Each version's changes fall into four groups. They differ in what happens to a user's CI after upgrading.

| Group | What goes in | After upgrading |
|---|---|---|
| Finds more | New rules, checks that look at more, changes that send more to review (exit 3) | A user's CI may turn red or stop for review |
| Fewer false findings and misses | Findings that were wrong and no longer appear, tests that were not read and now are | Fewer findings |
| Configuration | New or changed `.hadome.yml` keys | Add the setting to use it |
| Other | Output, documents, distribution | Check results do not change |

Changes up to 0.4.0 are in the GitHub releases.

https://github.com/rerorets/hadome/releases

## 0.14.0 - 2026-12-02

### Finds more

- The calls of product code's functions (`Symbol.Calls`) include calls of inherited methods (see "Fewer false findings and misses" below). A call that the call diagram lacks may now be reported as `deps/call-not-in-diagram`.
- In Go, a call of a method promoted from an embedded interface counts as a call whose target is unknown. Before, it counted as a call of a method of the outer type that does not exist. When such calls add up, the test goes to review (exit 3) as `tests/target-unknown`.

### Fewer false findings and misses

- A call of an inherited method counts as a call of the method of the type that declares it. Before, it counted as a call of a method of the called value's type that does not exist, so `tests/invariant-unguarded` was reported even when a test guarded that method.
  - Go: methods promoted from an embedded type (`b.Append()` on a value of a type embedding `*store.Store` is `store.Store.Append`)
  - TypeScript, Java and Kotlin: methods of a superclass, and Java interfaces' `default` methods
  - Python: methods of a base class, looked up in Python's order (C3)
  - Rust: traits' default methods, and the methods of `Deref`'s `Target`
  - When a class outside the repository comes first among what a type inherits from, nothing changes: that class may have a method of the same name too
- In Python, Java and Kotlin product code, an inherited method called as `self.x()`, `this.x()` or `x()` inside a class is among the calling function's calls (`Symbol.Calls`). Before, it was not.

## 0.13.2 - 2026-12-01

### Other

- Without `--base`, base is where the change branched off the default branch (`git merge-base`), not that branch's tip. The default branch is the first of `origin/HEAD`, `origin/main`, `origin/master`, `main` and `master`. Before, only `origin/main` and `main` were tried, so a repository whose default branch is `master` or `develop` was compared with `HEAD`, which checks only uncommitted changes; and after a fetch, what others merged into the default branch counted as part of the change. When none is found, base is `HEAD`, and standard error says so.
- `check`, `mutate`, `inspect`, `self-test`, `config check`, `suggest` and `init` stop with exit code `2` below the root of a git repository and name the root. Before, they checked that folder alone, without the root's `.hadome.yml`, and exited `0`. Given `--dir`, `--base-dir` or `--head-dir`, or run outside git, they work as before.

## 0.13.1 - 2026-12-01

### Other

- New command `hadome inspect` lists every finding in one version, without comparing with base. It lists the working tree by default, a revision with `--rev REV` and a directory with `--dir DIR`. The exceptions are listed apart, with their reasons. Rules that find a change (`code/diverged-copy`, `tests/scope-shrunk`, `tests/purity-lost`) are not listed, and are named in the output. Gates run only when the working tree's `.hadome.yml` declares them with the same `id` and `run`. The exit code is `0` even when there are findings.
- `hadome check --existing` adds the existing findings to the usual output: `existing` in `json`, a section before the summary in `text`. The exit code does not change, and without the flag the output is as before.

## 0.13.0 - 2026-12-01

### Finds more

- In Go, `hadome mutate` could count a mutant that every test passes as caught by a timeout. The run before breaking hit Go's test cache, so the time limit came out too short. Such a mutant is now reported as `mutation/survived`.
- When a test runs a program of the repository's language in a child process (`execFileSync('node', [...])`, `subprocess.run([sys.executable, ...])`, `go run` and the like) and what it gives is not a literal, matches no file or matches several, the call counts as one whose target is unknown. When such calls increase, the change goes to review as `tests/target-unknown` (exit 3).
- A test that hadome can now tell calls no product code (such as one that only reads source files as strings) is reported as `tests/guards-nothing` instead of `tests/target-unknown`.

### Fewer false findings and misses

- Product code a test calls through something written outside its body counts as the test's call, by the same rules in every language. Before, it did not count, so `tests/guards-nothing` or `tests/target-unknown` appeared. These forms count:
  - Values at the top of the file: an alias of a product function (`make = Store.make`), a list of functions (`FNS = [append, remove]`), a value built by calling product code (`shared = create_store()`)
  - Calls in the rows of a parameterized table (`it.each`, `pytest.mark.parametrize`, Go table-driven tests, rstest `#[case]`, JUnit `@MethodSource`). Calling a parameter that holds functions counts as calling every row's function
  - Modules loaded later (`await import('./agg')` in `beforeAll`, `importlib`)
  - Programs of the repository run in a child process (`execFileSync('node', ['scripts/build.mjs'])`, `subprocess.run([sys.executable, 'x.py'])`, `go run ./cmd/x`, `java`, Cargo binaries). They count as a call of the program's entry point. A call listed in `rules.tests.hazards` (`execSync`, `subprocess.run` and the like) counts as the hazard too
  - Values bound by `with … as` and Kotlin's `use`, `let` and `also`, which keep the kind of what they came from
- A test that drives the application from outside (Playwright's `browser` and custom fixtures, `ASGITransport(app=…)`, `TestClient(app)`, REST Assured, playwright-go, chromedp) is not reported as `tests/guards-nothing`. It does not count as guarding any function.
- In TypeScript, a module loaded into an outer variable in a `describe` block (`const { add } = require('./calc')`) is part of the body fingerprint of the tests that use it. Tests that differ only in what they load are no longer reported as copies by `tests/duplicate`.
- Rust's `#[case(vec![append, remove])]` reads the last element too.

### Other

- With `{packages}`, `hadome mutate` runs the tests of the broken function's package first, and the tests of all reaching packages only when those pass. On hadome's own 64 mutants, the run went from 2585 s to 376 s.

## 0.12.1 - 2026-11-26

### Other

- `hadome agents` and `hadome explain` read a flag written after the arguments as a flag. Before, `hadome agents --write CLAUDE.md AGENTS.md --lang ja` wrote the English block and also created files named `--lang` and `ja`, and `hadome explain tests/no-sleep --lang ja` printed the usage with exit 2.
- `hadome agents --write` names each file it wrote by its absolute path, so a `~/CLAUDE.md` written by running it from the home directory shows in the output.
- The `--lang ja` output and the Japanese documents use the IT terms Japanese engineers use instead of over-translated words: 悪化 for regression, 既存のルール違反 for existing finding, 例外コメント and マーカー for marker, バージョン, 依存関係図, 設定エラー, and others.
- The summary at the end of the `text` output leaves out the count of existing findings when there are none (`No regressions. 0 existing finding(s) unchanged (not blocking).` → `No regressions.`). The `json` output does not change.

## 0.12.0 - 2026-11-24

### Finds more

- `hadome mutate` negates the condition of an `if`, `while`, `for` and the like when it holds no comparison, `!`, boolean literal or arithmetic (`if (member)` → `if (!(member))`). Before, such a branch was not broken anywhere, even when no test took it. The same in Go, TypeScript, Python, Rust, Java and Kotlin. There are more mutants, so a change can reach `mutation.max-mutants` sooner.
- In TypeScript tests, a method called on a cast of a value read by a dynamic import (`(m as any).makeStore()` with `m` from `await import('./st' + 'ore')`) counts as a call whose target is unknown. A test whose only calls are of this kind can go to review as `tests/target-unknown` (exit 3).

### Fewer false findings and misses

- A method a test calls on a cast value or on an object made in place counts as a call (TypeScript `(o as Store).add(1)` and `new Store().add(1)`, Java `((Store) o).add(1)`, Kotlin `(o as Store).add(1)`). Before, it did not count, so rewriting `const s = new Store(); s.add(1)` as `new Store().add(1)` reported `tests/scope-shrunk`.

### Other

- `hadome agents --write` says what it did to each file: wrote it, added the block, updated the block, or found the block already as it is. In the last case it does not rewrite the file.
- The Japanese documents and the `--lang ja` output call `gates` ゲート instead of 門番, as the configuration key, `gate:allow` and the English documents do.
- The README's images show outside GitHub too, such as on package pages.

## 0.11.0 - 2026-11-22

### Finds more

- New rule `code/config-literal`: adding, inside a function, a value that belongs in configuration (a URL, an IP address, a host and port, a port number, a time limit) is a regression. Every `code/` rule is on by default and measures only the functions and methods of product code. The rules are in [docs/design/rules-code.md](docs/design/rules-code.md).
- New rule `code/swallowed-error`: adding code that drops an error, such as an empty catch, `except Exception: pass` or Go's `_ = f()`, is a regression.
- New rule `code/duplicate`: adding a function whose body is the same as another's is a regression.
- New rule `code/diverged-copy`: changing one of two functions that were copies on base and leaving the other as it was is a regression.
- `hadome check` no longer runs a gate that the change adds or whose `run` it changes. It goes to review as `config/gate-not-run` (exit 3) instead. The same holds when base has no `.hadome.yml`. `hadome self-test` still runs every gate in the working tree.
- A file over 128 MiB is left out of the version unread and goes to review as `unknown/too-large` (exit 3). A file base already left out is not listed.
- In `check` and `mutate`, head too reads only the shared layers that base's `.hadome.yml` lists in `extends`. A change to `extends` goes to review as `config/loosened` (exit 3) without reading the new paths. A change that introduces a `.hadome.yml` with `extends` goes to review once as well.
- Symbolic links are no longer followed. In a revision, the working tree and `--base-dir`/`--head-dir` alike, a link is a file whose content is its target text, as git stores it. The working tree and `dir` mode used to read a link to a file as that file, and left out links to directories and broken links.

### Fewer false findings and misses

- With `--head REV`, a file whose name held a newline could shift the content read for the files after it. hadome now asks git for files by object ID, and stops (exit 2) instead of skipping when an answer is missing.

### Configuration

- New `rules.code`. `config-literal.paths` are globs of the files that hold configuration; no value in them is counted. `config-literal.names` are names of arguments and fields whose values belong in configuration, such as a page size or a retry count. `duplicate.min-tokens` is the fewest tokens a function must have to be compared, 50 by default.
- Configuration files must be regular files of at most 1 MiB. A larger one is exit 2.

### Other

- In `hadome check`'s text output, a value from the repository (file name, rule ID, exception reason and the like) that holds a non-printable character or bytes that are not UTF-8 is quoted and escaped like a Go string literal. A file name or reason can no longer become a GitHub Actions workflow command line or send escape sequences to the terminal. JSON output is unchanged.
- The CI example ([docs/ci.md](docs/ci.md)) escapes the `file=` and `title=` of annotations, and the table cells of the job summary and the PR comment.
- The instructions `hadome agents` writes tell agents to run `hadome self-test` after adding a gate or changing its `run`. "A gate it did not run" is added to the reasons for exit 3.
- `hadome agents --write` writes through a link to a regular file inside the repository (`CLAUDE.md -> AGENTS.md`), keeping the link, and stops (exit 2) at any other link.
- Release builds compile the C of the tree-sitter grammars with stack protection and `_FORTIFY_SOURCE`, and link the Linux binaries with RELRO.
- The npm and PyPI packages carry search keywords.
- The hooks guide says how to change Claude Code's limit of eight Stop hook blocks in a row.

## 0.10.2 - 2026-11-20

### Fewer false findings and misses

- hadome crashed on a Java or Kotlin test file holding a test method whose body the grammar cannot read, such as a file being written. Such a method is now passed over without reading inside it.

### Other

- `hadome mutate` gives the test commands a Go build cache of their own (`GOCACHE`), and removes it at the start and end of every run. Mutants' builds used to pile up in the user's everyday cache, reaching hundreds of GB over days of runs. Each run's first build and its every-test stage no longer hit a warm cache, so a run takes a few minutes longer. The rules are in "The Go build cache" in [docs/design/mutation.md](docs/design/mutation.md).
- GitHub releases carry SLSA build provenance for the archives and `SHA256SUMS`, attached as `hadome_<version>.intoto.jsonl`. `gh attestation verify <file> --repo rerorets/hadome` checks that this repository's workflow built a file.
- The Maven plugin builds against `maven-plugin-api` 3.9.16. The `plexus-utils` 3.5.1 that 3.9.9 brings in has a directory traversal vulnerability (GHSA-6fmv-xxpf-w3cw). The plugin runs on the `plexus-utils` of the user's own Maven, so users were not affected before either.

## 0.10.1 - 2026-11-19

### Other

- npm has a package for Windows on ARM64, `hadome-win32-arm64`. Installed from an ARM64 Node, the ARM64 binary runs without emulation. It used to install the x86-64 binary, which ran through Windows 11's emulation. hadome installed from npm now runs on Windows 10 on ARM64 too. `hadome-win32-x64` installs only for an x64 Node.

## 0.10.0 - 2026-11-19

### Finds more

- In TypeScript and Python product code, when an element is taken out of a container whose written type has one of the repository's types as its elements, and a method is called on it, `deps/call-not-in-diagram` asks for an arrow to that type. Example: `for (const p of ports) p.find()` with `ports: Port[]`.
- In tests, a method on a value of unknown kind is counted as an unresolved call. This covers loop variables, which were not followed before (TypeScript, Kotlin), and, in Kotlin and Python, variables set to the result of one of the repository's functions. Methods on the latter used to be counted as methods named after the function. A test with no other target becomes `tests/target-unknown`.

### Fewer false findings and misses

- What a value in a test is, is decided the same way in the five languages (TypeScript, Python, Rust, Java, Kotlin): its written type, then its initial value, then the element of the container it was taken out of, then the declaration of the value imported from the repository. The rules are in "Kinds of values in tests" in [docs/design/adapters-treesitter.md](docs/design/adapters-treesitter.md).
  - Calling a built-in method (`join`, `map` and so on) on a value taken out of an imported `FRAMES: string[][]` by an index or a loop no longer makes the test `tests/target-unknown`. A method on a value of an outside type is not counted as a call; the test is counted as reading the value.
  - A method on a variable whose written type is one of the repository's types, on a value taken out of a container of that type, or on a constant of that type is counted as that type's method. In Python and Rust, methods on locals with a written type used to be unresolved too.

## 0.9.0 - 2026-11-18

### Finds more

- In a Go type switch, inside a `case` that names one type, the switch's variable is read as that type. It used to be read as a value of unknown type, and method calls on it were not counted. `deps/call-not-in-diagram` now asks for arrows for those calls, and tests count them as calls they make.

### Fewer false findings and misses

- `deps/call-not-in-diagram` no longer asks for arrows for method calls on a value taken out as an interface after asking whether a value holds that type: Go's `errors.As(err, &v)`, `v.(I)` and type switches, and in Java, Kotlin and TypeScript, a local with a written type set to a cast. Which implementation such a value holds is decided by the call that returned it, whose arrows are already asked for. It used to ask for arrows to every type with the same method, including types whose values never reach the call in production. Those arrows also leave the drafts of `hadome suggest calls`.

### Other

- [docs/hooks.md](docs/hooks.md) gains a Stop hook for Claude Code and Codex that runs hadome before an agent finishes its work. The README names what hadome stops and how it differs from tools made for agents.

## 0.8.0 - 2026-11-18

### Finds more

- Methods annotated with kotlin.test's `@BeforeTest` are read as code that runs before each test. The `clock` and `sleep` hazards in them count as hazards of each test of the class.

### Fewer false findings and misses

- In a TypeScript test file where several `describe` blocks each declare a helper of the same name, a call is read as calling the helper of the block that holds it. It used to be read as calling the first of the name in the file, so a change that merged tests into one file could be reported as `tests/scope-shrunk`. Helpers that load a module with `import()` work the same way.
- In Java and Kotlin, a value that the code run before each test assigns to a field is read as that field's initializer. `lateinit var store: Store` assigned `store = mockk()` is treated as a mock, not as its declared type. Calls on it used to count as calls to the product's methods, so a change that stubbed or verified another method in `every { … }` or `verify { … }` was reported as `tests/scope-shrunk`.
- Product code called in a method annotated with kotlin.test's `@BeforeTest` counts as run by each test of the class.

## 0.7.0 - 2026-11-18

### Finds more

- `deps/call-not-in-diagram` also counts calls made outside functions and methods: code at the top of a module, initial values of fields, decorators, default values of parameters, initial values of a Go package's `var`s, and the like. They count as calls from the file's unit.
- Calls through a module brought in with Rust's `use crate::store::{self, Finder}` are counted too.
- A new rule, `deps/cycle`, fails an import that makes a new cycle between units. It works without a diagram. It fails only when an import of a directory pair base does not have closes a cycle, and the message gives the way back (`store → domain → store`). When the importing file is Rust, Java or Kotlin, imports between a directory and its ancestor are not followed. Terraform's local module calls and Ansible's role dependencies count as imports too.
- A new rule, `deps/layer`, fails an import from an inner layer to an outer one, by the layers written in `rules.deps.layers`. Until layers are written, it does nothing.

### Fewer false findings and misses

- Imports inside Python's `if TYPE_CHECKING:` count as imports of types only, so they make no dependency for `deps/`.
- In Java and Kotlin, files under a `test/` or `test@…/` that is not inside `src/` are read as tests: the Kotlin Multiplatform layouts `jvm/test/` and `nonJvm/test/`, and Amper's `test@jvm/`. They used to be read as product code.

### Configuration

- `rules.deps.cycles.allow` takes directory pairs whose cycles `deps/cycle` does not follow, written `app/ui/** <-> app/presenter/**`. Adding a pair goes to review (exit 3).
- `rules.deps.layers` takes the layers from the inside out, each a name and directory globs. Writing them the first time needs no review; any later change goes to review (exit 3).

### Other

- `hadome suggest diagram` and `hadome suggest calls` draft the dependency and call diagrams from the imports and calls as they are; configuring a draft fails none of today's code. Boxes group units `--depth` levels down (2 by default), counting only directories that branch, per language. Pairs of boxes that depend on each other both ways are listed.
- [Keeping design patterns](docs/patterns.md) is new: examples of keeping the direction of layers and GoF patterns with the diagrams, layers and the cycle rule.
- The configuration `hadome init` writes, and the block of instructions for agents, recommend drafting the diagrams and proposing them to the person when there are none.

- `deps/call-not-in-diagram` reports a call at the line where it is written. It used to report at the declaration of the calling function.
- `hadome mutate` gives the test command a temporary directory of its own, and empties it at every run. Before, every `go test` stopped at its time limit left its work directory behind in the temporary directory.

## 0.6.0 - 2026-11-17

### Finds more

- A new rule, `deps/call-not-in-diagram`, checks calls between units against a call diagram. A change adding a call the diagram has no arrow for fails. Adding an arrow, and marking a box `wiring`, count as loosening the configuration and go to review (exit 3).
- `deps/diagram-stale` checks the boxes of the call diagram too.
- A call through an interface counts as a call to the units of its implementations. Implementations are recognised by `implements` and `extends` in Java, Kotlin and TypeScript, by method sets in Go, by `impl Trait for Type` in Rust, and by base classes and `Protocol` in Python.
- Making a class of another unit in place (`new Repo()`), and calling a method on what was made, count as calls too. A value made in another module and imported is followed as its class. This covers Java, Kotlin, TypeScript and Python.
- Calls missed in real repositories are now counted: a receiver with an operator in Kotlin (`!repo.ok()`), a call from an inner class to a field of the class around it in Java and Kotlin, names a Python package's `__init__.py` imports, and in Rust, names re-exported with `pub use` and names a `use` inside a function brings in.

### Fewer false findings and misses

- A Go name is looked up among the declarations that can be built with the caller. Functions of the same name split by build conditions (`//go:build`, or a file name such as `_linux.go`) are no longer mistaken for each other.
- `hadome mutate` does not try functions in files that cannot be built with the test. Mutants in files split by cgo no longer go to review (exit 3) as untried.
- `hadome check` with `--base-dir` and `--head-dir` no longer stops on a symbolic link to a directory or a broken one. As when reading the working tree, such links are not read as files.

### Configuration

- Naming a call diagram file in `rules.deps.calls` turns on `deps/call-not-in-diagram`. Calls of a box with the class `wiring` are not checked.

### Other

- With a call diagram, `hadome check` reports the units where method calls on values of unknown type grew. In JSON, they are in `unfollowed`. The exit code does not change.

## 0.5.2 - 2026-11-16

### Fewer false findings and misses

- In a repository with a submodule, `hadome check` against the working tree no longer stops with exit code `2`. A submodule is not read as files of this repository, as when reading a revision.

### Other

- When units lie under the directory a node's label names, `deps/diagram-stale` adds to its fix that writing `<label>/...` takes them in as one box.
- The external gate docs say that a relative path in a `run` argument is relative to the copy of the version being checked, and show a launcher that runs a gate added in the change on base as well.
- Building hadome from source needs Go 1.27. The distributed binaries are built with Go 1.27 too.

## 0.5.1 - 2026-11-14

### Fewer false findings and misses

- The query of a view or table function in a product `.sql` is read as tokens, without parsing its syntax. Syntax hadome cannot read in the query leaves the file read and the view a symbol.
- The expression of a BigQuery SQL function in a product `.sql` is read as tokens too. Syntax hadome cannot read in it leaves the file read and the function a symbol.
- `hadome mutate` matches functions sharing an ID with base by their body as well, so an unchanged function is never taken for a touched one and tried.

### Other

- npm has five platform packages. Windows on ARM64 installs `hadome-win32-x64`, which Windows 11 runs by translating the x86-64 binary. On Windows 10 on ARM64, hadome installed from npm does not run. The release archives, PyPI and `cargo binstall` ship a Windows ARM64 binary.
- `hadome mutate` runs, between the tests that call a broken function and all the tests, the tests that reach it through the units importing its unit. Verdicts do not change.
- `hadome check` analyses faster: it hashes a version's files once, copies each tree-sitter tree into Go nodes right after reading it, and reads each node kind of a test body once, among others. Results do not change. Copying the tree into Go nodes raises the maximum memory by up to about 20% on some files.
- The README opens with a demo GIF and the table of regression versus cleanup, folds the per-language installs, and compares hadome with similar tools.

## 0.5.0 - 2026-11-11

### Finds more

- An SQL adapter is added. Functions, procedures, views, tables and other objects defined in `.sql` files become symbols, and a test whose SQL strings name one is counted as guarding it. In a repository with `.sql` files, a change such as removing the last test that guards an SQL object is newly reported. The dialects read are PostgreSQL, MySQL (MariaDB) and BigQuery.
- A configuration change that alters how SQL names resolve goes to review (exit 3).
- Go mutate makes zero-value mutants for functions that return named types too.
- Go files the test build does not compile get no mutants and go to review (exit 3).
- When a mutant's test run times out, `hadome mutate` runs the clean run again to confirm the limit. If the limit grows, the mutant runs again with the longer limit, and it counts as caught only when it times out against a confirmed limit. The limit is confirmed at most twice per run. On a busy machine, a mutant that survives is no longer counted as caught, so new survivors may be reported. With `mutation.timeout` written, that value is the limit as it is.

### Fewer false findings and misses

- Go packages under `test/` and `e2e/` are test support like `testutil/`, while `tests/` stays product code.
- Mutate in every language makes no mutant that replaces a constant already zero with the zero value.
- Python test classes run the `setUp`, `setup_method` and autouse fixtures they inherit from base classes in the same file or an imported module, in Python's method resolution order.
- `size/complexity` counts each nested function on its own. A nested function over the limit is reported at its own line.
- `comments/broken-reference` does not report references to paths ignored by `.gitignore`.
- Mutants in Go files the test build does not compile are not counted as survivors.
- Go tests read:
  - the caller's type taken by a helper's interface parameter
  - the type of each variable of a call that returns several values
  - method values as calls
  - the declared type of each result of a method call
- Constant expressions that evaluate to zero, literals already zero and qualified zero constants get no zero-value mutant.
- Imports in TypeScript declaration files (`.d.ts`) are no dependency.
- Playwright tests are tests that drive the app.
- File-level mocks are not charged to tests that check purity only.
- `size/file-lines` points at the first line over the limit. An exception marker at the top of the file covers that finding.
- TypeScript tests read:
  - helper arguments bound by position
  - `describe.each` rows
  - functions returned by loaders
- Methods of values a TypeScript test builds itself are not counted as unresolved calls. Helpers in support files yield no tests.
- Kotlin tests walk top-level helpers. Spies are taken to call the real product code.
- Tests that drive the app are not asked for `no-mock`.
- Built-in calls on local strings and lists in JVM tests are not counted as unresolved.
- In Python, subclasses of `TestCase` are test classes, the values class autouse fixtures put on `self` are read, and an import alias binds only the alias.
- In Python, only the tests of test support code itself are spared `guards-nothing`, and setup is part of a test's body for duplicates.
- Java Mockito `@InjectMocks` fields hold the real product, the inputs of parameterised test classes enter the duplicate fingerprint, and Java helpers are followed at every call.
- Method calls on values of external concrete types such as Go's `*sql.DB` are not counted as unresolved.
- Test annotations that only give a name stay out of the duplicate fingerprint.
- A reference like `README/CLAUDE.md` reads as either file.
- A Go package's `TestMain` setup is counted as guarded by that package's tests.
- Rust `#[test_case]` and `#[test_matrix]` functions are tests with their cases as inputs.
- Idempotent candidates, in every language, are only those with I/O reached from a retryable entry point.
- In Ansible, a file that cannot be read as YAML is unread on its own. A Molecule scenario whose `verify.yml` cannot be read as YAML gives no test.

### Configuration

- `sql.databases` gives each database a name, a dialect, file globs and a default schema. Without it, every `.sql` file in the repository is read as one database.
- `rules.tests.sql-sinks` adds calls that take SQL, per language.

### Other

- `hadome check` analyses base and head in one call, and head does not read again a language, a file or an SQL catalog whose content is the same. The smaller a PR's change, the faster it is. Results do not change.
- `hadome check` analyses faster and uses less memory: it collects tests' strings only when SQL reads them, walks a JVM test class's setup once per class, and reads MySQL and BigQuery SQL with the fast prediction, among others. Results do not change.
- `hadome mutate` runs Go mutants against their tests' packages first, and against every test only when they survive. Outcomes do not change.
- `hadome mutate` sets each stage's time limit from that stage's own run without mutants.
- `hadome mutate` uses a fixed working directory per repository and refuses a second `mutate` in the same repository.
- `hadome mutate` stops the whole process tree of a test run on timeout, cancellation and exit, so no test binary of a mutant that never stops is left running.
- Symbols that share a short name are shown by their shortest distinct path.
- The agents guide (`docs/for-agents.md`) shows how to stop the changes a team forbids with gates and invariants, and what hadome cannot stop. The instructions `hadome agents` prints point to these examples.
- npm packages are staged through trusted publishing and approved by a maintainer with 2FA.
- The hadome binary is larger by the SQL grammars it holds.
- Release notes are written in the repository's `CHANGELOG.ja.md` and `CHANGELOG.md`.
- Actions used by the release workflow are pinned to commit SHAs.

## 0.4.3 - 2026-11-07

### Finds more

- The IO counted when deciding purity includes global IO APIs and more IO libraries and mocks. When purity is lost, `purity-lost` names the cause.
- TypeScript and Python count missing local imports as unresolved.
- Hazards in Kotlin and Java test setup (reading the clock, sleeping and so on) are found.
- Directories whose names start with `_` are read.
- An import into a directory hadome does not read goes to review (exit 3).
- The clock and sleep a Python setup uses are counted for each test.

### Fewer false findings and misses

- Purity is decided per import cycle. Type-only imports are not counted.
- TypeScript and Python imports resolve through nested projects, `tsconfig` `extends` and workspace packages. Tests are followed into test support files.
- Kotlin and Java tests read inherited and nested test classes, typed lambda calls, MockK and REST Assured checks, calls on enum constants, and KDoc above a split annotation.
- Lines are counted as an editor counts them.
- TypeScript tests are read in their curried and Playwright forms. The setup, hooks and fake timers around them run too.
- Tests in different files are copies only when they have the same targets.
- Overrides need no doc comment.
- A reference by bare file name is found anywhere in the repository.
- Go tests reach methods through the declared types of package variables, literals, helper results, range elements and fields. Their own package's unexported methods are targets too.
- Go test helper packages are test support, and tests are followed into them.
- `vi.fn` passed as a value is no mock.
- Go helpers and function literals read their parameters by declared type in their own scope. Test package variables are typed from any test file of the package.
- Kotlin declarations after several annotations with arguments are read. Kotlin tests read string-template constants and value fields inherited from another file.
- Go mutate makes no mutant that replaces a constant already zero with the zero value.

### Configuration

- Framework entry points can be let off doc comments.
- Test support paths listed in `files.product` are product code.

### Other

- Messages, help, and the output of `init` and `mutate` say what a reader needs. `suggest` reads camelCase and snake_case.

## 0.4.2 - 2026-11-07

### Other

- The Japanese documents state definitions plainly and agree with the code and CI.

## 0.4.1 - 2026-11-06

### Fewer false findings and misses

- TypeScript tests reach the code through object-held helpers and variables set up outside the test.
- Python tests reach the code through pytest fixtures, `setUp` and lambda helpers.
- Rust paths starting with the crate's own name are the repository's, as integration tests write them.
- Go tests reach the code through their file's package-level variables.
- Go tests that run a testify suite reach the code through its methods.
- Kotlin tests use their companion object's fields and helpers as the class's own.
