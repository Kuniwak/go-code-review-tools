package cmd

import (
	"testing"

	"github.com/coincheckjp/go-cli-review-tools/cli"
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

func TestParseOptionsRequiresRange(t *testing.T) {
	spy := cli.SpyProcInout()
	if _, err := ParseOptions(nil, spy.NewProcInout()); err == nil {
		t.Fatal("ParseOptions() error = nil, want error for missing range")
	}
}
