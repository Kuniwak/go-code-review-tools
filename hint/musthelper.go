package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
)

// MustHelper is one must-helpers-shared meaning unit: an unexported mustXxx
// top-level helper in a test file. The criteria must-helpers-shared observes
// that such plumbing (parse-and-build shortcuts that panic on error) is usually
// reimplemented in every test package, and wants it promoted to a shared Must*
// on the production API instead (as csdf.MustParse was).
type MustHelper struct {
	Pkg  string
	Path string
	Name string
}

// IsMustHelperName reports whether a test-helper name is must-helpers-shared's
// meaning unit (a mustXxx at a camelCase boundary). It is the single boundary
// between must-helpers-shared and test-need-is-real-need: both detectors
// consult it, so the two rules always partition the unexported test helpers
// instead of double-reporting or dropping one when the predicate changes.
func IsMustHelperName(name string) bool {
	return HasCamelPrefix(name, "must")
}

// MustHelperChecks parses the Go file src (named path) and returns its
// unexported top-level mustXxx helpers, in source order. It is meant for test
// files; scoping to changed test files is the caller's job (see MustHelperHints).
func MustHelperChecks(path, src string) ([]MustHelper, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.MustHelperChecks: %w", err)
	}

	var out []MustHelper
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv != nil {
			continue
		}
		if IsMustHelperName(fd.Name.Name) {
			out = append(out, MustHelper{Pkg: file.Name.Name, Path: path, Name: fd.Name.Name})
		}
	}
	return out, nil
}

// MustHelperHints extracts mustXxx test helpers across a change, scanning only
// the changed test files and keeping only helpers whose symbol changed, in path
// order.
func MustHelperHints(files map[string]string, changed map[string]map[string]bool) ([]MustHelper, error) {
	return ChangedTestFileHints(files, changed, MustHelperChecks, func(c MustHelper) string { return c.Name })
}
