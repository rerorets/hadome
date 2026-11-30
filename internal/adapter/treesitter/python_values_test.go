// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Python reader
// Design "Parameterized tables" and "Values at the top of the file": parametrize takes its names and
// its table by keyword too, and a row of several names may be a list. A class attribute naming
// functions of the repository is reached through cls as well, but not through any other object. A
// fixture binds the test's parameter to its params only when it returns request.param itself, not
// when a function it defines does. A module reloaded with importlib is the module it is given, a
// local holding one or a module the file imports.
func TestPythonTablesClassAttributesAndReloadedModules(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"app/store.py", `def append(x):
    return x


def remove(x):
    return x


class Store:
    def make(self, x):
        return x
`,
		"tests/test_values.py", `import importlib

import pytest

from app import store
from app.store import Store, append, remove


class TestStore:
    make = staticmethod(append)

    def test_cls(self):
        cls = type(self)
        assert cls.make(1)

    def test_other(self):
        other = Store()
        assert other.make(1)


@pytest.mark.parametrize(argnames="fn", argvalues=[append, remove])
def test_keywords(fn):
    assert fn(1)


@pytest.mark.parametrize("fn, x", [[append, 1], [remove, 2]])
def test_list_rows(fn, x):
    assert fn(x)


@pytest.fixture(params=[append, remove])
def op(request):
    def pick():
        return request.param

    return pick


def test_nested_param(op):
    assert op()(1)


def test_reload_local():
    m = importlib.import_module("app.store")
    again = importlib.reload(m)
    assert again.append(1)


def test_reload_imported():
    again = importlib.reload(store)
    assert again.append(1)
`), `TestStore.test_cls calls=[app/store.append×1] unresolved=0 reads=0 drives=false
TestStore.test_other calls=[app/store.Store×1 app/store.Store.make×1] unresolved=0 reads=0 drives=false
test_keywords calls=[app/store.append×1 app/store.remove×1] unresolved=0 reads=2 drives=false
test_list_rows calls=[app/store.append×1 app/store.remove×1] unresolved=0 reads=2 drives=false
test_nested_param calls=[] unresolved=0 reads=0 drives=false
test_reload_imported calls=[app/store.append×1] unresolved=0 reads=1 drives=false
test_reload_local calls=[app/store.append×1] unresolved=0 reads=1 drives=false`)
}

// viewpoint: behaviour
// target: the Python reader
// Design "Kinds of values in tests": assigning a name again drops what it held before, the rows of a
// table, a table hadome cannot read, or a module loaded with importlib, so calling it then calls
// none of them. An object a with statement enters is its class only when the class itself declares
// an __enter__ returning self; one inheriting __enter__, or what a fixture returns from a function
// rather than a class, is unknown.
func TestPythonReassignedNamesAndEnteredObjects(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"app/store.py", `def append(x):
    return x


def remove(x):
    return x


class Base:
    def __enter__(self):
        return self

    def __exit__(self, *a):
        pass


class Store(Base):
    def add(self, x):
        return x


def open_store():
    return Store()
`,
		"tests/test_rebind.py", `import importlib

import pytest

from app.store import Store, append, open_store, remove


def make_rows():
    return []


@pytest.fixture
def opened():
    return open_store()


@pytest.mark.parametrize("fn", [append, remove])
def test_rows(fn):
    fn = len
    assert fn("x")


@pytest.mark.parametrize("fn", make_rows())
def test_opaque(fn):
    fn = len
    assert fn("x")


def test_space():
    m = importlib.import_module("app.store")
    m = "text"
    assert m.upper()


def test_inherited_enter():
    with Store() as s:
        assert s.add(1)


def test_function_fixture(opened):
    with opened as s:
        assert s.add(1)
`), `test_function_fixture calls=[app/store.open_store×1] unresolved=1 reads=0 drives=false
test_inherited_enter calls=[app/store.Store×1] unresolved=1 reads=0 drives=false
test_opaque calls=[] unresolved=0 reads=0 drives=false
test_rows calls=[] unresolved=0 reads=2 drives=false
test_space calls=[] unresolved=0 reads=0 drives=false`)
}
