package render

import (
	"encoding/csv"
	"strings"
)

// csv returns the CSV form of the table. The errors of a strings.Builder are nil by its
// documentation, so they are discarded.
func (t Table) csv() text {
	var b strings.Builder
	writer := csv.NewWriter(&b)
	for _, row := range t.grid {
		if strings.Join(row, "") == "" && len(row) < 2 {
			writer.Flush()
			_, _ = b.WriteString("\"\"\n")
			continue
		}
		_ = writer.Write(row)
	}
	writer.Flush()
	return text(b.String())
}
