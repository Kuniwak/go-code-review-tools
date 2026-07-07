package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"

	"github.com/coincheckjp/go-cli-review-tools/astchecker"
)

// DiffAssert is one exact-assert-diff-for-message meaning unit: a test whose
// if-guard decides pass/fail from a diff library's result (if diff :=
// cmp.Diff(...); diff != "", or cmp.Diff(...) != "" directly). The criteria
// exact-assert-diff-for-message wants exact equality to be the gate and the diff
// to be only the failure message, because a diff call can be given ignore
// options that let a regression slip through the assertion.
type DiffAssert struct {
	Pkg      string
	Path     string
	TestFunc string // enclosing test func key
	Cond     string // the rendered if-guard (init and condition)
}

// DiffAssertChecks parses the Go test file src (named path) and returns the
// if-guards that decide from a Diff call, in source order. A Diff call reached
// only from the branch body (the OK "if want != got { t.Error(cmp.Diff(...)) }"
// shape) is not reported. Scoping to changed test files is the caller's job (see
// DiffAssertHints).
func DiffAssertChecks(path, src string) ([]DiffAssert, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.DiffAssertChecks: %w", err)
	}

	base := DiffAssert{Pkg: file.Name.Name, Path: path}
	var out []DiffAssert
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		testFunc := SymbolKey(ReceiverType(fd.Recv), fd.Name.Name)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			ifStmt, ok := n.(*ast.IfStmt)
			if !ok || !guardHasDiff(ifStmt) {
				return true
			}
			c := base
			c.TestFunc = testFunc
			c.Cond = ifGuardString(fset, ifStmt)
			out = append(out, c)
			return true
		})
	}
	return out, nil
}

// DiffAssertHints extracts diff-decided test guards across a change, scanning
// only the changed test files and keeping only guards whose enclosing test func
// changed, in path order.
func DiffAssertHints(files map[string]string, changed map[string]map[string]bool) ([]DiffAssert, error) {
	return ChangedTestFileHints(files, changed, DiffAssertChecks, func(c DiffAssert) string { return c.TestFunc })
}

// guardHasDiff reports whether the if-guard (init or condition, not the body)
// contains a call to a method named Diff.
func guardHasDiff(ifStmt *ast.IfStmt) bool {
	found := false
	search := func(n ast.Node) {
		if n == nil || found {
			return
		}
		ast.Inspect(n, func(m ast.Node) bool {
			if found {
				return false
			}
			if call, ok := m.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Diff" {
					found = true
					return false
				}
			}
			return true
		})
	}
	search(ifStmt.Init)
	search(ifStmt.Cond)
	return found
}

// ifGuardString renders an if-guard: "init; cond" when an init is present, else
// just "cond".
func ifGuardString(fset *token.FileSet, ifStmt *ast.IfStmt) string {
	cond := astchecker.Render(fset, ifStmt.Cond)
	if ifStmt.Init == nil {
		return cond
	}
	return astchecker.Render(fset, ifStmt.Init) + "; " + cond
}
