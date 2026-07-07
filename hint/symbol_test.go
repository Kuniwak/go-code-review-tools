package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSymbolKey(t *testing.T) {
	cases := map[string]struct {
		recv, name string
		want       string
	}{
		"plain function":      {recv: "", name: "Render", want: "Render"},
		"method carries recv": {recv: "Counter", name: "Add", want: "Counter.Add"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := SymbolKey(c.recv, c.name); got != c.want {
				t.Errorf("SymbolKey(%q,%q) = %q, want %q", c.recv, c.name, got, c.want)
			}
		})
	}
}

func TestSymbolDiff(t *testing.T) {
	cases := map[string]struct {
		path          string
		before, after string
		want          []SymbolDelta
	}{
		"changed symbol and a rename": {
			path:   "foo/bar/x.go",
			before: "package bar\n\nfunc Buz() { println(1) }\nfunc Quux() {}\n",
			after:  "package bar\n\nfunc Buz() { println(2) }\nfunc Qux() {}\n",
			want: []SymbolDelta{
				{Sign: "-", Symbol: "foo.bar.Buz"},
				{Sign: "+", Symbol: "foo.bar.Buz"},
				{Sign: "-", Symbol: "foo.bar.Quux"},
				{Sign: "+", Symbol: "foo.bar.Qux"},
			},
		},
		"new file adds package and symbol": {
			path:   "foo/bar/x.go",
			before: "",
			after:  "package bar\n\nfunc F() {}\n",
			want: []SymbolDelta{
				{Sign: "+", Symbol: "foo.bar.F"},
				{Sign: "+", Symbol: "foo.bar"},
			},
		},
		"no changes yields nothing": {
			path:   "foo/bar/x.go",
			before: "package bar\n\nfunc F() {}\n",
			after:  "package bar\n\nfunc F() {}\n",
			want:   nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := SymbolDiff(c.path, c.before, c.after)
			if err != nil {
				t.Fatalf("SymbolDiff() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("SymbolDiff() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestChangedSymbols(t *testing.T) {
	cases := map[string]struct {
		before, after string
		want          map[string]bool
	}{
		"content change flags the symbol": {
			before: "package p\n\nfunc F() int { return 1 }\n",
			after:  "package p\n\nfunc F() int { return 2 }\n",
			want:   map[string]bool{"F": true},
		},
		"reorder only is not flagged": {
			before: "package p\n\nfunc A() {}\nfunc B() {}\n",
			after:  "package p\n\nfunc B() {}\nfunc A() {}\n",
			want:   map[string]bool{},
		},
		"formatting only is not flagged": {
			before: "package p\n\nfunc F() { return }\n",
			after:  "package p\nfunc F(){\nreturn\n}\n",
			want:   map[string]bool{},
		},
		"new symbol is flagged": {
			before: "package p\n\nfunc A() {}\n",
			after:  "package p\n\nfunc A() {}\nfunc B() {}\n",
			want:   map[string]bool{"B": true},
		},
		"deleted symbol is not reported": {
			before: "package p\n\nfunc A() {}\nfunc H() {}\n",
			after:  "package p\n\nfunc A() {}\n",
			want:   map[string]bool{},
		},
		"new file flags the package and every symbol": {
			before: "",
			after:  "package p\n\nfunc F() {}\n",
			want:   map[string]bool{"package": true, "F": true},
		},
		"method key includes the receiver": {
			before: "package p\n\ntype C struct{}\n\nfunc (c *C) Do() { println(1) }\n",
			after:  "package p\n\ntype C struct{}\n\nfunc (c *C) Do() { println(2) }\n",
			want:   map[string]bool{"C.Do": true},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ChangedSymbols(c.before, c.after)
			if err != nil {
				t.Fatalf("ChangedSymbols() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("ChangedSymbols() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
