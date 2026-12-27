package render

import (
	"strings"
	"testing"

	errs "github.com/gomatic/go-error"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet"
)

// errDisk is the failure of a brokenWriter.
const errDisk errs.Const = "disk full"

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errDisk }

// written returns what Write writes, and requires that it succeeds.
func written(t *testing.T, table Table, format Format) string {
	t.Helper()
	var b strings.Builder
	require.NoError(t, table.Write(&b, format))
	return b.String()
}

func TestWriteEachFormat(t *testing.T) {
	t.Parallel()
	table := All(tsvsheet.Grid{{"a", "b"}, {"c", "d"}}, tsvsheet.View{})
	markdown := "| a | b |\n| --- | --- |\n| c | d |\n"
	for format, want := range map[Format]string{
		TSV:      "a\tb\nc\td\n",
		CSV:      "a,b\nc,d\n",
		HTML:     "<table class=\"tsvsheet\">\n<tr><td>a</td><td>b</td></tr>\n<tr><td>c</td><td>d</td></tr>\n</table>\n",
		Markdown: markdown,
		MD:       markdown,
	} {
		assert.Equal(t, want, written(t, table, format), format)
	}
}

func TestWriteAnEmptyTable(t *testing.T) {
	t.Parallel()
	for format, want := range map[Format]string{
		TSV: "", CSV: "", HTML: "<table class=\"tsvsheet\">\n</table>\n", Markdown: "", MD: "",
	} {
		assert.Equal(t, want, written(t, All(nil, tsvsheet.View{}), format), format)
	}
}

func TestWriteRefusesAnUnknownFormat(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	err := All(tsvsheet.Grid{{"a"}}, tsvsheet.View{}).Write(&b, "yaml")
	require.ErrorIs(t, err, ErrUnknownFormat)
	assert.Empty(t, b.String())
}

func TestWriteReportsAFailureOfTheWriter(t *testing.T) {
	t.Parallel()
	for _, format := range []Format{TSV, CSV, HTML, Markdown} {
		err := All(tsvsheet.Grid{{"a"}}, tsvsheet.View{}).Write(brokenWriter{}, format)
		require.ErrorIs(t, err, tsvsheet.ErrWriteFile, format)
		require.ErrorIs(t, err, errDisk, format)
	}
}

func TestTSVRefusesAValueWithATab(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	err := All(tsvsheet.Grid{{"a\tb"}}, tsvsheet.View{}).Write(&b, TSV)
	require.ErrorIs(t, err, tsvsheet.ErrInvalidValue)
}

func TestVisibleLeavesOutTheHiddenRowsAndColumns(t *testing.T) {
	t.Parallel()
	grid := tsvsheet.Grid{{"1", "2", "3"}, {"4", "5", "6"}, {"7", "8", "9"}, {"x"}}
	view := tsvsheet.View{
		HiddenRows: tsvsheet.Selection{1: true},
		HiddenCols: tsvsheet.Selection{2: true},
		HeaderRows: tsvsheet.Selection{1: true, 2: true, 4: true},
	}
	assert.Equal(t, "4\t6\n7\t9\nx\n", written(t, Visible(grid, view), TSV))
	assert.Equal(t, "<table class=\"tsvsheet\">\n<thead>\n<tr><th>4</th><th>6</th></tr>\n</thead>\n"+
		"<tbody>\n<tr><td>7</td><td>9</td></tr>\n<tr><th>x</th></tr>\n</tbody>\n</table>\n",
		written(t, Visible(grid, view), HTML))
	assert.Equal(t, "1\t2\t3\n4\t5\t6\n7\t8\t9\nx\n", written(t, All(grid, view), TSV))
}
