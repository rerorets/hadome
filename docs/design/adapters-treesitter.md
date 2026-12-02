# Adapters for TypeScript, Python, Rust, Java and Kotlin

This document covers the language-specific part of [adapters.md](adapters.md). It describes how each of the five languages read with tree-sitter fills in the same facts the Go adapter does. Rules never see the difference.

## Shape

```mermaid
classDiagram
  class Analyzer {
    +Languages []Language
    +Analyze(v Version, c config.Config) (*facts.Analysis, error)
    +AnalyzePair(base Version, baseCfg config.Config, head Version, headCfg config.Config) (*facts.Analysis, *facts.Analysis, error)
  }
  class Language {
    <<interface>>
    +Name() string
    +Claims(path string) bool
    +Analyze(r *reuse.Run, c config.Analysis, paths []string) (*facts.Analysis, error)
  }
  class golang {
    <<package>>
  }
  class treesitter {
    <<package, cgo>>
    +Languages() []*lang
  }
  class lang {
    +name string
    +r reader
    +tables *tables
    +directive func(text string) bool
    +breaks *breaks
    +Mutants(v Version, funcs []facts.Symbol) ([]facts.Mutant, error)
  }
  class reader {
    <<interface>>
    +grammar() *sitter.Language
    +index(v Version, files []*file)
    +imports(f *file, t *tables) []facts.Import
    +symbols(f *file) []facts.Symbol
    +tests(f *file, t *tables) []facts.Test
  }
  Analyzer --> Language
  golang ..|> Language
  treesitter ..> lang : one per language
  lang ..|> Language
  lang --> reader
```

- Package `internal/adapter` is the analyzer the engine uses. It walks the version once, gives each file to the first language that claims it, merges what the languages report, and lists every unclaimed file with role `other` ([adapters.md](adapters.md), invariant 4)
- `languages:` in configuration limits which languages claim files; omitted, all of them do
- Package `internal/adapter/treesitter` builds only with cgo (`//go:build cgo`). Without it, `Languages()` returns readers that claim the five languages' files and mark them `Unread`, so the pure-Go build ([distribution.md](distribution.md)) never ignores them silently
- One generic reader walks tree-sitter trees; each language is a `lang`. A `lang` holds the language's name, its hazard and io tables, and a reader (`reader`) of node types and a few functions (how a path maps to a unit, how an import resolves, what makes a symbol exported, how tests are read). Whether a language claims a file is decided by its extension

## Syntax trees

A tree tree-sitter reads is copied into Go nodes (`node`) right after it is read, and the C tree is closed on the spot. Readers receive and walk only the copy.

- **Why**: readers walk one file's tree many times, once each for comments, imports, symbols, tests and strings. Crossing cgo on every read of a C node makes the time spent crossing a large part of analysis (30-50% of CPU time on large repositories). With a copy, cgo is crossed only a few times per node, while copying
- **Responsibility**: read a file with tree-sitter, copy its tree, and close the C tree. `parseWith` does this in one place
- **What it does not do**: decide which grammar reads a file or what to repair and read again. `reader` and `repairer` decide those. Reading facts from the copy is still each language's reader's work

```mermaid
classDiagram
  class parsed {
    +src []byte
    +root *node
    +lifted []*node
  }
  class file {
    +path string
    +src []byte
    +root *node
    +lifted []*node
  }
  class node {
    -kind uint16
    -field uint16
    -named bool
    -childCount uint32
    -index uint32
    -startByte uint32
    -endByte uint32
    -startRow uint32
    -startColumn uint32
    -endRow uint32
    -endColumn uint32
    -parent *node
    -firstChild *node
    -nextSibling *node
    -prevSibling *node
    +Kind() string
    +IsNamed() bool
    +Id() uintptr
    +StartByte() uint
    +EndByte() uint
    +StartPosition() point
    +EndPosition() point
    +Child(i uint) *node
    +ChildCount() uint
    +NamedChild(i uint) *node
    +NamedChildCount() uint
    +ChildByFieldName(name string) *node
    +FieldNameForChild(i uint) string
    +Parent() *node
    +NextSibling() *node
    +PrevSibling() *node
    +NextNamedSibling() *node
    +PrevNamedSibling() *node
  }
  class names {
    <<package var>>
    +kind(g *sitter.Language, symbol uint16) uint16
    +field(g *sitter.Language, fieldID uint16) uint16
    +text(i uint16) string
  }
  class repairer {
    <<interface>>
    +repair(src []byte, root *node) ([]byte, []*node)
  }
  parsed --> node : root and lifted
  parsed ..> file : one per version
  file --> node : root and lifted
  node --> names : kind and field numbers
  repairer ..> node
```

- **`node`**: a copied node. It has methods with the same names and meanings as the tree-sitter node methods readers use. Every method answers in Go and calls no C
- **`point`**: a row and a column, both counted from 0. Columns count bytes, as tree-sitter does
- **`names`**: the table of kind and field names. A node holds names as `uint16` numbers, and the table turns them into names
- **`parsed`**: the result of reading one file. It holds the copy of the tree it read (`root`) and the nodes a repairing reader took out (`lifted`). It holds no memory outside Go, so it has no `Release` ([analysis-reuse.md](analysis-reuse.md))

### How a tree is copied

- **Walk**: each tree is walked once, depth first from the root, with a tree-sitter cursor (`TreeCursor`), and nodes are copied in the order they are met. The cursor is used only for copying
- **Links**: a copied node holds pointers to its parent, its first child, and its next and previous siblings. `Child(i)` follows siblings i times from the first child and answers in Go
- **Array**: one node array per tree, sized beforehand from the root's `DescendantCount`. The array is never reallocated while copying, so node pointers do not move
- **Calls into C**: per node, C is called only to move the cursor and a few times to read:
  - the kind number (`KindId`)
  - whether it is named
  - its byte range
  - the row and column where it starts and ends
  - its field number (the cursor's `FieldId`)
- **Kind and field names**: tables from symbol and field numbers to names are built once at start-up from the five languages' grammars. Different grammars of one language, such as TypeScript and TSX, number them differently, so there is one table per grammar. An error node (symbol 65535) is `ERROR`
- **Visible nodes only**: only the nodes tree-sitter shows are copied, both named and anonymous ones (`(`, `=` and the like). They are the nodes the cursor walks, and the nodes tree-sitter's `Child` returns
- **Repairing readers**: a reader that repairs the tree, such as Kotlin's (`repairer`), receives the copy. Each reading again copies a new tree. The nodes taken out (`lifted`) are the earlier copy's nodes, kept as they are. The earlier copy stays as long as `lifted` points at its nodes
- **Sharing**: a copy never changes after it is made. Base and head share one file's `parsed`, and reading it from both at once is safe

### Memory

The copy is larger than the C tree, so peak memory grows even though the C tree is closed.

| Item | Expected |
|---|---|
| One node | 72 bytes (rows and columns included) |
| The copy of a version of 6 million nodes | About 430MB |
| Peak memory | Up to about 1.5 times that of reading the C trees alone |

- **Basis of the estimate**: on a large Kotlin and TypeScript repository (about 6 million nodes), 64-byte nodes measured up to 1.5 times. The node is 8 bytes larger for columns, so a little more is expected
- **How long it is kept**: a copy is kept until head's analysis of its language ends (`ScopeLanguage` in [analysis-reuse.md](analysis-reuse.md))

## Units

A unit has an **ID**, which imports name, and a **location**, a path in the repository that dependency diagrams name (`File.UnitPath`).

| Language | Unit | ID | Location | Symbol IDs |
|---|---|---|---|---|
| Go | Package | Import path | Directory | `<import path>.<Name>` |
| TypeScript | Directory | The directory | The directory | `<directory>.<name>`; when two or more files of one directory declare the same name at top level, `<file path without extension>.<name>` (`src/store/a.append`) |
| Python | Package (directory) | The directory | The directory | `<module path>.<name>`, the module path being the file's path without `.py` (`src/app/store.create_post`), so that two modules of one package never collide |
| Rust | Module | Its location | `src/a/b` for `src/a/b.rs` or `src/a/b/mod.rs`; `src` for `lib.rs` and `main.rs` | `<location>.<name>` |
| Java, Kotlin | Package | The `package` declaration | The directory | `<package>.<Class>.<member>`; Kotlin's top-level functions `<package>.<name>` |

Every symbol ID ends in the unit's last path element and the name, so a configured target such as `store.append` names it in every language ([rules-tests.md](rules-tests.md)).

TypeScript alone uses the file's path in the ID of a name that collides.

- **Why**: a TypeScript unit is a directory. When two files of one directory declare the same name, an ID made of the directory alone folds them into one target, and deleting the tests of one does not report `tests/scope-shrunk`
- **Scope**: only colliding names use the file's path. Every other name keeps `<directory>.<name>`, and the unit the dependency rules see stays the directory
- **Naming from tests**: a name a test imports is looked up from the file the import resolves to, to the file that declares it, and takes that file's ID. `export { x } from './a'` and `export * from './a'` are followed. `export default` takes the declaration's name (`Page` for `export default function Page`)
- **When an ID changes**: when a file declaring the same name is added later, the older one's ID changes. The base target is then gone from head, so `tests/scope-shrunk` treats it as a legitimate removal and does not fail

## Imports

| Language | Internal when | Resolution |
|---|---|---|
| TypeScript | The specifier starts with `.` or `/`; or an alias or the `baseUrl` of the `tsconfig.json` nearest the file resolves it to a file of the repository; or it starts with the name of a package of the repository | See "Resolving TypeScript" below. Anything else is an external package, named by its first path element (two for `@scope/name`) |
| Python | The module exists in the repository (as a directory or a `.py` file, from a package root) | The package roots are the root, `src/`, each directory holding a `pyproject.toml`, `setup.cfg` or `setup.py`, and that directory's `src/`. The roots of the directories holding the importing file (with their `src/`) are searched first, deepest directory first, then the others in path order. Relative imports from the file's package. The unit is the module's package. `from a import b` where `b` is a module binds the module |
| Rust | A path starting with `crate`, `self`, `super`, or the name of the file's crate (`[lib] name` in `Cargo.toml`, else `[package] name` with `-` read as `_`). The crate's name is how integration tests under `tests/` and binaries call the library | To the longest prefix that is a module file; the rest names an item. See "Resolving Rust" below |
| Java, Kotlin | Some file of the repository declares the package | `import a.b.C` is the package `a.b`; `a.b.*` too |

External imports keep their name as `ToUnit` and are checked against the `io` table.

TypeScript imports and exports that bring in types only are not in the list of imports: `import type …`, `export type { … } from …`, and `import { type A, type B } from …` where every name is marked `type`. They disappear when compiled, so they are no dependency of the running code. One that brings in any value is in the list. Examples: `import { type A, b } from …`, `import d, { type A } from …`.

For the same reason, imports in the body of Python's `if TYPE_CHECKING:` (and `if typing.TYPE_CHECKING:`) are not in the list: type checkers read them and Python never runs them. They are also how a cycle of imports is avoided. Imports in the `else` branch, or under any other condition, are in the list.

Imports in a declaration file (`.d.ts`, `.d.mts`, `.d.cts`, and `.d.css.ts` and the like, which type a file of another kind) are not in the list of imports either, value imports included. A declaration file only describes types and is never run. So they count neither for purity nor for the `deps/` diagram checks. Example: when `src/types/auth.d.ts` has `import { Role } from "pg"`, `src/types` stays pure.

### Resolving TypeScript

A specifier is tried in this order.

1. A specifier starting with `.` or `/` is resolved as a file path
2. When it matches a `paths` alias of the `tsconfig.json` nearest the file, it is resolved to the alias's destinations, tried in order. When two aliases match, the one with the longer prefix is used
3. When that `tsconfig.json` has a `baseUrl` and the specifier resolves to a file under it, that file
4. When it starts with the `name` of any `package.json` of the repository, it is resolved to that package's source. `package.json` files under `node_modules` are not read
5. Otherwise it is an external package

A path becomes a file by trying, in order:

- the path itself
- the path with an extension added (`.ts`, `.tsx`, `.js` and the like)
- `/index.*`
- for a path ending in `.js`, `.mjs` or `.cjs`, the path with the extension replaced by `.ts`, `.tsx`, `.mts` or `.cts`. ESM TypeScript writes `./a.js` to load `a.ts`

The unit is the directory of the resolved file.

`tsconfig.json` is read as follows.

- `extends` is followed: relative paths, and files inside a package of the repository (`@acme/tsconfig/base.json`). When `extends` is an array, later entries override earlier ones
- `baseUrl` is resolved from the location of the config file that sets it
- `paths` are resolved from `baseUrl`; without a `baseUrl`, from the location of the config file that sets `paths`
- When the nearest `tsconfig.json` has no `paths` but has `references`, the aliases of the first referenced config with `paths` are used. Example: Vite's `tsconfig.app.json`
- Comments and trailing commas are skipped

An import of a repository package by its name alone (`@acme/shared`) resolves to the first of these files in the package's directory.

1. `src/index.*`
2. `index.*`
3. The file `exports["."]`, `module`, `main` or `types` names. When it is under `dist/`, `lib/`, `build/` or `out/`, the source of the same name under `src/` is tried too

When a path follows the name, as in `@acme/shared/sub`, the path is resolved in the package's directory and in its `src/`.

### Resolving Rust

- **The module itself**: `self` in `use crate::store::{self, Finder}` binds `store` to the module `crate::store`
- **Child modules**: a path whose first element is a child module of the file's module resolves as a path starting with `self`. Example: `use yaml::quote` in `src/doc/mod.rs` is `quote` of `src/doc/yaml`
- **Re-exported names**: a name the module does not declare is looked up in the module's `use` declarations that have a visibility (`pub use`, `pub(crate) use` and the like). By name, by `*` or under an `as` alias, it is followed to the item where it is declared. A re-export of a re-export is followed up to 8 levels
  - Example: with `pub use yaml::quote;` in `src/doc/mod.rs`, `crate::doc::quote` is `src/doc/yaml.quote`
  - A `use` without a visibility only lets the file use the name, so it is not taken as a re-export
  - A name that cannot be followed stays `<module>.<name>`
- **`use` inside a function**: a `use` at the top level of a function's body binds names for that function only. Where it binds the same name as a `use` of the file, the function's own one is used. A `use` in a block inside the body (inside an `if`, say) is not read

### Imports that cannot be resolved

Some imports look like the repository's own but resolve to no file.

| Language | Imports that look like the repository's |
|---|---|
| TypeScript | Starts with `.` or `/`; matches a `paths` alias; starts with the name of a package of the repository |
| Python | Relative imports; imports whose first element is a package under a package root (`app.missing` when `app` exists) |

- When a test file calls a name taken from such an import, the call counts as unresolved (`Test.Unresolved`)
- Treating it as an external package and counting nothing would fail a test that may well call the product with `tests/guards-nothing`. What cannot be identified goes to a person's review through `tests/target-unknown`
- Imports of non-test files are not treated this way: in TypeScript, an internal import whose unit is the directory of the named path; in Python, an external import
- An import that names something inside a directory hadome does not read (`dist/`, `build/`, `.generated/` and so on) is an exception: it is an import whose destination is unknown (`Import.Unknown` and `Import.Unread`), whether the file exists or not. In a test file, a call of a name taken from it counts as unresolved ("Imports whose destination is unknown" in [adapters.md](adapters.md))

## Symbols

| Language | Functions and methods | Types | Exported | Doc comment |
|---|---|---|---|---|
| TypeScript | Function declarations, methods, `const f = () =>` | Classes, interfaces, type aliases, enums | `export` on the declaration | A `/** */` comment right before it |
| Python | `def` at module level and in classes | `class` | Name does not start with `_` | A docstring: the body's first statement is a string |
| Rust | `fn` items and `impl` methods | `struct`, `enum`, `trait` (as interface), `type` | `pub` | `///` lines right before it |
| Java | Methods and constructors | Classes, interfaces, enums, records | `public` | A `/** */` comment right before it |
| Kotlin | `fun` at top level and in classes | Classes, interfaces, objects | Not `private`, `internal` or `protected` | A `/** */` comment right before it, also when lines with annotations with arguments (`@Suppress("x")`) stand between them, however many |

Code inside test-only regions (Rust `#[cfg(test)]` modules) is test code, not product code. Cyclomatic complexity counts each language's `if`, loops, `case`/match arms (not the default one), `catch`, `&&`, `||`, and the ternary operator.

Branches inside nested functions (arrow functions, function expressions, lambdas, closures, nested `def`s and `fun`s, methods of anonymous and local classes) are not added to the outer function. Each nested function is counted on its own, and its line and complexity go into `Symbol.Nested` ([rules-size.md](rules-size.md)).

## Tests

| Language | Test files | A test is | Skipped | Reason |
|---|---|---|---|---|
| TypeScript | `*.test.*`, `*.spec.*`, under `__tests__/`, test support files | A call to `it` or `test` with a name and a function (see the notes below) | `.skip`, `xit`, `xtest`, `.todo`, `.fixme`, or inside `describe.skip` or `xdescribe`. Skipped only in some cases: `.skipIf(cond)`, `.runIf(cond)`, and Playwright's `test.skip(cond, description)` and `test.fixme(cond, description)` | A comment on the skip's line or the line before. For Playwright's `test.skip`, the description after the condition |
| Python | `test_*.py`, `*_test.py` | A function whose name starts with `test`, at module level or in a test class. A test class is a class whose name starts with `Test`, or a class that extends `unittest.TestCase` (see the notes below) | `@pytest.mark.skip`, `@unittest.skip`, `pytest.skip(...)` | The `reason` argument or the first string argument |
| Rust | Files under `tests/` and `benches/`; `#[cfg(test)]` modules in any file | A function with `#[test]`, `#[tokio::test]`, `#[async_std::test]`, `#[sqlx::test]`, `#[test_log::test]`, `#[rstest]`, `#[test_case(…)]` or `#[test_matrix(…)]` (also with the crate's name, such as `rstest::rstest` or `test_case::test_case`) | `#[ignore]`. A case `#[test_case(… => ignore)]` or `=> inconclusive` does not run: a skip in some cases when some cases are like that, a skip when all are | `#[ignore = "…"]`. `=> ignore["…"]` |
| Java | Under a directory in `src/` whose name contains test (`src/test/`, `src/integrationTest/`, `src/jvmTest/` and the like). Under a `test/` or `test@…/` outside `src/` (note below) | A method annotated `@Test`, `@ParameterizedTest`, `@RepeatedTest`, `@TestFactory` or `@TestTemplate` | `@Disabled`, `@Ignore` | The annotation's string argument |
| Kotlin | Same as Java | A function with the same annotations as Java | `@Disabled`, `@Ignore` | The annotation's string argument |

Java and Kotlin test directories are read in Kotlin Multiplatform layouts too, besides Gradle's `src/test/`.

- Under a directory named `test`, or with a name starting `test@`, that is not inside `src/`, files are test files. Examples: `ktor-client/ktor-client-tests/nonJvm/test/`, `jvm/test/` (with its sources beside it in `jvm/src/`), Amper's `test@jvm/`
- A directory named `test` inside `src/` may be a package's name, so this rule does not look at it. Example: `src/main/kotlin/com/example/test/` stays product code

TypeScript test declarations are read as follows.

- **Forms that take a table or a condition first**: `it.each(table)(name, fn)`, `` test.each`table`(name, fn) ``, `test.concurrent.each`, `describe.each`, `it.skipIf(cond)(name, fn)` and `it.runIf(cond)(name, fn)` are tests or `describe` blocks too
  - The name of a `describe.each` goes into the names of the tests inside it
  - The table runs with the test, so the calls in the table count as the test's calls
  - When the rows of the table hold functions or components of the repository, the callback's parameters name them. For example, a test inside `describe.each([[append], [remove]])('%s', (fn) => …)` that calls `fn(1)` counts as calling both `append` and `remove`
  - A row that is an array matches the parameters by position. A row that is not an array goes to the first parameter. A row that is an object matches a destructuring parameter (`({ op }) =>`) by key. A tagged template table matches nothing
- **Where the function is**: a test's function is its last argument that is a function, because vitest takes options between the name and the function (`it(name, { retry: 2 }, fn)`) and jest takes a timeout after it. When the name string is followed by the name of a function (`it('adds', checkAdd)`), that function of the file is followed
- **Playwright's conditional skips**: `test.skip(cond, description)` and `test.fixme(cond, description)` without a function are not tests. Called in a test, they skip that test only in some cases; called directly in a `describe` block, they skip the tests in it only in some cases. `test.skip()` without arguments in a test always skips it

Python test classes are recognised as follows.

- unittest collects the tests of any class that extends `unittest.TestCase`, whatever its name, and so does pytest. `class StoreTests(unittest.TestCase)` is therefore a test class
- `TestCase` is recognised as a base class not found in the repository whose name ends in `TestCase`. For example, `unittest.TestCase`, `TestCase` from `from unittest import TestCase`, `IsolatedAsyncioTestCase`, and Django's `TestCase`
- It is recognised through base classes too. For example, `class OrderTests(StoreCase)`, where `StoreCase` in the same file or an imported file is `class StoreCase(unittest.TestCase)`. Base classes are followed as in "Python's inherited setup" under hazards
- A function in a class whose name does not start with `Test` and that extends no `TestCase` is not a test

- What a test calls is read from the names it imports and the objects it builds
- In Java and Kotlin, the fields of the test class are read too. A field built by a constructor is of that class; a field without an initializer (`lateinit`, injected, a constructor property) is of its declared type. A field built any other way, such as a mock, is not read. A field that the code run before each test assigns is read as if the assigned value were its initializer: `lateinit var store: Store` assigned `store = mockk()` in a `@BeforeEach` is treated as a mock, not as its declared type, and `store = Store()` makes it a `Store`. When it is assigned more than once, the last assignment decides. A spy field (`@Spy`, `@SpyK`, Quarkus's `@InjectSpy`) counts as a mock and is still read as its declared type or the class it is built from: a spy runs the real methods of the object it wraps, so a call on it calls the product's method. A field annotated with Mockito's `@InjectMocks` does not count as a mock and is read as its declared type or the class it is built from: it holds a real instance with mocks injected into it, so a call on it calls the product's method. An import of `org.mockito.InjectMocks` does not count as a mock either. In Kotlin, the fields and helpers of a `companion object` are read as the class's own
- The tests of an inner class (`@Nested` and the like) use the fields and helpers of the class around it too
- When a Kotlin test class extends another class of the test files (`class StoreTest : StoreTestSupport()`), the fields, helpers, mock fields and the code run before each test of the class it extends are read as its own, and so are those of the class that one extends in turn. The class it extends is found by name: one of the same package first, otherwise the only class of that name. Names in an inherited helper are read through the imports of the helper's own file
- In Kotlin, a function written outside any class in test code (`fun appendOnce(x: Int) = Store().append(x)`) is followed as a helper too: one of the test's own file, one of another file of the same package, and one the file imports. When a helper of the class has the same name, that one is used, since Kotlin picks the member first
- In Kotlin, a variable or field built with `apply` or `also` (`Queue().apply { limit = 3 }`) is of the class of the object built, since these two return the object they receive. One that holds an enum constant (`val kind = Kind.DAILY`) is of that enum class. A call chained right on a built object (`Store().append(1)`) calls that class's method
- In Java and Kotlin, a call of the form `Class.member.method()` is read as follows. When the member is an enum constant, it calls the enum class's method (`Kind.ORDERS.toTable()` calls `Kind.toTable`). When the member is an inner class, it calls that class's method (`Outer.Inner.build()`). Any other member (a property of an `object` and the like) holds a value whose class is unknown, so the test counts as reading product code (`Reads`)
- In Java and Kotlin, reading a property of a variable read as a product class (`cache.ttl`) counts as reading product code. Calling a method on it (`cache.clear()`) is a call, not a read
- In Kotlin, `assertThrows<E> { … }` and `assertThrows<E>({ … })` are parsed by the grammar as two comparisons in a row (`(assertThrows < E) > { … }`). They are read as calls, and so are `mockk<T> { … }` and product functions written the same way. The type argument is not read as a value
- A test that reads a field whose initializer uses a product value (`private val sql = QUERY.trim()`) counts as reading the product (`Reads`): when the value changes, the test's result can change. In Kotlin, so does a field of the class the test class extends, unless the test class overrides it with a literal (`override val sql = "SELECT 2"`): the test then reads that value
- In Kotlin, a product value put into a string template (`"IN ($COUNTED)"`, `"${Kind.ORDERS.table}"`) counts as read too. One that starts with `\$` is not put in. A field whose initializer is such a string counts like the fields above
- In TypeScript, the names a test takes from a module it loads with `import('./x')`, named by a string, are read too. When a function of the file loads one module only and returns it (a helper that reloads the module), the names taken from its result are read as well
  - When that function returns one function of the module it loads (`return m.append`), the name its result is put in is read as that function. For example, `const fn = await load(); fn()` calls `append`. When it returns different functions on different paths, it is not read
  - A name holding a member of a module loaded later is read too. See "Modules loaded later" below
- In TypeScript, `require('./x')` named by a string is read like an import, at the top of the file, in a `describe` block and inside a test: `const { send } = require('./mail')`, `const mail = require('./mail')`
- What a TypeScript test calls includes the repository's components it renders as JSX elements (`<Page />`). Helpers of the file are followed whether declared with `function` or held by a `const` (`const renderPage = () => …`), including those declared inside a `describe` block. When several `describe` blocks each declare a helper of the same name, a call follows the one of the innermost block that holds it. Functions an object holds (`helpers.twice` in `const helpers = { twice: (n) => … }`) are followed too. A component the test file declares (`function Harness() { return <Field /> }`, `const Wrapper = () => <Field />`) and renders as an element is followed like a helper. Calling a helper runs the default values of its parameters (`function make(store = createStore())`), so they count too
  - A helper's parameter names what the call passes in the same position, whatever the parameter is called. For example, `r.GET()` inside `call(route, 'a')` is `GET` of the module put in `route`. What can be passed is a module loaded with `import()`, an imported name or module, and a value the test built
  - A parameter that gets nothing, or that destructures, names nothing. It does not name an outer variable of the same name either
- Variables declared outside a TypeScript test (in a `describe` block and the like) are typed by the class built with `new`, a type annotation (`let store: Store`), or an assignment such as one in `beforeEach` (`store = new Store()`). A local of the same name inside the test hides the outer variable. A variable the file gives two classes is not read
- A TypeScript test also counts as its own the calls and reads of what runs before it:
  - The bodies of `beforeEach` and `beforeAll` in the `describe` blocks around it and at the top of the file (`beforeEach(() => render(<Page />))`)
  - What sets up the outer variables the test uses: the initializer of a variable declared at the top of the file or directly in a `describe` block (`const shared = createStore()`, `const KEYS = Object.keys(words)`), an assignment there or in a hook (`store = createStore()`), and the statements there that use the variable (`register(app)`). Only the tests inside the `describe` block that declares the variable count them
  - The same holds when a helper of a test support file uses a value set up at the top of that file
  - The getters of outer objects the test reads. Other functions an object holds count only when called
  - The names taken by `const { add } = await import('./m')` at the top of the file, or by `mod = await import('./m')` in `beforeAll` (also `(await import('./m')) as T`), are read as the module's
  - In a file that only runs `await import('./m')` without using the value, every test counts as calling that module (the unit), because the module does its work when loaded
  - A value set up once counts once, however often the test uses it
- What a Python test receives is read too: the class a pytest fixture (a function decorated with `@pytest.fixture`) named like a test parameter returns or yields, and the class a test class's `setUp`, `setup_method` and the like store on `self` (`self.store = Store()`), including the methods of a base class that run (see "Python's inherited setup" under hazards). The class a test class's `autouse=True` fixture stores on `self` is read the same way, including the fixtures of its base classes; of fixtures with the same name, only the one earlier in the MRO is read. When two of them store the same name, the one nearer the test class is used, and when both `setUp` (or the like) and a fixture store it, `setUp`'s is used. A call made directly on a newly built object (`Store().append(1)`) is read as a call of that class's method, as when a local holds the object. A lambda held by a name at the top of the file (`twice = lambda n: double(n)`) is followed as a helper. Reassigning the name inside the test drops the type the fixture gave. Fixtures of other files (`conftest.py`) and lambdas held in a dict or the like are not read
- **What a test takes from outside its body**: the values at the top of the file, parameterized tables, modules loaded later, tools that drive the application from outside, and programs run in a child process are in the sections below. The rules every language follows are in "What a test takes from outside its body" in [adapters.md](adapters.md)

Calls from tests are resolved to targets through the names each file imports from the repository, and through variables built by constructors of imported classes, like the Go adapter does. A call that cannot be resolved counts as unresolved.

### Inherited methods

A call of an inherited method counts as a call of the method of the class that declares it. Example: `append()` on a value of `TestStore`, which extends `Store`, is a call of `Store.append`. Go's embedding is in [adapters.md](adapters.md).

| Language | What it reads as inherited from | Lookup order |
|---|---|---|
| TypeScript | The types after `extends` and `implements` | Depth first, in written order |
| Java | The types after `extends` and `implements` (an interface's `default` methods too) | Depth first, in written order |
| Kotlin | The types after `:` | Depth first, in written order |
| Python | The base classes | Python's order (C3) |
| Rust | The traits implemented for the type (their default methods), and `Deref`'s `Target` | The traits, then what it dereferences to |

- **The class's own method first**: when the class declares a method of the name, it is that one
- **Stops at a base it cannot read**: when the lookup reaches a base hadome cannot read first, such as a class outside the repository, it looks no further. That base may have a method of the name too. The call is then treated as under "When none is found" below
  - Python's `object`, `ABC` and `Generic[T]` hold no methods of the class, so the lookup goes past them
  - Rust's traits of other crates are passed too. When one has a method of the same name as a trait of the repository, the call is ambiguous and does not compile
- **A Python class with no order**: a class whose bases admit no C3 order cannot be made by Python, so nothing is looked up
- **Tests and product code**: the calls of tests (`Test.Calls`) and of functions (`Symbol.Calls`) are both read this way. In product code, `self.append()`, `this.append()` and, in Java and Kotlin, a bare `append()` inside a class look up inherited methods too
- **When none is found**: a test keeps the call under the class's name. Product code does not count it as a call
- **Decided once every file is read**: what a class inherits from is often in another file, so each file's calls are gathered under the class's name, and moved once every file and test of the language is read

### Values at the top of the file

The rules of "What a test takes from outside its body" in [adapters.md](adapters.md) apply to these variables in each language. Calling a value that names a function of the product (an alias) counts as a call of that function. Calling what is taken out of a list of functions counts as a call of every function in the list.

| Language | Variables | How they are called |
|---|---|---|
| TypeScript | Variables declared at the top of the file or directly in a `describe` block (`const build = Store.build`, `const FNS = [append, remove]`), except one that is assigned another value in the same scope | Calling the variable, or what a `for…of` takes out of it |
| Python | Names assigned once at the top of the file, other than lambda helpers. Names a test class assigns in its body (also through `staticmethod(…)`) | Calling the name, or calling it as `self.name` or as an attribute of the class. Calling what a `for` takes out of it |
| Rust | The `const` and `static` items of the test module | Calling the name, or what a `for` takes out of it (also through `iter()` and `into_iter()`) |
| Java | Fields of the test class (`static final List<IntUnaryOperator> FNS = List.of(Store::append, Store::remove)`) | Calling a method of the functional interface (`apply`, `applyAsInt`, `accept`, `get`, `getAsInt`, `test`, `run`, `call` and the like), also on what an enhanced for takes out of it |
| Kotlin | Values at the top of the test file, and the properties of the test class (its `companion object` included) | Calling the name as a function or calling `invoke`, also on what a `for` takes out of it |

- **How a function of the product is named**: in TypeScript, Python and Rust, by an imported name or a name through a module or a class (`Store.build`, `st.append`, `Store::build`). In Java and Kotlin, by a method reference (`Store::append`, `::top`)
- **Lists**: arrays, lists and tuples written in place (`[a, b]`, `(a, b)`, `vec![a, b]`, `List.of(a, b)`, `listOf(a, b)`)
- **What the initial value calls and reads**: TypeScript counts it as before, as "what runs before a test". In Python and Rust, a test that uses the value reads its initial value once. Java and Kotlin count it as a read, as before, as "fields whose initializer uses a product value"
- **Inside a Rust macro**: a call cannot be told from a read in a macro's arguments, so the name of an alias or a list counts as a read there

### Parameterized tables

The rules of "What a test takes from outside its body" in [adapters.md](adapters.md) apply to these tables in each language.

| Language | Table | How it matches the parameters |
|---|---|---|
| TypeScript | The table of `.each(table)`: an array written in place, or an outer variable whose only value is one | By position. By key, when a row is an object and the parameter destructures it |
| Python | The table of `@pytest.mark.parametrize(names, table)` on a function or a class: a list or a tuple written in place, or a name at the top of the file holding one. A row is a value, a tuple, or `pytest.param(…)`. The table of `@pytest.fixture(params=table)` matches the parameter that takes the fixture, when the fixture returns `request.param` | By the names in a string (`"a,b"`) or a tuple, and by position |
| Rust | rstest's `#[case(…)]` and the `#[values(…)]` on a parameter; test-case's `#[test_case(…)]` | `#[case]` matches the parameters marked `#[case]` in order, `#[test_case]` all the parameters in order (up to `=>` and `;`) |
| Java | The method of the same class `@MethodSource` names (the one named like the test when it names none), and the field of the same class `@FieldSource` names, when the method returns, or the field holds, `Stream.of`, `List.of` or `Arrays.asList` written in place | By position when a row is `Arguments.of(…)`, else the first parameter |
| Kotlin | As in Java (also a `@JvmStatic` method of the `companion object`); `listOf` and `arrayOf` are read too | As in Java |

- **Calls in a table**: the method or field that holds a table is read as running with the test, and the calls in the table's function literals count as the test's
- **Tables that cannot be read**: `@MethodSource("pkg.Class#method")` naming a method of another class, a table built by a function, a comprehension and the like. Calling a parameter of such a table counts as unresolved
- **kotest's `withData`**: not read, since hadome does not read kotest specs as tests

### Modules loaded later

- **TypeScript**
  - `(await import(m)).name` and `.default` are read as that name of the module, also when assigned in `beforeAll`
  - A statement in a `describe` block or a hook that loads a module into an outer variable is part of the body fingerprint of the tests that use the variable ([adapters.md](adapters.md), "The body's fingerprint")
  - `vi.importActual(m)` and `jest.requireActual(m)` are read like `import(m)`: they take the real module out in a test that mocks it. The grammar reads `await vi.importActual<T>(m)` as comparisons; it is read the same way
- **Python**: `importlib.import_module("a.b")` naming the module by a string, and `importlib.reload(mod)` of a module so loaded, are read like an import, at the top of the file or in a test. A module loaded by anything but a string is an unknown value
- **Go, Rust, Java, Kotlin**: there is no way to load a module named by a string. Java's `Class.forName` is reflection and is not read

### Tools that drive the application from outside

A test that drives the application with a tool drives it from outside (`Test.Drives`). The tool is recognised by the file importing it. Go's tools are in "How each language is read" in [adapters.md](adapters.md).

| Language | The tool's entry | Import |
|---|---|---|
| Java, Kotlin | REST Assured's `given()` | `io.restassured` |
| Java, Kotlin | MockMvc's `perform()` | `org.springframework.test.web.servlet` |
| Java, Kotlin | WebTestClient's `exchange()` | `org.springframework.test.web.reactive.server` |
| Java, Kotlin | The request methods of Spring's `TestRestTemplate` (`getForObject`, `postForEntity`, `exchange` and the like) | `org.springframework.boot.test.web.client` |
| Java, Kotlin | Making a class of Playwright for Java, Selenium or Selenide, or calling a static method or function of one (`Playwright.create()`, `new ChromeDriver()`, `open(…)`) | `com.microsoft.playwright`, `org.openqa.selenium`, `com.codeborne.selenide` |
| Kotlin | Ktor's `testApplication { }` | `io.ktor.server.testing` |
| TypeScript | supertest's `request()` | `supertest` |
| TypeScript | Hono's `app.request(…)`, when the first argument is a string starting with `/` or `new Request(…)`, or the object is a name imported from the repository | None (recognised by the shape of the call) |
| TypeScript | `app.fetch(new Request(…))`, which hands a request in memory to an application that takes HTTP in the shape of fetch | None (recognised by the shape of the call) |
| TypeScript | A test that receives Playwright's fixture `page`, `context`, `request` or `browser` (`test('…', async ({ page }) => …)`), which drives the application from outside through a browser or HTTP. Receiving one is enough | `@playwright/test`, or a test support file that imports it (such as `e2e/fixtures.ts` holding `base.extend(…)`), also through another support file |
| TypeScript | A test that receives a fixture made by `base.extend(…)` whose definition takes one of the fixtures above, or a fixture made from them (`operatorPage: async ({ page }, use) => …`) | As above. Fixtures made in the test file and in the test support files it imports are followed as far as they go |
| Python | A test that receives pytest-playwright's fixture `page`, `context`, `browser` or `new_context` | A file listing the repository's dependencies (`pyproject.toml`, `setup.cfg`, `setup.py`, `Pipfile`, `requirements*.txt`) names Playwright, or a Python file imports Playwright or pytest-playwright |
| Python | Calling a name imported from Playwright (`sync_playwright()`) or Selenium (`webdriver.Chrome()`) | `playwright.sync_api`, `playwright.async_api`, `selenium` |
| Python | Making Django's `Client()` or `AsyncClient()`, or Django REST framework's `APIClient()`. Calling `self.client` in a test of a class extending `unittest.TestCase` | `django.test`, `rest_framework.test` |
| Rust | A call into thirtyfour or fantoccini (`WebDriver::new`, `ClientBuilder::native()`) | `use thirtyfour…`, `use fantoccini…`, or a path in the call naming the crate |

- A test that builds the product's application and hands it requests (FastAPI's `TestClient(app)`, Flask's `app.test_client()`, axum's `router().oneshot(…)`) is read as calling product code, as before

### Programs in a child process

The rules of "What a test takes from outside its body" in [adapters.md](adapters.md) apply to these calls in each language.

| Language | The API that starts it | The program, and what it is given |
|---|---|---|
| TypeScript | `child_process`'s `execFile(Sync)`, `spawn(Sync)`, `exec(Sync)` and `fork`; execa's `execa`, `execaSync`, `execaNode` and `execaCommand(Sync)` | `node`, `process.execPath`, `tsx`, `ts-node` or `bun`, and the script's path. `fork` and `execaNode` take the path alone. The command string of `exec` is split at spaces only when it has no shell characters |
| Python | `subprocess`'s `run`, `call`, `check_call`, `check_output` and `Popen` | `sys.executable`, `python` or `python3`, and the script's path or `-m module` (`pkg/mod.py` or `pkg/mod/__main__.py`). Code given with `-c` counts as nothing |
| Rust | `std::process::Command`, assert_cmd | `env!("CARGO_BIN_EXE_name")`, `Command::cargo_bin("name")`, `cargo_bin!("name")`: the `main` of `src/bin/name.rs` or `src/bin/name/main.rs`, or of `src/main.rs` for the package's own name |
| Java, Kotlin | `ProcessBuilder`, `Runtime.getRuntime().exec` | `java` and the full name of a class of the repository: that class's `main`, or for the file class of a Kotlin file (`MainKt`) the top-level `main` of its package. A jar given with `-jar` is unresolved |

- **What a TypeScript or Python script calls**: the product functions the script's top-level code calls (`File.Calls`), in Python also those inside `if __name__ == "__main__":`. When it calls none, the file's unit
- **Where a path starts**: a path built from `__dirname`, `import.meta.url` or `Path(__file__)` starts at the test's file. When the call gives a `cwd` hadome can read, the path starts there. Any other path is looked for from the nearest directory above the test that holds a `package.json` (TypeScript), or a `pyproject.toml`, `setup.cfg`, `pytest.ini` or `tox.ini` (Python), and from the root, and used when exactly one file is found
- **How a path is built**: TypeScript's `path.join`, `path.resolve`, `path.dirname`, `new URL(…, import.meta.url)` and `fileURLToPath`, and Python's `Path(…) / "x"`, `.parent`, `.resolve()`, `os.path.join`, `os.path.dirname` and `str(…)` are read, also through an outer variable whose only value is one (`const SCRIPT = path.join(__dirname, 'build.mjs')`, `ROOT = Path(__file__).parent`)

### Kinds of values in tests

How `x.m()` in a test counts depends on what `x` is. The five languages decide it the same way, because deciding it per language makes the same code a target in one language and unresolved in another. For example, a method of a value taken by index out of a constant the test reads used to be unresolved in Kotlin, with Java's `var`, in Python and in TypeScript.

There are three kinds of values.

| Kind | Example | How `x.m()` counts |
|---|---|---|
| One of the repository's types | `new Store()`, `s: Store` | a target (`Store.m`) |
| An outside type | `[1, 2]`, `g: string[]`, `new Map()`, `JSON.parse(s)`, a type of an external library | nothing, since it is a method of the language or the library |
| Unknown | what a function of the repository returns (`const c = open()`), a parameter with no written type, `any` | unresolved |

**How it is decided**: the sources below are looked at in order, and the first that decides it wins. A source that says "unknown" passes on to the next.

1. **The written type**: the type written on a variable, a parameter or a loop variable, and the type of a cast (`as T`, `(T) x`)
   - A type naming one of the repository's types is that type
   - A type whose names are all of the language's built-ins or of external libraries is an outside type. Examples: `string[]`, `Map<string, number>`, `list[str]`, `Vec<String>`, `List<String>`
   - Anything else is unknown. Examples: `any`, a type parameter `T`, an object type literal (`{ save(): void }`). An object of the repository may be in it
   - An alias the repository declares is decided by the type it names. Example: `type Grid = string[][]` is an outside type
   - A container holding one of the repository's types (`Store[]`, `List<Store>`) is an outside type, and its elements are of the repository's type
   - A union with `null` (`Store | null`, `String?`, `Optional[Store]`), and Rust's references, `Box`, `Rc` and `Arc`, are read as the type inside
2. **The value**, when no type is written
   - A value made from literals, built-ins or external libraries, and the result of its methods, is an outside type. Examples: `[1, 2]`, `JSON.parse(s)`, `listOf("a")`, `list(xs)`, `xs.filter(…)`
   - A container that names something of the repository inside (`[new Store()]`) is an outside type, and its elements are unknown
   - An expression making one of the repository's classes is of that class
   - Another variable gives that variable's kind
   - What a function of the repository returns is unknown
   - The name of Python's `with expr as name` and `async with` is of an outside type when the expression is. When the expression is a class of the repository, the name is of that class only when the class's `__enter__` (`__aenter__`) returns `self`; otherwise it is unknown. When the expression's kind is unknown (such as what a fixture hands over), the name's kind is not decided, as before. Deciding it would make methods that were not counted before unresolved
   - The result of Python's built-in `open(…)` is of an outside type
   - The `it` (or a named parameter) of the lambda of Kotlin's scope functions `use`, `let` and `also` has the kind of the value they receive, within the lambda only. The result of `use` and `let` has the kind of the lambda's last expression. When the received value's kind is unknown, it is not decided, for the same reason as Python's `with`
   - A Kotlin expression making a class of an outside library (`File(p)`) is of an outside type
3. **An element taken out**: by index (`xs[0]`), by a loop (`for (const g of xs)`, `for g in xs`) or by destructuring (`const [g] = xs`)
   - It has the kind of the container's elements. The elements of a container made only of outside types (`string[][]`) are of an outside type
   - The elements of a container whose element kind is unknown are unknown
   - `for (const k in o)` takes out keys, so they are of an outside type (strings)
   - Rust's `iter()`, `iter_mut()` and `into_iter()` are read as taking out the container's elements as they are, since `for s in stores.iter()` is the usual way to write it
4. **A value imported from the repository**: the kind decided the same way in the file that declares it
   - Example: `export const FRAMES: string[][]` is of an outside type. So are `FRAMES[0]` in a test, and `g` in `for (const g of FRAMES)`
   - A method of a value of an outside type (`FRAMES.map(…)`) is not counted as a call; the value counts as read instead. Otherwise a test that reads a value of the product would fail `tests/guards-nothing`
   - A method of a value of one of the repository's types counts as a target, that type's method. Example: `api.get()` with `export const api = new Api()` is `Api.get`
   - A method of a value its declaration does not decide counts as a target named after the value, as before (`config.load()` is `config.load`)

**Kotlin's extension functions**: when a method call on a value that is not a product class has the name of a top-level product function the file can see (`channel.awaitItem()`), it counts as a call of that extension function. The same goes for a value of an outside type, an unknown value, and what a call returns. Only leaving out the methods of outside values would fail tests that call the product's extension functions in `tests/guards-nothing`.

**Values written in place**: when a method is called on a value written in place rather than on a name, the same steps decide it. For example, `(st as any).makeStore()` is decided by `st`, as `any` decides nothing, and `((Store) o).add(1)`, `(o as Store).add(1)` and `new Store().add(1)` are `Store.add`. A method of what a call returns (`makeStore().add(1)`) is not counted, though: checks such as `expect(x).toBe(1)` and `assertThat(x).isEqualTo(1)` have the same shape, so counting them as unresolved would give almost every test an unresolved call.

**Operators**: in TypeScript and Java, the arithmetic operators (`a + b`) return only numbers and strings, so the result is of an outside type. In Python, Rust and Kotlin a class may define an operator (`Money(1) + Money(2)`), so the result is of an outside type only when both sides are. Comparisons and logical operators give an outside type (a boolean) in every language.

**A helper's parameters**: in TypeScript, a written type decides. Without one, the parameter has the kind of the value the call passes in its position. In the other languages a method of a helper's parameter is still not counted, as before.

**Built-in types per language**: the names decided to be outside types. A type imported from an external library is an outside type too.

| Language | Built-in types |
|---|---|
| TypeScript | `string`, `number`, `boolean`, `bigint`, `symbol`, literal types, `Array`, `ReadonlyArray`, `Map`, `Set`, `WeakMap`, `WeakSet`, `Record`, `Partial`, `Readonly`, `Promise`, `Date`, `RegExp`, `Error`, `URL`, typed arrays |
| Python | `str`, `int`, `float`, `bool`, `bytes`, `list`, `dict`, `set`, `frozenset`, `tuple`. The types of `typing` and `collections.abc` are outside types as types imported from an external library |
| Rust | numbers, `bool`, `char`, `str`, `String`, `Vec`, `VecDeque`, `HashMap`, `HashSet`, `BTreeMap`, `BTreeSet`, `Option`, `Result`, arrays and slices, the types of `std`, `core` and `alloc` |
| Java | primitives and their boxes, `String`, arrays, `List`, `Set`, `Map`, `Collection`, `Optional`, `Stream` and the like, the types of `java` and `javax` |
| Kotlin | numbers, `Boolean`, `Char`, `String`, `List`, `MutableList`, `Set`, `Map`, `Array`, `Sequence`, `Pair`, `Triple` and the like, the types of `kotlin` and `kotlinx` |

**What changes**:

| Language | Before | Now |
|---|---|---|
| TypeScript | Inside a test, no written type is read (except for variables outside the test). Only values the test built itself are of an outside type. Loop variables are not followed | Written types, elements and the declarations of imported values are read. Loop variables are followed |
| Python | Every method of a local variable is unresolved. A variable holding what a function of the repository returns counts as a value named after the function | Read the way above |
| Rust | A method of a local variable is unresolved, even with a written type. A method of a constant counts neither as a call nor as a read | Read the way above |
| Java, Kotlin | Locals declared or made as strings and standard collections are of an outside type. Elements are unknown. Kotlin's loop variables are not followed. In Kotlin, a variable holding what a function of the repository returns counts as a value named after the function | Element types are read too. Loop variables are followed |

- **When unresolved calls grow**: loop variables are now followed, so a test going through a container whose elements are unknown has more unresolved calls. Example: `for (const s of listStores()) s.save()`. Such a test calls `listStores()`, so it never becomes a test whose target cannot be identified
- **The call diagram**: `Through` of TypeScript's and Python's product code ([rules-deps.md](rules-deps.md), "[Objects made in place](rules-deps.md#objects-made-in-place)") decides the type of an element taken out of a container the same way. So a method of an element taken out of a value written `Store[]` goes into `Through` too
- **What is not read**: the return types of methods and functions (the type of `xs.get(0)`, a declared function's return type). hadome infers no types. A method of a value made only of outside types gives an outside type because nothing of the repository is in what it takes from

### Test support files

Some files are not test files but exist only for the tests: `test/helpers.ts`, `e2e/fixtures.ts`, `conftest.py`. They are not product code, so they are treated as test support files.

| Language | Test support files |
|---|---|
| TypeScript | Files under one of these directories: `test/`, `tests/`, `e2e/`, `__mocks__/`, `__fixtures__/`, `testutil/`, `testutils/`, `test-utils/`, `test_utils/`, `testhelper/`, `testhelpers/`. Files whose name ends in test joined to helper(s) (`test_helpers.ts`, `test-helpers.ts`, `testHelpers.ts`). `setupTests.*`, `jest.setup.*`, `vitest.setup.*` |
| Python | Files under the same directories as TypeScript; `conftest.py`; files whose name ends in test joined to helper(s) (`test_helpers.py`) |

- **Role**: `test`. They are therefore not targets, `comments/missing-doc` asks nothing of them, and they are not in the dependency diagram
- **Tests inside**: in TypeScript, `it` and `test` in a support file are read as tests, since mocha runs the files under `test/` as tests. Those a function of the support file declares are not read, since they become tests of the file that calls the function, for example `export function describeIfReady() { return (name) => describe(name, …) }`. Those inside a function passed straight to a call (`[1, 2].forEach((n) => it(…))`) are still read. In Python, only files named like test files (`test_*.py`, `*_test.py`) are read for tests, since that is what pytest collects
- **Following**: when a test calls a function of a support file, the function is followed. The calls inside are resolved through the support file's own imports, so a test that calls the product through a helper guards that product code
  - Example: when `createApp()` in `test/helpers.ts` calls `buildApp()` of `src/app.ts`, a test that calls `createApp()` guards `buildApp`
  - Calling a name the support file does not hold as a function (a value, say) counts as unresolved
  - A test that calls a function of a support file has `Test.CallsSupport` set
  - When the test's file is the own test of the support file holding the function it calls, `Test.TestsSupport` is set too. A support file's own test is a file in the same directory whose name, without its test marker, is the support file's name. For example, `test/clock.test.ts` for `test/clock.ts`, and `tests/test_helpers.py` and `tests/helpers_test.py` for `tests/helpers.py`
  - How the two facts are used is in `tests/guards-nothing` in [rules-tests.md](rules-tests.md)
- **Other role settings**: files matching the `files.tests` globs are test files. Files matching the `files.product` globs are not support files; they are read as product code ([adapters.md](adapters.md))
- **The list of directories**: the list is `walk.SupportDir`. The Go adapter uses it without `tests/` (`walk.GoSupportDir`), because product packages called `tests` exist in Go ([adapters.md](adapters.md))

## Hazards and io

| | TypeScript | Python | Rust | Java | Kotlin |
|---|---|---|---|---|---|
| `clock` | `Date.now`, `new Date()`, `performance.now` | `datetime.now`, `datetime.utcnow`, `date.today`, `time.time` | `SystemTime::now`, `Instant::now`, `Utc::now`, `Local::now` | `Instant.now`, `LocalDate(Time).now`, `System.currentTimeMillis`, `System.nanoTime` | as Java, `Clock.System.now`, `measureTimeMillis`, `measureNanoTime`, `measureTime`, `measureTimedValue`, `TimeSource.Monotonic.markNow` |
| `sleep` | `setTimeout` | `time.sleep`, `asyncio.sleep` | `thread::sleep`, `tokio::time::sleep` | `Thread.sleep` | `Thread.sleep`, `delay` |
| `mock` | `jest.mock`, `vi.mock`, `mock.module` (bun), `vi.spyOn`, `jest.spyOn`, `vi.stubGlobal`, importing `sinon` | importing `unittest.mock`, `mock`; `mocker`; `monkeypatch.setattr`, `monkeypatch.delattr` | `mock!`, using a `Mock<Name>` type that `#[automock]` generates, importing `mockall` | importing `org.mockito` (except `org.mockito.InjectMocks`); fields annotated `@Mock`, `@Spy`, `@MockBean`, Quarkus's `@InjectMock`, `@InjectSpy` | importing `io.mockk`, `org.mockito`; the Java annotations, `@MockK`, `@SpyK` |
| `always-true` | `expect(true).toBe(true)`, `expect(x).toBe(x)` | `assert True`, `assert x == x` | `assert!(true)`, `assert_eq!(x, x)` | `assertTrue(true)`, `assertEquals(x, x)` | as Java |
| `io` (units) | `fs`, `net`, `http`, `https`, `child_process` (with or without `node:`), `axios`, `undici`, `pg`, `mysql2`, `mongodb`, `redis`, `@prisma/client`, `@aws-sdk`, `@google-cloud` | `socket`, `os`, `subprocess`, `sqlite3`, `requests`, `httpx`, `urllib.request`, `psycopg`, `pymongo`, `redis`, `boto3`, `sqlalchemy`, `google.cloud` | `std::fs`, `std::net`, `std::process`, `tokio::fs`, `tokio::net`, `reqwest`, `sqlx`, `diesel` | `java.io`, `java.nio.file`, `java.net`, `java.sql`, `javax.sql`, `jakarta.persistence`, `javax.persistence`, `org.hibernate`, `io.quarkus.hibernate`, `com.google.cloud`, `jakarta.ws.rs.client`, `javax.ws.rs.client`, `software.amazon.awssdk` | as Java, `io.ktor.client` |
| `io` (global APIs) | `fetch`, `navigator.sendBeacon`, `new WebSocket`, `new XMLHttpRequest`, `new EventSource`, members of `localStorage`, `sessionStorage`, `indexedDB`; the same with `window.`, `globalThis.` or `self.` in front | none | none | none | none |

The entries in the table are a selection. All of them are in the code's tables.

Global APIs are recognised by name only: calling a local variable of the same name counts too. Counting one makes the unit impure, so when a name is mistaken, `tests/no-mock` errs by not reporting. Each API found is in the list of imports as an import with `Global` true ([adapters.md](adapters.md)), once per file.

After a TypeScript test switches to a fake clock, `Date.now`, `new Date()` and `setTimeout` do not count as `clock` or `sleep`. The fake clock is switched on by `vi.useFakeTimers()`, `jest.useFakeTimers()`, `vi.setSystemTime()`, `jest.setSystemTime()` and `sinon.useFakeTimers()`. Called in a test, it applies from that point on; called in `beforeEach` or directly in a `describe` block, it applies everywhere in the tests inside. After `vi.useRealTimers()` or `jest.useRealTimers()` they count again.

The `clock` and `sleep` hazards of the code that runs before each test are hazards of every test it runs before. Reading the time or waiting there makes the result of each of those tests depend on time.

| Language | Code that runs before each test |
|---|---|
| Java, Kotlin | Methods annotated `@BeforeEach`, `@BeforeAll`, `@Before`, `@BeforeClass` or `@BeforeTest` (kotlin.test), and Kotlin `init` blocks. Those of the enclosing classes and of the class extended count too |
| TypeScript | The bodies of `beforeEach` and `beforeAll` in the `describe` blocks around the test and at the top of the file. What comes after switching to fake timers does not count (previous paragraph) |
| Python | pytest fixtures marked `autouse=True`: in the same file, in the `conftest.py` of the test's directory and the directories above, and inside the test's class and its base classes. The class's `setUp`, `setUpClass`, `asyncSetUp`, `setup_method` and `setup_class`, including those of its base classes ("Python's inherited setup" below). The file's `setup_module`. For a test outside a class, `setup_function` too |

- The hazard is placed on the line of that code, in another file when it is there, such as a class extended or a `conftest.py`
- In Java, Kotlin and Python, the calls and checks in that code are not counted as the test's: what a test guards is decided by its own body
- In TypeScript, the calls in a hook count as the test's (see "A TypeScript test also counts as its own the calls and reads of what runs before it" above)
- A fixture a Python test receives as a parameter is followed into its body. The calls and hazards in it are the test's

**Python's inherited setup**: a Python test class also runs the setup of its base classes. For example, a test of `class TestOrders(BaseCase)` runs `BaseCase.setUp`. It is read as follows.

- Base classes are found among the classes of the same file and the classes the test file imports. Both `BaseCase` of `from tests.base import BaseCase` and `base.BaseCase` of `import tests.base as base` are read. Names inside a base class's file are read through that file's imports
- A base class that extends another is followed in turn
- Only one method of each name, such as `setUp`, runs: that of the first class to define it in the order Python looks up methods (the MRO: the test class, its bases, their bases). When the test class writes its own `setUp`, the base's `setUp` does not run
- When the method found calls the method of the same name through `super()` (`super().setUp()`), the one of the next class in the MRO that defines it runs too. Calling a base by name (`BaseCase.setUp(self)`) is treated the same
- The `autouse=True` fixtures inside the base classes run too. When the test class, or a class earlier in the MRO, has a fixture of the same name, only the earlier one runs, because pytest overrides fixtures by name
- The `setup_module` and `setup_function` of a base class's file do not run: pytest runs only those of the module holding the test
- A base class that cannot be found adds no setup: an outside class such as `unittest.TestCase`, an undefined name, or a class extending itself. An outside `TestCase` is used only to recognise the class as a test class (Python test classes under "Tests"). A class whose bases give no MRO, which Python cannot create, gets none of its bases. In both cases, the test itself is read

Configuration adds entries as for Go: `rules.tests.hazards` takes `<unit>.<name>` in each language's own notation, and `rules.tests.io` takes units.

## Mutants

A `lang` has `Mutants`, which makes it the Mutator of `hadome mutate` ([mutation.md](mutation.md)). The breaks are the same five as Go's, and in every language the same generic reader walks the tree to make the mutants. Only three things differ by language: how the operators are spelled, the zero values, and what takes the place of a removed call statement. These live in the `lang`'s table of breaks (`breaks`).

| Break | TypeScript | Python | Rust | Java | Kotlin |
|---|---|---|---|---|---|
| Flip a comparison | Go's six, `===` ↔ `!==` | Go's six | Go's six | Go's six | Go's six, `===` ↔ `!==` |
| Negate a boolean | `!x` → `x`, `true` ↔ `false`, condition `c` → `!(c)` | `not x` → `x`, `True` ↔ `False`, condition `c` → `not (c)` | `!x` → `x`, `true` ↔ `false`, condition `c` → `!(c)` | `!x` → `x`, `true` ↔ `false`, condition `c` → `!(c)` | `!x` → `x`, `true` ↔ `false`, condition `c` → `!(c)` |
| Swap arithmetic | `+` ↔ `-`, `*` ↔ `/`. Not made when either side is a string literal or a template string | `+` ↔ `-`, `*` ↔ `/`. Not made when either side is a string literal (f-strings included) | `+` ↔ `-`, `*` ↔ `/` | `+` ↔ `-`, `*` ↔ `/`. Not made when either side is a string literal | `+` ↔ `-`, `*` ↔ `/`. Not made when either side is a string literal |
| Return the zero value | The table below | The table below | The table below | The table below | The table below |
| Remove a call statement | The statement becomes `;` | The statement becomes `pass` | A statement ending in `;` becomes `;` | The statement becomes `;` | The statement becomes `Unit` |

A condition is negated only where no other break reaches it, in the conditions below ([mutation.md](mutation.md), "How to break"). Parentheses around the condition are dropped before negating it.

| Language | Conditions |
|---|---|
| TypeScript and Java | `if`, `while`, `do … while`, `for`, the ternary operator |
| Python | `if`, `elif`, `while`, `a if c else b` |
| Rust | `if`, `while`. `if let` and `while let` bind names, so they are not negated |
| Kotlin | `if`, `while`, `do … while` |

Go's six are `<` → `>=`, `>=` → `<`, `<=` → `>`, `>` → `<=`, and `==` ↔ `!=`.

The zero value comes from the declared result type.

| Language | Types and zero values |
|---|---|
| TypeScript | `number` → `0`, `string` → `""`, `boolean` → `false`, a union with `null` or `undefined` → that value |
| Python | `int` → `0`, `float` → `0.0`, `str` → `""`, `bool` → `False`, a type with `None` (`Optional[…]`, `X \| None`) → `None` |
| Rust | integer types → `0`, `f32` and `f64` → `0.0`, `bool` → `false`, `&str` → `""`, `String` → `String::new()`, `Option<…>` → `None`, `Vec<…>` → `Vec::new()` |
| Java | integer types, `float` and `double` → `0`, `boolean` → `false`, `String` → `""`, other reference types → `null` |
| Kotlin | `Int`, `Short`, `Byte` → `0`, `Long` → `0L`, `Double` → `0.0`, `Float` → `0f`, `Boolean` → `false`, `String` → `""`, a type with `?` → `null` |

- Functions whose result type is not in the table, or is not written (TypeScript functions without one, Python functions without an annotation, Kotlin expression bodies), get no mutant of this kind
- What is replaced is the value of a `return`. In Rust, the last expression of a function's body (one without `;`) is replaced too, since Rust usually returns a value without writing `return`
- As in Go, a statement that returns a boolean literal (negating a boolean breaks it) or already returns the zero value gets none
  - Whether it already returns the zero value is decided by the same rule as for constants below. For example, `return 0.0` and `return 0x0` in a function returning `number`, and `return ''` in one returning `string`, are not broken
  - An integer zero with `-` in front (`return -0`) counts as zero too. TypeScript still breaks it: every number is a float there, so `-0` is a value apart from `0`, and a test can tell them apart with `Object.is`
  - A float `-0.0` is broken in every language, since a test can tell it from `0.0`
- Nor does a statement that returns a constant whose value is the zero value. For example, with `export const OK = 0`, `return OK` in a function returning `number` is not broken

Constants are read from syntax, only from declarations in the same file. Of the declarations below, those whose value is a literal are read.

| Language | Declarations read |
|---|---|
| TypeScript | `const` at the top of the file (`export const` included) |
| Python | `NAME = value` at the top of the module, only when the file has no other assignment to that name, no import that binds it, and no `global` of it. An import binds the name after `as`, or the imported name when there is no `as`. `from m import NONE as OTHER` binds `OTHER`, not `NONE`. `import a.b` binds `a` |
| Rust | `const` and `static` outside functions and `impl`. `static mut` is not read |
| Java | fields with `final`, and interface constants |
| Kotlin | `val` and `const val` outside functions. Those with `open` or `abstract`, and those with a getter, are not read |

- Whether the value is the zero value is decided by comparing it with the zero value of the result type. A number counts as the same whichever way it is written, `0`, `0.0`, `0x0`, `0L` or `0_u64`, when its value is zero
- In Java and Kotlin, a constant returned with the name of the class that declares it is read too. For example, with `object Defaults { const val ZERO = 0 }` in the same file, `return Defaults.ZERO` is not broken. A constant of a `companion object` is read with the name of the class around it (`Store.NONE`)
- Only Python tells `int` from `float`, since a test can tell `0` from `0.0`. For example, `return RATE` in a function returning `float` is broken into `0.0` even when `RATE = 0`
- These names are broken even when their value is zero:
  - names that can be reassigned. For example, TypeScript's `let`, Rust's `static mut`, Java fields without `final`, Kotlin's `var`
  - names declared more than once in the file, with different values or in a form that is not read
  - names declared as a parameter or a local variable in the function being broken; for a constant with its class's name, that class's name declared so
  - constants declared in another file

The other rules are Go's too.

- The anchor is "function | break | the line's tokens | which one". The line's tokens are the text of the leaf nodes that start on that line, comments left out, joined by one space. Reformatting the line, or adding a comment to it, leaves the anchor the same
- Nothing inside a nested function (an arrow function, a lambda, a `def` inside a function, a closure, an anonymous class) is broken, as with Go's function literals. The arrow function of `const f = () =>` is a symbol itself, though, so its body is broken
- Replacements are chosen, as far as the syntax shows, so that the code still compiles. A mutant that does not compile fails the test command, so it counts as caught and is never reported

## Grammars

The grammars are pinned to fixed versions. The Go binding loads tree-sitter's language ABIs 13 to 15; a grammar built for a newer ABI is upgraded together with the binding.

TypeScript picks the grammar by extension, because neither grammar reads all of the other's files.

| Extensions | Grammar | What the other grammar cannot read |
|---|---|---|
| `.ts`, `.mts`, `.cts` | TypeScript | The `<string>x` type assertion (TSX cannot tell it from a JSX element) |
| `.tsx`, `.js`, `.jsx`, `.mjs`, `.cjs` | TSX | JSX elements |

A grammar cannot read some correct code. tree-sitter does not stop there: it puts in an error node and reads on. Most facts of the file survive, but a function or test next to the error may be missed. These turned up in local code:

| Language | What the grammar cannot read |
|---|---|
| TypeScript | A tagged template with type arguments (styled-components' ``styled.div<{ open: boolean }>`…` ``), and a bare `&` in a JSX string or text |
| Rust | A reference to a variable named `raw` (`&raw`), taken for the `&raw const` syntax |
| Kotlin | An array literal in an annotation argument (`[]`) |

Such files count as read and are not listed under `unknown/unread` (see "Deliberately left out"). Upgrading the grammars makes them fewer.

At the top level of a file, the Kotlin grammar may read annotations with arguments (`@Suppress("x")`) on the lines before a declaration as an expression. With two or more of them, it takes the declaration after them into that expression, and the declaration and its tests are missed. So hadome replaces such annotations with spaces and reads the file again.

- The replacement keeps the number of bytes and the line breaks, so line numbers and positions stay those of the file
- The replaced annotations are kept aside and read as the next declaration's. Example: `@Disabled("reason")` on a test class skips its tests
- A `/** */` comment above the annotations is the declaration's doc comment

## Unread files

| Rule | Kind | Regression when |
|---|---|---|
| `unknown/unread` | finding (review) | A file of a supported language that this build of hadome cannot read (the pure-Go build meeting TypeScript, say) is new in head — exit code `3` |

## Invariants

1. Every language fills the same facts; no rule tests which language a fact came from
2. A file of a supported language is either read or reported as unread, never ignored
3. Text in strings and comments never yields a hazard, an import or a symbol
4. Once parsing ends, no C tree remains. A tree is closed inside `parseWith` as soon as it is copied. tree-sitter's nodes, trees and cursors never leave `parseWith`, and readers receive only `node`. Walking a copy calls no C API, the cursor included
5. A node's ID (`Id()`) is its pointer. The same node always has the same value, which does not change while the copy is alive. A node of the copy before a repair (`lifted`) has an ID different from every node of the copy read again
6. A copy is the same as tree-sitter's visible tree: the order of nodes, their kinds, whether they are named, their fields, byte ranges, rows and columns all match. So what readers report is the same as walking the C tree directly. The self-test reads sample files of the five languages and compares the C tree with the copy node by node
7. A copy and the name tables never change after they are made

## Deliberately left out

- Type inference beyond "a variable built by a constructor". Calls on anything else are unresolved, except that a method of what a call returns is not counted ("Values written in place" under "Kinds of values in tests")
- Every module system's corner cases: dynamic imports other than a test's `import()` named by a string, Python path manipulation, Rust `#[path]`, the parts of TypeScript project references other than aliases. They resolve as external or unresolved
- A TypeScript `extends` naming a package in `node_modules` (`@tsconfig/node20/tsconfig.json`), and the subpath table of `exports` in `package.json`. Both rarely decide an alias or a package's source
- Treating a file imported only from test files as a test support file. A file's role is decided before its imports are read, and changing roles after reading the imports would split each language's reading in two
- Zero values that need type inference (functions without a written result type, and user-defined types)
- Tests driven by Cypress's `cy`, and Vue and Svelte files. There is no repository at hand to check them in the field
- Reading constants of other files to tell constants whose value is the zero value. Following imports needs each language's way of reading modules, which `Mutants` does not have. A constant it cannot read is broken, so no test gap goes unseen
- Removing Rust macro calls (`println!` and the like). A macro may hold declarations or control flow
- Flipping Python's `is` and `in`
- Reporting a file with a syntax error as unread. Almost every such error comes from a grammar failing on correct code, so it would ask for a review that changing the code cannot clear
- Readers walking a tree with tree-sitter's cursor (`TreeCursor`). Getting the node at the cursor calls C each time, which is slower than walking the copy. The cursor walks a tree only once, to copy it
- Keeping the C tree to read a changed file again incrementally (`Tree.Edit`), and tree-sitter queries. Both need the C tree. hadome reads each version's files once, so nothing is read again
- Copying node flags readers do not use (`IsMissing`, `IsExtra`, `HasError` and the like). They are added to what is copied when they are needed
- Counting columns in UTF-16 units or characters. Columns count bytes, as tree-sitter does
