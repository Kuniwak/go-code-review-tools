package astutil

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"testing"
)

func printAfterClear(t *testing.T, src string) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "s.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var fn ast.Node
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			fn = fd
			break
		}
	}
	ClearPositions(fn)
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, token.NewFileSet(), fn); err != nil {
		t.Fatalf("print: %v", err)
	}
	return buf.String()
}

func TestClearPositions(t *testing.T) {
	oneLine := printAfterClear(t, "package p\n\nfunc F() { return }\n")
	multiLine := printAfterClear(t, "package p\nfunc F(){\nreturn\n}\n")
	if oneLine != multiLine {
		t.Errorf("reformatting should be erased:\n%q\n!=\n%q", oneLine, multiLine)
	}

	changed := printAfterClear(t, "package p\n\nfunc F() int { return 2 }\n")
	if oneLine == changed {
		t.Errorf("a content change should survive canonicalization")
	}
}

func TestPathHasSegment(t *testing.T) {
	cases := map[string]struct {
		path, seg string
		want      bool
	}{
		"segment present":            {path: "tools/x/cmd/y.go", seg: "cmd", want: true},
		"root segment":               {path: "cmd/main.go", seg: "cmd", want: true},
		"absent":                     {path: "tools/x/y.go", seg: "cmd", want: false},
		"substring is not a segment": {path: "cmdlib/y.go", seg: "cmd", want: false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := PathHasSegment(c.path, c.seg); got != c.want {
				t.Errorf("PathHasSegment(%q,%q) = %v, want %v", c.path, c.seg, got, c.want)
			}
		})
	}
}
