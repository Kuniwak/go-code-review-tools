package cmd

import (
	"testing"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/version"
	"github.com/google/go-cmp/cmp"
)

func TestMainCommandVersion(t *testing.T) {
	for _, f := range []string{"-v", "-version", "--version"} {
		t.Run(f, func(t *testing.T) {
			spy := cli.SpyProcInout()
			if exit := MainCommandByArgs([]string{f}, spy.NewProcInout()); exit != 0 {
				t.Log(spy.Stderr.String())
				t.Errorf("exitStatus = %d, want 0", exit)
			}
			if want := version.Version + "\n"; spy.Stdout.String() != want {
				t.Error(cmp.Diff(want, spy.Stdout.String()))
			}
		})
	}
}

func TestMainCommandHelp(t *testing.T) {
	for _, f := range []string{"-h", "-help", "--help"} {
		t.Run(f, func(t *testing.T) {
			spy := cli.SpyProcInout()
			if exit := MainCommandByArgs([]string{f}, spy.NewProcInout()); exit != 0 {
				t.Log(spy.Stderr.String())
				t.Errorf("exitStatus = %d, want 0", exit)
			}
		})
	}
}

func TestParseOptions(t *testing.T) {
	cases := map[string]struct {
		args       []string
		wantErr    bool
		wantHeader bool
	}{
		"missing range":           {args: nil, wantErr: true},
		"unknown rule":            {args: []string{"-rule", "r9", "HEAD^...HEAD"}, wantErr: true},
		"unknown format":          {args: []string{"-format", "yaml", "HEAD^...HEAD"}, wantErr: true},
		"old prompt format":       {args: []string{"-format", "prompt", "HEAD^...HEAD"}, wantErr: true},
		"tsv with all rules ok":   {args: []string{"-format", "tsv", "-rule", "all", "HEAD^...HEAD"}, wantErr: false, wantHeader: true},
		"old -H rejected":         {args: []string{"-H", "HEAD^...HEAD"}, wantErr: true},
		"old -header rejected":    {args: []string{"-header", "HEAD^...HEAD"}, wantErr: true},
		"markdown with all ok":    {args: []string{"-format", "markdown", "-rule", "all", "HEAD^...HEAD"}, wantErr: false, wantHeader: true},
		"tsv with alias rule ok":  {args: []string{"-format", "tsv", "-rule", "r1", "HEAD^...HEAD"}, wantErr: false, wantHeader: true},
		"tsv with canonical rule": {args: []string{"-format", "tsv", "-rule", "nil-fallback", "HEAD^...HEAD"}, wantErr: false, wantHeader: true},
		"defaults ok":             {args: []string{"origin/master...HEAD"}, wantErr: false, wantHeader: true},
		"tree with treeish ok":    {args: []string{"-tree", "HEAD"}, wantErr: false, wantHeader: true},
		"tree no arg ok":          {args: []string{"-tree"}, wantErr: false, wantHeader: true},
		"tree too many args":      {args: []string{"-tree", "a", "b"}, wantErr: true},
		"tree tsv all ok":         {args: []string{"-tree", "-format", "tsv", "-rule", "all", "HEAD"}, wantErr: false, wantHeader: true},
		"-no-header omits it":     {args: []string{"-format", "tsv", "-no-header", "HEAD^...HEAD"}, wantErr: false, wantHeader: false},
		"--no-header omits it":    {args: []string{"-format", "tsv", "--no-header", "HEAD^...HEAD"}, wantErr: false, wantHeader: false},
		"old -commit rejected":    {args: []string{"-commit", "HEAD"}, wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			spy := cli.SpyProcInout()
			opts, err := ParseOptions(c.args, spy.NewProcInout())
			if (err != nil) != c.wantErr {
				t.Fatalf("ParseOptions(%v) error = %v, wantErr %v", c.args, err, c.wantErr)
			}
			if err == nil && opts.Header != c.wantHeader {
				t.Errorf("ParseOptions(%v).Header = %v, want %v", c.args, opts.Header, c.wantHeader)
			}
		})
	}
}

func TestParseOptionsTree(t *testing.T) {
	cases := map[string]struct {
		args        []string
		wantTree    bool
		wantTreeish string
		wantRange   string
	}{
		"tree with treeish":  {args: []string{"-tree", "v1.0"}, wantTree: true, wantTreeish: "v1.0"},
		"tree defaults HEAD": {args: []string{"-tree"}, wantTree: true, wantTreeish: "HEAD"},
		"range mode":         {args: []string{"origin/master...HEAD"}, wantTree: false, wantRange: "origin/master...HEAD"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			spy := cli.SpyProcInout()
			opts, err := ParseOptions(c.args, spy.NewProcInout())
			if err != nil {
				t.Fatalf("ParseOptions(%v) error = %v", c.args, err)
			}
			if opts.Tree != c.wantTree || opts.Treeish != c.wantTreeish || opts.Range != c.wantRange {
				t.Errorf("ParseOptions(%v) = {Tree:%v Treeish:%q Range:%q}, want {Tree:%v Treeish:%q Range:%q}",
					c.args, opts.Tree, opts.Treeish, opts.Range, c.wantTree, c.wantTreeish, c.wantRange)
			}
		})
	}
}
