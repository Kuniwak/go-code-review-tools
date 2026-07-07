package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestFactDupChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []FactDup
	}{
		"map assignment keyed by the value's own field is flagged": {
			src: "package p\n\nfunc index(xs []X) {\n\tm := map[string]X{}\n\tfor _, x := range xs {\n\t\tm[x.ID] = x\n\t}\n}\n",
			want: []FactDup{
				{Pkg: "p", Path: "p.go", Enclosing: "index", Map: "m", Key: "x.ID", Value: "x"},
			},
		},
		"map assignment keyed by another variable's field is ok": {
			src:  "package p\n\nfunc f(x, y X) {\n\tm := map[string]X{}\n\tm[y.ID] = x\n}\n",
			want: nil,
		},
		"composite literal keyed by the value's own field is flagged": {
			src: "package p\n\nfunc f(a X) {\n\t_ = map[string]X{a.ID: a}\n}\n",
			want: []FactDup{
				{Pkg: "p", Path: "p.go", Enclosing: "f", Map: "map[string]X", Key: "a.ID", Value: "a"},
			},
		},
		"composite literal keyed by another value's field is ok": {
			src:  "package p\n\nfunc f(a, b X) {\n\t_ = map[string]X{a.ID: b}\n}\n",
			want: nil,
		},
		"package-level var composite literal is scoped to the var": {
			src: "package p\n\nvar reg = map[string]E{e.ID: e}\n",
			want: []FactDup{
				{Pkg: "p", Path: "p.go", Enclosing: "reg", Map: "map[string]E", Key: "e.ID", Value: "e"},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := FactDupChecks("p.go", c.src)
			if err != nil {
				t.Fatalf("FactDupChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("FactDupChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFactDupHints(t *testing.T) {
	files := map[string]string{
		"a/a.go": "package a\n\nfunc Index(x X) {\n\tm := map[string]X{}\n\tm[x.ID] = x\n}\n\nfunc Untouched(y Y) {\n\tn := map[string]Y{}\n\tn[y.ID] = y\n}\n",
	}
	// Only Index is in the changed set; Untouched is present but not changed.
	changed := map[string]map[string]bool{"a/a.go": symSet("Index")}

	got, err := FactDupHints(files, changed)
	if err != nil {
		t.Fatalf("FactDupHints() error = %v", err)
	}
	want := []FactDup{
		{Pkg: "a", Path: "a/a.go", Enclosing: "Index", Map: "m", Key: "x.ID", Value: "x"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("FactDupHints() mismatch (-want +got):\n%s", diff)
	}
}
