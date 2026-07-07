package hint

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseRoles(t *testing.T) {
	cases := map[string]struct {
		input string
		want  map[string]string
	}{
		"maps directory to role": {
			input: "tools/x/cmd\tx CLI entrypoint\nttxipc\tIPC over unix socket\n",
			want:  map[string]string{"tools/x/cmd": "x CLI entrypoint", "ttxipc": "IPC over unix socket"},
		},
		"skips blank and short lines": {
			input: "\npkg\trole\nincomplete\n",
			want:  map[string]string{"pkg": "role"},
		},
		"empty input yields empty map": {
			input: "",
			want:  map[string]string{},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ParseRoles(strings.NewReader(c.input))
			if err != nil {
				t.Fatalf("ParseRoles() error = %v", err)
			}
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("ParseRoles() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
