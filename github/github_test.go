package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestBaseURLForHost(t *testing.T) {
	cases := map[string]struct {
		host string
		want string
	}{
		"github.com maps to public API host": {
			host: "github.com",
			want: "https://api.github.com",
		},
		"empty host maps to public API host": {
			host: "",
			want: "https://api.github.com",
		},
		"GHE host maps to /api/v3": {
			host: "ghe.example.com",
			want: "https://ghe.example.com/api/v3",
		},
		"host with scheme passes through verbatim": {
			host: "http://127.0.0.1:1234",
			want: "http://127.0.0.1:1234",
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := BaseURLForHost(c.host)

			if got != c.want {
				t.Errorf("BaseURLForHost(%q) = %q, want %q", c.host, got, c.want)
			}
		})
	}
}

func TestIsBot(t *testing.T) {
	cases := map[string]struct {
		login    string
		userType string
		want     bool
	}{
		"user type Bot is a bot": {
			login:    "dependabot[bot]",
			userType: "Bot",
			want:     true,
		},
		"login suffixed with [bot] is a bot even if type says User": {
			login:    "x[bot]",
			userType: "User",
			want:     true,
		},
		"ordinary user is not a bot": {
			login:    "alice",
			userType: "User",
			want:     false,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := IsBot(c.login, c.userType)

			if got != c.want {
				t.Errorf("IsBot(%q, %q) = %t, want %t", c.login, c.userType, got, c.want)
			}
		})
	}
}

func TestNextPageURL(t *testing.T) {
	cases := map[string]struct {
		link string
		want string
	}{
		"extracts the rel=next URL among multiple rels": {
			link: `<https://api.github.com/user/repos?page=2>; rel="next", <https://api.github.com/user/repos?page=5>; rel="last"`,
			want: "https://api.github.com/user/repos?page=2",
		},
		"returns empty when only rel=last is present": {
			link: `<https://api.github.com/user/repos?page=5>; rel="last"`,
			want: "",
		},
		"returns empty for an empty header": {
			link: "",
			want: "",
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := NextPageURL(c.link)

			if got != c.want {
				t.Errorf("NextPageURL(%q) = %q, want %q", c.link, got, c.want)
			}
		})
	}
}

func TestClientAuthenticatedLogin(t *testing.T) {
	var gotAuth string
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Write([]byte(`{"login":"alice"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client(), server.URL, "dummy-token")
	got, err := client.AuthenticatedLogin(context.Background())

	if err != nil {
		t.Fatalf("AuthenticatedLogin() error = %v", err)
	}
	if got != "alice" {
		t.Errorf("login = %q, want %q", got, "alice")
	}
	if gotPath != "/user" {
		t.Errorf("requested path = %q, want %q", gotPath, "/user")
	}
	if gotAuth != "Bearer dummy-token" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer dummy-token")
	}
}

func TestClientListAccessibleRepos(t *testing.T) {
	var firstQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("page") {
		case "2":
			w.Write([]byte(`[{"name":"repo2","owner":{"login":"acme"},"permissions":{"admin":false}}]`))
		default:
			firstQuery = r.URL.RawQuery
			w.Header().Set("Link", `<http://`+r.Host+`/user/repos?page=2>; rel="next"`)
			w.Write([]byte(`[{"name":"repo1","owner":{"login":"alice"},"permissions":{"admin":true}}]`))
		}
	}))
	defer server.Close()

	client := NewClient(server.Client(), server.URL, "dummy-token")
	got, err := client.ListAccessibleRepos(context.Background())

	if err != nil {
		t.Fatalf("ListAccessibleRepos() error = %v", err)
	}
	want := []Repo{
		{Owner: "alice", Name: "repo1", Admin: true},
		{Owner: "acme", Name: "repo2", Admin: false},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("repos mismatch (-want +got):\n%s", diff)
	}
	if q := firstQuery; !strings.Contains(q, "per_page=100") {
		t.Errorf("first request query = %q, want per_page=100", q)
	}
	if q := firstQuery; !strings.Contains(q, "affiliation=owner") {
		t.Errorf("first request query = %q, want affiliation=owner,...", q)
	}
}

func TestClientListReviewComments(t *testing.T) {
	var firstPath string
	var firstQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("page") {
		case "2":
			w.Write([]byte(`[{"created_at":"2024-02-02T00:00:00Z","commit_id":"sha2","original_commit_id":"orig2","path":"b.go","diff_hunk":"@@ -1 +1 @@\n-a\n+b","body":"second","in_reply_to_id":54321,"user":{"login":"bob","type":"User"}}]`))
		default:
			firstPath = r.URL.Path
			firstQuery = r.URL.Query()
			w.Header().Set("Link", `<http://`+r.Host+`/repos/alice/repo1/pulls/comments?page=2>; rel="next"`)
			w.Write([]byte(`[{"created_at":"2024-01-01T00:00:00Z","commit_id":"sha1","original_commit_id":"orig1","path":"a.go","diff_hunk":"@@ -1,2 +1,3 @@\n func main() {\n+\t// x\n","body":"first","user":{"login":"alice","type":"User"}}]`))
		}
	}))
	defer server.Close()

	client := NewClient(server.Client(), server.URL, "dummy-token")
	got, err := client.ListReviewComments(context.Background(), "alice", "repo1", "2024-01-01T00:00:00Z")

	if err != nil {
		t.Fatalf("ListReviewComments() error = %v", err)
	}
	want := []ReviewComment{
		{CreatedAt: "2024-01-01T00:00:00Z", CommitID: "sha1", OriginalCommitID: "orig1", Path: "a.go", DiffHunk: "@@ -1,2 +1,3 @@\n func main() {\n+\t// x\n", Body: "first", UserLogin: "alice", UserType: "User", IsReply: false},
		{CreatedAt: "2024-02-02T00:00:00Z", CommitID: "sha2", OriginalCommitID: "orig2", Path: "b.go", DiffHunk: "@@ -1 +1 @@\n-a\n+b", Body: "second", UserLogin: "bob", UserType: "User", IsReply: true},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("comments mismatch (-want +got):\n%s", diff)
	}
	if firstPath != "/repos/alice/repo1/pulls/comments" {
		t.Errorf("path = %q, want /repos/alice/repo1/pulls/comments", firstPath)
	}
	if s := firstQuery.Get("since"); s != "2024-01-01T00:00:00Z" {
		t.Errorf("since = %q, want 2024-01-01T00:00:00Z", s)
	}
	if p := firstQuery.Get("per_page"); p != "100" {
		t.Errorf("per_page = %q, want 100", p)
	}
}

func TestClientListReviewCommentsDecodesAnchors(t *testing.T) {
	base := `"created_at":"2024-01-01T00:00:00Z","commit_id":"c1","original_commit_id":"o1","path":"a.go","diff_hunk":"@@ -1 +1 @@","body":"b","user":{"login":"u","type":"User"}`

	cases := map[string]struct {
		fields string
		want   ReviewComment
	}{
		"right single-line decodes original_line and side": {
			fields: `,"original_line":10,"side":"RIGHT"`,
			want: ReviewComment{
				CreatedAt: "2024-01-01T00:00:00Z", CommitID: "c1", OriginalCommitID: "o1", Path: "a.go", DiffHunk: "@@ -1 +1 @@", Body: "b", UserLogin: "u", UserType: "User",
				OriginalLine: 10, Side: "RIGHT",
			},
		},
		"left deletion decodes side LEFT": {
			fields: `,"original_line":5,"side":"LEFT"`,
			want: ReviewComment{
				CreatedAt: "2024-01-01T00:00:00Z", CommitID: "c1", OriginalCommitID: "o1", Path: "a.go", DiffHunk: "@@ -1 +1 @@", Body: "b", UserLogin: "u", UserType: "User",
				OriginalLine: 5, Side: "LEFT",
			},
		},
		"multi-line decodes original_start_line and start_side": {
			fields: `,"original_line":6,"side":"RIGHT","original_start_line":3,"start_side":"LEFT"`,
			want: ReviewComment{
				CreatedAt: "2024-01-01T00:00:00Z", CommitID: "c1", OriginalCommitID: "o1", Path: "a.go", DiffHunk: "@@ -1 +1 @@", Body: "b", UserLogin: "u", UserType: "User",
				OriginalLine: 6, Side: "RIGHT", OriginalStartLine: 3, StartSide: "LEFT",
			},
		},
		"outdated comment with null line/start fields decodes to zero and empty": {
			fields: `,"line":null,"original_line":8,"side":"RIGHT","start_line":null,"original_start_line":null,"start_side":null`,
			want: ReviewComment{
				CreatedAt: "2024-01-01T00:00:00Z", CommitID: "c1", OriginalCommitID: "o1", Path: "a.go", DiffHunk: "@@ -1 +1 @@", Body: "b", UserLogin: "u", UserType: "User",
				OriginalLine: 8, Side: "RIGHT",
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			body := "[{" + base + c.fields + "}]"
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(body))
			}))
			defer server.Close()

			client := NewClient(server.Client(), server.URL, "dummy-token")
			got, err := client.ListReviewComments(context.Background(), "o", "r", "")

			if err != nil {
				t.Fatalf("ListReviewComments() error = %v", err)
			}
			if diff := cmp.Diff([]ReviewComment{c.want}, got); diff != "" {
				t.Errorf("comment mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestClientListReviewCommentsOmitsSinceWhenEmpty(t *testing.T) {
	var hasSince bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasSince = r.URL.Query()["since"]
		w.Write([]byte(`[]`))
	}))
	defer server.Close()

	client := NewClient(server.Client(), server.URL, "dummy-token")
	_, err := client.ListReviewComments(context.Background(), "alice", "repo1", "")

	if err != nil {
		t.Fatalf("ListReviewComments() error = %v", err)
	}
	if hasSince {
		t.Error("since query parameter present, want omitted when since is empty")
	}
}

func TestClientNon2xxIsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"message":"Bad credentials"}`))
	}))
	defer server.Close()

	client := NewClient(server.Client(), server.URL, "dummy-token")
	_, err := client.AuthenticatedLogin(context.Background())

	if err == nil {
		t.Fatal("AuthenticatedLogin() error = nil, want error on 401")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error = %v, want it to mention status 401", err)
	}
}
