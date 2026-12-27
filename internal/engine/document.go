// The source-preserving document layer: a Document is a Sheet plus the file's
// physical line layout, so comment and shebang lines — which ReadTSV drops from
// the grid — survive editing and serialization. Every frontend that writes a
// .tsvt back out goes through Document.Text; no frontend serializes a grid
// (capability engine-doc-text).
package engine

import (
	"bytes"
	"strings"
)

// docLine is one physical line of the source: either a comment/shebang line
// held verbatim, or a marker consuming the next grid row.
type docLine struct {
	comment string
	isRow   bool
}

// Document is a parsed .tsvt file with its line layout retained. The zero
// value is an empty document. Document is immutable: editing operations return
// a new Document.
type Document struct {
	sheet  Sheet
	layout []docLine
}

// ParseDocument reads a .tsvt file like Parse, additionally recording the
// physical line layout so comment and shebang lines are preserved by Text.
func ParseDocument(src []byte) (Document, error) {
	var layout []docLine
	err := scanLines(bytes.NewReader(src), func(text string, isComment bool) {
		if isComment {
			layout = append(layout, docLine{comment: text})
			return
		}
		layout = append(layout, docLine{isRow: true})
	})
	if err != nil {
		return Document{}, err
	}
	sheet, err := Parse(src)
	if err != nil {
		return Document{}, err
	}
	return Document{sheet: sheet, layout: layout}, nil
}

// ParseDocumentWith is ParseDocument under the same residency budget as
// ParseWith (spec 018): the census gate refuses an over-resident document
// before the layout or any cell materializes.
func ParseDocumentWith(src []byte, limits Limits) (Document, error) {
	if err := censusGate(src, limits); err != nil {
		return Document{}, err
	}
	return ParseDocument(src)
}

// Sheet returns the parsed sheet the document wraps.
func (d Document) Sheet() Sheet { return d.sheet }

// Text serializes the document canonically: lines in layout order — comments
// verbatim, grid rows tab-joined — every line newline-terminated. For input
// already in canonical form, ParseDocument followed by Text is byte-identity.
func (d Document) Text() []byte {
	rows := d.sheet.Source()
	var b strings.Builder
	next := rowIndex(0)
	for _, line := range d.layout {
		text := line.comment
		if line.isRow {
			text = strings.Join(rows[next], tab)
			next++
		}
		_, _ = b.WriteString(text)
		_, _ = b.WriteString(newline)
	}
	return []byte(b.String())
}

// SetCell returns a new document with the cell at addr replaced (Sheet.Set
// semantics); rows the grid grew by are appended to the layout, after any
// trailing comments — they did not exist when those comments were written.
func (d Document) SetCell(at Address, text string, limits Limits) (Document, error) {
	sheet, err := d.sheet.Set(at, text, limits)
	if err != nil {
		return Document{}, err
	}
	return readable(d.withSheet(sheet))
}

// withSheet is the document over an edited sheet that kept its rows in place;
// a row marker is added for each row the grid grew by.
func (d Document) withSheet(sheet Sheet) Document {
	return Document{sheet: sheet, layout: appendMarkers(d.layout, rowIndex(sheet.height()-d.sheet.height()))}
}

// Paste returns a new document with Sheet.Paste applied — a clipboard block
// placed at at with its formulas rebased by at−origin; rows the grid grew by
// are appended to the layout after any trailing comments, as Fill's growth is.
// Paste is atomic: on error the document is unchanged.
func (d Document) Paste(at, origin Address, block Grid, limits Limits) (Document, error) {
	sheet, err := d.sheet.Paste(at, origin, block, limits)
	if err != nil {
		return Document{}, err
	}
	return readable(d.withSheet(sheet))
}

// PasteInto returns a new document with Sheet.PasteInto applied — the block
// tiling an exactly-divisible span (each tile rebased to its own position) or
// placed once at the span's top-left; growth appends layout markers as
// Paste's growth does. Atomic: on error the document is unchanged.
func (d Document) PasteInto(target Span, origin Address, block Grid, limits Limits) (Document, error) {
	sheet, err := d.sheet.PasteInto(target, origin, block, limits)
	if err != nil {
		return Document{}, err
	}
	return readable(d.withSheet(sheet))
}

// appendMarkers appends grown row markers to a copy of the layout.
func appendMarkers(layout []docLine, grown rowIndex) []docLine {
	out := make([]docLine, 0, len(layout)+int(grown))
	out = append(out, layout...)
	for range grown {
		out = append(out, docLine{isRow: true})
	}
	return out
}

// spliceMarker inserts a row marker before the row-th existing row marker
// (appending when row equals the row count), leaving comment anchoring intact.
func spliceMarker(layout []docLine, row rowIndex) []docLine {
	idx := markerIndex(layout, row)
	out := make([]docLine, 0, len(layout)+1)
	out = append(out, layout[:idx]...)
	out = append(out, docLine{isRow: true})
	return append(out, layout[idx:]...)
}

// markerIndex is the layout index of the row-th row marker, or len(layout)
// when there is no such marker.
func markerIndex(layout []docLine, row rowIndex) int {
	seen := rowIndex(0)
	for i, line := range layout {
		if !line.isRow {
			continue
		}
		if seen == row {
			return i
		}
		seen++
	}
	return len(layout)
}
