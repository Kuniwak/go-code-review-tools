package cmd

import (
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/tools"
)

// Options holds the validated gcrhdump options. Owners may be empty here; the
// default (the token's own login) is resolved in MainCommandByOptions because
// it requires a network call. OnlyMatched is nil when -only-matched is unset.
type Options struct {
	CommonOptions *tools.CommonOptions
	Header        bool
	Owners        []string
	Since         string
	Host          string
	Token         string
	OnlyMatched   *regexp.Regexp
	OnlyAdmin     bool
	Context       int
}

func ParseOptions(args []string, inout *cli.ProcInout) (*Options, error) {
	flags := flag.NewFlagSet("gcrhdump", flag.ContinueOnError)
	flags.SetOutput(inout.Stderr)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: gcrhdump [options] > out.tsv")
		fmt.Fprintln(flags.Output(), "Dump past inline PR review comments as TSV (date, owner, repo, rev, path, code, commenter, comment).")
		fmt.Fprintln(flags.Output(), "The code column holds only the diff line(s) the comment referred to; use -C to widen it.")
		fmt.Fprintln(flags.Output(), "Comments that cannot be anchored to a line (e.g. file-level comments) keep their full diff hunk.")
		fmt.Fprintln(flags.Output(), "\nEnvironment")
		fmt.Fprintln(flags.Output(), "  GCRH_GITHUB_HOST   GitHub host (default: github.com)")
		fmt.Fprintln(flags.Output(), "  GCRH_GITHUB_TOKEN  GitHub personal access token (required)")
		fmt.Fprintln(flags.Output(), "\nOptions")
		flags.PrintDefaults()
		fmt.Fprintf(flags.Output(), `
Example
  $ GCRH_GITHUB_TOKEN=ghp_xxx gcrhdump -H -owners me,my-org > out.tsv
`)
	}

	var commonRawOptions tools.CommonRawOptions
	tools.DeclareCommonOptions(flags, &commonRawOptions)

	var headerShort, headerLong, onlyAdmin bool
	var owners, since, onlyMatched string
	var context int
	flags.BoolVar(&headerShort, "H", false, "output a header row")
	flags.BoolVar(&headerLong, "header", false, "output a header row")
	flags.StringVar(&owners, "owners", "", "comma-separated repository owners (default: the token's own login)")
	flags.StringVar(&since, "since", "", "only comments updated at/after this ISO8601 time (GitHub filters by updated-at)")
	flags.StringVar(&onlyMatched, "only-matched", "", `only repos whose "owner/name" matches this regexp`)
	flags.BoolVar(&onlyAdmin, "only-admin", false, "only repos the token's user administers")
	flags.IntVar(&context, "C", 0, "lines of surrounding context to keep around each comment's referenced line(s) in the code column")
	flags.IntVar(&context, "context", 0, "alias for -C")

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

	if since != "" {
		if _, err := time.Parse(time.RFC3339, since); err != nil {
			return nil, fmt.Errorf("cmd.ParseOptions: invalid -since %q (want ISO8601/RFC3339): %w", since, err)
		}
	}

	if context < 0 {
		return nil, fmt.Errorf("cmd.ParseOptions: -C/-context must be >= 0, got %d", context)
	}

	var onlyMatchedRE *regexp.Regexp
	if onlyMatched != "" {
		re, err := regexp.Compile(onlyMatched)
		if err != nil {
			return nil, fmt.Errorf("cmd.ParseOptions: invalid -only-matched %q: %w", onlyMatched, err)
		}
		onlyMatchedRE = re
	}

	host := inout.Env("GCRH_GITHUB_HOST")
	if host == "" {
		host = "github.com"
	}
	token := inout.Env("GCRH_GITHUB_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("cmd.ParseOptions: GCRH_GITHUB_TOKEN is required")
	}

	var ownerList []string
	for _, o := range strings.Split(owners, ",") {
		if o = strings.TrimSpace(o); o != "" {
			ownerList = append(ownerList, o)
		}
	}

	return &Options{
		CommonOptions: commonOptions,
		Header:        headerShort || headerLong,
		Owners:        ownerList,
		Since:         since,
		Host:          host,
		Token:         token,
		OnlyMatched:   onlyMatchedRE,
		OnlyAdmin:     onlyAdmin,
		Context:       context,
	}, nil
}
