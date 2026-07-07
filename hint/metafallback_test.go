package hint

import (
	"strings"
	"testing"
)

func TestMetaFallbackUnits(t *testing.T) {
	files := map[string]string{
		"a/a.go": "package a\n\nfunc Covered() {}\n\nfunc Uncovered() {}\n",
	}
	changed := map[string]map[string]bool{"a/a.go": symSet("Covered", "Uncovered")}

	t.Run("lists changed symbols no rule covered", func(t *testing.T) {
		units := []PromptUnit{{Rule: "visibility-placement", Vars: PromptVars{Symbol: "a.Covered"}}}
		got := MetaFallbackUnits(units, files, changed)
		if len(got) != 1 || got[0].Rule != "meta-principles" {
			t.Fatalf("got %#v, want one meta-principles unit", got)
		}
		syms := got[0].Vars.MetaSymbols
		if !strings.Contains(syms, "a.Uncovered") {
			t.Errorf("MetaSymbols missing a.Uncovered:\n%s", syms)
		}
		if strings.Contains(syms, "a.Covered") {
			t.Errorf("MetaSymbols should not list the covered a.Covered:\n%s", syms)
		}
		if !strings.Contains(got[0].Vars.MetaQuestions, "one-decision-one-place") {
			t.Errorf("MetaQuestions missing the principle questions:\n%s", got[0].Vars.MetaQuestions)
		}
	})

	t.Run("no unit when every symbol is covered", func(t *testing.T) {
		units := []PromptUnit{
			{Rule: "visibility-placement", Vars: PromptVars{Symbol: "a.Covered"}},
			{Rule: "visibility-placement", Vars: PromptVars{Symbol: "a.Uncovered"}},
		}
		if got := MetaFallbackUnits(units, files, changed); got != nil {
			t.Errorf("MetaFallbackUnits() = %#v, want nil", got)
		}
	})
}

func TestRenderMetaQuestions(t *testing.T) {
	cases := map[string]struct {
		principles []MetaPrinciple
		want       string
	}{
		"empty": {principles: nil, want: ""},
		"two principles": {
			principles: []MetaPrinciple{{ID: "a", Question: "qa"}, {ID: "b", Question: "qb"}},
			want:       "- a: qa\n- b: qb",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := RenderMetaQuestions(c.principles); got != c.want {
				t.Errorf("RenderMetaQuestions() = %q, want %q", got, c.want)
			}
		})
	}
}
