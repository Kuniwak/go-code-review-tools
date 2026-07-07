package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestDefaultComparisonSites(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []DefaultComparisonSite
	}{
		"empty-string comparison is a site": {
			src: "package p\n\nfunc f(s string) bool { return s == \"\" }\n",
			want: []DefaultComparisonSite{
				{Pkg: "p", Path: "p.go", Expr: "s", Literal: "\"\""},
			},
		},
		"zero comparison is a site": {
			src: "package p\n\nfunc f(n int) bool { return n != 0 }\n",
			want: []DefaultComparisonSite{
				{Pkg: "p", Path: "p.go", Expr: "n", Literal: "0"},
			},
		},
		"selector against empty string, literal on the left": {
			src: "package p\n\nfunc f(x X) bool { return \"\" == x.Name }\n",
			want: []DefaultComparisonSite{
				{Pkg: "p", Path: "p.go", Expr: "x.Name", Literal: "\"\""},
			},
		},
		"nil comparison is not a site": {
			src:  "package p\n\nfunc f(x *X) bool { return x != nil }\n",
			want: nil,
		},
		"comparison of two expressions is not a site": {
			src:  "package p\n\nfunc f(a, b int) bool { return a == b }\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := DefaultComparisonSites("p.go", c.src)
			if err != nil {
				t.Fatalf("DefaultComparisonSites() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("DefaultComparisonSites() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDefaultComparisonHints(t *testing.T) {
	files := map[string]string{
		"a/a.go": "package a\n\nfunc f(s string) bool {\n\tif s == \"\" {\n\t\treturn true\n\t}\n\treturn false\n}\n",
		"a/b.go": "package a\n\nfunc g(s string) bool {\n\treturn s != \"\"\n}\n",
		"a/c.go": "package a\n\nfunc h(n int) bool {\n\treturn n == 0\n}\n",
	}
	changed := map[string]map[string]bool{
		"a/a.go": symSet("f"),
		"a/b.go": symSet("g"),
		"a/c.go": symSet("h"),
	}

	got, err := DefaultComparisonHints(files, changed)
	if err != nil {
		t.Fatalf("DefaultComparisonHints() error = %v", err)
	}
	// s == "" appears in two files → flagged; n == 0 appears once → not flagged.
	want := []DefaultComparison{
		{Pkg: "a", Expr: "s", Literal: "\"\"", Count: 2, Paths: []string{"a/a.go", "a/b.go"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("DefaultComparisonHints() mismatch (-want +got):\n%s", diff)
	}
}
