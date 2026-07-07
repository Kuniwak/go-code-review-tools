// Package astutil holds small, reusable helpers over go/ast that are not tied
// to any particular analysis. It is named astutil rather than ast so importers
// can use it alongside the standard go/ast without an alias.
package astutil

import (
	"go/ast"
	"go/token"
	"reflect"
	"strings"
)

// posType is the reflect.Type of token.Pos, used by ClearPositions.
var posType = reflect.TypeOf(token.NoPos)

// ClearPositions sets every token.Pos field in the subtree rooted at n to
// token.NoPos. A subsequent printer.Fprint then produces a canonical,
// layout-independent rendering, so two semantically equal nodes print (and
// hash) identically regardless of their original formatting or location.
func ClearPositions(n ast.Node) {
	ast.Inspect(n, func(node ast.Node) bool {
		v := reflect.ValueOf(node)
		if v.Kind() != reflect.Ptr || v.IsNil() {
			return true
		}
		s := v.Elem()
		if s.Kind() != reflect.Struct {
			return true
		}
		for i := 0; i < s.NumField(); i++ {
			if f := s.Field(i); f.Type() == posType && f.CanSet() {
				f.SetInt(0)
			}
		}
		return true
	})
}

// PathHasSegment reports whether any "/"-separated segment of path equals seg.
func PathHasSegment(path, seg string) bool {
	for _, p := range strings.Split(path, "/") {
		if p == seg {
			return true
		}
	}
	return false
}
