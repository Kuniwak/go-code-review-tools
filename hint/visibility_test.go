package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestTopLevelDecls(t *testing.T) {
	cases := map[string]struct {
		path string
		src  string
		want []Decl
	}{
		"package, funcs, method, type, const and var in source order": {
			path: "gantt/gantt.go",
			src: "// Package gantt renders charts.\npackage gantt\n\n" +
				"func shortenSessionID(id string) string { return id }\n\n" +
				"func Render() {}\n\n" +
				"func (c *Chart) Draw() {}\n\n" +
				"// pendingToolUse tracks a call.\ntype pendingToolUse struct{ tool string }\n\n" +
				"const EnvSocket = \"X\"\n\n" +
				"var update = false\n",
			want: []Decl{
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "package", Name: "gantt", Doc: "Package gantt renders charts."},
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "func", Name: "shortenSessionID"},
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "func", Name: "Render", Exported: true},
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "method", Recv: "Chart", Name: "Draw", Exported: true},
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "type", Name: "pendingToolUse", Doc: "pendingToolUse tracks a call."},
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "const", Name: "EnvSocket", Exported: true},
				{Pkg: "gantt", Path: "gantt/gantt.go", Kind: "var", Name: "update"},
			},
		},
		"path under tools cmd sets InCmd and UnderTools": {
			path: "tools/ccanalytics/cmd/options.go",
			src:  "package cmd\n\nfunc parseOptionalDate(s string) error { return nil }\n",
			want: []Decl{
				{Pkg: "cmd", Path: "tools/ccanalytics/cmd/options.go", InCmd: true, UnderTools: true, Kind: "package", Name: "cmd"},
				{Pkg: "cmd", Path: "tools/ccanalytics/cmd/options.go", InCmd: true, UnderTools: true, Kind: "func", Name: "parseOptionalDate"},
			},
		},
		"grouped const doc is not applied to each name": {
			path: "cmd/main.go",
			src:  "package main\n\nconst (\n\t// cmdHelp is the help command.\n\tcmdHelp   = \"/help\"\n\tcmdGiveup = \"/giveup\"\n)\n",
			want: []Decl{
				{Pkg: "main", Path: "cmd/main.go", InCmd: true, Kind: "package", Name: "main"},
				{Pkg: "main", Path: "cmd/main.go", InCmd: true, Kind: "const", Name: "cmdHelp", Doc: "cmdHelp is the help command."},
				{Pkg: "main", Path: "cmd/main.go", InCmd: true, Kind: "const", Name: "cmdGiveup"},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := TopLevelDecls(c.path, c.src)
			if err != nil {
				t.Fatalf("TopLevelDecls() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("TopLevelDecls() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
