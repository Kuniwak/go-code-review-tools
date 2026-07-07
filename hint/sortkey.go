package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"

	"github.com/coincheckjp/go-cli-review-tools/astchecker"
)

// SortComparator is one semantic-sort-key meaning unit: a call to a standard
// sort function with an inline closure comparator. The criteria semantic-sort-key
// wants the canonical order defined by a domain-meaningful key and the comparator
// shared as a named function rather than duplicated inline; whether the key is
// actually meaningful is left to the reviewer, so this only surfaces the site.
type SortComparator struct {
	Pkg        string
	Path       string
	Enclosing  string // enclosing func key
	Call       string // the sort function, e.g. "sort.Slice"
	Comparator string // one-line summary of the closure body
}

// sortFuncs are the standard sort entry points whose last argument is a
// comparator closure.
var sortFuncs = map[string]bool{
	"sort.Slice":            true,
	"sort.SliceStable":      true,
	"slices.SortFunc":       true,
	"slices.SortStableFunc": true,
}

// SortComparatorChecks parses the Go file src (named path) and returns the calls
// to a standard sort function whose comparator is an inline closure, in source
// order. Scoping to what changed is the caller's job (see SortComparatorHints).
func SortComparatorChecks(path, src string) ([]SortComparator, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.SortComparatorChecks: %w", err)
	}

	base := SortComparator{Pkg: file.Name.Name, Path: path}
	var out []SortComparator
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		enclosing := SymbolKey(ReceiverType(fd.Recv), fd.Name.Name)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 || !sortFuncs[types.ExprString(call.Fun)] {
				return true
			}
			fl, ok := call.Args[len(call.Args)-1].(*ast.FuncLit)
			if !ok {
				return true
			}
			s := base
			s.Enclosing = enclosing
			s.Call = types.ExprString(call.Fun)
			s.Comparator = astchecker.StmtSummary(fset, fl.Body)
			out = append(out, s)
			return true
		})
	}
	return out, nil
}

// SortComparatorHints extracts inline sort comparators across a change, keeping
// only those whose enclosing symbol is in the changed set, in path order.
func SortComparatorHints(files map[string]string, changed map[string]map[string]bool) ([]SortComparator, error) {
	var out []SortComparator
	for _, p := range ChangedGoFiles(files, changed) {
		checks, err := SortComparatorChecks(p, files[p])
		if err != nil {
			return nil, err
		}
		for _, c := range checks {
			if changed[p][c.Enclosing] {
				out = append(out, c)
			}
		}
	}
	return out, nil
}
