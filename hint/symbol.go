package hint

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path"
	"sort"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/astutil"
)

// packageSymbolKey is the collision-free key of the package-clause pseudo-symbol
// (no real declaration can be named "package"). Its presence in a file's symbol
// set lets a newly added file surface a placement question.
const packageSymbolKey = "package"

// SymbolKey is the within-package identity of a declaration: the bare name for a
// function/type/const/var, or "Recv.Name" for a method. It matches
// NilCheck.Enclosing so a rule can be scoped by the set of changed symbols.
func SymbolKey(recv, name string) string {
	if recv == "" {
		return name
	}
	return recv + "." + name
}

// SymbolHashes parses one Go source file and returns each top-level symbol
// keyed by SymbolKey (plus the package pseudo-symbol) mapped to a hash of its
// normalized (gofmt-printed) content. Formatting and reordering do not change a
// hash; only the declaration's content does. Doc comments are not included in
// the hash. An empty or whitespace-only src yields an empty map (a file that
// does not exist has no symbols).
func SymbolHashes(src string) (map[string]string, error) {
	if strings.TrimSpace(src) == "" {
		return map[string]string{}, nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), "s.go", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("hint.SymbolHashes: %w", err)
	}
	// Clear positions so the printed form is canonical: two semantically equal
	// declarations hash the same regardless of internal line breaks (only their
	// content, not their formatting or location, drives the hash).
	astutil.ClearPositions(file)

	hashes := map[string]string{packageSymbolKey: hashString(file.Name.Name)}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			hashes[SymbolKey(ReceiverType(d.Recv), d.Name.Name)] = hashNode(d)
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					hashes[SymbolKey("", s.Name.Name)] = hashNode(s)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						hashes[SymbolKey("", n.Name)] = hashNode(s)
					}
				}
			}
		}
	}
	return hashes, nil
}

// ChangedSymbols returns the set of symbol keys that are new in after or whose
// content differs from before. Symbols only in before (deleted) are not
// reported; use SymbolDiff for a two-sided view. before may be "" (added file).
func ChangedSymbols(before, after string) (map[string]bool, error) {
	beforeHashes, err := SymbolHashes(before)
	if err != nil {
		return nil, err
	}
	afterHashes, err := SymbolHashes(after)
	if err != nil {
		return nil, err
	}

	changed := make(map[string]bool)
	for key, h := range afterHashes {
		if beforeHashes[key] != h {
			changed[key] = true
		}
	}
	return changed, nil
}

// SymbolDelta is one line of an AST-level diff: Sign is "-" (present before,
// removed or changed) or "+" (present after, added or changed), and Symbol is
// the qualified symbol name.
type SymbolDelta struct {
	Sign   string
	Symbol string
}

// SymbolDiff compares the before/after source of the file at filePath and
// returns per-symbol deltas in symbol-key order, "-" before "+" for a symbol
// changed on both sides. Unchanged symbols are omitted. It powers the gcrhdiff
// debug view. A "-" and a "+" of the same qualified name means the content
// changed; a lone "-"/"+" means removed/added.
func SymbolDiff(filePath, before, after string) ([]SymbolDelta, error) {
	beforeHashes, err := SymbolHashes(before)
	if err != nil {
		return nil, err
	}
	afterHashes, err := SymbolHashes(after)
	if err != nil {
		return nil, err
	}

	keySet := make(map[string]bool)
	for k := range beforeHashes {
		keySet[k] = true
	}
	for k := range afterHashes {
		keySet[k] = true
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	dir := path.Dir(filePath)
	var deltas []SymbolDelta
	for _, k := range keys {
		before, after := beforeHashes[k], afterHashes[k]
		if before == after {
			continue
		}
		q := Qualify(dir, k)
		if before != "" {
			deltas = append(deltas, SymbolDelta{Sign: "-", Symbol: q})
		}
		if after != "" {
			deltas = append(deltas, SymbolDelta{Sign: "+", Symbol: q})
		}
	}
	return deltas, nil
}

// Qualify renders a symbol's fully qualified name: the file's directory with
// "/" turned into "." joined to the symbol key. The package pseudo-symbol
// qualifies to the dotted directory alone.
func Qualify(dir, key string) string {
	d := dotSeparated(dir)
	if key == packageSymbolKey {
		if d == "" {
			return packageSymbolKey
		}
		return d
	}
	if d == "" {
		return key
	}
	return d + "." + key
}

// dotSeparated renders a slash directory as a dotted string, "" at the root.
func dotSeparated(dir string) string {
	d := strings.ReplaceAll(dir, "/", ".")
	if d == "." {
		return ""
	}
	return d
}

// hashNode returns the hash of node's canonical printed form. node must already
// have had its positions cleared so the printer emits a layout-independent form.
func hashNode(node ast.Node) string {
	var buf bytes.Buffer
	// With positions cleared the FileSet is unused; printer.Fprint only errors on
	// the writer, and a bytes.Buffer never fails.
	_ = printer.Fprint(&buf, token.NewFileSet(), node)
	return hashString(buf.String())
}

// hashString returns the hex SHA-256 of s.
func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
