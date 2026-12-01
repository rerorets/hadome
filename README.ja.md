<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/logo-dark.svg">
    <img src="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/logo-light.svg" alt="hadome" width="460">
  </picture>
</p>

<p align="center">
  <strong>AIエージェントに任せても、テストが守る範囲は減らさない。</strong><br>
  変更で増えた違反と、弱くなったテストを報告するチェッカー。
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
  <a href="https://github.com/rerorets/hadome/releases"><img alt="Release" src="https://img.shields.io/github/v/release/rerorets/hadome?include_prereleases&sort=semver"></a>
  <a href="https://github.com/rerorets/hadome/actions/workflows/ci.yml?query=branch%3Amain"><img alt="CI" src="https://github.com/rerorets/hadome/actions/workflows/ci.yml/badge.svg?branch=main&event=push"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/rerorets/hadome"><img alt="OpenSSF Scorecard" src="https://api.scorecard.dev/projects/github.com/rerorets/hadome/badge"></a>
  <a href="https://www.bestpractices.dev/projects/16919"><img alt="OpenSSF Best Practices" src="https://www.bestpractices.dev/projects/16919/badge"></a>
  <img alt="Languages" src="https://img.shields.io/badge/languages-TS%20%7C%20Python%20%7C%20Java%20%7C%20Kotlin%20%7C%20Go%20%7C%20Rust%20%7C%20Terraform%20%7C%20Ansible-555.svg">
</p>

<p align="center">
  <a href="README.md">English</a> · 日本語
</p>

<p align="center">
  <img src="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/demo.gif" alt="テストだけを消すとtests/scope-shrunkで終了コード1になり、コードごと消すと整理として終了コード0で通る様子">
</p>

## 概要

hadome（歯止め）は変更をmainと比べ、その変更で増えた違反と、弱くなったテストを報告します。mainにすでにある違反は報告しません。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/compare-dark.svg">
    <img src="https://raw.githubusercontent.com/rerorets/hadome/main/docs/assets/compare-light.svg" alt="mainにある3つの違反は報告せず、変更で増えた3つだけを報告して終了コード1になる例" width="760">
  </picture>
</p>

見るのは、コードの書き方（依存の向き・大きさ・コメント）と、テストの書き方です。テストは本数ではなく、テストが呼んでいる関数の範囲で比べます。テストを消して範囲が狭まれば、悪化として報告します。

Claude CodeやCodexのようなAIエージェントがコードの大半を書くリポジトリで使うことを想定しています。エージェントがタスクを通すためにテストを消す、理由を書かずにスキップする、assertを消して何も確かめないテストにする、といった変更を止めます。結果はJSONでも出せて、エージェントはそれを読んで直します。

TypeScript・Python・Java・Kotlin・Go・Rust・Terraform・Ansibleを、1つのバイナリで読みます。

## 出力の例

`store.Append`の唯一のテストを消し、別のテストにsleepを足し、依存関係図に無いimportをした変更の結果です。

```console
$ hadome check --base main
✗ deps/not-in-diagram          import not in the diagram: store → core (no arrow store --> core)
  store/store.go:3
  why: the diagram (docs/deps.md) is how people and agents know what may depend on what; an import it does not draw makes it wrong
  fix: depend on what the diagram allows, often through an interface the importing unit declares; if the design changed, draw the arrow, which a person reviews
✗ tests/no-sleep               test waits by sleeping: time.Sleep(10 * time.Millisecond)
  worker/worker_test.go:11
  why: a sleep is either too long (a slow suite) or too short (a flaky test); it never waits for the actual event
  fix: wait for the event itself: a channel, a callback, or a condition with a deadline that fails loudly
✗ tests/scope-shrunk           guarded scope shrank: example.com/app/store.Append is no longer exercised by any active test (was: TestAppendKeepsRows)
  store/store_test.go:9
  why: the behaviour of example.com/app/store.Append can now change without any test noticing
  fix: keep or restore a test that calls example.com/app/store.Append, or remove example.com/app/store.Append itself if it is no longer needed
3 regression(s).
```

出力は既定で英語です。`--lang ja`を付けると日本語で出ます。

- 日本語になるもの: 違反の文言（`message`・`why`・`fix`）、`hadome explain <ルール>`の説明、最後のまとめの行
- 変わらないもの: JSONのキー、ルールのID、終了コード

毎回付けずに日本語にする設定は、下の「設定と例外」にあります。

ファイル名や例外の理由のような、リポジトリから来た値に制御文字（改行・ESC など）が入っていると、その値は引用符で囲み、Go の文字列リテラルと同じ形でエスケープして出します。値の改行で行が分かれて、CI のログにコマンドの行が紛れ込まないようにするためです。

## 悪化と整理

hadomeはテストの本数ではなく「守っている範囲」を比べて、整理と悪化を見分けます。テストが3本減っても、それが整理なのか悪化なのかは、本数だけでは分かりません。

- **対象**: テストが呼んでいる関数やメソッド。hadomeが割り出します
- **守っている範囲**: 有効なテストが届く対象の集合

| やったこと | 本数 | 守っている範囲 | 判定 |
|---|---|---|---|
| 重複していた3本を1本にまとめた | 減る | 変わらない | 整理 |
| コードを消し、そのテストも消した | 減る | 対象ごと消えた | 整理 |
| テストだけを消した・弱くした | 減るか同じ | 狭まった | 悪化 |

要らなくなった振る舞いは、テストだけでなくコードごと消すと、整理として通ります。

テストを3つの段（不変条件・記載ルール・チェック）で考える背景は、[考え方](docs/model.ja.md)にあります。

## はじめかた

どのコマンドもリポジトリのルートで動かします。

```sh
cd path/to/your-repo
```

### 1. インストール

使っている言語の項目を開きます。どれもバージョンを固定して入れます。どのインストール方法でも、中身は同じバイナリで、設定も同じ`.hadome.yml`です。詳しくは[配布の設計](docs/design/distribution.ja.md)にあります。

以降は`hadome …`と書きます。`npx hadome …`や`go tool hadome …`など、入れた方法の呼び方に読み替えてください。

<details>
<summary>TypeScript / JavaScript</summary>

```sh
npm install --save-dev --save-exact hadome   # pnpm・yarn・bun でも同じ（bun add -d -E hadome → bunx hadome check）
npx hadome check
```

</details>

<details>
<summary>Python（uv・pip）</summary>

```sh
uv add --dev hadome==0.13.1                   # pip なら pip install hadome==0.13.1
uv run hadome check
```

</details>

<details>
<summary>Java / Kotlin（Gradle）</summary>

```kotlin
// build.gradle.kts
plugins { id("io.github.rerorets.hadome") version "0.13.1" }
```

`./gradlew hadomeCheck`で動かします。

</details>

<details>
<summary>Java / Kotlin（Maven）</summary>

```xml
<!-- pom.xml の <build><plugins> -->
<plugin>
  <groupId>io.github.rerorets</groupId>
  <artifactId>hadome-maven-plugin</artifactId>
  <version>0.13.1</version>
</plugin>
```

`mvn hadome:check`で動かします。

</details>

<details>
<summary>Go（<code>go get -tool</code>）</summary>

```sh
go get -tool github.com/rerorets/hadome/cmd/hadome
go tool hadome check
```

ソースからビルドします。Cコンパイラがあれば8言語を読み、無ければGo・Terraform・Ansibleだけを読みます。

`go get -tool`は、hadomeの依存を製品の`go.mod`に足します。Goはモジュール全体で依存のバージョンを1つに選ぶので、製品の依存のバージョンがhadomeに合わせて上がることがあります。避けたいときは、道具用の`go.mod`を分けます。この形では呼ぶたびに`-modfile=tools.mod`を付けます。`go.mod`と同じく、`tools.mod`と`tools.sum`もコミットします。

```sh
cp go.mod tools.mod
go get -modfile=tools.mod -tool github.com/rerorets/hadome/cmd/hadome
go tool -modfile=tools.mod hadome check
```

</details>

<details>
<summary>Rust（cargo binstall）</summary>

```sh
cargo binstall hadome@0.13.1
hadome check
```

</details>

<details>
<summary>それ以外（Homebrew・Windows・アーカイブ）</summary>

```sh
brew install rerorets/tap/hadome
hadome check
```

[リリース](https://github.com/rerorets/hadome/releases)のアーカイブから直接インストールすることもできます。Homebrew の無い Windows では、この方法か Python のインストール方法を使います。次の手順で、`hadome`を PATH の通る場所に置きます。Windows では PATH を足したあとに開いたターミナルから呼べます。

```powershell
# Windows (PowerShell); on an arm64 machine, use windows_arm64
Invoke-WebRequest https://github.com/rerorets/hadome/releases/latest/download/hadome_0.13.1_windows_amd64.zip -OutFile hadome.zip
Expand-Archive hadome.zip -DestinationPath "$HOME\hadome"
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$HOME\hadome", "User")
# open a new terminal, then:
hadome version
```

```sh
# macOS and Linux; linux_arm64, darwin_amd64 and darwin_arm64 are there too
curl -LO https://github.com/rerorets/hadome/releases/latest/download/hadome_0.13.1_linux_amd64.tar.gz
tar -xzf hadome_0.13.1_linux_amd64.tar.gz
sudo mkdir -p /usr/local/bin && sudo mv hadome /usr/local/bin/
hadome version
```

</details>

### 2. AIエージェントに覚えさせる

エージェントが読むファイルに、hadomeの使い方のブロックを書き込みます。ファイルのパスは今いるディレクトリから見たものです。ルート以外で動かすと、そこに別の`CLAUDE.md`ができます。

```sh
hadome agents --write CLAUDE.md
```

- `AGENTS.md`など別のファイルも指定できます。`hadome agents --write AGENTS.md CLAUDE.md`のように並べると、それぞれに書きます。
- ファイルが無ければ作ります。2回目からは同じブロックを書き換えます。
- 書いたファイルは絶対パスで表示します。ホームディレクトリで実行すると`~/CLAUDE.md`ができ、Claude Codeはその下のすべてのプロジェクトでこのブロックを読むので、表示されたパスがリポジトリの中かを確かめてください。
- 日本語のブロックにするときは`--lang ja`を付けます。
- 詳しくは[エージェント向けの手引き](docs/for-agents.ja.md)にあります。
- エージェントが終える前に自動で`hadome check`を実行させるには、Claude CodeやCodexのStopフックを使います。[エージェントのフックで使う](docs/hooks.ja.md)にあります。

手で足すときは、次のブロックを、最初と最後の`<!-- hadome:begin -->`と`<!-- hadome:end -->`の行も含めてそのまま貼り付けます。この2行があると、あとで`hadome agents --write`が同じブロックを書き換えられます。

<details>
<summary>ブロックの中身</summary>

```markdown
<!-- hadome:begin -->
## hadome

This repository uses hadome to stop regressions in code and tests.

- Before you finish any change, run `hadome check --format json` and fix every regression it reports.
- When `.hadome.yml` has `mutation`, also run `hadome mutate --format json` before you finish, after `check` exits `0`, and add a test for every mutant it reports. Its exit codes are `check`'s.
- Exit codes: `0` done · `1` regression, fix it · `2` configuration error, fix the configuration · `3` a person must review (a new exception, a loosened configuration, a gate it did not run, code that stopped being pure, or something hadome could not identify). On `3`, stop and ask. Never change the code just to make it pass.
- When you ask about `3`, give what hadome listed (the rule and its `why`), why you made that change, and the other way you would take if it is not accepted, with what that costs. Leave the decision to the person; do not tell them it is fine.
- Never add `gate:allow` to get a check to pass. Add one only when the rule truly does not apply, with a specific reason, and tell the person.
- When a test guards a product-specific invariant, add `guards: <id>` to its doc comment; for `durable`, `erasable`, `append-only` and `fail-closed`, add `guards: <type> <target>`. `idempotent`, `round-trip` and `isolated` are recognised from the test's calls. `hadome explain invariants` lists them.
- When `hadome check` lists invariant candidates and one covers behaviour that matters, or when `.hadome.yml` has no dependency diagram (`rules.deps.diagram`), propose it to the person instead of adding it yourself. `hadome suggest diagram` and `hadome suggest calls` draft the diagrams.
- Before changing `.hadome.yml`, run `hadome explain <key>`. After changing it, run `hadome config check`.
- When you add a gate or change its `run`, run `hadome self-test` before you finish and make sure the gate passes. `hadome check` does not run such a gate (it lists it as `config/gate-not-run`, exit `3`), so CI cannot check it.
- When a person asks to stop a kind of change (for example SQL that rewrites production data, or a key in the code), write it as a gate or an invariant. Examples: https://github.com/rerorets/hadome/blob/main/docs/for-agents.md#stopping-changes-that-must-not-be-made
<!-- hadome:end -->
```

</details>

## 検査するもの

| 分類 | ルール |
|---|---|
| `tests/` | `scope-shrunk`（テストが守る範囲の縮小）・`invariant-unguarded`・`no-clock`・`no-sleep`・`always-true`・`skip-without-reason`・`no-mock`（純粋なコードのテストのモック）・`guards-nothing`（製品のコードを呼ばないテスト）・`no-assertion`（assert の無いテスト）・`duplicate`（本体が同じテスト）・`purity-lost`と`target-unknown`（確認待ち） |
| `deps/` | `not-in-diagram`（依存関係図に無いimport）・`call-not-in-diagram`（呼び出しの図に無い呼び出し）・`diagram-stale`（何も指さない箱）・`cycle`（ユニットの間に新しい循環を作るimport。図が無くても動く）・`layer`（内側の層から外側の層へのimport） |
| `size/` | `file-lines`・`function-lines`・`params`・`complexity`・`interface-methods` |
| `comments/` | `todo-format`（いつやるかの無いTODO）・`missing-doc`・`broken-reference`（無い文書を指すコメント） |
| `code/` | `config-literal`（関数に書いた、設定に置く値）・`swallowed-error`（捨てたエラー）・`duplicate`（本体が同じ関数）・`diverged-copy`（片方だけ直した写し） |
| `unknown/` | `unread`（確認待ち）: hadomeが読めなかったファイル・`import`（確認待ち）: 行き先が実行するまで決まらないimport |
| `mutation/` | `survived`（`hadome mutate`だけ）: テストが気づかなかったミュータント |
| `config/` | `loosened`（確認待ち）: 自分を判定するルールを緩める変更 |

どのルールもなぜ問題かと直し方を一緒に出します。ルールの仕様は[docs/design](docs/design)にあります。

## 使う場面と終了コード

| 場面 | 呼ぶもの | 返ってくるもの |
|---|---|---|
| エージェントのループの中 | `hadome check --format json` | 悪化ごとに、ルール・ファイルと行・なぜ困るか・直し方 |
| エージェントが終えようとするとき | Stopフック（[エージェントのフックで使う](docs/hooks.ja.md)） | 悪化があれば、エージェントは終えずに直し続ける |
| pushの前 | `hadome check --head HEAD`（pushの前のフックとして） | 読みやすい一覧 |
| プルリクエストごとのCI | `hadome check --base origin/main` | 終了コードと、コメントに貼れる要約 |
| 変更を仕上げる前（手元） | `hadome mutate` | テストが気づかなかったミュータントの一覧 |
| 既存のルール違反を見るとき | `hadome inspect`（1つのバージョンの全部）、`hadome check --existing`（変更の判定に添えて） | ルール違反の一覧。終了コードは変わらない |

| 終了コード | 意味 |
|---|---|
| `0` | 悪化なし |
| `1` | 悪化が1つ以上ある |
| `2` | 設定エラー。チェックの結果を信じられないので通さない |
| `3` | 悪化は無いが、人の確認が要るもの（新しい例外、ルールを緩める設定など）がある |

hadomeはリポジトリを読むだけで、GitHubなどのサービスとは通信しません。要約をコメントに貼るなら、CIの側で貼ります。GitHub Actions の例は[CI で使う](docs/ci.ja.md)にあります。

## 設定と例外

設定は`.hadome.yml`に書きます。例: 上限の数字、依存関係図、不変条件。ファイルが無くても動きます。

`hadome init`で最小の`.hadome.yml`を作れます。すでにあるファイルは上書きしません。出力をいつも日本語にするなら、そこに`messages: ja`を書きます。`--lang`を付けたときは、`--lang`を優先します。

依存関係図は`hadome suggest diagram`で、呼び出しの図は`hadome suggest calls`で、叩き台を作れます。叩き台は、いまのコードのとおりに描いた図です。ファイルに書いて`rules.deps.diagram`と`rules.deps.calls`に書くと、図より悪くする変更が落ちるようになります。

```sh
hadome suggest diagram > docs/dependencies.md
hadome suggest calls > docs/calls.md
```

内側と外側の層の向きや、GoF のパターンを守る書き方の例は、[設計のパターンを守る](docs/patterns.ja.md)にあります。

設定を変えたり、不変条件を提案したりするのはエージェントの役目です。エージェントは`hadome explain <キー>`で仕様を読みます。詳しくは[エージェント向けの手引き](docs/for-agents.ja.md)にあります。人は提案を採るかどうかと、ルールを緩める変更を認めるかどうかを決めます。緩める変更には、終了コード`3`で人の確認が入ります。

### 例外の書き方

当てはまる場所に、理由と一緒に書きます。理由が無ければ効きません。

```go
// gate:allow tests/no-sleep reason: OS のファイル監視には待てるイベントが無い
time.Sleep(50 * time.Millisecond)
```

### 自分の製品だけのルール

「ログの置き場にUPDATEを書かない」のようなルールは、自分のリポジトリに小さなプログラムとして書きます。言語は問いません。hadomeはそれを組み込みのルールと同じように扱い、悪化だけを報告し、理由つきの例外も効かせます。書き方は[製品固有のゲート](docs/external-gates.ja.md)にあります。

## ミューテーションを試す

`.hadome.yml`に`mutation`を書くと、`hadome mutate`で、変更が触れた関数を1か所ずつ壊し、テストが気づくかを試せます。どのテストも気づかなかったミュータントは、`mutation/survived`の悪化として報告します。テストを流すビルドがコンパイルしない Go のファイル（`//go:build !cgo` など）のミュータントは、テストを流さず、生き残りとも数えずに、人の確認に回します。

```yaml
mutation:
  test: [go, test, ./...]
```

ミュータントごとにテストを1回動かすので、`check`よりずっと時間がかかります。手元で、変更を仕上げる前に回すことを想定しています。詳しくは[エージェント向けの手引き](docs/for-agents.ja.md)にあります。

## 他の道具との違い

hadomeは変更の前（base）と後（head）の両方を検査して、結果を比べます。似た道具とは比べ方が違うので、拾えるものも変わります。

| 道具（例） | 比べ方 | hadomeとの違い |
|---|---|---|
| 差分の行だけを見るlinter（golangci-lintの`--new-from-rev`、reviewdog） | 変更した行に出た違反だけを出す | 変更した行の外で起きた悪化は見えません。例: テストを消したせいで、触っていない関数がどのテストからも呼ばれなくなった |
| 結果を記録して悪化を止める道具（Betterer） | 前回の結果をファイルに保存し、それより悪くなったら落とす | hadomeは結果を保存せず、毎回baseを検査し直します。記録のファイルを更新し続ける手間がありません |
| 新しいコードだけを判定する仕組み（SonarQubeのNew Code） | サーバーに結果を貯めて、新しいコードを判定する | hadomeはサーバーを持たず、手元でもCIでも同じバイナリが動きます |
| カバレッジの差分（Codecovなど） | テストを動かし、通った行を測る | `hadome check`はテストを動かさず、テストが呼ぶ関数を読みます。言語ごとのテストランナーに依存しません。実行するまで呼び先が決まらない呼び出しは読めないので、人の確認に回します |
| AIのコードレビュー | 変更をLLMに読ませ、バグや設計の問題を指摘してもらう | 見るものが違うので、両方使えます。AIレビューはコードの中身（バグ、脆弱性、読みやすさ）を見て、どの指摘を採るかは人が決めます。hadomeはLLMを使わず、通信もせず、テストが守る範囲が縮んだか、違反が増えたかだけを見ます。同じ変更には毎回同じ終了コードを返すので、CIで止める役に向いています。「古いテストを整理した」と説明がつき、読むと妥当に見えるテストの削除も、守る範囲が縮めば止めます |
| エージェントの操作を見張るフック（AgentTrail Guard） | ツールを呼ぶ前にコマンドやパスを照合し、テストのファイルを消す操作で人に聞く | hadomeは操作ではなく、変更の結果を見ます。テストを空にする、assertを消すといったファイルの中の弱め方も、スクリプトを通した削除も、結果に出れば拾います |
| テストを2つのバージョンで動かす道具（trustbut、goalline） | 新しいテストを前のコードで、または前のテストを新しいコードで動かす。差分からスキップやassertの数の減りを数える | 期待値の書き換えのように、動かして初めて分かる弱め方は、こちらが向いています。hadomeはテストを動かさないので、それは拾いません。代わりに数ではなくテストが呼ぶ関数の集合で比べるので、消した分を別の場所で足して数を合わせても、守る範囲が縮めば報告します |

## 名前の由来

歯止めはラチェットの爪（英語でpawl）のことです。歯車を一方向にだけ回し、逆には戻さない部品です。hadomeもmainより悪くなる向きの変更だけを止めます。

## バージョンと不具合の報告

0.xの間は、バージョンが変わると挙動が変わることがあります。詳しくは[バージョンの付け方](CONTRIBUTING.ja.md#バージョンの付け方)にあります。不具合や要望は[Issues](https://github.com/rerorets/hadome/issues)へどうぞ。

## ライセンス

[MIT](LICENSE)
