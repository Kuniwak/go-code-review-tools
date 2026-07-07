package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"unicode"
)

// NonASCIILiteral is one canonical-lexical-form meaning unit: a string literal
// flowing into output that contains a raw character with an escape/ASCII
// canonical form — a Unicode math symbol, a smart quote, an en/em dash, or a
// full-width punctuation mark. The criteria canonical-lexical-form wants emitted
// text in the target language's canonical lexical form (∧ written as its escape,
// not the raw glyph); natural-language characters (kana, kanji) are out of scope
// so a Japanese message is not flagged.
type NonASCIILiteral struct {
	Pkg       string
	Path      string
	Enclosing string // enclosing func key
	Literal   string // the string literal value
	Chars     string // the offending characters, unique in first-seen order, joined with ", "
}

// NonASCIILiteralChecks parses the Go file src (named path) and returns the
// string literals flowing into a printing call (see IsPrintingCall) that carry a
// non-canonical character, in source order. Scoping to what changed is the
// caller's job (see NonASCIILiteralHints).
func NonASCIILiteralChecks(path, src string) ([]NonASCIILiteral, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.NonASCIILiteralChecks: %w", err)
	}

	base := NonASCIILiteral{Pkg: file.Name.Name, Path: path}
	var out []NonASCIILiteral
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		enclosing := SymbolKey(ReceiverType(fd.Recv), fd.Name.Name)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			for _, s := range PrintingCallStrings(call) {
				if chars := nonCanonicalChars(s); chars != "" {
					c := base
					c.Enclosing = enclosing
					c.Literal = s
					c.Chars = chars
					out = append(out, c)
				}
			}
			return true
		})
	}
	return out, nil
}

// NonASCIILiteralHints extracts non-canonical output literals across a change,
// keeping only those whose enclosing symbol is in the changed set, in path order.
func NonASCIILiteralHints(files map[string]string, changed map[string]map[string]bool) ([]NonASCIILiteral, error) {
	var out []NonASCIILiteral
	for _, p := range ChangedGoFiles(files, changed) {
		checks, err := NonASCIILiteralChecks(p, files[p])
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

// nonCanonicalChars returns the non-canonical characters in s (unique, in
// first-seen order, joined with ", "), "" when there are none.
func nonCanonicalChars(s string) string {
	var chars []string
	seen := map[rune]bool{}
	for _, r := range s {
		if !nonCanonicalRune(r) || seen[r] {
			continue
		}
		seen[r] = true
		chars = append(chars, string(r))
	}
	return strings.Join(chars, ", ")
}

// nonCanonicalRune reports whether r is a character with an escape/ASCII
// canonical form that should not appear raw in emitted text: a Unicode math
// symbol, a smart quote or en/em dash, or a full-width punctuation mark. ASCII
// and natural-language letters (kana, kanji, Latin) are canonical.
func nonCanonicalRune(r rune) bool {
	if r < 0x80 {
		return false
	}
	switch {
	case unicode.Is(unicode.Sm, r):
		return true
	case isSmartPunct(r):
		return true
	case isFullwidthPunct(r):
		return true
	}
	return false
}

// isSmartPunct reports whether r is a curly quote or en/em dash — a glyph with a
// plain ASCII canonical form.
func isSmartPunct(r rune) bool {
	switch r {
	case '‘', '’', '“', '”', '–', '—':
		return true
	}
	return false
}

// isFullwidthPunct reports whether r is a full-width punctuation mark in the
// Halfwidth and Fullwidth Forms block, excluding full-width letters and digits
// (which are not "symbols mixed into canonical text").
func isFullwidthPunct(r rune) bool {
	switch {
	case r >= '！' && r <= '／':
		return true
	case r >= '：' && r <= '＠':
		return true
	case r >= '［' && r <= '｀':
		return true
	case r >= '｛' && r <= '｠':
		return true
	}
	return false
}
