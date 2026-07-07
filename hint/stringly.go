package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/astchecker"
)

// StringlyDomain is one no-stringly-typed-domain meaning unit: a domain value
// carried as a bare string rather than a named type. Two shapes are detected —
// a switch over a plain string with two or more string-literal cases, and a
// group of two or more untyped string constants — because both are places where
// a mistyped or unrelated string value would still compile. The criteria
// no-stringly-typed-domain wants such values behind a named type with a
// prefixed constant group, so a wrong value is a type error.
type StringlyDomain struct {
	Pkg       string
	Path      string
	Enclosing string   // switch: enclosing func key; const-group: the first const name
	Shape     string   // "switch" | "const-group"
	Expr      string   // switch: the tag expression; const-group: the const names joined
	Values    []string // the string literals (case values or const values), source order
	Names     []string // const-group: the declared const names (nil for a switch)
}

// StringlyChecks parses the Go file src (named path) and returns its
// stringly-typed domains in source order: string switches inside function
// bodies, and untyped string const groups at package level. Type resolution is
// used only to exclude the OK form — a switch whose tag resolves (via parameter,
// receiver field, or local var) to a named type. Scoping to what changed is the
// caller's job (see StringlyHints).
func StringlyChecks(path, src string) ([]StringlyDomain, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.StringlyChecks: %w", err)
	}

	structs := astchecker.StructFieldTypes(file)
	base := StringlyDomain{Pkg: file.Name.Name, Path: path}
	var out []StringlyDomain
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			enclosing := SymbolKey(ReceiverType(d.Recv), d.Name.Name)
			params := astchecker.ParamTypes(d.Type)
			locals := astchecker.LocalVarTypes(d)
			recvName, recvFields := ReceiverVar(d, structs)
			ast.Inspect(d.Body, func(n ast.Node) bool {
				sw, ok := n.(*ast.SwitchStmt)
				if !ok || sw.Tag == nil {
					return true
				}
				cases := astchecker.StringLiteralCases(sw)
				if len(cases) < 2 || isNamedDomainTag(sw.Tag, params, locals, recvFields, recvName) {
					return true
				}
				s := base
				s.Enclosing = enclosing
				s.Shape = "switch"
				s.Expr = types.ExprString(sw.Tag)
				s.Values = cases
				out = append(out, s)
				return true
			})
		case *ast.GenDecl:
			if d.Tok != token.CONST {
				continue
			}
			names, values, ok := untypedStringConstGroup(d)
			if !ok {
				continue
			}
			s := base
			s.Enclosing = names[0]
			s.Shape = "const-group"
			s.Expr = strings.Join(names, ", ")
			s.Values = values
			s.Names = names
			out = append(out, s)
		}
	}
	return out, nil
}

// StringlyHints extracts stringly-typed domains across a change, keeping only
// those whose enclosing symbol changed — the enclosing func for a switch, or any
// const in the group for a const group — in path order.
func StringlyHints(files map[string]string, changed map[string]map[string]bool) ([]StringlyDomain, error) {
	var out []StringlyDomain
	for _, p := range ChangedGoFiles(files, changed) {
		checks, err := StringlyChecks(p, files[p])
		if err != nil {
			return nil, err
		}
		for _, c := range checks {
			if c.Shape == "const-group" {
				if anyKeyChanged(changed[p], c.Names) {
					out = append(out, c)
				}
			} else if changed[p][c.Enclosing] {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// ReceiverVar returns a method's receiver variable name and its struct's field
// types (looked up in structs, the StructFieldTypes result), or ("", nil) for a
// plain function or an unnamed receiver. The switch, map-range, and lexical
// checkers all use it to resolve a "recv.field" expression.
func ReceiverVar(fd *ast.FuncDecl, structs map[string]map[string]ast.Expr) (name string, fields map[string]ast.Expr) {
	if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
		return "", nil
	}
	return fd.Recv.List[0].Names[0].Name, structs[ReceiverType(fd.Recv)]
}

// isNamedDomainTag reports whether tag can be resolved to a named domain type
// (anything but the builtin string), in which case the switch is already
// type-safe and must not be reported. An unresolvable tag is treated as not a
// domain type, so the switch is reported (recall over precision).
func isNamedDomainTag(tag ast.Expr, params, locals, fields map[string]ast.Expr, recvName string) bool {
	te, ok := astchecker.LocalTypeOf(tag, params, locals, fields, recvName)
	return ok && isNamedType(te)
}

// isNamedType reports whether a type expression denotes a named domain type: a
// qualified pkg.Type, or a bare identifier other than the builtin string (a
// switch with string-literal cases can only be over a string-kind type, so any
// non-"string" identifier there is a named string type).
func isNamedType(te ast.Expr) bool {
	switch t := te.(type) {
	case *ast.Ident:
		return t.Name != "string"
	case *ast.SelectorExpr:
		return true
	}
	return false
}

// untypedStringConstGroup reports whether gd is a const group of two or more
// untyped string-literal constants, returning their names and unquoted values.
// A single typed spec, a non-string value, or fewer than two specs disqualifies
// the whole group.
func untypedStringConstGroup(gd *ast.GenDecl) (names, values []string, ok bool) {
	if len(gd.Specs) < 2 {
		return nil, nil, false
	}
	for _, spec := range gd.Specs {
		vs := spec.(*ast.ValueSpec)
		if vs.Type != nil || len(vs.Names) != 1 || len(vs.Values) != 1 {
			return nil, nil, false
		}
		lit, isLit := vs.Values[0].(*ast.BasicLit)
		if !isLit || lit.Kind != token.STRING {
			return nil, nil, false
		}
		v, err := strconv.Unquote(lit.Value)
		if err != nil {
			return nil, nil, false
		}
		names = append(names, vs.Names[0].Name)
		values = append(values, v)
	}
	return names, values, true
}

// anyKeyChanged reports whether any key is in the changed set.
func anyKeyChanged(set map[string]bool, keys []string) bool {
	for _, k := range keys {
		if set[k] {
			return true
		}
	}
	return false
}
