// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Python reader
// Design "Values at the top of the file": a name the test file assigns once at its top to a
// function, a method or a list of them is that function: calling it, or an element a loop takes out
// of it, calls each; using it without calling reads them. What its value calls runs once for each
// test that uses it. A name assigned twice at the top, or assigned again in the test, is not read
// so.
func TestPythonTopLevelAliasesAreTheFunctionsTheyName(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"app/store.py", "class Store:\n    @staticmethod\n    def make(x):\n        return x\n\n\ndef append(x):\n    return x\n\n\ndef remove(x):\n    return x\n\n\ndef create():\n    return 1\n",
		"tests/test_store.py", `import inspect

from app import store as st
from app.store import Store, append, create, remove

make = Store.make
FNS = (append, remove)
LAYERS = [st.append, st.remove]
shared = create()
twice = append
twice = remove


def test_alias():
    assert make(1) == 1


def test_loop():
    for fn in FNS:
        assert fn(1) == 1


def test_signature():
    for fn in LAYERS:
        assert inspect.signature(fn)


def test_shared():
    assert shared + shared == 2


def test_twice():
    assert twice(1) == 1


def test_reassigned():
    make = lambda x: x
    assert make(1) == 1
`), `test_alias calls=[app/store.Store.make×1] unresolved=0 reads=1 drives=false
test_loop calls=[app/store.append×2 app/store.remove×2] unresolved=0 reads=2 drives=false
test_reassigned calls=[] unresolved=0 reads=0 drives=false
test_shared calls=[app/store.create×1] unresolved=0 reads=0 drives=false
test_signature calls=[] unresolved=0 reads=3 drives=false
test_twice calls=[] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Values at the top of the file": a variable declared outside the tests whose value names a
// function, a static method or a list of them is that function: calling it, or an element a for…of
// loop takes out of it, calls each. Only the tests in the scope that declares it see it, and a
// local of the same name, or a second value assigned in that scope, hides it.
func TestTypeScriptOuterAliasesAreTheFunctionsTheyName(t *testing.T) {
	expect(t, testReach(t, "typescript",
		"src/store.ts", "export function append(x: number) { return x }\nexport function remove(x: number) { return x }\nexport class Store { static build(x: number) { return x } }\n",
		"src/store.test.ts", `import { append, remove, Store } from './store'

const build = Store.build
const FNS = [append, remove]
let later = append
later = remove

it('alias', () => { expect(build(1)).toBe(1) })
it('loop', () => { for (const fn of FNS) expect(fn(1)).toBe(1) })
it('reassigned', () => { expect(later(1)).toBe(1) })
it('local', () => { const build = (x: number) => x; expect(build(1)).toBe(1) })
describe('inner', () => {
  const only = remove
  it('scoped', () => { expect(only(1)).toBe(1) })
})
it('outside', () => { expect(only(1)).toBe(1) })
`), `alias calls=[src.Store.build×1] unresolved=0 reads=1 drives=false
inner scoped calls=[src.remove×1] unresolved=0 reads=1 drives=false
local calls=[] unresolved=0 reads=0 drives=false
loop calls=[src.append×2 src.remove×2] unresolved=0 reads=2 drives=false
outside calls=[] unresolved=0 reads=0 drives=false
reassigned calls=[] unresolved=0 reads=2 drives=false`)
}

// viewpoint: behaviour
// target: the Rust reader
// Design "Values at the top of the file": a constant or static of the test module whose value names
// a function, an associated function or an array of them is that function: calling it, or an
// element a for loop takes out of it, also through iter(), calls each. Inside a macro, where a call
// cannot be told from a read, it is read.
func TestRustConstantsAndStaticsAreTheFunctionsTheyName(t *testing.T) {
	expect(t, testReach(t, "rust",
		"Cargo.toml", "[package]\nname = \"acme\"\n",
		"src/lib.rs", "pub fn append(x: i32) -> i32 { x }\npub fn remove(x: i32) -> i32 { x }\npub struct Store;\nimpl Store {\n    pub fn build(x: i32) -> i32 { x }\n}\n",
		"tests/store.rs", `use acme::{append, remove, Store};

const FNS: [fn(i32) -> i32; 2] = [append, remove];
static BUILD: fn(i32) -> i32 = Store::build;

#[test]
fn alias() {
    let n = BUILD(1);
    assert!(n == 1);
}

#[test]
fn loop_iter() {
    for f in FNS.iter() {
        let _ = f(1);
    }
}

#[test]
fn in_macro() {
    assert_eq!(BUILD(1), 1);
}
`), `alias calls=[src.Store.build×1] unresolved=0 reads=1 drives=false
in_macro calls=[] unresolved=0 reads=1 drives=false
loop_iter calls=[src.append×2 src.remove×2] unresolved=0 reads=2 drives=false`)
}

// viewpoint: behaviour
// target: the Java and Kotlin readers
// Design "Values at the top of the file": a field of the test class, or in Kotlin a value at the top
// of the test file, whose initializer refers to methods of the product (Store::append, or a list of
// such references) holds them: calling its functional method in Java (f.applyAsInt(1)), or calling
// it as a function in Kotlin, also an element a loop takes out of it, calls each. A local of the
// same name hides it.
func TestJVMReferencesHeldByFieldsAreTheMethodsTheyName(t *testing.T) {
	t.Run("java", func(t *testing.T) {
		expect(t, testReach(t, "java",
			"src/main/java/acme/Store.java", "package acme;\n\npublic final class Store {\n  public static int append(int x) { return x; }\n  public static int remove(int x) { return x; }\n}\n",
			"src/test/java/acme/StoreTest.java", `package acme;

import java.util.List;
import java.util.function.IntUnaryOperator;
import org.junit.jupiter.api.Test;

class StoreTest {
  private static final List<IntUnaryOperator> FNS = List.of(Store::append, Store::remove);
  private static final IntUnaryOperator BUILD = Store::append;

  @Test
  void loop() {
    for (IntUnaryOperator f : FNS) f.applyAsInt(1);
  }

  @Test
  void alias() {
    BUILD.applyAsInt(1);
  }

  @Test
  void shadowed() {
    IntUnaryOperator BUILD = x -> x;
    BUILD.applyAsInt(1);
  }
}
`), `StoreTest.alias calls=[acme.Store.append×1] unresolved=0 reads=1 drives=false
StoreTest.loop calls=[acme.Store.append×2 acme.Store.remove×2] unresolved=0 reads=1 drives=false
StoreTest.shadowed calls=[] unresolved=0 reads=0 drives=false`)
	})
	t.Run("kotlin", func(t *testing.T) {
		expect(t, testReach(t, "kotlin",
			"src/main/kotlin/acme/Box.kt", "package acme\n\nobject Box {\n    fun append(x: Int) = x\n    fun remove(x: Int) = x\n}\n",
			"src/test/kotlin/acme/BoxTest.kt", `package acme

import org.junit.jupiter.api.Test

private val fns = listOf(Box::append, Box::remove)
private val build = Box::append

class BoxTest {
    @Test
    fun loop() {
        for (f in fns) f(1)
    }

    @Test
    fun alias() {
        build(1)
    }
}
`), `BoxTest.alias calls=[acme.Box.append×1] unresolved=0 reads=1 drives=false
BoxTest.loop calls=[acme.Box.append×2 acme.Box.remove×2] unresolved=0 reads=1 drives=false`)
	})
}

// viewpoint: behaviour
// target: the Python reader
// Design "Values at the top of the file": an attribute a test class assigns in its body that names
// functions of the repository, directly or through staticmethod, is those functions when the test
// calls it through self or the class, or loops over it.
func TestPythonClassAttributesAreTheFunctionsTheyName(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"app/store.py", "def append(x):\n    return x\n\n\ndef remove(x):\n    return x\n",
		"tests/test_store.py", `from app.store import append, remove


class TestStore:
    FNS = (append, remove)
    make = staticmethod(append)

    def test_loop(self):
        for fn in self.FNS:
            assert fn(1)

    def test_static(self):
        assert self.make(1)

    def test_by_class(self):
        assert TestStore.make(1)
`), `TestStore.test_by_class calls=[app/store.append×1] unresolved=0 reads=0 drives=false
TestStore.test_loop calls=[app/store.append×2 app/store.remove×2] unresolved=0 reads=0 drives=false
TestStore.test_static calls=[app/store.append×1] unresolved=0 reads=0 drives=false`)
}
