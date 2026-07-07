package dump

import (
	"context"
	"errors"
	"testing"

	"github.com/coincheckjp/go-cli-review-tools/github"
	"github.com/google/go-cmp/cmp"
)

func TestExcerptCode(t *testing.T) {
	cases := map[string]struct {
		comment github.ReviewComment
		context int
		want    string
	}{
		"single added line, context 0, returns the plus line": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,2 +1,3 @@\n func main() {\n+\t// x\n",
				OriginalLine: 2, Side: "RIGHT",
			},
			context: 0,
			want:    "+\t// x",
		},
		"single context line, context 0": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,2 +1,3 @@\n func main() {\n+\t// x\n",
				OriginalLine: 1, Side: "RIGHT",
			},
			context: 0,
			want:    " func main() {",
		},
		"left deletion anchor, context 0": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,2 +1,1 @@\n-old line\n kept",
				OriginalLine: 1, Side: "LEFT",
			},
			context: 0,
			want:    "-old line",
		},
		"multi-line right start to right end": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,1 +1,3 @@\n a\n+b\n+c",
				OriginalLine: 3, Side: "RIGHT", OriginalStartLine: 2, StartSide: "RIGHT",
			},
			context: 0,
			want:    "+b\n+c",
		},
		"multi-line left start to right end spanning deletion and addition": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,2 +1,2 @@\n-old\n+new\n tail",
				OriginalLine: 1, Side: "RIGHT", OriginalStartLine: 1, StartSide: "LEFT",
			},
			context: 0,
			want:    "-old\n+new",
		},
		"context 1 includes one line each side": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,3 +1,4 @@\n line1\n line2\n+line3\n line4",
				OriginalLine: 3, Side: "RIGHT",
			},
			context: 1,
			want:    " line2\n+line3\n line4",
		},
		"context clipped at hunk top": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,2 +1,2 @@\n first\n+second",
				OriginalLine: 1, Side: "RIGHT",
			},
			context: 2,
			want:    " first\n+second",
		},
		"context clipped at hunk bottom": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,2 +1,2 @@\n first\n+second",
				OriginalLine: 2, Side: "RIGHT",
			},
			context: 2,
			want:    " first\n+second",
		},
		"blank context line preserved as single space": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,3 +1,3 @@\n a\n \n+b",
				OriginalLine: 3, Side: "RIGHT",
			},
			context: 1,
			want:    " \n+b",
		},
		"trailing newline empty element ignored": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,1 +1,2 @@\n a\n+b\n",
				OriginalLine: 2, Side: "RIGHT",
			},
			context: 3,
			want:    " a\n+b",
		},
		"header without line counts": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1 +1 @@\n-a\n+b",
				OriginalLine: 1, Side: "RIGHT",
			},
			context: 0,
			want:    "+b",
		},
		"header with trailing function context ignored": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,2 +1,3 @@ func main() {\n ctx\n+added",
				OriginalLine: 2, Side: "RIGHT",
			},
			context: 0,
			want:    "+added",
		},
		"fallback: original_line zero returns full hunk": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1 +1 @@\n-a\n+b",
				OriginalLine: 0,
			},
			context: 0,
			want:    "@@ -1 +1 @@\n-a\n+b",
		},
		"fallback: unparsable header returns full hunk": {
			comment: github.ReviewComment{
				DiffHunk:     "no header here\n+b",
				OriginalLine: 1, Side: "RIGHT",
			},
			context: 0,
			want:    "no header here\n+b",
		},
		"fallback: anchor not found returns full hunk": {
			comment: github.ReviewComment{
				DiffHunk:     "@@ -1,1 +1,1 @@\n a",
				OriginalLine: 99, Side: "RIGHT",
			},
			context: 0,
			want:    "@@ -1,1 +1,1 @@\n a",
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := ExcerptCode(c.comment, c.context)

			if got != c.want {
				t.Errorf("ExcerptCode() =\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

func TestExcerptComments(t *testing.T) {
	comments := []github.ReviewComment{
		{DiffHunk: "@@ -1,2 +1,3 @@\n a\n+b\n c", Body: "on b", OriginalLine: 2, Side: "RIGHT"},
		{DiffHunk: "@@ -1,1 +1,1 @@\n only", Body: "on only", OriginalLine: 1, Side: "RIGHT"},
	}
	lister := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		return comments, nil
	}

	cases := map[string]struct {
		lister  ReviewCommentsLister
		context int
		want    []github.ReviewComment
	}{
		"rewrites each comment DiffHunk to the excerpt": {
			lister:  lister,
			context: 0,
			want: []github.ReviewComment{
				{DiffHunk: "+b", Body: "on b", OriginalLine: 2, Side: "RIGHT"},
				{DiffHunk: " only", Body: "on only", OriginalLine: 1, Side: "RIGHT"},
			},
		},
		"applies context width": {
			lister:  lister,
			context: 1,
			want: []github.ReviewComment{
				{DiffHunk: " a\n+b\n c", Body: "on b", OriginalLine: 2, Side: "RIGHT"},
				{DiffHunk: " only", Body: "on only", OriginalLine: 1, Side: "RIGHT"},
			},
		},
		"no comments passes through": {
			lister: func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
				return nil, nil
			},
			context: 0,
			want:    nil,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ExcerptComments(c.lister, c.context)(context.Background(), "o", "r", "")

			if err != nil {
				t.Fatalf("ExcerptComments lister error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("excerpted comments mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestExcerptCommentsPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	lister := func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		return nil, wantErr
	}

	_, err := ExcerptComments(lister, 0)(context.Background(), "o", "r", "")

	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want it to wrap %v", err, wantErr)
	}
}
