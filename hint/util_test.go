package hint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// firstFuncRecv parses src and returns the receiver list of its first function
// declaration, for exercising ReceiverType.
func firstFuncRecv(t *testing.T, src string) *ast.FieldList {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			return fd.Recv
		}
	}
	t.Fatal("no function declaration in src")
	return nil
}

func TestReceiverType(t *testing.T) {
	cases := map[string]struct {
		src  string
		want string
	}{
		"pointer receiver is unwrapped": {src: "package p\nfunc (c *Counter) Add() {}\n", want: "Counter"},
		"value receiver":                {src: "package p\nfunc (d Date) Less() {}\n", want: "Date"},
		"no receiver yields empty":      {src: "package p\nfunc Free() {}\n", want: ""},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := ReceiverType(firstFuncRecv(t, c.src)); got != c.want {
				t.Errorf("ReceiverType() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestIsProductionGo(t *testing.T) {
	cases := map[string]struct {
		path string
		want bool
	}{
		"go source is production":       {path: "pkg/util.go", want: true},
		"test file is not production":   {path: "pkg/util_test.go", want: false},
		"non-go file is not production": {path: "README.md", want: false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := IsProductionGo(c.path); got != c.want {
				t.Errorf("IsProductionGo(%q) = %v, want %v", c.path, got, c.want)
			}
		})
	}
}
