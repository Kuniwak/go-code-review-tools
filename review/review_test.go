package review

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/coincheckjp/go-cli-review-tools/gitsrc"
	"github.com/coincheckjp/go-cli-review-tools/hint"
	"github.com/google/go-cmp/cmp"
)

const ganttV1 = "package gantt\n\nfunc shortenSessionID(id string) string {\n\treturn id\n}\n"
const ganttV2 = "package gantt\n\nfunc shortenSessionID(id string) string {\n\treturn id\n}\n\n" +
	"func helper() {}\n\n" +
	"func New(now func() int) {\n\tif now == nil {\n\t\tnow = def\n\t}\n}\n"

// fakeGit answers git invocations from a canned map keyed by joined args, for a
// range base...HEAD that changed gantt/gantt.go from ganttV1 to ganttV2.
func fakeGit() func(args ...string) (string, error) {
	responses := map[string]string{
		"merge-base base HEAD":                    "MB\n",
		"diff --name-status --no-renames MB HEAD": "M\tgantt/gantt.go\n",
		"show MB:gantt/gantt.go":                  ganttV1,
		"show HEAD:gantt/gantt.go":                ganttV2,
		"ls-tree --name-only HEAD gantt/":         "gantt/gantt.go\n",
	}
	return func(args ...string) (string, error) {
		if out, ok := responses[strings.Join(args, " ")]; ok {
			return out, nil
		}
		return "", fmt.Errorf("unexpected git %v", args)
	}
}

func TestRunPrompt(t *testing.T) {
	var buf bytes.Buffer
	if err := Run(&buf, fakeGit(), Options{Range: "base...HEAD", Format: "markdown", Rule: "all"}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	out := buf.String()
	// The added private helper (R1) and the added nil fallback (R2) both appear;
	// the unchanged shortenSessionID does not.
	for _, want := range []string{"# gantt.helper", "public なユーティリティ", "# gantt.New", "nil フォールバック"} {
		if !strings.Contains(out, want) {
			t.Errorf("prompt missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "shortenSessionID") {
		t.Errorf("unchanged shortenSessionID should not appear:\n%s", out)
	}
}

// fakeGitTree answers the git invocations CollectTree makes for a whole tree at
// REV whose single Go file is ganttV2.
func fakeGitTree() func(args ...string) (string, error) {
	responses := map[string]string{
		"rev-parse --verify REV":               "C\n",
		"rev-parse --verify C^{tree}":          "T\n",
		"ls-tree -r --name-only --full-tree T": "gantt/gantt.go\n",
		"show T:gantt/gantt.go":                ganttV2,
	}
	return func(args ...string) (string, error) {
		if out, ok := responses[strings.Join(args, " ")]; ok {
			return out, nil
		}
		return "", fmt.Errorf("unexpected git %v", args)
	}
}

func TestRunTree(t *testing.T) {
	var buf bytes.Buffer
	if err := RunTree(&buf, fakeGitTree(), "REV", Options{Format: "markdown", Rule: "all"}); err != nil {
		t.Fatalf("RunTree() error = %v", err)
	}
	out := buf.String()
	// Tree mode treats the whole file as added, so every symbol is in scope: the
	// rule-caught helper (R1) and New (R2) appear, AND the unchanged-looking
	// shortenSessionID — which range mode (TestRunPrompt) deliberately omits —
	// now surfaces (via the meta-principles fallback over uncovered symbols).
	for _, want := range []string{"# gantt.helper", "# gantt.New", "shortenSessionID"} {
		if !strings.Contains(out, want) {
			t.Errorf("tree prompt missing %q:\n%s", want, out)
		}
	}
}

func TestRunTreeAcceptsTreeish(t *testing.T) {
	repo := gitRepo(t, []map[string]string{
		{"gantt/gantt.go": ganttV2},
	})

	cases := map[string]struct{ treeish string }{
		"commit":          {treeish: "HEAD"},
		"tree object":     {treeish: "HEAD^{tree}"},
		"subtree by path": {treeish: "HEAD:gantt"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := RunTree(&buf, gitsrc.Exec(repo), c.treeish, Options{Format: hint.FormatTSV, Rule: "nil-fallback"}); err != nil {
				t.Fatalf("RunTree(%q) error = %v", c.treeish, err)
			}
			if !strings.Contains(buf.String(), "nil-fallback") {
				t.Errorf("RunTree(%q) found no nil-fallback:\n%s", c.treeish, buf.String())
			}
		})
	}
}

func TestRunTreeIntegrationWithRealGit(t *testing.T) {
	repo := gitRepo(t, []map[string]string{
		{"gantt/gantt.go": ganttV2},
	})

	var buf bytes.Buffer
	if err := RunTree(&buf, gitsrc.Exec(repo), "HEAD", Options{Format: "markdown", Rule: "all"}); err != nil {
		t.Fatalf("RunTree() error = %v", err)
	}
	out := buf.String()
	// The real ls-tree --full-tree + show path returns repo-root-relative paths
	// that resolve, and tree scope surfaces even the unchanged shortenSessionID.
	for _, want := range []string{"# gantt.helper", "shortenSessionID"} {
		if !strings.Contains(out, want) {
			t.Errorf("integration tree prompt missing %q:\n%s", want, out)
		}
	}
}

func TestRunTSV(t *testing.T) {
	header := []string{"path", "symbol", "rule_id", "hint"}
	helperRow := []string{"gantt/gantt.go", "gantt.helper", "visibility-placement", "kind=func; exported=false; in_cmd=false; has_test=false"}
	nilRow := []string{"gantt/gantt.go", "gantt.New", "nil-fallback", "cond=now == nil; kind=func; detail=now = def"}
	cases := map[string]struct {
		rule   string
		header bool
		want   [][]string
	}{
		"all rules with header": {rule: "all", header: true, want: [][]string{header, helperRow, nilRow}},
		"all rules no header":   {rule: "all", header: false, want: [][]string{helperRow, nilRow}},
		"single rule by alias":  {rule: "r2", header: true, want: [][]string{header, nilRow}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := Run(&buf, fakeGit(), Options{Range: "base...HEAD", Format: "tsv", Rule: c.rule, Header: c.header}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if !reflect.DeepEqual(c.want, parseTSV(t, buf.String())) {
				t.Errorf("TSV mismatch (-want +got):\n%s", cmp.Diff(c.want, parseTSV(t, buf.String())))
			}
		})
	}
}

func TestDiff(t *testing.T) {
	var buf bytes.Buffer
	if err := Diff(&buf, fakeGit(), "base...HEAD"); err != nil {
		t.Fatalf("Diff() error = %v", err)
	}
	// Both symbols are added; sorted by key ("New" < "helper").
	want := "+ gantt.New\n+ gantt.helper\n"
	if buf.String() != want {
		t.Errorf("Diff() =\n%q\nwant\n%q", buf.String(), want)
	}
}

func TestDiffExcludesTestFiles(t *testing.T) {
	// A range that changed both a production file and a test file; gitsrc now
	// collects both into Changed, but the diff view stays production-only.
	const testBefore = "package gantt\n\nfunc TestX(t *testing.T) {}\n"
	const testAfter = "package gantt\n\nfunc TestX(t *testing.T) { shortenSessionID(\"\") }\n"
	git := func(args ...string) (string, error) {
		responses := map[string]string{
			"merge-base base HEAD":                    "MB\n",
			"diff --name-status --no-renames MB HEAD": "M\tgantt/gantt.go\nM\tgantt/gantt_test.go\n",
			"show MB:gantt/gantt.go":                  ganttV1,
			"show HEAD:gantt/gantt.go":                ganttV2,
			"show MB:gantt/gantt_test.go":             testBefore,
			"show HEAD:gantt/gantt_test.go":           testAfter,
			"ls-tree --name-only HEAD gantt/":         "gantt/gantt.go\ngantt/gantt_test.go\n",
		}
		if out, ok := responses[strings.Join(args, " ")]; ok {
			return out, nil
		}
		return "", fmt.Errorf("unexpected git %v", args)
	}

	var buf bytes.Buffer
	if err := Diff(&buf, git, "base...HEAD"); err != nil {
		t.Fatalf("Diff() error = %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "gantt.New") {
		t.Errorf("Diff() missing production symbol gantt.New:\n%s", out)
	}
	if strings.Contains(out, "TestX") {
		t.Errorf("Diff() should not include test-file symbols:\n%s", out)
	}
}

func TestRunIntegrationWithRealGit(t *testing.T) {
	repo := gitRepo(t, []map[string]string{
		{"gantt/gantt.go": ganttV1},
		{"gantt/gantt.go": ganttV2},
	})

	var buf bytes.Buffer
	if err := Run(&buf, gitsrc.Exec(repo), Options{Range: "HEAD^...HEAD", Format: "markdown", Rule: "all"}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(buf.String(), "# gantt.helper") {
		t.Errorf("integration prompt missing helper block:\n%s", buf.String())
	}
}

func parseTSV(t *testing.T, s string) [][]string {
	t.Helper()
	r := csv.NewReader(strings.NewReader(s))
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		t.Fatalf("parse TSV: %v", err)
	}
	return records
}

// gitRepo initializes a temp git repository with one commit per entry.
func gitRepo(t *testing.T, commits []map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	env := append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	for i, files := range commits {
		for rel, content := range files {
			full := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatalf("write %s: %v", rel, err)
			}
		}
		run("add", "-A")
		run("commit", "-q", "-m", fmt.Sprintf("c%d", i))
	}
	return dir
}

func TestRunUnknownFormat(t *testing.T) {
	var buf bytes.Buffer
	if err := Run(&buf, fakeGit(), Options{Range: "base...HEAD", Format: "prompt", Rule: "all"}); err == nil {
		t.Errorf("Run() error = nil, want error for unknown format; output:\n%s", buf.String())
	}
}

func TestWriteRules(t *testing.T) {
	cases := map[string]struct {
		format     hint.Format
		header     bool
		principles bool
		wantPrefix string
		wantErr    bool
	}{
		"tsv with header": {format: hint.FormatTSV, header: true, wantPrefix: "rule_id\tdescription\nvisibility-placement\t"},
		"tsv no header":   {format: hint.FormatTSV, header: false, wantPrefix: "visibility-placement\t"},
		"markdown":        {format: hint.FormatMarkdown, wantPrefix: "# visibility-placement\n"},
		"unknown format":  {format: "prompt", wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			err := WriteRules(&buf, c.format, c.header, c.principles)
			if (err != nil) != c.wantErr {
				t.Fatalf("WriteRules() error = %v, wantErr %v", err, c.wantErr)
			}
			if !strings.HasPrefix(buf.String(), c.wantPrefix) {
				t.Errorf("output does not start with %q:\n%s", c.wantPrefix, buf.String())
			}
		})
	}
}

func TestWriteHints(t *testing.T) {
	files := map[string]string{"gantt/gantt.go": ganttV2}
	changed := map[string]map[string]bool{"gantt/gantt.go": {"New": true}}
	cases := map[string]struct {
		format  hint.Format
		want    string
		wantErr bool
	}{
		"tsv":            {format: hint.FormatTSV, want: "gantt/gantt.go\tgantt.New\tnil-fallback\tcond=now == nil; kind=func; detail=now = def\n"},
		"unknown format": {format: "prompt", wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			err := WriteHints(&buf, Options{Format: c.format, Rule: "nil-fallback"}, files, changed)
			if (err != nil) != c.wantErr {
				t.Fatalf("WriteHints() error = %v, wantErr %v", err, c.wantErr)
			}
			if buf.String() != c.want {
				t.Errorf("WriteHints() = %q, want %q", buf.String(), c.want)
			}
		})
	}
}
