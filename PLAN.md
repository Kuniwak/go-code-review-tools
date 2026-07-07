# PLAN: REVIEW_CRITERIA.md のルールを gcrhhint の抽出ルールとして実装する

## 背景

REVIEW_CRITERIA.md は「注目する構造クラス (attend) + NG 判定述語」の対として書かれた
17 のルールと 7 つの meta_principle を持つ。既存の R1（visibility/placement）・
R2（nil fallback）と同じ形で、これらを hint パッケージの抽出ルールに落とす。

既存アーキテクチャの制約（新ルールもこれに従う）:

- 抽出は単一ファイル AST（`go/parser` + `astchecker` のヒューリスティクス）で行い、
  完全な型解決（`go/types` の checker）は使わない。
- 抽出単位は「変更されたシンボル」でスコープする（`hint.ChangedSymbols` の結果
  `changed[path][symbolKey]`）。
- gcrhhint は照準器であり判定は LLM が行う。検出は recall 優先でよく、
  偽陽性はプロンプトの問いかけ（〜ですか？）で LLM に裁かせる。
- 出力は TSV（1 ルール分の列）と prompt（Markdown ブロック）の 2 形式。

## 決定事項（ユーザー確認済み）

1. **スコープ**: 下記 A・B・C・D の全グループを実装する。
2. **ルール ID**: REVIEW_CRITERIA の kebab-case id をそのまま使う。
   既存 r1/r2 も kebab-case に改名し（`visibility-placement` / `nil-fallback`）、
   `r1`/`r2` は後方互換エイリアスとして受け付ける。

## ルール分類と対応表

### 実装するルール

| criteria id | グループ | attend（照合対象） | NG 述語（検出条件） |
|---|---|---|---|
| no-fact-duplication | A | 代入文・composite literal | `m[x.F] = x`（マップのキーが値自身のフィールド） |
| no-stringly-typed-domain | A | switch 文・const 宣言 | 素の string の switch + string literal case ≥2 / 型なし string const 群 ≥2 |
| semantic-sort-key | A | ソート呼び出し | sort.Slice / slices.SortFunc 等にインラインクロージャの comparator |
| name-encodes-contract | A | 公開 func の名前と署名 | Must* が error を返す / Write* の第 1 引数が io.Writer でない / *String が string を返さない / Is*・Has* が bool を返さない |
| canonicalize-before-sink | A | range 文とその body | map への range の body に sink（append / Fprint* / Write* / WriteString）があり、経路にソートがない |
| exact-assert-diff-for-message | B | _test.go の if 条件 | `*.Diff(...)` の結果が if 条件（`!= ""` 等）で合否を決めている |
| must-helpers-shared | B | _test.go のトップレベル func | 非公開 `must[A-Z]...` ヘルパの宣言 |
| test-need-is-real-need | B | _test.go のトップレベル func | 非公開ヘルパの宣言（`must[A-Z]...` と `init` を除く） |
| roundtrip-for-serializers | B | パッケージ構造 | Marshal/Encode 系の公開 func が変更され、同パッケージのテストに Unmarshal/Decode 参照がない |
| single-normalizer | C | 変更ファイル群のリテラル比較式 | 同じ式の正規形に対する既定値リテラル比較（`== ""`、`== 0`）が 2 箇所以上 |
| one-printer-per-production | C | 出力系呼び出しの文字列リテラル | Sprintf/Fprintf/WriteString 系に渡るリテラルに共通の有意フラグメントが 2 箇所以上 |
| canonical-lexical-form | C | 出力系呼び出しの文字列リテラル | 出力に流れるリテラルに数学記号・スマートクォート・全角記号（生 Unicode）が含まれる |
| （meta_principles） | D | どのルールにもヒットしなかった変更シンボル | — （7 つの review_question を機械的に付与） |

### 対象外（deferred）とその理由

| criteria id | 理由 |
|---|---|
| reference-by-id | Sprintf 産文字列がフィールドへ格納される追跡に代入データフロー解析が必要 |
| emit-only-reachable | 成果物内のリーチャビリティ計算はドメイン（emitter の構造）知識が必要 |
| classification-gates-generation | 分類フラグの use-def 解析が必要で汎用 Go リポジトリでは対象を特定できない |
| provenance-through-pipeline | 「位置フィールドを持つべきノード種」の判別がドメイン知識。`json:"-"` 検出だけなら可能だが正当な用法が多く偽陽性過大 |

deferred のルールは Phase D の meta_principles フォールバック（review_question の付与）で拾う。

## アーキテクチャ変更

### Phase 0: ルールレジストリの導入（STRUCTURAL）

現状、ルールの追加は 4 箇所に波及する:
`hint.Extract` の switch、`hint.PromptUnits` の分岐、`promptTemplates` マップ、
CLI の `-rule` バリデーションと usage 文字列。これは REVIEW_CRITERIA 自身の
one-decision-one-place 違反なので、ルール追加の前に集約する。

1. `hint.Rule` 記述子を導入する:

   ```go
   // Rule is one extraction rule: its identity, TSV shape, and extractors.
   type Rule struct {
       ID      string   // kebab-case, e.g. "nil-fallback"
       Aliases []string // legacy IDs, e.g. "r2"
       Summary string   // one-line usage description
       Header  []string // TSV header
       Extract func(files map[string]string, changed map[string]map[string]bool, roles map[string]string) ([][]string, error)
       Units   func(files map[string]string, changed map[string]map[string]bool, roles map[string]string) ([]PromptUnit, error)
   }
   ```

2. `hint.Rules`（宣言順のスライス）を唯一のルール表とし、
   `hint.Extract` / `hint.PromptUnits` / `hint.KnownRule(id)` はこれを引く。
   ID 解決（エイリアス→正 ID）も 1 関数に集約する。
3. CLI（gcrhhint）の `-rule` バリデーションは `hint.KnownRule` を、
   usage のルール一覧は `hint.Rules` の ID/Summary を使って組み立てる。
4. r1 → `visibility-placement`、r2 → `nil-fallback` に改名し、
   `Aliases: ["r1"]` / `["r2"]` で互換を保つ。プロンプトテンプレートのキー、
   `PromptUnit.Rule` の値も正 ID に揃える。

手順（各ステップでテスト実行、STRUCTURAL コミットを分ける）:

- 0-1. `Rule` 型と `Rules` 表を追加し、既存 `Extract`/`PromptUnits` を表引きに書き換える
- 0-2. CLI のバリデーション・usage を表から導出する
- 0-3. kebab-case への改名とエイリアス解決を入れる

振る舞いの検証: 既存テストがすべて通ること + `-rule r1`/`-rule r2` の
出力が改名後も一致すること（エイリアスのパラメタライズドテストを先に書く）。

### Phase B 前提: gitsrc がテストファイルの変更を集める（BEHAVIORAL）

現状 `gitsrc.Collect` は `hint.IsProductionGo` で test ファイルを Changed から
除外し、TestAfter（after 側のみ・has_test 用）しか持たない。B 群のルールは
「変更されたテストシンボル」でスコープしたいので:

- `gitsrc.Collect` の除外条件を「D または非 Go」へ緩め、_test.go も
  `Sources.Changed` に含める（TestAfter は has_test 用にそのまま残す）。
- `review.collect` は test ファイルにも `ChangedSymbols` を計算する。
- `hint.ChangedTestGoFiles(files, changed)` を追加する
  （`ChangedGoFiles` の test 版。既存ルールは `IsProductionGo` フィルタを
  持つため影響なし — これを回帰テストで固定する）。

## 各ルールの実装設計

すべてのルールは R1/R2 と同じ 4 点セットで実装する:

1. **meaning-unit 構造体 + 検出器** `hint/<rule>.go` —
   `XxxChecks(path, src) ([]Xxx, error)`（単一ファイル、ソース順）
2. **変更スコープ付き抽出器** — `XxxHints(files, changed) ([]Xxx, error)`
   （enclosing シンボルが `changed` に入るものだけ通す）
3. **TSV** `tsv.go` — `XxxHeader` / `XxxRecords` / intent 定数
   （intent には criteria id と ng→ok の要旨を書く）
4. **prompt** `prompt.go` — テンプレート + `XxxPromptUnits`
   （指摘事項は criteria の ng を指摘し ok を問いかけに変換した文にする）

最後にレジストリへ 1 エントリ追加して配線する。

### A-1. name-encodes-contract（最も単純: 署名検査のみ）

- ファイル: `hint/namecontract.go`
- unit: `ContractMismatch{Pkg, Path, Symbol, Family, Got, Want}`
- 検出: FuncDecl の名前ファミリと署名の不一致。初期ファミリ表:
  - `Must*` → 戻り値に error を含んではならない（エラー時 panic の契約）
  - `Write*` → 第 1 引数（メソッドはレシーバ除く）は `io.Writer`
  - `*String` → 最終戻り値は `string`
  - `Is*` / `Has*` → 戻り値はちょうど `bool` 1 つ
- ファミリ表はルール内の 1 テーブル（名前述語 + 署名述語 + Want 文言）として持ち、
  追加が 1 行で済む形にする。
- 偽陽性の予防: 公開 func のみ対象。`WriteTo`（io.WriterTo 契約）等の
  標準イディオムは除外表に載せる。

### A-2. no-fact-duplication

- ファイル: `hint/factdup.go`
- unit: `FactDup{Pkg, Path, Enclosing, Map, Key, Value}`
- 検出（criteria の pattern (a)）:
  - `AssignStmt`: LHS が `IndexExpr{X: m, Index: sel}`、`sel` が
    `SelectorExpr{X: v, ...}` かつ RHS が `v` と同一の識別子
  - composite literal: `map[K]V{ x.F: x }` 形のエントリ
- pattern (b)（導出フィールド）と (c)（複数コンテナ複製）は静的には
  意味論が要るため対象外（intent にその旨を書き、LLM の判断材料にする）。

### A-3. no-stringly-typed-domain

- ファイル: `hint/stringly.go`
- unit: `StringlyDomain{Pkg, Path, Enclosing, Shape, Expr, Values}`
  （Shape は "switch" | "const-group"、Values は case/const のリテラル列）
- 検出:
  - switch: Tag があり、case に string literal が 2 つ以上。コンパイル済み
    コードなら case が string literal の時点で tag は string 系型なので、
    tag の型解決は「named type と分かる場合に除外する」向きにだけ使う
    （param/レシーバフィールド/ローカル宣言/同ファイル named type を
    `astchecker` の既存マップで引き、named type なら OK 側として報告しない）。
  - const 群: `GenDecl(CONST)` で Type が空 かつ 値が string literal の
    ValueSpec が 2 つ以上。
- astchecker 追加: `StringLiteralCases(sw *ast.SwitchStmt) []string` 等の小関数。

### A-4. semantic-sort-key

- ファイル: `hint/sortkey.go`
- unit: `SortComparator{Pkg, Path, Enclosing, Call, Comparator}`
  （Call は "sort.Slice" 等、Comparator はクロージャ本体の 1 行要約 —
  `astchecker.StmtSummary` を再利用）
- 検出: `sort.Slice` / `sort.SliceStable` / `slices.SortFunc` /
  `slices.SortStableFunc` の呼び出しで comparator 引数が `*ast.FuncLit`。
- 判定（キーが意味キーか・比較関数を名前付きで共有すべきか）は LLM に委ねる。
  corollary（map 経由ソートでのキー衝突）は追跡が要るため対象外。

### A-5. canonicalize-before-sink（A 群で最も複雑: ローカル型推定が要る）

- ファイル: `hint/maprange.go`
- unit: `MapRangeSink{Pkg, Path, Enclosing, RangeExpr, Sink}`
- 検出: map と分類できる式への `RangeStmt` で、body 内に sink がある:
  - sink = `append(...)` / `fmt.Fprint*` / セレクタ末尾が `Write` /
    `WriteString` / `WriteByte` / `WriteRune` の呼び出し
- map 分類（astchecker 追加）:
  - `IsMapType(expr, named)`: `*ast.MapType`、または named map 型
  - `NamedTypeKinds` を拡張するか `NamedMapTypes(file)` を追加
  - range 対象が Ident の場合: param（`ParamTypes`）、レシーバフィールド
    （`StructFieldTypes`）、関数内ローカル（`make(map...)` /
    map composite literal / 明示型付き var — 簡易な 1 パス収集
    `LocalVarTypes(fd)` を astchecker に追加）
  - 分類できない式は報告しない（偽陰性側に倒す。map 以外の range を
    誤報告すると LLM が「ソートせよ」と誤指摘するため、このルールだけは
    precision 側に倒す）
- 経路上のソート有無の判定はしない（body に sort 呼び出しがあっても報告し、
  プロンプトで「Sorted*/Canonical* 関数を唯一の通り道にしているか」を問う）。

### B-1. must-helpers-shared（B 群で最も単純）

- ファイル: `hint/musthelper.go`
- unit: `MustHelper{Pkg, Path, Name}`
- 検出: `ChangedTestGoFiles` の各ファイルで、非公開 FuncDecl 名が
  `must[A-Z...]` にマッチするもの。
- プロンプト: 「テスト配管ヘルパは本体 API に `Must*` として昇格して
  共有できませんか？（criteria: must-helpers-shared、実例 csdf.MustParse）」

### B-2. exact-assert-diff-for-message

- ファイル: `hint/diffassert.go`
- unit: `DiffAssert{Pkg, Path, TestFunc, Cond}`
- 検出: _test.go の関数 body 内の `IfStmt` で、条件式に「セレクタ末尾が
  `Diff` の呼び出し」が現れるもの（`if diff := cmp.Diff(...); diff != ""`
  の init 内も含む）。OK 形（`if want != got { t.Error(cmp.Diff(...)) }`）は
  Diff が body 側にしかないため引っかからない。
- Cond には条件式の printer 出力を入れて LLM に判断材料を渡す。

### B-3. roundtrip-for-serializers

- ファイル: `hint/roundtrip.go`
- unit: `SerializerRoundtrip{Pkg, Dir, Encoder}`
- 検出: 変更された production ファイルに名前が `Marshal` / `Encode` を含む
  公開 func が宣言され（かつそのシンボルが changed）、同ディレクトリの
  全テストソース（files 中の _test.go — gitsrc の TestAfter 由来で
  未変更テストも含む）に `Unmarshal` / `Decode` を含む識別子への参照が
  1 つもない場合に、encoder ごとに 1 unit。
- 識別子参照の走査は R1 の `TestedNames` を再利用する。
- パッケージ単位の判定だが、unit は encoder シンボルに紐づける
  （symbol スコープの慣例を守る）。

### B-4. test-need-is-real-need（must-helpers-shared の一般化）

- ファイル: `hint/privhelper.go`
- unit: `PrivateHelper{Pkg, Path, Name}`
- 検出: `ChangedTestGoFiles` の各ファイルで、非公開のトップレベル FuncDecl
  （レシーバなし）。`must[A-Z...]` は B-1 の unit なので除外（`-rule all` での
  二重指摘を避ける）。`init` は昇格できないので除外。
- プロンプト: 「テストで必要だった操作は、このパッケージの利用者が自分の
  テストで必要とする可能性が高い操作です。_test.go は外部から import
  できないため、private のままでは利用者ごとに同じ配管が重複します。
  本体 API の公開ユーティリティ（例: `Parse(io.Reader)` を包む
  `MustParseFile(path string)`）として昇格できませんか？」
- プロンプトは「テスト専用の薄いアダプタだから公開不要」という定番の反論を
  先回りで無効化する（import 境界の論理を最初から明示する）。

### C-1. single-normalizer

- ファイル: `hint/normalizer.go`
- unit: `DefaultComparison{Pkg, Expr, Literal, Count, Paths}`
- 検出: 同一パッケージ（dir 単位）の変更ファイル群を横断し、
  「式の printer 出力の正規形 × 既定値リテラル（`""` / `0`）」の
  二項比較（== / !=）が 2 箇所以上現れる組を報告。
  `nil` 比較は nil-fallback（旧 r2）と重複するため除外する。
- 制約を intent に明記: gitsrc は変更ファイルしか集めないため、
  パッケージ内の未変更ファイルとの重複は見えない（偽陰性あり）。

### C-2. one-printer-per-production

- ファイル: `hint/printerdup.go`
- unit: `PrinterDup{Pkg, Fragment, Count, Paths}`
- 検出: 同一パッケージの変更ファイル群で、出力系呼び出し
  （`fmt.Sprintf` / `fmt.Fprintf` / `WriteString` 等 — A-5 の sink 判定を
  公開ヘルパにして共有）に渡る文字列リテラルどうしを比較し、
  共通する有意フラグメント（先頭の非 `%` トークン列、長さ ≥4 目安）が
  2 箇所以上に現れる組を報告。
- 閾値はテストで固定し、調整はテストケース追加で行う。
  3 グループ中で最も偽陽性リスクが高いので、最後に実装し、
  このリポジトリ自身の diff で素振りしてから閾値を決める。

### C-3. canonical-lexical-form

- ファイル: `hint/lexform.go`
- unit: `NonASCIILiteral{Pkg, Path, Enclosing, Literal, Chars}`
- 検出: 出力系呼び出しに渡る文字列リテラルに、生の
  数学記号（Unicode Sm カテゴリ）・スマートクォート・全角記号が
  含まれるもの。かな・漢字などの自然言語文字は対象外
  （criteria の ok が言う「自ドメイン内部の文字列」への配慮。
  日本語メッセージを誤爆させない）。
- 対象文字集合はテーブル 1 つ（rune 述語）に集約する。

### D. meta_principles フォールバック（prompt 専用）

- ファイル: `hint/metafallback.go`
- 挙動: `-format prompt -rule all` のとき、どのルールの unit にもならなかった
  変更シンボルを集め、末尾に 1 ブロック出力する:
  シンボル一覧 + 7 つの meta_principle の review_question（固定文）。
- 「unit にならなかったシンボル」は、全 PromptUnit の Symbol 集合と
  `changed` の全シンボル（Qualify 済み）の差で計算する。
- TSV には出さない（列構造を持たないため）。レジストリの Rule ではなく
  `PromptUnits` の最終段として実装する（`-rule all` のときのみ）。
- review_question の固定文は REVIEW_CRITERIA.md から転記し、
  定数テーブル 1 つに置く。

## 実装順序とコミット計画

依存と単純さの順。各項目が 1 コミット以上（STRUCTURAL/BEHAVIORAL を分離）:

1. **Phase 0**（STRUCTURAL × 3 コミット）: レジストリ導入 → CLI 導出 → 改名+エイリアス
2. **A-1 name-encodes-contract**（BEHAVIORAL）
3. **A-2 no-fact-duplication**（BEHAVIORAL）
4. **A-3 no-stringly-typed-domain**（BEHAVIORAL）
5. **A-4 semantic-sort-key**（BEHAVIORAL）
6. **A-5 canonicalize-before-sink**（astchecker 拡張 → 検出器の 2 コミット）
7. **B 前提 gitsrc 拡張**（BEHAVIORAL、既存ルール無影響の回帰テスト付き）
8. **B-1 must-helpers-shared** → **B-2 exact-assert-diff-for-message** → **B-3 roundtrip-for-serializers**
9. **C-1 single-normalizer** → **C-3 canonical-lexical-form** → **C-2 one-printer-per-production**
   （C-2 は閾値の素振りが要るため最後）
10. **D meta_principles フォールバック**（BEHAVIORAL）
11. 素振り: このリポジトリの実 diff（例: `origin/master...HEAD`）へ全ルールを
    かけ、明白なノイズ源があれば除外条件をテスト付きで足す
12. design-review skill でレビュー → 指摘対応 → create-pr

## TDD の進め方（各ルール共通）

1. 検出器 `XxxChecks` のパラメタライズドテストを 1 ケース（最小の NG 形）から
   書き、Red → 最小実装で Green。
2. OK 形（報告してはならない形）のケースを追加して除外条件を育てる。
   各ルールに最低限入れる境界ケース:
   - name-encodes-contract: `WriteTo`、非公開 func（対象外）
   - no-fact-duplication: キーが別変数のフィールド（`m[y.F] = x` は OK）
   - no-stringly-typed-domain: named string type の switch（OK）
   - canonicalize-before-sink: slice への range（OK）、分類不能な式（OK）
   - exact-assert-diff-for-message: Diff が t.Error の引数のみ（OK）
   - single-normalizer: 1 箇所だけの既定値比較（OK）、nil 比較（OK = r2 の領分）
3. `XxxHints`（changed スコープ）→ `XxxRecords`（TSV）→ `XxxPromptUnits` +
   テンプレートの順に、それぞれテストファースト。
4. レジストリ登録後、`hint.Extract` / `hint.PromptUnits` / CLI usage の
   統合テスト（既存の cmd_test.go / review_test.go の慣例に従う）。
5. 毎ステップ `go test ./...`。

## リスクと前提

- **偽陽性の許容度はルールごとに違う**: 原則 recall 優先だが、
  canonicalize-before-sink だけは map 分類できない式を報告しない
  （precision 側）。理由は上記 A-5 に記載。
- **C 群の視野は変更ファイルのみ**: パッケージ全体を見ないため偽陰性がある。
  必要になったら gitsrc に「touched dir の全 production ファイル収集」を
  足す拡張が考えられるが、コスト（git show の回数）が増えるため今回は見送る。
- **gitsrc 拡張の互換性**: _test.go が Changed に入ることで、既存ルールが
  test ファイルを拾わないこと（`IsProductionGo` フィルタ）を回帰テストで固定する。
- **-format tsv は単一ルールのまま**: 列構造がルールごとに違う既存制約を維持。
  usage のルール一覧はレジストリから導出されるので、追加漏れは起きない。
