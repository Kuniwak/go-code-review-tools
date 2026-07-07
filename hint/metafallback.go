package hint

import (
	"path"
	"sort"
	"strings"
)

// MetaPrinciple is one meta_principle: its id and the review question a
// reviewer asks of a change no specific rule caught.
type MetaPrinciple struct {
	ID       string
	Question string
}

// MetaPrinciples is the fixed table of the seven meta_principles from
// REVIEW_CRITERIA, each with the review_question a reviewer asks of a change that
// no specific rule caught. It is the single source of the fallback questions.
var MetaPrinciples = []MetaPrinciple{
	{"semantic-role-separation", "この名前は「何であるか」と「どこで使われるか」のどちらを符号化しているか。両方なら、分離したとき誰が救われるか。"},
	{"inconsistency-unrepresentable", "この構造体・この 2 フィールドに、互いに矛盾する値を代入したらコンパイルは通るか。通るなら、それを防ぐのは誰（規約か型か）か。"},
	{"one-decision-one-place", "この if 条件・この書式・この比較は、コードベース内で唯一の実装か。同じ問いに答える別の実装を grep で見つけられるか。"},
	{"artifact-as-pure-function", "同じ入力で 2 回実行してバイト同一か。同一でないなら、どの非決定源がどの経路で漏れているか。"},
	{"every-element-justified", "この定義・import・prelude・節を消したら成果物は壊れるか。壊れないなら、なぜ出力しているのか。"},
	{"provenance-through-channels", "この成果物の要素から元ソースの行・原文まで、機械的に遡れるか。遡る経路は意味部分を汚染していないか。"},
	{"verifier-sensitivity", "この検査をすり抜けられる壊れ方を 1 つ構成できるか（無視されるフィールド、比較されない部分、読み戻されない直列化）。"},
}

// metaQuestions is the rendered bullet list of the meta_principle questions,
// built once from MetaPrinciples.
var metaQuestions = RenderMetaQuestions(MetaPrinciples)

// RenderMetaQuestions renders principles as "- id: question" bullets, one per
// line, without a trailing newline.
func RenderMetaQuestions(principles []MetaPrinciple) string {
	var b strings.Builder
	for _, m := range principles {
		b.WriteString("- " + m.ID + ": " + m.Question + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// MetaFallbackUnits returns the meta_principles fallback block for a change: a
// single prompt unit listing the changed production symbols that no rule unit
// covered, paired with the seven review_questions. It returns nil when every
// changed symbol is already covered. It is the last stage of "-rule all" prompt
// output and is never emitted as TSV (it has no column shape).
func MetaFallbackUnits(units []PromptUnit, files map[string]string, changed map[string]map[string]bool) []PromptUnit {
	covered := make(map[string]bool, len(units))
	for _, u := range units {
		covered[u.Vars.Symbol] = true
	}

	seen := map[string]bool{}
	var uncovered []string
	for _, p := range ChangedGoFiles(files, changed) {
		dir := path.Dir(p)
		for key := range changed[p] {
			q := Qualify(dir, key)
			if covered[q] || seen[q] {
				continue
			}
			seen[q] = true
			uncovered = append(uncovered, q)
		}
	}
	if len(uncovered) == 0 {
		return nil
	}
	sort.Strings(uncovered)

	return []PromptUnit{{
		Rule: "meta-principles",
		Vars: PromptVars{
			MetaSymbols:   "- " + strings.Join(uncovered, "\n- "),
			MetaQuestions: metaQuestions,
		},
	}}
}
