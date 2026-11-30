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

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Tools that drive the application from outside": test support files that import each
// other are each read once, so a Playwright test through them is still found to drive the
// application. A test that takes no fixture, or only an option or a plain value a base.extend(…)
// declares, does not drive it.
func TestPlaywrightSupportFilesImportingEachOther(t *testing.T) {
	var out []string
	for _, ts := range analyze(t, "typescript", tree(
		"src/app.ts", "export const port = 3000\n",
		"tests/support/base.ts", `import { more } from './more'
import { test as base } from '@playwright/test'
export const test = base.extend<{ adminPage: unknown; host: string; label: string }>({
  adminPage: async ({ page }, use) => { await use(page) },
  host: ['localhost', { option: true }],
  label: 'admin',
})
`,
		"tests/support/more.ts", "import { test } from './base'\nexport const more = 1\n",
		"tests/home.spec.ts", `import { test } from './support/base'

test('admin', async ({ adminPage }) => { await adminPage.reload() })
test('host', async ({ host }) => { expect(host).toBe('localhost') })
test('label', async ({ label }) => { expect(label).toBe('admin') })
test('bare', async () => { expect(1).toBe(1) })
`)).Tests {
		out = append(out, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
	}
	sort.Strings(out)
	expect(t, strings.Join(out, "\n"), "admin drives=true\nbare drives=false\nhost drives=false\nlabel drives=false")
}
