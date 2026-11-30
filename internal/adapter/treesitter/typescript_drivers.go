// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

//go:build cgo

package treesitter

import "strings"

// The tools a TypeScript test drives the application with from outside (docs/design/
// adapters-treesitter.md, "Tools that drive the application from outside"): HTTP test clients, and
// Playwright's fixtures and those made from them.

// bindDriver records the names an import of an HTTP test client binds: import request from
// 'supertest', or import * as request from 'supertest'.
func (tf *tsFile) bindDriver(n *node) {
	if tf.drivers == nil {
		tf.drivers = map[string]bool{}
	}
	walk(n, func(x *node) bool {
		switch x.Kind() {
		case "import_clause":
			if first := x.NamedChild(0); first != nil && first.Kind() == "identifier" {
				tf.drivers[tf.f.text(first)] = true
			}
		case "namespace_import":
			for _, id := range named(x) {
				tf.drivers[tf.f.text(id)] = true
			}
		}
		return true
	})
}

// tsPlaywright is the package of Playwright's test runner, and tsBrowserFixtures the fixtures it
// hands a test that drive the application from outside: a browser page, a browser context, and an
// HTTP client for the application's API.
const tsPlaywright = "@playwright/test"

var tsBrowserFixtures = set("page", "context", "request", "browser")

// playwright reports whether an import of spec takes Playwright's test runner: the package itself,
// or a test support file that takes it, such as fixtures.ts holding base.extend(...), itself or
// through another support file.
func (tf *tsFile) playwright(spec string) bool {
	return tf.r.playwright(tf.f.path, spec, map[string]bool{})
}

// playwright reports whether an import of spec from the file from takes Playwright's test runner.
func (r *typescript) playwright(from, spec string, seen map[string]bool) bool {
	if spec == tsPlaywright {
		return true
	}
	p, kind := r.project.resolve(from, spec)
	sf := r.files[p]
	if kind != tsFound || sf == nil || !sf.support || seen[p] {
		return false
	}
	seen[p] = true
	for _, top := range named(sf.root) {
		if top.Kind() == "import_statement" && r.playwright(p, unquote(sf.field(top, "source")), seen) {
			return true
		}
	}
	return false
}

// receivesBrowser reports whether a test function takes one of Playwright's fixtures that drive
// the application from outside: async ({ page }) => ….
func (tf *tsFile) receivesBrowser(fn *node) bool {
	return tf.browser && takesFixture(tf.f, fn, tf.fixtures)
}

// browserFixtures are the fixtures a file's tests may take that drive the application from outside:
// Playwright's own, and those a base.extend(…) of the file or of a test support file it imports
// declares that take one of them. A file already read, or one hadome does not read, adds nothing to
// what its importer holds: nil. seen guards against files importing each other.
func (r *typescript) browserFixtures(p string, seen map[string]bool) map[string]bool {
	f := r.files[p]
	if f == nil || seen[p] {
		return nil
	}
	seen[p] = true
	out := map[string]bool{}
	for k := range tsBrowserFixtures {
		out[k] = true
	}
	for _, top := range named(f.root) {
		if top.Kind() != "import_statement" {
			continue
		}
		sp, kind := r.project.resolve(p, unquote(f.field(top, "source")))
		if sf := r.files[sp]; kind == tsFound && sf != nil && sf.support {
			for k := range r.browserFixtures(sp, seen) {
				out[k] = true
			}
		}
	}
	for extendFixtures(f, out) {
	}
	return out
}

// extendFixtures adds to fixtures those a base.extend(…) of the file declares that take one of
// them, and reports whether it added any.
func extendFixtures(f *file, fixtures map[string]bool) bool {
	changed := false
	walk(f.root, func(n *node) bool {
		if n.Kind() != "call_expression" || !strings.HasSuffix(f.field(n, "function"), ".extend") {
			return true
		}
		args := arguments(n.ChildByFieldName("arguments"))
		if len(args) == 0 || args[0].Kind() != "object" {
			return true
		}
		for _, pair := range named(args[0]) {
			key := unquote(f.field(pair, "key"))
			if pair.Kind() != "pair" || fixtures[key] {
				continue
			}
			fn := pair.ChildByFieldName("value")
			if fn != nil && fn.Kind() == "array" && fn.NamedChildCount() > 0 {
				fn = fn.NamedChild(0) // [async ({ page }, use) => …, { scope: 'worker' }]
			}
			if fn != nil && takesFixture(f, fn, fixtures) {
				fixtures[key], changed = true, true
			}
		}
		return true
	})
	return changed
}

// takesFixture reports whether a function takes one of the fixtures in its first parameter:
// async ({ page }, use) => ….
func takesFixture(f *file, fn *node, fixtures map[string]bool) bool {
	if !tsFunctions[fn.Kind()] || tsParams(fn) == nil {
		return false // an option's value: baseURL: ['http://localhost', { option: true }]
	}
	params := named(tsParams(fn))
	if len(params) == 0 {
		return false
	}
	found := false
	walk(params[0], func(x *node) bool {
		switch x.Kind() {
		case "shorthand_property_identifier_pattern":
			found = found || fixtures[f.text(x)]
		case "pair_pattern":
			found = found || fixtures[f.field(x, "key")]
			return false
		}
		return true
	})
	return found
}
