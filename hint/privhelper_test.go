package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestPrivateHelperChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []PrivateHelper
	}{
		"unexported helper in a test file is flagged": {
			src: "package p\n\nfunc parse(path string) Foo { return Foo{} }\n",
			want: []PrivateHelper{
				{Pkg: "p", Path: "p_test.go", Name: "parse"},
			},
		},
		"exported function is not a private helper": {
			src:  "package p\n\nfunc TestFoo(t *testing.T) {}\n",
			want: nil,
		},
		"a method is not a top-level helper": {
			src:  "package p\n\ntype B struct{}\n\nfunc (b B) build() X { return X{} }\n",
			want: nil,
		},
		"mustXxx helper is left to must-helpers-shared": {
			src:  "package p\n\nfunc mustParse(t *testing.T, s string) X { return X{} }\n",
			want: nil,
		},
		"init cannot be promoted and is ignored": {
			src:  "package p\n\nfunc init() {}\n",
			want: nil,
		},
		"blank identifier cannot be promoted and is ignored": {
			src:  "package p\n\nfunc _() {}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := PrivateHelperChecks("p_test.go", c.src)
			if err != nil {
				t.Fatalf("PrivateHelperChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("PrivateHelperChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPrivateHelperChecksErrorsOnUnparsableSource(t *testing.T) {
	if _, err := PrivateHelperChecks("p_test.go", "package p\n\nfunc ("); err == nil {
		t.Fatal("PrivateHelperChecks() error = nil, want error for unparsable source")
	}
}

func TestPrivateHelperHints(t *testing.T) {
	files := map[string]string{
		"a/a_test.go": "package a\n\nfunc parse(path string) X { return X{} }\n\nfunc untouched(path string) Y { return Y{} }\n",
		"a/a.go":      "package a\n\nfunc prodHelper() {}\n",
	}
	// Only parse (in a test file) changed; the untouched helper is excluded, and
	// the changed production prodHelper is visibility-placement's business.
	changed := map[string]map[string]bool{
		"a/a_test.go": symSet("parse"),
		"a/a.go":      symSet("prodHelper"),
	}

	got, err := PrivateHelperHints(files, changed)
	if err != nil {
		t.Fatalf("PrivateHelperHints() error = %v", err)
	}
	want := []PrivateHelper{
		{Pkg: "a", Path: "a/a_test.go", Name: "parse"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("PrivateHelperHints() mismatch (-want +got):\n%s", diff)
	}
}
