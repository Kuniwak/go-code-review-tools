package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSortComparatorChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []SortComparator
	}{
		"sort.Slice with an inline closure is flagged": {
			src: "package p\n\nimport \"sort\"\n\nfunc order(xs []X) {\n\tsort.Slice(xs, func(i, j int) bool {\n\t\treturn xs[i].ID < xs[j].ID\n\t})\n}\n",
			want: []SortComparator{
				{Pkg: "p", Path: "p.go", Enclosing: "order", Call: "sort.Slice", Comparator: "return xs[i].ID < xs[j].ID"},
			},
		},
		"slices.SortFunc with an inline closure is flagged": {
			src: "package p\n\nimport \"slices\"\n\nfunc order(xs []X) {\n\tslices.SortFunc(xs, func(a, b X) int {\n\t\treturn a.ID - b.ID\n\t})\n}\n",
			want: []SortComparator{
				{Pkg: "p", Path: "p.go", Enclosing: "order", Call: "slices.SortFunc", Comparator: "return a.ID - b.ID"},
			},
		},
		"sort.Slice with a named comparator is ok": {
			src:  "package p\n\nimport \"sort\"\n\nfunc order(xs []X) {\n\tsort.Slice(xs, less)\n}\n",
			want: nil,
		},
		"a non-sort call with a closure is ok": {
			src:  "package p\n\nfunc order(xs []X) {\n\tmapEach(xs, func(x X) {})\n}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := SortComparatorChecks("p.go", c.src)
			if err != nil {
				t.Fatalf("SortComparatorChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("SortComparatorChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
