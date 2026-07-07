package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/astchecker"
)

// ContractMismatch is one name-encodes-contract meaning unit: an exported
// function whose name family (Must*, Write*, *String, Is*/Has*) implies a
// signature contract that the actual signature breaks. The criteria
// name-encodes-contract wants a name's prefix/suffix family to encode the
// input/output shape and error convention, and the signature to match it, so a
// caller can trust the name without reading the body.
type ContractMismatch struct {
	Pkg    string // package clause name
	Path   string // repository-relative file path
	Symbol string // SymbolKey: bare name or "Recv.Name"
	Family string // the name family, e.g. "Must*"
	Got    string // the offending part of the actual signature
	Want   string // the contract the family requires
}

// The contract each family requires, phrased as the reviewer would. They are
// exported-adjacent constants so a test asserts against the same text the
// detector emits (one-decision-one-place).
const (
	wantMustNoError  = "失敗時は panic し、戻り値に error を含めない"
	wantWriterFirst  = "第 1 引数は io.Writer"
	wantStringResult = "戻り値に string を含む"
	wantBoolResult   = "戻り値はちょうど bool 1 つ"
)

// nameFamily is one naming convention: Matches decides whether a name belongs to
// the family, Check reports whether a signature honours the contract (and, when
// it does not, the offending part for Got), and Method is false for a family
// whose contract only makes sense on a plain function — Write*, whose sink is
// its first argument rather than a receiver. Adding a family is one appended
// entry.
type nameFamily struct {
	Label   string
	Want    string
	Method  bool
	Matches func(name string) bool
	Check   func(ft *ast.FuncType) (ok bool, got string)
}

// nameFamilies is the family table the detector walks in order.
var nameFamilies = []nameFamily{
	{
		Label:   "Must*",
		Want:    wantMustNoError,
		Method:  true,
		Matches: func(name string) bool { return HasCamelPrefix(name, "Must") },
		Check: func(ft *ast.FuncType) (bool, string) {
			results := astchecker.ResultTypes(ft)
			for _, r := range results {
				if r == "error" {
					return false, parenList(results)
				}
			}
			return true, ""
		},
	},
	{
		Label:   "Write*",
		Want:    wantWriterFirst,
		Method:  false,
		Matches: func(name string) bool { return HasCamelPrefix(name, "Write") },
		Check: func(ft *ast.FuncType) (bool, string) {
			params := astchecker.ParamTypeList(ft)
			if len(params) == 0 {
				return false, "(引数なし)"
			}
			if params[0] == "io.Writer" {
				return true, ""
			}
			return false, params[0]
		},
	},
	{
		Label:   "*String",
		Want:    wantStringResult,
		Method:  true,
		Matches: func(name string) bool { return HasCamelSuffix(name, "String") },
		Check: func(ft *ast.FuncType) (bool, string) {
			// When the function takes a string, "String" names the operand, not the
			// result (WriteString, ParseString), so there is nothing to complain about.
			for _, p := range astchecker.ParamTypeList(ft) {
				if p == "string" {
					return true, ""
				}
			}
			results := astchecker.ResultTypes(ft)
			for _, r := range results {
				if r == "string" {
					return true, ""
				}
			}
			return false, parenList(results)
		},
	},
	{
		Label:   "Is*/Has*",
		Want:    wantBoolResult,
		Method:  true,
		Matches: func(name string) bool { return HasCamelPrefix(name, "Is") || HasCamelPrefix(name, "Has") },
		Check: func(ft *ast.FuncType) (bool, string) {
			results := astchecker.ResultTypes(ft)
			if len(results) == 1 && results[0] == "bool" {
				return true, ""
			}
			return false, parenList(results)
		},
	},
}

// ContractChecks parses the Go file src (named path) and returns the name/contract
// mismatches among its exported functions and methods, in source order (families
// in table order within a declaration). Scoping to what changed is the caller's
// job (see ContractHints). It returns an error only when src does not parse.
func ContractChecks(path, src string) ([]ContractMismatch, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, fmt.Errorf("hint.ContractChecks: %w", err)
	}

	var out []ContractMismatch
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || !ast.IsExported(fd.Name.Name) {
			continue
		}
		recv := ReceiverType(fd.Recv)
		isMethod := recv != ""
		for _, fam := range nameFamilies {
			if isMethod && !fam.Method {
				continue
			}
			if !fam.Matches(fd.Name.Name) {
				continue
			}
			if ok, got := fam.Check(fd.Type); !ok {
				out = append(out, ContractMismatch{
					Pkg:    file.Name.Name,
					Path:   path,
					Symbol: SymbolKey(recv, fd.Name.Name),
					Family: fam.Label,
					Got:    got,
					Want:   fam.Want,
				})
			}
		}
	}
	return out, nil
}

// ContractHints extracts name/contract mismatches across a change, keeping only
// those whose symbol is in the changed set, in path order.
func ContractHints(files map[string]string, changed map[string]map[string]bool) ([]ContractMismatch, error) {
	var out []ContractMismatch
	for _, p := range ChangedGoFiles(files, changed) {
		checks, err := ContractChecks(p, files[p])
		if err != nil {
			return nil, err
		}
		for _, c := range checks {
			if changed[p][c.Symbol] {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// parenList renders a type list as "(a, b)", "()" when empty.
func parenList(types []string) string {
	return "(" + strings.Join(types, ", ") + ")"
}
