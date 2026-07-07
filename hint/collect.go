package hint

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// VisibilityHints extracts R1 declarations across a change without touching the
// filesystem, so callers control all IO. files maps every relevant path to its
// after-version source: the changed production files, plus the *_test.go in
// their packages (used only to decide HasTest). changed maps a path to the set
// of symbol keys that changed in it; only a declaration whose key is in that set
// is kept. roles maps a package directory to a one-line responsibility ("" when
// unknown), used to fill PkgRole. Declarations are returned in path order, then
// source order within a file.
func VisibilityHints(files map[string]string, changed map[string]map[string]bool, roles map[string]string) ([]Decl, error) {
	testedByDir, err := testedNamesByDir(files)
	if err != nil {
		return nil, err
	}

	var out []Decl
	for _, p := range ChangedGoFiles(files, changed) {
		decls, err := TopLevelDecls(p, files[p])
		if err != nil {
			return nil, err
		}
		dir := path.Dir(p)
		for _, d := range decls {
			if !changed[p][declSymbolKey(d)] {
				continue
			}
			d.HasTest = testedByDir[dir][d.Name]
			d.PkgRole = roles[dir]
			out = append(out, d)
		}
	}
	return out, nil
}

// declSymbolKey is the changed-symbol key for a Decl: the package pseudo-key for
// a package unit, otherwise SymbolKey(recv, name).
func declSymbolKey(d Decl) string {
	if d.Kind == "package" {
		return packageSymbolKey
	}
	return SymbolKey(d.Recv, d.Name)
}

// ChangedGoFiles returns, sorted by path, the production ".go" files that are
// both touched by changed and present in files — the set every production rule
// scans. Test files and files missing from either input are excluded.
func ChangedGoFiles(files map[string]string, changed map[string]map[string]bool) []string {
	return changedFiles(files, changed, IsProductionGo)
}

// ChangedTestGoFiles returns, sorted by path, the "*_test.go" files that are
// both touched by changed and present in files — the set the test-scoped rules
// (B group) scan. It mirrors ChangedGoFiles for test files.
func ChangedTestGoFiles(files map[string]string, changed map[string]map[string]bool) []string {
	return changedFiles(files, changed, isTestGo)
}

// ChangedTestFileHints runs checks over every changed test file and keeps, in
// path order, the units whose key symbol changed. It is the one scan loop
// behind the test-scoped rules (must-helpers-shared,
// exact-assert-diff-for-message, test-need-is-real-need), so the "changed test
// files × changed symbols" scoping decision lives in one place.
func ChangedTestFileHints[T any](
	files map[string]string,
	changed map[string]map[string]bool,
	checks func(path, src string) ([]T, error),
	key func(T) string,
) ([]T, error) {
	var out []T
	for _, p := range ChangedTestGoFiles(files, changed) {
		cs, err := checks(p, files[p])
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			if changed[p][key(c)] {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// changedFiles returns, sorted by path, the paths touched by changed, present in
// files, and accepted by keep.
func changedFiles(files map[string]string, changed map[string]map[string]bool, keep func(string) bool) []string {
	var paths []string
	for p := range changed {
		if !keep(p) {
			continue
		}
		if _, ok := files[p]; ok {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths
}

// NilCheckHints extracts R2 nil-fallback checks across a change, keeping only
// those inside a changed symbol (the enclosing func/method), in path order.
func NilCheckHints(files map[string]string, changed map[string]map[string]bool) ([]NilCheck, error) {
	var out []NilCheck
	for _, p := range ChangedGoFiles(files, changed) {
		checks, err := NilChecks(p, files[p])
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

// testedNamesByDir groups the *_test.go sources in files by directory and
// returns, per directory, the identifier names referenced in its tests. A test
// file that does not parse is a real problem (it came from a committed
// revision), so it is surfaced as an error rather than silently degrading
// HasTest to false.
func testedNamesByDir(files map[string]string) (map[string]map[string]bool, error) {
	byDir := make(map[string]map[string]bool)
	for p, src := range files {
		if !strings.HasSuffix(p, "_test.go") {
			continue
		}
		names, err := TestedNames([]string{src})
		if err != nil {
			return nil, fmt.Errorf("hint.VisibilityHints: %s: %w", p, err)
		}
		dir := path.Dir(p)
		if byDir[dir] == nil {
			byDir[dir] = names
		} else {
			for n := range names {
				byDir[dir][n] = true
			}
		}
	}
	return byDir, nil
}

// IsGoFile reports whether p names any Go source file, test or not.
func IsGoFile(p string) bool {
	return strings.HasSuffix(p, ".go")
}

// IsProductionGo reports whether p names a Go source file that is not a test
// file. It is the filter for "a file whose declarations a production rule should
// scan".
func IsProductionGo(p string) bool {
	return IsGoFile(p) && !isTestGo(p)
}

// isTestGo reports whether p names a Go test file.
func isTestGo(p string) bool {
	return strings.HasSuffix(p, "_test.go")
}
