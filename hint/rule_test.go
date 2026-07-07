package hint

import (
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestKnownRule(t *testing.T) {
	cases := map[string]struct {
		id     string
		wantID string
		wantOK bool
	}{
		"canonical visibility-placement resolves to itself": {id: "visibility-placement", wantID: "visibility-placement", wantOK: true},
		"canonical nil-fallback resolves to itself":         {id: "nil-fallback", wantID: "nil-fallback", wantOK: true},
		"legacy alias r1 resolves to visibility-placement":  {id: "r1", wantID: "visibility-placement", wantOK: true},
		"legacy alias r2 resolves to nil-fallback":          {id: "r2", wantID: "nil-fallback", wantOK: true},
		"unknown id is not found":                           {id: "r9", wantID: "", wantOK: false},
		"empty id is not found":                             {id: "", wantID: "", wantOK: false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r, ok := KnownRule(c.id)
			if ok != c.wantOK {
				t.Fatalf("KnownRule(%q) ok = %v, want %v", c.id, ok, c.wantOK)
			}
			if ok && r.ID != c.wantID {
				t.Errorf("KnownRule(%q).ID = %q, want %q", c.id, r.ID, c.wantID)
			}
		})
	}
}

// TestRuleUnitsAliasMatchesCanonical pins that a legacy alias produces the same
// units as its canonical id, so the rename stays backward compatible.
func TestRuleUnitsAliasMatchesCanonical(t *testing.T) {
	files := map[string]string{
		"p/p.go": "package p\n\nfunc New(now func() int) {\n\tif now == nil {\n\t\tnow = def\n\t}\n}\n",
	}
	changed := map[string]map[string]bool{"p/p.go": symSet("New", "package")}

	cases := map[string]struct{ alias, canonical string }{
		"r1 == visibility-placement": {alias: "r1", canonical: "visibility-placement"},
		"r2 == nil-fallback":         {alias: "r2", canonical: "nil-fallback"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			au, err := RuleUnits(c.alias, files, changed, nil)
			if err != nil {
				t.Fatalf("RuleUnits(%q) error = %v", c.alias, err)
			}
			cu, err := RuleUnits(c.canonical, files, changed, nil)
			if err != nil {
				t.Fatalf("RuleUnits(%q) error = %v", c.canonical, err)
			}
			if len(cu) == 0 {
				t.Fatalf("RuleUnits(%q) returned no units", c.canonical)
			}
			if !reflect.DeepEqual(cu, au) {
				t.Errorf("units mismatch alias vs canonical (-canonical +alias):\n%s", cmp.Diff(cu, au))
			}
		})
	}
}

func TestRulesAreComplete(t *testing.T) {
	// Every rule must carry the fields the dispatch and CLI usage read, so a new
	// entry cannot silently omit one.
	for _, r := range Rules {
		if r.ID == "" {
			t.Errorf("a rule has an empty ID")
		}
		if r.Summary == "" {
			t.Errorf("rule %q has an empty Summary", r.ID)
		}
		if r.Intent == "" {
			t.Errorf("rule %q has an empty Intent", r.ID)
		}
		if r.Hint == nil {
			t.Errorf("rule %q has a nil Hint", r.ID)
		}
		if r.Units == nil {
			t.Errorf("rule %q has a nil Units", r.ID)
		}
	}
}

func TestRuleFor(t *testing.T) {
	r := RuleFor(RuleSpec[string]{
		ID:      "x",
		Summary: "summary",
		Intent:  "intent",
		Hint:    NoHintText,
		Detect: func(files map[string]string, _ map[string]map[string]bool) ([]string, error) {
			var found []string
			for path := range files {
				found = append(found, path)
			}
			return found, nil
		},
		Units: func(found []string) []PromptUnit {
			var units []PromptUnit
			for _, f := range found {
				units = append(units, PromptUnit{Rule: "x", Path: f})
			}
			return units
		},
	})

	if r.ID != "x" || r.Summary != "summary" || r.Intent != "intent" {
		t.Errorf("Rule = {ID:%q Summary:%q Intent:%q}, want {x summary intent}", r.ID, r.Summary, r.Intent)
	}
	got, err := r.Units(map[string]string{"a.go": ""}, nil, nil)
	if err != nil {
		t.Fatalf("Units() error = %v", err)
	}
	want := []PromptUnit{{Rule: "x", Path: "a.go"}}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("Units() mismatch (-want +got):\n%s", cmp.Diff(want, got))
	}
}
