// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Python reader
// Design "Kinds of values in tests": the name a with statement binds is an outside value when its
// context manager is one, so its methods and what they return count as nothing. An object of the
// repository's class is that class when its __enter__ returns self, and unknown otherwise.
func TestPythonWithBindsWhatTheContextManagerEnters(t *testing.T) {
	expect(t, testReach(t, "python",
		"app/__init__.py", "",
		"app/store.py", `class Store:
    def __enter__(self):
        return self

    def __exit__(self, *a):
        pass

    def add(self, x):
        return x


class Session:
    def __enter__(self):
        return make()

    def __exit__(self, *a):
        pass


def make():
    return 1
`,
		"tests/test_with.py", `import httpx

from app.store import Session, Store


async def test_async_client():
    async with httpx.AsyncClient() as c:
        res = await c.get("/ping")
    assert res.json() == {}


def test_open():
    with open("x.txt") as f:
        data = f.read()
    assert data.strip() == ""


def test_store():
    with Store() as s:
        assert s.add(1) == 1


def test_session():
    with Session() as s:
        assert s.query()
`), `test_async_client calls=[] unresolved=0 reads=0 drives=false
test_open calls=[] unresolved=0 reads=0 drives=false
test_session calls=[app/store.Session×1] unresolved=1 reads=0 drives=false
test_store calls=[app/store.Store×1 app/store.Store.add×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// Design "Kinds of values in tests": the parameter of the lambda of use, let or also, it unless it is
// named, is what the receiver is, and what use or let returns is what the lambda's last statement
// is. An object of an outside class, and what its methods return, count as nothing.
func TestKotlinScopeFunctionsGiveTheirLambdaTheReceiver(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Store.kt", "package acme\n\nclass Store {\n    fun add(x: Int) = x\n}\n",
		"src/test/kotlin/acme/UseTest.kt", `package acme

import java.io.File
import kotlin.test.Test

class UseTest {
    @Test
    fun useIt() {
        val text = File("x.txt").bufferedReader().use { it.readText() }
        text.isEmpty()
    }

    @Test
    fun letNamed() {
        File("x.txt").let { f -> f.name.length }
    }

    @Test
    fun alsoStore() {
        Store().also { it.add(1) }
    }
}
`), `UseTest.alsoStore calls=[acme.Store×1 acme.Store.add×1] unresolved=0 reads=0 drives=false
UseTest.letNamed calls=[] unresolved=0 reads=0 drives=false
UseTest.useIt calls=[] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// Design "Kinds of values in tests": the parameter of a scope function's lambda is bound only inside
// the lambda, so a helper the test calls cannot change what a local of the test of the same name
// is. A call on a value that is not of the product's class, which names a top-level function of the
// product the file sees, is a call of that extension function.
func TestKotlinScopeLambdaParametersStayInTheLambda(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Lib.kt", "package acme\n\nfun <T> List<T>.awaitItem(): T = first()\n",
		"src/test/kotlin/acme/Util.kt", "package acme\n\nfun <T> channelOf(vararg items: T): List<T> = mutableListOf<T>().also { channel -> channel.addAll(items) }\n",
		"src/test/kotlin/acme/ChannelTest.kt", `package acme

import kotlin.test.Test

class ChannelTest {
    @Test
    fun throughHelper() {
        val channel = channelOf(1)
        channel.awaitItem()
    }

    @Test
    fun onOutsideValue() {
        val channel = listOf(1)
        channel.awaitItem()
    }

    @Test
    fun onHelperResult() {
        channelOf(1).awaitItem()
    }

    @Test
    fun otherName() {
        val channel = channelOf(1)
        channel.drain()
    }
}
`), `ChannelTest.onHelperResult calls=[acme.awaitItem×1] unresolved=0 reads=0 drives=false
ChannelTest.onOutsideValue calls=[acme.awaitItem×1] unresolved=0 reads=0 drives=false
ChannelTest.otherName calls=[] unresolved=1 reads=0 drives=false
ChannelTest.throughHelper calls=[acme.awaitItem×1] unresolved=0 reads=0 drives=false`)
}
