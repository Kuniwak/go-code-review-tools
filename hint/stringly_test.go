package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestStringlyChecks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want []StringlyDomain
	}{
		"switch over a plain string param with two literal cases is flagged": {
			src: "package p\n\nfunc route(mode string) {\n\tswitch mode {\n\tcase \"a\":\n\tcase \"b\":\n\t}\n}\n",
			want: []StringlyDomain{
				{Pkg: "p", Path: "p.go", Enclosing: "route", Shape: "switch", Expr: "mode", Values: []string{"a", "b"}},
			},
		},
		"switch over a named-type param is ok": {
			src:  "package p\n\ntype Mode string\n\nfunc route(mode Mode) {\n\tswitch mode {\n\tcase \"a\":\n\tcase \"b\":\n\t}\n}\n",
			want: nil,
		},
		"switch with a single literal case is ok": {
			src:  "package p\n\nfunc route(mode string) {\n\tswitch mode {\n\tcase \"a\":\n\t}\n}\n",
			want: nil,
		},
		"switch over a plain string receiver field is flagged": {
			src: "package p\n\ntype C struct{ mode string }\n\nfunc (c C) route() {\n\tswitch c.mode {\n\tcase \"a\":\n\tcase \"b\":\n\t}\n}\n",
			want: []StringlyDomain{
				{Pkg: "p", Path: "p.go", Enclosing: "C.route", Shape: "switch", Expr: "c.mode", Values: []string{"a", "b"}},
			},
		},
		"switch over a named-type receiver field is ok": {
			src:  "package p\n\ntype Mode string\n\ntype C struct{ mode Mode }\n\nfunc (c C) route() {\n\tswitch c.mode {\n\tcase \"a\":\n\tcase \"b\":\n\t}\n}\n",
			want: nil,
		},
		"untyped string const group of two is flagged": {
			src: "package p\n\nconst (\n\tModeA = \"a\"\n\tModeB = \"b\"\n)\n",
			want: []StringlyDomain{
				{Pkg: "p", Path: "p.go", Enclosing: "ModeA", Shape: "const-group", Expr: "ModeA, ModeB", Values: []string{"a", "b"}, Names: []string{"ModeA", "ModeB"}},
			},
		},
		"typed const group is ok": {
			src:  "package p\n\ntype Mode string\n\nconst (\n\tModeA Mode = \"a\"\n\tModeB Mode = \"b\"\n)\n",
			want: nil,
		},
		"single untyped const is ok": {
			src:  "package p\n\nconst ModeA = \"a\"\n",
			want: nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := StringlyChecks("p.go", c.src)
			if err != nil {
				t.Fatalf("StringlyChecks() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("StringlyChecks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestStringlyHints(t *testing.T) {
	files := map[string]string{
		// A const group scoped by any changed member, and a switch scoped by its func.
		"a/a.go": "package a\n\nconst (\n\tModeA = \"a\"\n\tModeB = \"b\"\n)\n\nfunc Untouched(mode string) {\n\tswitch mode {\n\tcase \"x\":\n\tcase \"y\":\n\t}\n}\n",
	}
	// Only ModeB (a group member) changed; the switch's func is untouched.
	changed := map[string]map[string]bool{"a/a.go": symSet("ModeB")}

	got, err := StringlyHints(files, changed)
	if err != nil {
		t.Fatalf("StringlyHints() error = %v", err)
	}
	want := []StringlyDomain{
		{Pkg: "a", Path: "a/a.go", Enclosing: "ModeA", Shape: "const-group", Expr: "ModeA, ModeB", Values: []string{"a", "b"}, Names: []string{"ModeA", "ModeB"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("StringlyHints() mismatch (-want +got):\n%s", diff)
	}
}
