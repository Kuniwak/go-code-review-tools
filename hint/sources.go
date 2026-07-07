package hint

import (
	"encoding/csv"
	"fmt"
	"io"
)

// ParseRoles reads a two-column TSV of "package directory <TAB> one-line role"
// and returns a directory->role map for filling Decl.PkgRole. Blank lines and
// lines with fewer than two columns are skipped, so the file stays forgiving to
// hand-editing. The result is never nil.
func ParseRoles(r io.Reader) (map[string]string, error) {
	cr := csv.NewReader(r)
	cr.Comma = '\t'
	cr.FieldsPerRecord = -1

	roles := make(map[string]string)
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("hint.ParseRoles: %w", err)
		}
		if len(rec) < 2 || rec[0] == "" {
			continue
		}
		roles[rec[0]] = rec[1]
	}
	return roles, nil
}
