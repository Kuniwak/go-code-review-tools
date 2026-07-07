package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestMustHelperChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []MustHelper
	}{
		"unexported mustXxx helper is flagged": {
			src: "package p\n\nfunc mustParse(t *testing.T, s string) X { return X{} }\n",
			want: []MustHelper{
				{Pkg: "p", Path: "p_test.go", Name: "mustParse"},
			},
		},
		"exported MustXxx is not a test helper smell": {
			src:  "package p\n\nfunc MustParse(s string) X { return X{} }\n",
			want: nil,
		},
		"must without a camelCase boundary is ignored": {
			src:  "package p\n\nfunc muster() {}\n",
			want: nil,
		},
		"a mustXxx method is not a top-level helper": {
			src:  "package p\n\ntype B struct{}\n\nfunc (b B) mustDo() {}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := MustHelperChecks("p_test.go", c.src)
			if err != nil {
				t.Fatalf("MustHelperChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("MustHelperChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMustHelperHints(t *testing.T) {
	files := map[string]string{
		"a/a_test.go": "package a\n\nfunc mustBuild(t *testing.T) X { return X{} }\n\nfunc mustUntouched(t *testing.T) Y { return Y{} }\n",
		"a/a.go":      "package a\n\nfunc mustProd() {}\n",
	}
	// Only mustBuild (in a test file) changed; the production mustProd and the
	// untouched helper are excluded.
	changed := map[string]map[string]bool{
		"a/a_test.go": symSet("mustBuild"),
		"a/a.go":      symSet("mustProd"),
	}

	got, err := MustHelperHints(files, changed)
	if err != nil {
		t.Fatalf("MustHelperHints() error = %v", err)
	}
	want := []MustHelper{
		{Pkg: "a", Path: "a/a_test.go", Name: "mustBuild"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("MustHelperHints() mismatch (-want +got):\n%s", diff)
	}
}
