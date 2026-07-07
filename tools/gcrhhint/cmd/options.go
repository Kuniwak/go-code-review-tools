package cmd

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/hint"
	"github.com/coincheckjp/go-cli-review-tools/tools"
)

// Options holds the validated gcrhhint options. In range mode Range is the git
// range to analyze (e.g. "origin/master...HEAD"). In tree mode (Tree true)
// Treeish is the tree-ish whose whole tree is reviewed (defaulting to HEAD),
// and Range is empty. Dir is the git working directory. RolesPath is empty when
// the optional package-role file is not supplied.
type Options struct {
	CommonOptions *tools.CommonOptions
	Format        hint.Format
	Rule          string
	Header        bool
	Range         string
	Treeish       string
	Tree          bool
	Dir           string
	RolesPath     string
}

func ParseOptions(args []string, inout *cli.ProcInout) (*Options, error) {
	flags := flag.NewFlagSet("gcrhhint", flag.ContinueOnError)
	flags.SetOutput(inout.Stderr)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: gcrhhint [options] <range>")
		fmt.Fprintln(flags.Output(), "       gcrhhint -tree [options] [<treeish>]   (whole tree; a commit or tag resolves to its tree; defaults to HEAD)")
		fmt.Fprintln(flags.Output(), "Emit review-hint meaning units for the Go symbols a git range changed,")
		fmt.Fprintln(flags.Output(), "so an LLM can mimic the reviewer's design comments. The range is resolved with")
		fmt.Fprintln(flags.Output(), "git (A...B via merge-base, A..B directly, bare A vs HEAD) and only symbols whose")
		fmt.Fprintln(flags.Output(), "content actually changed are analyzed. -tree instead reviews the entire Go")
		fmt.Fprintln(flags.Output(), "tree at <treeish> as if all-new, so a newly added rule applies to the whole")
		fmt.Fprintln(flags.Output(), "codebase (pair it with a single -rule; -rule all is exhaustive and noisy).")
		fmt.Fprintln(flags.Output(), "-format markdown (default) emits Markdown review prompts; -format tsv emits")
		fmt.Fprintln(flags.Output(), "one \"path<TAB>symbol<TAB>rule_id<TAB>hint\" row per finding (join rule_id with")
		fmt.Fprintln(flags.Output(), "gcrhrules -format tsv for each rule's description). -rule:")
		fmt.Fprintln(flags.Output(), "  all  every rule")
		for _, r := range hint.Rules {
			fmt.Fprintf(flags.Output(), "  %s   %s\n", r.ID, r.Summary)
		}
		fmt.Fprintln(flags.Output(), "\nOptions")
		flags.PrintDefaults()
		fmt.Fprintf(flags.Output(), `
Example
  $ gcrhhint -format tsv origin/master...HEAD > hints.tsv
`)
	}

	var commonRawOptions tools.CommonRawOptions
	tools.DeclareCommonOptions(flags, &commonRawOptions)

	var noHeader, tree bool
	var format, rule, dir, roles string
	flags.BoolVar(&noHeader, "no-header", false, "omit the header row (tsv only)")
	flags.BoolVar(&tree, "tree", false, "review the entire Go tree at <treeish> instead of a git range")
	flags.StringVar(&format, "format", "markdown", "output format: markdown or tsv")
	flags.StringVar(&rule, "rule", "all", "which extractor(s) to run: "+ruleChoices())
	flags.StringVar(&dir, "C", ".", "run git in this directory")
	flags.StringVar(&roles, "roles", "", "optional TSV file of \"dir<TAB>one-line role\" for the package role of visibility-placement")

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
	if _, ok := hint.KnownRule(rule); rule != "all" && !ok {
		return nil, fmt.Errorf("cmd.ParseOptions: unknown -rule %q, want %s", rule, ruleChoices())
	}
	rest := flags.Args()

	opts := &Options{
		CommonOptions: commonOptions,
		Format:        parsedFormat,
		Rule:          rule,
		Header:        !noHeader,
		Tree:          tree,
		Dir:           dir,
		RolesPath:     roles,
	}
	if tree {
		// Tree mode takes an optional single <treeish>, defaulting to HEAD.
		if len(rest) > 1 {
			return nil, fmt.Errorf("cmd.ParseOptions: -tree takes at most one <treeish> argument (defaults to HEAD)")
		}
		opts.Treeish = "HEAD"
		if len(rest) == 1 {
			opts.Treeish = rest[0]
		}
		return opts, nil
	}
	if len(rest) != 1 {
		return nil, fmt.Errorf("cmd.ParseOptions: exactly one <range> argument is required (e.g. origin/master...HEAD)")
	}
	opts.Range = rest[0]
	return opts, nil
}

// ruleChoices renders the accepted -rule values ("all" plus every registered
// rule id) so the flag description and the validation error stay in sync with
// hint.Rules.
func ruleChoices() string {
	choices := []string{"all"}
	for _, r := range hint.Rules {
		choices = append(choices, r.ID)
	}
	return strings.Join(choices, ", ")
}
