package hint

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRuleRecords(t *testing.T) {
	cases := map[string]struct {
		principles bool
		wantLen    int
		wantFirst  RuleRecord
		wantLast   RuleRecord
	}{
		"rules only": {
			principles: false,
			wantLen:    len(Rules),
			wantFirst:  RuleRecord{"visibility-placement", VisibilityIntent},
			wantLast:   RuleRecord{"one-printer-per-production", PrinterDupIntent},
		},
		"rules then meta principles": {
			principles: true,
			wantLen:    len(Rules) + len(MetaPrinciples),
			wantFirst:  RuleRecord{"visibility-placement", VisibilityIntent},
			wantLast:   RuleRecord{MetaPrinciples[len(MetaPrinciples)-1].ID, MetaPrinciples[len(MetaPrinciples)-1].Question},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := RuleRecords(c.principles)
			if len(got) != c.wantLen {
				t.Fatalf("got %d records, want %d", len(got), c.wantLen)
			}
			if !reflect.DeepEqual(c.wantFirst, got[0]) {
				t.Errorf("first record mismatch (-want +got):\n%s", cmp.Diff(c.wantFirst, got[0]))
			}
			if !reflect.DeepEqual(c.wantLast, got[len(got)-1]) {
				t.Errorf("last record mismatch (-want +got):\n%s", cmp.Diff(c.wantLast, got[len(got)-1]))
			}
		})
	}
}

func TestWriteRulesMarkdown(t *testing.T) {
	cases := map[string]struct {
		records []RuleRecord
		want    string
	}{
		"empty": {records: nil, want: ""},
		"two rules": {
			records: []RuleRecord{{"a", "desc a"}, {"b", "desc b"}},
			want:    "# a\ndesc a\n\n# b\ndesc b\n\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteRulesMarkdown(&buf, c.records); err != nil {
				t.Fatalf("WriteRulesMarkdown() error = %v", err)
			}
			if !reflect.DeepEqual(c.want, buf.String()) {
				t.Errorf("markdown mismatch (-want +got):\n%s", cmp.Diff(c.want, buf.String()))
			}
		})
	}
}

func TestRuleTSVRecords(t *testing.T) {
	cases := map[string]struct {
		records []RuleRecord
		want    [][]string
	}{
		"empty":     {records: nil, want: [][]string{}},
		"two rules": {records: []RuleRecord{{"a", "desc a"}, {"b", "desc b"}}, want: [][]string{{"a", "desc a"}, {"b", "desc b"}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if !reflect.DeepEqual(c.want, RuleTSVRecords(c.records)) {
				t.Errorf("records mismatch (-want +got):\n%s", cmp.Diff(c.want, RuleTSVRecords(c.records)))
			}
		})
	}
}
