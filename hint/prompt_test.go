package hint

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestVisibilityPromptUnits(t *testing.T) {
	decls := []Decl{
		{Pkg: "bar", Path: "foo/bar/x.go", Kind: "func", Name: "helper"},                              // private func: kept
		{Pkg: "bar", Path: "foo/bar/x.go", Kind: "func", Name: "Exported", Exported: true},            // exported non-cmd: dropped
		{Pkg: "bar", Path: "foo/bar/x.go", Kind: "package", Name: "bar"},                              // package: kept
		{Pkg: "cmd", Path: "foo/cmd/y.go", Kind: "func", Name: "MyFunc", Exported: true, InCmd: true}, // cmd exported: kept
		{Pkg: "bar", Path: "foo/bar/x.go", Kind: "type", Name: "hidden"},                              // private type: kept
	}

	got := VisibilityPromptUnits(decls)

	var symbols []string
	for _, u := range got {
		if u.Rule != "visibility-placement" {
			t.Errorf("unit rule = %q, want visibility-placement", u.Rule)
		}
		symbols = append(symbols, u.Vars.Symbol)
	}
	want := []string{"foo.bar.helper", "foo.bar", "foo.cmd.MyFunc", "foo.bar.hidden"}
	if !reflect.DeepEqual(want, symbols) {
		t.Errorf("kept symbols mismatch (-want +got):\n%s", cmp.Diff(want, symbols))
	}
}

func TestNilCheckPromptUnits(t *testing.T) {
	checks := []NilCheck{
		{Pkg: "baz", Path: "foo/baz/z.go", Enclosing: "New", Expr: "now", Kind: "func", Origin: "param", Cmp: "==", Detail: "now = def"},
	}
	got := NilCheckPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "nil-fallback" {
		t.Fatalf("got %#v, want one nil-fallback unit", got)
	}
	if got[0].Vars.Symbol != "foo.baz.New" || got[0].Vars.Expr != "now" || got[0].Vars.NilKind != "func" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestContractPromptUnits(t *testing.T) {
	checks := []ContractMismatch{
		{Pkg: "p", Path: "foo/p/p.go", Symbol: "MustParse", Family: "Must*", Got: "(int, error)", Want: wantMustNoError},
	}
	got := ContractPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "name-encodes-contract" {
		t.Fatalf("got %#v, want one name-encodes-contract unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.MustParse" || got[0].Vars.Family != "Must*" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestFactDupPromptUnits(t *testing.T) {
	checks := []FactDup{
		{Pkg: "p", Path: "foo/p/p.go", Enclosing: "Index", Map: "m", Key: "x.ID", Value: "x"},
	}
	got := FactDupPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "no-fact-duplication" {
		t.Fatalf("got %#v, want one no-fact-duplication unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.Index" || got[0].Vars.Key != "x.ID" || got[0].Vars.Value != "x" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestStringlyPromptUnits(t *testing.T) {
	checks := []StringlyDomain{
		{Pkg: "p", Path: "foo/p/p.go", Enclosing: "route", Shape: "switch", Expr: "mode", Values: []string{"a", "b"}},
	}
	got := StringlyPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "no-stringly-typed-domain" {
		t.Fatalf("got %#v, want one no-stringly-typed-domain unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.route" || got[0].Vars.Shape != "switch" || got[0].Vars.Values != "a, b" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestSortComparatorPromptUnits(t *testing.T) {
	checks := []SortComparator{
		{Pkg: "p", Path: "foo/p/p.go", Enclosing: "order", Call: "sort.Slice", Comparator: "return xs[i].ID < xs[j].ID"},
	}
	got := SortComparatorPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "semantic-sort-key" {
		t.Fatalf("got %#v, want one semantic-sort-key unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.order" || got[0].Vars.Call != "sort.Slice" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestMapRangeSinkPromptUnits(t *testing.T) {
	checks := []MapRangeSink{
		{Pkg: "p", Path: "foo/p/p.go", Enclosing: "keys", RangeExpr: "m", Sink: "append"},
	}
	got := MapRangeSinkPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "canonicalize-before-sink" {
		t.Fatalf("got %#v, want one canonicalize-before-sink unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.keys" || got[0].Vars.RangeExpr != "m" || got[0].Vars.Sink != "append" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestMustHelperPromptUnits(t *testing.T) {
	checks := []MustHelper{
		{Pkg: "p", Path: "foo/p/p_test.go", Name: "mustBuild"},
	}
	got := MustHelperPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "must-helpers-shared" {
		t.Fatalf("got %#v, want one must-helpers-shared unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.mustBuild" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestPrivateHelperPromptUnits(t *testing.T) {
	checks := []PrivateHelper{
		{Pkg: "p", Path: "foo/p/p_test.go", Name: "parse"},
	}
	got := PrivateHelperPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "test-need-is-real-need" {
		t.Fatalf("got %#v, want one test-need-is-real-need unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.parse" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestDiffAssertPromptUnits(t *testing.T) {
	checks := []DiffAssert{
		{Pkg: "p", Path: "foo/p/p_test.go", TestFunc: "TestF", Cond: "diff := cmp.Diff(want, got); diff != \"\""},
	}
	got := DiffAssertPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "exact-assert-diff-for-message" {
		t.Fatalf("got %#v, want one exact-assert-diff-for-message unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.TestF" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestSerializerRoundtripPromptUnits(t *testing.T) {
	checks := []SerializerRoundtrip{
		{Pkg: "irjson", Dir: "ir/irjson", Encoder: "Marshal"},
	}
	got := SerializerRoundtripPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "roundtrip-for-serializers" {
		t.Fatalf("got %#v, want one roundtrip-for-serializers unit", got)
	}
	if got[0].Vars.Symbol != "ir.irjson.Marshal" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestDefaultComparisonPromptUnits(t *testing.T) {
	checks := []DefaultComparison{
		{Pkg: "a", Expr: "s", Literal: "\"\"", Count: 2, Paths: []string{"foo/a/a.go", "foo/a/b.go"}},
	}
	got := DefaultComparisonPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "single-normalizer" {
		t.Fatalf("got %#v, want one single-normalizer unit", got)
	}
	if got[0].Vars.Symbol != "foo.a" || got[0].Vars.Count != 2 || got[0].Vars.Paths != "foo/a/a.go, foo/a/b.go" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestNonASCIILiteralPromptUnits(t *testing.T) {
	checks := []NonASCIILiteral{
		{Pkg: "p", Path: "foo/p/p.go", Enclosing: "f", Literal: "a ∧ b", Chars: "∧"},
	}
	got := NonASCIILiteralPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "canonical-lexical-form" {
		t.Fatalf("got %#v, want one canonical-lexical-form unit", got)
	}
	if got[0].Vars.Symbol != "foo.p.f" || got[0].Vars.Chars != "∧" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestPrinterDupPromptUnits(t *testing.T) {
	checks := []PrinterDup{
		{Pkg: "a", Fragment: "CREATE TABLE", Count: 2, Paths: []string{"foo/a/a.go", "foo/a/b.go"}},
	}
	got := PrinterDupPromptUnits(checks)
	if len(got) != 1 || got[0].Rule != "one-printer-per-production" {
		t.Fatalf("got %#v, want one one-printer-per-production unit", got)
	}
	if got[0].Vars.Symbol != "foo.a" || got[0].Vars.Fragment != "CREATE TABLE" {
		t.Errorf("vars = %#v", got[0].Vars)
	}
}

func TestWritePrompt(t *testing.T) {
	cases := map[string]struct {
		units       []PromptUnit
		wantContain []string
		wantAbsent  []string
	}{
		"r1 has a responsibility section, r2 does not": {
			units: []PromptUnit{
				{Rule: "visibility-placement", Vars: PromptVars{Symbol: "foo.bar.helper", PkgLabel: "foo.bar", Role: "bar does things", DeclKind: "func"}},
				{Rule: "nil-fallback", Vars: PromptVars{Symbol: "foo.baz.New", Expr: "now", NilKind: "func", Cmp: "==", Detail: "now = def"}},
			},
			wantContain: []string{
				"# foo.bar.helper", "## 指摘事項", "public なユーティリティ", "## foo.bar の責務", "bar does things",
				"# foo.baz.New", "nil フォールバック", "`now`",
			},
			wantAbsent: []string{"foo.baz.New の責務"},
		},
		"missing role shows the placeholder": {
			units:       []PromptUnit{{Rule: "visibility-placement", Vars: PromptVars{Symbol: "p.F", PkgLabel: "p", DeclKind: "func"}}},
			wantContain: []string{"-roles 未指定"},
		},
		"cmd-scoped symbol asks the placement question": {
			units:       []PromptUnit{{Rule: "visibility-placement", Vars: PromptVars{Symbol: "foo.cmd.MyFunc", PkgLabel: "foo.cmd", DeclKind: "func", Exported: true, InCmd: true}}},
			wantContain: []string{"cmd/ 配下には CLI 固有"},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WritePrompt(&buf, c.units); err != nil {
				t.Fatalf("WritePrompt() error = %v", err)
			}
			out := buf.String()
			for _, want := range c.wantContain {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
			for _, absent := range c.wantAbsent {
				if strings.Contains(out, absent) {
					t.Errorf("output should not contain %q:\n%s", absent, out)
				}
			}
		})
	}
}

func TestPromptUnitsPath(t *testing.T) {
	cases := map[string]struct {
		units []PromptUnit
		want  string
	}{
		"visibility-placement": {
			units: VisibilityPromptUnits([]Decl{{Pkg: "bar", Path: "foo/bar/x.go", Kind: "func", Name: "helper"}}),
			want:  "foo/bar/x.go",
		},
		"nil-fallback": {
			units: NilCheckPromptUnits([]NilCheck{{Pkg: "baz", Path: "foo/baz/z.go", Enclosing: "New"}}),
			want:  "foo/baz/z.go",
		},
		"name-encodes-contract": {
			units: ContractPromptUnits([]ContractMismatch{{Pkg: "p", Path: "foo/p/p.go", Symbol: "MustParse"}}),
			want:  "foo/p/p.go",
		},
		"no-fact-duplication": {
			units: FactDupPromptUnits([]FactDup{{Pkg: "p", Path: "foo/p/p.go", Enclosing: "Index"}}),
			want:  "foo/p/p.go",
		},
		"no-stringly-typed-domain": {
			units: StringlyPromptUnits([]StringlyDomain{{Pkg: "p", Path: "foo/p/p.go", Enclosing: "f"}}),
			want:  "foo/p/p.go",
		},
		"semantic-sort-key": {
			units: SortComparatorPromptUnits([]SortComparator{{Pkg: "p", Path: "foo/p/p.go", Enclosing: "f"}}),
			want:  "foo/p/p.go",
		},
		"canonicalize-before-sink": {
			units: MapRangeSinkPromptUnits([]MapRangeSink{{Pkg: "p", Path: "foo/p/p.go", Enclosing: "f"}}),
			want:  "foo/p/p.go",
		},
		"must-helpers-shared": {
			units: MustHelperPromptUnits([]MustHelper{{Pkg: "p", Path: "foo/p/p_test.go", Name: "mustX"}}),
			want:  "foo/p/p_test.go",
		},
		"test-need-is-real-need": {
			units: PrivateHelperPromptUnits([]PrivateHelper{{Pkg: "p", Path: "foo/p/p_test.go", Name: "helper"}}),
			want:  "foo/p/p_test.go",
		},
		"exact-assert-diff-for-message": {
			units: DiffAssertPromptUnits([]DiffAssert{{Pkg: "p", Path: "foo/p/p_test.go", TestFunc: "TestX"}}),
			want:  "foo/p/p_test.go",
		},
		"roundtrip-for-serializers": {
			units: SerializerRoundtripPromptUnits([]SerializerRoundtrip{{Pkg: "irjson", Dir: "ir/irjson", Encoder: "Marshal"}}),
			want:  "ir/irjson",
		},
		"single-normalizer": {
			units: DefaultComparisonPromptUnits([]DefaultComparison{{Pkg: "a", Paths: []string{"foo/a/a.go", "foo/a/b.go"}}}),
			want:  "foo/a/a.go,foo/a/b.go",
		},
		"canonical-lexical-form": {
			units: NonASCIILiteralPromptUnits([]NonASCIILiteral{{Pkg: "p", Path: "foo/p/p.go", Enclosing: "f"}}),
			want:  "foo/p/p.go",
		},
		"one-printer-per-production": {
			units: PrinterDupPromptUnits([]PrinterDup{{Pkg: "a", Paths: []string{"foo/a/a.go", "foo/a/b.go"}}}),
			want:  "foo/a/a.go,foo/a/b.go",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if len(c.units) != 1 {
				t.Fatalf("got %d units, want 1", len(c.units))
			}
			if c.units[0].Path != c.want {
				t.Errorf("Path = %q, want %q", c.units[0].Path, c.want)
			}
		})
	}
}
