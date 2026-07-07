// Package review orchestrates the review-hint tools: it collects a change from
// git (via gitsrc) and turns it into review output (via hint). It is the single
// front-end-agnostic entry point, so a CLI — or any future RPC — only wires
// flags and calls Run or Diff.
package review

import (
	"fmt"
	"io"
	"sort"

	"github.com/coincheckjp/go-cli-review-tools/gitsrc"
	"github.com/coincheckjp/go-cli-review-tools/hint"
)

// Options configures a hint run. Format is "markdown" or "tsv"; Rule is "all" or a
// rule id from hint.Rules (legacy "r1"/"r2" aliases still resolve); Header
// applies to tsv only; Roles gives visibility-placement each package's role and may be nil.
type Options struct {
	Range  string
	Format hint.Format
	Rule   string
	Header bool
	Roles  map[string]string
}

// Run collects opts.Range via git and writes review hints to w in the requested
// format.
func Run(w io.Writer, git gitsrc.GitRunner, opts Options) error {
	sources, err := gitsrc.Collect(git, opts.Range)
	if err != nil {
		return err
	}
	afterFiles, changed, err := sourceInputs(sources)
	if err != nil {
		return err
	}
	return WriteHints(w, opts, afterFiles, changed)
}

// RunTree collects the whole Go tree at treeish via git and writes review hints to w
// in opts's format. It is the tree-scoped sibling of Run: the tree is treated
// as an all-new change, so every symbol is in scope and a newly added rule can be
// applied retroactively to the whole codebase. opts.Range is ignored.
func RunTree(w io.Writer, git gitsrc.GitRunner, treeish string, opts Options) error {
	sources, err := gitsrc.CollectTree(git, treeish)
	if err != nil {
		return err
	}
	afterFiles, changed, err := sourceInputs(sources)
	if err != nil {
		return err
	}
	return WriteHints(w, opts, afterFiles, changed)
}

// WriteHints runs the requested rule(s) over (afterFiles, changed) and writes the
// result to w in opts's format. It is the shared output tail of every entry
// point (Run, RunTree), so a front end never re-derives the format dispatch. An
// unknown format is an error.
func WriteHints(w io.Writer, opts Options, afterFiles map[string]string, changed map[string]map[string]bool) error {
	switch opts.Format {
	case hint.FormatTSV:
		units, err := hint.RuleUnits(opts.Rule, afterFiles, changed, opts.Roles)
		if err != nil {
			return err
		}
		records, err := hint.FindingRecords(units)
		if err != nil {
			return err
		}
		return hint.WriteTSVTable(w, opts.Header, hint.FindingHeader, records)
	case hint.FormatMarkdown:
		units, err := hint.PromptUnits(opts.Rule, afterFiles, changed, opts.Roles)
		if err != nil {
			return err
		}
		return hint.WritePrompt(w, units)
	default:
		return fmt.Errorf("review.WriteHints: unknown format %q", opts.Format)
	}
}

// WriteRules writes the rule catalog (plus the meta-principles when principles
// is set) to w in format; header applies to tsv only. An unknown format is an
// error.
func WriteRules(w io.Writer, format hint.Format, header, principles bool) error {
	records := hint.RuleRecords(principles)
	switch format {
	case hint.FormatTSV:
		return hint.WriteTSVTable(w, header, hint.RuleHeader, hint.RuleTSVRecords(records))
	case hint.FormatMarkdown:
		return hint.WriteRulesMarkdown(w, records)
	default:
		return fmt.Errorf("review.WriteRules: unknown format %q", format)
	}
}

// Diff writes the symbol-level AST diff for rangeArg to w, one "- pkg.Sym" /
// "+ pkg.Sym" line per delta, files in path order. Only production files are
// shown: gitsrc now also collects changed *_test.go (for the test-scoped hint
// rules), but the debug diff view keeps its production-only scope.
func Diff(w io.Writer, git gitsrc.GitRunner, rangeArg string) error {
	sources, err := gitsrc.Collect(git, rangeArg)
	if err != nil {
		return err
	}
	for _, path := range sortedPaths(sources.Changed) {
		if !hint.IsProductionGo(path) {
			continue
		}
		versions := sources.Changed[path]
		deltas, err := hint.SymbolDiff(path, versions.Before, versions.After)
		if err != nil {
			return err
		}
		for _, d := range deltas {
			fmt.Fprintf(w, "%s %s\n", d.Sign, d.Symbol)
		}
	}
	return nil
}

// sourceInputs adapts collected Sources into the (after source, changed symbols)
// inputs the extractors take. It is source-agnostic: the same adaptation serves a
// range change (gitsrc.Collect) and a whole-tree snapshot (gitsrc.CollectTree),
// so a tree snapshot's all-added files (Before "") simply make every symbol count
// as changed.
func sourceInputs(sources *gitsrc.Sources) (map[string]string, map[string]map[string]bool, error) {
	afterFiles := make(map[string]string)
	changed := make(map[string]map[string]bool)
	for path, versions := range sources.Changed {
		afterFiles[path] = versions.After
		syms, err := hint.ChangedSymbols(versions.Before, versions.After)
		if err != nil {
			return nil, nil, err
		}
		changed[path] = syms
	}
	for path, src := range sources.TestAfter {
		afterFiles[path] = src
	}
	return afterFiles, changed, nil
}

// sortedPaths returns the keys of changed sorted lexically.
func sortedPaths(changed map[string]gitsrc.FileVersions) []string {
	paths := make([]string, 0, len(changed))
	for path := range changed {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}
