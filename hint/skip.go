package hint

import (
	"regexp"
	"strings"
)

// generatedRE matches the standard "generated code" marker line.
var generatedRE = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// IsGenerated reports whether src is generated code, identified by a
// "// Code generated ... DO NOT EDIT." line appearing before the package
// clause (the convention cmd/go recognizes). Generated code should not be
// reviewed, so callers skip it.
func IsGenerated(src string) bool {
	for _, line := range headerLines(src) {
		if generatedRE.MatchString(strings.TrimSpace(line)) {
			return true
		}
	}
	return false
}

// IsBuildIgnored reports whether src is excluded from every build by an
// "ignore" build constraint (`//go:build ignore` or the legacy
// `// +build ignore`) — standalone tools and examples that belong to no build.
func IsBuildIgnored(src string) bool {
	for _, line := range headerLines(src) {
		t := strings.TrimSpace(line)
		if t == "//go:build ignore" {
			return true
		}
		if rest, ok := strings.CutPrefix(t, "// +build "); ok {
			for _, tag := range strings.Fields(rest) {
				if tag == "ignore" {
					return true
				}
			}
		}
	}
	return false
}

// headerLines returns the lines of src up to (and excluding) the package
// clause, where file-level markers and build constraints live.
func headerLines(src string) []string {
	var lines []string
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "package ") {
			break
		}
		lines = append(lines, line)
	}
	return lines
}
