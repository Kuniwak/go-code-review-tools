package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
)

// TestedNames returns the set of identifier names referenced anywhere in the
// given *_test.go sources. A declaration whose name is present already has a
// test, so its absence is the signal behind "make this a public utility and
// write a test for it". The match is by identifier name (package-scoped), which
// is enough to drive the review hint and avoids resolving types.
func TestedNames(testSrcs []string) (map[string]bool, error) {
	names := make(map[string]bool)
	fset := token.NewFileSet()
	for i, src := range testSrcs {
		file, err := parser.ParseFile(fset, fmt.Sprintf("test_%d.go", i), src, 0)
		if err != nil {
			return nil, fmt.Errorf("hint.TestedNames: %w", err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				names[id.Name] = true
			}
			return true
		})
	}
	return names, nil
}
