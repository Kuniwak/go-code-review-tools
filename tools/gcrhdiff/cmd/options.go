package cmd

import (
	"errors"
	"flag"
	"fmt"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/tools"
)

// Options holds the validated gcrhdiff options. Range is the git range to
// compare; Dir is the git working directory.
type Options struct {
	CommonOptions *tools.CommonOptions
	Range         string
	Dir           string
}

func ParseOptions(args []string, inout *cli.ProcInout) (*Options, error) {
	flags := flag.NewFlagSet("gcrhdiff", flag.ContinueOnError)
	flags.SetOutput(inout.Stderr)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: gcrhdiff [options] <range>")
		fmt.Fprintln(flags.Output(), "Debug: print the Go AST-level symbol diff for a git range. A '-' line is a")
		fmt.Fprintln(flags.Output(), "symbol present before (removed or changed); a '+' line is one present after")
		fmt.Fprintln(flags.Output(), "(added or changed). Formatting and reordering are ignored — only content.")
		fmt.Fprintln(flags.Output(), "\nOptions")
		flags.PrintDefaults()
		fmt.Fprintf(flags.Output(), `
Example
  $ gcrhdiff HEAD^...HEAD
  - foo.bar.Quux
  + foo.bar.Qux
`)
	}

	var commonRawOptions tools.CommonRawOptions
	tools.DeclareCommonOptions(flags, &commonRawOptions)

	var dir string
	flags.StringVar(&dir, "C", ".", "run git in this directory")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return &Options{CommonOptions: &tools.CommonOptions{Help: true}}, nil
		}
		return nil, fmt.Errorf("cmd.ParseOptions: %w", err)
	}

	commonOptions, err := tools.ValidateCommonOptions(&commonRawOptions)
	if err != nil {
		return nil, fmt.Errorf("cmd.ParseOptions: %w", err)
	}
	if commonOptions.Version {
		return &Options{CommonOptions: commonOptions}, nil
	}

	rest := flags.Args()
	if len(rest) != 1 {
		return nil, fmt.Errorf("cmd.ParseOptions: exactly one <range> argument is required (e.g. HEAD^...HEAD)")
	}

	return &Options{CommonOptions: commonOptions, Range: rest[0], Dir: dir}, nil
}
