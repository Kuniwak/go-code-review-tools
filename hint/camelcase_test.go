package hint

import "testing"

func TestCamelCasePredicates(t *testing.T) {
	prefixCases := map[string]struct {
		name, prefix string
		want         bool
	}{
		"MustParse has Must prefix":        {name: "MustParse", prefix: "Must", want: true},
		"muster lacks a camel boundary":    {name: "muster", prefix: "must", want: false},
		"bare prefix does not match":       {name: "Must", prefix: "Must", want: false},
		"Island is not an Is name":         {name: "Island", prefix: "Is", want: false},
		"lowercase must helper is matched": {name: "mustBuild", prefix: "must", want: true},
	}
	for name, c := range prefixCases {
		t.Run("prefix/"+name, func(t *testing.T) {
			if got := HasCamelPrefix(c.name, c.prefix); got != c.want {
				t.Errorf("HasCamelPrefix(%q,%q) = %v, want %v", c.name, c.prefix, got, c.want)
			}
		})
	}

	suffixCases := map[string]struct {
		name, suffix string
		want         bool
	}{
		"GoString has String suffix": {name: "GoString", suffix: "String", want: true},
		"bare suffix does not match": {name: "String", suffix: "String", want: false},
		"substring lowercase":        {name: "substring", suffix: "String", want: false},
	}
	for name, c := range suffixCases {
		t.Run("suffix/"+name, func(t *testing.T) {
			if got := HasCamelSuffix(c.name, c.suffix); got != c.want {
				t.Errorf("HasCamelSuffix(%q,%q) = %v, want %v", c.name, c.suffix, got, c.want)
			}
		})
	}

	wordCases := map[string]struct {
		name, word string
		want       bool
	}{
		"EncodeToString contains Encode word": {name: "EncodeToString", word: "Encode", want: true},
		"EncoderFuncs is the noun Encoder":    {name: "EncoderFuncs", word: "Encode", want: false},
		"MarshalJSON contains Marshal word":   {name: "MarshalJSON", word: "Marshal", want: true},
		"Unmarshal has no capital Marshal":    {name: "Unmarshal", word: "Marshal", want: false},
	}
	for name, c := range wordCases {
		t.Run("word/"+name, func(t *testing.T) {
			if got := ContainsCamelWord(c.name, c.word); got != c.want {
				t.Errorf("ContainsCamelWord(%q,%q) = %v, want %v", c.name, c.word, got, c.want)
			}
		})
	}
}
