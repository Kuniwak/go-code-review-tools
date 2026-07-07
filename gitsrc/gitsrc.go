// Package gitsrc collects the before/after Go source that a git range touched,
// so the review-hint tools work from exact revisions rather than the working
// tree. All git access goes through a GitRunner seam, so callers inject a real
// git in production and a fake in tests.
package gitsrc

import (
	"bytes"
	"fmt"
	"os/exec"
	"path"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/hint"
)

// GitRunner runs "git <args...>" and returns its stdout.
type GitRunner func(args ...string) (string, error)

// FileVersions is one changed file's before/after source. Before is "" for a
// newly added file.
type FileVersions struct {
	Before string
	After  string
}

// Sources is the Go source a range touched: the before/after of each changed
// Go file (production and *_test.go alike, so the test-scoped rules can be
// change-scoped), plus the after-side *_test.go in the touched directories
// (used to decide has_test, so it includes unchanged tests too). Deleted files,
// non-Go files, generated code and build-ignored files are excluded.
type Sources struct {
	Changed   map[string]FileVersions
	TestAfter map[string]string
}

// StatusPath is one entry of a git name-status diff: the status letter
// ("A", "M", "D", …) and the path it names.
type StatusPath struct {
	Status string
	Path   string
}

// GoNameStatus diffs before..after with `--name-status --no-renames` and
// returns the entries naming Go files, in diff order. It is the single
// reading of the name-status format; every range-scoped collector (Collect)
// goes through it so the diff invocation and its parsing are decided in one
// place.
func GoNameStatus(git GitRunner, before, after string) ([]StatusPath, error) {
	nameStatus, err := git("diff", "--name-status", "--no-renames", before, after)
	if err != nil {
		return nil, fmt.Errorf("gitsrc.GoNameStatus: diff: %w", err)
	}

	var entries []StatusPath
	for _, line := range strings.Split(nameStatus, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 || !hint.IsGoFile(fields[1]) {
			continue
		}
		entries = append(entries, StatusPath{Status: fields[0], Path: fields[1]})
	}
	return entries, nil
}

// Collect gathers Sources for rangeArg using git.
func Collect(git GitRunner, rangeArg string) (*Sources, error) {
	beforeRef, afterRef, err := ResolveRange(git, rangeArg)
	if err != nil {
		return nil, err
	}

	entries, err := GoNameStatus(git, beforeRef, afterRef)
	if err != nil {
		return nil, err
	}

	src := &Sources{Changed: map[string]FileVersions{}, TestAfter: map[string]string{}}
	dirs := map[string]bool{}
	for _, e := range entries {
		status, p := e.Status, e.Path
		if status == "D" {
			continue
		}
		afterSrc, err := git("show", afterRef+":"+p)
		if err != nil {
			return nil, fmt.Errorf("gitsrc.Collect: show after: %w", err)
		}
		if hint.IsGenerated(afterSrc) || hint.IsBuildIgnored(afterSrc) {
			continue
		}
		beforeSrc := ""
		if status != "A" {
			if beforeSrc, err = git("show", beforeRef+":"+p); err != nil {
				return nil, fmt.Errorf("gitsrc.Collect: show before: %w", err)
			}
		}
		src.Changed[p] = FileVersions{Before: beforeSrc, After: afterSrc}
		dirs[path.Dir(p)] = true
	}

	if err := collectTests(git, afterRef, dirs, src.TestAfter); err != nil {
		return nil, err
	}
	return src, nil
}

// ResolveTree peels treeish (a commit, tag, tree, or "rev:subdir") to its tree
// id. It resolves the object first and peels it second, because "rev:subdir"
// cannot carry a "^{tree}" suffix (git would read it as part of the path). The
// tree id lets a caller form "tree:name" without concatenating two paths.
func ResolveTree(git GitRunner, treeish string) (string, error) {
	oid, err := git("rev-parse", "--verify", treeish)
	if err != nil {
		return "", fmt.Errorf("gitsrc.ResolveTree: %w", err)
	}
	tree, err := git("rev-parse", "--verify", strings.TrimSpace(oid)+"^{tree}")
	if err != nil {
		return "", fmt.Errorf("gitsrc.ResolveTree: %w", err)
	}
	return strings.TrimSpace(tree), nil
}

// CollectTree gathers Sources for the whole Go tree at treeish (a commit, tag,
// tree, or "rev:subdir"; tags and commits resolve to the tree they point to):
// every non-generated, non-build-ignored .go file in that tree (production and
// *_test.go alike), each with Before "" so every symbol reads as changed and a
// newly added rule can be applied to the whole codebase. treeish defaults to HEAD.
// TestAfter is empty: unlike Collect it is unneeded, because every test file is
// already in Changed (and thus in the after-source map the has_test lookup
// scans).
func CollectTree(git GitRunner, treeish string) (*Sources, error) {
	rev, err := ResolveTree(git, orHEAD(treeish))
	if err != nil {
		return nil, fmt.Errorf("gitsrc.CollectTree: %w", err)
	}

	// --full-tree lists repo-root-relative paths regardless of the git working
	// directory, so each name feeds straight into "show rev:name" (the same
	// top-of-tree convention Collect relies on).
	out, err := git("ls-tree", "-r", "--name-only", "--full-tree", rev)
	if err != nil {
		return nil, fmt.Errorf("gitsrc.CollectTree: ls-tree: %w", err)
	}

	src := &Sources{Changed: map[string]FileVersions{}, TestAfter: map[string]string{}}
	for _, name := range strings.Split(out, "\n") {
		name = strings.TrimSpace(name)
		if !hint.IsGoFile(name) {
			continue
		}
		content, err := git("show", rev+":"+name)
		if err != nil {
			return nil, fmt.Errorf("gitsrc.CollectTree: show: %w", err)
		}
		if hint.IsGenerated(content) || hint.IsBuildIgnored(content) {
			continue
		}
		src.Changed[name] = FileVersions{Before: "", After: content}
	}
	return src, nil
}

// collectTests fills testAfter with the after-side *_test.go under each dir.
func collectTests(git GitRunner, afterRef string, dirs map[string]bool, testAfter map[string]string) error {
	for dir := range dirs {
		args := []string{"ls-tree", "--name-only", afterRef}
		if dir != "." {
			args = append(args, dir+"/")
		}
		out, err := git(args...)
		if err != nil {
			return fmt.Errorf("gitsrc.Collect: ls-tree: %w", err)
		}
		for _, name := range strings.Split(out, "\n") {
			name = strings.TrimSpace(name)
			if !strings.HasSuffix(name, "_test.go") {
				continue
			}
			ts, err := git("show", afterRef+":"+name)
			if err != nil {
				return fmt.Errorf("gitsrc.Collect: show test: %w", err)
			}
			if hint.IsGenerated(ts) {
				continue
			}
			testAfter[name] = ts
		}
	}
	return nil
}

// ResolveRange turns a git-style range into concrete before/after refs:
// "A...B" compares merge-base(A,B) to B, "A..B" compares A to B, and a bare "A"
// compares A to HEAD. An omitted endpoint defaults to HEAD.
func ResolveRange(git GitRunner, rangeArg string) (before, after string, err error) {
	if a, b, ok := strings.Cut(rangeArg, "..."); ok {
		a, b = orHEAD(a), orHEAD(b)
		base, err := git("merge-base", a, b)
		if err != nil {
			return "", "", fmt.Errorf("gitsrc: merge-base: %w", err)
		}
		return strings.TrimSpace(base), b, nil
	}
	if a, b, ok := strings.Cut(rangeArg, ".."); ok {
		return orHEAD(a), orHEAD(b), nil
	}
	return rangeArg, "HEAD", nil
}

// orHEAD defaults an empty ref to HEAD.
func orHEAD(ref string) string {
	if ref == "" {
		return "HEAD"
	}
	return ref
}

// Exec returns a GitRunner that runs the real git binary in root.
func Exec(root string) GitRunner {
	return func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
		}
		return string(out), nil
	}
}
