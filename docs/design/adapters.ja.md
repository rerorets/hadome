# 言語のアダプタ

## 責務

言語のアダプタは1つのバージョンのファイルを**解析結果**（コードでは `facts`）に変えます。解析結果とは、ルールが言語を知らずに使える情報です。例: ルールが使うのは「どのテストが時刻を読んでいるか」という解析結果です。それが Go では `time.Now()`、Python では `datetime.now()`、Kotlin では `Instant.now()` であることは、アダプタが知っています。

すること:

- どのファイルが自分の言語のものかを見分けます。各ファイルの役割（ソース、テスト、生成物）も見分けます
- コメント、シンボル、import、テストを、言語に依らない解析結果として取り出します
- 言語ごとの API を、言語に依らない**危険の分類**（時刻、sleep、モック、常に真の assert）に置き換えます
- テストのスキップを、理由と条件と一緒に取り出します
- 何かを特定できなかったときは、推測せずに、特定できなかったと報告します

しないこと:

- 判定すること。違反かどうかはルールが決めます
- コードを実行すること、プロジェクトをビルドすること、言語のツールチェーン（`go`、`node`、`python`、`cargo`、`javac`、`kotlinc`）を呼ぶこと。hadome を、それらが無くても動く1つのバイナリにしておくためです
- 例外コメントを読み取ること。アダプタはコメントを渡すだけで、その中の `gate:allow` はエンジンが見つけます。この実装は全言語で1つです。コメントには始まりの行と終わりの行（`EndLine`）を付けます。エンジンは終わりの行を使って、例外コメントがファイルの先頭にあるかを見分けます

## 解析結果

```mermaid
classDiagram
  class Analysis {
    +Files []File
    +Comments []Comment
    +Symbols []Symbol
    +Imports []Import
    +Tests []Test
    +Entries []Entry
  }
  class File {
    +Path string
    +Language string
    +Role Role
    +Lines int
    +Unit string
    +UnitPath string
    +Unread bool
    +Build string
    +Calls []string
    +Through []string
    +CallAt map[string]int
  }
  class Comment {
    +Path string
    +Line int
    +EndLine int
    +Text string
    +Directive bool
  }
  class Symbol {
    +ID string
    +Kind SymbolKind
    +Path string
    +Line int
    +EndLine int
    +Exported bool
    +Doc bool
    +DocElsewhere bool
    +Scoped bool
    +Params int
    +Complexity int
    +Nested []Nested
    +Methods int
    +Calls []string
    +Through []string
    +Supertypes []string
    +Unfollowed int
    +CallAt map[string]int
    +Units []string
    +IO bool
  }
  class Entry {
    +Path string
    +Line int
    +Symbol string
    +Calls []string
    +CallAt map[string]int
  }
  class Nested {
    +Line int
    +Complexity int
  }
  class Import {
    +Path string
    +Line int
    +FromUnit string
    +ToUnit string
    +Internal bool
    +IO bool
    +Unknown bool
    +Unread bool
    +Text string
    +Global bool
  }
  class Test {
    +Name string
    +Path string
    +Line int
    +Declared map~string,[]string~
    +Calls []Call
    +Unresolved int
    +Reads int
    +Drives bool
    +CallsSupport bool
    +TestsSupport bool
    +Asserts int
    +AssertsUnknown bool
    +Body string
    +Hazards []Hazard
    +Skip Skip
  }
  class Call {
    +Target string
    +Times int
    +Scopes int
  }
  class Hazard {
    +Category HazardCategory
    +Path string
    +Line int
    +Evidence string
    +FileWide bool
  }
  class Skip {
    +Skipped bool
    +Conditional bool
    +Reason string
    +Line int
  }
  class Language {
    <<interface>>
    +Name() string
    +Claims(path) bool
    +Analyze(v Version, c Config, paths []string) (*Analysis, error)
  }
  Analysis --> File
  Analysis --> Comment
  Analysis --> Symbol
  Symbol --> Nested
  Analysis --> Entry
  Analysis --> Import
  Analysis --> Test
  Test --> Call
  Test --> Hazard
  Test --> Skip
  Language ..> Analysis : 受け持ったファイルの解析結果を返す
```

`Symbol.Calls`・`Units`・`IO` と `Analysis.Entries` は、関数が入出力に届くかと、やり直されうる入口から届くかを決めるための解析結果です。関数を持つ言語のアダプタはすべて、関数とメソッドについてこれを埋めます。`Calls` は本体から呼ぶリポジトリの関数の ID、`Units` は本体が値を使うリポジトリのユニット、`IO` は本体が入出力をするものを直接使うことです。読み方は [suggest.ja.md](suggest.ja.md) の「`idempotent` の条件」にあります。

`Symbol.Through`・`Supertypes`・`Unfollowed`・`Asserted`・`CallAt` は、呼び出しの図（`deps/call-not-in-diagram`）のための解析結果です。`Through` はインターフェースなど値の宣言した型を通した呼び出し、`Supertypes` は型が実装・継承するリポジトリの型、`Unfollowed` は型が分からない値の呼び出しの数、`Asserted` は型を問うて取り出した値でだけ呼ぶ呼び出し、`CallAt` は `Calls` と `Through` の ID ごとの最初の呼び出しの行です。`Entry.Asserted` と `Entry.CallAt` も同じです。`File.Calls`・`File.Through`・`File.Asserted`・`File.CallAt` は、関数とメソッドの本体の外のコードの同じ解析結果です。`Calls` には入れず、`Calls` を読む仕組みの結果は変えません。言語ごとの読み方は、[rules-deps.ja.md](rules-deps.ja.md) の「呼び出しの解析結果」にあります。

### ファイルと役割

| 役割 | 意味 | 決め方 |
|---|---|---|
| `source` | 製品のコード | 既定 |
| `test` | テストのコード | 言語の慣習（下表）、または設定の `files.tests` の glob |
| `generated` | 生成されたコード。大きさとコメントのルールは飛ばします | 標準のヘッダ（Go の `Code generated … DO NOT EDIT.` など）、または設定の `files.generated` の glob |
| `other` | hadome が知らない言語、またはコードでないもの | それでも一覧には載せ、ファイル単位のルールから見えるようにします |

読まないディレクトリ:

- 次のディレクトリの下は、一覧に載せず、読みません。依存のコピー、ビルドの出力、ツールの作業場所で、製品のコードではないからです
  - `vendor`、`node_modules`、`testdata`、`target`、`build`、`dist`、`__pycache__`
  - `.` で始まるもの。例: `.git`
- 読まないディレクトリの中を名指す import は、行き先の分からない import として扱います（後述の「行き先の分からない import」）
- `_` で始まるディレクトリは読みます。フレームワークが製品のコードやテストを置く場所だからです。例: jest の `__tests__`、Next.js の `_components`、Python の `_internal`
- Go だけは、`_` で始まるディレクトリの下の `.go` ファイルを役割 `other` で載せます。go コマンドがそこをパッケージとして扱わず、テストも動かさないためです

テストのファイルの慣習:

| 言語 | テストのファイル |
|---|---|
| Go | `*_test.go`、テストの補助のパッケージ（下の注） |
| TypeScript | `*.test.ts(x)`、`*.spec.ts(x)`、`__tests__/` の下のファイル、テストの補助のファイル（`test/` の下など。[adapters-treesitter.ja.md](adapters-treesitter.ja.md)） |
| Python | `test_*.py`、`*_test.py`、テストの補助のファイル（`conftest.py`、`tests/` の下など。[adapters-treesitter.ja.md](adapters-treesitter.ja.md)） |
| Rust | 任意のファイル内の `#[cfg(test)]` モジュール、`tests/`・`benches/` の下のファイル |
| Java | `src/` の下の、名前に test を含むディレクトリ（`src/test/` など）と、`src/` の下に無い `test/`・`test@…/`（Kotlin Multiplatform の `jvm/test/` など）のファイル |
| Kotlin | Java と同じ |
| Terraform | `*.tftest.hcl`（[adapters-iac.ja.md](adapters-iac.ja.md)） |
| Ansible | `molecule/<シナリオ>/` の下のファイル（[adapters-iac.ja.md](adapters-iac.ja.md)） |
| SQL | テストの補助のディレクトリの下の `*.sql`（[adapters-sql.ja.md](adapters-sql.ja.md)） |

慣習から外れた配置のリポジトリのために、設定で役割を足せます。

- `files.tests` の glob に合うファイルは、言語の慣習に合わなくてもテストのファイルとして読みます
  - Go のファイルには当てません。Go のテストかどうかはコンパイラが `_test.go` で決めるので、hadome が変えると実際のビルドと食い違うためです
  - Terraform と Ansible のファイルにも当てません（[adapters-iac.ja.md](adapters-iac.ja.md)）
- `files.generated` の glob に合うファイルは、ヘッダが無くても生成されたコードとして扱います
- 両方に合うファイルは生成されたコードになります
- glob の書き方は設定の `gates` に書くゲートの `paths` と同じです。例: `**` は任意の深さのディレクトリに合います
- `files.product` の glob に合うファイルは、テストの補助のファイルにしません。製品のコードとして読みます
  - 外すのは、ディレクトリや名前から既定で決まるテストの補助の役割だけです。例: `e2e/server/` の下に、テストの相手として動かす製品のサーバを置くリポジトリ
  - 慣習で決まるテストのファイル（`*_test.go`、`*.test.ts`、`__tests__/` の下、`test_*.py` など）と、`files.tests` に合うファイルは、テストのファイルのままです
  - 対象になるのは、テストの補助のファイルを持つ TypeScript・Python・Go のファイルです
- `files.product` を除き、glob は役割を足すだけです。慣習やヘッダで決まった役割を外すことはできません
- 役割を決めてから、言語がファイルを読みます。テストのファイルかどうかで、読み取る解析結果（テストか、シンボルか）が変わるからです

Go のテストの補助のパッケージ:

- 次のパッケージの `_test.go` でないファイルは、テストの補助のファイルとして役割 `test` にします。テストのためだけにあるコードで、製品のコードではないからです
  - 次のディレクトリの下にあるパッケージ: `test/`、`e2e/`、`testutil/`、`testutils/`、`test-utils/`、`test_utils/`、`testhelper/`、`testhelpers/`、`__mocks__/`、`__fixtures__/`。深さは問いません。例: `internal/testutil`、`test/helpers`、`e2e/client`、`worker/e2e/client`
  - `tests/` の下は補助にせず、製品のコードのままにします。TypeScript・Python では補助にするので、ここだけ違います
    - 理由: Go ではディレクトリの名前がパッケージの名前になるので、`tests` という名前の製品のパッケージがあるからです
    - 例: hadome 自身の `internal/rules/tests` は、テストについてのルールを持つ製品のパッケージです
  - `test/` や `e2e/` の下に製品のコードを置くリポジトリは、`files.product` で製品のコードに戻せます。例: テストの相手として動かす製品のサーバを `e2e/server/` に置くなら、`files.product: ["e2e/server/**"]` と書きます
  - 名前が `test` で終わり、`test` の前の部分と同じ名前のパッケージを import するか、その名前のディレクトリの中にあるパッケージ。例: `store` を import する `storetest`、`store/storetest`。標準ライブラリの `httptest`・`fstest` と同じ慣習です
  - `latest` のように、たまたま `test` で終わる名前のパッケージは、前の部分（`la`）のパッケージを import しないので、製品のコードのままです
- 補助のパッケージの関数は、対象にならず、`comments/missing-doc` も求めず、依存関係図にも入りません
- テストが補助のパッケージの関数を呼ぶと、その関数の中までたどります。中の呼び出しは、補助のパッケージ自身の import で解決します。例: `storetest.New(t)` が `store.Open()` を呼ぶなら、`storetest.New(t)` を呼ぶテストは `store.Open` を守ります
  - 補助のパッケージの関数を呼んだテストは、`Test.CallsSupport` を真にします。TypeScript と Python の補助のファイルも同じです（[adapters-treesitter.ja.md](adapters-treesitter.ja.md)）
  - そのテストが補助のパッケージと同じディレクトリにあれば、そのパッケージ自身のテストとして `Test.TestsSupport` も真にします。例: `internal/testutil/zone_test.go` が `testutil.Zone()` を呼ぶとき
  - 補助のパッケージの関数の結果は、宣言した型で読みます。`s := storetest.New(t)` の結果が `*store.Store` なら、`s.Append()` は `store.Store.Append` を呼びます
  - 補助のパッケージで宣言した型のメソッドは、たどりません。呼ぶと未解決と数えます
  - 中の危険（時計、待ち、モック）は、そのテストのものとして、補助のパッケージのファイルの行で報告します

### ユニット（依存のルール向け）

**ユニット**は、依存関係図が箱を描く単位です。言語ごとに自然なユニットがあり、設定でまとめられます。

| 言語 | ユニット |
|---|---|
| Go | パッケージ（ディレクトリ） |
| TypeScript | `tsconfig` のパスの別名を解決した後のディレクトリ |
| Python | パッケージ（モジュールを含むディレクトリ） |
| Rust | クレート内のモジュールのパス |
| Java / Kotlin | パッケージ |
| Terraform | モジュール（ディレクトリ） |
| Ansible | ロール。プレイブックはそのディレクトリ |

| フィールド | 真になるとき |
|---|---|
| `Internal` | import がリポジトリの中を指すとき |
| `IO` | import したユニットが入出力を行うとき。判断はアダプタの `io` の表と、設定が足す項目（`rules.tests.io`）によります |
| `Global` | import ではなく、import せずに使えるグローバルの API で入出力を行うとき。例: TypeScript の `fetch`。`ToUnit` は API の名前で、`IO` も真です。リポジトリのユニットではないので、`Internal` は偽です |

一覧に載るのは、テストでないファイルの import だけです。それがユニット自身の依存だからです。型だけを持ち込む import（TypeScript の `import type` など）は載せません。実行するコードの依存ではないからです。

### 行き先の分からない import

実行するまで行き先の決まらない import があります。こうした import は `Unknown` を真にし、`ToUnit` を空にして一覧に載せます。外部の import として扱って何も言わずに外すと、依存のルールからも純粋さの判断からも見えなくなるからです。

| 言語 | 行き先の分からない import |
|---|---|
| TypeScript | 引数が文字列でない `import(…)`、`require(…)` |
| Python | 引数が文字列でない `importlib.import_module(…)`、`__import__(…)` |
| Java / Kotlin | 引数が文字列でない `Class.forName(…)` |
| Go、Rust | 無い。import はいつも文字列で書く |

引数が文字列なら、ふつうの import と同じく行き先を解決します。

hadome が読まないディレクトリ（前述の「読まないディレクトリ」）の中を名指す import も、行き先の分からない import です。例: `import { client } from '../dist/client'`、`from .build import gen`。

- そのディレクトリのファイルを読まないので、どのユニットに当たるかを決められません
- `Unknown` と `Unread` を真にし、`ToUnit` を空にします。`Text` には指定子を書いたとおりに入れます
- 入出力をする import としては数えません。届く先を読んでいないので、入出力をするかどうかも分からないからです
- 対象は、TypeScript でパスとして解決する指定子（`.` か `/` で始まるもの、`paths` の別名）と、Python の相対 import です
- パスの `..` は `.` で始まりますが、読まないディレクトリに数えません。リポジトリの外を指す import は、解決できない import です

`unknown/import` は、変更で増えた行き先の分からない import を人の確認（終了コード `3`）に回します。チェックを落とさないのは、行き先を確かめられないものでチェックを落とすことはしないからです。アンカーはファイルと、正規化した呼び出しの文字列です。そのため、import を動かしても新しいものにはなりません。

| ルール | 事例 |
|---|---|
| `unknown/import` | 新しい行き先の分からない import は `3` を返す · base にあるものは返さない · 引数が文字列の動的な import はふつうの import になる · テストのファイルの中のものは返さない · `{{ }}` で名指す Ansible のロールは `3` を返す · 名前で書いたロールは返さない · 読まないディレクトリを名指す新しい import は `3` を返す · base にあるものは返さない · Python の相対 import でも `3` を返す |

行き先の分からない import を持つユニットは、純粋さが `unknown` になります。`unknown` は純粋ではありません（[rules-tests.ja.md](rules-tests.ja.md) の「純粋なユニット」）。そのため、純粋だったユニットに行き先の分からない import が増えると、`unknown/import` と `tests/purity-lost` の両方が人の確認を求めます。前者は import そのものを、後者はユニットが純粋でなくなったことを指します。

### 危険の分類

テストの書き方のルールは API の名前ではなく分類を扱います。各アダプタが自分の言語の API を分類に対応させます。

| 分類 | Go | Python | TypeScript | Java / Kotlin | Rust |
|---|---|---|---|---|---|
| `clock` | `time.Now`、`time.Since` | `datetime.now`、`time.time` | `Date.now`、`new Date()` | `Instant.now`、`LocalDateTime.now`、`System.currentTimeMillis` | `SystemTime::now`、`Instant::now` |
| `sleep` | `time.Sleep` | `time.sleep`、`asyncio.sleep` | `setTimeout` | `Thread.sleep`、`delay` | `thread::sleep` |
| `mock` | モックのライブラリの import | `unittest.mock`、`pytest-mock`、`monkeypatch.setattr` | `jest.mock`、`vi.mock`、`mock.module`、`vi.spyOn` | Mockito、MockK、Quarkus の `@InjectMock` | `mockall` |
| `always-true` | testify の `True(t, true)`、`Equal(t, x, x)` | `assert True` | `expect(true).toBe(true)` | `assertTrue(true)` | `assert!(true)` |

テストの外にあって、ファイルのすべてのテストに効く危険には `FileWide` を付けます。例: TypeScript のファイルの先頭の `vi.mock(…)`、Python・Java・Kotlin・Rust のモックのライブラリの import。`tests/no-mock` が、テストの中のモックと分けて扱うためです（[rules-tests.ja.md](rules-tests.ja.md)）。

スキップ（`t.Skip`、`pytest.skip`、`@Disabled`、`#[ignore]` など）は危険の分類に入れません。`Skip` として、理由と条件と一緒に取り出します。`tests/skip-without-reason` は、理由の無いスキップだけを落とします。

上の表は例で、全体ではありません。

- 全体の表は各アダプタにあります
- 設定で項目を足せます。例: テストが迂回してはいけない製品独自の時刻のラッパー、hadome が知らないモックのライブラリ
- 組み込みの項目を設定で消すことはできません。設定で消せると、設定を書き換えるだけで、人の確認を経ずにルールを効かなくできるからです
- 組み込みの項目が本当に当てはまらない場所には、理由つきの例外を書きます。その例外は人の確認（終了コード `3`）に回ります

### 確かめる呼び出し

`tests/no-assertion`（[rules-tests.ja.md](rules-tests.ja.md)）のために、アダプタはテストごとに確かめる呼び出し（assert）を数えて `Test.Asserts` に入れます。テストのファイルの中のヘルパーを通したものも数えます。

| 言語 | assert とみなすもの（例） |
|---|---|
| Go | テストの道具の `Error`・`Errorf`・`Fatal`・`Fatalf`・`Fail`・`FailNow`、testify の `assert` と `require`、testify の suite の確かめ（`s.Equal(…)`、`s.Require().…`） |
| Python | `assert` 文、`self.assert…`、`pytest.raises`、`pytest.fail` |
| TypeScript | matcher を呼ぶ `expect(…)`（`expect(x).toBe(1)`、`expect(x).not.toBe(1)`）、chai の `expect(x).to.…`、`assert` と `assert.…`。`expect(x)` だけのものと、matcher を呼ばないもの（`expect(x).toBeTruthy`）は数えません |
| Java / Kotlin | JUnit の `assert…`・`fail`、AssertJ と Hamcrest の `assertThat`、Mockito の `verify`、MockK の `verify…`・`coVerify…`・`confirmVerified`、kotest の `should…`、REST Assured の `then()` に続く確かめ（`statusCode`・`body` など。本体が `then()` で終わるヘルパーか、戻り値の型を `ValidatableResponse` と宣言したヘルパーに続くものも入る）、Spring MockMvc の `andExpect` |
| Rust | `assert!`・`assert_eq!`・`assert_ne!`・`panic!`、`#[should_panic]` の付いたテスト。`=>` の後の値を確かめる case（`#[test_case(1 => 2)]`）。case ごとに1つと数える |

危険の分類と同じく、この表は例で、全体の表は各アダプタにあります。Go 以外の言語では、名前が `assert`・`expect`・`verify` で始まる関数も assert とみなします。例: `assertEquals`、`assert_called_once`、`expectValid`。ほかのファイルにある確かめるためのヘルパーは、アダプタが中を読めませんが、名前から確かめていると分かるからです。

設定の `rules.tests.assertions` で項目を足せます。組み込みの項目は消せません。項目は、テストが呼ぶとおりに書きます（`acme.MustEqual`）。Go では `<import path>.<Name>` と書きます。

テストの道具（Go の `*testing.T`、Python の `self` など）を、アダプタが中を読めない関数に渡したときは、`Test.AssertsUnknown` を真にします。その関数の中で確かめているかもしれないからです。次のときも同じにします。

- Go: `t.Run` に、関数リテラルでもテストのファイルのヘルパーでもない関数を渡す
- Python: テストのクラス自身のメソッド（`self.check(…)`）を呼ぶ

### 製品のコードの値を読む

`tests/guards-nothing` のために、アダプタは、テストが製品のコードの値を呼び出さずに読んだ回数を `Test.Reads` に入れます。テストのファイルの中のヘルパーを通したものも数えます。値が変わればテストの結果も変わり得るので、関数を1つも呼ばないテストでも、製品のコードを確かめていることがあります。例: 埋め込んだ文書が README と同じかを確かめるテスト。

| 言語 | 製品のコードの値とみなすもの（例） |
|---|---|
| Go | パッケージ変数と定数（`store.Limit`、同じパッケージの `limit`）と、呼ばずに値として渡す関数（`sort.Slice(rows, store.Less)`） |
| Python | 製品のコードから import した名前を、呼ばずに式の中で使う（`MAX_ROWS` を比べる、`normalize` を `map` に渡す、`isinstance(x, Store)`） |
| TypeScript | 製品のコードから import した名前を、呼ばずに式の中で使う |
| Java / Kotlin | クラスの静的フィールドと定数（`Store.LIMIT`）、メソッド参照（`Store::normalize`）、Kotlin のトップレベルの `val`、製品のオブジェクトのプロパティ（`cache.ttl`） |
| Rust | 製品のコードの `const`・`static` と、呼ばずに値として渡す関数。マクロの引数に出てくる製品のコードの名前も数える（パーサがマクロの引数を式として読まないので、呼び出しと見分けられない） |

型の位置に出てくる名前は数えません。例: 型注釈、TypeScript の `import type`、ジェネリクスの型引数。型は実行されないので、型にしか製品のコードの名前が出てこないテストは、製品のコードを動かしません。

### 本体の指紋

`tests/duplicate` のために、アダプタはテストの本体の字句の並びから指紋を作り、`Test.Body` に入れます。

- テストの名前、コメント、空白は指紋に入れません
- リテラルは値ごと入れます。入力が1つでも違うテストは、指紋も違います

パラメタ化したテストは入力を本体の外に書きます。そのため、引数と、テストに付いたデコレータやアノテーションも指紋に入れます。パラメタ化したまとまり（`describe.each`、`@pytest.mark.parametrize` を付けたクラス、`@ParameterizedClass`）は、中のテストすべての入力をまとまりの側に書きます。そのため、テストを囲むまとまりの入力も指紋に入れます。

| 言語 | 指紋に入れる範囲 |
|---|---|
| Go | 引数から閉じ括弧まで。Go の字句解析が行末に足すセミコロンは、改行の位置で変わるので入れない |
| Python | デコレータ（`@pytest.mark.parametrize`）から本体の終わりまで。クラスのテストは、クラスのデコレータと、そのクラスで走る `setUp` などと `autouse=True` の fixture の本体も入れる |
| TypeScript | `it("名前", …)` の呼び出しのうち、名前の文字列を除いたもの。囲む `describe` の `beforeEach`・`beforeAll` の本体と `.each` の表、テストが使う外の変数を用意する文も入れる |
| Java / Kotlin | アノテーション（`@ValueSource`）から本体の終わりまで。テストを囲む `@ParameterizedClass` のクラスのアノテーションも入れる |
| Rust | 関数の前の属性（`#[case(1)]`、`#[test_case(1)]`）から本体の終わりまで |

テストの名前は、テストの本体の外の注釈や引数にも書けます。名前だけを付けるものは、テストの名前と同じく指紋に入れません。名前だけを付けるものとは、変えても、取り除いても、テストが動かすものと確かめるものが変わらないものです。テストを動かす回、入力、時間の上限、どの実行に含めるかを変えるものは、名前を付けるものではありません。

| 言語 | 指紋に入れない、名前だけを付けるもの |
|---|---|
| Java / Kotlin | `@DisplayName`。`@ParameterizedTest`・`@RepeatedTest`・`@ParameterizedClass` の `name` の要素（`@ParameterizedTest(name = "{0}")` は `@ParameterizedTest` と同じ） |
| Python | `@pytest.mark.parametrize` の `ids=` の引数。`pytest.param` の `id=` の引数 |
| Rust | rstest の case の説明（`#[case::small(1)]` の `::small`）。test-case の case の説明（`#[test_case(1 ; "small")]` の `; "small"`） |

次のものは、名前ではなくテストの動き方を変えるので、指紋に入れます。

- 入力（`@ValueSource`、`@pytest.mark.parametrize` の値、`#[case(1)]`、`#[test_case(1)]`）
- 回数（`@RepeatedTest` の `value`）
- 時間の上限（`@Timeout`、`@pytest.mark.timeout`）
- どの実行に含めるかを決めるタグ（`@Tag`、`@pytest.mark.slow`）

Python と TypeScript では、テストの前に走る準備も指紋に入れます。本体が同じでも、準備が違えば別のものを確かめているからです。例: 同じファイルの `TestA` と `TestB` が、同じ本体のテストを持ち、`setUp` で別のものを作るとき。別の `describe` の中で、同じ本体のテストが、それぞれの `describe` の `const KEYS = …` を使うとき。 TypeScript で外の変数にモジュールを読み込む文（`const { add } = require('./calc')`、`beforeAll` の `x = (await import('./m')).default`）も、その変数を使うテストの準備として指紋に入れます。読み込むモジュールが違えば、別のものを確かめているからです。

### ビルドの条件

`File.Build` は Go のファイルがビルドされる条件です。`//go:build` の行の式に、ファイル名の接尾辞（`_linux`・`_windows_amd64` などの GOOS と GOARCH、`_test` は除く）を `&&` でつないだものです。条件の無いファイルと、Go 以外のファイルでは空です。

2つのファイルが一緒にビルドされうるのは、両方の条件を同時に満たすタグの組があるときです。

- GOOS の値どうし（`linux` と `windows` など）と、GOARCH の値どうしは、同時に真になりません
- そのほかのタグ（`cgo`・`unix`・リポジトリが決めたタグ）は、真か偽かを自由に選べます
- 条件に出てくるタグが多すぎて組を試しきれないとき（12 個を超えるとき）は、一緒にビルドされうるとみなします。みなしが外れても、名前を今までどおりに読むだけだからです
- 式を読めないときも、一緒にビルドされうるとみなします

読み手が条件を見るのは、名前の候補を絞るときと、mutate が壊す関数を選ぶとき（[mutation.ja.md](mutation.ja.md) の「壊す場所」）だけです。どの環境でビルドするかを推測することはしません。

### テストが守るもの

人がテストを分類することはありません。テストが守るものの大部分は、機械が割り出します。宣言する少しの部分は、テストを書く者（たいていはエージェント）が書きます。

| 部分 | 誰が与えるか | どうやって |
|---|---|---|
| 対象（テストが動かす入口） | アダプタが推定する | テストの本体がテストでないコードで呼んでいる関数とメソッド。公開していないものも、テストから呼べれば対象になる（例: Go の同じパッケージのテストが呼ぶ `limiter.batch`）。それぞれを `Call` として、何回呼ばれるか、いくつの異なるスコープ（利用者やテナントが入る引数。どちらも [rules-tests.ja.md](rules-tests.ja.md) で定義）で呼ばれるかと一緒に持つ。呼び出し先を特定できないとき（型の分からない値のメソッド、何を入れたか読めない関数の変数、読めなかったパッケージの関数など）は `unknown` になる。宣言が推定を上書きするのは、推定が誤っているときだけ |
| 観点 | 宣言しない | 推定が難しく、書く手間も大きい。推定した対象の集合が守る範囲になる |
| 不変条件との紐付け | 大部分はテストの呼び出しの形から推定する。製品固有の不変条件と、形を持たない型についてだけ、テストの作者が1行書く | doc コメントの `guards: <invariant>` |

```go
// guards: durable store.Save
func TestSavedRowsSurviveRestart(t *testing.T) {
```

アダプタは doc コメントから `key: value` の行（小文字のキー、コロン、値）を集めて `Declared` に入れるだけです。

- 1行で1項目とし、空白は正規化します
- doc コメントはテストの直前の行で終わるコメントの並びです
- Rust の属性、Java と Kotlin のアノテーション、Python のデコレータは、コメントとテストの間にあってかまいません
- Python では docstring も doc コメントとして読みます
- 空行で離れたコメントは読みません

アダプタは、どんなキーがあるかを知りません。キーの意味は、そのキーを読むルールが決めます（`guards` は [rules-tests.ja.md](rules-tests.ja.md)）。

### テストが本体の外から受け取るもの

テストは本体の外に書いたものを通しても製品のコードを動かします。例: ファイルの直下の `make = Store.make`、パラメタ化の表の行、ブラウザ、子プロセスで動かすスクリプト。アダプタはどの言語でも次の決まりで読みます。言語ごとの書き方は、Go は下の「各言語の読み方」に、ほかの言語は [adapters-treesitter.ja.md](adapters-treesitter.ja.md) の「テスト」にあります。

解析結果の形は変えません。どれも `Test.Calls`・`Reads`・`Unresolved`・`Drives` に入ります。

| 書き方 | 読み方 |
|---|---|
| **ファイルの直下の値**（`make = Store.make`、`FNS = [append, remove]`、`shared = create_store()`） | 製品の関数を呼ばずに名指す値は、その関数の別名です。呼べばその関数を呼んだと数え（`Calls`）、呼ばずに使えば読んだと数えます（`Reads`）。製品の関数の並びから要素を取り出して呼ぶと、並びのすべての関数を呼んだと数えます。製品のコードを呼ぶ値は、その呼び出しを、値を使うテストの呼び出しに1回だけ数えます。製品の値を使う値（`LIMIT = store.MAX`）は、値を使うテストが読んだと数えます |
| **パラメタ化の表** | 表はテストと一緒に動くので、表の中の呼び出しは、関数リテラルの中のものも、テストの呼び出しに数えます。製品の関数の参照が入る引数を呼ぶと、全行の関数を呼んだと数えます。呼ばなければ読んだと数えます。関数リテラルが入る引数を呼んでも、未解決には数えません。中の呼び出しは数えてあるからです。表が変数で、その値が直接書いた表なら、直接書いたときと同じに読みます。読めない表（関数で作る表、内包表記など）の引数を呼ぶと、未解決に数えます |
| **アプリを外から動かす道具**（ブラウザ、HTTP のテストのクライアント） | 道具でアプリを動かすテストは `Test.Drives` を真にします。こうしたテストは `tests/guards-nothing` にならず、関数を守るテストとしても数えません（[rules-tests.ja.md](rules-tests.ja.md)） |
| **子プロセスで動かすリポジトリのプログラム** | リポジトリの言語を動かすプログラム（`node`、`python`、`go run`、`java`、Cargo が作るバイナリ）に、リテラルで書いたリポジトリのファイルかパッケージを渡す呼び出しは、そのプログラムを呼んだと数えます。Go・Rust・Java・Kotlin では `main` を、TypeScript・JavaScript・Python では、スクリプトの直下のコードが呼ぶ製品の関数（`File.Calls`）を呼んだと数えます。直下のコードが何も呼ばなければ、そのファイルのユニットを呼んだと数えます |

- **数えるテスト**: ファイルの直下の値は、その値を使うテストだけが数えます。宣言したスコープの外のテストは数えません
- **読まない値**: テストの中で同じ名前に代入し直した値と、ファイルの直下で同じ名前に2回代入した値です
- **読めない子プロセス**: リポジトリの言語を動かすプログラムなのに、渡したものがリテラルでないときや、当てはまるファイルが0か2つ以上のときは、未解決に数えます。新しく増えれば終了コード `3` で人が確かめます。git や docker のようなほかのプログラムは、これまでどおり何も数えません
- **設定した危険な呼び出し**: プログラムを起動する呼び出しを `rules.tests.hazards` に足したとき（例: `execSync`）は、その危険な呼び出しとしても、動かすプログラムの呼び出しとしても数えます。どの言語でも同じです
- **入れないもの**
  - リフレクション（Java の `Class.forName`、Python の `getattr(mod, "name")`）。文字列から呼び先を決めるもので、構文から確実に読めないためです
  - シェル越しの起動（`exec("cd x && node a.mjs")`、`shell=True`）。シェルの文法を読むことになるためです。未解決にもしません
  - E2E の URL から画面や API のファイルを引くこと（Next.js の `app/` や `app.get('/path')` から URL の表を作る）。別の大きな機能だからです
- **不変条件**: コードを実行せず、プロセスも起動しません。子プロセスの決まりも起動する呼び出しの引数のリテラルを読むだけです

### 特定できたかどうか

解析結果が止められるかどうかを決めるのは、どう読んだかではなく、アダプタがそれを特定できたかどうかです。

| 状態 | 例 | 扱い |
|---|---|---|
| **特定できた** | コード中の（文字列やコメントの中でない）`Thread.sleep(` · 理由の無い `@Disabled` · 450行のファイル | どの言語でも止められる |
| **特定できない**（`unknown`） | 行き先を解決できない動的な import · 関数の終わりが見つからない珍しい書き方 | 黙って通すことはない。「特定できなかった」と報告する |

`unknown` も base と比べます。

- base に前からある unknown は通します
- unknown を増やす変更は、終了コード `3`（人の確認が要る）を返します
- unknown でチェックを落とすことは無いので、推測でビルドが落ちることはありません
- unknown を黙って通すことも無いので、特定できないものが増えたときは人が確かめます

## 各言語の読み方

| 言語 | 読み方 |
|---|---|
| Go | 標準ライブラリのパーサ（`go/parser`、`go/ast`）。C への依存は無い |
| TypeScript、Python、Rust、Java、Kotlin | tree-sitter の文法 |
| Terraform | Terraform 自身が使う HCL のパーサ（`hashicorp/hcl/v2` の `hclsyntax`）。C への依存は無い |
| Ansible | 設定を読むのと同じ YAML のパーサ（`goccy/go-yaml`）。C への依存は無い |
| SQL | 方言ごとの公開された ANTLR の文法から作った、純粋な Go のパーサ（[adapters-sql.ja.md](adapters-sql.ja.md)） |

Go のテストでは、メソッドを呼んだ値の型を宣言から読みます。型の検査はせず、ほかのモジュールも読みません。次の値の型が分かります。

- コードのパッケージの変数（`store.Default.Validate()`）と、テストのパッケージの変数（`var shared = store.New()`、`var shared *store.Store`）。テストのパッケージの変数は、同じパッケージのほかの `_test.go` で宣言したものも読みます
- 括弧で囲んだ複合リテラル（`(Config{}).Validate()`）
- 関数、メソッド、テストのヘルパーの結果。宣言した結果の型で読みます（`newStore(t).Append()`）。複数の値を返す呼び出しでは、どの変数もそれぞれの結果の型で読みます（`s, q := store.Pair()`）
- range の要素（`for _, s := range stores`）と、宣言した構造体のフィールド（`tc.store.Append()`、`f.w.Drain()`）
- `var c Config` と `:=` で作った変数
- 型を問うて取り出した値（`v.(T)`、型の switch の変数）。問うた型で読みます。型の switch では、型を1つだけ書いた `case` の中ではその型で読み、型を2つ以上書いた `case` と `default` の中では switch した値の型で読みます
- ヘルパーと関数リテラルの引数。宣言した引数の型で読みます（`func check(t *testing.T, s *store.Store)`）
- ヘルパーの引数のうち、インターフェースか、読めない型（`http.Handler` など、ほかのモジュールの型）で宣言したもの。呼んだ側が渡した値の型で読みます。例: `func add(t *testing.T, a Appender)` を `add(t, &store.Store{})` で呼ぶと、`a.Append()` は `Store.Append` の呼び出しです。渡した値の型も分からないときは `unknown` です。インターフェースのメソッドの呼び出しにはしません。インターフェースのメソッドは、それ自体のコードを持たないためです

ビルドの条件（`//go:build` の行と、`_linux.go`・`_amd64.go` のようなファイル名の接尾辞）で分けたファイルに、同じ名前の宣言があることがあります。例: `//go:build cgo` の `languages.go` と `//go:build !cgo` の `unread.go` が、どちらも `Languages()` を宣言しています。名前を読むときは、呼ぶ側のファイルと一緒にビルドされうるファイルの宣言だけを候補にします。

- 例: `//go:build cgo` のテストが呼ぶ `Languages()` は `languages.go` のものです。その結果は `[]*lang` なので、`l.Claims()` は `lang.Claims` の呼び出しになります。`unread.Claims` にはしません
- 一緒にビルドされうるかは、両方の条件を同時に満たすタグの組があるかで決めます（`File.Build`。下の「ビルドの条件」）
- 候補が2つ以上残るときは、パスの順で最初のファイルの宣言を読みます。同じ内容のファイルから、いつも同じ解析結果が得られるようにするためです

メソッド値を入れた変数（`f := s.Append`）を呼ぶと、そのメソッドの呼び出しとして数えます。関数の値（`f := store.Append`）も同じです。

埋め込んだ型から昇格したメソッドは、埋め込んだ型のメソッドの呼び出しとして数えます。例: `*store.Store` を埋め込んだ `wrap.Box` の値で `b.Append()` を呼ぶと、`store.Store.Append` の呼び出しです。テストの外の関数の `Calls` も同じに読みます。

- Go と同じく、浅い段から順に探し、最初に見つかった段のメソッドにします。外側の型が同じ名前のメソッドを持てば、そちらが優先されます
- 読めない型（ほかのモジュールの型、テストのファイルで宣言した型）を埋め込んだ段では、その型もメソッドを持つかもしれないので、それより深い段は探しません。呼び出しは外側の型の名前のまま数えます
- 埋め込んだインターフェースから昇格したメソッドは `unknown` です。インターフェースのメソッドはそれ自体のコードを持たないためです
- テストのファイルで宣言した型の値のメソッドは `unknown` です。テストのファイルのメソッドは読まないので、昇格したメソッドを隠すメソッドがあるか分からないためです

テストのパッケージの変数も上の「テストが本体の外から受け取るもの」の決まりで読みます。

- 関数かメソッドの値を入れた変数（`var build = store.Store{}.Build`）を呼ぶと、その関数を呼んだと数えます。その並び（`var fns = []func(int) int{store.Append, store.Remove}`）から range で取り出して呼ぶと、すべてを呼んだと数えます
- 変数を使うテストは、その初期値を1回だけ変数を宣言したファイルの import で読みます。初期値が呼ぶ製品のコード（`var shared = store.New()`）は、そのテストの呼び出しに数えます

表で書くテスト（table-driven test）は、range で回す複合リテラル（スライス・配列・map）の行から読みます。ローカルの変数でも、テストのパッケージの変数でもかまいません。

- 行のフィールドは、キーか位置で構造体のフィールドに対応させます。`tc.run(1)` は、全行の `run` に入れた関数を呼んだと数えます
- 行に書いた関数リテラルの中の呼び出しは、表を読んだところでテストの呼び出しに数えます。そのフィールドを呼んでも、未解決には数えません
- 関数で作った表は読みません。そのフィールドを呼ぶと、これまでどおり未解決に数えます

playwright-go の `playwright.Run` と chromedp の `chromedp.Run` を呼ぶテストは、ブラウザでアプリを外から動かすテスト（`Test.Drives`）です。

`exec.Command` と `exec.CommandContext` で `go run` か `go build` にパッケージを渡す呼び出しは、そのパッケージの `main` を呼んだと数えます。

- パッケージは、テストのパッケージのディレクトリからの相対パス（`go test` はそこで動くからです）、ファイル、import のパスのどれでも読みます。フラグは飛ばします
- パッケージがリテラルでないときや、リポジトリの `package main` に当たらないときは、未解決に数えます

import した名前はパスの最後の要素から決めます。goimports と同じく、`go-x` と `x-go` は `x`、`gopkg.in/yaml.v3` は `yaml` と読みます。パッケージが宣言する名前はパスに無いからです。

変数は関数ごとに読みます。ヘルパーと関数リテラルの中で宣言した変数と引数は、その外の同じ名前の変数を隠します。関数リテラルの中では、外の関数の変数も読めます（`t.Run("x", func(t *testing.T) { tc.store.Append() })`）。ヘルパーの中では、呼んだテストの変数は読めません。ヘルパーの中の呼び出しは、ヘルパーのファイルの import で読みます。

型が分からない値のメソッドは `unknown` になります。

ほかのモジュールの具体的な型（インターフェースでない型）の値のメソッドは、そのモジュールのコードの呼び出しです。対象にも `unknown` にもしません。標準ライブラリの関数（`strings.ToUpper`）の呼び出しと同じ扱いです。ほかのモジュールは読まないので、次の値だけを具体的な型の値として扱います。

- ポインタの型で宣言した値（`db *sql.DB`、`func open(t *testing.T) *sql.DB`）。インターフェースへのポインタはメソッドを持たないので、メソッドを呼べるポインタの型は具体的な型です
- 複合リテラルで作った値（`&bytes.Buffer{}`）。インターフェースは複合リテラルで作れないためです
- 結果の型を hadome が知っている、データベースのライブラリの関数とメソッドの結果
  - `database/sql`: `sql.Open` の `*sql.DB`、`Begin` の `*sql.Tx`、`Conn` の `*sql.Conn`、`Prepare` の `*sql.Stmt`、`Query` の `*sql.Rows`、`QueryRow` の `*sql.Row` など
  - `sqlx`: `sqlx.Connect` の `*sqlx.DB`、`Beginx` の `*sqlx.Tx` など
  - `pgx`: `pgx.Connect` の `*pgx.Conn`、`pgxpool.New` の `*pgxpool.Pool`、`Acquire` の `*pgxpool.Conn` など

ポインタでない型で宣言した、ほかのモジュールの型の値（`var r io.Reader`）は、インターフェースかもしれないので `unknown` のままです。インターフェースを返す結果（pgx の `conn.Begin` が返す `pgx.Tx` など）も同じです。インターフェースのメソッドは、製品のコードの値が持つメソッドを動かすことがあるためです。

testify の suite では、`suite.Run(t, new(X))` を呼ぶテストが、`X` の `Setup…`・`BeforeTest`・`Test…` のメソッドをたどります。suite の構造体のフィールドは宣言した型で読みます。

パッケージの `TestMain`（`func TestMain(m *testing.M)`）は、そのパッケージのどのテストよりも前に走ります。そのため、`TestMain` が呼ぶ製品のコードは、同じディレクトリのどのテストも呼ぶものと数えます。

- 例: `TestMain` が `db.Open` を呼び、テストが `dbtest.Pool()` だけを使うとき、そのテストの対象には `db.Open` が入ります
- `TestMain` から呼ぶヘルパーと、テストの補助のパッケージの関数も、テストのときと同じにたどります
- `TestMain` の中の `clock` と `sleep` も、各テストの危険とします。時刻を読んだり待ったりすると、どのテストの結果も時刻に左右されるからです
- `TestMain` の中の確かめ、`unknown`、スキップは、テストのものと数えません。テストが何を確かめるかは、テストの本体で決まるからです
- 外部のテストのパッケージ（`package store_test`）の `TestMain` も、同じディレクトリのテストすべてに効きます。どちらのパッケージのテストも、1つのテストのバイナリになるからです

言語をまたいで共有するトークナイザは持ちません。どの言語もその言語のパーサで読みます。

全言語で完全なパーサを使うのは、利用者が得るものを、hadome のビルドのしやすさより優先するためです。利用者が得るものは、正確な関数の範囲、テストの境界、アノテーションと import、少ない `unknown` です。そのために増える手間（tree-sitter のための C への依存、OS とアーキテクチャごとのビルド）は、利用者ではなくリリースの手順で引き受けます。[distribution.ja.md](distribution.ja.md) を参照してください。

それでも `unknown` は残ります。パーサがあっても特定できないもの（Rust のマクロの中身、動的な import）があるからです。

## 不変条件

1. アダプタはコードを実行せず、プロセスを起動せず、ネットワークに触れない
2. 同じ内容のファイルからは、常に同じ解析結果が得られる
3. 文字列リテラルやコメントの中の文字は、コードとして報告しない（そこから危険、import、シンボルは生まれない）
4. どのアダプタも受け持たないファイルも、役割 `other` で一覧に載る
5. 設定は危険の項目を足せるが、組み込みの項目は消せない
6. テストの本体の指紋は、名前、名前だけを付ける注釈と引数、コメント、空白を変えても変わらない。リテラルを1つでも変えると変わる
7. アダプタの値は、バージョンをまたいだ状態を持たない。バージョンをまたいで使い回す結果は、段の結果としてセッションに置く（[analysis-reuse.ja.md](analysis-reuse.ja.md)）

## 意図して入れなかったもの

- すべてのモジュールの仕組みを完全に解決すること（動的な import、Python のパスの操作）。解決できない import は `unknown` として報告する
- 型の情報（呼び出しがファイルをまたいで何に解決されるか）。ルールは構文だけを扱う
- ミューテーションの分析
- この文書と [adapters-iac.ja.md](adapters-iac.ja.md)、[adapters-sql.ja.md](adapters-sql.ja.md) に無い言語
