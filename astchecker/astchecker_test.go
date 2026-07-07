package astchecker

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

const src = `package p

type Sub interface{ Do() }
type Handler func()
type C struct {
	sub Sub
	n   int
}

func F(now func() int, logger *L, err error) {
	if now == nil {
		now = def
	}
}
`

func parseFile(t *testing.T) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "s.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return fset, file
}

func funcF(file *ast.File) *ast.FuncDecl {
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "F" {
			return fd
		}
	}
	return nil
}

func firstIf(fd *ast.FuncDecl) *ast.IfStmt {
	var found *ast.IfStmt
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		if s, ok := n.(*ast.IfStmt); ok {
			found = s
		}
		return true
	})
	return found
}

func funcNamed(file *ast.File, name string) *ast.FuncDecl {
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == name {
			return fd
		}
	}
	return nil
}

func TestResultTypesAndParamTypeList(t *testing.T) {
	const sigSrc = `package p

import "io"

func f(w io.Writer, x int) (int, error) { return 0, nil }
func g() {}
func h() string { return "" }
func multi(a, b int) {}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "s.go", sigSrc, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	cases := map[string]struct {
		fn         string
		wantResult []string
		wantParams []string
	}{
		"named+error results, mixed params": {fn: "f", wantResult: []string{"int", "error"}, wantParams: []string{"io.Writer", "int"}},
		"no results or params":              {fn: "g", wantResult: nil, wantParams: nil},
		"single result":                     {fn: "h", wantResult: []string{"string"}, wantParams: nil},
		"grouped params expand per name":    {fn: "multi", wantResult: nil, wantParams: []string{"int", "int"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ft := funcNamed(file, c.fn).Type
			if got := ResultTypes(ft); !equalStrings(got, c.wantResult) {
				t.Errorf("ResultTypes(%s) = %v, want %v", c.fn, got, c.wantResult)
			}
			if got := ParamTypeList(ft); !equalStrings(got, c.wantParams) {
				t.Errorf("ParamTypeList(%s) = %v, want %v", c.fn, got, c.wantParams)
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestStringLiteralCases(t *testing.T) {
	const swSrc = `package p

func f(x string) {
	switch x {
	case "a", "b":
	case named:
	case "c":
	default:
	}
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "s.go", swSrc, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var sw *ast.SwitchStmt
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.SwitchStmt); ok {
			sw = s
		}
		return true
	})
	got := StringLiteralCases(sw)
	want := []string{"a", "b", "c"}
	if !equalStrings(got, want) {
		t.Errorf("StringLiteralCases() = %v, want %v", got, want)
	}
}

func TestLocalVarTypes(t *testing.T) {
	const lvSrc = `package p

func f() {
	var m Mode = compute()
	n := make(map[string]int)
	o := map[string]int{}
	p := 3
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "s.go", lvSrc, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	got := LocalVarTypes(funcNamed(file, "f"))

	want := map[string]string{"m": "Mode", "n": "map[string]int", "o": "map[string]int"}
	for name, wantType := range want {
		te, ok := got[name]
		if !ok {
			t.Errorf("LocalVarTypes() missing %q", name)
			continue
		}
		if types.ExprString(te) != wantType {
			t.Errorf("LocalVarTypes()[%q] = %q, want %q", name, types.ExprString(te), wantType)
		}
	}
	if _, ok := got["p"]; ok {
		t.Errorf("LocalVarTypes() should not include untyped literal p")
	}
}

func TestNamedMapTypesAndIsMapType(t *testing.T) {
	const mapSrc = `package p

type Registry map[string]int
type Handler func()

func f(m map[string]int, r Registry, xs []int) {}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "s.go", mapSrc, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	namedMaps := NamedMapTypes(file)
	if !namedMaps["Registry"] {
		t.Errorf("NamedMapTypes() missing Registry")
	}
	if namedMaps["Handler"] {
		t.Errorf("NamedMapTypes() should not include func type Handler")
	}

	params := ParamTypes(funcNamed(file, "f").Type)
	cases := map[string]struct {
		expr ast.Expr
		want bool
	}{
		"literal map param":  {expr: params["m"], want: true},
		"named map param":    {expr: params["r"], want: true},
		"slice param is not": {expr: params["xs"], want: false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := IsMapType(c.expr, namedMaps); got != c.want {
				t.Errorf("IsMapType() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestLocalTypeOf(t *testing.T) {
	const src = `package p

type C struct{ m map[string]int }

func (c C) f(p int) {
	var l string
	_ = l
	_ = p
	_ = c.m
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "s.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	fd := funcNamed(file, "f")
	params := ParamTypes(fd.Type)
	locals := LocalVarTypes(fd)
	fields := StructFieldTypes(file)["C"]

	ident := func(name string) ast.Expr { return &ast.Ident{Name: name} }
	sel := func(x, f string) ast.Expr {
		return &ast.SelectorExpr{X: &ast.Ident{Name: x}, Sel: &ast.Ident{Name: f}}
	}
	cases := map[string]struct {
		expr     ast.Expr
		wantType string
		wantOK   bool
	}{
		"param resolves":          {expr: ident("p"), wantType: "int", wantOK: true},
		"local resolves":          {expr: ident("l"), wantType: "string", wantOK: true},
		"receiver field resolves": {expr: sel("c", "m"), wantType: "map[string]int", wantOK: true},
		"unknown ident":           {expr: ident("zzz"), wantOK: false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			te, ok := LocalTypeOf(c.expr, params, locals, fields, "c")
			if ok != c.wantOK {
				t.Fatalf("LocalTypeOf() ok = %v, want %v", ok, c.wantOK)
			}
			if ok && types.ExprString(te) != c.wantType {
				t.Errorf("LocalTypeOf() type = %q, want %q", types.ExprString(te), c.wantType)
			}
		})
	}
}

func TestNamedTypeKinds(t *testing.T) {
	_, file := parseFile(t)
	got := NamedTypeKinds(file)
	for name, want := range map[string]string{"Sub": "interface", "Handler": "func"} {
		if got[name] != want {
			t.Errorf("NamedTypeKinds()[%q] = %q, want %q", name, got[name], want)
		}
	}
	if _, ok := got["C"]; ok {
		t.Errorf("struct C should not be an injectable named kind")
	}
}

func TestInjectableKindOnParamsAndFields(t *testing.T) {
	_, file := parseFile(t)
	named := NamedTypeKinds(file)
	params := ParamTypes(funcF(file).Type)
	fields := StructFieldTypes(file)["C"]

	cases := map[string]struct {
		expr ast.Expr
		want string
	}{
		"func param":      {expr: params["now"], want: "func"},
		"pointer param":   {expr: params["logger"], want: "pointer"},
		"error excluded":  {expr: params["err"], want: ""},
		"interface field": {expr: fields["sub"], want: "interface"},
		"int field":       {expr: fields["n"], want: ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := InjectableKind(c.expr, named); got != c.want {
				t.Errorf("InjectableKind() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRender(t *testing.T) {
	fset := token.NewFileSet()
	expr, err := parser.ParseExprFrom(fset, "s.go", "a.B(c, d)", 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := Render(fset, expr); got != "a.B(c, d)" {
		t.Errorf("Render() = %q, want %q", got, "a.B(c, d)")
	}
}

func TestNilComparisonAndStmtSummary(t *testing.T) {
	fset, file := parseFile(t)
	ifStmt := firstIf(funcF(file))

	operand, cmp, ok := NilComparison(ifStmt.Cond)
	if !ok || cmp != "==" {
		t.Fatalf("NilComparison() = (_, %q, %v), want (now, ==, true)", cmp, ok)
	}
	if id, isIdent := operand.(*ast.Ident); !isIdent || id.Name != "now" {
		t.Errorf("operand = %#v, want ident now", operand)
	}
	if got := StmtSummary(fset, ifStmt.Body); got != "now = def" {
		t.Errorf("StmtSummary() = %q, want %q", got, "now = def")
	}
}

func TestNilComparisonRejectsNonNil(t *testing.T) {
	fset := token.NewFileSet()
	expr, err := parser.ParseExprFrom(fset, "s.go", "a == b", 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, _, ok := NilComparison(expr); ok {
		t.Errorf("NilComparison(a == b) ok = true, want false")
	}
}

func TestIsTestFunc(t *testing.T) {
	cases := map[string]struct {
		src  string
		want bool
	}{
		"TestXxx with a *testing.T parameter is a test": {
			src:  "package p\n\nimport \"testing\"\n\nfunc TestFoo(t *testing.T) {}\n",
			want: true,
		},
		"the bare name Test is a test": {
			src:  "package p\n\nimport \"testing\"\n\nfunc Test(t *testing.T) {}\n",
			want: true,
		},
		"a lowercase rune after Test is not a test name": {
			src:  "package p\n\nimport \"testing\"\n\nfunc Testify(t *testing.T) {}\n",
			want: false,
		},
		"a wrong signature is not a test": {
			src:  "package p\n\nfunc TestData(s string) string { return s }\n",
			want: false,
		},
		"a result disqualifies the signature": {
			src:  "package p\n\nimport \"testing\"\n\nfunc TestFoo(t *testing.T) error { return nil }\n",
			want: false,
		},
		"a method is not a test": {
			src:  "package p\n\nimport \"testing\"\n\nfunc (s S) TestFoo(t *testing.T) {}\n",
			want: false,
		},
		"a name not starting with Test is not a test": {
			src:  "package p\n\nimport \"testing\"\n\nfunc BenchFoo(t *testing.T) {}\n",
			want: false,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "p.go", c.src, 0)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			var fn *ast.FuncDecl
			for _, d := range file.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok {
					fn = fd
					break
				}
			}
			if got := IsTestFunc(fn); got != c.want {
				t.Errorf("IsTestFunc() = %v, want %v", got, c.want)
			}
		})
	}
}
