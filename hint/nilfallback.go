package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"

	"github.com/coincheckjp/go-cli-review-tools/astchecker"
)

// NilCheck is one R2 meaning unit: a nil test on an injected collaborator (a
// function parameter or a receiver field of a nilable type). Such a test is
// almost always an implicit fallback — the expected behaviour is decided far
// from the call site, which hurts local readability (principles P1/P3). The
// remedy is to require the collaborator explicitly (or inject a null object so
// the branch disappears).
//
// Nil tests on the builtin error, and on locals such as the err from
// "x, err := f()", are deliberately not reported: they are control flow, not
// dependency injection.
type NilCheck struct {
	Pkg       string
	Path      string
	Enclosing string // enclosing func name, or "Recv.Method" for a method
	Expr      string // the nil-checked expression, e.g. "now" or "c.sub"
	Kind      string // "interface" | "func" | "pointer"
	Origin    string // "param" | "field"
	Cmp       string // "==" | "!="
	Detail    string // one-line summary of the branch body, "" when empty
}

// NilChecks parses the Go file src (named path) and returns the nil tests on
// injected collaborators, in source order. Scoping to what changed is the
// caller's job (see NilCheckHints). It resolves parameter types from each
// function signature and receiver field types from struct definitions in the
// same file (via astchecker); a collaborator whose type cannot be classified as
// nilable (or is error) is skipped.
func NilChecks(path, src string) ([]NilCheck, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("hint.NilChecks: %w", err)
	}

	named := astchecker.NamedTypeKinds(file)
	structs := astchecker.StructFieldTypes(file)
	base := NilCheck{Pkg: file.Name.Name, Path: path}

	var checks []NilCheck
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		enclosing := fd.Name.Name
		recvName, recvType := "", ""
		if fd.Recv != nil {
			recvType = ReceiverType(fd.Recv)
			enclosing = recvType + "." + fd.Name.Name
			if len(fd.Recv.List[0].Names) > 0 {
				recvName = fd.Recv.List[0].Names[0].Name
			}
		}
		params := astchecker.ParamTypes(fd.Type)

		ast.Inspect(fd.Body, func(n ast.Node) bool {
			ifStmt, ok := n.(*ast.IfStmt)
			if !ok {
				return true
			}
			operand, cmp, ok := astchecker.NilComparison(ifStmt.Cond)
			if !ok {
				return true
			}
			expr, kind, origin := classifyOperand(operand, params, recvName, recvType, structs, named)
			if kind == "" {
				return true
			}
			c := base
			c.Enclosing = enclosing
			c.Expr = expr
			c.Kind = kind
			c.Origin = origin
			c.Cmp = cmp
			c.Detail = astchecker.StmtSummary(fset, ifStmt.Body)
			checks = append(checks, c)
			return true
		})
	}
	return checks, nil
}

// classifyOperand identifies whether operand is an injected collaborator and, if
// so, returns its rendered expression, nilable kind, and origin ("param" or
// "field"). It returns kind "" when operand is not a classifiable collaborator.
func classifyOperand(operand ast.Expr, params map[string]ast.Expr, recvName, recvType string, structs map[string]map[string]ast.Expr, named map[string]string) (expr, kind, origin string) {
	switch x := operand.(type) {
	case *ast.Ident:
		if t, ok := params[x.Name]; ok {
			return x.Name, astchecker.InjectableKind(t, named), "param"
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == recvName {
			if fields := structs[recvType]; fields != nil {
				if t, ok := fields[x.Sel.Name]; ok {
					return types.ExprString(x), astchecker.InjectableKind(t, named), "field"
				}
			}
		}
	}
	return "", "", ""
}
