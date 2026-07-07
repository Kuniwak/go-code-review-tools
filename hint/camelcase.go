package hint

import "strings"

// HasCamelPrefix reports whether name begins with prefix at a camelCase boundary
// — the next rune is an uppercase ASCII letter — so "Island" is not an "Is" name
// and "muster" is not a "must" helper.
func HasCamelPrefix(name, prefix string) bool {
	return strings.HasPrefix(name, prefix) && len(name) > len(prefix) && isUpperASCII(name[len(prefix)])
}

// HasCamelSuffix reports whether name ends with suffix and is longer than it, so
// the bare suffix ("String") is not treated as a member of its own family.
func HasCamelSuffix(name, suffix string) bool {
	return strings.HasSuffix(name, suffix) && len(name) > len(suffix)
}

// ContainsCamelWord reports whether name contains word at a trailing camelCase
// boundary: the character after the match is the end of the name or an uppercase
// ASCII letter. So "EncodeToString" contains the word "Encode" but the noun form
// "EncoderFuncs" does not.
func ContainsCamelWord(name, word string) bool {
	for i := 0; ; {
		j := strings.Index(name[i:], word)
		if j < 0 {
			return false
		}
		after := i + j + len(word)
		if after == len(name) || isUpperASCII(name[after]) {
			return true
		}
		i += j + 1
	}
}

// isUpperASCII reports whether b is an uppercase ASCII letter — the camelCase
// word boundary the predicates above share.
func isUpperASCII(b byte) bool {
	return b >= 'A' && b <= 'Z'
}
