package dump

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"regexp"
	"testing"

	"github.com/coincheckjp/go-cli-review-tools/github"
	"github.com/google/go-cmp/cmp"
)

func TestSlugMatchFilter(t *testing.T) {
	cases := map[string]struct {
		owner   string
		name    string
		pattern string
		want    bool
	}{
		"anchored prefix on owner/name matches": {
			owner: "acme", name: "foo-api", pattern: `^acme/foo-`, want: true,
		},
		"non-matching pattern is rejected": {
			owner: "acme", name: "foo-api", pattern: `^bar/`, want: false,
		},
		"case-insensitive flag matches": {
			owner: "Acme", name: "Foo", pattern: `(?i)acme/foo`, want: true,
		},
		"unanchored pattern matches substring of the name": {
			owner: "x", name: "payment-service", pattern: `payment`, want: true,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			re := regexp.MustCompile(c.pattern)
			got := SlugMatchFilter(re)(github.Repo{Owner: c.owner, Name: c.name})

			if got != c.want {
				t.Errorf("SlugMatchFilter(%q) on %q/%q = %t, want %t", c.pattern, c.owner, c.name, got, c.want)
			}
		})
	}
}

func TestFilterRepos(t *testing.T) {
	repos := []github.Repo{
		{Owner: "acme", Name: "foo", Admin: true},
		{Owner: "acme", Name: "bar", Admin: false},
		{Owner: "x", Name: "baz", Admin: true},
	}
	lister := func(ctx context.Context) ([]github.Repo, error) { return repos, nil }

	cases := map[string]struct {
		filters []RepoFilter
		want    []github.Repo
	}{
		"no filters passes all through": {
			filters: nil,
			want:    repos,
		},
		"single admin filter": {
			filters: []RepoFilter{AdminFilter()},
			want: []github.Repo{
				{Owner: "acme", Name: "foo", Admin: true},
				{Owner: "x", Name: "baz", Admin: true},
			},
		},
		"multiple filters AND together": {
			filters: []RepoFilter{SlugMatchFilter(regexp.MustCompile(`^acme/`)), AdminFilter()},
			want: []github.Repo{
				{Owner: "acme", Name: "foo", Admin: true},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := FilterRepos(lister, c.filters...)(context.Background())

			if err != nil {
				t.Fatalf("FilterRepos lister error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("filtered repos mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFilterReposPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	lister := func(ctx context.Context) ([]github.Repo, error) { return nil, wantErr }

	_, err := FilterRepos(lister, AdminFilter())(context.Background())

	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want it to wrap %v", err, wantErr)
	}
}

func TestAdminFilter(t *testing.T) {
	cases := map[string]struct {
		admin bool
		want  bool
	}{
		"admin repo is kept":     {admin: true, want: true},
		"non-admin repo dropped": {admin: false, want: false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := AdminFilter()(github.Repo{Owner: "o", Name: "r", Admin: c.admin})

			if got != c.want {
				t.Errorf("AdminFilter() on admin=%t = %t, want %t", c.admin, got, c.want)
			}
		})
	}
}

func TestOwnerFilter(t *testing.T) {
	cases := map[string]struct {
		owners []string
		owner  string
		want   bool
	}{
		"exact owner matches":       {owners: []string{"alice", "acme"}, owner: "alice", want: true},
		"case-insensitive match":    {owners: []string{"alice", "acme"}, owner: "ACME", want: true},
		"non-listed owner rejected": {owners: []string{"alice"}, owner: "bob", want: false},
		"no owners keeps nothing":   {owners: nil, owner: "alice", want: false},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := OwnerFilter(c.owners...)(github.Repo{Owner: c.owner, Name: "r"})

			if got != c.want {
				t.Errorf("OwnerFilter(%v) on owner %q = %t, want %t", c.owners, c.owner, got, c.want)
			}
		})
	}
}

func TestFilterComments(t *testing.T) {
	comments := []github.ReviewComment{
		{Body: "human", UserLogin: "alice", UserType: "User"},
		{Body: "bot", UserLogin: "dependabot[bot]", UserType: "Bot"},
		{Body: "reply", UserLogin: "alice", UserType: "User", IsReply: true},
	}
	lister := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		return comments, nil
	}

	cases := map[string]struct {
		filters []CommentFilter
		want    []github.ReviewComment
	}{
		"no filters passes all through": {
			filters: nil,
			want:    comments,
		},
		"NotBotFilter drops bot authors": {
			filters: []CommentFilter{NotBotFilter()},
			want: []github.ReviewComment{
				{Body: "human", UserLogin: "alice", UserType: "User"},
				{Body: "reply", UserLogin: "alice", UserType: "User", IsReply: true},
			},
		},
		"NotReplyFilter drops replies": {
			filters: []CommentFilter{NotReplyFilter()},
			want: []github.ReviewComment{
				{Body: "human", UserLogin: "alice", UserType: "User"},
				{Body: "bot", UserLogin: "dependabot[bot]", UserType: "Bot"},
			},
		},
		"NotBotFilter and NotReplyFilter AND together": {
			filters: []CommentFilter{NotBotFilter(), NotReplyFilter()},
			want: []github.ReviewComment{
				{Body: "human", UserLogin: "alice", UserType: "User"},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := FilterComments(lister, c.filters...)(context.Background(), "o", "r", "")

			if err != nil {
				t.Fatalf("FilterComments lister error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("filtered comments mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFilterCommentsPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	lister := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		return nil, wantErr
	}

	_, err := FilterComments(lister, NotBotFilter())(context.Background(), "o", "r", "")

	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want it to wrap %v", err, wantErr)
	}
}

func TestCollect(t *testing.T) {
	listRepos := func(ctx context.Context) ([]github.Repo, error) {
		return []github.Repo{
			{Owner: "alice", Name: "repo1"},
			{Owner: "acme", Name: "repo2"},
		}, nil
	}

	var calls []string
	listComments := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		calls = append(calls, owner+"/"+repo)
		switch owner + "/" + repo {
		case "alice/repo1":
			return []github.ReviewComment{
				{CreatedAt: "2024-01-01T00:00:00Z", OriginalCommitID: "o1", Path: "a.go", DiffHunk: "@@ hunk1", Body: "nit", UserLogin: "rev1", UserType: "User"},
			}, nil
		case "acme/repo2":
			return []github.ReviewComment{
				{CreatedAt: "2024-02-01T00:00:00Z", OriginalCommitID: "o3", Path: "b.go", DiffHunk: "@@ hunk3", Body: "fix", UserLogin: "rev2", UserType: "User"},
			}, nil
		}
		return nil, nil
	}

	got, err := Collect(context.Background(), "since-value", listRepos, listComments)

	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	// Collect does not filter; it maps every listed repo's comments to rows.
	// Comment-level exclusion (bots, replies) is FilterComments' concern.
	want := []Row{
		{Date: "2024-01-01T00:00:00Z", Owner: "alice", Repo: "repo1", Rev: "o1", Path: "a.go", Code: "@@ hunk1", Commenter: "rev1", Comment: "nit"},
		{Date: "2024-02-01T00:00:00Z", Owner: "acme", Repo: "repo2", Rev: "o3", Path: "b.go", Code: "@@ hunk3", Commenter: "rev2", Comment: "fix"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("rows mismatch (-want +got):\n%s", diff)
	}

	wantCalls := []string{"alice/repo1", "acme/repo2"}
	if diff := cmp.Diff(wantCalls, calls); diff != "" {
		t.Errorf("listComments calls mismatch (-want +got):\n%s", diff)
	}
}

func TestCollectPropagatesReposError(t *testing.T) {
	wantErr := errors.New("boom")
	listRepos := func(ctx context.Context) ([]github.Repo, error) {
		return nil, wantErr
	}
	listComments := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		t.Fatal("listComments should not be called when listRepos fails")
		return nil, nil
	}

	_, err := Collect(context.Background(), "", listRepos, listComments)

	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want it to wrap %v", err, wantErr)
	}
}

func TestCollectPropagatesCommentsError(t *testing.T) {
	wantErr := errors.New("boom")
	listRepos := func(ctx context.Context) ([]github.Repo, error) {
		return []github.Repo{{Owner: "alice", Name: "repo1"}}, nil
	}
	listComments := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		return nil, wantErr
	}

	_, err := Collect(context.Background(), "", listRepos, listComments)

	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want it to wrap %v", err, wantErr)
	}
}

func TestWriteTSV(t *testing.T) {
	multiline := Row{
		Date: "2024-01-01T00:00:00Z", Owner: "alice", Repo: "repo1", Rev: "o1",
		Path: "a.go", Code: "@@ -1 +1 @@\n-a\n+b", Commenter: "rev1", Comment: "needs\tfix",
	}

	cases := map[string]struct {
		rows   []Row
		header bool
		want   [][]string
	}{
		"without header": {
			rows:   []Row{multiline},
			header: false,
			want: [][]string{
				{"2024-01-01T00:00:00Z", "alice", "repo1", "o1", "a.go", "@@ -1 +1 @@\n-a\n+b", "rev1", "needs\tfix"},
			},
		},
		"with header": {
			rows:   []Row{multiline},
			header: true,
			want: [][]string{
				{"date", "owner", "repo", "rev", "path", "code", "commenter", "comment"},
				{"2024-01-01T00:00:00Z", "alice", "repo1", "o1", "a.go", "@@ -1 +1 @@\n-a\n+b", "rev1", "needs\tfix"},
			},
		},
		"header only when no rows": {
			rows:   nil,
			header: true,
			want: [][]string{
				{"date", "owner", "repo", "rev", "path", "code", "commenter", "comment"},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteTSV(&buf, c.rows, c.header); err != nil {
				t.Fatalf("WriteTSV() error = %v", err)
			}

			reader := csv.NewReader(&buf)
			reader.Comma = '\t'
			reader.FieldsPerRecord = -1
			got, err := reader.ReadAll()
			if err != nil {
				t.Fatalf("parse TSV back: %v", err)
			}

			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("records mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRunResolvesDefaultOwnerWhenOwnersEmpty(t *testing.T) {
	var resolveCalled bool
	resolveLogin := func(ctx context.Context) (string, error) {
		resolveCalled = true
		return "me", nil
	}
	listRepos := func(ctx context.Context) ([]github.Repo, error) {
		return []github.Repo{{Owner: "me", Name: "repo1"}}, nil
	}
	listComments := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		return []github.ReviewComment{
			{CreatedAt: "2024-01-01T00:00:00Z", OriginalCommitID: "o1", Path: "a.go", DiffHunk: "@@ x", Body: "nit", UserLogin: "rev", UserType: "User"},
		}, nil
	}

	var buf bytes.Buffer
	err := Run(context.Background(), &buf, nil, "", false, resolveLogin, listRepos, listComments)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !resolveCalled {
		t.Error("resolveLogin was not called for empty owners")
	}
	want := "2024-01-01T00:00:00Z\tme\trepo1\to1\ta.go\t@@ x\trev\tnit\n"
	if buf.String() != want {
		t.Error(cmp.Diff(want, buf.String()))
	}
}

func TestRunUsesProvidedOwnersAndFiltersByOwner(t *testing.T) {
	resolveLogin := func(ctx context.Context) (string, error) {
		t.Fatal("resolveLogin must not be called when owners are provided")
		return "", nil
	}
	listRepos := func(ctx context.Context) ([]github.Repo, error) {
		return []github.Repo{
			{Owner: "alice", Name: "repo1"},
			{Owner: "bob", Name: "repo2"},
		}, nil
	}
	var calls []string
	listComments := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		calls = append(calls, owner+"/"+repo)
		if owner+"/"+repo == "alice/repo1" {
			return []github.ReviewComment{
				{CreatedAt: "2024-01-01T00:00:00Z", OriginalCommitID: "o1", Path: "a.go", DiffHunk: "@@ x", Body: "nit", UserLogin: "rev", UserType: "User"},
			}, nil
		}
		return nil, nil
	}

	var buf bytes.Buffer
	err := Run(context.Background(), &buf, []string{"alice"}, "", false, resolveLogin, listRepos, listComments)

	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	want := "2024-01-01T00:00:00Z\talice\trepo1\to1\ta.go\t@@ x\trev\tnit\n"
	if buf.String() != want {
		t.Error(cmp.Diff(want, buf.String()))
	}
	// bob/repo2 is excluded by the owner filter, so its comments are never listed.
	wantCalls := []string{"alice/repo1"}
	if diff := cmp.Diff(wantCalls, calls); diff != "" {
		t.Errorf("listComments calls mismatch (-want +got):\n%s", diff)
	}
}

func TestRunPropagatesResolveError(t *testing.T) {
	wantErr := errors.New("boom")
	resolveLogin := func(ctx context.Context) (string, error) {
		return "", wantErr
	}
	listRepos := func(ctx context.Context) ([]github.Repo, error) {
		t.Fatal("listRepos must not be called when resolveLogin fails")
		return nil, nil
	}
	listComments := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		return nil, nil
	}

	var buf bytes.Buffer
	err := Run(context.Background(), &buf, nil, "", false, resolveLogin, listRepos, listComments)

	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want it to wrap %v", err, wantErr)
	}
}

func TestWriteTSVUsesTabSeparatorAndTrailingNewline(t *testing.T) {
	rows := []Row{{Date: "d", Owner: "o", Repo: "r", Rev: "v", Path: "p", Code: "c", Commenter: "u", Comment: "m"}}

	var buf bytes.Buffer
	if err := WriteTSV(&buf, rows, false); err != nil {
		t.Fatalf("WriteTSV() error = %v", err)
	}

	want := "d\to\tr\tv\tp\tc\tu\tm\n"
	if buf.String() != want {
		t.Error(cmp.Diff(want, buf.String()))
	}
}
