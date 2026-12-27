// Package render writes a computed grid in the formats that a host offers: TSV, CSV,
// HTML and Markdown. Each host uses this package, so one sheet looks the same in all of
// them.
package render

import (
	"io"

	"github.com/tsvsheet/go-tsvsheet"
	"github.com/tsvsheet/go-tsvsheet/internal/constants"
)

// Format names an output format.
type Format string

// The formats. MD is another name for Markdown.
const (
	TSV      Format = "tsv"
	CSV      Format = "csv"
	HTML     Format = "html"
	Markdown Format = "markdown"
	MD       Format = "md"
)

// ErrUnknownFormat is the error for a format that is not one of the constants.
const ErrUnknownFormat = constants.ErrUnknownFormat

// Class is the value of the class attribute of an HTML table.
type Class string

// defaultClass is the class of a table without a class of its own.
const defaultClass Class = "tsvsheet"

// Table is a computed grid with the rows that the sheet declares as headers. The zero
// Table has no rows.
type Table struct {
	headers tsvsheet.Selection
	class   Class
	grid    tsvsheet.Grid
}

// All returns the table of each row and column, the hidden ones too. A pipeline wants
// this table, because a hidden row is still data.
func All(grid tsvsheet.Grid, view tsvsheet.View) Table {
	return Table{grid: grid, headers: view.HeaderRows, class: defaultClass}
}

// Visible returns the table without the rows and columns that the view hides. A reader
// wants this table.
func Visible(grid tsvsheet.Grid, view tsvsheet.View) Table {
	seen := Table{headers: tsvsheet.Selection{}, class: defaultClass}
	for i, row := range grid {
		if view.HiddenRows[i+1] {
			continue
		}
		seen.grid = append(seen.grid, visibleCells(row, view.HiddenCols))
		if view.HeaderRows[i+1] {
			seen.headers[len(seen.grid)] = true
		}
	}
	return seen
}

// visibleCells returns the cells of a row that are not in a hidden column.
func visibleCells(row []string, hidden tsvsheet.Selection) []string {
	cells := make([]string, 0, len(row))
	for i, cell := range row {
		if !hidden[i+1] {
			cells = append(cells, cell)
		}
	}
	return cells
}

// WithClass returns the table with another class for its HTML form.
func (t Table) WithClass(class Class) Table {
	t.class = class
	return t
}

// Write writes the table to w.
//
// Contract:
//   - W1: TSV has the bytes of [tsvsheet.WriteTSV]. A value that holds a TAB or a line
//     break has no form in TSV, so it is [tsvsheet.ErrInvalidValue].
//   - W2: CSV follows RFC 4180. A row without a value is written as "", because a CSV
//     reader skips an empty line.
//   - W3: HTML is one table element. A declared header row has th cells, and the header
//     rows at the top are in a thead.
//   - W4: Markdown is a table of GitHub Flavored Markdown. Its first row is the header,
//     each row has the same number of cells, and a line break is <br>.
//   - W5: HTML and Markdown show each value as text, not as markup.
//   - W6: another format is [ErrUnknownFormat], and nothing is written.
//   - W7: a failure of w is [tsvsheet.ErrWriteFile].
func (t Table) Write(w io.Writer, format Format) error {
	switch format {
	case TSV:
		return tsvsheet.WriteTSV(w, t.grid)
	case CSV:
		return writeText(w, t.csv())
	case HTML:
		return writeText(w, t.html())
	case Markdown, MD:
		return writeText(w, t.markdown())
	}
	return ErrUnknownFormat.With(nil, "format", string(format))
}

// text is a table in one of the formats.
type text string

// writeText writes the whole text to w.
func writeText(w io.Writer, content text) error {
	if _, err := io.WriteString(w, string(content)); err != nil {
		return constants.ErrWriteFile.With(err)
	}
	return nil
}
