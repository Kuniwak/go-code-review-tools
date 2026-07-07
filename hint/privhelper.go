package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
)

// PrivateHelper is one test-need-is-real-need meaning unit: an unexported
// top-level helper in a test file. The criteria test-need-is-real-need observes
// that an operation a test needed (a parse(path) wrapper around
// Parse(io.Reader), say) is one the package's consumers will need in their own
// tests too — and since _test.go files cannot be imported, keeping the helper
// private forces every consumer to re-plumb it. That holds even for thin
// error-to-t.Fatal adapters with no production logic: what duplicates is the
// plumbing itself. The fix is promoting it to a public utility on the
// production API (e.g. MustParseFile; a panicking Must* keeps testing out of
// production code).
type PrivateHelper struct {
	Pkg  string
	Path string
	Name string
}

// PrivateHelperChecks parses the Go file src (named path) and returns its
// unexported top-level helpers, in source order. It is meant for test files;
// scoping to changed test files is the caller's job (see PrivateHelperHints).
func PrivateHelperChecks(path, src string) ([]PrivateHelper, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.PrivateHelperChecks: %w", err)
	}

	var out []PrivateHelper
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv != nil {
			continue
		}
		name := fd.Name.Name
		if ast.IsExported(name) || name == "init" || name == "_" {
			continue
		}
		// mustXxx helpers are must-helpers-shared's meaning unit; reporting
		// them here too would double-hint the same helper under "-rule all".
		if IsMustHelperName(name) {
			continue
		}
		out = append(out, PrivateHelper{Pkg: file.Name.Name, Path: path, Name: name})
	}
	return out, nil
}

// PrivateHelperHints extracts unexported test-file helpers across a change,
// scanning only the changed test files and keeping only helpers whose symbol
// changed, in path order. Unexported production functions are
// visibility-placement's meaning unit, not this rule's.
func PrivateHelperHints(files map[string]string, changed map[string]map[string]bool) ([]PrivateHelper, error) {
	return ChangedTestFileHints(files, changed, PrivateHelperChecks, func(c PrivateHelper) string { return c.Name })
}
