package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestNilChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []NilCheck
	}{
		"func-typed parameter nil check with default is flagged": {
			src: "package p\n\nfunc New(now func() int) {\n\tif now == nil {\n\t\tnow = def\n\t}\n}\n",
			want: []NilCheck{
				{Pkg: "p", Path: "p.go", Enclosing: "New", Expr: "now", Kind: "func", Origin: "param", Cmp: "==", Detail: "now = def"},
			},
		},
		"pointer parameter nil fallback is flagged": {
			src: "package p\n\nimport \"log/slog\"\n\nfunc F(logger *slog.Logger) {\n\tif logger == nil {\n\t\tlogger = slog.Default()\n\t}\n}\n",
			want: []NilCheck{
				{Pkg: "p", Path: "p.go", Enclosing: "F", Expr: "logger", Kind: "pointer", Origin: "param", Cmp: "==", Detail: "logger = slog.Default()"},
			},
		},
		"receiver field of interface type is flagged": {
			src: "package p\n\ntype Sub interface{ Do() }\n\ntype C struct{ sub Sub }\n\nfunc (c *C) Run() {\n\tif c.sub != nil {\n\t\tc.sub.Do()\n\t}\n}\n",
			want: []NilCheck{
				{Pkg: "p", Path: "p.go", Enclosing: "C.Run", Expr: "c.sub", Kind: "interface", Origin: "field", Cmp: "!=", Detail: "c.sub.Do()"},
			},
		},
		"error parameter is not flagged": {
			src:  "package p\n\nfunc F(err error) {\n\tif err != nil {\n\t\treturn\n\t}\n}\n",
			want: nil,
		},
		"local err from assignment is not flagged": {
			src:  "package p\n\nfunc F() {\n\tx, err := g()\n\tif err != nil {\n\t\treturn\n\t}\n\t_ = x\n}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := NilChecks("p.go", c.src)
			if err != nil {
				t.Fatalf("NilChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("NilChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
