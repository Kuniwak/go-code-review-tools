package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strings"
)

// minFragment is the shortest leading fragment worth reporting; below it a shared
// prefix is too generic to signal a duplicated production.
const minFragment = 4

// PrinterDup is one one-printer-per-production meaning unit: a target-language
// syntax fragment assembled from string literals in two or more places within a
// package's changed files. The criteria one-printer-per-production wants each
// production built in exactly one Write<Production> function, so a format change
// touches one site rather than many.
//
// Like single-normalizer, the view is limited to the change's files (and, in
// whole-tree mode via gcrhhint -commit, that change is the entire tree).
type PrinterDup struct {
	Pkg      string
	Fragment string   // the shared leading fragment, e.g. "CREATE TABLE"
	Count    int      // occurrences across the package's changed files
	Paths    []string // sorted unique paths where it occurs
}

// PrinterFragmentSite is one occurrence of a significant output fragment, used to
// aggregate PrinterDup across files.
type PrinterFragmentSite struct {
	Pkg      string
	Path     string
	Fragment string
}

// PrinterFragments parses the Go file src (named path) and returns the
// significant leading fragment of each string literal flowing into a printing
// call (see PrintingCallStrings), in source order. Literals whose leading
// non-verb run is shorter than minFragment contribute nothing.
func PrinterFragments(path, src string) ([]PrinterFragmentSite, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.PrinterFragments: %w", err)
	}

	var out []PrinterFragmentSite
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		for _, s := range PrintingCallStrings(call) {
			if frag := significantFragment(s); frag != "" {
				out = append(out, PrinterFragmentSite{Pkg: file.Name.Name, Path: path, Fragment: frag})
			}
		}
		return true
	})
	return out, nil
}

// PrinterDupHints aggregates output fragments across a change, grouping by
// (package dir, fragment) and keeping only fragments that occur two or more
// times, in first-seen order.
func PrinterDupHints(files map[string]string, changed map[string]map[string]bool) ([]PrinterDup, error) {
	type key struct{ dir, frag string }
	groups := map[key]*PrinterDup{}
	var order []key
	for _, p := range ChangedGoFiles(files, changed) {
		sites, err := PrinterFragments(p, files[p])
		if err != nil {
			return nil, err
		}
		dir := path.Dir(p)
		for _, s := range sites {
			k := key{dir, s.Fragment}
			g, ok := groups[k]
			if !ok {
				g = &PrinterDup{Pkg: s.Pkg, Fragment: s.Fragment}
				groups[k] = g
				order = append(order, k)
			}
			g.Count++
			g.Paths = appendUnique(g.Paths, s.Path)
		}
	}

	var out []PrinterDup
	for _, k := range order {
		g := groups[k]
		if g.Count >= 2 {
			sort.Strings(g.Paths)
			out = append(out, *g)
		}
	}
	return out, nil
}

// significantFragment returns the leading run of a format/output string before
// its first verb ('%'), trimmed, when it is at least minFragment long; "" other-
// wise. It captures the syntax skeleton ("CREATE TABLE ", "func ") a production
// printer would own, ignoring the variable parts.
func significantFragment(s string) string {
	frag := s
	if i := strings.IndexByte(s, '%'); i >= 0 {
		frag = s[:i]
	}
	frag = strings.TrimSpace(frag)
	if len(frag) < minFragment {
		return ""
	}
	return frag
}
