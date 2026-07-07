package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestPrinterFragments(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []PrinterFragmentSite
	}{
		"leading syntax before a verb is a fragment": {
			src: "package p\n\nfunc f(n string) string { return fmt.Sprintf(\"CREATE TABLE %s\", n) }\n",
			want: []PrinterFragmentSite{
				{Pkg: "p", Path: "p.go", Fragment: "CREATE TABLE"},
			},
		},
		"a literal starting with a verb has no fragment": {
			src:  "package p\n\nfunc f(n string) string { return fmt.Sprintf(\"%s\", n) }\n",
			want: nil,
		},
		"a short literal is below the fragment threshold": {
			src:  "package p\n\nfunc f(buf B) { buf.WriteString(\"ab\") }\n",
			want: nil,
		},
		"a long WriteString literal is a fragment": {
			src: "package p\n\nfunc f(buf B) { buf.WriteString(\"definition\") }\n",
			want: []PrinterFragmentSite{
				{Pkg: "p", Path: "p.go", Fragment: "definition"},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := PrinterFragments("p.go", c.src)
			if err != nil {
				t.Fatalf("PrinterFragments() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("PrinterFragments() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPrinterDupHints(t *testing.T) {
	files := map[string]string{
		"a/a.go": "package a\n\nfunc f(n string) string { return fmt.Sprintf(\"CREATE TABLE %s\", n) }\n",
		"a/b.go": "package a\n\nfunc g(n, c string) string { return fmt.Sprintf(\"CREATE TABLE %s (%s)\", n, c) }\n",
		"a/c.go": "package a\n\nfunc h(n string) string { return fmt.Sprintf(\"DROP TABLE %s\", n) }\n",
	}
	changed := map[string]map[string]bool{
		"a/a.go": symSet("f"),
		"a/b.go": symSet("g"),
		"a/c.go": symSet("h"),
	}

	got, err := PrinterDupHints(files, changed)
	if err != nil {
		t.Fatalf("PrinterDupHints() error = %v", err)
	}
	// "CREATE TABLE" appears in two files → flagged; "DROP TABLE" once → not.
	want := []PrinterDup{
		{Pkg: "a", Fragment: "CREATE TABLE", Count: 2, Paths: []string{"a/a.go", "a/b.go"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("PrinterDupHints() mismatch (-want +got):\n%s", diff)
	}
}
