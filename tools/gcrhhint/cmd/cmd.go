package cmd

import (
	"fmt"
	"os"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/gitsrc"
	"github.com/coincheckjp/go-cli-review-tools/hint"
	"github.com/coincheckjp/go-cli-review-tools/review"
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

	roles, err := loadRoles(options.RolesPath)
	if err != nil {
		return fmt.Errorf("cmd.MainCommandByOptions: %w", err)
	}

	git := gitsrc.Exec(options.Dir)
	reviewOpts := review.Options{
		Format: options.Format,
		Rule:   options.Rule,
		Header: options.Header,
		Roles:  roles,
	}
	if options.Tree {
		err = review.RunTree(inout.Stdout, git, options.Treeish, reviewOpts)
	} else {
		reviewOpts.Range = options.Range
		err = review.Run(inout.Stdout, git, reviewOpts)
	}
	if err != nil {
		return fmt.Errorf("cmd.MainCommandByOptions: %w", err)
	}
	return nil
}

// loadRoles reads the optional package-role file, returning nil when no path is
// set so PkgRole is simply left empty.
func loadRoles(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cmd.loadRoles: %w", err)
	}
	defer f.Close()
	return hint.ParseRoles(f)
}
