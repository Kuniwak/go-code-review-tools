package hint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func firstCall(t *testing.T, src string) *ast.CallExpr {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "s.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var call *ast.CallExpr
	ast.Inspect(file, func(n ast.Node) bool {
		if call != nil {
			return false
		}
		if c, ok := n.(*ast.CallExpr); ok {
			call = c
		}
		return true
	})
	return call
}

func TestPrintingCallStrings(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []string
	}{
		"fmt.Fprintf format and literal args": {
			src:  "package p\nfunc f() { fmt.Fprintf(w, \"a %s\", \"b\") }\n",
			want: []string{"a %s", "b"},
		},
		"WriteString method literal": {
			src:  "package p\nfunc f() { buf.WriteString(\"hi\") }\n",
			want: []string{"hi"},
		},
		"a non-printing call yields nothing": {
			src:  "package p\nfunc f() { compute(\"x\") }\n",
			want: nil,
		},
		"fmt.Errorf is not a printing call": {
			src:  "package p\nfunc f() error { return fmt.Errorf(\"pkg.F: %w\", err) }\n",
			want: nil,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := PrintingCallStrings(firstCall(t, c.src))
			if len(got) != len(c.want) {
				t.Fatalf("PrintingCallStrings() = %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("PrintingCallStrings()[%d] = %q, want %q", i, got[i], c.want[i])
				}
			}
		})
	}
}
