package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/astutil"
)

// Decl is one R1 meaning unit: a declaration a reviewer may want promoted to a
// public utility (so it can be tested and slotted into a layer, surfacing any
// leak in the abstractions it depends on) or relocated (a package should expose
// only what belongs to it; a helper under cmd/ that is not CLI-specific is a
// responsibility leak).
//
// Path is the repository-relative file path, from which InCmd (any path segment
// is "cmd") and UnderTools (the tree rooted at tools/) are derived; both steer
// the relocation judgement. HasTest and PkgRole are not filled by TopLevelDecls
// because they need sibling files and external input respectively; a later pass
// sets them.
type Decl struct {
	Pkg        string // package clause name
	Path       string // repository-relative file path
	InCmd      bool   // a path segment equals "cmd"
	UnderTools bool   // the path is within the tools/ tree
	Kind       string // "func" | "method" | "type" | "const" | "var"
	Recv       string // receiver type name for methods, "" otherwise
	Name       string
	Exported   bool
	Doc        string // preceding doc comment (comment markers stripped), "" if none
	HasTest    bool   // the name is referenced from a *_test.go in the same package
	PkgRole    string // one-line package responsibility, "" when unknown
}

// TopLevelDecls parses the Go file src (named path) and returns all of its
// top-level declarations (a synthetic "package" unit, then func, method, type,
// const, var) in source order. Import declarations are ignored. Scoping to what
// changed is the caller's job (see VisibilityHints), so the returned Decls leave
// HasTest and PkgRole at their zero value. It returns an error only when src
// does not parse as Go.
func TopLevelDecls(path, src string) ([]Decl, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("hint.TopLevelDecls: %w", err)
	}

	base := Decl{
		Pkg:        file.Name.Name,
		Path:       path,
		InCmd:      astutil.PathHasSegment(path, "cmd"),
		UnderTools: strings.HasPrefix(path, "tools/"),
	}

	var decls []Decl
	add := func(kind, name, recv, doc string) {
		d := base
		d.Kind = kind
		d.Name = name
		d.Recv = recv
		d.Doc = doc
		d.Exported = ast.IsExported(name)
		decls = append(decls, d)
	}

	// The package clause is a meaning unit of its own; the caller keeps it only
	// when the package symbol changed (i.e. a newly added file), which invites a
	// placement judgement ("should this live as a sibling of tools/?").
	add("package", file.Name.Name, "", docText(file.Doc))

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			kind, recv := "func", ""
			if d.Recv != nil {
				kind, recv = "method", ReceiverType(d.Recv)
			}
			add(kind, d.Name.Name, recv, docText(d.Doc))
		case *ast.GenDecl:
			addGenDecl(d, add)
		}
	}
	return decls, nil
}

// addGenDecl emits one Decl per name in a type/const/var declaration via add.
// A spec's own doc comment wins; otherwise a single-spec group's shared doc is
// used. Import groups are skipped.
func addGenDecl(d *ast.GenDecl, add func(kind, name, recv, doc string)) {
	switch d.Tok {
	case token.IMPORT:
		return
	case token.TYPE:
		for _, spec := range d.Specs {
			ts := spec.(*ast.TypeSpec)
			add("type", ts.Name.Name, "", specDoc(ts.Doc, d))
		}
	case token.CONST, token.VAR:
		kind := "const"
		if d.Tok == token.VAR {
			kind = "var"
		}
		for _, spec := range d.Specs {
			vs := spec.(*ast.ValueSpec)
			for _, name := range vs.Names {
				add(kind, name.Name, "", specDoc(vs.Doc, d))
			}
		}
	}
}

// ReceiverType renders a method receiver's type name, unwrapping a pointer
// receiver so "(c *Counter)" and "(c Counter)" both yield "Counter". It returns
// "" for a nil or empty receiver list (a plain function). Both the R1 and R2
// extractors use it.
func ReceiverType(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	t := recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	return types.ExprString(t)
}

// docText renders a doc comment group as plain text with its markers and
// trailing newline stripped, "" when there is none.
func docText(doc *ast.CommentGroup) string {
	if doc == nil {
		return ""
	}
	return strings.TrimRight(doc.Text(), "\n")
}

// specDoc prefers a spec's own doc comment, falling back to the group's doc when
// the group holds a single spec (the common "one decl, doc on the group" shape).
func specDoc(own *ast.CommentGroup, group *ast.GenDecl) string {
	if own != nil {
		return docText(own)
	}
	if len(group.Specs) == 1 {
		return docText(group.Doc)
	}
	return ""
}
