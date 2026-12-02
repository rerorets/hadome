// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// productCalls renders the calls of each function of the product code that calls anything.
func productCalls(t *testing.T, name string, files ...string) string {
	t.Helper()
	var out []string
	for _, s := range analyze(t, name, tree(files...)).Symbols {
		if len(s.Calls) > 0 {
			out = append(out, fmt.Sprintf("%s calls=%v", s.ID, s.Calls))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// viewpoint: behaviour
// target: the TypeScript, Python, Java, Kotlin and Rust readers
// A test that calls a method a class inherits calls the method of the class that declares it: the
// class it extends, at any depth, a Rust trait's default method, or the type a Rust type
// dereferences to. A method the class declares itself wins. A base hadome cannot read may declare
// the method too, so the call stays under the class's name, except the bases of Python's standard
// library that declare no method of the class's own (ABC) and the traits of other crates; one after
// the method is found does not matter. Python looks up its bases in its own order (C3), and a
// class whose bases admit no order, or that is its own base, is left alone, and so are the classes
// that inherit from it.
func TestTestsCallInheritedMethodsOfTheirDeclarers(t *testing.T) {
	t.Run("typescript", func(t *testing.T) {
		expect(t, calls(t, "typescript",
			"src/store.ts", `import { EventEmitter } from "events";

export class Store {
  append(item: string): void {}
}
export class Middle extends Store {}
export class TestStore extends Middle {}
export class Own extends Store {
  append(item: string): void {}
}
export class Emitting extends EventEmitter {}
`,
			"test/store.test.ts", `import { test, expect } from "vitest";
import { TestStore, Own, Emitting } from "../src/store";

test("inherited", () => {
  new TestStore().append("bob");
  expect(1).toBe(1);
});

test("own", () => {
  new Own().append("bob");
  expect(1).toBe(1);
});

test("unread", () => {
  new Emitting().append("bob");
  expect(1).toBe(1);
});
`), strings.Join([]string{
			"inherited calls=[src.Store.append src.TestStore] unresolved=0",
			"own calls=[src.Own src.Own.append] unresolved=0",
			"unread calls=[src.Emitting src.Emitting.append] unresolved=0",
		}, "\n"))
	})
	t.Run("python", func(t *testing.T) {
		expect(t, calls(t, "python",
			"app/__init__.py", "",
			"app/store.py", `from abc import ABC
from somewhere import Mixin


class Store:
    def append(self, item):
        pass


class Testable(ABC, Store):
    pass


class Mixed(Mixin, Store):
    pass


class Left(Store):
    pass


class Right(Store):
    def append(self, item):
        pass


class Both(Left, Right):
    pass


class Tangled(Store, Left):
    def close(self):
        pass


class Child(Tangled):
    pass


class Later(Store, Mixin):
    pass


class Looped(Back):
    pass


class Back(Looped):
    def append(self, item):
        pass
`,
			"tests/test_store.py", `from app.store import Testable, Mixed, Both, Tangled, Child, Later, Looped


def test_inherited():
    Testable().append("bob")
    assert True


def test_unread():
    Mixed().append("bob")
    assert True


def test_c3():
    Both().append("bob")
    assert True


def test_no_order():
    Tangled().append("bob")
    assert True


def test_base_with_no_order():
    Child().close()
    assert True


def test_unread_after():
    Later().append("bob")
    assert True


def test_loop():
    Looped().append("bob")
    assert True
`), strings.Join([]string{
			"test_base_with_no_order calls=[app/store.Child app/store.Child.close] unresolved=0",
			"test_c3 calls=[app/store.Both app/store.Right.append] unresolved=0",
			"test_inherited calls=[app/store.Store.append app/store.Testable] unresolved=0",
			"test_loop calls=[app/store.Looped app/store.Looped.append] unresolved=0",
			"test_no_order calls=[app/store.Tangled app/store.Tangled.append] unresolved=0",
			"test_unread calls=[app/store.Mixed app/store.Mixed.append] unresolved=0",
			"test_unread_after calls=[app/store.Later app/store.Store.append] unresolved=0",
		}, "\n"))
	})
	t.Run("java", func(t *testing.T) {
		expect(t, calls(t, "java",
			"src/main/java/app/Store.java", "package app;\n\npublic class Store {\n    public void append(String item) {}\n}\n",
			"src/main/java/app/Sub.java", "package app;\n\npublic class Sub extends Store {}\n",
			"src/main/java/app/Erasing.java", "package app;\n\npublic interface Erasing {\n    default void erase() {}\n}\n",
			"src/main/java/app/Framed.java", "package app;\n\nimport lib.Frame;\n\npublic class Framed extends Frame implements Erasing {}\n",
			"src/main/java/app/Plain.java", "package app;\n\npublic class Plain implements Erasing {}\n",
			"src/test/java/app/StoreTest.java", `package app;

import org.junit.jupiter.api.Test;
import static org.junit.jupiter.api.Assertions.assertTrue;

class StoreTest {
    @Test
    void inherited() {
        Sub s = new Sub();
        s.append("bob");
        assertTrue(true);
    }

    @Test
    void defaultMethod() {
        Plain p = new Plain();
        p.erase();
        assertTrue(true);
    }

    @Test
    void unread() {
        Framed f = new Framed();
        f.erase();
        assertTrue(true);
    }
}
`), strings.Join([]string{
			"StoreTest.defaultMethod calls=[app.Erasing.erase app.Plain] unresolved=0",
			"StoreTest.inherited calls=[app.Store.append app.Sub] unresolved=0",
			"StoreTest.unread calls=[app.Framed app.Framed.erase] unresolved=0",
		}, "\n"))
	})
	t.Run("kotlin", func(t *testing.T) {
		expect(t, calls(t, "kotlin",
			"src/main/kotlin/app/Store.kt", "package app\n\nopen class Store {\n    fun append(who: String) {}\n}\n\nclass Sub : Store()\n",
			"src/test/kotlin/app/StoreTest.kt", `package app

import kotlin.test.Test
import kotlin.test.assertTrue

class StoreTest {
    @Test
    fun inherited() {
        val s = Sub()
        s.append("bob")
        assertTrue(true)
    }
}
`), "StoreTest.inherited calls=[app.Store.append app.Sub] unresolved=0")
	})
	t.Run("rust", func(t *testing.T) {
		expect(t, calls(t, "rust",
			"Cargo.toml", "[package]\nname = \"app\"\nversion = \"0.1.0\"\n",
			"src/lib.rs", `use std::fmt;
use std::ops::Deref;

pub struct Store;

impl Store {
    pub fn append(&self, item: &str) {}
}

pub struct Wrapper {
    pub inner: Store,
}

impl Deref for Wrapper {
    type Target = Store;
    fn deref(&self) -> &Store {
        &self.inner
    }
}

pub trait Erase {
    fn erase(&self) {}
}

impl fmt::Display for Store {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        Ok(())
    }
}

impl Erase for Store {}

pub struct Spelled {
    pub inner: Store,
}

impl std::ops::Deref for Spelled {
    type Target = Store;
    fn deref(&self) -> &Store {
        &self.inner
    }
}

pub struct Own;

impl Own {
    pub fn erase(&self) {}
}

impl Erase for Own {}
`,
			"tests/store.rs", `use app::{Erase, Store, Own, Spelled, Wrapper};

#[test]
fn through_deref() {
    let w = Wrapper { inner: Store };
    w.append("bob");
    assert!(true);
}

#[test]
fn through_spelled_deref() {
    let s = Spelled { inner: Store };
    s.append("bob");
    assert!(true);
}

#[test]
fn trait_default() {
    let h = Store;
    h.erase();
    assert!(true);
}

#[test]
fn inherent_first() {
    let o = Own;
    o.erase();
    assert!(true);
}
`), strings.Join([]string{
			"inherent_first calls=[src.Own.erase] unresolved=0",
			"through_deref calls=[src.Store.append] unresolved=0",
			"through_spelled_deref calls=[src.Store.append] unresolved=0",
			"trait_default calls=[src.Erase.erase] unresolved=0",
		}, "\n"))
	})
}

// viewpoint: behaviour
// target: the Python, Java and Kotlin readers
// A method of the product code that calls a method its class inherits, on itself or on a value of a
// class that inherits it, calls the method of the class that declares it. A call of a member that
// neither the class nor what it inherits declares is no call.
func TestProductCodeCallsInheritedMethodsOfTheirDeclarers(t *testing.T) {
	t.Run("python", func(t *testing.T) {
		expect(t, productCalls(t, "python",
			"app/__init__.py", "",
			"app/store.py", `class Store:
    def append(self, item):
        pass


class Service(Store):
    def run(self):
        self.append("a")
        self.missing()
`), "app/store.Service.run calls=[app/store.Store.append]")
	})
	t.Run("java", func(t *testing.T) {
		expect(t, productCalls(t, "java",
			"src/main/java/app/Store.java", "package app;\n\npublic class Store {\n    public void append(String item) {}\n}\n",
			"src/main/java/app/Sub.java", "package app;\n\npublic class Sub extends Store {}\n",
			"src/main/java/app/Service.java", `package app;

public class Service extends Store {
    public void bare() { append("a"); }
    public void self() { this.append("b"); }
    public void other() { Sub s = new Sub(); s.append("c"); s.missing(); }
}
`), strings.Join([]string{
			"app.Service.bare calls=[app.Store.append]",
			"app.Service.other calls=[app.Store.append]",
			"app.Service.self calls=[app.Store.append]",
		}, "\n"))
	})
	t.Run("kotlin", func(t *testing.T) {
		expect(t, productCalls(t, "kotlin",
			"src/main/kotlin/app/Store.kt", `package app

open class Store {
    fun append(who: String) {}
}

class Service : Store() {
    fun run() { append("a") }
}
`), "app.Service.run calls=[app.Store.append]")
	})
}
