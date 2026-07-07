package hint

import (
	"fmt"
	"io"
)

// RuleHeader names the columns of a RuleRecords row. rule_id joins with the
// rule_id column of FindingHeader.
var RuleHeader = []string{"rule_id", "description"}

// RuleRecord is one entry of the rule catalog: a rule (or meta-principle) id
// and its description.
type RuleRecord struct {
	ID          string
	Description string
}

// RuleRecords lists every rule as a RuleRecord in Rules order, the description
// being the rule's Intent. With principles set, the meta-principles follow,
// described by their review question.
func RuleRecords(principles bool) []RuleRecord {
	records := make([]RuleRecord, 0, len(Rules)+len(MetaPrinciples))
	for _, r := range Rules {
		records = append(records, RuleRecord{ID: r.ID, Description: r.Intent})
	}
	if principles {
		for _, m := range MetaPrinciples {
			records = append(records, RuleRecord{ID: m.ID, Description: m.Question})
		}
	}
	return records
}

// RuleTSVRecords renders rule records as TSV records aligned with RuleHeader.
func RuleTSVRecords(records []RuleRecord) [][]string {
	rows := make([][]string, 0, len(records))
	for _, r := range records {
		rows = append(rows, []string{r.ID, r.Description})
	}
	return rows
}

// WriteRulesMarkdown writes rule records as one "# id" section per record.
func WriteRulesMarkdown(w io.Writer, records []RuleRecord) error {
	for _, r := range records {
		if _, err := fmt.Fprintf(w, "# %s\n%s\n\n", r.ID, r.Description); err != nil {
			return fmt.Errorf("hint.WriteRulesMarkdown: %w", err)
		}
	}
	return nil
}

// VisibilityIntent is the fixed rationale (principle P4).
// gcrhrules lists it as the rule's description.
const VisibilityIntent = "P4(層/抽象の漏れ): private より public ユーティリティを志向しテスト可能にする。" +
	"cmd/ には CLI 固有のものだけ、tools/ 配下も責務外を公開しない。他パッケージから使うなら適切なパッケージへ移す。" +
	"private は契約(仕様)が不安定な時の最終手段で、まず安定シグネチャを設計する。"

// NilCheckIntent is the fixed rationale (principles P1/P3).
// gcrhrules lists it as the rule's description.
const NilCheckIntent = "P1/P3(驚き最小/局所可読性): 注入された協調子の nil フォールバックは、" +
	"期待する振る舞いを呼び出し側から読めなくする。既定値に暗黙で頼らず、呼び出し側で明示的に inject する。" +
	"分岐入れ忘れのバグを避けるため NullObject を注入して分岐自体を消すのがよい。"

// ContractIntent is the fixed rationale (criteria name-encodes-contract).
// gcrhrules lists it as the rule's description.
const ContractIntent = "name-encodes-contract: 関数名のファミリ(Must*/Write*/*String/Is*・Has*)は入出力形状とエラー規約を符号化する。" +
	"名前が示す契約とシグネチャが食い違うと、呼び出し側は本体を読まないと振る舞いを把握できない。" +
	"ファミリ表を 1 つ決め、全パッケージで同型に揃える(Must*→失敗時 panic、Write*(w,X)→io.Writer 先頭、*String→string を返す、Is*/Has*→bool を返す)。"

// FactDupIntent is the fixed rationale (criteria no-fact-duplication).
// gcrhrules lists it as the rule's description.
const FactDupIntent = "no-fact-duplication: 同じ事実を 2 箇所に持つと片方だけ更新されて矛盾しうる。" +
	"マップのキーが値自身のフィールド(m[x.F] = x)なら、キーは値から常に導出できるので冗長。" +
	"正規形を 1 箇所に保ち、キーは値から都度導出する。(導出フィールド・複数コンテナ複製の検出は対象外)"

// StringlyIntent is the fixed rationale (criteria no-stringly-typed-domain).
// gcrhrules lists it as the rule's description.
const StringlyIntent = "no-stringly-typed-domain: 意味論を持つ値(モード・種別・条件)を素の string で持ち回ると、" +
	"別ドメインの値を取り違えても型検査を通ってしまう。named type + 型名を接頭辞に持つ定数群にして、誤った値を型エラーにする。"

// SortComparatorIntent is the fixed rationale (criteria semantic-sort-key).
// gcrhrules lists it as the rule's description.
const SortComparatorIntent = "semantic-sort-key: 正準順序はドメインとして意味のあるキー(宣言順など)で定義し、" +
	"ID の辞書順・ハッシュ順・ポインタ順など手近なキーで代用しない。比較関数はインラインクロージャの重複を避け、" +
	"名前つき(CompareXxx)で共有する。キー衝突で要素が消える map 経由ソートは NG。"

// MapRangeSinkIntent is the fixed rationale (criteria canonicalize-before-sink).
// gcrhrules lists it as the rule's description.
const MapRangeSinkIntent = "canonicalize-before-sink: Go の map の反復順は未規定なので、map の range を直接 sink" +
	"(append / Fprint* / Write*)へ流すと成果物のバイト列が実行ごとに変わりうる。" +
	"Sorted*/Canonical* 関数を唯一の通り道にし、裸の range を sink 側に書かせない。"

// MustHelperIntent is the fixed rationale (criteria must-helpers-shared).
// gcrhrules lists it as the rule's description.
const MustHelperIntent = "must-helpers-shared: テスト配管の mustXxx ヘルパを各テストパッケージで再実装すると重複する。" +
	"本体 API に Must*(例: csdf.MustParse)として昇格し、共有する。"

// PrivateHelperIntent is the fixed rationale (criteria test-need-is-real-need).
// gcrhrules lists it as the rule's description.
const PrivateHelperIntent = "test-need-is-real-need: テストで必要だった操作はパッケージ利用者のテストでも必要になる。" +
	"_test.go は外部から import できないため、private ヘルパのままでは利用者ごとに同じ配管が重複する" +
	"(製品ロジックを含まない薄い t.Fatal アダプタでも同じ)。" +
	"本体 API の公開ユーティリティ(例: Parse(io.Reader) を包む MustParseFile(path)。panic 方式なら testing 非依存)として昇格する。"

// DiffAssertIntent is the fixed rationale (criteria exact-assert-diff-for-message).
// gcrhrules lists it as the rule's description.
const DiffAssertIntent = "exact-assert-diff-for-message: テストの合否は厳密等値(want != got / DeepEqual)で決め、" +
	"差分ツールは失敗メッセージ専用にする。差分ライブラリの結果を if 条件にすると、無視オプションで回帰がすり抜ける経路を検査器内に作る。"

// SerializerRoundtripIntent is the fixed rationale (criteria
// roundtrip-for-serializers).
// gcrhrules lists it as the rule's description.
const SerializerRoundtripIntent = "roundtrip-for-serializers: 直列化器には decode∘encode = id の往復テストを必ず併設する。" +
	"encode 片道テストだけでは、読み戻すと欠落・型崩れする wire format を検出できない。" +
	"同パッケージに Unmarshal/Decode→元と厳密比較のテストを 1 本追加する。"

// DefaultComparisonIntent is the fixed rationale (criteria single-normalizer).
// gcrhrules lists it as the rule's description.
const DefaultComparisonIntent = "single-normalizer: 既定値・中立元・正規形の判定は値ごとにちょうど 1 つの関数" +
	"(IsDefault/IsZero/Normalize)に集約する。同じ既定値比較が 2 箇所以上にあると、片方だけ変更されて判定が非一貫になる経路ができる。" +
	"(検査は変更ファイル内のみ。未変更ファイルとの重複は見えない)"

// NonASCIILiteralIntent is the fixed rationale (criteria canonical-lexical-form).
// gcrhrules lists it as the rule's description.
const NonASCIILiteralIntent = "canonical-lexical-form: 生成テキストは対象言語の正準字句形に従う。" +
	"数学記号・スマートクォート・全角記号の生形は、対象言語がエスケープ表記を持つなら正準表記に統一する。" +
	"(かな・漢字など自ドメインの自然言語文字は対象外)"

// PrinterDupIntent is the fixed rationale (criteria one-printer-per-production).
// gcrhrules lists it as the rule's description.
const PrinterDupIntent = "one-printer-per-production: 対象言語の 1 構文はコード中のちょうど 1 箇所で組み立てる。" +
	"同じ構文骨格(キーワード・書式)が複数のリテラルに現れると、書式変更が N 箇所に波及する。" +
	"構文ごとに Write<Production> 関数 1 つにし、可変部は引数で注入する。(検査は変更ファイル内のみ)"
