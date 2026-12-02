# TypeScript、Python、Rust、Java、Kotlin のアダプタ

この文書は [adapters.ja.md](adapters.ja.md) のうち言語ごとの部分です。tree-sitter で読む5言語のそれぞれが、Go のアダプタと同じ解析結果をどう埋めるかを書きます。ルールからその違いは見えません。

## 形

```mermaid
classDiagram
  class Analyzer {
    +Languages []Language
    +Analyze(v Version, c config.Config) (*facts.Analysis, error)
    +AnalyzePair(base Version, baseCfg config.Config, head Version, headCfg config.Config) (*facts.Analysis, *facts.Analysis, error)
  }
  class Language {
    <<interface>>
    +Name() string
    +Claims(path string) bool
    +Analyze(r *reuse.Run, c config.Analysis, paths []string) (*facts.Analysis, error)
  }
  class golang {
    <<package>>
  }
  class treesitter {
    <<package, cgo>>
    +Languages() []*lang
  }
  class lang {
    +name string
    +r reader
    +tables *tables
    +directive func(text string) bool
    +breaks *breaks
    +Mutants(v Version, funcs []facts.Symbol) ([]facts.Mutant, error)
  }
  class reader {
    <<interface>>
    +grammar() *sitter.Language
    +index(v Version, files []*file)
    +imports(f *file, t *tables) []facts.Import
    +symbols(f *file) []facts.Symbol
    +tests(f *file, t *tables) []facts.Test
  }
  Analyzer --> Language
  golang ..|> Language
  treesitter ..> lang : 言語ごとに1つ
  lang ..|> Language
  lang --> reader
```

- **`internal/adapter`**: エンジンが使う解析器のパッケージです。次のことをします
  - バージョンを1回たどり、各ファイルを、最初に受け持つと言った言語に渡します
  - 言語たちの報告をまとめます
  - どの言語も受け持たないファイルを、役割 `other` で一覧に載せます（[adapters.ja.md](adapters.ja.md) の不変条件4）
- **`languages:`**: 設定のこのキーで、ファイルを受け持つ言語を絞れます。省くと全言語が受け持ちます
- **`internal/adapter/treesitter`**: cgo があるときだけビルドされるパッケージです（`//go:build cgo`）。cgo が無いときの `Languages()` は、5言語のファイルを受け持って `Unread` を付ける読み手を返します。そのため、純粋な Go のビルド（[distribution.ja.md](distribution.ja.md)）が5言語のファイルを黙って無視することはありません
- **`lang`**: tree-sitter の木をたどる汎用の読み手は1つだけで、各言語は `lang` で表します。ファイルを受け持つかどうかは拡張子で決めます。`lang` は次のものを持ちます
  - 言語の名前
  - 危険と io の表
  - 読み手（`reader`）。ノードの種類と少しの関数からなり、パスをユニットにどう対応させるか、import をどう解決するか、何でシンボルが公開になるか、テストをどう読むかを決めます

## 構文木

tree-sitter で読んだ木は、読んだ直後に Go のノード（`node`）へ写します。C の木はその場で閉じます。読み手が受け取ってたどるのは、写した木だけです。

- **理由**: 読み手は1つのファイルの木を何度もたどります。コメント、import、シンボル、テスト、文字列を、それぞれ別にたどるからです。C の木のノードを読むたびに cgo を越えると、越えるのにかかる時間が、解析の時間の大きな部分を占めます（大きなリポジトリで CPU 時間の3〜5割）。写しておけば、cgo を越えるのはノード1つにつき写すときの数回だけです
- **責務**: ファイルを tree-sitter で読み、その木を写して、C の木を閉じます。`parseWith` がこれを1か所で受け持ちます
- **やらないこと**: どの文法で読むか、どこを直して読み直すかは決めません。それは `reader` と `repairer` が決めます。写した木から解析結果を取り出すのも、各言語の読み手です

```mermaid
classDiagram
  class parsed {
    +src []byte
    +root *node
    +lifted []*node
  }
  class file {
    +path string
    +src []byte
    +root *node
    +lifted []*node
  }
  class node {
    -kind uint16
    -field uint16
    -named bool
    -childCount uint32
    -index uint32
    -startByte uint32
    -endByte uint32
    -startRow uint32
    -startColumn uint32
    -endRow uint32
    -endColumn uint32
    -parent *node
    -firstChild *node
    -nextSibling *node
    -prevSibling *node
    +Kind() string
    +IsNamed() bool
    +Id() uintptr
    +StartByte() uint
    +EndByte() uint
    +StartPosition() point
    +EndPosition() point
    +Child(i uint) *node
    +ChildCount() uint
    +NamedChild(i uint) *node
    +NamedChildCount() uint
    +ChildByFieldName(name string) *node
    +FieldNameForChild(i uint) string
    +Parent() *node
    +NextSibling() *node
    +PrevSibling() *node
    +NextNamedSibling() *node
    +PrevNamedSibling() *node
  }
  class names {
    <<package var>>
    +kind(g *sitter.Language, symbol uint16) uint16
    +field(g *sitter.Language, fieldID uint16) uint16
    +text(i uint16) string
  }
  class repairer {
    <<interface>>
    +repair(src []byte, root *node) ([]byte, []*node)
  }
  parsed --> node : root と lifted
  parsed ..> file : バージョンごとに1つ
  file --> node : root と lifted
  node --> names : 種類とフィールドの番号
  repairer ..> node
```

- **`node`**: 写したノードです。読み手が使う tree-sitter のノードのメソッドと、同じ名前と同じ意味のメソッドを持ちます。どのメソッドも Go の中で答え、C を呼びません
- **`point`**: 行と桁です。どちらも 0 から数え、桁は tree-sitter と同じくバイトで数えます
- **`names`**: 種類とフィールドの名前の表です。ノードは名前を `uint16` の番号で持ち、表がそれを名前に引きます
- **`parsed`**: 1つのファイルを読んだ結果です。読んだ木の写し（`root`）と、直す読み手が取り除いたノード（`lifted`）を持ちます。Go の外のメモリを持たないので、`Release` を持ちません（[analysis-reuse.ja.md](analysis-reuse.ja.md)）

### 写し方

- **歩き方**: 木1つにつき、tree-sitter のカーソル（`TreeCursor`）で根から深さ優先に1回だけ歩き、出会った順にノードを写します。カーソルを使うのは写すときだけです
- **つなぎ方**: 写したノードは、親、最初の子、次と前の兄弟をポインタで持ちます。`Child(i)` は最初の子から兄弟を i 回たどり、Go の中で答えます
- **配列**: 木1つにつき、ノードの配列を1つだけ割り当てます。大きさは根の `DescendantCount` で先に決めます。写している途中で配列を取り直さないので、ノードのポインタは動きません
- **C を呼ぶ回数**: ノード1つにつき C を呼ぶのは、カーソルを進める呼び出しと、次のものを読む数回だけです
  - 種類の番号（`KindId`）
  - 名前付きかどうか
  - バイトの範囲
  - 始まりと終わりの行と桁
  - フィールドの番号（カーソルの `FieldId`）
- **種類とフィールドの名前**: 5言語の文法から、記号とフィールドの番号を名前に引く表を、起動時に1回だけ作ります。TypeScript と TSX のように、同じ言語でも文法が違えば番号も違うので、表は文法ごとに分けます。誤りのノード（記号 65535）は `ERROR` です
- **見えるノードだけ**: 写すのは、tree-sitter が見せるノードだけです。名前付きのノードも名前なしのノード（`(` や `=` など）も写します。カーソルが歩くノードと同じで、tree-sitter の `Child` が返すノードとも同じです
- **直す読み手**: Kotlin のように木を直す読み手（`repairer`）は、写した木を受け取ります。読み直すたびに新しい木を写します。取り除いたノード（`lifted`）には、前の写しのノードをそのまま入れます。前の写しは、`lifted` がそのノードを指している間は残ります
- **共有**: 写した木は、作ったあと変えません。base と head が同じファイルの `parsed` を共有し、同時に読んでも安全です

### メモリ

C の木を閉じても、写しは C の木より大きいので、最大メモリは増えます。

| 項目 | 見込み |
|---|---|
| ノード1つ | 72 バイト（行と桁を含む） |
| 600 万ノードのバージョンの写し | 約 430MB |
| 最大メモリ | C の木だけで読むときの最大 1.5 倍ほど |

- **見込みの根拠**: Kotlin と TypeScript の大きなリポジトリ（約 600 万ノード）で、64 バイトのノードを測ると最大 1.5 倍でした。ノードは桁のぶん 8 バイト大きいので、それより少し増える見込みです
- **持つ期間**: 写しは、その言語の head の解析が終わるまで持ちます（[analysis-reuse.ja.md](analysis-reuse.ja.md) の `ScopeLanguage`）

## ユニット

ユニットは **ID** と**場所**を持ちます。

- **ID**: import が名指すもの
- **場所**（`File.UnitPath`）: 依存関係図が名指す、リポジトリ内のパス

| 言語 | ユニット | ID | 場所 | シンボルの ID |
|---|---|---|---|---|
| Go | パッケージ | import のパス | ディレクトリ | `<import path>.<Name>` |
| TypeScript | ディレクトリ | そのディレクトリ | そのディレクトリ | `<directory>.<name>`。同じディレクトリの2つ以上のファイルが同じ名前をトップレベルで宣言するときは `<拡張子を除いたファイルのパス>.<name>`（`src/store/a.append`） |
| Python | パッケージ（ディレクトリ） | そのディレクトリ | そのディレクトリ | `<module path>.<name>`。モジュールのパスはファイルのパスから `.py` を除いたもの（`src/app/store.create_post`）で、1つのパッケージの2つのモジュールがぶつからないようにする |
| Rust | モジュール | その場所 | `src/a/b.rs` や `src/a/b/mod.rs` なら `src/a/b`。`lib.rs` と `main.rs` なら `src` | `<location>.<name>` |
| Java、Kotlin | パッケージ | `package` の宣言 | ディレクトリ | `<package>.<Class>.<member>`。Kotlin のトップレベルの関数は `<package>.<name>` |

どのシンボルの ID もユニットのパスの最後の要素と名前で終わります。だから、`store.append` のように設定した対象は、どの言語でもそのシンボルを名指せます（[rules-tests.ja.md](rules-tests.ja.md)）。

TypeScript だけは、ぶつかる名前の ID にファイルのパスを使います。

- **理由**: TypeScript のユニットはディレクトリです。同じディレクトリの2つのファイルが同じ名前を宣言すると、ディレクトリだけの ID では1つの対象にまとまります。そうなると、片方のテストを消しても `tests/scope-shrunk` が出ません
- **範囲**: ファイルのパスを使うのは、ぶつかる名前だけです。ぶつからない名前の ID は `<directory>.<name>` のままです。依存のルールが見るユニットも、ディレクトリのままです
- **テストからの名指し**: テストが import した名前は、import が解決したファイルから宣言したファイルを探して、その ID にします。`export { x } from './a'` と `export * from './a'` はたどります。`export default` は、宣言の名前（`export default function Page` なら `Page`）にします
- **ID が変わるとき**: あとから同じ名前を宣言するファイルが増えると、前からあった方の ID が変わります。base の対象は head に無くなるので、`tests/scope-shrunk` は正当な削除として扱い、落としません

## import

| 言語 | 内部になるとき | 解決 |
|---|---|---|
| TypeScript | 指定子が `.` か `/` で始まる。ファイルに最も近い `tsconfig.json` の別名か `baseUrl` で、リポジトリのファイルに解決できる。リポジトリのパッケージの名前で始まる | 下の「TypeScript の解決」。それ以外は外部のパッケージで、パスの最初の要素（`@scope/name` なら2つ）で名指す |
| Python | モジュールがリポジトリにある（ディレクトリか `.py` ファイルとして、パッケージの根から） | パッケージの根は、ルート、`src/`、`pyproject.toml`・`setup.cfg`・`setup.py` のあるディレクトリ、そのディレクトリの `src/` です。import するファイルを含むディレクトリの根（その `src/` を含む）を、深いディレクトリのものから先に探します。そのあと、残りの根をパスの順に探します。相対 import はファイルのパッケージから解決する。ユニットはモジュールのパッケージ。`b` がモジュールである `from a import b` はモジュールを束縛する |
| Rust | パスが `crate`、`self`、`super`、またはそのファイルのクレートの名前（`Cargo.toml` の `[lib] name`、無ければ `[package] name` の `-` を `_` にしたもの）で始まる。クレートの名前は、`tests/` の結合テストやバイナリがライブラリを呼ぶときに使う | モジュールのファイルである最長の接頭辞に解決し、残りは項目を名指す。下の「Rust の解決」 |
| Java、Kotlin | リポジトリのどれかのファイルがそのパッケージを宣言している | `import a.b.C` はパッケージ `a.b`。`a.b.*` も同じ |

外部の import は名前をそのまま `ToUnit` に持ち、`io` の表と照らし合わせます。

TypeScript で型だけを持ち込む import と export は、import の一覧に載せません。`import type …`、`export type { … } from …`、名前がすべて `type` 付きの `import { type A, type B } from …` の3つです。コンパイルすると消えるので、実行するコードの依存ではないからです。値を1つでも持ち込むものは載せます。例: `import { type A, b } from …`、`import d, { type A } from …`。

Python の `if TYPE_CHECKING:`（`if typing.TYPE_CHECKING:` も）の本体にある import も、同じ理由で載せません。型チェッカーだけが読み、Python は実行しないからです。import の循環を避けるための書き方でもあります。`else` の側と、ほかの条件の下にある import は載せます。

宣言ファイル（`.d.ts`、`.d.mts`、`.d.cts`、`.d.css.ts` のようにほかの種類のファイルを型で書くもの）の import も、import の一覧に載せません。値を持ち込む import も同じです。宣言ファイルは型を書くだけで、実行されないからです。そのため、純粋さにも `deps/` の図の照合にも数えません。例: `src/types/auth.d.ts` が `import { Role } from "pg"` を持っていても、`src/types` は純粋なままです。

### TypeScript の解決

指定子は次の順に試します。

1. `.` か `/` で始まる指定子は、ファイルのパスとして解決します
2. ファイルに最も近い `tsconfig.json` の `paths` の別名に当たれば、その行き先として解決します。行き先が複数あれば順に試します。2つの別名に当たるときは、接頭辞の長い方を使います
3. 同じ `tsconfig.json` に `baseUrl` があり、その下のファイルに解決できれば、それにします
4. リポジトリのどれかの `package.json` の `name` で始まれば、そのパッケージのソースとして解決します。`node_modules` の下の `package.json` は読みません
5. どれにも当たらなければ、外部のパッケージです

パスをファイルにするときは、次の順に試します。

- パスそのもの
- 拡張子（`.ts`、`.tsx`、`.js` など）を足したもの
- `/index.*`
- `.js`・`.mjs`・`.cjs` で終わるパスは、拡張子を `.ts`・`.tsx`・`.mts`・`.cts` に替えたもの。ESM の TypeScript は `./a.js` と書いて `a.ts` を読み込むからです

ユニットは解決したファイルのディレクトリです。

`tsconfig.json` は次のように読みます。

- `extends` をたどります。たどるのは、相対パスと、リポジトリのパッケージの中のファイル（`@acme/tsconfig/base.json`）です。`extends` が配列なら、後のものが前のものを上書きします
- `baseUrl` は、それを書いた設定ファイルの場所から解決します
- `paths` は `baseUrl` から解決します。`baseUrl` が無ければ、`paths` を書いた設定ファイルの場所から解決します
- 最も近い `tsconfig.json` に `paths` が無く、`references` があれば、`paths` を持つ最初の参照先の別名を使います。例: Vite の `tsconfig.app.json`
- コメントと、末尾のカンマは読み飛ばします

リポジトリのパッケージの名前だけの import（`@acme/shared`）は、パッケージのディレクトリの中の次のファイルに、この順で解決します。

1. `src/index.*`
2. `index.*`
3. `exports["."]`、`module`、`main`、`types` が名指すファイル。`dist/`・`lib/`・`build/`・`out/` の下を名指すときは、`src/` の下の同じ名前のソースも試します

`@acme/shared/sub` のようにパスが続くときは、パッケージのディレクトリと、その `src/` の下でパスを解決します。

### Rust の解決

- **モジュール自身**: `use crate::store::{self, Finder}` の `self` は、`store` にモジュール `crate::store` を束縛します
- **子のモジュール**: パスの最初の要素が、そのファイルのモジュールの子のモジュールなら、`self` から始まるパスとして解決します。例: `src/doc/mod.rs` の `use yaml::quote` は `src/doc/yaml` の `quote` です
- **公開し直した名前**: モジュールが宣言していない名前は、そのモジュールの可視性の付いた `use`（`pub use`、`pub(crate) use` など）で探します。名前を挙げたもの、`*`、`as` の別名のどれでも、宣言した場所の項目にたどります。公開し直した先でさらに公開し直していても、8段までたどります
  - 例: `src/doc/mod.rs` に `pub use yaml::quote;` があれば、`crate::doc::quote` は `src/doc/yaml.quote` です
  - 可視性の無い `use` は、そのファイルの中で名前を使うだけなので、公開し直したものとして扱いません
  - たどれない名前は `<モジュール>.<名前>` のままです
- **関数の中の `use`**: 関数の本体の先頭の段にある `use` は、その関数の中だけで名前を束縛します。ファイルの `use` と同じ名前なら、関数の中のものを使います。本体の中のブロック（`if` の中など）の `use` は読みません

### 解決できない import

リポジトリのものに見えるのに、どのファイルにも解決できない import があります。

| 言語 | リポジトリのものに見える import |
|---|---|
| TypeScript | `.` か `/` で始まる。`paths` の別名に当たる。リポジトリのパッケージの名前で始まる |
| Python | 相対 import。最初の要素がパッケージの根の下のパッケージである import（`app` があるときの `app.missing`） |

- テストのファイルがこうした import から取り出した名前を呼ぶと、その呼び出しを未解決（`Test.Unresolved`）と数えます
- 外部のパッケージとして扱って何も数えないと、製品のコードを呼んでいるかもしれないテストが `tests/guards-nothing` で落ちます。特定できないものは、`tests/target-unknown` で人の確認に回します
- テストでないファイルの import は、この扱いにしません。TypeScript では、名指したパスのディレクトリをユニットとする内部の import です。Python では外部の import です
- ただし、hadome が読まないディレクトリ（`dist/`、`build/`、`.generated/` など）の中を名指す import は、行き先の分からない import（`Import.Unknown` と `Import.Unread`）にします。ファイルがあってもなくても同じです。テストのファイルでは、ここから取り出した名前の呼び出しを未解決と数えます（[adapters.ja.md](adapters.ja.md) の「行き先の分からない import」）

## シンボル

| 言語 | 関数とメソッド | 型 | 公開 | doc コメント |
|---|---|---|---|---|
| TypeScript | 関数の宣言、メソッド、`const f = () =>` | クラス、インターフェース、型の別名、enum | 宣言に `export` がある | 直前の `/** */` コメント |
| Python | モジュールの直下とクラスの中の `def` | `class` | 名前が `_` で始まらない | docstring（本体の最初の文が文字列） |
| Rust | `fn` の項目と `impl` のメソッド | `struct`、`enum`、`trait`（インターフェースとして）、`type` | `pub` | 直前の `///` の行 |
| Java | メソッドとコンストラクタ | クラス、インターフェース、enum、record | `public` | 直前の `/** */` コメント |
| Kotlin | トップレベルとクラスの中の `fun` | クラス、インターフェース、object | `private`、`internal`、`protected` でない | 直前の `/** */` コメント。間に引数のあるアノテーションの行（`@Suppress("x")`）がいくつあっても、その上のコメント |

テストだけの領域（Rust の `#[cfg(test)]` モジュール）の中のコードは、製品のコードではなくテストのコードです。循環的複雑度は各言語の次のものを数えます。

- `if`、ループ
- `case` や match の腕（既定の腕は除く）
- `catch`
- `&&`、`||`、三項演算子

入れ子の関数（アロー関数、関数式、ラムダ、クロージャ、入れ子の `def` や `fun`、無名クラスやローカルクラスのメソッド）の中の分岐は、外の関数に足しません。入れ子の関数はそれぞれ別に数え、`Symbol.Nested` に行と複雑度を入れます（[rules-size.ja.md](rules-size.ja.md)）。

## テスト

| 言語 | テストのファイル | テストとは | スキップ | 理由 |
|---|---|---|---|---|
| TypeScript | `*.test.*`、`*.spec.*`、`__tests__/` の下、テストの補助のファイル | 名前と関数を渡す `it` か `test` の呼び出し（下の注） | `.skip`、`xit`、`xtest`、`.todo`、`.fixme`、または `describe.skip`・`xdescribe` の中。一部の場合だけのスキップは `.skipIf(条件)`・`.runIf(条件)` と、Playwright の `test.skip(条件, 説明)`・`test.fixme(条件, 説明)` | スキップの行かその前の行のコメント。Playwright の `test.skip` は条件の後の説明 |
| Python | `test_*.py`、`*_test.py` | モジュールの直下か、テストのクラスの中の、名前が `test` で始まる関数。テストのクラスは、名前が `Test` で始まるクラスと、`unittest.TestCase` を継承するクラス（下の注） | `@pytest.mark.skip`、`@unittest.skip`、`pytest.skip(...)` | `reason` 引数か最初の文字列の引数 |
| Rust | `tests/`・`benches/` の下のファイル。任意のファイル内の `#[cfg(test)]` モジュール | `#[test]`、`#[tokio::test]`、`#[async_std::test]`、`#[sqlx::test]`、`#[test_log::test]`、`#[rstest]`、`#[test_case(…)]`、`#[test_matrix(…)]` の付いた関数（`rstest::rstest` や `test_case::test_case` のように crate の名前を付けたものも） | `#[ignore]`。`#[test_case(… => ignore)]` と `=> inconclusive` の case は動かないので、一部の case なら一部の場合だけのスキップ、すべての case ならスキップ | `#[ignore = "…"]`。`=> ignore["…"]` |
| Java | `src/` の下の、名前に test を含むディレクトリ（`src/test/`、`src/integrationTest/`、`src/jvmTest/` など）。`src/` の下に無い `test/` か `test@…/`（下の注） | `@Test`、`@ParameterizedTest`、`@RepeatedTest`、`@TestFactory`、`@TestTemplate` の付いたメソッド | `@Disabled`、`@Ignore` | アノテーションの文字列の引数 |
| Kotlin | Java と同じ | Java と同じアノテーションの付いた関数 | `@Disabled`、`@Ignore` | アノテーションの文字列の引数 |

Java と Kotlin のテストのディレクトリは、Gradle の `src/test/` のほかに、Kotlin Multiplatform の配置も読みます。

- `src/` の下に無い、`test` という名前か `test@` で始まる名前のディレクトリの下は、テストのファイルです。例: `ktor-client/ktor-client-tests/nonJvm/test/`、`jvm/test/`（ソースは隣の `jvm/src/`）、Amper の `test@jvm/`
- `src/` の下の `test` という名前のディレクトリは、パッケージの名前でありうるので、この決まりでは見ません。例: `src/main/kotlin/com/example/test/` は製品のコードのままです

TypeScript のテストの宣言は、次のように読みます。

- **先に表か条件を渡す形**: `it.each(表)(名前, 関数)`、`` test.each`表`(名前, 関数) ``、`test.concurrent.each`、`describe.each`、`it.skipIf(条件)(名前, 関数)`、`it.runIf(条件)(名前, 関数)` もテストか `describe` です
  - `describe.each` の名前は中のテストの名前に入ります
  - 表はテストと一緒に動くので、表の中の呼び出しもテストの呼び出しに数えます
  - 表の行にリポジトリの関数や部品があれば、コールバックの引数はそれを指します。たとえば `describe.each([[append], [remove]])('%s', (fn) => …)` の中で `fn(1)` を呼ぶテストは、`append` と `remove` の両方を呼ぶと数えます
  - 行が配列なら、引数と位置で対応させます。配列でない行は、1つめの引数に入ります。行がオブジェクトで、引数が分割代入（`({ op }) =>`）なら、キーで対応させます。タグ付きテンプレートの表は対応させません
- **関数の位置**: テストの関数は最後の関数の引数です。vitest は名前と関数の間にオプションを取り（`it(名前, { retry: 2 }, 関数)`）、jest は関数の後にタイムアウトを取るからです。名前の文字列の後に関数の名前を渡したとき（`it('adds', checkAdd)`）は、ファイルの中のその関数をたどります
- **Playwright の条件つきのスキップ**: 関数を渡さない `test.skip(条件, 説明)` と `test.fixme(条件, 説明)` は、テストではありません。テストの中で呼ぶとそのテストを、`describe` の直下で呼ぶとその中のテストを、一部の場合だけスキップします。引数の無い `test.skip()` をテストの中で呼ぶと、そのテストは常にスキップします

Python のテストのクラスは、次のように見分けます。

- unittest は、名前を問わず、`unittest.TestCase` を継承するクラスのテストを集めます。pytest も同じです。そのため、`class StoreTests(unittest.TestCase)` もテストのクラスです
- `TestCase` は、リポジトリで見つからない継承元のうち、名前が `TestCase` で終わるもので見分けます。例: `unittest.TestCase`、`from unittest import TestCase` の `TestCase`、`IsolatedAsyncioTestCase`、Django の `TestCase`
- 継承元をたどった先でも見分けます。例: 同じファイルか import したファイルの `class StoreCase(unittest.TestCase)` を継承する `class OrderTests(StoreCase)`。継承元のたどり方は「危険と io」の「Python の継承元の準備」と同じです
- 名前が `Test` で始まらず、`TestCase` も継承しないクラスの中の関数は、テストではありません

テストが何を呼ぶかは、import した名前と、テストの中で作ったオブジェクトから読みます。言語ごとに、次のものも読みます。

- **Java と Kotlin のフィールド**: テストのクラスのフィールドも読みます
  - コンストラクタで作ったフィールドは、そのクラスとして読みます
  - 初期値の無いフィールド（`lateinit`、注入、コンストラクタのプロパティ）は、宣言した型として読みます
  - モックなど、ほかの方法で作ったフィールドは読みません
  - 各テストの前に走るコードで代入したフィールドは、代入した値を初期値にしたときと同じに読みます。例: `lateinit var store: Store` に `@BeforeEach` で `store = mockk()` を代入すると、宣言した型としては読まず、モックとして扱います。`store = Store()` なら `Store` として読みます。何度か代入していれば、最後の代入で決めます
  - スパイのフィールド（`@Spy`、`@SpyK`、Quarkus の `@InjectSpy`）は、モックに数えたうえで、宣言した型か作ったクラスとして読みます。スパイは包んだオブジェクトの本物のメソッドを動かすので、スパイの上の呼び出しは製品のメソッドの呼び出しです
  - Mockito の `@InjectMocks` のフィールドは、モックに数えず、宣言した型か作ったクラスとして読みます。このフィールドは本物のインスタンスにモックを注入したものなので、その上の呼び出しは製品のメソッドの呼び出しです。`org.mockito.InjectMocks` の import もモックに数えません
  - Kotlin の `companion object` の中のフィールドとヘルパーも、クラスのものと同じに読みます
  - `@Nested` などの内側のクラスのテストは外側のクラスのフィールドとヘルパーも使います
  - Kotlin のテストのクラスがテストのファイルにある別のクラスを継承するとき（`class StoreTest : StoreTestSupport()`）は、継承元のフィールド、ヘルパー、モックのフィールド、各テストの前に走るコードも、そのクラスのものと同じに読みます。継承元が別のクラスを継承していれば、それもたどります
  - 継承元は名前で探します。同じパッケージのものを先に探し、無ければ、その名前のクラスが1つだけのときに使います
  - 継承元のヘルパーの中の名前は継承元のファイルの import で読みます
  - Kotlin のテストのコードの、クラスの外に書いた関数（`fun appendOnce(x: Int) = Store().append(x)`）も、ヘルパーとしてたどります。テストと同じファイルのもの、同じパッケージの別のファイルのもの、import したものが対象です。名前が同じなら、クラスのヘルパーを先に使います。Kotlin がメンバーを先に選ぶからです
- **Kotlin の変数の型**: 次の変数とフィールドも、製品のクラスとして読みます
  - `apply` か `also` で作ったもの（`Queue().apply { limit = 3 }`）。この2つは受け取ったオブジェクトを返すからです
  - enum の定数を入れたもの（`val kind = Kind.DAILY`）。その enum のクラスとして読みます
  - 作ったオブジェクトにそのまま続けた呼び出し（`Store().append(1)`）も、そのクラスのメソッドの呼び出しとして読みます
- **製品のクラスのメンバーの上の呼び出し**: Java と Kotlin で、`クラス.メンバー.メソッド()` の形の呼び出しは次のように読みます
  - メンバーが enum の定数なら、その enum のクラスのメソッドの呼び出しです（`Kind.ORDERS.toTable()` は `Kind.toTable`）
  - メンバーが内側のクラスなら、そのクラスのメソッドの呼び出しです（`Outer.Inner.build()`）
  - それ以外（`object` のプロパティなど）は、値のクラスが分かりません。そのため、製品のコードの値を読んだと数えます（`Reads`）
- **製品のオブジェクトのプロパティ**: Java と Kotlin で、製品のクラスとして読んだ変数のプロパティを読むと（`cache.ttl`）、製品のコードの値を読んだと数えます。メソッドを呼ぶ（`cache.clear()`）のは呼び出しで、読んだとは数えません
- **Kotlin の型引数とラムダを取る呼び出し**: `assertThrows<E> { … }` と `assertThrows<E>({ … })` は、文法の上では比べる式が2つ並んだ形（`(assertThrows < E) > { … }`）として読まれます。これも呼び出しとして読みます。`mockk<T> { … }` や、製品のコードの関数でも同じです。型引数は値として読みません
- **初期値で製品のコードの値を使うフィールド**: テストが `private val sql = QUERY.trim()` のようなフィールドを読むと、製品のコードの値を読んだと数えます（`Reads`）。製品のコードの値が変われば、テストの結果も変わり得るからです。Kotlin で継承元のクラスにあるフィールドも同じです。ただし、テストのクラスがそのフィールドをリテラルで上書きしたとき（`override val sql = "SELECT 2"`）は、上書きした値を読むので数えません
- **Kotlin の文字列テンプレート**: 文字列に埋め込んだ製品のコードの値（`"IN ($COUNTED)"`、`"${Kind.ORDERS.table}"`）も、読んだと数えます。`\$` で始まるものは埋め込みではありません。そうした文字列を初期値に使うフィールドも、上のフィールドと同じに数えます
- **TypeScript の動的な import**: テストが文字列で名指した `import('./x')` で読み込んだモジュールから取り出した名前も読みます。ファイルの中の関数が1つのモジュールだけを読み込んで返すとき（モジュールを読み直すヘルパー）は、その関数の結果から取り出した名前も読みます
  - その関数が、読み込んだモジュールの関数を1つだけ返すとき（`return m.append`）は、結果を入れた名前をその関数として読みます。例: `const fn = await load(); fn()` は `append` を呼びます。返す関数が道筋によって違うときは読みません
  - 読み込んだモジュールのメンバーを入れた名前も読みます。下の「あとから読み込むモジュール」にあります
- **TypeScript の `require`**: 文字列で名指した `require('./x')` は、ファイルの直下でも `describe` の中でもテストの中でも、import と同じに読みます。例: `const { send } = require('./mail')`、`const mail = require('./mail')`
- **TypeScript の JSX とヘルパー**: テストが呼ぶものには、JSX の要素（`<Page />`）で描いたリポジトリの部品も入ります。ファイルの中のヘルパーは、`function` の宣言でも、`const` に入れた関数（`const renderPage = () => …`）でもたどります。`describe` の中で宣言したものも同じです。同じ名前のヘルパーを複数の `describe` がそれぞれ宣言したときは、呼び出しを囲むいちばん内側のブロックのものをたどります。オブジェクトに入れた関数（`const helpers = { twice: (n) => … }` の `helpers.twice`）もたどります。テストのファイルの中で宣言した部品（`function Harness() { return <Field /> }`、`const Wrapper = () => <Field />`）を要素で描いたときも、ヘルパーと同じにたどります。ヘルパーを呼ぶと、引数の既定の値（`function make(store = createStore())`）も動くので、それも数えます
  - ヘルパーの引数は、呼ぶときに同じ位置に渡したものを指します。名前は問いません。例: `call(route, 'a')` の中の `r.GET()` は、`route` に入れたモジュールの `GET` です。渡せるのは、`import()` で読み込んだモジュール、import した名前やモジュール、テストで作った値です
  - 何も渡さない引数や分割代入する引数は、何も指しません。外に同じ名前の変数があっても、それを指しません
- **TypeScript のテストの外の変数の型**: `describe` の中などで宣言した変数は、次のものから型を読みます。`new` で作ったクラス、型の注釈（`let store: Store`）、`beforeEach` などでの代入（`store = new Store()`）
  - テストの中の同じ名前のローカルは外の変数を隠します
  - ファイルが同じ名前に2つのクラスを当てる変数は読みません
- **TypeScript のテストの前に動くもの**: テストは次のものの呼び出しと読み取りも自分のものとして数えます
  - そのテストを囲む `describe` とファイルの直下の `beforeEach`・`beforeAll` の本体（`beforeEach(() => render(<Page />))`）
  - テストが使う外の変数を用意するもの。ファイルの直下か `describe` の直下で宣言した変数の初期値（`const shared = createStore()`、`const KEYS = Object.keys(words)`）、そこかフックの中での代入（`store = createStore()`）、そこでその変数を使う文（`register(app)`）です。変数を宣言した `describe` の中のテストだけが数えます
  - テストの補助のファイルのヘルパーが、そのファイルの直下で用意した値を使うときも、同じに数えます
  - テストが読む外のオブジェクトの getter。オブジェクトに入れたほかの関数は呼んだときだけ数えます
  - ファイルの直下の `const { add } = await import('./m')` と、`beforeAll` での `mod = await import('./m')`（`(await import('./m')) as T` も）で取った名前は、そのモジュールのものとして読みます
  - 値を使わずに `await import('./m')` だけをするファイルでは、どのテストもそのモジュール（ユニット）を呼ぶと数えます。読み込むだけで動くモジュールだからです
  - 一度だけ用意する値は、テストが何度使っても一度と数えます
- **Python のテストが受け取るもの**: 次のものを読みます
  - テストの引数と同じ名前の pytest の fixture（`@pytest.fixture` の付いた関数）が、`return` か `yield` で返すクラス
  - クラスの `setUp`・`setup_method` などで `self` に入れたクラス（`self.store = Store()`）。継承元のクラスのメソッドも、走るものなら読みます（「危険と io」の「Python の継承元の準備」）
  - クラスの `autouse=True` の fixture で `self` に入れたクラスも、同じに読みます。継承元のクラスの fixture も入ります。同じ名前の fixture は、MRO で先のクラスのものだけを読みます
  - 同じ名前に入れたものが2つあれば、テストのクラスに近いものを使います。`setUp` などと fixture の両方が入れたときは、`setUp` などのほうを使います
  - 作ったオブジェクトにそのまま続けた呼び出し（`Store().append(1)`）も、そのクラスのメソッドの呼び出しとして読みます。ローカル変数に入れたときと同じです
  - ファイルの直下で名前に入れた lambda（`twice = lambda n: double(n)`）は、ヘルパーとしてたどります
  - テストの中で同じ名前に代入し直すと、fixture から受け取った型は消えます
  - fixture が同じファイルに無ければ、テストのディレクトリとその上のディレクトリの `conftest.py` から探します。近いものが先です
  - テストが受け取る fixture の本体は、ヘルパーと同じようにたどります。fixture の中で呼んだ製品のコードも、テストが動かすからです
  - 辞書などに入れた lambda は読みません
- **本体の外から受け取るもの**: ファイルの直下の値、パラメタ化の表、あとから読み込むモジュール、アプリを外から動かす道具、子プロセスで動かすプログラムは、下のそれぞれの節にあります。どの言語にも当てる決まりは [adapters.ja.md](adapters.ja.md) の「テストが本体の外から受け取るもの」にあります

テストからの呼び出しは Go のアダプタと同じように対象に解決します。たどるのは、各ファイルがリポジトリから import する名前と、import したクラスのコンストラクタで作った変数です。解決できない呼び出しは未解決として数えます。

### 継承したメソッド

継承したメソッドの呼び出しは、そのメソッドを宣言したクラスのメソッドの呼び出しとして数えます。例: `Store` を継承した `TestStore` の値で `append()` を呼ぶと、`Store.append` の呼び出しです。Go の埋め込みは [adapters.ja.md](adapters.ja.md) にあります。

| 言語 | 継承元として読むもの | 探す順 |
|---|---|---|
| TypeScript | `extends` と `implements` に書いた型 | 書いた順に、深さ優先 |
| Java | `extends` と `implements` に書いた型（インターフェースの `default` のメソッドも） | 書いた順に、深さ優先 |
| Kotlin | `:` のあとに書いた型 | 書いた順に、深さ優先 |
| Python | 基底クラス | Python と同じ順（C3） |
| Rust | 型に実装したトレイト（既定のメソッド）と、`Deref` の `Target` | トレイト、`Deref` の先の順 |

- **自分のメソッドが先**: クラスが同じ名前のメソッドを宣言していれば、そちらです
- **読めない継承元で止まる**: リポジトリの外のクラスのように、読めない継承元に先に当たったら、それより後ろは探しません。読めない継承元も同じ名前のメソッドを持つかもしれないからです。そのときは、下の「見つからないとき」と同じに扱います
  - Python の `object`・`ABC`・`Generic[T]` はクラスのメソッドを持たないので、飛ばして探します
  - Rust では、ほかのクレートのトレイトも飛ばします。リポジトリのトレイトと同じ名前のメソッドを持てば、呼び出しがあいまいになってコンパイルできないからです
- **Python で順が決まらないクラス**: 基底クラスの並びから C3 の順が決まらないクラスは、Python が作れないので、探しません
- **テストと製品のコードの両方**: テストの呼び出し（`Test.Calls`）と、関数の呼び出し（`Symbol.Calls`）の両方をこの読み方にします。製品のコードでは、`self.append()`・`this.append()` と、Java と Kotlin のクラスの中で名前だけで呼ぶ `append()` も、継承したメソッドを探します
- **見つからないとき**: テストではクラスの名前のままの呼び出しとして残します。製品のコードでは呼び出しに数えません
- **すべてのファイルを読んでから決める**: 継承元はほかのファイルにあることが多いので、各ファイルの呼び出しはクラスの名前のまま集め、言語のすべてのファイルとテストを読み終えてから付け替えます

### ファイルの直下の値

[adapters.ja.md](adapters.ja.md) の「テストが本体の外から受け取るもの」の決まりを、言語ごとに次の変数に当てます。製品の関数を名指す値（別名）を呼ぶと、その関数を呼んだと数えます。関数の並びから取り出して呼ぶと、並びのすべての関数を呼んだと数えます。

| 言語 | 対象の変数 | 呼び方 |
|---|---|---|
| TypeScript | ファイルの直下か `describe` の直下で宣言した変数（`const build = Store.build`、`const FNS = [append, remove]`）。同じスコープで別の値を代入する変数は除きます | 変数を呼ぶ。`for…of` で取り出して呼ぶ |
| Python | ファイルの直下で1回だけ代入した名前（lambda のヘルパーを除く）。テストのクラスの本体で代入した名前（`staticmethod(…)` も） | 名前を呼ぶ。`self.名前` かクラスの属性として呼ぶ。`for` で取り出して呼ぶ |
| Rust | テストのモジュールの `const` と `static` | 名前を呼ぶ。`for` で取り出して呼ぶ（`iter()`・`into_iter()` も） |
| Java | テストのクラスのフィールド（`static final List<IntUnaryOperator> FNS = List.of(Store::append, Store::remove)`） | 関数型のインターフェースのメソッド（`apply`・`applyAsInt`・`accept`・`get`・`getAsInt`・`test`・`run`・`call` など）を呼ぶ。拡張 for で取り出して呼ぶ |
| Kotlin | テストのファイルの直下の値と、テストのクラス（`companion object` を含む）のプロパティ | 名前を関数として呼ぶか、`invoke` を呼ぶ。`for` で取り出して呼ぶ |

- **製品の関数を名指す書き方**: TypeScript・Python・Rust では、import した名前と、モジュールやクラスを通した名前です（`Store.build`、`st.append`、`Store::build`）。Java と Kotlin ではメソッド参照です（`Store::append`、`::top`）
- **並び**: 直接書いた配列・リスト・タプルです（`[a, b]`、`(a, b)`、`vec![a, b]`、`List.of(a, b)`、`listOf(a, b)`）
- **初期値の呼び出しと読み取り**: TypeScript ではこれまでどおり「テストの前に動くもの」として数えます。Python と Rust では、値を使ったテストが初期値を1回だけ読みます。Java と Kotlin ではこれまでどおり「初期値で製品のコードの値を使うフィールド」として読んだと数えます
- **Rust のマクロの中**: マクロの引数の中では呼んだか読んだかが分からないので、別名や並びの名前も読んだと数えます

### パラメタ化の表

[adapters.ja.md](adapters.ja.md) の「テストが本体の外から受け取るもの」の決まりを、言語ごとに次の表に当てます。

| 言語 | 表 | 引数との対応 |
|---|---|---|
| TypeScript | `.each(表)` の表。直接書いた配列か、それだけを値に持つ外の変数 | 位置。行がオブジェクトで、引数が分割代入ならキー |
| Python | 関数かクラスに付けた `@pytest.mark.parametrize(名前, 表)` の表。直接書いたリストかタプルか、それを値に持つファイルの直下の名前。行は値か、タプルか、`pytest.param(…)`。`@pytest.fixture(params=表)` の表は、fixture が `request.param` を返すとき、その fixture を受け取る引数に対応させます | 名前の文字列（`"a,b"`）かタプルと、位置 |
| Rust | rstest の `#[case(…)]` と、引数に付けた `#[values(…)]`。test-case の `#[test_case(…)]` | `#[case]` は `#[case]` を付けた引数に順に、`#[test_case]` はすべての引数に順に（`=>` と `;` の前まで） |
| Java | `@MethodSource` で名指す同じクラスのメソッド（名前が無ければテストと同じ名前のもの）と、`@FieldSource` で名指す同じクラスのフィールド。メソッドが返す値かフィールドの値が、直接書いた `Stream.of`・`List.of`・`Arrays.asList` のとき | 行が `Arguments.of(…)` なら位置、それ以外は1つめの引数 |
| Kotlin | Java と同じ（`companion object` の `@JvmStatic` のメソッドも）。`listOf`・`arrayOf` も読みます | Java と同じ |

- **表の中の呼び出し**: 表を書いたメソッドやフィールドも、テストと一緒に動くものとして読みます。表の関数リテラルの中の呼び出しもテストの呼び出しに数えます
- **読めない表**: 別のクラスのメソッドを名指す `@MethodSource("pkg.Class#method")`、関数で作る表、内包表記などです。その表の引数を呼ぶと、未解決に数えます
- **kotest の `withData`**: 読みません。hadome は kotest の spec をテストとして読まないからです

### あとから読み込むモジュール

- **TypeScript**
  - `(await import(m)).名前` と `.default` を、そのモジュールの名前として読みます。`beforeAll` で代入したときも同じです
  - `describe` やフックで外の変数にモジュールを読み込んだ文は、その変数を使うテストの本体の指紋に入れます（[adapters.ja.md](adapters.ja.md) の「本体の指紋」）
  - `vi.importActual(m)`・`jest.requireActual(m)` は、`import(m)` と同じに読みます。モックしたテストの中で、本物のモジュールを取り出す書き方だからです。`await vi.importActual<T>(m)` は、文法の上では比べる式として読まれます。これも同じに読みます
- **Python**: 文字列で名指した `importlib.import_module("a.b")` と、そうして読み込んだモジュールの `importlib.reload(mod)` の結果を、import と同じに読みます。ファイルの直下でもテストの中でも読みます。文字列で名指さずに読み込んだモジュールは、分からない値です
- **Go・Rust・Java・Kotlin**: 文字列でモジュールを名指して読み込む書き方がありません。Java の `Class.forName` はリフレクションなので読みません

### アプリを外から動かす道具

道具でアプリを動かすテストは、アプリを外から動かすテスト（`Test.Drives`）とします。道具は、ファイルがその道具を import していることで見分けます。Go の道具は [adapters.ja.md](adapters.ja.md) の「各言語の読み方」にあります。

| 言語 | 道具の入口 | import |
|---|---|---|
| Java、Kotlin | REST Assured の `given()` | `io.restassured` |
| Java、Kotlin | MockMvc の `perform()` | `org.springframework.test.web.servlet` |
| Java、Kotlin | WebTestClient の `exchange()` | `org.springframework.test.web.reactive.server` |
| Java、Kotlin | Spring の `TestRestTemplate` の要求のメソッド（`getForObject`・`postForEntity`・`exchange` など） | `org.springframework.boot.test.web.client` |
| Java、Kotlin | Playwright for Java、Selenium、Selenide のクラスを作るか、その静的なメソッドや関数を呼ぶ（`Playwright.create()`、`new ChromeDriver()`、`open(…)`） | `com.microsoft.playwright`、`org.openqa.selenium`、`com.codeborne.selenide` |
| Kotlin | Ktor の `testApplication { }` | `io.ktor.server.testing` |
| TypeScript | supertest の `request()` | `supertest` |
| TypeScript | Hono の `app.request(…)`。最初の引数が `/` で始まる文字列か `new Request(…)` のとき、またはオブジェクトがリポジトリから import した名前のとき | 要らない（呼び出しの形で見分ける） |
| TypeScript | `app.fetch(new Request(…))`。fetch の形で HTTP を受けるアプリに、メモリの中で要求を渡す | 要らない（呼び出しの形で見分ける） |
| TypeScript | Playwright の fixture の `page`・`context`・`request`・`browser` を受け取るテスト（`test('…', async ({ page }) => …)`）。ブラウザか HTTP でアプリを外から動かすからです。呼ばなくても、受け取れば Drives とします | `@playwright/test`。または、`@playwright/test` を import するテストの補助のファイル（`base.extend(…)` を持つ `e2e/fixtures.ts` など）。その補助のファイルが別の補助のファイルを通して import するときも同じです |
| TypeScript | `base.extend(…)` で作った fixture のうち、定義の中で上の fixture か、それで作った fixture を受け取るもの（`operatorPage: async ({ page }, use) => …`）を受け取るテスト | 上と同じ。テストのファイルと、それが import するテストの補助のファイルで作った fixture を、たどれる限りたどります |
| Python | pytest-playwright の fixture の `page`・`context`・`browser`・`new_context` を受け取るテスト | リポジトリの依存の一覧（`pyproject.toml`・`setup.cfg`・`setup.py`・`Pipfile`・`requirements*.txt`）が Playwright を挙げるか、Python のファイルが Playwright か pytest-playwright を import すること |
| Python | Playwright（`sync_playwright()`）、Selenium（`webdriver.Chrome()`）から import した名前を呼ぶ | `playwright.sync_api`、`playwright.async_api`、`selenium` |
| Python | Django の `Client()`・`AsyncClient()`、Django REST framework の `APIClient()` を作る。`unittest.TestCase` を継承するクラスのテストで `self.client` を呼ぶ | `django.test`、`rest_framework.test` |
| Rust | thirtyfour と fantoccini に入る呼び出し（`WebDriver::new`、`ClientBuilder::native()`） | `use thirtyfour…`、`use fantoccini…`。または呼び出しのパスで名指すこと |

- 製品のアプリを作ってから要求を渡す書き方（FastAPI の `TestClient(app)`、Flask の `app.test_client()`、axum の `router().oneshot(…)`）は、これまでどおり製品のコードを呼ぶテストとして読みます

### 子プロセスで動かすプログラム

[adapters.ja.md](adapters.ja.md) の「テストが本体の外から受け取るもの」の決まりを、言語ごとに次の呼び出しに当てます。

| 言語 | 起動する API | 動かすプログラムと、渡すもの |
|---|---|---|
| TypeScript | `child_process` の `execFile(Sync)`・`spawn(Sync)`・`exec(Sync)`・`fork`、execa の `execa`・`execaSync`・`execaNode`・`execaCommand(Sync)` | `node`・`process.execPath`・`tsx`・`ts-node`・`bun` とスクリプトのパス。`fork` と `execaNode` はパスだけ。`exec` のコマンドの文字列は、シェルの記号が無いときだけ空白で区切って読む |
| Python | `subprocess` の `run`・`call`・`check_call`・`check_output`・`Popen` | `sys.executable`・`python`・`python3` と、スクリプトのパスか `-m モジュール`（`pkg/mod.py` か `pkg/mod/__main__.py`）。`-c` で渡したコードは何も数えない |
| Rust | `std::process::Command`、assert_cmd | `env!("CARGO_BIN_EXE_名前")`、`Command::cargo_bin("名前")`、`cargo_bin!("名前")`。`src/bin/名前.rs` か `src/bin/名前/main.rs`、パッケージの名前なら `src/main.rs` の `main` |
| Java、Kotlin | `ProcessBuilder`、`Runtime.getRuntime().exec` | `java` と、リポジトリのクラスの完全な名前。そのクラスの `main`、Kotlin のファイルのクラス（`MainKt`）なら、そのパッケージの直下の `main`。`-jar` で渡した jar は未解決 |

- **TypeScript・Python のスクリプトの対象**: スクリプトのファイルの直下のコードが呼ぶ製品の関数（`File.Calls`）です。Python では `if __name__ == "__main__":` の中も入ります。何も呼ばなければ、そのファイルのユニットです
- **パスの起点**: `__dirname`・`import.meta.url`・`Path(__file__)` から組み立てたパスは、テストのファイルを起点にします。hadome の読める `cwd` を呼び出しが渡すときは、そこを起点にします。それ以外はテストのファイルより上で一番近い `package.json`（TypeScript）か、`pyproject.toml`・`setup.cfg`・`pytest.ini`・`tox.ini`（Python）のディレクトリと、リポジトリの直下から探します。ファイルがあるのが1つだけのときに使います
- **パスの組み立て**: TypeScript は `path.join`・`path.resolve`・`path.dirname`・`new URL(…, import.meta.url)`・`fileURLToPath` を、Python は `Path(…) / "x"`・`.parent`・`.resolve()`・`os.path.join`・`os.path.dirname`・`str(…)` を読みます。どちらも、それらだけを値に持つ外の変数（`const SCRIPT = path.join(__dirname, 'build.mjs')`、`ROOT = Path(__file__).parent`）を通しても読みます

### テストの中の値の種類

テストの中の `x.m()` をどう数えるかは、`x` がどんな値かで決まります。この決め方は 5 つの言語で同じにします。言語ごとに決めると、同じ書き方が言語によって対象になったり未解決になったりするからです。例: 読み込んだ定数から添字で取り出した値のメソッドは、Kotlin でも Java の `var` でも Python でも TypeScript でも、未解決になっていました。

値の種類は 3 つです。

| 種類 | 例 | `x.m()` の数え方 |
|---|---|---|
| リポジトリの型 | `new Store()`、`s: Store` | 対象（`Store.m`） |
| 外の型 | `[1, 2]`、`g: string[]`、`new Map()`、`JSON.parse(s)`、外のライブラリの型 | 数えない。言語やライブラリのメソッドだから |
| 分からない | リポジトリの関数の戻り値（`const c = open()`）、型を書かない引数、`any` | 未解決 |

**決め方**: 上から順に見て、最初に決まったものにします。ある見方で「分からない」となったら、次の見方に進みます。

1. **書いた型**。変数・引数・ループの変数に書いた型と、キャスト（`as T`、`(T) x`）の型です
   - リポジトリの型を名指すなら、リポジトリの型です
   - 型の中の名前がすべて言語の組み込みか外のライブラリのものなら、外の型です。例: `string[]`、`Map<string, number>`、`list[str]`、`Vec<String>`、`List<String>`
   - それ以外は分かりません。例: `any`、型引数の `T`、オブジェクトの型のリテラル（`{ save(): void }`）。リポジトリのオブジェクトが入りうるからです
   - リポジトリで宣言した型の別名は、別名が指す型で決めます。例: `type Grid = string[][]` は外の型です
   - 入れ物にリポジトリの型が入っているもの（`Store[]`、`List<Store>`）は、入れ物は外の型で、要素はリポジトリの型です
   - `null` との合併型（`Store | null`、`String?`、`Optional[Store]`）と、Rust の参照・`Box`・`Rc`・`Arc` は、中の型と同じに扱います
2. **初期値**。型を書いていないときです
   - リテラル、組み込みのもの、外のライブラリから作った値と、そのメソッドの結果は、外の型です。例: `[1, 2]`、`JSON.parse(s)`、`listOf("a")`、`list(xs)`、`xs.filter(…)`
   - 中にリポジトリの名前が出てくる入れ物（`[new Store()]`）は、入れ物は外の型で、要素は分かりません
   - リポジトリのクラスを作る式は、そのクラスの型です
   - 別の変数なら、その変数の種類です
   - リポジトリの関数の戻り値は分かりません
   - Python の `with 式 as 名前`・`async with` の名前は、式が外の型なら外の型です。式がリポジトリのクラスなら、そのクラスの `__enter__`（`__aenter__`）が `self` を返すときだけそのクラスの型で、それ以外は分かりません。式の種類が分からないとき（fixture が渡すものなど）は、これまでどおり名前の種類を決めません。決めると、これまで数えなかったメソッドが未解決になるからです
   - Python の組み込みの `open(…)` の結果は外の型です
   - Kotlin のスコープ関数 `use`・`let`・`also` のラムダの `it`（名前を付けた引数も）は、受け取る値と同じ種類です。ラムダの中だけで効きます。`use` と `let` の結果はラムダの最後の式の種類です。受け取る値の種類が分からないときは、Python の `with` と同じ理由で決めません
   - Kotlin で外のライブラリのクラスを作る式（`File(p)`）は、外の型です
3. **取り出した要素**。添字（`xs[0]`）、ループ（`for (const g of xs)`、`for g in xs`）、分割代入（`const [g] = xs`）で取り出した値です
   - 入れ物の要素の種類にします。外の型だけでできた入れ物（`string[][]`）の要素は、外の型です
   - 要素の種類の分からない入れ物の要素は、分かりません
   - `for (const k in o)` で取り出すのはキーなので、外の型（文字列）です
   - Rust の `iter()`・`iter_mut()`・`into_iter()` は、入れ物の要素をそのまま取り出すものとして読みます。`for s in stores.iter()` がふつうの書き方だからです
4. **リポジトリから import した値**。宣言したファイルで、同じ決め方で決めた種類にします
   - 例: `export const FRAMES: string[][]` は外の型です。テストの `FRAMES[0]` も、`for (const g of FRAMES)` の `g` も、外の型です
   - 外の型の値のメソッド（`FRAMES.map(…)`）は呼び出しに数えず、代わりにその値を読んだと数えます。そうしないと、製品の値を読むテストが `tests/guards-nothing` で落ちます
   - リポジトリの型の値のメソッドは、その型のメソッドとして対象に数えます。例: `export const api = new Api()` のときの `api.get()` は `Api.get`
   - 宣言で決まらない値のメソッドは、これまでどおり、その値の名前のメソッドとして対象に数えます（`config.load()` は `config.load`）

**Kotlin の拡張関数**: 製品のクラスでない値のメソッドの呼び出しが、ファイルから見える製品の直下の関数と同じ名前なら（`channel.awaitItem()`）、その拡張関数の呼び出しとして数えます。外の型の値でも、分からない値でも、関数を呼んだ結果でも同じです。外の型の値のメソッドを数えないだけだと、製品の拡張関数を呼ぶテストが `tests/guards-nothing` で落ちるからです。

**その場で書いた値**: メソッドを呼ぶ相手が名前ではなく、その場で書いた値のときも、同じ決め方で決めます。例: `(st as any).makeStore()` は `any` が何も決めないので `st` で決め、`((Store) o).add(1)`・`(o as Store).add(1)`・`new Store().add(1)` は `Store.add` です。ただし、関数を呼んだ結果のメソッド（`makeStore().add(1)`）は数えません。`expect(x).toBe(1)` や `assertThat(x).isEqualTo(1)` のような検査の書き方も同じ形なので、未解決に数えると、ほとんどのテストに未解決が付くからです。

**演算子**: TypeScript と Java の算術の演算子（`a + b`）は、数か文字列しか返しません。そのため、結果は外の型です。Python・Rust・Kotlin では、クラスが演算子を定義できます（`Money(1) + Money(2)`）。そのため、両辺が外の型のときだけ、結果を外の型にします。比べる演算子と論理の演算子の結果は、どの言語でも外の型（真偽値）です。

**ヘルパーの引数**: TypeScript では、書いた型があれば、それで決めます。無ければ、呼ぶときにその位置に渡した値の種類にします。ほかの言語では、これまでどおりヘルパーの引数のメソッドを数えません。

**言語ごとの組み込みの型**: 外の型と決める名前です。外のライブラリから import した型も外の型です。

| 言語 | 組み込みの型 |
|---|---|
| TypeScript | `string`・`number`・`boolean`・`bigint`・`symbol`、リテラルの型、`Array`・`ReadonlyArray`・`Map`・`Set`・`WeakMap`・`WeakSet`・`Record`・`Partial`・`Readonly`・`Promise`・`Date`・`RegExp`・`Error`・`URL`・型付きの配列 |
| Python | `str`・`int`・`float`・`bool`・`bytes`・`list`・`dict`・`set`・`frozenset`・`tuple`。`typing` と `collections.abc` の型は、外のライブラリから import した型として外の型になります |
| Rust | 数・`bool`・`char`・`str`・`String`、`Vec`・`VecDeque`・`HashMap`・`HashSet`・`BTreeMap`・`BTreeSet`・`Option`・`Result`、配列とスライス、`std`・`core`・`alloc` の型 |
| Java | プリミティブとその箱の型、`String`、配列、`List`・`Set`・`Map`・`Collection`・`Optional`・`Stream` など、`java` と `javax` の型 |
| Kotlin | 数・`Boolean`・`Char`・`String`、`List`・`MutableList`・`Set`・`Map`・`Array`・`Sequence`・`Pair`・`Triple` など、`kotlin` と `kotlinx` の型 |

これまでとの違いは次のとおりです。

| 言語 | これまで | これから |
|---|---|---|
| TypeScript | テストの中では、書いた型を読まない（テストの外の変数を除く）。テストが自分で作った値だけを外の型とする。ループの変数は追わない | 書いた型、要素、import した値の宣言も読む。ループの変数も追う |
| Python | ローカルの変数のメソッドは、すべて未解決。リポジトリの関数の戻り値を入れた変数は、その関数の名前の値として数える | 上の決め方で読む |
| Rust | ローカルの変数のメソッドは、型を書いても未解決。定数のメソッドは、呼び出しにも読み取りにも数えない | 上の決め方で読む |
| Java・Kotlin | 文字列と標準のコレクションと宣言したローカル、それらを作る式を外の型とする。要素は分からない。Kotlin のループの変数は追わない。Kotlin でリポジトリの関数の戻り値を入れた変数は、その関数の名前の値として数える | 要素の型も読む。ループの変数も追う |

- **未解決が増える場合**: これまで追っていなかったループの変数を追うので、要素の分からない入れ物を回すテストでは、未解決が増えます。例: `for (const s of listStores()) s.save()`。ただし、こうしたテストは `listStores()` を呼んでいるので、対象を特定できないテストにはなりません
- **呼び出しの図**: TypeScript と Python の製品のコードの `Through`（[rules-deps.ja.md](rules-deps.ja.md) の「[その場で作るオブジェクト](rules-deps.ja.md#その場で作るオブジェクト)」）でも、入れ物から取り出した要素の型を同じ決め方で決めます。そのため、`Store[]` と書いた値から取り出した要素のメソッドも `Through` に入ります
- **読まないもの**: メソッドや関数の戻り値の型（`xs.get(0)` の型、宣言した関数の戻り値の型）は読みません。型の推論はしないからです。外の型だけでできた値のメソッドの結果が外の型になるのは、取り出す元に、リポジトリの値が入らないからです

### テストの補助のファイル

テストのファイルではないのに、テストのためだけにあるファイルがあります。例: `test/helpers.ts`、`e2e/fixtures.ts`、`conftest.py`。これらは製品のコードではないので、テストの補助のファイルとして扱います。

| 言語 | テストの補助のファイル |
|---|---|
| TypeScript | 次のディレクトリの下のファイル: `test/`、`tests/`、`e2e/`、`__mocks__/`、`__fixtures__/`、`testutil/`、`testutils/`、`test-utils/`、`test_utils/`、`testhelper/`、`testhelpers/`。名前が test と helper(s) をつないだもので終わるファイル（`test_helpers.ts`、`test-helpers.ts`、`testHelpers.ts`）。`setupTests.*`、`jest.setup.*`、`vitest.setup.*` |
| Python | TypeScript と同じディレクトリの下のファイル。`conftest.py`。名前が test と helper(s) をつないだもので終わるファイル（`test_helpers.py`） |

- **役割**: `test` です。そのため、対象にならず、`comments/missing-doc` も求めず、依存関係図にも入りません
- **中のテスト**: TypeScript では、補助のファイルの中の `it` や `test` もテストとして読みます。mocha は `test/` の下のファイルをテストとして読むからです。ただし、補助のファイルの関数の中で宣言するものは読みません。その関数を呼んだファイルのテストになるからです。例: `export function describeIfReady() { return (name) => describe(name, …) }`。呼び出しにそのまま渡す関数の中（`[1, 2].forEach((n) => it(…))`）は、これまでどおり読みます。Python では、テストのファイルの名前（`test_*.py`、`*_test.py`）のものだけをテストとして読みます。pytest がそう集めるからです
- **たどり方**: テストが補助のファイルの関数を呼ぶと、その関数の中までたどります。中の呼び出しは、補助のファイル自身の import で解決します。そのため、ヘルパーを通して製品のコードを呼ぶテストは、その製品のコードを守ります
  - 例: `test/helpers.ts` の `createApp()` が `src/app.ts` の `buildApp()` を呼ぶなら、`createApp()` を呼ぶテストは `buildApp` を守ります
  - 補助のファイルの中で関数として見つからない名前（関数でない値など）を呼ぶと、未解決と数えます
  - 補助のファイルの関数を呼んだテストは、`Test.CallsSupport` を真にします
  - そのテストのファイルが、呼んだ関数のある補助のファイル自身のテストなら、`Test.TestsSupport` も真にします。補助のファイル自身のテストとは、補助のファイルと同じディレクトリにあり、名前からテストを示す部分を除くと補助のファイルと同じ名前になるファイルです。例: `test/clock.ts` に対する `test/clock.test.ts`、`tests/helpers.py` に対する `tests/test_helpers.py` と `tests/helpers_test.py`
  - 2つの解析結果の使い方は [rules-tests.ja.md](rules-tests.ja.md) の `tests/guards-nothing` にあります
- **ほかの役割の指定**: `files.tests` の glob に合うファイルは、テストのファイルです。`files.product` の glob に合うファイルは、テストの補助のファイルにせず、製品のコードとして読みます（[adapters.ja.md](adapters.ja.md)）
- **ディレクトリの一覧**: 一覧は `walk.SupportDir` にあります。Go のアダプタは、このうち `tests/` を除いたもの（`walk.GoSupportDir`）を使います。Go では `tests` という名前の製品のパッケージがあるからです（[adapters.ja.md](adapters.ja.md)）

## 危険と io

| | TypeScript | Python | Rust | Java | Kotlin |
|---|---|---|---|---|---|
| `clock` | `Date.now`、`new Date()`、`performance.now` | `datetime.now`、`datetime.utcnow`、`date.today`、`time.time` | `SystemTime::now`、`Instant::now`、`Utc::now`、`Local::now` | `Instant.now`、`LocalDate(Time).now`、`System.currentTimeMillis`、`System.nanoTime` | Java と同じ、`Clock.System.now`、`measureTimeMillis`、`measureNanoTime`、`measureTime`、`measureTimedValue`、`TimeSource.Monotonic.markNow` |
| `sleep` | `setTimeout` | `time.sleep`、`asyncio.sleep` | `thread::sleep`、`tokio::time::sleep` | `Thread.sleep` | `Thread.sleep`、`delay` |
| `mock` | `jest.mock`、`vi.mock`、`mock.module`（bun）、`vi.spyOn`、`jest.spyOn`、`vi.stubGlobal`、`sinon` の import | `unittest.mock`、`mock` の import。`mocker`。`monkeypatch.setattr`、`monkeypatch.delattr` | `mock!`、`#[automock]` が作る `Mock<名前>` の型を使うこと、`mockall` の import | `org.mockito` の import（`org.mockito.InjectMocks` を除く）。`@Mock`、`@Spy`、`@MockBean`、Quarkus の `@InjectMock`・`@InjectSpy` を付けたフィールド | `io.mockk`、`org.mockito` の import。Java と同じ注釈、`@MockK`、`@SpyK` |
| `always-true` | `expect(true).toBe(true)`、`expect(x).toBe(x)` | `assert True`、`assert x == x` | `assert!(true)`、`assert_eq!(x, x)` | `assertTrue(true)`、`assertEquals(x, x)` | Java と同じ |
| `io`（ユニット） | `fs`、`net`、`http`、`https`、`child_process`（`node:` の有無を問わない）、`axios`、`undici`、`pg`、`mysql2`、`mongodb`、`redis`、`@prisma/client`、`@aws-sdk`、`@google-cloud` | `socket`、`os`、`subprocess`、`sqlite3`、`requests`、`httpx`、`urllib.request`、`psycopg`、`pymongo`、`redis`、`boto3`、`sqlalchemy`、`google.cloud` | `std::fs`、`std::net`、`std::process`、`tokio::fs`、`tokio::net`、`reqwest`、`sqlx`、`diesel` | `java.io`、`java.nio.file`、`java.net`、`java.sql`、`javax.sql`、`jakarta.persistence`、`javax.persistence`、`org.hibernate`、`io.quarkus.hibernate`、`com.google.cloud`、`jakarta.ws.rs.client`、`javax.ws.rs.client`、`software.amazon.awssdk` | Java と同じ、`io.ktor.client` |
| `io`（グローバルの API） | `fetch`、`navigator.sendBeacon`、`new WebSocket`、`new XMLHttpRequest`、`new EventSource`、`localStorage`・`sessionStorage`・`indexedDB` のメンバー。`window.`・`globalThis.`・`self.` が前に付いても同じ | 無い | 無い | 無い | 無い |

表の項目は抜粋です。すべての項目は、コードの表にあります。

グローバルの API は名前だけで見ます。同じ名前のローカルの変数を呼んでも数えます。数えると、ユニットは純粋でなくなります。そのため、取り違えたときは、`tests/no-mock` が報告を出さない側に間違えます。見つけた API は、`Global` を真にした import として一覧に載せます（[adapters.ja.md](adapters.ja.md)）。1つのファイルで同じ API は1回だけ載せます。

TypeScript のテストが偽の時計に切り替えた後は、`Date.now`・`new Date()`・`setTimeout` を `clock`・`sleep` に数えません。偽の時計に切り替えるのは `vi.useFakeTimers()`・`jest.useFakeTimers()`・`vi.setSystemTime()`・`jest.setSystemTime()`・`sinon.useFakeTimers()` です。テストの中で呼んだときは、呼んだ後から数えません。`beforeEach` か `describe` の直下で呼んだときは、その中のテストのどこでも数えません。`vi.useRealTimers()`・`jest.useRealTimers()` の後は、また数えます。

各テストの前に走るコードの `clock` と `sleep` も、そのコードが前に走る各テストの危険とします。そこで時刻を読んだり待ったりすると、そのどのテストの結果も時刻に左右されるからです。

| 言語 | 各テストの前に走るコード |
|---|---|
| Java、Kotlin | `@BeforeEach`・`@BeforeAll`・`@Before`・`@BeforeClass`・`@BeforeTest`（kotlin.test）の付いたメソッドと、Kotlin の `init` のブロック。外側のクラスと継承元のクラスのものも入ります |
| TypeScript | テストを囲む `describe` と、ファイルの直下の `beforeEach`・`beforeAll` の本体。偽の時計に切り替えた後のものは数えません（前の段落） |
| Python | `autouse=True` の付いた pytest の fixture。同じファイル、テストのディレクトリとその上の `conftest.py`、テストのクラスとその継承元のクラスの中のものです。クラスの `setUp`・`setUpClass`・`asyncSetUp`・`setup_method`・`setup_class`。継承元のクラスのものも入ります（下の「Python の継承元の準備」）。ファイルの `setup_module`。クラスの外のテストには `setup_function` も入ります |

- 危険の場所はそのコードのある行です。継承元のクラスや `conftest.py` のように別のファイルにあれば、そのファイルの行です
- Java、Kotlin、Python では、そのコードの中の呼び出しや確かめは、テストのものとは数えません。テストが何を守るかは、テストの本体で決まるからです
- TypeScript のフックの中の呼び出しは、テストのものと数えます（前述の「TypeScript のテストの前に動くもの」）
- Python のテストが引数で受け取る fixture は、本体をたどります。中の呼び出しも危険も、そのテストのものです

**Python の継承元の準備**: Python のテストのクラスは、継承元のクラスの準備も走らせます。たとえば `class TestOrders(BaseCase)` のテストは、`BaseCase.setUp` を走らせます。次のように読みます。

- 継承元は、同じファイルのクラスと、テストのファイルが import したクラスから探します。`from tests.base import BaseCase` の `BaseCase` も、`import tests.base as base` の `base.BaseCase` も読みます。継承元のファイルの中の名前は、そのファイルの import で読みます
- 継承元が別のクラスを継承していれば、それもたどります
- `setUp` などのメソッドは、名前ごとに1つだけ走ります。Python がメソッドを探す順（MRO。テストのクラス、継承元、その継承元の順）で、最初に見つかったクラスのものです。テストのクラスが自分で `setUp` を書けば、継承元の `setUp` は走りません
- 見つかったメソッドが同じ名前のメソッドを `super()` で呼ぶとき（`super().setUp()`）は、MRO で次に見つかるクラスのものも走ります。継承元を名指して呼ぶとき（`BaseCase.setUp(self)`）も同じに扱います
- 継承元のクラスの中の `autouse=True` の fixture も走ります。同じ名前の fixture がテストのクラスか MRO で先のクラスにあれば、先のものだけが走ります。pytest は fixture を名前で上書きするからです
- 継承元のファイルの `setup_module` と `setup_function` は走りません。pytest は、テストのあるモジュールのものだけを走らせるからです
- 見つからない継承元は、準備を何も足しません。`unittest.TestCase` のような外のクラス、定義の無い名前、自分自身を継承するクラスがそうです。外の `TestCase` は、クラスをテストのクラスとして見分けるためにだけ使います（「テスト」の Python のテストのクラス）。継承元の並びから MRO が決まらないクラスは、Python が作れないので、継承元をどれも足しません。どちらの場合も、テストそのものは読みます

設定での項目の足し方は Go と同じです。

- `rules.tests.hazards` は、各言語の書き方での `<unit>.<name>` を取ります
- `rules.tests.io` は、ユニットを取ります

## ミュータント

`lang` は `Mutants` を持ち、`hadome mutate` の Mutator になります（[mutation.ja.md](mutation.ja.md)）。ミューテーションの種類は Go と同じ5つです。どの言語でも、同じ汎用の読み手が木をたどってミュータントを作ります。言語ごとに違うのは次の3つだけで、`lang` が持つミューテーションの種類の表（`breaks`）に書きます。

- 演算子の綴り
- ゼロの値
- 消した呼び出しの文の代わりに置くもの

| ミューテーションの種類 | TypeScript | Python | Rust | Java | Kotlin |
|---|---|---|---|---|---|
| 比較を逆にする | Go と同じ6つ、`===` ↔ `!==` | Go と同じ6つ | Go と同じ6つ | Go と同じ6つ | Go と同じ6つ、`===` ↔ `!==` |
| 真偽を反転する | `!x` → `x`、`true` ↔ `false`、条件 `c` → `!(c)` | `not x` → `x`、`True` ↔ `False`、条件 `c` → `not (c)` | `!x` → `x`、`true` ↔ `false`、条件 `c` → `!(c)` | `!x` → `x`、`true` ↔ `false`、条件 `c` → `!(c)` | `!x` → `x`、`true` ↔ `false`、条件 `c` → `!(c)` |
| 算術を入れ替える | `+` ↔ `-`、`*` ↔ `/`。片方が文字列のリテラルかテンプレート文字列なら作らない | `+` ↔ `-`、`*` ↔ `/`。片方が文字列のリテラル（f 文字列を含む）なら作らない | `+` ↔ `-`、`*` ↔ `/` | `+` ↔ `-`、`*` ↔ `/`。片方が文字列のリテラルなら作らない | `+` ↔ `-`、`*` ↔ `/`。片方が文字列のリテラルなら作らない |
| ゼロの値を返す | 下の表 | 下の表 | 下の表 | 下の表 | 下の表 |
| 呼び出しの文を消す | 文を `;` にする | 文を `pass` にする | `;` で終わる文を `;` にする | 文を `;` にする | 文を `Unit` にする |

条件を反転するのは、次の条件のうち、ほかの種類のミューテーションが届かないものだけです（[mutation.ja.md](mutation.ja.md) の「ミューテーションの種類」）。条件を囲む括弧は外して反転します。

| 言語 | 条件 |
|---|---|
| TypeScript・Java | `if`、`while`、`do … while`、`for`、三項演算子 |
| Python | `if`、`elif`、`while`、`a if c else b` |
| Rust | `if`、`while`。`if let` と `while let` は名前を束ねるので反転しません |
| Kotlin | `if`、`while`、`do … while` |

Go と同じ6つとは、`<` → `>=`、`>=` → `<`、`<=` → `>`、`>` → `<=`、`==` ↔ `!=` です。

ゼロの値は宣言した戻り値の型から決めます。

| 言語 | 型とゼロの値 |
|---|---|
| TypeScript | `number` → `0`、`string` → `""`、`boolean` → `false`、`null` か `undefined` を含む union → その値 |
| Python | `int` → `0`、`float` → `0.0`、`str` → `""`、`bool` → `False`、`None` を含む型（`Optional[…]`、`X \| None`）→ `None` |
| Rust | 整数の型 → `0`、`f32` と `f64` → `0.0`、`bool` → `false`、`&str` → `""`、`String` → `String::new()`、`Option<…>` → `None`、`Vec<…>` → `Vec::new()` |
| Java | 整数の型と `float`、`double` → `0`、`boolean` → `false`、`String` → `""`、ほかの参照の型 → `null` |
| Kotlin | `Int`、`Short`、`Byte` → `0`、`Long` → `0L`、`Double` → `0.0`、`Float` → `0f`、`Boolean` → `false`、`String` → `""`、`?` の付いた型 → `null` |

- 次の関数ではこの種類のミュータントを作りません
  - 表に無い型の関数
  - 戻り値の型を書いていない関数。例: TypeScript で型を省いた関数、Python で注釈の無い関数、Kotlin の式の本体
- 置き換えるのは `return` の値です。Rust では関数の本体の最後の式（`;` の無い式）も置き換えます。Rust では `return` を書かずに値を返すのがふつうだからです
- Go と同じく、次の文では作りません。真偽のリテラルを返す文（真偽の反転が壊す）と、すでにゼロの値を返す文です
  - すでにゼロの値かは、下の定数と同じ決まりで決めます。例: `number` を返す関数の `return 0.0`、`return 0x0`、`string` を返す関数の `return ''` は壊しません
  - 整数のゼロに `-` を付けたもの（`return -0`）もゼロとみなします。ただし TypeScript では壊します。数がすべて浮動小数点数なので、`-0` は `0` と別の値で、テストが `Object.is` で見分けられるからです
  - 浮動小数点数の `-0.0` は、どの言語でも壊します。テストが `0.0` と見分けられるからです
- 値がゼロの定数を返す文でも作りません。例: `export const OK = 0` のとき、`number` を返す関数の `return OK` は壊しません

定数は、同じファイルの宣言だけを構文で読みます。読むのは次の宣言のうち、値がリテラルのものです。

| 言語 | 読む宣言 |
|---|---|
| TypeScript | ファイルの一番外の `const`（`export const` を含む） |
| Python | モジュールの一番外の `NAME = 値`。ファイルの中に、その名前へのほかの代入も、その名前を取る import も、`global` も無いときだけ。import が取る名前は、`as` の後の名前か、`as` が無ければ import した名前です。`from m import NONE as OTHER` は `OTHER` を取り、`NONE` は取りません。`import a.b` は `a` を取ります |
| Rust | 関数と `impl` の外の `const` と `static`。`static mut` は読みません |
| Java | `final` の付いたフィールドと、インタフェースの定数 |
| Kotlin | 関数の外の `val` と `const val`。`open` か `abstract` の付いたものと、getter を持つものは読みません |

- 値がゼロかは、戻り値の型のゼロの値と比べて決めます。数は、`0`、`0.0`、`0x0`、`0L`、`0_u64` のどの書き方でも、値がゼロなら同じとみなします
- Java と Kotlin では、宣言したクラスの名前を付けて返す定数も読みます。例: 同じファイルに `object Defaults { const val ZERO = 0 }` があるとき、`return Defaults.ZERO` は壊しません。`companion object` の定数は、外側のクラスの名前を付けたもの（`Store.NONE`）として読みます
- Python だけは `int` と `float` を分けます。`0` と `0.0` は、テストが見分けられるからです。例: `float` を返す関数の `return RATE` は、`RATE = 0` でも `0.0` に壊します
- 次の名前は、値がゼロでも壊します
  - 再代入できる名前。例: TypeScript の `let`、Rust の `static mut`、Java の `final` の無いフィールド、Kotlin の `var`
  - ファイルの中で2回以上、違う値か読まない形で宣言した名前
  - 壊す関数の中で、引数かローカル変数として同じ名前を宣言したもの。クラスの名前を付けた定数では、そのクラスと同じ名前を宣言したもの
  - ほかのファイルで宣言した定数

ほかの決まりも Go と同じです。

- **アンカー**: 「関数 | ミューテーションの種類 | 行の字句 | 何番目か」でつくります。行の字句は、その行で始まる葉のノードの文字を、コメントを除いて空白1つでつないだものです。行を整形し直しても、行にコメントを足しても、アンカーは変わりません
- **入れ子の関数**: アロー関数、ラムダ、関数の中の `def`、クロージャ、無名クラスの中は壊しません。Go の関数リテラルと同じ扱いです。ただし、`const f = () =>` のアロー関数はそれ自体がシンボルなので、その本体を壊します
- **コンパイルできること**: 置き換えたあとのコードがコンパイルできるように、構文から分かる範囲で置き換えを選びます。それでもコンパイルできないミュータントは、テストのコマンドが失敗するので、捕まえたものとして扱われます。報告には出ません

## 文法

文法はバージョンを固定します。Go のバインディングが読める tree-sitter の言語 ABI は 13 から 15 です。それより新しい ABI 向けにビルドされた文法は、バインディングと一緒に上げます。

TypeScript は拡張子で文法を分けます。どちらの文法も、もう一方のファイルを読みきれないからです。

| 拡張子 | 文法 | もう一方の文法で読めない書き方 |
|---|---|---|
| `.ts`、`.mts`、`.cts` | TypeScript | `<string>x` の型の指定（TSX では JSX の要素と区別できない） |
| `.tsx`、`.js`、`.jsx`、`.mjs`、`.cjs` | TSX | JSX の要素 |

文法には、正しいコードでも読めない書き方があります。tree-sitter はそこで読むのを止めず、誤りのノードを挟んで先を読みます。そのため、ファイルの解析結果の多くは残りますが、誤りの近くの関数やテストは拾えないことがあります。手元のコードで見つかったものは次のとおりです。

| 言語 | 読めない書き方 |
|---|---|
| TypeScript | 型引数の付いたタグ付きテンプレート（styled-components の ``styled.div<{ open: boolean }>`…` ``）、JSX の文字列や本文の裸の `&` |
| Rust | `raw` という名前の変数への参照（`&raw`）。`&raw const` の構文と取り違える |
| Kotlin | アノテーションの引数の配列のリテラル（`[]`） |

こうしたファイルも読んだものとして扱い、`unknown/unread` には出しません（下の「意図して入れなかったもの」）。読めない書き方は文法を上げると減ります。

Kotlin の文法は、ファイルの直下で、引数のあるアノテーション（`@Suppress("x")`）が宣言の前の行に並ぶと、それを式として読むことがあります。2つ以上並ぶと、後ろの宣言まで式に取り込み、その宣言とテストを見落とします。そのため、こうしたアノテーションを空白に置き換えて、ファイルを読み直します。

- 置き換えはバイト数と改行を変えません。そのため、行番号も位置も元のファイルのままです
- 置き換えたアノテーションは別に覚えておき、すぐ後ろの宣言のものとして読みます。例: テストのクラスに付いた `@Disabled("理由")` は、そのクラスのテストをスキップします
- アノテーションの上の `/** */` コメントは、その宣言の doc コメントです

## 読めなかったファイル

| ルール | 種類 | 悪化になるとき |
|---|---|---|
| `unknown/unread` | 見つけるルール（人の確認） | この hadome のビルドが読めない、対応言語のファイル（純粋な Go のビルドが TypeScript に出会った場合など）が head で新しく現れた。終了コード `3` |

## 不変条件

1. どの言語も同じ解析結果を埋める。解析結果がどの言語から来たかを調べるルールは無い
2. 対応言語のファイルは、読むか、読めなかったと報告するかのどちらかで、無視されることは無い
3. 文字列とコメントの中の文字から、危険、import、シンボルは生まれない
4. 構文の解析が終わったあと、C の木は残らない。木は `parseWith` の中で写したらすぐ閉じる。tree-sitter のノード、木、カーソルは `parseWith` の外に出ず、読み手は `node` だけを受け取る。写した木をたどるときは、カーソルを含め C の API を呼ばない
5. ノードの ID（`Id()`）はノードのポインタ。同じノードなら同じ値で、写しが生きている間は変わらない。直す前の写しのノード（`lifted`）は、読み直した写しのどのノードとも違う ID を持つ
6. 写した木は、tree-sitter の見える木と同じ。ノードの並び、種類、名前付きかどうか、フィールド、バイトの範囲、行と桁がすべて一致する。だから、読み手の報告は C の木を直接たどった場合と同じになる。自己テストは、5言語の見本のファイルを読み、C の木と写しをノードごとに突き合わせる
7. 写した木と名前の表は、作ったあと変えない

## 意図して入れなかったもの

- 「コンストラクタで作った変数」を超える型の推定。それ以外のものへの呼び出しは未解決になる。ただし、関数を呼んだ結果のメソッドは数えない（「テストの中の値の種類」の「その場で書いた値」）
- 各モジュールの仕組みの隅の場合（テストの中で文字列で名指した `import()` のほかの動的な import、Python のパスの操作、Rust の `#[path]`、TypeScript の project references の別名のほかの部分）。外部か未解決として扱う
- TypeScript の `node_modules` のパッケージを名指す `extends`（`@tsconfig/node20/tsconfig.json`）と、`package.json` の `exports` の部分パスの表。どちらも、別名やパッケージのソースを決めることがまれだからです
- テストのファイルからしか import されないファイルを、テストの補助のファイルとみなすこと。役割は import を読む前に決めるので、import を読んでから役割を変えると、言語の読み方を2回に分けることになるからです
- 型を推定して決めるゼロの値（戻り値の型を書いていない関数や、利用者が定義した型）
- Cypress の `cy` で動かすテストと、Vue・Svelte のファイル。手元に実地で確かめるリポジトリが無いからです
- ほかのファイルの定数を読んで、値がゼロの定数を見分けること。import をたどるには言語ごとのモジュールの読み方が要り、`Mutants` はそれを持たないからです。読めない定数は壊すので、テストが見落とすことにはなりません
- Rust のマクロの呼び出し（`println!` など）を消すこと。マクロは、宣言や制御の流れを含むことがある
- Python の `is` と `in` を反転すること
- 構文の誤りのあるファイルを、読めなかったと報告すること。誤りのほとんどは、文法が正しいコードを読めずに出るもので、利用者がコードを直しても消せない確認になる
- 読み手が tree-sitter のカーソル（`TreeCursor`）で木をたどること。カーソルの位置からノードを取り出すたびに C を呼ぶので、写した木をたどるより遅くなります。カーソルで歩くのは、写すときの1回だけです
- C の木を残して、変わったファイルを増分で読み直すこと（`Tree.Edit`）と、tree-sitter のクエリ。どちらも C の木が要ります。hadome は各バージョンのファイルを1回ずつ読むだけなので、読み直す場面がありません
- 読み手が使わないノードのフラグ（`IsMissing`、`IsExtra`、`HasError` など）を写すこと。要るようになったら、写すものに足します
- 桁を UTF-16 や文字の数で数えること。桁は tree-sitter と同じくバイトで数えます
