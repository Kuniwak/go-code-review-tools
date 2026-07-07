package hint

import (
	"fmt"
	"strconv"
	"strings"
)

// JoinHint renders alternating key, value arguments as "k1=v1; k2=v2" for the
// hint column of a finding row. A pair whose value is empty is skipped, so a
// hint carries only what distinguishes this finding from others of its rule.
func JoinHint(kv ...string) string {
	var parts []string
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			continue
		}
		parts = append(parts, kv[i]+"="+kv[i+1])
	}
	return strings.Join(parts, "; ")
}

// NoHintText is the Hint of a rule whose findings differ only by symbol.
func NoHintText(PromptVars) string { return "" }

// VisibilityHintText is the visibility-placement hint.
func VisibilityHintText(v PromptVars) string {
	return JoinHint("kind", v.DeclKind, "exported", strconv.FormatBool(v.Exported), "in_cmd", strconv.FormatBool(v.InCmd),
		"has_test", strconv.FormatBool(v.HasTest), "role", v.Role)
}

// NilCheckHintText is the nil-fallback hint.
func NilCheckHintText(v PromptVars) string {
	return JoinHint("cond", v.Expr+" "+v.Cmp+" nil", "kind", v.NilKind, "detail", v.Detail)
}

// ContractHintText is the name-encodes-contract hint.
func ContractHintText(v PromptVars) string {
	return JoinHint("family", v.Family, "got", v.Got, "want", v.Want)
}

// FactDupHintText is the no-fact-duplication hint.
func FactDupHintText(v PromptVars) string {
	return JoinHint("map", v.Map, "key", v.Key, "value", v.Value)
}

// StringlyHintText is the no-stringly-typed-domain hint.
func StringlyHintText(v PromptVars) string {
	return JoinHint("shape", v.Shape, "expr", v.Expr, "values", v.Values)
}

// SortComparatorHintText is the semantic-sort-key hint.
func SortComparatorHintText(v PromptVars) string {
	return JoinHint("call", v.Call, "comparator", v.Comparator)
}

// MapRangeSinkHintText is the canonicalize-before-sink hint.
func MapRangeSinkHintText(v PromptVars) string {
	return JoinHint("range", v.RangeExpr, "sink", v.Sink)
}

// DiffAssertHintText is the exact-assert-diff-for-message hint.
func DiffAssertHintText(v PromptVars) string {
	return JoinHint("cond", v.Cond)
}

// DefaultComparisonHintText is the single-normalizer hint.
func DefaultComparisonHintText(v PromptVars) string {
	return JoinHint("expr", v.Expr, "literal", v.Literal, "count", strconv.Itoa(v.Count))
}

// NonASCIILiteralHintText is the canonical-lexical-form hint.
func NonASCIILiteralHintText(v PromptVars) string {
	return JoinHint("literal", v.Literal, "chars", v.Chars)
}

// PrinterDupHintText is the one-printer-per-production hint.
func PrinterDupHintText(v PromptVars) string {
	return JoinHint("fragment", v.Fragment, "count", strconv.Itoa(v.Count))
}

// FindingHeader names the columns of a FindingRecords row. The rule_id column
// joins with gcrhrules' TSV output.
var FindingHeader = []string{"path", "symbol", "rule_id", "hint"}

// FindingRecords renders prompt units as rule-independent TSV records aligned
// with FindingHeader. A unit whose rule is not in Rules (e.g. the meta-principles
// fallback) is an error, since it has no hint shape.
func FindingRecords(units []PromptUnit) ([][]string, error) {
	records := make([][]string, 0, len(units))
	for _, u := range units {
		r, ok := KnownRule(u.Rule)
		if !ok {
			return nil, fmt.Errorf("hint.FindingRecords: unknown rule %q", u.Rule)
		}
		records = append(records, []string{u.Path, u.Vars.Symbol, r.ID, r.Hint(u.Vars)})
	}
	return records, nil
}
