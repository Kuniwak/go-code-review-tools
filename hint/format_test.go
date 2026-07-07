package hint

import "testing"

func TestParseFormat(t *testing.T) {
	cases := map[string]struct {
		s       string
		want    Format
		wantErr bool
	}{
		"markdown":   {s: "markdown", want: FormatMarkdown},
		"tsv":        {s: "tsv", want: FormatTSV},
		"old prompt": {s: "prompt", wantErr: true},
		"empty":      {s: "", wantErr: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ParseFormat(c.s)
			if (err != nil) != c.wantErr {
				t.Fatalf("ParseFormat(%q) error = %v, wantErr %v", c.s, err, c.wantErr)
			}
			if got != c.want {
				t.Errorf("ParseFormat(%q) = %q, want %q", c.s, got, c.want)
			}
		})
	}
}
