package cmd

import (
	"encoding/csv"
	"reflect"
	"strings"
	"testing"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/hint"
	"github.com/coincheckjp/go-cli-review-tools/version"
	"github.com/google/go-cmp/cmp"
)

func TestMainCommandVersion(t *testing.T) {
	spy := cli.SpyProcInout()
	if exit := MainCommandByArgs([]string{"-v"}, spy.NewProcInout()); exit != 0 {
		t.Log(spy.Stderr.String())
		t.Errorf("exitStatus = %d, want 0", exit)
	}
	if want := version.Version + "\n"; spy.Stdout.String() != want {
		t.Error(cmp.Diff(want, spy.Stdout.String()))
	}
}

func TestParseOptions(t *testing.T) {
	cases := map[string]struct {
		args    []string
		want    *Options
		wantErr bool
	}{
		"defaults":          {args: nil, want: &Options{Format: hint.FormatMarkdown, Header: true}},
		"tsv":               {args: []string{"-format", "tsv"}, want: &Options{Format: hint.FormatTSV, Header: true}},
		"markdown":          {args: []string{"-format", "markdown"}, want: &Options{Format: hint.FormatMarkdown, Header: true}},
		"principle":         {args: []string{"-principle"}, want: &Options{Format: hint.FormatMarkdown, Header: true, Principle: true}},
		"no-header":         {args: []string{"-format", "tsv", "-no-header"}, want: &Options{Format: hint.FormatTSV, Header: false}},
		"unknown format":    {args: []string{"-format", "yaml"}, wantErr: true},
		"positional arg":    {args: []string{"extra"}, wantErr: true},
		"old -H is unknown": {args: []string{"-H"}, wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			spy := cli.SpyProcInout()
			got, err := ParseOptions(c.args, spy.NewProcInout())
			if (err != nil) != c.wantErr {
				t.Fatalf("ParseOptions(%v) error = %v, wantErr %v", c.args, err, c.wantErr)
			}
			if c.wantErr {
				return
			}
			got.CommonOptions = nil
			if !reflect.DeepEqual(c.want, got) {
				t.Errorf("ParseOptions(%v) mismatch (-want +got):\n%s", c.args, cmp.Diff(c.want, got))
			}
		})
	}
}

func TestMainCommandTSV(t *testing.T) {
	header := []string{"rule_id", "description"}
	rules := hint.RuleTSVRecords(hint.RuleRecords(false))
	withPrinciples := hint.RuleTSVRecords(hint.RuleRecords(true))
	cases := map[string]struct {
		args []string
		want [][]string
	}{
		"header by default": {args: []string{"-format", "tsv"}, want: append([][]string{header}, rules...)},
		"no header":         {args: []string{"-format", "tsv", "-no-header"}, want: rules},
		"with principles":   {args: []string{"-format", "tsv", "-principle"}, want: append([][]string{header}, withPrinciples...)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			spy := cli.SpyProcInout()
			if exit := MainCommandByArgs(c.args, spy.NewProcInout()); exit != 0 {
				t.Fatalf("exitStatus = %d, want 0: %s", exit, spy.Stderr.String())
			}
			r := csv.NewReader(strings.NewReader(spy.Stdout.String()))
			r.Comma = '\t'
			got, err := r.ReadAll()
			if err != nil {
				t.Fatalf("parse TSV: %v", err)
			}
			if !reflect.DeepEqual(c.want, got) {
				t.Errorf("TSV mismatch (-want +got):\n%s", cmp.Diff(c.want, got))
			}
		})
	}
}

func TestMainCommandMarkdown(t *testing.T) {
	spy := cli.SpyProcInout()
	if exit := MainCommandByArgs(nil, spy.NewProcInout()); exit != 0 {
		t.Fatalf("exitStatus = %d, want 0: %s", exit, spy.Stderr.String())
	}
	if want := "# visibility-placement\n" + hint.VisibilityIntent + "\n\n"; !strings.HasPrefix(spy.Stdout.String(), want) {
		t.Errorf("markdown does not start with %q:\n%s", want, spy.Stdout.String())
	}
}
