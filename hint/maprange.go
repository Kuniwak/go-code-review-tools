package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/astchecker"
)

// MapRangeSink is one canonicalize-before-sink meaning unit: a range over a map
// whose body reaches a sink (append, fmt.Fprint*, or a Write* method call).
// Because Go's map iteration order is unspecified, feeding a map range straight
// into output makes the artifact's bytes depend on run-time state. The criteria
// canonicalize-before-sink wants a Sorted*/Canonical* step to be the only path
// from an unordered enumeration to a sink.
//
// This rule leans to precision on the source: it reports only when the ranged
// expression can be classified as a map (parameter, receiver field, or local of
// a map or named-map type), because mis-classifying a slice range would produce
// a misleading "sort this" hint. It does not check whether a sort already sits
// on the path — the prompt asks that.
type MapRangeSink struct {
	Pkg       string
	Path      string
	Enclosing string // enclosing func key
	RangeExpr string // the ranged expression, e.g. "m" or "c.byID"
	Sink      string // the sink call found in the body, e.g. "append" or "buf.WriteString"
}

// writeMethods are the buffer/writer method names that count as a sink.
var writeMethods = map[string]bool{
	"Write":       true,
	"WriteString": true,
	"WriteByte":   true,
	"WriteRune":   true,
}

// MapRangeSinkChecks parses the Go file src (named path) and returns the map
// ranges whose body reaches a sink, in source order. Scoping to what changed is
// the caller's job (see MapRangeSinkHints).
func MapRangeSinkChecks(path, src string) ([]MapRangeSink, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.MapRangeSinkChecks: %w", err)
	}

	namedMaps := astchecker.NamedMapTypes(file)
	structs := astchecker.StructFieldTypes(file)
	base := MapRangeSink{Pkg: file.Name.Name, Path: path}
	var out []MapRangeSink
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		enclosing := SymbolKey(ReceiverType(fd.Recv), fd.Name.Name)
		params := astchecker.ParamTypes(fd.Type)
		locals := astchecker.LocalVarTypes(fd)
		recvName, recvFields := ReceiverVar(fd, structs)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			rng, ok := n.(*ast.RangeStmt)
			if !ok || !rangesOverMap(rng.X, params, locals, recvFields, recvName, namedMaps) {
				return true
			}
			if sink, ok := firstSink(rng.Body); ok {
				s := base
				s.Enclosing = enclosing
				s.RangeExpr = types.ExprString(rng.X)
				s.Sink = sink
				out = append(out, s)
			}
			return true
		})
	}
	return out, nil
}

// MapRangeSinkHints extracts map-range sinks across a change, keeping only those
// whose enclosing symbol is in the changed set, in path order.
func MapRangeSinkHints(files map[string]string, changed map[string]map[string]bool) ([]MapRangeSink, error) {
	var out []MapRangeSink
	for _, p := range ChangedGoFiles(files, changed) {
		checks, err := MapRangeSinkChecks(p, files[p])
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

// rangesOverMap reports whether x can be classified as a map: a resolvable
// identifier/receiver field of a map or named-map type, or a map composite
// literal ranged over directly. An unclassifiable expression is not a map (the
// rule stays silent rather than risk a wrong hint).
func rangesOverMap(x ast.Expr, params, locals, fields map[string]ast.Expr, recvName string, namedMaps map[string]bool) bool {
	if te, ok := astchecker.LocalTypeOf(x, params, locals, fields, recvName); ok {
		return astchecker.IsMapType(te, namedMaps)
	}
	if cl, ok := x.(*ast.CompositeLit); ok {
		return astchecker.IsMapType(cl.Type, namedMaps)
	}
	return false
}

// firstSink returns the first sink call in body, in source order: a call to the
// builtin append, to fmt.Fprint*, or to a Write* method. The returned string is
// the rendered call function.
func firstSink(body *ast.BlockStmt) (string, bool) {
	var sink string
	ast.Inspect(body, func(n ast.Node) bool {
		if sink != "" {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			if fn.Name == "append" {
				sink = "append"
			}
		case *ast.SelectorExpr:
			full := types.ExprString(fn)
			if strings.HasPrefix(full, "fmt.Fprint") || writeMethods[fn.Sel.Name] {
				sink = full
			}
		}
		return sink == ""
	})
	return sink, sink != ""
}
