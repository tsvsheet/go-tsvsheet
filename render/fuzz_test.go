package render

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet"
)

// FuzzCSV reads the CSV form back: it has the same rows, and each value differs in its
// line breaks at most, because a CSV reader reads CR LF as LF.
func FuzzCSV(f *testing.F) {
	for _, seed := range []string{"a", "", "a,b", "\"", "a\nb", "\r\n", " x ", `\.`} {
		f.Add(seed, "b")
	}
	f.Fuzz(func(t *testing.T, first, second string) {
		grid := tsvsheet.Grid{{first}, {first, second}, {second}}
		reader := csv.NewReader(strings.NewReader(written(t, All(grid, tsvsheet.View{}), CSV)))
		reader.FieldsPerRecord = -1
		rows, err := reader.ReadAll()
		require.NoError(t, err)
		lf := strings.NewReplacer("\r\n", "\n")
		want := [][]string{{lf.Replace(first)}, {lf.Replace(first), lf.Replace(second)}, {lf.Replace(second)}}
		assert.Equal(t, want, rows)
	})
}
