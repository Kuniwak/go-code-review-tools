package hint

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestEncoderFuncs(t *testing.T) {
	pkg, names, err := EncoderFuncs("a.go", "package a\n\nfunc MarshalJSON() {}\n\nfunc Unmarshal() {}\n\nfunc EncodeToString() {}\n\nfunc EncoderFuncs() {}\n\nfunc helper() {}\n")
	if err != nil {
		t.Fatalf("EncoderFuncs() error = %v", err)
	}
	if pkg != "a" {
		t.Errorf("pkg = %q, want a", pkg)
	}
	// MarshalJSON and EncodeToString are serializers; Unmarshal is a decoder,
	// EncoderFuncs is the noun "Encoder" (not the verb), and helper is unexported.
	if diff := cmp.Diff([]string{"MarshalJSON", "EncodeToString"}, names); diff != "" {
		t.Errorf("names mismatch (-want +got):\n%s", diff)
	}
}

func TestSerializerRoundtripHints(t *testing.T) {
	cases := map[string]struct {
		files   map[string]string
		changed map[string]map[string]bool
		want    []SerializerRoundtrip
	}{
		"changed Marshal with no decode reference in tests is flagged": {
			files: map[string]string{
				"a/a.go":      "package a\n\nfunc Marshal(x X) []byte { return nil }\n",
				"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestMarshal(t *testing.T) { Marshal(x) }\n",
			},
			changed: map[string]map[string]bool{"a/a.go": symSet("Marshal")},
			want: []SerializerRoundtrip{
				{Pkg: "a", Dir: "a", Encoder: "Marshal"},
			},
		},
		"tests referencing Unmarshal are treated as a roundtrip": {
			files: map[string]string{
				"a/a.go":      "package a\n\nfunc Marshal(x X) []byte { return nil }\n",
				"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestRoundTrip(t *testing.T) { b := Marshal(x); Unmarshal(b) }\n",
			},
			changed: map[string]map[string]bool{"a/a.go": symSet("Marshal")},
			want:    nil,
		},
		"an unchanged encoder is not flagged": {
			files: map[string]string{
				"a/a.go":      "package a\n\nfunc Marshal(x X) []byte { return nil }\n\nfunc Other() {}\n",
				"a/a_test.go": "package a\n\nfunc TestOther(t *testing.T) { Other() }\n",
			},
			changed: map[string]map[string]bool{"a/a.go": symSet("Other")},
			want:    nil,
		},
		"changed Encode with no decode reference is flagged": {
			files: map[string]string{
				"a/a.go":      "package a\n\nimport \"io\"\n\nfunc Encode(w io.Writer) {}\n",
				"a/a_test.go": "package a\n\nfunc TestEncode(t *testing.T) { Encode(nil) }\n",
			},
			changed: map[string]map[string]bool{"a/a.go": symSet("Encode")},
			want: []SerializerRoundtrip{
				{Pkg: "a", Dir: "a", Encoder: "Encode"},
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := SerializerRoundtripHints(c.files, c.changed)
			if err != nil {
				t.Fatalf("SerializerRoundtripHints() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("SerializerRoundtripHints() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
