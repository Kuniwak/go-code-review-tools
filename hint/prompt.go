package hint

import (
	"fmt"
	"io"
	"path"
	"strings"
	"text/template"
)

// PromptVars is the union of template variables across all rules. Each rule's
// template uses only the subset it needs; the rest stay zero. Variables are
// precomputed so the templates hold only presentation, not logic beyond simple
// branching.
type PromptVars struct {
	Symbol string // qualified name, e.g. "foo.bar.myFunc" (all rules)

	// R1 (visibility/placement)
	PkgLabel string // dotted package directory, for the responsibility heading
	Role     string // package responsibility, "" when unknown
	DeclKind string // func | method | type | const | var | package
	Exported bool
	InCmd    bool
	HasTest  bool

	// R2 (nil fallback)
	Expr    string // the nil-checked expression
	NilKind string // interface | func | pointer
	Cmp     string // == | !=
	Detail  string // one-line branch summary

	// name-encodes-contract
	Family string // the name family, e.g. "Must*"
	Got    string // the offending part of the actual signature
	Want   string // the contract the family requires

	// no-fact-duplication
	Map   string // the map being populated
	Key   string // the key expression, e.g. "x.ID"
	Value string // the value expression, e.g. "x"

	// no-stringly-typed-domain
	Shape  string // "switch" | "const-group"
	Values string // the string literals joined with ", "

	// semantic-sort-key
	Call       string // the sort function, e.g. "sort.Slice"
	Comparator string // one-line summary of the inline closure body

	// canonicalize-before-sink
	RangeExpr string // the ranged map expression
	Sink      string // the sink call reached in the body

	// exact-assert-diff-for-message
	Cond string // the rendered if-guard that decides from a Diff call

	// single-normalizer
	Literal string // the default literal compared against, `""` or `0`
	Count   int    // number of occurrences
	Paths   string // the occurrence paths joined with ", "

	// canonical-lexical-form
	Chars string // the offending characters joined with ", "

	// one-printer-per-production
	Fragment string // the shared syntax fragment

	// meta-principles fallback
	MetaSymbols   string // bulleted list of uncovered changed symbols
	MetaQuestions string // bulleted list of the meta_principle questions
}

// PromptUnit is one review-prompt block: the rule whose template renders it and
// the precomputed variables.
type PromptUnit struct {
	Rule string
	Path string // where the finding is: a file, a package dir, or comma-joined files
	Vars PromptVars
}

// visibilityPrompt renders an R1 block. Its 指摘事項 branches on the precomputed
// decl kind/visibility/placement, and it ends with the package responsibility
// section (which only R1 has).
const visibilityPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"{{if eq .DeclKind \"package\"}}他の cmd・パッケージからも使われうるパッケージなら、tools/ の兄弟（トップレベル）に配置すべきかもしれません。このパッケージの配置は適切ですか？" +
	"{{else if .InCmd}}cmd/ 配下には CLI 固有のコードだけを置くべきです。このシンボルは CLI 固有ですか？ そうでなければ適切なパッケージ（無ければ新設）へ移してください。" +
	"{{else if eq .DeclKind \"type\"}}この型は public にできませんか？ 重要なデータ型であれば公開を検討してください。" +
	"{{else}}private な関数/メソッドは通常テストされません。どこかのパッケージの public なユーティリティにできませんか？ 安定したシグネチャを設計してテストを書いてください（private は仕様が不安定な時の最終手段です）。{{if .HasTest}} 既にテストから参照されておりシグネチャは安定しています。public 化を推奨します。{{end}}" +
	"{{end}}\n" +
	"## {{.PkgLabel}} の責務\n" +
	"{{if .Role}}{{.Role}}{{else}}（-roles 未指定のため不明）{{end}}\n"

// nilCheckPrompt renders an R2 block. It has no responsibility section.
const nilCheckPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"注入された協調子 `{{.Expr}}`（{{.NilKind}}）への nil フォールバックです（{{.Cmp}} nil{{if .Detail}}、分岐: `{{.Detail}}`{{end}}）。" +
	"期待する振る舞いを既定値に暗黙で頼らず、呼び出し側で明示的に inject してください。分岐入れ忘れのバグを避けるため NullObject を注入して分岐自体を消せませんか？\n"

// contractPrompt renders a name-encodes-contract block: it names the family the
// symbol's name implies, the contract that family requires, and the actual
// signature, then asks whether the two agree.
const contractPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"公開シンボル `{{.Symbol}}` の名前は {{.Family}} ファミリに属し、{{.Want}} ことを期待させますが、実際のシグネチャは `{{.Got}}` です。" +
	"名前が示す契約とシグネチャは一致していますか？ 一致しないなら、シグネチャを契約に合わせるか、契約に合う名前へ改名してください。\n"

// factDupPrompt renders a no-fact-duplication block: the map entry whose key is a
// field of the value itself, and the question of deriving the key on demand.
const factDupPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"`{{.Map}}` にキー `{{.Key}}` で値 `{{.Value}}` を格納していますが、キーは値自身のフィールドです（`m[x.F] = x` 形）。" +
	"同じ事実がキーと値のフィールドの 2 箇所にあり、片方だけ更新されると矛盾します。キーは値から都度導出できませんか？ 正規形を 1 箇所に保ってください。\n"

// stringlyPrompt renders a no-stringly-typed-domain block, branching on whether
// the domain is a string switch or an untyped const group.
const stringlyPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"{{if eq .Shape \"switch\"}}`{{.Expr}}` を素の string のまま switch しています（case: {{.Values}}）。" +
	"別ドメインの値を渡しても型検査を通ってしまいます。{{else}}型なしの string 定数群です（{{.Expr}} = {{.Values}}）。" +
	"別ドメインの値と取り違えても型検査を通ってしまいます。{{end}}" +
	"named type を定義し、型名を接頭辞に持つ定数群にして、誤った値を型エラーにできませんか？\n"

// mapRangePrompt renders a canonicalize-before-sink block: the map range feeding
// a sink, and the question of routing through a canonicalizing step.
const mapRangePrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"map `{{.RangeExpr}}` の range が出力 sink（`{{.Sink}}`）へ直接流れています。map の反復順は未規定なので、成果物のバイト列が実行ごとに変わりえます。" +
	"この経路は Sorted*/Canonical* 関数を通っていますか？ 裸の map range を sink 側に書かず、正準化を唯一の通り道にできませんか？\n"

// sortKeyPrompt renders a semantic-sort-key block: the sort site with its inline
// comparator, and the questions of key meaning and comparator sharing.
const sortKeyPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"`{{.Call}}` にインラインのクロージャ comparator（`{{.Comparator}}`）を渡しています。" +
	"ソートキーはドメインとして意味のあるキー（宣言順など）ですか？ ID 辞書順・ハッシュ順・ポインタ順など手近なキーで代用していませんか？ " +
	"比較関数は名前つき（CompareXxx）で共有し、インラインの重複を避けられませんか？\n"

// metaPrompt renders the meta_principles fallback block: the changed symbols no
// rule caught, and the seven review_questions to ask of them.
const metaPrompt = "# レビュー観点（どのルールにもヒットしなかった変更シンボル）\n" +
	"## 対象シンボル\n" +
	"{{.MetaSymbols}}\n" +
	"## meta_principles の問いかけ\n" +
	"{{.MetaQuestions}}\n"

// printerDupPrompt renders a one-printer-per-production block: the output syntax
// fragment built in several places, and the question of one printer.
const printerDupPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"出力構文のフラグメント `{{.Fragment}}` がこのパッケージの {{.Count}} 箇所（{{.Paths}}）で組み立てられています。" +
	"同じ構文が分散すると書式変更が N 箇所に波及します。構文ごとに Write<Production> 関数 1 つに集約し、可変部は引数で注入できませんか？\n"

// lexFormPrompt renders a canonical-lexical-form block: the output literal with a
// raw non-canonical glyph, and the question of using the canonical form.
const lexFormPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"出力に流れる文字列リテラル `{{.Literal}}` に、正準字句形でない文字（{{.Chars}}）が生のまま含まれています。" +
	"対象言語がエスケープ表記を持つなら、正準表記に統一できませんか？（かな・漢字など自ドメインの自然言語文字は対象外です）\n"

// normalizerPrompt renders a single-normalizer block: the default-value
// comparison duplicated across the package, and the question of one gate.
const normalizerPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"既定値比較 `{{.Expr}} == {{.Literal}}`（相当）がこのパッケージの {{.Count}} 箇所（{{.Paths}}）に現れています。" +
	"判定が片方だけ変更されて非一貫になりえます。IsDefault/IsZero/Normalize 相当の関数 1 つに集約し、全箇所がそれを経由するようにできませんか？\n"

// diffAssertPrompt renders an exact-assert-diff-for-message block: the test guard
// that decides from a Diff call, and the question of gating on exact equality.
const diffAssertPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"テストの合否を差分ツールの結果で決めています（`{{.Cond}}`）。差分ライブラリは無視オプションで差異を見逃しうるので、回帰がすり抜ける経路になりえます。" +
	"合否は厳密等値（`want != got` / `DeepEqual`）で決め、diff は `t.Error` の中身（失敗メッセージ）だけにできませんか？\n"

// roundtripPrompt renders a roundtrip-for-serializers block: the changed encoder
// whose package has no decoder test, and the question of a roundtrip test.
const roundtripPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"直列化器 `{{.Symbol}}` を変更していますが、同パッケージのテストに Unmarshal/Decode への参照が見当たりません。" +
	"encode→decode→元と厳密比較する往復テストを併設できませんか？（片道テストは読み戻し時の欠落・型崩れを見逃します）\n"

// mustHelperPrompt renders a must-helpers-shared block: the test helper worth
// promoting to a shared Must* on the production API.
const mustHelperPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"テスト用の配管ヘルパ `{{.Symbol}}` を定義しています。同種の mustXxx が複数のテストパッケージで重複していませんか？ " +
	"本体 API に `Must*`（例: csdf.MustParse）として昇格し、共有できませんか？\n"

// privateHelperPrompt renders a test-need-is-real-need block: the unexported
// test-file helper that signals a missing public utility on the production API.
// The wording pre-empts the usual rebuttal ("thin test-only adapter, not worth
// exporting"): _test.go cannot be imported, so consumers of the package must
// re-plumb the same helper in their own tests.
const privateHelperPrompt = "# {{.Symbol}}\n" +
	"## 指摘事項\n" +
	"テストファイルに private ヘルパ `{{.Symbol}}` を定義しています。テストで必要だった操作は、このパッケージの利用者が自分のテストで必要とする可能性が高い操作です。" +
	"_test.go は外部から import できないため、private のままでは利用者ごとに同じ配管が重複します。これは製品ロジックを含まない薄い t.Fatal アダプタでも同じです。" +
	"本体 API の公開ユーティリティ（例: `Parse(io.Reader)` を包む `MustParseFile(path string)`。panic 方式なら testing に依存しません）として昇格できませんか？\n"

// promptTemplates holds each rule's compiled template, keyed by canonical rule
// ID (matching PromptUnit.Rule).
var promptTemplates = map[string]*template.Template{
	"visibility-placement":          template.Must(template.New("visibility-placement").Parse(visibilityPrompt)),
	"nil-fallback":                  template.Must(template.New("nil-fallback").Parse(nilCheckPrompt)),
	"name-encodes-contract":         template.Must(template.New("name-encodes-contract").Parse(contractPrompt)),
	"no-fact-duplication":           template.Must(template.New("no-fact-duplication").Parse(factDupPrompt)),
	"no-stringly-typed-domain":      template.Must(template.New("no-stringly-typed-domain").Parse(stringlyPrompt)),
	"semantic-sort-key":             template.Must(template.New("semantic-sort-key").Parse(sortKeyPrompt)),
	"canonicalize-before-sink":      template.Must(template.New("canonicalize-before-sink").Parse(mapRangePrompt)),
	"must-helpers-shared":           template.Must(template.New("must-helpers-shared").Parse(mustHelperPrompt)),
	"test-need-is-real-need":        template.Must(template.New("test-need-is-real-need").Parse(privateHelperPrompt)),
	"exact-assert-diff-for-message": template.Must(template.New("exact-assert-diff-for-message").Parse(diffAssertPrompt)),
	"roundtrip-for-serializers":     template.Must(template.New("roundtrip-for-serializers").Parse(roundtripPrompt)),
	"single-normalizer":             template.Must(template.New("single-normalizer").Parse(normalizerPrompt)),
	"canonical-lexical-form":        template.Must(template.New("canonical-lexical-form").Parse(lexFormPrompt)),
	"one-printer-per-production":    template.Must(template.New("one-printer-per-production").Parse(printerDupPrompt)),
	"meta-principles":               template.Must(template.New("meta-principles").Parse(metaPrompt)),
}

// WritePrompt renders units as Markdown, one block per unit separated by a blank
// line, choosing each unit's template by its Rule.
func WritePrompt(w io.Writer, units []PromptUnit) error {
	for i, u := range units {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return fmt.Errorf("hint.WritePrompt: %w", err)
			}
		}
		tmpl := promptTemplates[u.Rule]
		if tmpl == nil {
			return fmt.Errorf("hint.WritePrompt: unknown rule %q", u.Rule)
		}
		if err := tmpl.Execute(w, u.Vars); err != nil {
			return fmt.Errorf("hint.WritePrompt: %w", err)
		}
	}
	return nil
}

// VisibilityPromptUnits keeps the declarations worth a placement/visibility
// question — a package clause, an exported symbol under cmd/, or a private
// func/method/type — and builds their R1 prompt units. Plainly fine symbols
// (exported non-cmd, private const/var) are dropped.
func VisibilityPromptUnits(decls []Decl) []PromptUnit {
	var units []PromptUnit
	for _, d := range decls {
		if !suspiciousDecl(d) {
			continue
		}
		dir := path.Dir(d.Path)
		units = append(units, PromptUnit{
			Rule: "visibility-placement",
			Path: d.Path,
			Vars: PromptVars{
				Symbol:   Qualify(dir, declSymbolKey(d)),
				PkgLabel: dottedDir(dir, d.Pkg),
				Role:     d.PkgRole,
				DeclKind: d.Kind,
				Exported: d.Exported,
				InCmd:    d.InCmd,
				HasTest:  d.HasTest,
			},
		})
	}
	return units
}

// NilCheckPromptUnits builds an R2 prompt unit for each nil check.
func NilCheckPromptUnits(checks []NilCheck) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "nil-fallback",
			Path: c.Path,
			Vars: PromptVars{
				Symbol:  Qualify(path.Dir(c.Path), c.Enclosing),
				Expr:    c.Expr,
				NilKind: c.Kind,
				Cmp:     c.Cmp,
				Detail:  c.Detail,
			},
		})
	}
	return units
}

// ContractPromptUnits builds a name-encodes-contract prompt unit for each
// mismatch.
func ContractPromptUnits(checks []ContractMismatch) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "name-encodes-contract",
			Path: c.Path,
			Vars: PromptVars{
				Symbol: Qualify(path.Dir(c.Path), c.Symbol),
				Family: c.Family,
				Got:    c.Got,
				Want:   c.Want,
			},
		})
	}
	return units
}

// FactDupPromptUnits builds a no-fact-duplication prompt unit for each self-keyed
// map entry.
func FactDupPromptUnits(checks []FactDup) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "no-fact-duplication",
			Path: c.Path,
			Vars: PromptVars{
				Symbol: Qualify(path.Dir(c.Path), c.Enclosing),
				Map:    c.Map,
				Key:    c.Key,
				Value:  c.Value,
			},
		})
	}
	return units
}

// StringlyPromptUnits builds a no-stringly-typed-domain prompt unit for each
// domain, joining its string literals for display.
func StringlyPromptUnits(checks []StringlyDomain) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "no-stringly-typed-domain",
			Path: c.Path,
			Vars: PromptVars{
				Symbol: Qualify(path.Dir(c.Path), c.Enclosing),
				Shape:  c.Shape,
				Expr:   c.Expr,
				Values: strings.Join(c.Values, ", "),
			},
		})
	}
	return units
}

// SortComparatorPromptUnits builds a semantic-sort-key prompt unit for each
// inline sort comparator.
func SortComparatorPromptUnits(checks []SortComparator) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "semantic-sort-key",
			Path: c.Path,
			Vars: PromptVars{
				Symbol:     Qualify(path.Dir(c.Path), c.Enclosing),
				Call:       c.Call,
				Comparator: c.Comparator,
			},
		})
	}
	return units
}

// MapRangeSinkPromptUnits builds a canonicalize-before-sink prompt unit for each
// map-range sink.
func MapRangeSinkPromptUnits(checks []MapRangeSink) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "canonicalize-before-sink",
			Path: c.Path,
			Vars: PromptVars{
				Symbol:    Qualify(path.Dir(c.Path), c.Enclosing),
				RangeExpr: c.RangeExpr,
				Sink:      c.Sink,
			},
		})
	}
	return units
}

// PrinterDupPromptUnits builds a one-printer-per-production prompt unit for each
// duplicated output fragment, headed by the package label.
func PrinterDupPromptUnits(checks []PrinterDup) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		dir := path.Dir(c.Paths[0])
		units = append(units, PromptUnit{
			Rule: "one-printer-per-production",
			Path: strings.Join(c.Paths, ","),
			Vars: PromptVars{
				Symbol:   dottedDir(dir, c.Pkg),
				Fragment: c.Fragment,
				Count:    c.Count,
				Paths:    strings.Join(c.Paths, ", "),
			},
		})
	}
	return units
}

// NonASCIILiteralPromptUnits builds a canonical-lexical-form prompt unit for each
// non-canonical output literal.
func NonASCIILiteralPromptUnits(checks []NonASCIILiteral) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "canonical-lexical-form",
			Path: c.Path,
			Vars: PromptVars{
				Symbol:  Qualify(path.Dir(c.Path), c.Enclosing),
				Literal: c.Literal,
				Chars:   c.Chars,
			},
		})
	}
	return units
}

// DefaultComparisonPromptUnits builds a single-normalizer prompt unit for each
// duplicated default-value comparison, headed by the package label.
func DefaultComparisonPromptUnits(checks []DefaultComparison) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		dir := path.Dir(c.Paths[0])
		units = append(units, PromptUnit{
			Rule: "single-normalizer",
			Path: strings.Join(c.Paths, ","),
			Vars: PromptVars{
				Symbol:  dottedDir(dir, c.Pkg),
				Expr:    c.Expr,
				Literal: c.Literal,
				Count:   c.Count,
				Paths:   strings.Join(c.Paths, ", "),
			},
		})
	}
	return units
}

// DiffAssertPromptUnits builds an exact-assert-diff-for-message prompt unit for
// each diff-decided test guard.
func DiffAssertPromptUnits(checks []DiffAssert) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "exact-assert-diff-for-message",
			Path: c.Path,
			Vars: PromptVars{
				Symbol: Qualify(path.Dir(c.Path), c.TestFunc),
				Cond:   c.Cond,
			},
		})
	}
	return units
}

// SerializerRoundtripPromptUnits builds a roundtrip-for-serializers prompt unit
// for each untested serializer.
func SerializerRoundtripPromptUnits(checks []SerializerRoundtrip) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "roundtrip-for-serializers",
			Path: c.Dir,
			Vars: PromptVars{
				Symbol: Qualify(c.Dir, c.Encoder),
			},
		})
	}
	return units
}

// MustHelperPromptUnits builds a must-helpers-shared prompt unit for each test
// helper.
func MustHelperPromptUnits(checks []MustHelper) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "must-helpers-shared",
			Path: c.Path,
			Vars: PromptVars{
				Symbol: Qualify(path.Dir(c.Path), c.Name),
			},
		})
	}
	return units
}

// PrivateHelperPromptUnits builds a test-need-is-real-need prompt unit for each
// unexported test-file helper.
func PrivateHelperPromptUnits(checks []PrivateHelper) []PromptUnit {
	var units []PromptUnit
	for _, c := range checks {
		units = append(units, PromptUnit{
			Rule: "test-need-is-real-need",
			Path: c.Path,
			Vars: PromptVars{
				Symbol: Qualify(path.Dir(c.Path), c.Name),
			},
		})
	}
	return units
}

// suspiciousDecl reports whether a declaration warrants an R1 prompt.
func suspiciousDecl(d Decl) bool {
	switch {
	case d.Kind == "package":
		return true
	case d.InCmd && d.Exported:
		return true
	case !d.Exported && (d.Kind == "func" || d.Kind == "method" || d.Kind == "type"):
		return true
	default:
		return false
	}
}

// dottedDir renders a directory as a dotted package label, falling back to the
// package name at the repository root.
func dottedDir(dir, pkg string) string {
	if d := dotSeparated(dir); d != "" {
		return d
	}
	return pkg
}
