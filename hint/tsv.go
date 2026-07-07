package hint

import (
	"encoding/csv"
	"fmt"
	"io"
)

// WriteTSV writes records as TSV using a tab-delimited csv.Writer, so any field
// containing a tab or newline is quoted correctly. This is the one right way to
// emit TSV; callers must never hand-roll it with fmt.Fprintf, which would drop
// the escaping.
func WriteTSV(w io.Writer, records [][]string) error {
	cw := csv.NewWriter(w)
	cw.Comma = '\t'

	for _, rec := range records {
		if err := cw.Write(rec); err != nil {
			return fmt.Errorf("hint.WriteTSV: %w", err)
		}
	}

	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("hint.WriteTSV: %w", err)
	}
	return nil
}

// WriteTSVTable writes records as TSV via WriteTSV, preceded by header only when
// withHeader is set, so a caller states the header choice explicitly.
func WriteTSVTable(w io.Writer, withHeader bool, header []string, records [][]string) error {
	if withHeader {
		records = append([][]string{header}, records...)
	}
	return WriteTSV(w, records)
}
