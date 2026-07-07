package dump

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/coincheckjp/go-cli-review-tools/github"
)

// hunkHeaderRE matches a unified-diff hunk header, capturing the old and new
// start line numbers. It tolerates an omitted line count ("@@ -1 +1 @@") and
// any trailing function context after the second "@@".
var hunkHeaderRE = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// HunkLine is one body line of a diff hunk together with the line numbers it
// occupies. OldLine is the line's number on the LEFT (old) side and NewLine on
// the RIGHT (new) side; each is 0 when the line has no number on that side
// (an added line has no OldLine, a deleted line no NewLine, a context line
// both). Text is the raw line including its leading diff marker.
type HunkLine struct {
	Text    string
	OldLine int
	NewLine int
}

// ParseHunk parses a GitHub diff hunk into its numbered body lines. It returns
// ok=false when the first line is not a parseable hunk header. Lines are
// classified strictly by their leading marker: '+' advances the new side, '-'
// the old side, a leading space advances both (a context line), and a "\"
// marker ("\ No newline at end of file") carries no number. Empty elements
// (e.g. the artifact of a trailing newline) are dropped. A further "@@" header
// inside the hunk re-seeds both counters.
func ParseHunk(diffHunk string) ([]HunkLine, bool) {
	lines := strings.Split(diffHunk, "\n")
	m := hunkHeaderRE.FindStringSubmatch(lines[0])
	if m == nil {
		return nil, false
	}
	oldNum, _ := strconv.Atoi(m[1])
	newNum, _ := strconv.Atoi(m[2])

	var body []HunkLine
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		hl := HunkLine{Text: line}
		switch line[0] {
		case '+':
			hl.NewLine = newNum
			newNum++
		case '-':
			hl.OldLine = oldNum
			oldNum++
		case '\\':
			// "\ No newline at end of file": no line number on either side.
		case '@':
			if h := hunkHeaderRE.FindStringSubmatch(line); h != nil {
				oldNum, _ = strconv.Atoi(h[1])
				newNum, _ = strconv.Atoi(h[2])
			}
		default:
			// A leading space (context line) and anything else are treated as
			// occupying both sides.
			hl.OldLine = oldNum
			hl.NewLine = newNum
			oldNum++
			newNum++
		}
		body = append(body, hl)
	}
	return body, true
}

// AnchorIndex returns the index of the body line anchored by (side, line), or
// -1 when no line matches. side "LEFT" matches on the old side, any other value
// (GitHub defaults to "RIGHT") matches on the new side.
func AnchorIndex(lines []HunkLine, side string, line int) int {
	for i, hl := range lines {
		n := hl.NewLine
		if side == "LEFT" {
			n = hl.OldLine
		}
		if n == line {
			return i
		}
	}
	return -1
}

// ExcerptComments decorates a ReviewCommentsLister, rewriting each comment's
// DiffHunk to ExcerptCode's narrowed excerpt (widened by contextLines). It
// composes independently of FilterComments, so callers can layer both.
func ExcerptComments(lister ReviewCommentsLister, contextLines int) ReviewCommentsLister {
	return func(ctx context.Context, owner, repo, since string) ([]github.ReviewComment, error) {
		comments, err := lister(ctx, owner, repo, since)
		if err != nil {
			return nil, err
		}
		if comments == nil {
			return nil, nil
		}
		out := make([]github.ReviewComment, len(comments))
		for i, c := range comments {
			c.DiffHunk = ExcerptCode(c, contextLines)
			out[i] = c
		}
		return out, nil
	}
}

// ExcerptCode narrows a review comment's diff hunk to only the line(s) the
// comment refers to, widened by context lines above and below (as with
// grep -C). The comment's anchors are the original-diff line numbers
// (OriginalLine/OriginalStartLine with Side/StartSide), which is what DiffHunk
// is cut from. It returns the whole hunk unchanged when the comment cannot be
// anchored: no OriginalLine, an unparseable header, or an anchor absent from
// the hunk.
func ExcerptCode(c github.ReviewComment, contextLines int) string {
	if c.OriginalLine == 0 {
		return c.DiffHunk
	}
	lines, ok := ParseHunk(c.DiffHunk)
	if !ok || len(lines) == 0 {
		return c.DiffHunk
	}

	endSide := c.Side
	if endSide == "" {
		endSide = "RIGHT"
	}
	startSide := c.StartSide
	if startSide == "" {
		startSide = endSide
	}
	startLine := c.OriginalStartLine
	if startLine == 0 {
		startLine = c.OriginalLine
	}

	endIdx := AnchorIndex(lines, endSide, c.OriginalLine)
	startIdx := AnchorIndex(lines, startSide, startLine)
	if endIdx < 0 || startIdx < 0 {
		return c.DiffHunk
	}

	lo, hi := startIdx, endIdx
	if lo > hi {
		lo, hi = hi, lo
	}
	lo -= contextLines
	if lo < 0 {
		lo = 0
	}
	hi += contextLines
	if hi > len(lines)-1 {
		hi = len(lines) - 1
	}

	texts := make([]string, 0, hi-lo+1)
	for _, hl := range lines[lo : hi+1] {
		texts = append(texts, hl.Text)
	}
	return strings.Join(texts, "\n")
}
