package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
)

// FactDup is one no-fact-duplication meaning unit: a map populated with an entry
// whose key is a field of the value itself (m[x.F] = x, or the literal form
// map[K]V{x.F: x}). The criteria no-fact-duplication warns that storing the same
// fact twice — here the key and value.F — lets the two drift out of sync; the key
// is always derivable from the value, so it need not be stored independently.
//
// Only this "key is the value's own field" shape (criteria pattern (a)) is
// detected. Derived fields (pattern (b)) and the same entity copied into several
// containers (pattern (c)) need value semantics beyond a single-file AST.
type FactDup struct {
	Pkg       string
	Path      string
	Enclosing string // enclosing symbol key: func/method, or the var/const name
	Map       string // the map being populated (expr for an assignment, type for a literal)
	Key       string // the key expression, e.g. "x.ID"
	Value     string // the value expression, e.g. "x"
}

// FactDupChecks parses the Go file src (named path) and returns the self-keyed
// map entries in it, in source order. Assignments (m[x.F] = x) are found inside
// function bodies; map composite literals (map[K]V{x.F: x}) are found both there
// and in package-level var/const initializers, where the entry is scoped to the
// declared name. Scoping to what changed is the caller's job (see FactDupHints).
func FactDupChecks(path, src string) ([]FactDup, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.FactDupChecks: %w", err)
	}

	base := FactDup{Pkg: file.Name.Name, Path: path}
	var out []FactDup
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			enclosing := SymbolKey(ReceiverType(d.Recv), d.Name.Name)
			ast.Inspect(d.Body, factDupVisitor(base, enclosing, &out))
		case *ast.GenDecl:
			if d.Tok != token.VAR && d.Tok != token.CONST {
				continue
			}
			for _, spec := range d.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, val := range vs.Values {
					name := vs.Names[0].Name
					if i < len(vs.Names) {
						name = vs.Names[i].Name
					}
					ast.Inspect(val, factDupVisitor(base, name, &out))
				}
			}
		}
	}
	return out, nil
}

// FactDupHints extracts self-keyed map entries across a change, keeping only
// those whose enclosing symbol is in the changed set, in path order.
func FactDupHints(files map[string]string, changed map[string]map[string]bool) ([]FactDup, error) {
	var out []FactDup
	for _, p := range ChangedGoFiles(files, changed) {
		checks, err := FactDupChecks(p, files[p])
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

// factDupVisitor reports self-keyed map entries in a subtree: assignments whose
// LHS index key is a field of the RHS value, and map-literal entries whose key
// is a field of the entry value.
func factDupVisitor(base FactDup, enclosing string, out *[]FactDup) func(ast.Node) bool {
	emit := func(mapExpr, key, value string) {
		fd := base
		fd.Enclosing = enclosing
		fd.Map = mapExpr
		fd.Key = key
		fd.Value = value
		*out = append(*out, fd)
	}
	return func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			if node.Tok != token.ASSIGN || len(node.Lhs) != 1 || len(node.Rhs) != 1 {
				return true
			}
			idx, ok := node.Lhs[0].(*ast.IndexExpr)
			if !ok {
				return true
			}
			if key, val, ok := selfKeyedEntry(idx.Index, node.Rhs[0]); ok {
				emit(types.ExprString(idx.X), key, val)
			}
		case *ast.CompositeLit:
			mt, ok := node.Type.(*ast.MapType)
			if !ok {
				return true
			}
			for _, elt := range node.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if key, val, ok := selfKeyedEntry(kv.Key, kv.Value); ok {
					emit(types.ExprString(mt), key, val)
				}
			}
		}
		return true
	}
}

// selfKeyedEntry reports whether key is a field selector on the same identifier
// that value is (key = v.F, value = v), returning the rendered key and value.
func selfKeyedEntry(key, value ast.Expr) (keyStr, valStr string, ok bool) {
	sel, isSel := key.(*ast.SelectorExpr)
	if !isSel {
		return "", "", false
	}
	base, isIdent := sel.X.(*ast.Ident)
	if !isIdent {
		return "", "", false
	}
	v, isIdent := value.(*ast.Ident)
	if !isIdent || v.Name != base.Name {
		return "", "", false
	}
	return types.ExprString(key), v.Name, true
}
