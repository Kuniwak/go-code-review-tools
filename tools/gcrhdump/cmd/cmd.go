package cmd

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/dump"
	"github.com/coincheckjp/go-cli-review-tools/github"
	"github.com/coincheckjp/go-cli-review-tools/version"
)

func MainCommandByArgs(args []string, inout *cli.ProcInout) int {
	opts, err := ParseOptions(args, inout)
	if err != nil {
		fmt.Fprintln(inout.Stderr, err.Error())
		return 1
	}

	if err := MainCommandByOptions(opts, inout); err != nil {
		fmt.Fprintln(inout.Stderr, err.Error())
		return 1
	}

	return 0
}

func MainCommandByOptions(options *Options, inout *cli.ProcInout) error {
	if options.CommonOptions.Help {
		return nil
	}

	if options.CommonOptions.Version {
		fmt.Fprintln(inout.Stdout, version.Version)
		return nil
	}

	onlyMatched := ""
	if options.OnlyMatched != nil {
		onlyMatched = options.OnlyMatched.String()
	}
	options.CommonOptions.Logger.Debug("dumping review comments",
		"owners", strings.Join(options.Owners, ","), "since", options.Since, "host", options.Host,
		"only-matched", onlyMatched, "only-admin", options.OnlyAdmin, "context", options.Context)

	client := github.NewClient(&http.Client{Timeout: 60 * time.Second}, github.BaseURLForHost(options.Host), options.Token)

	var filters []dump.RepoFilter
	if options.OnlyMatched != nil {
		filters = append(filters, dump.SlugMatchFilter(options.OnlyMatched))
	}
	if options.OnlyAdmin {
		filters = append(filters, dump.AdminFilter())
	}

	listComments := dump.ExcerptComments(client.ListReviewComments, options.Context)

	if err := dump.Run(context.Background(), inout.Stdout, options.Owners, options.Since, options.Header,
		client.AuthenticatedLogin, client.ListAccessibleRepos, listComments, filters...); err != nil {
		return fmt.Errorf("cmd.MainCommandByOptions: %w", err)
	}

	return nil
}
