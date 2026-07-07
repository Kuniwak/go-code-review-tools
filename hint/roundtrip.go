package hint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strings"
)

// SerializerRoundtrip is one roundtrip-for-serializers meaning unit: a changed
// exported encoder (a func whose name contains "Marshal" or "Encode") whose
// package has no test referencing a decoder (Unmarshal/Decode). The criteria
// roundtrip-for-serializers wants every serializer paired with a
// decode∘encode = id test, because a one-way encode test cannot catch a wire
// format that loses or garbles data when read back.
type SerializerRoundtrip struct {
	Pkg     string
	Dir     string // the package directory
	Encoder string // the encoder symbol key
}

// EncoderFuncs parses the Go file src (named path) and returns its package name
// and the exported functions whose name marks them a serializer — containing
// "Marshal" or "Encode" but not "Unmarshal" — in source order.
func EncoderFuncs(path, src string) (pkg string, names []string, err error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return "", nil, fmt.Errorf("hint.EncoderFuncs: %w", err)
	}
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || !ast.IsExported(fd.Name.Name) {
			continue
		}
		if isEncoderName(fd.Name.Name) {
			names = append(names, SymbolKey(ReceiverType(fd.Recv), fd.Name.Name))
		}
	}
	return file.Name.Name, names, nil
}

// SerializerRoundtripHints extracts changed encoders whose package lacks a
// decoder reference in its tests, in path order. The test scan covers every
// *_test.go in the package that is present in files (gitsrc supplies all of a
// touched directory's tests, so unchanged ones count too), and reuses the
// identifier-name scan behind has_test.
func SerializerRoundtripHints(files map[string]string, changed map[string]map[string]bool) ([]SerializerRoundtrip, error) {
	testsByDir := testSourcesByDir(files)
	var out []SerializerRoundtrip
	for _, p := range ChangedGoFiles(files, changed) {
		pkg, encoders, err := EncoderFuncs(p, files[p])
		if err != nil {
			return nil, err
		}
		dir := path.Dir(p)
		names, err := TestedNames(testsByDir[dir])
		if err != nil {
			return nil, err
		}
		if referencesDecoder(names) {
			continue
		}
		for _, enc := range encoders {
			if changed[p][enc] {
				out = append(out, SerializerRoundtrip{Pkg: pkg, Dir: dir, Encoder: enc})
			}
		}
	}
	return out, nil
}

// isEncoderName reports whether a function name marks it a serializer: it
// contains "Marshal" or "Encode" as a camelCase word (followed by end-of-name or
// an uppercase letter). The word boundary keeps the noun forms "Encoder" /
// "Encoding" — where "Encode" is followed by a lowercase letter — from being
// read as the verb.
func isEncoderName(name string) bool {
	return ContainsCamelWord(name, "Marshal") || ContainsCamelWord(name, "Encode")
}

// referencesDecoder reports whether any referenced identifier name marks a
// decoder — containing "Unmarshal" or "Decode".
func referencesDecoder(names map[string]bool) bool {
	for n := range names {
		if strings.Contains(n, "Unmarshal") || strings.Contains(n, "Decode") {
			return true
		}
	}
	return false
}

// testSourcesByDir groups the *_test.go sources in files by directory.
func testSourcesByDir(files map[string]string) map[string][]string {
	byDir := make(map[string][]string)
	for p, src := range files {
		if isTestGo(p) {
			byDir[path.Dir(p)] = append(byDir[path.Dir(p)], src)
		}
	}
	return byDir
}
