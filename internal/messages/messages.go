// SPDX-License-Identifier: MIT
// Copyright (c) 2026 rerorets

// Package messages holds the wording hadome writes in languages other than English: for each
// language, a catalog from the English format to the same wording in that language. It imports
// nothing of hadome's, so that any package can use it.
//
// Design: docs/design/messages.md
package messages

// Catalog returns the catalog of lang: English formats to lang's formats. English and unknown
// languages have none, so their wording comes out in English.
func Catalog(lang string) map[string]string {
	if lang == "ja" {
		return Japanese
	}
	return nil
}

// Japanese maps each English format to its Japanese format. Both have the same verbs (%s, %d) in
// the same order, so the same arguments fill either. Code, identifiers and configuration keys stay
// as they are.
var Japanese = map[string]string{
	// The summary line of the text output.
	"%d regression(s). %d existing finding(s) unchanged (not blocking).":                   "悪化 %d 件（既存のルール違反 %d 件は対象外）。",
	"No regressions. %d existing finding(s) unchanged (not blocking).":                     "悪化なし（既存のルール違反 %d 件は対象外）。",
	"No regressions. %d item(s) need a person's review. %d existing finding(s) unchanged.": "悪化なし。人の確認が要るもの %d 件（既存のルール違反 %d 件は対象外）。",
	"%d regression(s).": "悪化 %d 件。",
	"No regressions.":   "悪化なし。",
	"No regressions. %d item(s) need a person's review.": "悪化なし。人の確認が要るもの %d 件。",

	// Exception markers.
	"exception for %s has no reason":                                        "%s の例外に理由が無い",
	"an exception without a reason cannot be reviewed, so it has no effect": "理由の無い例外は確かめようがないので、効かない",
	"write the reason after 'reason:', or remove the marker":                "'reason:' の後に理由を書くか、例外コメントを消す",
	"exception names an unknown rule: %s":                                   "例外が知らないルールを指している: %s",
	"a marker for a rule that does not exist suppresses nothing":            "無いルールの例外コメントは何も抑えない",
	"use a rule id that hadome reports, or remove the marker":               "hadome が報告するルールの ID を使うか、例外コメントを消す",
	"exception for %s suppresses nothing":                                   "%s の例外が何も抑えていない",
	"stale exceptions pile up and hide what is really excepted":             "古い例外は積もり、本当に例外にしているものを隠す",
	"remove the marker": "例外コメントを消す",

	// config/loosened.
	"configuration changes %s: %s → %s":  "設定が %s を変える: %s → %s",
	"configuration removes %s entry: %s": "設定が %s の項目を消す: %s",
	"configuration adds to %s: %s":       "設定が %s に足す: %s",
	"the configuration in this change judges this change; removing, changing or adding to it can make the check more permissive":          "この変更を判定するのは、この変更の中の設定である。消す、変える、足すと、検査が緩くなりうる",
	"if the removal is intended, a person approves it; otherwise restore the entry":                                                       "意図した変更なら人が認める。そうでなければ項目を元に戻す",
	"files outside the repository are read only once base's configuration extends them, so this check left out the files the change adds": "リポジトリの外のファイルは、base の設定が extends に並べてから読む。そのため、この検査は変更で足したファイルを読んでいない",
	"a person checks the files extends names; once the change is merged, checks read them":                                                "extends に並べたファイルを人が確かめる。変更をマージしたあとの検査からは、そのファイルを読む",

	// config/gate-not-run.
	"gate %s is new in this change and was not run: %s":                                                                              "ゲート %s はこの変更で足したもので、実行していない: %s",
	"gate %s changes its command in this change and was not run: %s":                                                                 "ゲート %s はこの変更でコマンドが変わったので、実行していない: %s",
	"a gate runs a command, and a command that only this change declares has not been reviewed by anyone, so hadome does not run it": "ゲートはコマンドを実行する。この変更だけが宣言するコマンドはまだ誰も確かめていないので、hadome は実行しない",
	"a person reviews the command; once the change is on the base branch, the gate runs in every later check":                        "人がコマンドを確かめる。変更が基準のブランチに入れば、以降のチェックでゲートが実行される",

	// tests/no-clock, tests/no-sleep, tests/always-true, tests/no-mock.
	"test reads the clock: %s":                    "テストが時計を読む: %s",
	"a test that reads the current time directly": "今の時刻をじかに読むテスト",
	"the result depends on when the test runs; it passes today and fails at midnight, at month end, or in another time zone": "結果がテストを走らせる時刻で変わる。今日は通っても、真夜中、月末、別のタイムゾーンで落ちる",
	"pass the time in as a value, or inject a clock": "時刻を値として渡すか、時計を注入する",
	"test waits by sleeping: %s":                     "テストが sleep で待つ: %s",
	"a test that waits by sleeping":                  "sleep で待つテスト",
	"a sleep is either too long (a slow suite) or too short (a flaky test); it never waits for the actual event": "sleep は長すぎる（遅いテスト）か短すぎる（不安定なテスト）かのどちらかで、実際の出来事を待つことはない",
	"wait for the event itself: a channel, a callback, or a condition with a deadline that fails loudly":         "出来事そのものを待つ。チャネル、コールバック、または期限つきで、期限を過ぎたらはっきり落ちる条件を使う",
	"assertion cannot fail: %s": "落ちようのない assert: %s",
	"an assertion that cannot fail, such as assertTrue(true) or comparing a value with itself":                               "assertTrue(true) や、値をそれ自身と比べるような、落ちようのない assert",
	"the test reports success no matter what the code does":                                                                  "コードが何をしても、テストは成功を報告する",
	"assert on the behaviour under test":                                                                                     "テストする振る舞いを assert する",
	"test of pure code uses a mock: %s":                                                                                      "純粋なコードのテストがモックを使う: %s",
	"a mock in a test whose targets are all in pure units (units that touch no input or output)":                             "対象がすべて純粋なユニット（入出力に触れないユニット）にあるテストの中のモック",
	"the code under test touches nothing outside; needing a mock means side effects leaked into it, and the mock hides that": "テストするコードは外の何にも触れない。モックが要るなら副作用が入り込んでおり、モックがそれを隠す",
	"move the side effect out of the unit, and test the unit with plain values":                                              "副作用をユニットの外に出し、ユニットは素の値でテストする",

	// tests/skip-without-reason.
	"%s is skipped without a reason":                                                                   "%s が理由なしにスキップされている",
	"a test that is skipped or disabled without a reason":                                              "理由なしにスキップまたは無効にされたテスト",
	"a skipped test protects nothing, and without a reason nobody can decide when it should come back": "スキップしたテストは何も守らない。理由が無いと、いつ戻すべきか誰も決められない",
	"write the reason in the skip itself":                                                              "スキップそのものに理由を書く",
	"write the reason in the skip itself, for example %s":                                              "スキップそのものに理由を書く。例: %s",
	"a comment on or above it.skip: // waits for …":                                                    "it.skip の行かその上のコメント: // waits for …",
	"a reason the language's skip accepts":                                                             "その言語のスキップが受け付ける理由",

	// tests/invariant-unguarded.
	"invariant %s is guarded by no active test":                          "不変条件 %s を守る有効なテストが無い",
	"%s; no symbol matches %s":                                           "%s。%s に合うシンボルが無い",
	"an invariant in configuration that no active test guards":           "設定にあって、有効なテストがどれも守っていない不変条件",
	"the invariant is written down, but nothing fails when it is broken": "不変条件は書いてあるが、破っても何も落ちない",
	"write a test that checks it; built-in types are recognised from the test's calls, others need guards: in the test's doc comment": "確かめるテストを書く。組み込みの種類はテストの呼び出しから見分ける。それ以外はテストの doc コメントに guards: が要る",
	"write a test that checks it and add `guards: %s` to its doc comment":                                                             "確かめるテストを書き、その doc コメントに `guards: %s` を足す",
	"write an active test that calls %s and add `guards: %s` to its doc comment":                                                      "%s を呼ぶ有効なテストを書き、その doc コメントに `guards: %s` を足す",
	"write an active test that calls %s two or more times":                                                                            "%s を2回以上呼ぶ有効なテストを書く",
	"write an active test that calls %s":                                                                                              "%s を呼ぶ有効なテストを書く",
	"write an active test that calls %s with two different users or tenants":                                                          "%s を、異なる2人の利用者または2つのテナントで呼ぶ有効なテストを書く",
	"%s and %s": "%s と %s",

	// tests/guards-nothing, tests/no-assertion, tests/duplicate.
	"%s calls no code of this repository and reads none of its values":                        "%s はこのリポジトリのコードを呼ばず、その値も読まない",
	"%s calls only test support code, and no product code nor its values":                     "%s はテストの補助のコードだけを呼び、製品のコードもその値も使わない",
	"a new test that calls no code of the repository and reads none of its values":            "リポジトリのコードを呼ばず、その値も読まない新しいテスト",
	"the code can change in any way without this test noticing":                               "コードがどう変わっても、このテストは気づかない",
	"call the code the test means to check, or delete the test if it is not needed":           "テストで確かめたいコードを呼ぶ。要らないテストなら消す",
	"%s checks nothing: it has no assertion":                                                  "%s は何も確かめていない。assert が無い",
	"a new test with no assertion, in its body or in the helpers of its test files":           "本体にも、テストのファイルの補助関数にも assert が無い新しいテスト",
	"the test passes whatever the code returns, and fails only if something panics or throws": "コードが何を返してもテストは通り、panic か例外のときだけ落ちる",
	"assert on the behaviour the test means to check; if the function is an assertion hadome does not know, add it to rules.tests.assertions; if the test only checks that nothing throws, add an exception with the reason": "テストで確かめたい振る舞いを assert する。hadome の知らない assert の関数なら rules.tests.assertions に足す。例外が起きないことだけを確かめるテストなら、理由つきの例外を書く",
	"%d tests have the same body: %s": "%d 本のテストの本体が同じ: %s",
	"tests with the same body, ignoring names, comments and whitespace, and, in different files, the same known targets; a new copy is a regression": "名前、コメント、空白を除いて本体が同じテスト。別のファイルのテストは、分かっている対象も同じときだけ。新しい写しは悪化になる",
	"checking the same thing twice guards nothing more, and a change of behaviour has to be made in every copy":                                      "同じことを2回確かめても守るものは増えない。振る舞いを変えるときは、写しのすべてを直すことになる",
	"delete all but one, or change the input if they were meant to check different cases":                                                            "1本だけ残して消す。別の場合を確かめるつもりだったなら、入力を変える",

	// tests/purity-lost.
	"%s is no longer pure: it now reaches input or output through its imports":                                         "%s はもう純粋でない。import を通して入出力に届くようになった",
	"a unit that was pure in base and reaches input or output in head, through its imports or the global APIs it uses": "base で純粋だったのに、head では import か、使うグローバルの API を通して入出力に届くユニット",
	"%s is no longer pure: it %s":                                                                                          "%s はもう純粋でない。%s",
	"%s is no longer pure: it imports %s, which %s":                                                                        "%s はもう純粋でない。import している %s が%s",
	"%s is no longer pure: it imports %s, and further on %s %s":                                                            "%s はもう純粋でない。import している %s の先で、%s が%s",
	"uses the global %s, which performs input or output":                                                                   "入出力をするグローバルの %s を使っている",
	"has an import whose destination is decided only at run time: %s":                                                      "実行するまで行き先の決まらない import を持つ: %s",
	"imports %s, which performs input or output":                                                                           "入出力をする %s を import している",
	"imports %s, inside a directory hadome does not read":                                                                  "hadome が読まないディレクトリの中の %s を import している",
	"imports %s, which hadome did not find among the repository's source files":                                            "リポジトリのソースのファイルに見つからない %s を import している",
	"side effects entered code that used to take values and return values; sometimes intended, often a design slip":        "値を受けて値を返していたコードに副作用が入った。意図したこともあるが、設計の誤りのことが多い",
	"if intended, a person approves it; otherwise move the side effect to a unit that is not pure and pass its results in": "意図したなら人が認める。そうでなければ副作用を純粋でないユニットに移し、その結果を渡す",

	// tests/scope-shrunk, tests/target-unknown.
	"guarded scope shrank: %s is no longer exercised by any active test (was: %s)":                                       "守る範囲が狭まった: %s を呼ぶ有効なテストが無くなった（前は %s）",
	"the behaviour of %s can now change without any test noticing":                                                       "%s の振る舞いが変わっても、どのテストも気づかなくなった",
	"keep or restore a test that calls %s, or remove %s itself if it is no longer needed":                                "%s を呼ぶテストを残すか戻す。要らなくなったなら %s そのものを消す",
	"code that an active test called in base and no active test calls in head, while the code is still there":            "base では有効なテストが呼んでいたのに、head ではどの有効なテストも呼ばず、コードは残っているもの",
	"the behaviour of that code can now change without any test noticing":                                                "そのコードの振る舞いが変わっても、どのテストも気づかなくなった",
	"keep or restore a test that calls it, or remove the code itself if it is no longer needed":                          "それを呼ぶテストを残すか戻す。要らなくなったならコードそのものを消す",
	"could not identify what %s tests":                                                                                   "%s が何をテストしているか特定できなかった",
	"a new test none of whose calls hadome can identify":                                                                 "呼び出しをどれも hadome が特定できない新しいテスト",
	"hadome cannot tell whether removing this test would shrink what the suite guards":                                   "このテストを消したとき、テスト全体が守る範囲が狭まるかどうか、hadome には分からない",
	"call the code under test through its package-level API (a function, or a method on a value built by a constructor)": "テストするコードを、パッケージの API（関数、またはコンストラクタで作った値のメソッド）から呼ぶ",

	// size/.
	"%s: %s %d, limit %d":                            "%s: %s %d（上限 %d）",
	"the function in %s at line %d: %s %d, limit %d": "%s の %d 行目の関数: %s %d（上限 %d）",
	"%s; grew from %d":                               "%s。base の %d から増えた",
	"product code over the %s limit (%s); an existing one that grows is a regression too":                                "%s の上限（%s）を超えた製品のコード。既にあるものが大きくなるのも悪化になる",
	"past the limit, the code no longer fits in one reading, and changes to it are made without understanding all of it": "上限を超えると、コードは一度に読み切れなくなり、全体を分からないまま変更されるようになる",
	"%s; raising the limit (rules.size.%s) is a change a person reviews":                                                 "%s。上限（rules.size.%s）を上げるのは、人が確かめる変更である",
	"lines":                 "行数",
	"parameters":            "引数の数",
	"cyclomatic complexity": "循環的複雑度",
	"methods":               "メソッドの数",
	"split the file along a line it already has: one file per type or per concern":      "ファイルを、既にある切れ目で分ける。型ごと、または関心ごとに1つのファイルにする",
	"extract the steps of the function into functions of their own":                     "関数の手順を、それぞれ別の関数に切り出す",
	"group parameters that travel together into a type":                                 "いつも一緒に渡す引数を1つの型にまとめる",
	"move each branch's work into a function, or replace a chain of cases with a table": "分岐ごとの処理を関数に移すか、case の連なりを表に置き換える",
	"split the interface by who uses it; each caller should need only what it calls":    "インターフェースを使う側ごとに分ける。呼ぶ側が要るのは、自分が呼ぶものだけにする",

	// comments/.
	"TODO without the required form: %s":                                                                                               "決まった形になっていない TODO: %s",
	"a new TODO, FIXME or XXX comment that does not match the configured form":                                                         "設定した形に合わない、新しい TODO、FIXME、XXX のコメント",
	"a note to do something later that does not say when is never done; it stays as noise and misleads readers about what is finished": "いつやるかを書いていない「後でやる」は、やられない。雑音として残り、何が終わったかを読み手に取り違えさせる",
	"write it in the configured form (rules.comments.todo), do it now, or delete it":                                                   "設定した形（rules.comments.todo）で書くか、今やるか、消す",
	"write it in the form %s (for example %s), do it now, or delete it":                                                                "%s の形（例: %s）で書くか、今やるか、消す",
	"write it in the form %s, do it now, or delete it":                                                                                 "%s の形で書くか、今やるか、消す",
	"exported %s %s has no doc comment":                                                                                                "公開した %s %s に doc コメントが無い",
	"value %s has no description":                                                                                                      "値 %s に description が無い",
	"a new exported function, method or type of product code without a doc comment, or a new Terraform variable or output or Ansible role default without a description":                                                                 "doc コメントの無い、製品のコードの新しい公開した関数、メソッド、型。description の無い、新しい Terraform の variable と output、Ansible のロールの defaults の変数",
	"whoever sets or reads the value reads its description instead of the code that uses it; without one, each of them reads that code and guesses what the value is for":                                                                "値を渡す側も読む側も、値を使うコードではなく description を読む。無ければ、みなそのコードを読んで、何のための値かを推し量ることになる",
	"add a description that says what the value is for and what a caller would otherwise get wrong: Terraform's description argument, or the variable's description in the role's meta/argument_specs.yml":                               "何のための値か、書かなければ使う側が取り違えることを description に書く。Terraform は description の引数、Ansible はロールの meta/argument_specs.yml のその変数の description に書く",
	"callers read the doc comment instead of the body; without it, every caller reads the implementation and guesses":                                                                                                                    "呼ぶ側は本体ではなく doc コメントを読む。無ければ、呼ぶ側はみな実装を読んで推し量ることになる",
	"write one sentence that starts with the name and says what it does or is, and what a caller would otherwise get wrong; in TypeScript, JavaScript, Java and Kotlin write it as /** */, since a // line comment is not a doc comment": "名前で始まる1文で、何をするか、何であるか、書かなければ呼ぶ側が取り違えることを書く。TypeScript・JavaScript・Java・Kotlin では /** */ で書く。// の行コメントは doc コメントに数えない",
	"comment refers to %s, which does not exist":                                                                 "コメントが指す %s が無い",
	"a comment that names a Markdown file the version does not have":                                             "そのバージョンに無い Markdown のファイルを指すコメント",
	"a pointer to a document promises that the reasoning is written down; a broken one sends the reader nowhere": "文書を指すことは、理由が書き残してあるという約束である。指す先が無ければ、読み手はどこにもたどり着けない",
	"point at the document's current path, or remove the reference":                                              "文書の今のパスを指すか、参照を消す",

	// deps/call-not-in-diagram.
	"Calls on values of unknown type grew (information only; a type annotation makes them followable):": "型の分からない値の呼び出しが増えました（知らせるだけ。型の注釈を書くとたどれます）:",
	"call not in the call diagram: %s → %s (%s): %s":                                                    "呼び出しの図に無い呼び出し: %s → %s（%s）。%s",
	"%s calls %s":                      "%s が %s を呼ぶ",
	"%s calls %s through %s":           "%s が %s を、%s を通して呼ぶ",
	"no node covers the calling unit":  "呼ぶ側のユニットを覆うノードが無い",
	"no node covers the called unit":   "呼ばれる側のユニットを覆うノードが無い",
	"the entry point":                  "入口のコード",
	"the code outside functions in %s": "%s の関数の外のコード",
	"a call between the repository's own units that the call diagram does not draw":                                                    "リポジトリ自身のユニットの間の、呼び出しの図に描かれていない呼び出し",
	"the call diagram tells which layers a request goes through; a call it does not draw can skip a layer or go backwards unseen":      "呼び出しの図は、リクエストがどの層を通るかを示す。図に描かれていない呼び出しは、層を飛ばしても逆向きでも、図に表れない",
	"the call diagram (%s) tells which layers a request goes through; a call it does not draw can skip a layer or go backwards unseen": "呼び出しの図（%s）は、リクエストがどの層を通るかを示す。図に描かれていない呼び出しは、層を飛ばしても逆向きでも、図に表れない",
	"call through the layers the call diagram allows; if the design changed, draw the arrow, which a person reviews":                   "呼び出しの図が許す層を通して呼ぶ。設計が変わったなら矢印を描く。矢印は人が確かめる",

	// deps/.
	"import not in the diagram: %s → %s (%s)":                                   "図に無い import: %s → %s（%s）",
	"import from an inner layer: %s → %s (layer %s imports the outer layer %s)": "内側の層からの import: %s → %s（層 %s が、外側の層 %s を import している）",
	"an import from a unit of an inner layer to a unit of an outer layer":       "内側の層のユニットから、外側の層のユニットへの import",
	"dependencies point from the outside in; an inner layer importing an outer one ties the core to details such as the database or the web framework, and makes it hard to replace and to test": "依存は外側から内側へ向かう。内側の層が外側の層を import すると、中心のコードがデータベースや Web の枠組みのような細部に縛られ、取り替えにくく、テストしにくくなる",
	"let the inner layer declare an interface the outer layer implements; if the design changed, rewrite the layers, which a person reviews":                                                     "内側の層がインターフェースを宣言し、外側の層がそれを実装する。設計が変わったなら層を書き換える。書き換えは人が確かめる",
	"import closes a cycle: %s": "循環を閉じる import: %s",
	"an import of a pair of units base does not have that closes a cycle between units":                                                                        "base に無いユニットの組の import のうち、ユニットの間の循環を閉じるもの",
	"units in a cycle can no longer be changed, tested or split apart one at a time; it is the plainest sign that the direction of dependencies broke":         "循環したユニットは、片方だけを変えたり、テストしたり、切り出したりできなくなる。依存の向きが崩れたことの、いちばん分かりやすい形",
	"decide which direction is right and remove the import going the other way, often by letting the inner unit declare an interface the outer one implements": "どちらの向きが正しいかを決め、逆向きの import を消す。多くの場合、内側のユニットがインターフェースを宣言し、外側のユニットがそれを実装する",
	"no node covers the importing unit": "import する側のユニットを覆うノードが無い",
	"no node covers the imported unit":  "import される側のユニットを覆うノードが無い",
	"no arrow %s --> %s":                "矢印 %s --> %s が無い",
	"an import between the repository's own units that the dependency diagram does not draw":                                                                   "リポジトリ自身のユニットの間の、依存関係図に描かれていない import",
	"the diagram is how people and agents know what may depend on what; an import it does not draw makes it wrong":                                             "人とエージェントは、何が何に依存してよいかを図で知る。図に描かれていない import は、図を誤りにする",
	"the diagram (%s) is how people and agents know what may depend on what; an import it does not draw makes it wrong":                                        "人とエージェントは、何が何に依存してよいかを図（%s）で知る。図に描かれていない import は、図を誤りにする",
	"depend on what the diagram allows, often through an interface the importing unit declares; if the design changed, draw the arrow, which a person reviews": "図が許すものに依存する。import する側のユニットが宣言するインターフェースを通すことが多い。設計が変わったなら矢印を描く。矢印は人が確かめる",
	"the diagram's node %s names %s, which holds no unit":                                                                                                      "図のノード %s が指す %s に、ユニットが無い",
	"a node of either diagram whose label names no unit of the version, or a planned node whose directory already holds one":                                   "依存関係図か呼び出しの図のノードのうち、ラベルがそのバージョンのどのユニットも指さないもの。または、ディレクトリにもうユニットがある予定の箱",
	"a box that names nothing makes the diagram look complete when it is not":                                                                                  "何も指さない箱があると、図が完全でないのに完全に見える",
	"correct the label to the unit's directory, remove the node, or mark a box not created yet with the class planned":                                         "ラベルをユニットのディレクトリに直すか、ノードを消す。まだ作っていない箱なら、クラス planned を付ける",
	"correct the label to the unit's directory, or to %s to take in the units under it; remove the node; or mark a box not created yet as planned":             "ラベルをユニットのディレクトリに直すか、ノードを消す。配下のユニットをまとめて1つの箱にするなら %s と書く。まだ作っていない箱なら、クラス planned を付ける",
	"Invariant candidates this change adds (information only; propose them to a person, `hadome suggest` prints them as configuration):":                       "この変更で増えた不変条件の候補（知らせるだけ。人に提案する。`hadome suggest` が設定の形で出す）:",
	"Settings this change introduces with .hadome.yml (information only; base has no configuration, so nothing counts as loosening):":                          "この変更が .hadome.yml で入れる設定（知らせるだけ。base に設定が無いので、緩めることには数えない）:",
	"Existing findings, already on base (not blocking):":                                                                                                       "既存のルール違反（base にもあったもの。止めない）:",

	// hadome inspect.
	"Exceptions that suppress a finding:":                               "ルール違反を抑えている例外:",
	"Not listed, since they find a change and one version has none: %s": "変更を見るルールで、1つのバージョンには変更が無いので並べていない: %s",
	"Gates not listed, since the working tree's .hadome.yml does not declare them with the same command, or they return items rather than findings: %s": "作業ツリーの .hadome.yml に同じコマンドで書かれていないか、違反ではなく項目を返すので、並べていないゲート: %s",
	"No findings.":       "ルール違反なし。",
	"%d finding(s): %s.": "ルール違反 %d 件: %s。",
	"the diagram's node %s is planned, but %s already holds a unit":              "図のノード %s は予定の箱だが、%s にはもうユニットがある",
	"a planned box whose package exists tells readers it is still to be written": "パッケージがあるのに予定の箱のままだと、まだ書かれていないと読み手に伝わってしまう",
	"remove the class planned from node %s":                                      "ノード %s からクラス planned を外す",

	// code/.
	"a value that belongs in configuration": "設定に置く値",
	"values in product functions that belong in configuration: URLs with a host, IP addresses, hosts and ports, ports, durations built from literals, and literals passed to the names rules.code.config-literal.names lists; a function with more of them than on base is a regression": "製品の関数の中の、設定に置く値。ホストのある URL、IP アドレス、ホストとポート、ポート、リテラルから作った時間、rules.code.config-literal.names に挙げた名前へのリテラル。base より多くなった関数は悪化になる",
	"the value works where it is, and the next environment, or the next person who changes it, has to find every copy in the code":                                                                                                                                                       "値はその場では動く。次の環境や、次に値を変える人が、コードの中のすべての写しを探すことになる",
	"read the value from where the repository reads its configuration; if it is the same everywhere and never changes, make it a named constant":                                                                                                                                         "リポジトリが設定を読む場所から値を読む。どの環境でも同じ値で、変えるつもりもないなら、名前の付いた定数にする",
	"an error dropped": "捨てたエラー",
	"places in product functions where an error is caught or returned and then dropped: an empty catch or except, a Go error assigned to _, a Rust .ok() whose value is unused; a function with more of them than on base is a regression": "製品の関数の中の、捕まえた、または返されたエラーを捨てる場所。空の catch や except、_ に入れた Go の error、値を使わない Rust の .ok()。base より多くなった関数は悪化になる",
	"the failure disappears without a trace: the change passes its tests, and the problem shows up later somewhere else":                                                                                                                   "失敗が跡を残さずに消える。変更はテストを通り、問題はあとで別の場所に現れる",
	"return the error, or wrap and re-throw it; when dropping it is the intent, write a reasoned exception":                                                                                                                                "エラーを返すか、包んで投げ直す。捨てるのが意図なら、理由つきの例外を書く",
	"%d functions have the same body: %s": "%d 個の関数の本体が同じ: %s",
	"product functions with the same body, ignoring names, comments, whitespace and the names of parameters and local variables, and, in different files, calling the same known functions; a new copy is a regression": "名前、コメント、空白、引数と局所変数の名前を除いて本体が同じ、製品の関数。別のファイルの関数は、呼ぶ分かっている関数も同じときだけ。新しい写しは悪化になる",
	"every fix has to be made in each copy, and a copy that is forgotten keeps the bug":                                                           "直すたびに写しのすべてを直すことになり、忘れた写しにはバグが残る",
	"delete all but one and call the one that is left; how to share the code is the author's decision":                                            "1つだけ残して消し、残したものを呼ぶ。どう共通にするかは作者が決める",
	"%s changed; %s still has the body it had":                                                                                                    "%s が変わった。%s は前の本体のまま",
	"functions that had the same body as another on base and still have it, when the change edits that other one: the copy may need the same fix": "base でほかの関数と本体が同じで、変更がそのほかの関数を変えたのに、前の本体のままの関数。写しにも同じ直しが要るかもしれない",
	"a fix to one copy may be needed in the other, and the copy is not in the diff, so review does not see it either":                             "片方への直しは、もう片方にも要るかもしれない。写しは差分に出ないので、レビューでも気づけない",
	"make the same change in the copy, or delete one and call the other; for copies meant to change separately, write a reasoned exception":       "写しにも同じ変更をするか、片方を消してもう片方を呼ぶ。別々に変わってよい写しなら、理由つきの例外を書く",

	// unknown/.
	"hadome could not read %s":                                                                                      "hadome は %s を読めなかった",
	"hadome did not read %s: it is larger than 128 MiB":                                                             "hadome は %s を読んでいない: 128 MiB より大きい",
	"no rule saw what the file holds, so nothing it adds was checked":                                               "どのルールもそのファイルの中身を見ていないので、そのファイルが足したものは何も検査されていない",
	"a person checks the file, or keeps a file this large out of the repository":                                    "人がファイルを確かめるか、これほど大きいファイルをリポジトリに置かない",
	"it does not parse, or this build of hadome has no reader for %s; no rule saw what it does":                     "構文として読めないか、この hadome のビルドに %s を読む部品が無い。どのルールも、そのファイルが何をするかを見ていない",
	"make it parse, or use a build of hadome that reads %s (every prebuilt binary does)":                            "構文として読めるように直すか、%s を読める hadome のビルドを使う（配布しているバイナリはどれも読める）",
	"a new file of a supported language that hadome could not read":                                                 "対応している言語なのに、hadome が読めなかった新しいファイル",
	"no rule saw what the file does, so nothing it adds was checked":                                                "どのルールもそのファイルが何をするかを見ていないので、そのファイルが足したものは何も検査されていない",
	"make it parse, or use a build of hadome that reads its language (every prebuilt binary does)":                  "構文として読めるように直すか、その言語を読める hadome のビルドを使う（配布しているバイナリはどれも読める）",
	"its dialect is not decided, or one of its statements does not parse in that dialect; no rule saw what it does": "方言が決まらないか、その方言で構文として読めない文がある。どのルールもその中身を見ていない",
	"give its database a dialect in sql.databases, or make every statement parse":                                   "sql.databases でそのデータベースに方言を書くか、どの文も構文として読めるように直す",
	"the destination of this import is decided only at run time: %s":                                                "この import の行き先は実行するまで決まらない: %s",
	"a new import whose destination hadome cannot tell: decided only at run time, such as import(name) or Class.forName(name), or inside a directory hadome does not read, such as dist/": "hadome が行き先を見分けられない新しい import。import(name) や Class.forName(name) のように実行するまで行き先が決まらないものと、dist/ のように hadome が読まないディレクトリの中を名指すもの",
	"this import names %s, inside a directory hadome does not read":                         "この import は、hadome が読まないディレクトリの中の %s を名指している",
	"import the source that directory is built from; if it must stay, a person approves it": "そのディレクトリの元になるソースを import する。そのままにするしかないなら、人が認める",
	"no rule can tell what it reaches, so dependencies and purity are judged without it":    "どこに届くかをどのルールも見分けられないので、依存と純粋さはそれを抜きに判定される",
	"import the destination by name; if it must stay dynamic, a person approves it":         "行き先を名前で import する。動的なままにするしかないなら、人が認める",

	// mutation/survived.
	"%s: changing `%s` to `%s` does not fail any test":                                                                                          "%s: `%s` を `%s` に変えても、どのテストも落ちない",
	"%s: removing `%s` does not fail any test":                                                                                                  "%s: `%s` を消しても、どのテストも落ちない",
	"a break of a function the change touched that no test notices":                                                                             "変更が触れた関数を壊しても、どのテストも気づかないもの",
	"the code can do something else than it does now, and the tests still pass":                                                                 "コードが今と違うことをしても、テストは通る",
	"add or strengthen a test that checks what the broken line decides; if the break cannot change behaviour, add an exception with the reason": "壊した行が決めていることを確かめるテストを足すか、強める。壊しても振る舞いが変わりえないなら、理由つきの例外を書く",
	"hadome cannot break %s code yet, so the functions this change touched in %s were not tried":                                                "hadome はまだ %s のコードを壊せないので、この変更が触れた %s の関数は試していない",
	"untried code is not known to be guarded":                                                                                                   "試していないコードは、守られているかどうか分からない",
	"a person checks the tests of those functions":                                                                                              "それらの関数のテストを人が確かめる",
	"%d mutants beyond mutation.max-mutants were not tried, in %s":                                                                              "mutation.max-mutants を超えた %d 個の変異を試していない。対象: %s",
	"%d mutants in %s were not tried: the build that runs the tests does not compile this file":                                                 "%d 個の変異を試していない（%s）。テストを流すビルドが、このファイルをコンパイルしない",
	"a person checks the tests of this file, or runs mutate where the build compiles it, such as with CGO_ENABLED=0 in mutation.test":           "このファイルのテストを人が確かめる。または、mutation.test に CGO_ENABLED=0 を書くなど、このファイルをコンパイルするビルドで mutate を実行する",
	"split the change, or have a person decide whether to raise mutation.max-mutants":                                                           "変更を分けるか、mutation.max-mutants を上げるかどうかを人が決める",

	// hadome mutate's progress lines.
	"mutate %d/%d %s:%d %s, %s: %s": "変異 %d/%d %s:%d %s、%s: %s",
	"mutate: %s fails with nothing broken, so it judges no mutant; they go to the next command":                           "変異: 何も壊さなくても %s が落ちるので、このコマンドでは変異を判定しない。次のコマンドに回す",
	"mutate: %s, the test command's temporary directory, could not be emptied; it is tried again before the next run: %v": "変異: テストのコマンドの一時ディレクトリ %s を空にできなかった。次の実行の前にもう一度空にする: %v",
	"mutate: %s, the test commands' Go build cache, could not be removed; it is tried again when the next run starts: %v": "変異: テストのコマンドの Go のビルドキャッシュ %s を消せなかった。次の実行のはじめにもう一度消す: %v",
	"caught":                  "テストが気づいた",
	"survived":                "どのテストも気づかない",
	"not built":               "ビルドに入らない",
	"flip a comparison":       "比較を逆にする",
	"negate a boolean":        "真偽を反転する",
	"swap arithmetic":         "算術を入れ替える",
	"return the zero value":   "ゼロの値を返す",
	"remove a call statement": "呼び出しの文を消す",

	// Product-specific gates of kind measure.
	"%s: %s is no longer guarded (was: %s)":                                               "%s: %s が守られなくなった（前は %s）",
	"the product's own gate %s reported it in the base version":                           "製品自身のゲート %s が、base でこれを報告していた",
	"restore it, or, if it was removed on purpose, make the gate answer it as legitimate": "元に戻す。意図して消したなら、ゲートがそれを正当な削除と答えるようにする",
}
