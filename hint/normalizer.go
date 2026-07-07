package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"sort"
)

// DefaultComparison is one single-normalizer meaning unit: the same
// default-value test (an expression compared to "" or 0) written in two or more
// places within a package's changed files. The criteria single-normalizer wants
// each "is this the default?" decision behind one function (IsDefault/IsZero),
// so the places cannot drift into checking different defaults.
//
// The view is limited to the change's files: gitsrc collects only changed files,
// so a duplicate that also lives in an unchanged file of the package is not seen
// (a false negative this rule accepts). Whole-tree mode (gitsrc.CollectTree via
// gcrhhint -commit) widens the change to every file, so that false negative does
// not apply there.
type DefaultComparison struct {
	Pkg     string
	Expr    string   // the normalized expression, e.g. "x.Name"
	Literal string   // the default literal it is compared against, `""` or `0`
	Count   int      // occurrences across the package's changed files
	Paths   []string // sorted unique paths where it occurs
}

// DefaultComparisonSite is one occurrence of a comparison against a default
// literal (== or !=), used to aggregate DefaultComparison across files.
type DefaultComparisonSite struct {
	Pkg     string
	Path    string
	Expr    string // normalized via types.ExprString so identical forms group
	Literal string
}

// DefaultComparisonSites parses the Go file src (named path) and returns each
// comparison of an expression against a default literal ("" or 0), == or !=, in
// source order. nil comparisons are excluded — those are nil-fallback's domain.
func DefaultComparisonSites(path, src string) ([]DefaultComparisonSite, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.DefaultComparisonSites: %w", err)
	}

	var out []DefaultComparisonSite
	ast.Inspect(file, func(n ast.Node) bool {
		be, ok := n.(*ast.BinaryExpr)
		if !ok || (be.Op != token.EQL && be.Op != token.NEQ) {
			return true
		}
		lit, expr := defaultLitAndExpr(be)
		if lit == "" {
			return true
		}
		out = append(out, DefaultComparisonSite{
			Pkg:     file.Name.Name,
			Path:    path,
			Expr:    types.ExprString(expr),
			Literal: lit,
		})
		return true
	})
	return out, nil
}

// DefaultComparisonHints aggregates default-value comparisons across a change,
// grouping by (package dir, expression, literal) and keeping only groups that
// occur two or more times, in first-seen order.
func DefaultComparisonHints(files map[string]string, changed map[string]map[string]bool) ([]DefaultComparison, error) {
	type key struct{ dir, expr, lit string }
	groups := map[key]*DefaultComparison{}
	var order []key
	for _, p := range ChangedGoFiles(files, changed) {
		sites, err := DefaultComparisonSites(p, files[p])
		if err != nil {
			return nil, err
		}
		dir := path.Dir(p)
		for _, s := range sites {
			k := key{dir, s.Expr, s.Literal}
			g, ok := groups[k]
			if !ok {
				g = &DefaultComparison{Pkg: s.Pkg, Expr: s.Expr, Literal: s.Literal}
				groups[k] = g
				order = append(order, k)
			}
			g.Count++
			g.Paths = appendUnique(g.Paths, s.Path)
		}
	}

	var out []DefaultComparison
	for _, k := range order {
		g := groups[k]
		if g.Count >= 2 {
			sort.Strings(g.Paths)
			out = append(out, *g)
		}
	}
	return out, nil
}

// defaultLitAndExpr returns the default literal and the compared expression of a
// binary comparison, or ("", nil) when neither side is a bare default literal or
// both are.
func defaultLitAndExpr(be *ast.BinaryExpr) (literal string, expr ast.Expr) {
	if l := defaultLiteral(be.X); l != "" && defaultLiteral(be.Y) == "" {
		return l, be.Y
	}
	if l := defaultLiteral(be.Y); l != "" && defaultLiteral(be.X) == "" {
		return l, be.X
	}
	return "", nil
}

// defaultLiteral returns the rendered default literal for the empty string or 0,
// "" for anything else.
func defaultLiteral(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok {
		return ""
	}
	if lit.Kind == token.STRING && lit.Value == `""` {
		return `""`
	}
	if lit.Kind == token.INT && lit.Value == "0" {
		return "0"
	}
	return ""
}

// appendUnique appends s to paths if not already present.
func appendUnique(paths []string, s string) []string {
	for _, p := range paths {
		if p == s {
			return paths
		}
	}
	return append(paths, s)
}
