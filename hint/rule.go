package hint

import "fmt"

// Rule is one extraction rule: its identity, the extractor that turns a change
// into prompt units, and the Hint that condenses a unit into the hint column of
// a finding row. Units takes (after source, changed symbols, roles), so a rule
// that ignores roles simply drops it.
//
// A rule is added by appending one entry to Rules — the single table that
// RuleUnits, FindingRecords, KnownRule, and the CLI usage all read — so a new rule is
// never wired into several places (the one-decision-one-place discipline the
// rules themselves preach).
type Rule struct {
	ID      string                  // canonical kebab-case id, e.g. "nil-fallback"
	Aliases []string                // legacy ids accepted for the same rule, e.g. "r2"
	Summary string                  // one-line description for CLI usage
	Intent  string                  // the principle behind the rule, listed by gcrhrules
	Hint    func(PromptVars) string // the hint column of a finding row
	Units   func(files map[string]string, changed map[string]map[string]bool, roles map[string]string) ([]PromptUnit, error)
}

// Rules is the ordered registry of every extraction rule. Its order is the order
// rules run in for "-rule all" output. Every entry but
// visibility-placement — the only rule that reads roles — is built with RuleFor,
// so a new rule is one RuleSpec literal.
var Rules = []Rule{
	{
		ID:      "visibility-placement",
		Aliases: []string{"r1"},
		Summary: "declaration visibility/placement (private->public utility, cmd/ scope)",
		Intent:  VisibilityIntent,
		Hint:    VisibilityHintText,
		Units: func(files map[string]string, changed map[string]map[string]bool, roles map[string]string) ([]PromptUnit, error) {
			decls, err := VisibilityHints(files, changed, roles)
			if err != nil {
				return nil, err
			}
			return VisibilityPromptUnits(decls), nil
		},
	},
	RuleFor(RuleSpec[NilCheck]{
		ID:      "nil-fallback",
		Aliases: []string{"r2"},
		Summary: "nil fallback on an injected collaborator (inject explicitly instead)",
		Intent:  NilCheckIntent,
		Hint:    NilCheckHintText,
		Detect:  NilCheckHints,
		Units:   NilCheckPromptUnits,
	}),
	RuleFor(RuleSpec[ContractMismatch]{
		ID:      "name-encodes-contract",
		Summary: "function name family vs signature (Must*/Write*/*String/Is*)",
		Intent:  ContractIntent,
		Hint:    ContractHintText,
		Detect:  ContractHints,
		Units:   ContractPromptUnits,
	}),
	RuleFor(RuleSpec[FactDup]{
		ID:      "no-fact-duplication",
		Summary: "map keyed by the value's own field (m[x.F] = x)",
		Intent:  FactDupIntent,
		Hint:    FactDupHintText,
		Detect:  FactDupHints,
		Units:   FactDupPromptUnits,
	}),
	RuleFor(RuleSpec[StringlyDomain]{
		ID:      "no-stringly-typed-domain",
		Summary: "string switch / untyped string const group (use a named type)",
		Intent:  StringlyIntent,
		Hint:    StringlyHintText,
		Detect:  StringlyHints,
		Units:   StringlyPromptUnits,
	}),
	RuleFor(RuleSpec[SortComparator]{
		ID:      "semantic-sort-key",
		Summary: "inline closure comparator passed to sort.Slice/slices.SortFunc",
		Intent:  SortComparatorIntent,
		Hint:    SortComparatorHintText,
		Detect:  SortComparatorHints,
		Units:   SortComparatorPromptUnits,
	}),
	RuleFor(RuleSpec[MapRangeSink]{
		ID:      "canonicalize-before-sink",
		Summary: "map range feeding a sink without canonicalization (nondeterministic output)",
		Intent:  MapRangeSinkIntent,
		Hint:    MapRangeSinkHintText,
		Detect:  MapRangeSinkHints,
		Units:   MapRangeSinkPromptUnits,
	}),
	RuleFor(RuleSpec[MustHelper]{
		ID:      "must-helpers-shared",
		Summary: "unexported mustXxx test helper (promote to a shared Must*)",
		Intent:  MustHelperIntent,
		Hint:    NoHintText,
		Detect:  MustHelperHints,
		Units:   MustHelperPromptUnits,
	}),
	RuleFor(RuleSpec[PrivateHelper]{
		ID:      "test-need-is-real-need",
		Summary: "unexported test-file helper (promote to a public production utility)",
		Intent:  PrivateHelperIntent,
		Hint:    NoHintText,
		Detect:  PrivateHelperHints,
		Units:   PrivateHelperPromptUnits,
	}),
	RuleFor(RuleSpec[DiffAssert]{
		ID:      "exact-assert-diff-for-message",
		Summary: "test that decides pass/fail from a diff result (use exact equality)",
		Intent:  DiffAssertIntent,
		Hint:    DiffAssertHintText,
		Detect:  DiffAssertHints,
		Units:   DiffAssertPromptUnits,
	}),
	RuleFor(RuleSpec[SerializerRoundtrip]{
		ID:      "roundtrip-for-serializers",
		Summary: "changed Marshal/Encode with no Unmarshal/Decode test in its package",
		Intent:  SerializerRoundtripIntent,
		Hint:    NoHintText,
		Detect:  SerializerRoundtripHints,
		Units:   SerializerRoundtripPromptUnits,
	}),
	RuleFor(RuleSpec[DefaultComparison]{
		ID:      "single-normalizer",
		Summary: "same default-value comparison (== \"\" / == 0) in 2+ places",
		Intent:  DefaultComparisonIntent,
		Hint:    DefaultComparisonHintText,
		Detect:  DefaultComparisonHints,
		Units:   DefaultComparisonPromptUnits,
	}),
	RuleFor(RuleSpec[NonASCIILiteral]{
		ID:      "canonical-lexical-form",
		Summary: "raw math symbol / smart quote / full-width glyph in an output literal",
		Intent:  NonASCIILiteralIntent,
		Hint:    NonASCIILiteralHintText,
		Detect:  NonASCIILiteralHints,
		Units:   NonASCIILiteralPromptUnits,
	}),
	RuleFor(RuleSpec[PrinterDup]{
		ID:      "one-printer-per-production",
		Summary: "same output-syntax fragment assembled in 2+ places",
		Intent:  PrinterDupIntent,
		Hint:    PrinterDupHintText,
		Detect:  PrinterDupHints,
		Units:   PrinterDupPromptUnits,
	}),
}

// RuleSpec describes a rule whose detector ignores roles: the Rule fields by
// name plus the detector (Detect) and the unit shaper (Units) of its findings.
// Named fields keep the several string fields from being swapped silently.
type RuleSpec[T any] struct {
	ID      string
	Aliases []string
	Summary string
	Intent  string
	Hint    func(PromptVars) string
	Detect  func(files map[string]string, changed map[string]map[string]bool) ([]T, error)
	Units   func([]T) []PromptUnit
}

// RuleFor builds a Rule from spec: the Rule's Units runs Detect then Units. It
// removes the mechanical adapter boilerplate that would otherwise repeat per
// rule. The role-taking rule (visibility-placement) is written by hand.
func RuleFor[T any](spec RuleSpec[T]) Rule {
	return Rule{
		ID:      spec.ID,
		Aliases: spec.Aliases,
		Summary: spec.Summary,
		Intent:  spec.Intent,
		Hint:    spec.Hint,
		Units: func(files map[string]string, changed map[string]map[string]bool, _ map[string]string) ([]PromptUnit, error) {
			found, err := spec.Detect(files, changed)
			if err != nil {
				return nil, err
			}
			return spec.Units(found), nil
		},
	}
}

// KnownRule resolves a rule id — either a canonical ID or a legacy alias — to its
// Rule. The second result is false for an unknown id. It is the single point that
// maps an id to a rule, so a front end never re-implements alias resolution.
func KnownRule(id string) (Rule, bool) {
	for _, r := range Rules {
		if r.ID == id {
			return r, true
		}
		for _, a := range r.Aliases {
			if a == id {
				return r, true
			}
		}
	}
	return Rule{}, false
}

// PromptUnits runs the selected rule(s) over a change and returns the prompt
// units. "all" runs every rule in Rules order followed by the meta-principles
// fallback; any other value runs the single resolved rule. An unknown rule is an
// error.
func PromptUnits(rule string, files map[string]string, changed map[string]map[string]bool, roles map[string]string) ([]PromptUnit, error) {
	units, err := RuleUnits(rule, files, changed, roles)
	if err != nil {
		return nil, err
	}
	if rule == "all" {
		// The meta_principles fallback runs last, over the symbols no rule caught.
		units = append(units, MetaFallbackUnits(units, files, changed)...)
	}
	return units, nil
}

// RuleUnits runs the selected rule(s) over a change and returns their prompt
// units, without the meta-principles fallback. "all" runs every rule in Rules
// order; any other value runs the single resolved rule. An unknown rule is an
// error.
func RuleUnits(rule string, files map[string]string, changed map[string]map[string]bool, roles map[string]string) ([]PromptUnit, error) {
	if rule == "all" {
		var units []PromptUnit
		for _, r := range Rules {
			u, err := r.Units(files, changed, roles)
			if err != nil {
				return nil, err
			}
			units = append(units, u...)
		}
		return units, nil
	}

	r, ok := KnownRule(rule)
	if !ok {
		return nil, fmt.Errorf("hint.RuleUnits: unknown rule %q", rule)
	}
	return r.Units(files, changed, roles)
}
