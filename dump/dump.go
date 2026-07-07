package dump

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/github"
)

// Row is a single dumped review comment, one output record.
type Row struct {
	Date      string
	Owner     string
	Repo      string
	Rev       string
	Path      string
	Code      string
	Commenter string
	Comment   string
}

// TSVHeader is the header row emitted by WriteTSV when a header is requested.
var TSVHeader = []string{"date", "owner", "repo", "rev", "path", "code", "commenter", "comment"}

// WriteTSV writes rows as TSV using a csv.Writer with a tab delimiter, so that
// fields containing tabs or newlines (e.g. multi-line diff hunks) are quoted
// correctly. When header is true the header row is written first.
func WriteTSV(w io.Writer, rows []Row, header bool) error {
	cw := csv.NewWriter(w)
	cw.Comma = '\t'

	if header {
		if err := cw.Write(TSVHeader); err != nil {
			return fmt.Errorf("dump.WriteTSV: %w", err)
		}
	}
	for _, r := range rows {
		record := []string{r.Date, r.Owner, r.Repo, r.Rev, r.Path, r.Code, r.Commenter, r.Comment}
		if err := cw.Write(record); err != nil {
			return fmt.Errorf("dump.WriteTSV: %w", err)
		}
	}

	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("dump.WriteTSV: %w", err)
	}
	return nil
}

// RepoFilter reports whether a repository should be kept.
type RepoFilter func(github.Repo) bool

// SlugMatchFilter keeps repositories whose "owner/name" slug matches re. The
// match is unanchored (a substring match) unless re anchors it with ^/$.
func SlugMatchFilter(re *regexp.Regexp) RepoFilter {
	return func(r github.Repo) bool {
		return re.MatchString(r.Owner + "/" + r.Name)
	}
}

// AdminFilter keeps repositories the authenticated user administers.
func AdminFilter() RepoFilter {
	return func(r github.Repo) bool {
		return r.Admin
	}
}

// OwnerFilter keeps repositories whose owner is one of owners, matched
// case-insensitively. With no owners it keeps nothing.
func OwnerFilter(owners ...string) RepoFilter {
	wanted := make(map[string]bool, len(owners))
	for _, o := range owners {
		wanted[strings.ToLower(o)] = true
	}
	return func(r github.Repo) bool {
		return wanted[strings.ToLower(r.Owner)]
	}
}

// ReposLister lists the repositories to consider. It matches the method value
// github.(*Client).ListAccessibleRepos.
type ReposLister func(ctx context.Context) ([]github.Repo, error)

// FilterRepos decorates a ReposLister, keeping only repositories that satisfy
// every filter (logical AND). With no filters it passes all repositories
// through unchanged.
func FilterRepos(lister ReposLister, filters ...RepoFilter) ReposLister {
	return func(ctx context.Context) ([]github.Repo, error) {
		repos, err := lister(ctx)
		if err != nil {
			return nil, err
		}
		if len(filters) == 0 {
			return repos, nil
		}

		var kept []github.Repo
		for _, r := range repos {
			keep := true
			for _, f := range filters {
				if !f(r) {
					keep = false
					break
				}
			}
			if keep {
				kept = append(kept, r)
			}
		}
		return kept, nil
	}
}

// ReviewCommentsLister lists a repository's inline review comments. It matches
// the method value github.(*Client).ListReviewComments.
type ReviewCommentsLister func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error)

// CommentFilter reports whether a review comment should be kept.
type CommentFilter func(github.ReviewComment) bool

// NotBotFilter keeps comments whose author is not a bot.
func NotBotFilter() CommentFilter {
	return func(c github.ReviewComment) bool {
		return !github.IsBot(c.UserLogin, c.UserType)
	}
}

// NotReplyFilter keeps comments that start a review thread, dropping replies to
// other inline comments.
func NotReplyFilter() CommentFilter {
	return func(c github.ReviewComment) bool {
		return !c.IsReply
	}
}

// FilterComments decorates a ReviewCommentsLister, keeping only comments that
// satisfy every filter (logical AND). With no filters it passes all comments
// through unchanged.
func FilterComments(lister ReviewCommentsLister, filters ...CommentFilter) ReviewCommentsLister {
	return func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		comments, err := lister(ctx, owner, repo, since)
		if err != nil {
			return nil, err
		}
		if len(filters) == 0 {
			return comments, nil
		}

		var kept []github.ReviewComment
		for _, c := range comments {
			keep := true
			for _, f := range filters {
				if !f(c) {
					keep = false
					break
				}
			}
			if keep {
				kept = append(kept, c)
			}
		}
		return kept, nil
	}
}

// LoginResolver resolves the login to use as the default owner. It matches the
// method value github.(*Client).AuthenticatedLogin.
type LoginResolver func(ctx context.Context) (string, error)

// Run is the interface-agnostic dump operation: when owners is empty it resolves
// the default owner via resolveLogin, keeps repositories matching that owner AND
// every extra filter, collects their review comments, and writes them to out as
// TSV (with a header when header is true). It carries no presentation or logging
// concerns so it can be reused behind any interface.
func Run(ctx context.Context, out io.Writer, owners []string, since string, header bool, resolveLogin LoginResolver, listRepos ReposLister, listComments ReviewCommentsLister, filters ...RepoFilter) error {
	if len(owners) == 0 {
		login, err := resolveLogin(ctx)
		if err != nil {
			return fmt.Errorf("dump.Run: %w", err)
		}
		owners = []string{login}
	}

	keep := append([]RepoFilter{OwnerFilter(owners...)}, filters...)
	comments := FilterComments(listComments, NotBotFilter(), NotReplyFilter())
	rows, err := Collect(ctx, since, FilterRepos(listRepos, keep...), comments)
	if err != nil {
		return err
	}
	return WriteTSV(out, rows, header)
}

// Collect lists repositories, then for each lists its review comments and maps
// them to rows. Selection is the caller's concern: decorate listRepos with
// FilterRepos and listComments with FilterComments to narrow what is collected.
func Collect(ctx context.Context, since string, listRepos ReposLister, listComments ReviewCommentsLister) ([]Row, error) {
	repos, err := listRepos(ctx)
	if err != nil {
		return nil, fmt.Errorf("dump.Collect: %w", err)
	}

	var rows []Row
	for _, repo := range repos {
		comments, err := listComments(ctx, repo.Owner, repo.Name, since)
		if err != nil {
			return nil, fmt.Errorf("dump.Collect: %w", err)
		}

		for _, cm := range comments {
			rows = append(rows, Row{
				Date:      cm.CreatedAt,
				Owner:     repo.Owner,
				Repo:      repo.Name,
				Rev:       cm.OriginalCommitID,
				Path:      cm.Path,
				Code:      cm.DiffHunk,
				Commenter: cm.UserLogin,
				Comment:   cm.Body,
			})
		}
	}
	return rows, nil
}
