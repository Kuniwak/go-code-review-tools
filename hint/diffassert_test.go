package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestDiffAssertChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []DiffAssert
	}{
		"Diff result in the if init is flagged": {
			src: "package p\n\nfunc TestF(t *testing.T) {\n\tif diff := cmp.Diff(want, got); diff != \"\" {\n\t\tt.Error(diff)\n\t}\n}\n",
			want: []DiffAssert{
				{Pkg: "p", Path: "p_test.go", TestFunc: "TestF", Cond: "diff := cmp.Diff(want, got); diff != \"\""},
			},
		},
		"Diff call directly in the condition is flagged": {
			src: "package p\n\nfunc TestF(t *testing.T) {\n\tif cmp.Diff(a, b) != \"\" {\n\t\tt.Fail()\n\t}\n}\n",
			want: []DiffAssert{
				{Pkg: "p", Path: "p_test.go", TestFunc: "TestF", Cond: "cmp.Diff(a, b) != \"\""},
			},
		},
		"Diff only in the branch body is ok": {
			src:  "package p\n\nfunc TestF(t *testing.T) {\n\tif want != got {\n\t\tt.Error(cmp.Diff(want, got))\n\t}\n}\n",
			want: nil,
		},
		"an if without a Diff call is ok": {
			src:  "package p\n\nfunc TestF(t *testing.T) {\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := DiffAssertChecks("p_test.go", c.src)
			if err != nil {
				t.Fatalf("DiffAssertChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("DiffAssertChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
