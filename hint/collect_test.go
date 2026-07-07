package hint

import (
	"reflect"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// symSet builds a changed-symbol set.
func symSet(keys ...string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func TestRuleUnits(t *testing.T) {
	files := map[string]string{
		"p/p.go":      "package p\n\nfunc New(now func() int) {\n\tif now == nil {\n\t\tnow = def\n\t}\n}\n\nfunc helper() {}\n",
		"p/p_test.go": "package p\n\nfunc parse(path string) X { return X{} }\n",
	}
	changed := map[string]map[string]bool{
		"p/p.go":      symSet("New", "helper"),
		"p/p_test.go": symSet("parse"),
	}

	cases := map[string]struct {
		rule        string
		wantSymbols []string
	}{
		"r1 keeps only the private helper":     {rule: "r1", wantSymbols: []string{"p.helper"}},
		"r2 finds the nil fallback":            {rule: "r2", wantSymbols: []string{"p.New"}},
		"test-need-is-real-need finds parse":   {rule: "test-need-is-real-need", wantSymbols: []string{"p.parse"}},
		"all runs every rule without fallback": {rule: "all", wantSymbols: []string{"p.helper", "p.New", "p.parse"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			units, err := RuleUnits(c.rule, files, changed, nil)
			if err != nil {
				t.Fatalf("RuleUnits() error = %v", err)
			}
			var got []string
			for _, u := range units {
				got = append(got, u.Vars.Symbol)
			}
			if !reflect.DeepEqual(c.wantSymbols, got) {
				t.Errorf("symbols mismatch (-want +got):\n%s", cmp.Diff(c.wantSymbols, got))
			}
		})
	}

	t.Run("unknown rule errors", func(t *testing.T) {
		if _, err := RuleUnits("r9", files, changed, nil); err == nil {
			t.Error("RuleUnits() error = nil, want error for unknown rule")
		}
	})
}

func TestChangedGoFilesSplitsProductionAndTest(t *testing.T) {
	files := map[string]string{
		"a/a.go":      "package a\n",
		"a/a_test.go": "package a\n",
		"b/b.go":      "package b\n",
		"README.md":   "# hi\n",
	}
	changed := map[string]map[string]bool{
		"a/a.go":      symSet("A"),
		"a/a_test.go": symSet("TestA"),
		"b/b.go":      symSet("B"),
		"README.md":   symSet("x"),
	}

	// Production rules see only non-test Go files, even with test files in the
	// changed set — the regression guard for the gitsrc test-file change.
	if !reflect.DeepEqual([]string{"a/a.go", "b/b.go"}, ChangedGoFiles(files, changed)) {
		t.Errorf("ChangedGoFiles() mismatch (-want +got):\n%s", cmp.Diff([]string{"a/a.go", "b/b.go"}, ChangedGoFiles(files, changed)))
	}
	// Test-scoped rules see only the test files.
	if !reflect.DeepEqual([]string{"a/a_test.go"}, ChangedTestGoFiles(files, changed)) {
		t.Errorf("ChangedTestGoFiles() mismatch (-want +got):\n%s", cmp.Diff([]string{"a/a_test.go"}, ChangedTestGoFiles(files, changed)))
	}
}

func TestNilCheckHints(t *testing.T) {
	files := map[string]string{
		"b/b.go":      "package b\n\nfunc New(now func() int) {\n\tif now == nil {\n\t\tnow = def\n\t}\n}\n\nfunc Untouched(f func()) {\n\tif f == nil {\n\t\tf = def\n\t}\n}\n",
		"a/a.go":      "package a\n\nfunc F(err error) {\n\tif err != nil {\n\t\treturn\n\t}\n}\n",
		"a/a_test.go": "package a\n\nfunc h(now func() int) {\n\tif now == nil {\n\t\tnow = def\n\t}\n}\n",
	}
	// Untouched is present but not in the changed set, and the test file is not
	// scanned as a target.
	changed := map[string]map[string]bool{
		"b/b.go":      symSet("New"),
		"a/a.go":      symSet("F"),
		"a/a_test.go": symSet("h"),
	}

	got, err := NilCheckHints(files, changed)
	if err != nil {
		t.Fatalf("NilCheckHints() error = %v", err)
	}
	want := []NilCheck{
		{Pkg: "b", Path: "b/b.go", Enclosing: "New", Expr: "now", Kind: "func", Origin: "param", Cmp: "==", Detail: "now = def"},
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("NilCheckHints() mismatch (-want +got):\n%s", cmp.Diff(want, got))
	}
}

func TestVisibilityHintsErrorsOnUnparsableTestFile(t *testing.T) {
	files := map[string]string{
		"pkg/util.go":      "package pkg\n\nfunc F() {}\n",
		"pkg/util_test.go": "package pkg\n\nfunc (", // malformed
	}
	changed := map[string]map[string]bool{"pkg/util.go": symSet("F")}
	if _, err := VisibilityHints(files, changed, nil); err == nil {
		t.Fatal("VisibilityHints() error = nil, want error for an unparsable test file")
	}
}

func TestVisibilityHints(t *testing.T) {
	cases := map[string]struct {
		files   map[string]string
		changed map[string]map[string]bool
		roles   map[string]string
		want    []Decl
	}{
		"marks HasTest from sibling test file and PkgRole from roles": {
			files: map[string]string{
				"pkg/util.go":      "package pkg\n\nfunc helper() {}\nfunc Exported() {}\n",
				"pkg/util_test.go": "package pkg\n\nimport \"testing\"\n\nfunc TestHelper(t *testing.T) { helper() }\n",
			},
			changed: map[string]map[string]bool{"pkg/util.go": symSet("helper", "Exported")},
			roles:   map[string]string{"pkg": "pkg does things"},
			want: []Decl{
				{Pkg: "pkg", Path: "pkg/util.go", Kind: "func", Name: "helper", HasTest: true, PkgRole: "pkg does things"},
				{Pkg: "pkg", Path: "pkg/util.go", Kind: "func", Name: "Exported", Exported: true, PkgRole: "pkg does things"},
			},
		},
		"a symbol not in the changed set is excluded": {
			files:   map[string]string{"pkg/util.go": "package pkg\n\nfunc helper() {}\nfunc Exported() {}\n"},
			changed: map[string]map[string]bool{"pkg/util.go": symSet("helper")},
			want: []Decl{
				{Pkg: "pkg", Path: "pkg/util.go", Kind: "func", Name: "helper"},
			},
		},
		"a changed package key emits the package unit": {
			files:   map[string]string{"gantt/gantt.go": "package gantt\n\nfunc F() {}\n"},
			changed: map[string]map[string]bool{"gantt/gantt.go": symSet("package")},
			want: []Decl{
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "package", Name: "gantt"},
			},
		},
		"a changed test file yields no declarations": {
			files:   map[string]string{"pkg/util_test.go": "package pkg\n\nfunc fixture() {}\n"},
			changed: map[string]map[string]bool{"pkg/util_test.go": symSet("fixture")},
			want:    nil,
		},
		"non-Go changed files are ignored": {
			files: map[string]string{
				"README.md":   "# hi\n",
				"pkg/util.go": "package pkg\n\nfunc F() {}\n",
			},
			changed: map[string]map[string]bool{"README.md": symSet("x"), "pkg/util.go": symSet("F")},
			want: []Decl{
				{Pkg: "pkg", Path: "pkg/util.go", Kind: "func", Name: "F", Exported: true},
			},
		},
		"multiple files are returned in path order": {
			files: map[string]string{
				"b/b.go": "package b\n\nfunc B() {}\n",
				"a/a.go": "package a\n\nfunc A() {}\n",
			},
			changed: map[string]map[string]bool{"b/b.go": symSet("B"), "a/a.go": symSet("A")},
			want: []Decl{
				{Pkg: "a", Path: "a/a.go", Kind: "func", Name: "A", Exported: true},
				{Pkg: "b", Path: "b/b.go", Kind: "func", Name: "B", Exported: true},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := VisibilityHints(c.files, c.changed, c.roles)
			if err != nil {
				t.Fatalf("VisibilityHints() error = %v", err)
			}
			if !reflect.DeepEqual(c.want, got) {
				t.Errorf("VisibilityHints() mismatch (-want +got):\n%s", cmp.Diff(c.want, got))
			}
		})
	}
}
