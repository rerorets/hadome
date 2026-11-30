// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Java reader
// A field of the test class that holds a method reference of the product, cast or written in
// parentheses, calls that method when the test calls the field's functional method.
func TestJavaWrappedMethodReferencesAreCalledThroughTheField(t *testing.T) {
	expect(t, testReach(t, "java",
		"src/main/java/acme/Store.java", "package acme;\n\npublic final class Store {\n  public static int append(int x) { return x; }\n  public static int remove(int x) { return x; }\n}\n",
		"src/test/java/acme/StoreTest.java", `package acme;

import java.util.function.IntUnaryOperator;
import org.junit.jupiter.api.Test;

class StoreTest {
  static final IntUnaryOperator CAST = (IntUnaryOperator) Store::append;
  static final IntUnaryOperator PAREN = (Store::remove);

  @Test
  void cast() { CAST.applyAsInt(1); }

  @Test
  void paren() { PAREN.applyAsInt(1); }
}
`), `StoreTest.cast calls=[acme.Store.append×1] unresolved=0 reads=1 drives=false
StoreTest.paren calls=[acme.Store.remove×1] unresolved=0 reads=1 drives=false`)
}

// viewpoint: behaviour
// target: the Java reader
// The @MethodSource method runs once with the test, even when it calls itself, and the test can
// still call it by name afterwards: each run is counted once.
func TestJavaMethodSourceRunsOnceAndStaysCallable(t *testing.T) {
	expect(t, testReach(t, "java",
		"src/main/java/acme/Store.java", "package acme;\n\npublic final class Store {\n  public static int append(int x) { return x; }\n}\n",
		"src/test/java/acme/StoreTest.java", `package acme;

import java.util.stream.Stream;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

class StoreTest {
  static Stream<Integer> recursive() {
    if (Store.append(1) > 1) {
      return recursive();
    }
    return Stream.of(1);
  }

  @ParameterizedTest
  @MethodSource("recursive")
  void selfCalling(int x) {}

  static Stream<Integer> cases() {
    Store.append(1);
    return Stream.of(1);
  }

  @ParameterizedTest
  @MethodSource("cases")
  void callsItsSource(int x) {
    cases();
  }
}
`), `StoreTest.callsItsSource calls=[acme.Store.append×2] unresolved=0 reads=0 drives=false
StoreTest.selfCalling calls=[acme.Store.append×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Java reader
// Runtime.exec given one command line splits it at spaces: java on a class of the repository calls
// its main. A command line a shell would read, with a pipe, is not split and calls nothing.
func TestJavaExecCommandLines(t *testing.T) {
	expect(t, testReach(t, "java",
		"src/main/java/acme/Main.java", "package acme;\n\npublic final class Main {\n  public static void main(String[] args) {}\n}\n",
		"src/test/java/acme/MainTest.java", `package acme;

import org.junit.jupiter.api.Test;

class MainTest {
  @Test
  void line() throws Exception { Runtime.getRuntime().exec("java -Xmx1g acme.Main"); }

  @Test
  void shell() throws Exception { Runtime.getRuntime().exec("java acme.Main | cat"); }
}
`), `MainTest.line calls=[acme.Main.main×1] unresolved=0 reads=0 drives=false
MainTest.shell calls=[] unresolved=0 reads=0 drives=false`)
}
