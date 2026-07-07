package cmd

import (
	"errors"
	"flag"
	"fmt"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/hint"
	"github.com/coincheckjp/go-cli-review-tools/tools"
)

// Options holds the validated gcrhrules options. Format is "markdown" or
// "tsv"; Header applies to tsv only; Principle also lists the meta-principles.
type Options struct {
	CommonOptions *tools.CommonOptions
	Format        hint.Format
	Header        bool
	Principle     bool
}

func ParseOptions(args []string, inout *cli.ProcInout) (*Options, error) {
	flags := flag.NewFlagSet("gcrhrules", flag.ContinueOnError)
	flags.SetOutput(inout.Stderr)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: gcrhrules [options]")
		fmt.Fprintln(flags.Output(), "List every gcrhhint rule with its description. -format tsv emits")
		fmt.Fprintln(flags.Output(), "\"rule_id<TAB>description\" rows to join with gcrhhint -format tsv on rule_id.")
		fmt.Fprintln(flags.Output(), "-principle also lists the meta-principles a reviewer asks of a change no rule caught.")
		fmt.Fprintln(flags.Output(), "\nOptions")
		flags.PrintDefaults()
		fmt.Fprintf(flags.Output(), `
Example
  $ gcrhrules -format tsv > rules.tsv
`)
	}

	var commonRawOptions tools.CommonRawOptions
	tools.DeclareCommonOptions(flags, &commonRawOptions)

	var noHeader, principle bool
	var format string
	flags.StringVar(&format, "format", "markdown", "output format: markdown or tsv")
	flags.BoolVar(&noHeader, "no-header", false, "omit the header row (tsv only)")
	flags.BoolVar(&principle, "principle", false, "also list the meta-principles")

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

	parsedFormat, err := hint.ParseFormat(format)
	if err != nil {
		return nil, fmt.Errorf("cmd.ParseOptions: %w", err)
	}
	if len(flags.Args()) != 0 {
		return nil, fmt.Errorf("cmd.ParseOptions: gcrhrules takes no arguments")
	}

	return &Options{CommonOptions: commonOptions, Format: parsedFormat, Header: !noHeader, Principle: principle}, nil
}
