package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestNonASCIILiteralChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []NonASCIILiteral
	}{
		"math symbol in an output literal is flagged": {
			src: "package p\n\nfunc f(w W) {\n\tfmt.Fprintf(w, \"a ∧ b\")\n}\n",
			want: []NonASCIILiteral{
				{Pkg: "p", Path: "p.go", Enclosing: "f", Literal: "a ∧ b", Chars: "∧"},
			},
		},
		"smart quotes in an output literal are flagged": {
			src: "package p\n\nfunc f(buf B) {\n\tbuf.WriteString(\"“hi”\")\n}\n",
			want: []NonASCIILiteral{
				{Pkg: "p", Path: "p.go", Enclosing: "f", Literal: "“hi”", Chars: "“, ”"},
			},
		},
		"ascii-only output literal is ok": {
			src:  "package p\n\nfunc f(w W) {\n\tfmt.Fprintf(w, \"a && b\")\n}\n",
			want: nil,
		},
		"japanese natural-language text is ok": {
			src:  "package p\n\nfunc f(w W) {\n\tfmt.Fprintf(w, \"エラーが発生\")\n}\n",
			want: nil,
		},
		"a non-output literal is not scanned": {
			src:  "package p\n\nfunc f() {\n\tx := \"a ∧ b\"\n\t_ = x\n}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := NonASCIILiteralChecks("p.go", c.src)
			if err != nil {
				t.Fatalf("NonASCIILiteralChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("NonASCIILiteralChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
