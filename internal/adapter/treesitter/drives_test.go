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
// target: the Java, Kotlin and TypeScript readers
// A test drives the application when it calls the entry of an HTTP test client its file imports:
// REST Assured's given(), MockMvc's perform(), supertest's request(). A function of the same name
// from anywhere else does not.
func TestHTTPTestClientsDriveTheApplication(t *testing.T) {
	drives := func(name string, files ...string) string {
		var out []string
		for _, ts := range analyze(t, name, tree(files...)).Tests {
			out = append(out, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
		}
		sort.Strings(out)
		return strings.Join(out, "\n")
	}
	t.Run("kotlin", func(t *testing.T) {
		expect(t, drives("kotlin",
			"src/main/kotlin/acme/App.kt", "package acme\n\nclass App\n",
			"src/test/kotlin/acme/AppTest.kt", `package acme

import io.restassured.RestAssured.given
import kotlin.test.Test

class AppTest {
    @Test
    fun robots() { given().get("/robots.txt").then().statusCode(200) }
}
`,
			"src/test/kotlin/acme/OtherTest.kt", `package acme

import kotlin.test.Test

class OtherTest {
    @Test
    fun local() { given() }

    private fun given() {}
}
`), "AppTest.robots drives=true\nOtherTest.local drives=false")
	})
	t.Run("java", func(t *testing.T) {
		expect(t, drives("java",
			"src/main/java/acme/App.java", "package acme;\n\npublic class App {}\n",
			"src/test/java/acme/AppTest.java", `package acme;

import org.junit.jupiter.api.Test;
import org.springframework.test.web.servlet.MockMvc;

class AppTest {
    private MockMvc mvc;

    @Test
    void rows() throws Exception { mvc.perform(get("/rows")).andExpect(status().isOk()); }
}
`), "AppTest.rows drives=true")
	})
	t.Run("typescript", func(t *testing.T) {
		expect(t, drives("typescript",
			"src/app.ts", "export const port = 3000\n",
			"src/app.test.ts", `import request from 'supertest'

it('serves', async () => { await request('http://localhost:3000').get('/rows').expect(200) })
`), "serves drives=true")
	})
	t.Run("playwright", func(t *testing.T) {
		expect(t, drives("typescript",
			"src/app.ts", "export const port = 3000\n",
			"e2e/home.spec.ts", `import { test, expect } from '@playwright/test'

test('opens', async ({ page }) => { await page.goto('/'); await expect(page).toHaveTitle(/x/) })
test('api', async ({ request: api }) => { expect((await api.get('/rows')).ok()).toBe(true) })
test('tabs', async ({ context }, info) => { await context.newPage() })
test('plain', async ({ browserName }) => { expect(browserName).toBeTruthy() })
`,
			"e2e/fixtures.ts", "import { test as base } from '@playwright/test'\nexport const test = base.extend({})\n",
			"e2e/rows.spec.ts", `import { test } from './fixtures'

test('lists', async ({ page }) => { await page.goto('/rows') })
`,
			"src/page.test.ts", `import { test } from 'vitest'
import { port } from './app'

test('own', async ({ page }) => { page.open(port) })
`,
			"test/helpers.ts", "export const test = (name: string, fn: (f: { page: number }) => void) => fn({ page: 1 })\n",
			"src/helped.test.ts", `import { test } from '../test/helpers'

test('helped', ({ page }) => { expect(page).toBe(1) })
`), "api drives=true\nhelped drives=false\nlists drives=true\nopens drives=true\nown drives=false\nplain drives=false\ntabs drives=true")
	})
}

// viewpoint: behaviour
// target: the Python reader
// Design "Tools that drive the application from outside": a test drives the application when it
// takes a fixture of pytest-playwright in a repository whose dependencies name Playwright, calls a
// name imported from Playwright or Selenium, makes Django's or Django REST framework's test client,
// or calls self.client in a test case of a file that imports Django's test client. A parameter named
// page in a repository without Playwright, and a local of a driver's name, do not.
func TestPythonToolsDriveTheApplication(t *testing.T) {
	files := []string{
		"app/__init__.py", "",
		"app/store.py", "def append(x):\n    return x\n",
		"tests/test_web.py", `from django.test import Client, TestCase
from playwright.sync_api import sync_playwright
from rest_framework.test import APIClient
from selenium import webdriver


def test_page(page):
    page.goto("/")


def test_sync():
    with sync_playwright() as p:
        p.chromium.launch()


def test_selenium():
    webdriver.Chrome().get("/")


def test_client():
    assert Client().get("/").status_code == 200


def test_api_client():
    assert APIClient().get("/").status_code == 200


def test_shadowed():
    webdriver = None
    assert webdriver


class PingTests(TestCase):
    def test_ping(self):
        self.client.get("/ping")
`,
	}
	got := func(files ...string) string {
		var out []string
		for _, ts := range analyze(t, "python", tree(files...)).Tests {
			out = append(out, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
		}
		sort.Strings(out)
		return strings.Join(out, "\n")
	}
	expect(t, got(append(files, "requirements-dev.txt", "pytest-playwright==0.5\n")...), `PingTests.test_ping drives=true
test_api_client drives=true
test_client drives=true
test_page drives=true
test_selenium drives=true
test_shadowed drives=false
test_sync drives=true`)
	expect(t, got("app/__init__.py", "", "tests/test_pages.py", "def test_page(page):\n    assert page.number == 1\n"),
		"test_page drives=false")
}

// viewpoint: behaviour
// target: the TypeScript reader
// Design "Tools that drive the application from outside": a Playwright test drives the application
// when it takes the browser fixture, or a fixture a base.extend(…) declares that takes one that
// drives it, in its own file or in a test support file it imports, through as many support files
// and fixtures as there are. A fixture that takes none of them does not.
func TestPlaywrightBrowserAndExtendedFixturesDrive(t *testing.T) {
	var out []string
	for _, ts := range analyze(t, "typescript", tree(
		"src/app.ts", "export const port = 3000\n",
		"e2e/base.ts", `import { test as base, type Page } from '@playwright/test'
export const test = base.extend<{ adminPage: Page; port: number; host: string; label: string }>({
  adminPage: async ({ page }, use) => { await page.goto('/admin'); await use(page) },
  port: async ({}, use) => { await use(3000) },
  host: ['localhost', { option: true }],
  label: 'admin',
})
`,
		"e2e/fixtures.ts", `import { test as base } from './base'
export const test = base.extend<{ operatorPage: unknown; seeded: number }>({
  operatorPage: [async ({ adminPage }, use) => { await use(adminPage) }, { scope: 'test' }],
  seeded: async ({ port }, use) => { await use(port) },
})
`,
		"e2e/home.spec.ts", `import { test } from './fixtures'

test('browser', async ({ browser }) => { await browser.newPage() })
test('operator', async ({ operatorPage }) => { await operatorPage.reload() })
test('seeded', async ({ seeded }) => { expect(seeded).toBe(3000) })
`)).Tests {
		out = append(out, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
	}
	sort.Strings(out)
	expect(t, strings.Join(out, "\n"), "browser drives=true\noperator drives=true\nseeded drives=false")
}

// viewpoint: behaviour
// target: the Rust reader
// Design "Tools that drive the application from outside": a test that calls into thirtyfour or
// fantoccini, by a name it takes from them or by a full path, drives the application from outside.
func TestRustBrowserDriversDriveTheApplication(t *testing.T) {
	var out []string
	for _, ts := range analyze(t, "rust", tree(
		"Cargo.toml", "[package]\nname = \"acme\"\n",
		"src/lib.rs", "pub fn new() -> i32 { 1 }\n",
		"tests/web.rs", `use thirtyfour::prelude::WebDriver;

#[tokio::test]
async fn named() {
    let _ = WebDriver::new("http://localhost:4444", caps).await;
}

#[tokio::test]
async fn full_path() {
    let _ = fantoccini::ClientBuilder::native().connect("http://localhost:4444").await;
}

#[test]
fn own() {
    let _ = acme::new();
}
`)).Tests {
		out = append(out, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
	}
	sort.Strings(out)
	expect(t, strings.Join(out, "\n"), "full_path drives=true\nnamed drives=true\nown drives=false")
}

// viewpoint: behaviour
// target: the Java and Kotlin readers
// Design "Tools that drive the application from outside": a test drives the application when it
// starts Playwright for Java, makes a Selenium driver, opens a page with Selenide, sends a request
// with Spring's TestRestTemplate, or runs Ktor's testApplication, each recognised by the import of
// its package. A class of the same name the file does not import from there does not.
func TestJVMBrowsersAndTestServersDriveTheApplication(t *testing.T) {
	drives := func(lang string, files ...string) string {
		var out []string
		for _, ts := range analyze(t, lang, tree(files...)).Tests {
			out = append(out, fmt.Sprintf("%s drives=%v", ts.Name, ts.Drives))
		}
		sort.Strings(out)
		return strings.Join(out, "\n")
	}
	t.Run("java", func(t *testing.T) {
		expect(t, drives("java",
			"src/main/java/acme/App.java", "package acme;\n\npublic class App {}\n",
			"src/test/java/acme/WebTest.java", `package acme;

import static com.codeborne.selenide.Selenide.open;

import com.microsoft.playwright.Playwright;
import org.junit.jupiter.api.Test;
import org.openqa.selenium.chrome.ChromeDriver;
import org.springframework.boot.test.web.client.TestRestTemplate;

class WebTest {
  private TestRestTemplate rest;

  @Test
  void playwright() { try (Playwright pw = Playwright.create()) { pw.chromium(); } }

  @Test
  void selenium() { new ChromeDriver().get("http://localhost"); }

  @Test
  void selenide() { open("/"); }

  @Test
  void restTemplate() { rest.getForObject("/rows", String.class); }
}
`,
			"src/test/java/acme/PlainTest.java", `package acme;

import org.junit.jupiter.api.Test;

class PlainTest {
  @Test
  void local() { new ChromeDriver(); }
}
`), "PlainTest.local drives=false\nWebTest.playwright drives=true\nWebTest.restTemplate drives=true\nWebTest.selenide drives=true\nWebTest.selenium drives=true")
	})
	t.Run("kotlin", func(t *testing.T) {
		expect(t, drives("kotlin",
			"src/main/kotlin/acme/App.kt", "package acme\n\nclass App\n",
			"src/test/kotlin/acme/KtorTest.kt", `package acme

import io.ktor.client.request.get
import io.ktor.server.testing.testApplication
import kotlin.test.Test

class KtorTest {
    @Test
    fun ping() = testApplication {
        client.get("/ping")
    }
}
`), "KtorTest.ping drives=true")
	})
}
