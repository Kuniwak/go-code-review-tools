package hint

import (
	"bytes"
	"testing"
)

func TestWriteTSV(t *testing.T) {
	cases := map[string]struct {
		records [][]string
		want    string
	}{
		"rows are tab separated": {
			records: [][]string{{"Render", "func"}, {"Counter", "type"}},
			want:    "Render\tfunc\nCounter\ttype\n",
		},
		"fields with tabs or newlines are quoted": {
			records: [][]string{{"F", "line1\nline2"}, {"G", "a\tb"}},
			want:    "F\t\"line1\nline2\"\nG\t\"a\tb\"\n",
		},
		"no records writes nothing": {records: nil, want: ""},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteTSV(&buf, c.records); err != nil {
				t.Fatalf("WriteTSV() error = %v", err)
			}
			if got := buf.String(); got != c.want {
				t.Errorf("WriteTSV() =\n%q\nwant\n%q", got, c.want)
			}
		})
	}
}

func TestWriteTSVTable(t *testing.T) {
	cases := map[string]struct {
		withHeader bool
		want       string
	}{
		"with header":    {withHeader: true, want: "a\tb\n1\t2\n"},
		"without header": {withHeader: false, want: "1\t2\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteTSVTable(&buf, c.withHeader, []string{"a", "b"}, [][]string{{"1", "2"}}); err != nil {
				t.Fatalf("WriteTSVTable() error = %v", err)
			}
			if buf.String() != c.want {
				t.Errorf("WriteTSVTable() = %q, want %q", buf.String(), c.want)
			}
		})
	}
}
