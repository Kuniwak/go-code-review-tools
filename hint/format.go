package hint

import "fmt"

// Format is an output format shared by gcrhhint and gcrhrules.
type Format string

const (
	FormatMarkdown Format = "markdown"
	FormatTSV      Format = "tsv"
)

// ParseFormat resolves a -format flag value to a Format; any other value is an
// error.
func ParseFormat(s string) (Format, error) {
	switch f := Format(s); f {
	case FormatMarkdown, FormatTSV:
		return f, nil
	default:
		return "", fmt.Errorf("hint.ParseFormat: unknown format %q, want %s or %s", s, FormatMarkdown, FormatTSV)
	}
}
