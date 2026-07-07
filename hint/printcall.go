package hint

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
)

// printingFuncs are the qualified functions that emit formatted text; a string
// literal passed to one flows into output. fmt.Errorf is deliberately excluded:
// an error message is the tool's own diagnostic text (a self-domain string the
// criteria puts out of scope), not a target-language production, so its Go
// "pkg.Func:" prefixes must not read as a duplicated printer.
var printingFuncs = map[string]bool{
	"fmt.Sprintf":  true,
	"fmt.Sprint":   true,
	"fmt.Sprintln": true,
	"fmt.Printf":   true,
	"fmt.Print":    true,
	"fmt.Println":  true,
	"fmt.Fprintf":  true,
	"fmt.Fprint":   true,
	"fmt.Fprintln": true,
}

// printingMethods are the method names (any receiver) that write text.
var printingMethods = map[string]bool{
	"WriteString": true,
}

// IsPrintingCall reports whether fun names a text-producing call: an fmt
// print/format function or a WriteString method. It is the one predicate that
// one-printer-per-production and canonical-lexical-form share for "does a string
// literal here flow into output".
func IsPrintingCall(fun ast.Expr) bool {
	if printingFuncs[types.ExprString(fun)] {
		return true
	}
	sel, ok := fun.(*ast.SelectorExpr)
	return ok && printingMethods[sel.Sel.Name]
}

// PrintingCallStrings returns the unquoted string-literal arguments of call when
// it is a printing call (see IsPrintingCall), nil otherwise.
func PrintingCallStrings(call *ast.CallExpr) []string {
	if !IsPrintingCall(call.Fun) {
		return nil
	}
	var out []string
	for _, arg := range call.Args {
		lit, ok := arg.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		if v, err := strconv.Unquote(lit.Value); err == nil {
			out = append(out, v)
		}
	}
	return out
}
