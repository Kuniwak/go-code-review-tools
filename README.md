# go-cli-review-tools
This is a suite of programs that provides the results of static analysis of Go CLI tools to an LLM as part of its prompt.

When an LLM is asked to perform a review using only natural language instructions, it often overlooks issues.
To minimize such oversights, it is effective to direct the LLM’s attention toward local code structures.
This tool supplies the LLM with analysis results that focus specifically on these local structures.

# Usage
## `gcrhhint`
```console
Usage: gcrhhint [options] <range>
       gcrhhint -tree [options] [<treeish>]   (whole tree; a commit or tag resolves to its tree; defaults to HEAD)
Emit review-hint meaning units for the Go symbols a git range changed,
so an LLM can mimic the reviewer's design comments. The range is resolved with
git (A...B via merge-base, A..B directly, bare A vs HEAD) and only symbols whose
content actually changed are analyzed. -tree instead reviews the entire Go
tree at <treeish> as if all-new, so a newly added rule applies to the whole
codebase (pair it with a single -rule; -rule all is exhaustive and noisy).
-format markdown (default) emits Markdown review prompts; -format tsv emits
one "path<TAB>symbol<TAB>rule_id<TAB>hint" row per finding (join rule_id with
gcrhrules -format tsv for each rule's description). -rule:
  all  every rule
  visibility-placement   declaration visibility/placement (private->public utility, cmd/ scope)
  nil-fallback   nil fallback on an injected collaborator (inject explicitly instead)
  name-encodes-contract   function name family vs signature (Must*/Write*/*String/Is*)
  no-fact-duplication   map keyed by the value's own field (m[x.F] = x)
  no-stringly-typed-domain   string switch / untyped string const group (use a named type)
  semantic-sort-key   inline closure comparator passed to sort.Slice/slices.SortFunc
  canonicalize-before-sink   map range feeding a sink without canonicalization (nondeterministic output)
  must-helpers-shared   unexported mustXxx test helper (promote to a shared Must*)
  test-need-is-real-need   unexported test-file helper (promote to a public production utility)
  exact-assert-diff-for-message   test that decides pass/fail from a diff result (use exact equality)
  roundtrip-for-serializers   changed Marshal/Encode with no Unmarshal/Decode test in its package
  single-normalizer   same default-value comparison (== "" / == 0) in 2+ places
  canonical-lexical-form   raw math symbol / smart quote / full-width glyph in an output literal
  one-printer-per-production   same output-syntax fragment assembled in 2+ places

Options
  -C string
    	run git in this directory (default ".")
  -debug
    	debug mode
  -format string
    	output format: markdown or tsv (default "markdown")
  -no-header
    	omit the header row (tsv only)
  -roles string
    	optional TSV file of "dir<TAB>one-line role" for the package role of visibility-placement
  -rule string
    	which extractor(s) to run: all, visibility-placement, nil-fallback, name-encodes-contract, no-fact-duplication, no-stringly-typed-domain, semantic-sort-key, canonicalize-before-sink, must-helpers-shared, test-need-is-real-need, exact-assert-diff-for-message, roundtrip-for-serializers, single-normalizer, canonical-lexical-form, one-printer-per-production (default "all")
  -silent
    	silent mode
  -tree
    	review the entire Go tree at <treeish> instead of a git range
  -v	show version
  -version
    	show version

Example
  $ gcrhhint -format tsv origin/master...HEAD > hints.tsv
```


## `gcrhrules`
```console
Usage: gcrhrules [options]
List every gcrhhint rule with its description. -format tsv emits
"rule_id<TAB>description" rows to join with gcrhhint -format tsv on rule_id.
-principle also lists the meta-principles a reviewer asks of a change no rule caught.

Options
  -debug
    	debug mode
  -format string
    	output format: markdown or tsv (default "markdown")
  -no-header
    	omit the header row (tsv only)
  -principle
    	also list the meta-principles
  -silent
    	silent mode
  -v	show version
  -version
    	show version

Example
  $ gcrhrules -format tsv > rules.tsv
```

Join the two TSVs on `rule_id` to attach each rule's description to its findings:

```console
$ gcrhhint -format tsv origin/master...HEAD > hints.tsv
$ gcrhrules -format tsv > rules.tsv
```


## `gcrhdiff`
```console
$ gcrhdiff -h
Usage: gcrhdiff [options] <range>
Debug: print the Go AST-level symbol diff for a git range. A '-' line is a
symbol present before (removed or changed); a '+' line is one present after
(added or changed). Formatting and reordering are ignored — only content.

Options
  -C string
    	run git in this directory (default ".")
  -debug
    	debug mode
  -silent
    	silent mode
  -v	show version
  -version
    	show version

Example
  $ gcrhdiff HEAD^...HEAD
  - foo.bar.Quux
  + foo.bar.Qux
```


## `gcrhdump`
```console
Usage: gcrhdump [options] > out.tsv
Dump past inline PR review comments as TSV (date, owner, repo, rev, path, code, commenter, comment).
The code column holds only the diff line(s) the comment referred to; use -C to widen it.
Comments that cannot be anchored to a line (e.g. file-level comments) keep their full diff hunk.

Environment
  GCRH_GITHUB_HOST   GitHub host (default: github.com)
  GCRH_GITHUB_TOKEN  GitHub personal access token (required)

Options
  -C int
    	lines of surrounding context to keep around each comment's referenced line(s) in the code column
  -H	output a header row
  -context int
    	alias for -C
  -debug
    	debug mode
  -header
    	output a header row
  -only-admin
    	only repos the token's user administers
  -only-matched string
    	only repos whose "owner/name" matches this regexp
  -owners string
    	comma-separated repository owners (default: the token's own login)
  -silent
    	silent mode
  -since string
    	only comments updated at/after this ISO8601 time (GitHub filters by updated-at)
  -v	show version
  -version
    	show version

Example
  $ GCRH_GITHUB_TOKEN=ghp_xxx gcrhdump -H -owners me,my-org > out.tsv
```
