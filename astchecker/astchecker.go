// Package astchecker holds go/ast inspection helpers for detecting
// nil-fallback-style patterns without full type resolution: parameter and
// receiver-field types, nil comparisons, and the injectable-collaborator kind
// of a type expression.
package astchecker

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
	"go/types"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// InjectableKind maps a type expression to the kind of injectable collaborator
// it denotes — "interface", "func", or "pointer" — or "" for anything else.
// map/chan/slice are excluded because a nil test on them is almost always about
// optional data or state, not dependency injection; the builtin error is
// excluded so the pervasive "if err != nil" idiom is never reported. named maps
// file-local named types to their kind (see NamedTypeKinds) and may be nil.
func InjectableKind(expr ast.Expr, named map[string]string) string {
	switch t := expr.(type) {
	case *ast.InterfaceType:
		return "interface"
	case *ast.FuncType:
		return "func"
	case *ast.StarExpr:
		return "pointer"
	case *ast.Ident:
		if t.Name == "error" {
			return ""
		}
		return named[t.Name]
	}
	return ""
}

// NamedTypeKinds returns file-local named types mapped to their injectable kind
// (interface or func), so a collaborator declared with a named interface or
// func type is still classified without full type resolution.
func NamedTypeKinds(file *ast.File) map[string]string {
	kinds := make(map[string]string)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts := spec.(*ast.TypeSpec)
			if k := InjectableKind(ts.Type, nil); k != "" {
				kinds[ts.Name.Name] = k
			}
		}
	}
	return kinds
}

// NamedMapTypes returns the set of file-local named types whose underlying type
// is a map (type Registry map[K]V), so a range over a value of such a type can
// be classified as a map without full type resolution.
func NamedMapTypes(file *ast.File) map[string]bool {
	maps := make(map[string]bool)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts := spec.(*ast.TypeSpec)
			if _, ok := ts.Type.(*ast.MapType); ok {
				maps[ts.Name.Name] = true
			}
		}
	}
	return maps
}

// IsMapType reports whether a type expression denotes a map: a literal map[K]V,
// or a file-local named map type (see NamedMapTypes). namedMaps may be nil.
func IsMapType(expr ast.Expr, namedMaps map[string]bool) bool {
	switch t := expr.(type) {
	case *ast.MapType:
		return true
	case *ast.Ident:
		return namedMaps[t.Name]
	}
	return false
}

// LocalTypeOf resolves the declared type expression of a simple value expression
// — an identifier (looked up in params then locals) or a receiver-field selector
// (recvVar.field, looked up in fields) — without full type resolution. recvVar
// is the receiver variable name, "" for a plain function. It returns ok false
// for anything it cannot resolve. Any of the maps may be nil.
func LocalTypeOf(expr ast.Expr, params, locals, fields map[string]ast.Expr, recvVar string) (ast.Expr, bool) {
	switch t := expr.(type) {
	case *ast.Ident:
		if te, ok := params[t.Name]; ok {
			return te, true
		}
		if te, ok := locals[t.Name]; ok {
			return te, true
		}
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok && id.Name == recvVar && fields != nil {
			if te, ok := fields[t.Sel.Name]; ok {
				return te, true
			}
		}
	}
	return nil, false
}

// StructFieldTypes maps each file-local struct type name to its field types, so
// a nil test on a receiver field can be classified.
func StructFieldTypes(file *ast.File) map[string]map[string]ast.Expr {
	byType := make(map[string]map[string]ast.Expr)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts := spec.(*ast.TypeSpec)
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				continue
			}
			fields := make(map[string]ast.Expr)
			for _, f := range st.Fields.List {
				for _, name := range f.Names {
					fields[name.Name] = f.Type
				}
			}
			byType[ts.Name.Name] = fields
		}
	}
	return byType
}

// ResultTypes returns the rendered result types of a signature in order, one
// entry per result (a grouped result like "(a, b int)" expands to one entry per
// name). It is nil for a signature with no results. It lets a name-contract rule
// ask "does this *String function actually return a string?" without full type
// resolution.
func ResultTypes(ft *ast.FuncType) []string {
	return fieldTypeList(ft.Results)
}

// ParamTypeList returns the rendered parameter types of a signature in order,
// one entry per parameter (a grouped parameter like "(a, b int)" expands to one
// entry per name). It is nil for a signature with no parameters. Unlike
// ParamTypes it preserves order and repetition, so a caller can inspect "the
// first parameter".
func ParamTypeList(ft *ast.FuncType) []string {
	return fieldTypeList(ft.Params)
}

// fieldTypeList renders a field list (results or params) as one type string per
// declared name, in order. An unnamed field contributes a single entry.
func fieldTypeList(fields *ast.FieldList) []string {
	if fields == nil {
		return nil
	}
	var out []string
	for _, f := range fields.List {
		t := types.ExprString(f.Type)
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		for i := 0; i < n; i++ {
			out = append(out, t)
		}
	}
	return out
}

// StringLiteralCases returns the string-literal case values of a tag switch, in
// source order, unquoted. A case expression that is not a string literal (a
// named constant, say) contributes nothing, so the count reflects only the raw
// string literals a stringly-typed switch branches on.
func StringLiteralCases(sw *ast.SwitchStmt) []string {
	var values []string
	for _, stmt := range sw.Body.List {
		cc, ok := stmt.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, expr := range cc.List {
			lit, ok := expr.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			if v, err := strconv.Unquote(lit.Value); err == nil {
				values = append(values, v)
			}
		}
	}
	return values
}

// LocalVarTypes maps each local variable declared in a function body to a type
// expression determinable without full type resolution: the explicit type of a
// var spec (var x T), or the composite/make type of an initializer
// (x := map[K]V{...}, x := make(map[K]V)). Names whose type cannot be determined
// this way are absent. It lets a rule ask "is this local a map?" or "is this
// local a named domain type?" cheaply.
func LocalVarTypes(fd *ast.FuncDecl) map[string]ast.Expr {
	types := make(map[string]ast.Expr)
	if fd.Body == nil {
		return types
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.DeclStmt:
			gd, ok := node.Decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				return true
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if vs.Type != nil {
						types[name.Name] = vs.Type
					} else if i < len(vs.Values) {
						if t, ok := typeFromValue(vs.Values[i]); ok {
							types[name.Name] = t
						}
					}
				}
			}
		case *ast.AssignStmt:
			if node.Tok != token.DEFINE || len(node.Lhs) != len(node.Rhs) {
				return true
			}
			for i, lhs := range node.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok {
					continue
				}
				if t, ok := typeFromValue(node.Rhs[i]); ok {
					types[id.Name] = t
				}
			}
		}
		return true
	})
	return types
}

// typeFromValue infers a variable's type expression from its initializer when it
// is a typed composite literal (map[K]V{...}, []T{...}) or a make call
// (make(map[K]V)). It returns ok false for anything else.
func typeFromValue(v ast.Expr) (ast.Expr, bool) {
	switch e := v.(type) {
	case *ast.CompositeLit:
		if e.Type != nil {
			return e.Type, true
		}
	case *ast.CallExpr:
		if id, ok := e.Fun.(*ast.Ident); ok && id.Name == "make" && len(e.Args) > 0 {
			return e.Args[0], true
		}
	}
	return nil, false
}

// ParamTypes maps each named parameter of a signature to its declared type.
func ParamTypes(ft *ast.FuncType) map[string]ast.Expr {
	params := make(map[string]ast.Expr)
	if ft.Params == nil {
		return params
	}
	for _, f := range ft.Params.List {
		for _, name := range f.Names {
			params[name.Name] = f.Type
		}
	}
	return params
}

// NilComparison reports whether cond is "X == nil" or "X != nil", returning the
// non-nil operand and the comparison operator.
func NilComparison(cond ast.Expr) (operand ast.Expr, cmp string, ok bool) {
	be, ok := cond.(*ast.BinaryExpr)
	if !ok {
		return nil, "", false
	}
	switch be.Op {
	case token.EQL:
		cmp = "=="
	case token.NEQ:
		cmp = "!="
	default:
		return nil, "", false
	}
	if IsNilIdent(be.Y) {
		return be.X, cmp, true
	}
	if IsNilIdent(be.X) {
		return be.Y, cmp, true
	}
	return nil, "", false
}

// IsNilIdent reports whether e is the identifier nil.
func IsNilIdent(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// Render prints an AST node using fset positions, returning "" on the
// writer-only error that a bytes.Buffer never produces. It is the one way the
// checkers turn a node back into source text.
func Render(fset *token.FileSet, n ast.Node) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, n); err != nil {
		return ""
	}
	return buf.String()
}

// StmtSummary renders the first statement of block on one line, "" when empty.
func StmtSummary(fset *token.FileSet, block *ast.BlockStmt) string {
	if block == nil || len(block.List) == 0 {
		return ""
	}
	s := Render(fset, block.List[0])
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimRight(s[:i], " \t") + " …"
	}
	return s
}

// IsTestFunc reports whether f is a function `go test` runs as a test: named
// "Test" or "TestXxx" where Xxx does not start with a lowercase letter, with
// exactly one parameter of type *testing.T and no receiver, results or type
// parameters. A tool that scopes `go test -run "^Name$"` to an enclosing
// function must use this test-ness, not a name prefix: a helper like Testify
// would match nothing and `go test` would report "no tests to run" — and pass.
func IsTestFunc(f *ast.FuncDecl) bool {
	if f.Recv != nil || f.Type.TypeParams != nil || f.Type.Results != nil {
		return false
	}
	rest, ok := strings.CutPrefix(f.Name.Name, "Test")
	if !ok {
		return false
	}
	if rest != "" {
		r, _ := utf8.DecodeRuneInString(rest)
		if unicode.IsLower(r) {
			return false
		}
	}
	params := ParamTypeList(f.Type)
	return len(params) == 1 && params[0] == "*testing.T"
}
