package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestMapRangeSinkChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []MapRangeSink
	}{
		"range over a map param with append is flagged": {
			src: "package p\n\nfunc keys(m map[string]int) []string {\n\tvar out []string\n\tfor k := range m {\n\t\tout = append(out, k)\n\t}\n\treturn out\n}\n",
			want: []MapRangeSink{
				{Pkg: "p", Path: "p.go", Enclosing: "keys", RangeExpr: "m", Sink: "append"},
			},
		},
		"range over a named map type local with append is flagged": {
			src: "package p\n\ntype Reg map[string]int\n\nfunc f() {\n\tvar r Reg\n\tvar out []string\n\tfor k := range r {\n\t\tout = append(out, k)\n\t}\n}\n",
			want: []MapRangeSink{
				{Pkg: "p", Path: "p.go", Enclosing: "f", RangeExpr: "r", Sink: "append"},
			},
		},
		"range over a map with a WriteString sink is flagged": {
			src: "package p\n\nfunc f(m map[string]int, buf B) {\n\tfor k := range m {\n\t\tbuf.WriteString(k)\n\t}\n}\n",
			want: []MapRangeSink{
				{Pkg: "p", Path: "p.go", Enclosing: "f", RangeExpr: "m", Sink: "buf.WriteString"},
			},
		},
		"range over a slice is ok": {
			src:  "package p\n\nfunc f(xs []int) {\n\tvar out []int\n\tfor _, x := range xs {\n\t\tout = append(out, x)\n\t}\n}\n",
			want: nil,
		},
		"range over a map without a sink is ok": {
			src:  "package p\n\nfunc f(m map[string]int) {\n\tfor k := range m {\n\t\t_ = k\n\t}\n}\n",
			want: nil,
		},
		"range over an unclassifiable expression is not reported": {
			src:  "package p\n\nfunc f() {\n\tvar out []int\n\tfor _, x := range compute() {\n\t\tout = append(out, x)\n\t}\n}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := MapRangeSinkChecks("p.go", c.src)
			if err != nil {
				t.Fatalf("MapRangeSinkChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("MapRangeSinkChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
