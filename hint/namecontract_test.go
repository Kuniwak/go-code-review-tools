package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestContractChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []ContractMismatch
	}{
		"Must returning error is flagged": {
			src:  "package p\n\nfunc MustParse(s string) (int, error) { return 0, nil }\n",
			want: []ContractMismatch{{Pkg: "p", Path: "p.go", Symbol: "MustParse", Family: "Must*", Got: "(int, error)", Want: wantMustNoError}},
		},
		"Must without error is ok": {
			src:  "package p\n\nfunc MustParse(s string) int { return 0 }\n",
			want: nil,
		},
		"unexported must is ignored": {
			src:  "package p\n\nfunc mustParse(s string) error { return nil }\n",
			want: nil,
		},
		"Write function without io.Writer first arg is flagged": {
			src:  "package p\n\nfunc WriteReport(x int) {}\n",
			want: []ContractMismatch{{Pkg: "p", Path: "p.go", Symbol: "WriteReport", Family: "Write*", Got: "int", Want: wantWriterFirst}},
		},
		"Write function with no args is flagged": {
			src:  "package p\n\nfunc WriteReport() {}\n",
			want: []ContractMismatch{{Pkg: "p", Path: "p.go", Symbol: "WriteReport", Family: "Write*", Got: "(引数なし)", Want: wantWriterFirst}},
		},
		"Write function with io.Writer first arg is ok": {
			src:  "package p\n\nimport \"io\"\n\nfunc WriteReport(w io.Writer, x int) {}\n",
			want: nil,
		},
		"Write method is not a Write* function": {
			src:  "package p\n\ntype E struct{}\n\nfunc (e E) WriteReport(x int) {}\n",
			want: nil,
		},
		"Is function returning non-bool is flagged": {
			src:  "package p\n\nfunc IsReady() int { return 0 }\n",
			want: []ContractMismatch{{Pkg: "p", Path: "p.go", Symbol: "IsReady", Family: "Is*/Has*", Got: "(int)", Want: wantBoolResult}},
		},
		"Has method returning bool is ok": {
			src:  "package p\n\ntype S struct{}\n\nfunc (s S) HasItems() bool { return false }\n",
			want: nil,
		},
		"Island is not an Is* name": {
			src:  "package p\n\nfunc Island() int { return 0 }\n",
			want: nil,
		},
		"String function returning no string is flagged": {
			src:  "package p\n\nfunc StatusString(code int) int { return 0 }\n",
			want: []ContractMismatch{{Pkg: "p", Path: "p.go", Symbol: "StatusString", Family: "*String", Got: "(int)", Want: wantStringResult}},
		},
		"String function returning string is ok": {
			src:  "package p\n\nfunc GoString() string { return \"\" }\n",
			want: nil,
		},
		"WriteString taking a string is not flagged by *String": {
			src:  "package p\n\nimport \"io\"\n\nfunc WriteString(w io.Writer, s string) {}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ContractChecks("p.go", c.src)
			if err != nil {
				t.Fatalf("ContractChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("ContractChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestContractHints(t *testing.T) {
	files := map[string]string{
		"b/b.go": "package b\n\nfunc MustParse() error { return nil }\n\nfunc MustBuild() error { return nil }\n",
		"a/a.go": "package a\n\nfunc IsReady() int { return 0 }\n",
	}
	// Only MustParse and IsReady are in the changed set; MustBuild is present but
	// untouched, and test files are never scanned.
	changed := map[string]map[string]bool{
		"b/b.go": symSet("MustParse"),
		"a/a.go": symSet("IsReady"),
	}

	got, err := ContractHints(files, changed)
	if err != nil {
		t.Fatalf("ContractHints() error = %v", err)
	}
	want := []ContractMismatch{
		{Pkg: "a", Path: "a/a.go", Symbol: "IsReady", Family: "Is*/Has*", Got: "(int)", Want: wantBoolResult},
		{Pkg: "b", Path: "b/b.go", Symbol: "MustParse", Family: "Must*", Got: "(error)", Want: wantMustNoError},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ContractHints() mismatch (-want +got):\n%s", diff)
	}
}
