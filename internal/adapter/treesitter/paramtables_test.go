// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Python reader
// Design "Parameterized tables": the table of a parametrize decorator, on the test or its class, runs
// with the test, so the calls in its lambdas are the test's. A parameter bound to functions of the
// repository in the rows, by name and position, a pytest.param row, or a table held by a name at
// the top of the file, calls all of them when called. A fixture whose params hold them and which
// returns request.param binds the test's parameter the same way. Calling a parameter of a table
// hadome cannot read is a call it cannot identify.
func TestPythonParametrizeTablesBindTheirRows(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"app/store.py", "def append(x):\n    return x\n\n\ndef remove(x):\n    return x\n\n\ndef cases():\n    return []\n",
		"tests/test_store.py", `import pytest

from app.store import append, cases, remove

CASES = [("a", append), pytest.param("r", remove, id="r")]


@pytest.mark.parametrize("fn", [append, remove])
def test_inline(fn):
    assert fn(1)


@pytest.mark.parametrize(("name", "fn"), CASES)
def test_named(name, fn):
    assert fn(1) and name


@pytest.mark.parametrize("run", [lambda: append(1)])
def test_lambda(run):
    assert run()


@pytest.mark.parametrize("fn", cases())
def test_built(fn):
    assert fn(1)


@pytest.mark.parametrize("fn", [remove])
class TestClass:
    def test_method(self, fn):
        assert fn(1)


@pytest.fixture(params=[append, remove])
def op(request):
    return request.param


def test_fixture(op):
    assert op(1)
`), `TestClass.test_method calls=[app/store.remove×1] unresolved=0 reads=1 drives=false
test_built calls=[app/store.cases×1] unresolved=1 reads=0 drives=false
test_fixture calls=[app/store.append×1 app/store.remove×1] unresolved=0 reads=2 drives=false
test_inline calls=[app/store.append×1 app/store.remove×1] unresolved=0 reads=2 drives=false
test_lambda calls=[app/store.append×1] unresolved=0 reads=0 drives=false
test_named calls=[app/store.append×1 app/store.remove×1] unresolved=0 reads=2 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Parameterized tables": a table of .each held by a variable whose value is an array
// written in place is read as if it were written there: a parameter bound to functions of its rows
// calls them, and its functions run with the test, so their calls are the test's and calling one is
// no unresolved call. A parameter of a table hadome cannot read is a call it cannot identify.
func TestTypeScriptEachTablesHeldByVariables(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"src/store.ts", "export function append(x: number) { return x }\nexport function remove(x: number) { return x }\nexport function cases() { return [] }\n",
		"src/store.test.ts", `import { append, cases, remove } from './store'

const fns = [[append], [remove]]
const runs = [{ name: 'a', run: () => append(1) }]

describe.each(fns)('%s', (fn) => {
  it('suite', () => { expect(fn(1)).toBe(1) })
})
it.each(runs)('$name', ({ run }) => { expect(run()).toBe(1) })
it.each(cases())('built', (fn) => { expect(fn(1)).toBe(1) })
`), `$name calls=[src.append×1] unresolved=0 reads=0 drives=false
%s suite calls=[src.append×1 src.remove×1] unresolved=0 reads=2 drives=false
built calls=[src.cases×1] unresolved=1 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Rust reader
// Design "Parameterized tables": rstest's #[case(…)] binds the parameters marked #[case] in order,
// #[values(…)] binds its parameter, and test-case's #[test_case(…)] binds all the parameters in
// order, up to its => or its description: a parameter bound to functions of the repository calls
// them when called. The names of the repository in the cases are read.
func TestRustCasesBindTheirParameters(t *testing.T) {
	expect(t, testReach(t, "rust",
		"Cargo.toml", "[package]\nname = \"acme\"\n",
		"src/lib.rs", "pub fn append(x: i32) -> i32 { x }\npub fn remove(x: i32) -> i32 { x }\npub mod store {\n    pub fn clear(x: i32) -> i32 { x }\n}\n",
		"tests/cases.rs", `use acme::{append, remove, store};
use rstest::rstest;
use test_case::test_case;

#[rstest]
#[case(1, append)]
#[case(2, store::clear)]
fn cases(#[case] n: i32, #[case] f: fn(i32) -> i32) {
    let _ = f(n);
}

#[rstest]
fn values(#[values(append, remove)] f: fn(i32) -> i32) {
    let _ = f(1);
}

#[test_case(remove, 1 => 0 ; "removes")]
fn test_cases(f: fn(i32) -> i32, n: i32) -> i32 {
    f(n)
}
`), `cases calls=[src.append×1 src.store.clear×1] unresolved=0 reads=2 drives=false
test_cases calls=[src.remove×1] unresolved=0 reads=1 drives=false
values calls=[src.append×1 src.remove×1] unresolved=0 reads=2 drives=false`)
}

// viewpoint: behaviour
// target: the Java and Kotlin readers
// Design "Parameterized tables": the @MethodSource method of the test's class (named, or the test's
// own name), or its @FieldSource field, runs with the test, so the calls in its lambdas are the
// test's. Its rows (Arguments.of(…) of several values, or one value, in a list or a stream built in
// place) bind the test's parameters by position: a parameter bound to method references calls them
// when its functional method, or in Kotlin the parameter itself, is called, and one bound to lambdas
// is no unresolved call. A parameter of a source hadome cannot read is a call it cannot identify.
func TestJVMSourcesBindTheirRows(t *testing.T) {
	t.Run("java", func(t *testing.T) {
		expect(t, testReach(t, "java",
			"src/main/java/acme/Store.java", "package acme;\n\npublic final class Store {\n  public static int append(int x) { return x; }\n  public static int remove(int x) { return x; }\n  public static java.util.List<Object> cases() { return null; }\n}\n",
			"src/test/java/acme/StoreTest.java", `package acme;

import java.util.List;
import java.util.function.IntSupplier;
import java.util.function.IntUnaryOperator;
import java.util.stream.Stream;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.FieldSource;
import org.junit.jupiter.params.provider.MethodSource;

class StoreTest {
  static final List<IntUnaryOperator> REFS = List.of(Store::append);

  static Stream<Arguments> lambdas() {
    return Stream.of(Arguments.of("a", (IntSupplier) () -> Store.append(1)));
  }

  @ParameterizedTest
  @MethodSource("lambdas")
  void methodSource(String name, IntSupplier run) {
    run.getAsInt();
  }

  static Stream<IntUnaryOperator> refs() {
    return Stream.of(Store::append, Store::remove);
  }

  @ParameterizedTest
  @MethodSource
  void refs(IntUnaryOperator f) {
    f.applyAsInt(1);
  }

  @ParameterizedTest
  @FieldSource("REFS")
  void fieldSource(IntUnaryOperator f) {
    f.applyAsInt(1);
  }

  static List<Object> built() {
    return Store.cases();
  }

  @ParameterizedTest
  @MethodSource("built")
  void built(IntUnaryOperator f) {
    f.applyAsInt(1);
  }
}
`), `StoreTest.built calls=[acme.Store.cases×1] unresolved=1 reads=0 drives=false
StoreTest.fieldSource calls=[acme.Store.append×1] unresolved=0 reads=1 drives=false
StoreTest.methodSource calls=[acme.Store.append×1] unresolved=0 reads=0 drives=false
StoreTest.refs calls=[acme.Store.append×1 acme.Store.remove×1] unresolved=0 reads=2 drives=false`)
	})
	t.Run("kotlin", func(t *testing.T) {
		expect(t, testReach(t, "kotlin",
			"src/main/kotlin/acme/Box.kt", "package acme\n\nobject Box {\n    fun append(x: Int) = x\n    fun remove(x: Int) = x\n}\n",
			"src/test/kotlin/acme/BoxTest.kt", `package acme

import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.MethodSource

class BoxTest {
    @ParameterizedTest
    @MethodSource("cases")
    fun lambdas(run: () -> Int) {
        run()
    }

    @ParameterizedTest
    @MethodSource("refs")
    fun refs(f: (Int) -> Int) {
        f(1)
    }

    companion object {
        @JvmStatic
        fun cases() = listOf({ Box.append(1) }, { Box.remove(1) })

        @JvmStatic
        fun refs() = listOf(Box::append)
    }
}
`), `BoxTest.lambdas calls=[acme.Box.append×1 acme.Box.remove×1] unresolved=0 reads=0 drives=false
BoxTest.refs calls=[acme.Box.append×1] unresolved=0 reads=1 drives=false`)
	})
}
