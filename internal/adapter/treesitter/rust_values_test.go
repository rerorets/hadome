// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "testing"

// viewpoint: behaviour
// target: the Rust reader
// Design "Parameterized tables": a loop over a vec![] written in place, or over a constant of the
// module naming functions, binds its variable to every function named there, the last one
// included, and a call in the loop counts twice. The functions named are reads, and so is the
// constant where the loop names it. A let that declares the same name again hides the rows, so
// calling it calls none of them.
func TestRustLoopsBindTheFunctionsTheirValuesName(t *testing.T) {
	expect(t, testReach(t, "rust",
		"Cargo.toml", "[package]\nname = \"acme\"\n",
		"src/lib.rs", "pub fn append(x: i32) -> i32 { x }\npub fn remove(x: i32) -> i32 { x }\n",
		"tests/loops.rs", `use acme::{append, remove};

const FNS: [fn(i32) -> i32; 2] = [append, remove];

#[test]
fn over_vec() {
    for f in vec![append, remove] {
        f(1);
    }
}

#[test]
fn over_const() {
    for f in FNS {
        f(1);
    }
}

#[test]
fn hidden() {
    for f in FNS {
        let f = |x: i32| x;
        f(1);
    }
}
`), `hidden calls=[] unresolved=0 reads=3 drives=false
over_const calls=[src.append×2 src.remove×2] unresolved=0 reads=3 drives=false
over_vec calls=[src.append×2 src.remove×2] unresolved=0 reads=2 drives=false`)
}

// viewpoint: behaviour
// target: the Rust reader
// Design "Parameterized tables": rstest's #[case(…)] binds only the parameters marked #[case], in
// order, past fixtures before and between them; a case's last input before its => is bound too.
func TestRustCasesSkipFixtureParameters(t *testing.T) {
	expect(t, testReach(t, "rust",
		"Cargo.toml", "[package]\nname = \"acme\"\n",
		"src/lib.rs", "pub fn append(x: i32) -> i32 { x }\npub fn remove(x: i32) -> i32 { x }\n",
		"tests/cases.rs", `use acme::{append, remove};
use rstest::rstest;
use test_case::test_case;

#[rstest]
#[case(append, remove)]
fn mixed(n: i32, #[case] f: fn(i32) -> i32, m: i32, #[case] g: fn(i32) -> i32) {
    f(n);
    g(m);
}

#[test_case(1, remove => 1)]
fn last_input(n: i32, f: fn(i32) -> i32) -> i32 {
    f(n)
}
`), `last_input calls=[src.remove×1] unresolved=0 reads=1 drives=false
mixed calls=[src.append×1 src.remove×1] unresolved=0 reads=2 drives=false`)
}

// viewpoint: behaviour
// target: the Rust reader
// Design "What a test takes from outside its body": a static of the module that a test uses runs
// its initial value for the test. Constants whose values name each other do not compile; reading
// them stops.
func TestRustStaticsRunTheirValue(t *testing.T) {
	expect(t, testReach(t, "rust",
		"Cargo.toml", "[package]\nname = \"acme\"\n",
		"src/lib.rs", "pub fn build() -> i32 { 1 }\n",
		"tests/statics.rs", `use acme::build;

static SHARED: std::sync::LazyLock<i32> = std::sync::LazyLock::new(|| build());

const A: i32 = B + 1;
const B: i32 = A + 1;

#[test]
fn shared() {
    let n = *SHARED;
    assert_eq!(n, 1);
}

#[test]
fn cycle() {
    let n = A;
    assert_eq!(n, 2);
}
`), `cycle calls=[] unresolved=0 reads=0 drives=false
shared calls=[src.build×1] unresolved=0 reads=0 drives=false`)
}

// viewpoint: behaviour
// target: the Rust reader
// Design "Programs in a child process": a call of the crate's own Command type that starts a binary
// of the crate calls that binary's main and nothing else. Given anything that names no binary
// (env!() of another variable, another macro), it is an ordinary call of that function.
func TestRustOwnCommandTypeStartsBinariesOnlyWhenNamed(t *testing.T) {
	expect(t, testReach(t, "rust",
		"Cargo.toml", "[package]\nname = \"acme\"\n",
		"src/lib.rs", "pub struct Command;\n\nimpl Command {\n    pub fn new(s: &str) -> Self { Command }\n    pub fn cargo_bin(s: &str) -> Self { Command }\n}\n",
		"src/bin/tool.rs", "fn main() {}\n",
		"tests/cli.rs", `use acme::Command;

#[test]
fn env_bin() { let _ = Command::new(env!("CARGO_BIN_EXE_tool")); }

#[test]
fn macro_bin() { let _ = Command::new(cargo_bin!("tool")); }

#[test]
fn literal_bin() { let _ = Command::cargo_bin("tool"); }

#[test]
fn other_env() { let _ = Command::new(env!("HOME")); }

#[test]
fn other_macro() { let _ = Command::new(concat!("a", "b")); }
`), `env_bin calls=[src/bin/tool.main×1] unresolved=0 reads=0 drives=false
literal_bin calls=[src/bin/tool.main×1] unresolved=0 reads=0 drives=false
macro_bin calls=[src/bin/tool.main×1] unresolved=0 reads=0 drives=false
other_env calls=[src.Command.new×1] unresolved=0 reads=0 drives=false
other_macro calls=[src.Command.new×1] unresolved=0 reads=0 drives=false`)
}
