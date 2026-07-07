package hint

import (
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestJoinHint(t *testing.T) {
	cases := map[string]struct {
		kv   []string
		want string
	}{
		"empty":             {kv: nil, want: ""},
		"one pair":          {kv: []string{"a", "1"}, want: "a=1"},
		"two pairs":         {kv: []string{"a", "1", "b", "2"}, want: "a=1; b=2"},
		"empty value skips": {kv: []string{"a", "", "b", "2"}, want: "b=2"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := JoinHint(c.kv...); got != c.want {
				t.Errorf("JoinHint(%q) = %q, want %q", c.kv, got, c.want)
			}
		})
	}
}

func TestRuleHint(t *testing.T) {
	cases := map[string]struct {
		vars PromptVars
		want string
	}{
		"visibility-placement": {
			vars: PromptVars{DeclKind: "func", Role: "bar does things"},
			want: "kind=func; exported=false; in_cmd=false; has_test=false; role=bar does things",
		},
		"nil-fallback": {
			vars: PromptVars{Expr: "now", NilKind: "func", Cmp: "==", Detail: "now = def"},
			want: "cond=now == nil; kind=func; detail=now = def",
		},
		"name-encodes-contract": {
			vars: PromptVars{Family: "Must*", Got: "(int, error)", Want: "no error"},
			want: "family=Must*; got=(int, error); want=no error",
		},
		"no-fact-duplication": {
			vars: PromptVars{Map: "m", Key: "x.ID", Value: "x"},
			want: "map=m; key=x.ID; value=x",
		},
		"no-stringly-typed-domain": {
			vars: PromptVars{Shape: "switch", Expr: "mode", Values: `"a", "b"`},
			want: `shape=switch; expr=mode; values="a", "b"`,
		},
		"semantic-sort-key": {
			vars: PromptVars{Call: "sort.Slice", Comparator: "a[i].N < a[j].N"},
			want: "call=sort.Slice; comparator=a[i].N < a[j].N",
		},
		"canonicalize-before-sink": {
			vars: PromptVars{RangeExpr: "m", Sink: "fmt.Fprintf"},
			want: "range=m; sink=fmt.Fprintf",
		},
		"must-helpers-shared":    {vars: PromptVars{}, want: ""},
		"test-need-is-real-need": {vars: PromptVars{}, want: ""},
		"exact-assert-diff-for-message": {
			vars: PromptVars{Cond: `cmp.Diff(a, b) != ""`},
			want: `cond=cmp.Diff(a, b) != ""`,
		},
		"roundtrip-for-serializers": {vars: PromptVars{}, want: ""},
		"single-normalizer": {
			vars: PromptVars{Expr: "s", Literal: `""`, Count: 2},
			want: `expr=s; literal=""; count=2`,
		},
		"canonical-lexical-form": {
			vars: PromptVars{Literal: `"a ∧ b"`, Chars: "∧"},
			want: `literal="a ∧ b"; chars=∧`,
		},
		"one-printer-per-production": {
			vars: PromptVars{Fragment: "CREATE TABLE", Count: 2},
			want: "fragment=CREATE TABLE; count=2",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r, ok := KnownRule(name)
			if !ok {
				t.Fatalf("unknown rule %q", name)
			}
			if got := r.Hint(c.vars); got != c.want {
				t.Errorf("Hint = %q, want %q", got, c.want)
			}
		})
	}
	for _, r := range Rules {
		if _, ok := cases[r.ID]; !ok {
			t.Errorf("rule %q has no Hint test case", r.ID)
		}
	}
}

func TestFindingRecords(t *testing.T) {
	cases := map[string]struct {
		units   []PromptUnit
		want    [][]string
		wantErr bool
	}{
		"empty": {units: nil, want: [][]string{}},
		"one row per unit": {
			units: []PromptUnit{
				{Rule: "nil-fallback", Path: "foo/baz/z.go", Vars: PromptVars{Symbol: "foo.baz.New", Expr: "now", NilKind: "func", Cmp: "=="}},
				{Rule: "must-helpers-shared", Path: "foo/p/p_test.go", Vars: PromptVars{Symbol: "foo.p.mustX"}},
			},
			want: [][]string{
				{"foo/baz/z.go", "foo.baz.New", "nil-fallback", "cond=now == nil; kind=func"},
				{"foo/p/p_test.go", "foo.p.mustX", "must-helpers-shared", ""},
			},
		},
		"unknown rule": {units: []PromptUnit{{Rule: "meta-principles"}}, wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := FindingRecords(c.units)
			if (err != nil) != c.wantErr {
				t.Fatalf("FindingRecords() error = %v, wantErr %v", err, c.wantErr)
			}
			if c.wantErr {
				return
			}
			if !reflect.DeepEqual(c.want, got) {
				t.Errorf("records mismatch (-want +got):\n%s", cmp.Diff(c.want, got))
			}
		})
	}
}
