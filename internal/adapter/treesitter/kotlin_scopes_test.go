// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Kotlin reader
// The value of a call of let or use is what the last statement of its lambda is, so a method called
// on a local built that way reaches the product's class the lambda makes. also returns its receiver,
// not its lambda's value, so a local built by also is the receiver's kind.
func TestKotlinLetAndUseResultsAreTheirLambdasValue(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Store.kt", ktStore,
		"src/test/kotlin/acme/ResultTest.kt", `package acme

import org.junit.jupiter.api.Test

class ResultTest {
    @Test
    fun let() {
        val s = "x".let { Store() }
        s.append(1)
    }

    @Test
    fun named() {
        val s = "x".let { name -> name.length; Store() }
        s.append(1)
    }

    @Test
    fun also() {
        val n = "x".also { Store() }
        n.trim()
    }
}
`), `ResultTest.also calls=[acme.Store×1] unresolved=0 reads=0 drives=false
ResultTest.let calls=[acme.Store×1 acme.Store.append×1] unresolved=0 reads=0 drives=false
ResultTest.named calls=[acme.Store×1 acme.Store.append×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// The lambda of let on a receiver of unknown kind is still the test's code: the product's methods
// it calls are the test's calls. What such a let returns is of unknown kind, whatever its lambda's
// last statement is, so a method called on it is a call hadome cannot identify.
func TestKotlinLetOnAnUnknownReceiverWalksItsLambda(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Store.kt", ktStore,
		"src/test/kotlin/acme/UnknownTest.kt", `package acme

import org.junit.jupiter.api.Test

class UnknownTest {
    @Test
    fun runs() {
        loader().let { Store().append(1) }
    }

    @Test
    fun result() {
        val s = loader().let { Store() }
        s.append(1)
    }
}
`), `UnknownTest.result calls=[acme.Store×1] unresolved=1 reads=0 drives=false
UnknownTest.runs calls=[acme.Store×1 acme.Store.append×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// A lambda parameter of let that shadows a parameter bound to a table's rows holds the receiver
// only inside the lambda: there, its functional method calls none of the rows, and after the lambda
// the parameter calls its rows again.
func TestKotlinScopeLambdaParameterShadowsRowsOnlyInside(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Box.kt", "package acme\n\nobject Box {\n    fun append(x: Int) = x\n}\n",
		"src/test/kotlin/acme/BoxTest.kt", `package acme

import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.MethodSource

class BoxTest {
    @ParameterizedTest
    @MethodSource("refs")
    fun refs(f: (Int) -> Int) {
        "x".let { f -> f.get(0) }
        f(1)
    }

    companion object {
        @JvmStatic
        fun refs() = listOf(Box::append)
    }
}
`), `BoxTest.refs calls=[acme.Box.append×1] unresolved=0 reads=1 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// The variables a destructuring for loop declares are locals holding the members of what it goes
// through. Over a list of lists of literals they are the language's values, whose methods are no
// unresolved calls. Over a list holding the product's objects their kind is unknown, so a method
// called on one is a call hadome cannot identify.
func TestKotlinDestructuringLoopVariablesAreLocals(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Store.kt", ktStore,
		"src/test/kotlin/acme/LoopTest.kt", `package acme

import org.junit.jupiter.api.Test

class LoopTest {
    @Test
    fun literals() {
        for ((key, value) in listOf(listOf("a", "b"))) {
            key.trim()
            value.toString()
        }
    }

    @Test
    fun stores() {
        for ((name, store) in listOf("a" to Store())) {
            store.append(1)
        }
    }
}
`), `LoopTest.literals calls=[] unresolved=0 reads=0 drives=false
LoopTest.stores calls=[acme.Store×2] unresolved=1 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// A method of the product extending a type of the language, called on a value written in
// parentheses or with as rather than by a name, is a call of that extension.
func TestKotlinExtensionCalledOnAWrittenValue(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Text.kt", "package acme\n\nfun String.shout(): String = uppercase()\n",
		"src/test/kotlin/acme/TextTest.kt", `package acme

import org.junit.jupiter.api.Test

class TextTest {
    @Test
    fun cast() {
        ("x" as String).shout()
    }
}
`), `TextTest.cast calls=[acme.shout×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// A property of the test class that holds a reference to the product's method, written as it is or
// cast with as, calls that method when the test calls the property.
func TestKotlinPropertyReferencesAreCalledThroughTheProperty(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Box.kt", "package acme\n\nobject Box {\n    fun append(x: Int) = x\n    fun remove(x: Int) = x\n}\n",
		"src/test/kotlin/acme/BoxTest.kt", `package acme

import kotlin.reflect.KFunction1
import org.junit.jupiter.api.Test

class BoxTest {
    private val add = Box::append
    private val drop = Box::remove as KFunction1<Int, Int>

    @Test
    fun plain() { add(1) }

    @Test
    fun cast() { drop(1) }
}
`), `BoxTest.cast calls=[acme.Box.remove×1] unresolved=0 reads=1 drives=false
BoxTest.plain calls=[acme.Box.append×1] unresolved=0 reads=1 drives=false`)
}

// viewpoint: behaviour
// target: the Kotlin reader
// A property of the test class that holds a reference to a top-level function of the product,
// written ::append, calls that function when the test calls the property.
func TestKotlinPropertyReferencesToTopLevelFunctions(t *testing.T) {
	expect(t, testReach(t, "kotlin",
		"src/main/kotlin/acme/Store.kt", "package acme\n\nfun append(x: Int) = x\n",
		"src/test/kotlin/acme/StoreTest.kt", `package acme

import org.junit.jupiter.api.Test

class StoreTest {
    private val add = ::append

    @Test
    fun plain() { add(1) }
}
`), `StoreTest.plain calls=[acme.append×1] unresolved=0 reads=1 drives=false`)
}
