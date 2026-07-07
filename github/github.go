package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Client is a minimal GitHub REST API client. It is stateless apart from its
// injected collaborators and target endpoint.
type Client struct {
	HTTPClient *http.Client
	BaseURL    string
	Token      string
}

// NewClient builds a Client. All collaborators are required: a nil HTTP client
// or an empty base URL or token is a programming error and panics, so that
// invalid wiring fails fast at the call site rather than at request time.
func NewClient(httpClient *http.Client, baseURL, token string) *Client {
	if httpClient == nil {
		panic("github.NewClient: httpClient must not be nil")
	}
	if baseURL == "" {
		panic("github.NewClient: baseURL must not be empty")
	}
	if token == "" {
		panic("github.NewClient: token must not be empty")
	}
	return &Client{HTTPClient: httpClient, BaseURL: baseURL, Token: token}
}

// get issues an authenticated GET request and returns the response on a 2xx
// status. On a non-2xx status it consumes and closes the body and returns an
// error carrying the status and a snippet of the body. On success the caller
// owns the response body and must close it.
func (c *Client) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("github: GET %s: %w", url, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: GET %s: %w", url, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		return nil, fmt.Errorf("github: GET %s: status %d: %s", url, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return resp, nil
}

// GetPages walks a paginated endpoint starting at startURL, invoking onPage
// with each page's response body and following the rel="next" Link until it is
// exhausted. onPage must fully consume the body before returning, because the
// body is closed once onPage returns for each page.
func (c *Client) GetPages(ctx context.Context, startURL string, onPage func(body io.Reader) error) error {
	pageURL := startURL
	for pageURL != "" {
		resp, err := c.get(ctx, pageURL)
		if err != nil {
			return err
		}

		err = onPage(resp.Body)
		link := resp.Header.Get("Link")
		resp.Body.Close()
		if err != nil {
			return err
		}
		pageURL = NextPageURL(link)
	}
	return nil
}

// Repo identifies a repository by its owner login and name. Admin reports
// whether the authenticated user has admin permission on it.
type Repo struct {
	Owner string
	Name  string
	Admin bool
}

// ListAccessibleRepos returns every repository the token can access as owner,
// collaborator, or organization member, following pagination to the end.
func (c *Client) ListAccessibleRepos(ctx context.Context) ([]Repo, error) {
	startURL := c.BaseURL + "/user/repos?per_page=100&affiliation=owner,collaborator,organization_member"

	var repos []Repo
	err := c.GetPages(ctx, startURL, func(body io.Reader) error {
		var page []struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
			Permissions struct {
				Admin bool `json:"admin"`
			} `json:"permissions"`
		}
		if err := json.NewDecoder(body).Decode(&page); err != nil {
			return fmt.Errorf("github: decode /user/repos: %w", err)
		}
		for _, r := range page {
			repos = append(repos, Repo{Owner: r.Owner.Login, Name: r.Name, Admin: r.Permissions.Admin})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return repos, nil
}

// ReviewComment is a single inline pull request review comment. IsReply reports
// whether the comment is a reply to another inline comment (as opposed to a
// comment that starts a review thread).
//
// OriginalLine/OriginalStartLine and Side/StartSide anchor the comment within
// DiffHunk. They are the "original" anchors (relative to OriginalCommitID, the
// same commit DiffHunk is cut from), so they stay populated even for outdated
// comments whose current-diff Line/StartLine have gone null. OriginalStartLine
// and StartSide are set only for multi-line comments; they are 0 and "" for
// single-line comments. Side defaults to "RIGHT" on the API but is left as the
// decoded value here ("" when absent).
type ReviewComment struct {
	CreatedAt         string
	OriginalCommitID  string
	CommitID          string
	Path              string
	DiffHunk          string
	Body              string
	UserLogin         string
	UserType          string
	IsReply           bool
	OriginalLine      int
	OriginalStartLine int
	Side              string
	StartSide         string
}

// ListReviewComments returns every inline review comment on the given
// repository, following pagination to the end. When since is non-empty it is
// forwarded to the API (which filters by the comment's updated-at time).
func (c *Client) ListReviewComments(ctx context.Context, owner, repo, since string) ([]ReviewComment, error) {
	q := url.Values{}
	q.Set("per_page", "100")
	q.Set("sort", "created")
	q.Set("direction", "asc")
	if since != "" {
		q.Set("since", since)
	}
	startURL := fmt.Sprintf("%s/repos/%s/%s/pulls/comments?%s",
		c.BaseURL, url.PathEscape(owner), url.PathEscape(repo), q.Encode())

	var comments []ReviewComment
	err := c.GetPages(ctx, startURL, func(body io.Reader) error {
		var page []struct {
			CreatedAt         string `json:"created_at"`
			CommitID          string `json:"commit_id"`
			OriginalCommitID  string `json:"original_commit_id"`
			Path              string `json:"path"`
			DiffHunk          string `json:"diff_hunk"`
			Body              string `json:"body"`
			InReplyToID       int64  `json:"in_reply_to_id"`
			OriginalLine      int    `json:"original_line"`
			OriginalStartLine int    `json:"original_start_line"`
			Side              string `json:"side"`
			StartSide         string `json:"start_side"`
			User              struct {
				Login string `json:"login"`
				Type  string `json:"type"`
			} `json:"user"`
		}
		if err := json.NewDecoder(body).Decode(&page); err != nil {
			return fmt.Errorf("github: decode pulls/comments: %w", err)
		}
		for _, cm := range page {
			comments = append(comments, ReviewComment{
				CreatedAt:         cm.CreatedAt,
				OriginalCommitID:  cm.OriginalCommitID,
				CommitID:          cm.CommitID,
				Path:              cm.Path,
				DiffHunk:          cm.DiffHunk,
				Body:              cm.Body,
				UserLogin:         cm.User.Login,
				UserType:          cm.User.Type,
				IsReply:           cm.InReplyToID != 0,
				OriginalLine:      cm.OriginalLine,
				OriginalStartLine: cm.OriginalStartLine,
				Side:              cm.Side,
				StartSide:         cm.StartSide,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return comments, nil
}

// AuthenticatedLogin returns the login of the user the token authenticates as.
func (c *Client) AuthenticatedLogin(ctx context.Context) (string, error) {
	resp, err := c.get(ctx, c.BaseURL+"/user")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var user struct {
		Login string `json:"login"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "", fmt.Errorf("github: decode /user: %w", err)
	}
	return user.Login, nil
}

// BaseURLForHost maps a GitHub host to its REST API base URL.
//
//   - A value already containing a scheme ("://") is returned verbatim.
//     This lets callers point the client at a test server or a custom endpoint.
//   - "github.com" (or an empty host) maps to the public API host.
//   - Any other host is treated as GitHub Enterprise Server ("/api/v3").
func BaseURLForHost(host string) string {
	if strings.Contains(host, "://") {
		return host
	}
	if host == "" || host == "github.com" {
		return "https://api.github.com"
	}
	return "https://" + host + "/api/v3"
}

// NextPageURL extracts the URL of the rel="next" link from an RFC 5988 Link
// header (as returned by GitHub's paginated endpoints). It returns "" when the
// header is empty or has no next link.
func NextPageURL(linkHeader string) string {
	for _, part := range strings.Split(linkHeader, ",") {
		segments := strings.Split(part, ";")
		if len(segments) < 2 {
			continue
		}

		isNext := false
		for _, seg := range segments[1:] {
			if strings.TrimSpace(seg) == `rel="next"` {
				isNext = true
				break
			}
		}
		if !isNext {
			continue
		}

		url := strings.TrimSpace(segments[0])
		if strings.HasPrefix(url, "<") && strings.HasSuffix(url, ">") {
			return url[1 : len(url)-1]
		}
	}
	return ""
}

// IsBot reports whether a comment author is a bot account, given its login and
// user type as reported by the GitHub API. A bot is identified either by the
// user type "Bot" or by a login suffixed with "[bot]".
func IsBot(login, userType string) bool {
	return userType == "Bot" || strings.HasSuffix(login, "[bot]")
}
