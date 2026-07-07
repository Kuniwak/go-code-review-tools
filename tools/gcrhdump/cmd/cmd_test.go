package cmd

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/coincheckjp/go-cli-review-tools/cli"
	"github.com/coincheckjp/go-cli-review-tools/version"
	"github.com/google/go-cmp/cmp"
)

// newFakeGitHub starts a stub GitHub API. It reports the authenticated login as
// "me", one accessible repo owned by "me" plus one owned by "other" (which must
// be filtered out), and three review comments on me/repo1: one human
// thread-starter, one bot, and one reply to another inline comment.
func newFakeGitHub(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"login":"me"}`))
	})
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"name":"repo1","owner":{"login":"me"}},{"name":"other-repo","owner":{"login":"other"}}]`))
	})
	mux.HandleFunc("/repos/me/repo1/pulls/comments", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[` +
			`{"created_at":"2024-01-01T00:00:00Z","commit_id":"c1","original_commit_id":"orig1","path":"main.go","diff_hunk":"@@ -1 +1 @@\n-old\n+new","body":"please fix","user":{"login":"reviewer","type":"User"}},` +
			`{"created_at":"2024-01-02T00:00:00Z","commit_id":"c2","original_commit_id":"orig2","path":"main.go","diff_hunk":"@@ -2 +2 @@","body":"bump","user":{"login":"dependabot[bot]","type":"Bot"}},` +
			`{"created_at":"2024-01-03T00:00:00Z","commit_id":"c3","original_commit_id":"orig3","path":"main.go","diff_hunk":"@@ -1 +1 @@\n-old\n+new","body":"thanks, done","in_reply_to_id":12345,"user":{"login":"reviewer","type":"User"}}` +
			`]`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

// newFilterFakeGitHub reports login "me" with two me-owned repos — admin-repo
// (admin) and member-repo (non-admin) — each with one human review comment.
func newFilterFakeGitHub(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"login":"me"}`))
	})
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[` +
			`{"name":"admin-repo","owner":{"login":"me"},"permissions":{"admin":true}},` +
			`{"name":"member-repo","owner":{"login":"me"},"permissions":{"admin":false}}` +
			`]`))
	})
	mux.HandleFunc("/repos/me/admin-repo/pulls/comments", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"created_at":"2024-03-01T00:00:00Z","original_commit_id":"a1","path":"x.go","diff_hunk":"@@ a","body":"on admin repo","user":{"login":"reviewer","type":"User"}}]`))
	})
	mux.HandleFunc("/repos/me/member-repo/pulls/comments", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"created_at":"2024-03-02T00:00:00Z","original_commit_id":"m1","path":"y.go","diff_hunk":"@@ m","body":"on member repo","user":{"login":"reviewer","type":"User"}}]`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func parseTSV(t *testing.T, s string) [][]string {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(s))
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("parse TSV output: %v", err)
	}
	return records
}

func TestMainCommandVersion(t *testing.T) {
	for _, f := range []string{"-v", "-version", "--version"} {
		t.Run(f, func(t *testing.T) {
			spy := cli.SpyProcInout()
			exitStatus := MainCommandByArgs([]string{f}, spy.NewProcInout())

			if exitStatus != 0 {
				t.Log(spy.Stderr.String())
				t.Errorf("exitStatus = %d, want 0", exitStatus)
			}
			expectedStdout := version.Version + "\n"
			if spy.Stdout.String() != expectedStdout {
				t.Error(cmp.Diff(expectedStdout, spy.Stdout.String()))
			}
		})
	}
}

func TestMainCommandHelp(t *testing.T) {
	for _, f := range []string{"-h", "-help", "--help"} {
		t.Run(f, func(t *testing.T) {
			spy := cli.SpyProcInout()
			exitStatus := MainCommandByArgs([]string{f}, spy.NewProcInout())

			if exitStatus != 0 {
				t.Log(spy.Stderr.String())
				t.Errorf("exitStatus = %d, want 0", exitStatus)
			}
		})
	}
}

func TestParseOptionsFilters(t *testing.T) {
	cases := map[string]struct {
		args            []string
		wantAdmin       bool
		wantPattern     string // "" means OnlyMatched should be nil
		wantErrContains string // non-empty means ParseOptions should fail
	}{
		"no filter flags":                     {args: []string{}, wantAdmin: false, wantPattern: ""},
		"only-admin":                          {args: []string{"-only-admin"}, wantAdmin: true, wantPattern: ""},
		"only-matched stores compiled regexp": {args: []string{"-only-matched", "^acme/"}, wantAdmin: false, wantPattern: "^acme/"},
		"both filters":                        {args: []string{"-only-admin", "-only-matched", "foo"}, wantAdmin: true, wantPattern: "foo"},
		"invalid only-matched fails fast":     {args: []string{"-only-matched", "("}, wantErrContains: "only-matched"},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			spy := cli.SpyProcInout()
			spy.Env["GCRH_GITHUB_TOKEN"] = "dummy"

			opts, err := ParseOptions(c.args, spy.NewProcInout())

			if c.wantErrContains != "" {
				if err == nil {
					t.Fatalf("ParseOptions() error = nil, want error containing %q", c.wantErrContains)
				}
				if !strings.Contains(err.Error(), c.wantErrContains) {
					t.Errorf("error = %v, want it to contain %q", err, c.wantErrContains)
				}
				return
			}

			if err != nil {
				t.Fatalf("ParseOptions() error = %v", err)
			}
			if opts.OnlyAdmin != c.wantAdmin {
				t.Errorf("OnlyAdmin = %t, want %t", opts.OnlyAdmin, c.wantAdmin)
			}
			gotPattern := ""
			if opts.OnlyMatched != nil {
				gotPattern = opts.OnlyMatched.String()
			}
			if gotPattern != c.wantPattern {
				t.Errorf("OnlyMatched pattern = %q, want %q", gotPattern, c.wantPattern)
			}
		})
	}
}

func TestParseOptionsContext(t *testing.T) {
	cases := map[string]struct {
		args            []string
		wantContext     int
		wantErrContains string
	}{
		"default context is zero":     {args: []string{}, wantContext: 0},
		"-C sets context":             {args: []string{"-C", "3"}, wantContext: 3},
		"-context sets context":       {args: []string{"-context", "2"}, wantContext: 2},
		"negative context fails fast": {args: []string{"-C=-1"}, wantErrContains: "context"},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			spy := cli.SpyProcInout()
			spy.Env["GCRH_GITHUB_TOKEN"] = "dummy"

			opts, err := ParseOptions(c.args, spy.NewProcInout())

			if c.wantErrContains != "" {
				if err == nil {
					t.Fatalf("ParseOptions() error = nil, want error containing %q", c.wantErrContains)
				}
				if !strings.Contains(err.Error(), c.wantErrContains) {
					t.Errorf("error = %v, want it to contain %q", err, c.wantErrContains)
				}
				return
			}

			if err != nil {
				t.Fatalf("ParseOptions() error = %v", err)
			}
			if opts.Context != c.wantContext {
				t.Errorf("Context = %d, want %d", opts.Context, c.wantContext)
			}
		})
	}
}

func TestMainCommandMissingToken(t *testing.T) {
	spy := cli.SpyProcInout()
	exitStatus := MainCommandByArgs([]string{}, spy.NewProcInout())

	if exitStatus != 1 {
		t.Errorf("exitStatus = %d, want 1", exitStatus)
	}
	if !strings.Contains(spy.Stderr.String(), "GCRH_GITHUB_TOKEN") {
		t.Errorf("stderr = %q, want it to mention GCRH_GITHUB_TOKEN", spy.Stderr.String())
	}
}

func TestMainCommandRepoFilters(t *testing.T) {
	adminRow := []string{"2024-03-01T00:00:00Z", "me", "admin-repo", "a1", "x.go", "@@ a", "reviewer", "on admin repo"}
	memberRow := []string{"2024-03-02T00:00:00Z", "me", "member-repo", "m1", "y.go", "@@ m", "reviewer", "on member repo"}

	cases := map[string]struct {
		args []string
		want [][]string
	}{
		"only-admin keeps admin repos": {args: []string{"-only-admin"}, want: [][]string{adminRow}},
		"only-matched narrows by slug": {args: []string{"-only-matched", "member"}, want: [][]string{memberRow}},
		"both filters intersect":       {args: []string{"-only-admin", "-only-matched", "admin"}, want: [][]string{adminRow}},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			server := newFilterFakeGitHub(t)
			spy := cli.SpyProcInout()
			spy.Env["GCRH_GITHUB_HOST"] = server.URL
			spy.Env["GCRH_GITHUB_TOKEN"] = "dummy"

			exitStatus := MainCommandByArgs(c.args, spy.NewProcInout())

			if exitStatus != 0 {
				t.Log(spy.Stderr.String())
				t.Fatalf("exitStatus = %d, want 0", exitStatus)
			}
			if !reflect.DeepEqual(c.want, parseTSV(t, spy.Stdout.String())) {
				t.Errorf("TSV output mismatch (-want +got):\n%s", cmp.Diff(c.want, parseTSV(t, spy.Stdout.String())))
			}
		})
	}
}

func TestMainCommandExcerptsCode(t *testing.T) {
	const anchored = `{"created_at":"2024-01-01T00:00:00Z","original_commit_id":"o1","path":"main.go","diff_hunk":"@@ -10,3 +10,4 @@\n unchanged1\n unchanged2\n+new line\n unchanged3","body":"c","original_line":12,"side":"RIGHT","user":{"login":"rev","type":"User"}}`
	const unanchored = `{"created_at":"2024-01-01T00:00:00Z","original_commit_id":"o1","path":"main.go","diff_hunk":"@@ -1 +1 @@\n-old\n+new","body":"c","user":{"login":"rev","type":"User"}}`

	cases := map[string]struct {
		comment  string
		args     []string
		wantCode string
	}{
		"default narrows code column to the anchor line": {
			comment: anchored, args: []string{}, wantCode: "+new line",
		},
		"-C 1 widens the code column by one line each side": {
			comment: anchored, args: []string{"-C", "1"}, wantCode: " unchanged2\n+new line\n unchanged3",
		},
		"comment without original_line keeps full hunk": {
			comment: unanchored, args: []string{}, wantCode: "@@ -1 +1 @@\n-old\n+new",
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(`{"login":"me"}`))
			})
			mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(`[{"name":"repo1","owner":{"login":"me"}}]`))
			})
			mux.HandleFunc("/repos/me/repo1/pulls/comments", func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte("[" + c.comment + "]"))
			})
			server := httptest.NewServer(mux)
			t.Cleanup(server.Close)

			spy := cli.SpyProcInout()
			spy.Env["GCRH_GITHUB_HOST"] = server.URL
			spy.Env["GCRH_GITHUB_TOKEN"] = "dummy"

			exitStatus := MainCommandByArgs(c.args, spy.NewProcInout())

			if exitStatus != 0 {
				t.Log(spy.Stderr.String())
				t.Fatalf("exitStatus = %d, want 0", exitStatus)
			}
			records := parseTSV(t, spy.Stdout.String())
			if len(records) != 1 {
				t.Fatalf("got %d rows, want 1: %#v", len(records), records)
			}
			if gotCode := records[0][5]; gotCode != c.wantCode {
				t.Errorf("code column =\n%q\nwant\n%q", gotCode, c.wantCode)
			}
		})
	}
}

func TestMainCommandByArgs(t *testing.T) {
	commentRow := []string{"2024-01-01T00:00:00Z", "me", "repo1", "orig1", "main.go", "@@ -1 +1 @@\n-old\n+new", "reviewer", "please fix"}
	headerRow := []string{"date", "owner", "repo", "rev", "path", "code", "commenter", "comment"}

	cases := map[string]struct {
		args []string
		want [][]string
	}{
		"without header": {
			args: []string{},
			want: [][]string{commentRow},
		},
		"with header": {
			args: []string{"-H"},
			want: [][]string{headerRow, commentRow},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			server := newFakeGitHub(t)
			spy := cli.SpyProcInout()
			spy.Env["GCRH_GITHUB_HOST"] = server.URL
			spy.Env["GCRH_GITHUB_TOKEN"] = "dummy"

			exitStatus := MainCommandByArgs(c.args, spy.NewProcInout())

			if exitStatus != 0 {
				t.Log(spy.Stderr.String())
				t.Fatalf("exitStatus = %d, want 0", exitStatus)
			}
			if !reflect.DeepEqual(c.want, parseTSV(t, spy.Stdout.String())) {
				t.Errorf("TSV output mismatch (-want +got):\n%s", cmp.Diff(c.want, parseTSV(t, spy.Stdout.String())))
			}
		})
	}
}
