// Structural edits of a document: a row or column inserted, deleted or
// duplicated, and a fill. Each one edits the sheet, keeps the line layout in
// step, and moves the view directives with the lines they name.
//
// The language has no escape for a comment marker (SPECIFICATION §3), so an
// edit can make a grid row read as a comment: deleting column A in front of a
// cell `#.x`, or deleting the row above a `#!x`. Writing that document would
// lose the row on the next read, so the edit is refused (EDITS §2.1). Apply
// reports the refusal; the methods here have no error to report it with, and
// return the document unchanged. An edit that makes a row longer than a reader
// accepts is refused in the same way.
package engine

import (
	"slices"

	"github.com/tsvsheet/go-tsvsheet/internal/constants"
	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// InsertRow returns a new document with a blank row inserted before at.Row
// (Sheet.InsertRow semantics); comments keep the between-row gap they were
// written in. A no-op on the sheet is a no-op on the document, and so is an
// edit after which a row would read as a comment.
func (d Document) InsertRow(at Address) Document { return d.orSelf(d.rowInserted(at)) }

// DeleteRow returns a new document with row at.Row removed (Sheet.DeleteRow
// semantics); a row deletion leaves the comment lines alone, except a view
// directive that named only the deleted row. A no-op on the sheet is a no-op
// on the document, and so is an edit after which a row would read as a comment.
func (d Document) DeleteRow(at Address) Document { return d.orSelf(d.rowDeleted(at)) }

// DuplicateRow returns a new document with row at.Row duplicated below itself
// (Sheet.DuplicateRow semantics); comments keep the between-row gap they were
// written in. A no-op on the sheet is a no-op on the document.
func (d Document) DuplicateRow(at Address) Document { return d.orSelf(d.rowDuplicated(at)) }

// InsertCol returns a new document with a blank column inserted before at.Col
// (Sheet.InsertCol semantics). A no-op on the sheet is a no-op on the document.
func (d Document) InsertCol(at Address) Document { return d.orSelf(d.colInserted(at)) }

// DeleteCol returns a new document with column at.Col removed (Sheet.DeleteCol
// semantics). A no-op on the sheet is a no-op on the document, and so is an
// edit after which a row would read as a comment.
func (d Document) DeleteCol(at Address) Document { return d.orSelf(d.colDeleted(at)) }

// DuplicateCol returns a new document with column at.Col duplicated to its
// right (Sheet.DuplicateCol semantics). A no-op on the sheet is a no-op on the
// document.
func (d Document) DuplicateCol(at Address) Document { return d.orSelf(d.colDuplicated(at)) }

// Fill returns a new document with Sheet.Fill applied; rows the grid grew by
// are appended to the layout after any trailing comments, as SetCell's growth
// is. An edit after which a row would read as a comment is a no-op.
func (d Document) Fill(from Address, to Span) Document { return d.orSelf(d.filled(from, to)) }

// orSelf is the edited document, or this one when the edit is refused.
func (d Document) orSelf(edited Document) Document {
	if edited.readsBack() != nil {
		return d
	}
	return edited
}

// readable is the edited document, or the refusal of an edit after which its
// text would not read back as the same rows.
func readable(edited Document) (Document, error) {
	if err := edited.readsBack(); err != nil {
		return Document{}, err
	}
	return edited, nil
}

// readsBack is nil when the document's text parses to the same rows. It is
// ErrCommentCell for a row that would read as a comment line, and
// ErrInvalidValue for one longer than a reader accepts.
func (d Document) readsBack() error {
	rows := d.sheet.rowsView()
	next := 0
	for i, line := range d.layout {
		if !line.isRow {
			continue
		}
		if err := lineReadsBack(LineNumber(i+1), rowIndex(next), rows[next]); err != nil {
			return err
		}
		next++
	}
	return nil
}

// lineReadsBack checks one row at the line it is written on.
func lineReadsBack(at LineNumber, row rowIndex, cells []cell) error {
	size := 0
	for _, cl := range cells {
		size += len(cl.text) + len(tab) // the last cell ends in the newline instead
	}
	if size > maxLineBytes {
		return constants.ErrInvalidValue.With(nil, "row is longer than a line may be", Address{Row: int(row)}.String())
	}
	// No marker contains a TAB, so the first cell decides what the line is.
	if len(cells) > 0 && IsCommentLine(at, SourceLine(cells[0].text)) {
		return constants.ErrCommentCell.With(nil, "cell", Address{Row: int(row)}.String())
	}
	return nil
}

// rowInserted is InsertRow before the read-back check.
func (d Document) rowInserted(at Address) Document {
	sheet := d.sheet.InsertRow(at)
	if sheet.height() == d.sheet.height() {
		return d
	}
	moved := Document{sheet: sheet, layout: spliceMarker(d.layout, rowIndex(min(at.Row, d.sheet.height())))}
	return moved.shiftDirectives(d.edited(tsvt.AxisRow, gridIndex(at.Row)))
}

// rowDeleted is DeleteRow before the read-back check.
func (d Document) rowDeleted(at Address) Document {
	sheet := d.sheet.DeleteRow(at)
	if sheet.height() == d.sheet.height() {
		return d
	}
	idx := markerIndex(d.layout, rowIndex(at.Row))
	moved := Document{sheet: sheet, layout: slices.Concat(d.layout[:idx], d.layout[idx+1:])}
	return moved.shiftDirectives(d.edited(tsvt.AxisRow, gridIndex(at.Row)).removal())
}

// rowDuplicated is DuplicateRow before the read-back check. The new line comes
// after the one it copies, so the directives move as for a row inserted there.
func (d Document) rowDuplicated(at Address) Document {
	sheet := d.sheet.DuplicateRow(at)
	if sheet.height() == d.sheet.height() {
		return d
	}
	moved := Document{sheet: sheet, layout: spliceMarker(d.layout, rowIndex(at.Row+1))}
	return moved.shiftDirectives(d.edited(tsvt.AxisRow, gridIndex(at.Row+1)))
}

// colInserted is InsertCol before the read-back check.
func (d Document) colInserted(at Address) Document {
	if at.Col < 0 {
		return d
	}
	moved := Document{sheet: d.sheet.InsertCol(at), layout: d.layout}
	return moved.shiftDirectives(d.edited(tsvt.AxisCol, gridIndex(at.Col)))
}

// colDeleted is DeleteCol before the read-back check.
func (d Document) colDeleted(at Address) Document {
	if at.Col < 0 || at.Col >= d.sheet.widest() {
		return d
	}
	moved := Document{sheet: d.sheet.DeleteCol(at), layout: d.layout}
	return moved.shiftDirectives(d.edited(tsvt.AxisCol, gridIndex(at.Col)).removal())
}

// colDuplicated is DuplicateCol before the read-back check. The new column
// comes after the one it copies, so the directives move as for a column
// inserted there.
func (d Document) colDuplicated(at Address) Document {
	if at.Col < 0 || at.Col >= d.sheet.widest() {
		return d
	}
	moved := Document{sheet: d.sheet.DuplicateCol(at), layout: d.layout}
	return moved.shiftDirectives(d.edited(tsvt.AxisCol, gridIndex(at.Col+1)))
}

// filled is Fill before the read-back check.
func (d Document) filled(from Address, to Span) Document { return d.withSheet(d.sheet.Fill(from, to)) }

// edited describes a line added at a 0-based index of this document's grid, in
// the 1-based numbering a directive writes and a reader sees in the gutter.
func (d Document) edited(axis tsvt.Axis, index gridIndex) directiveEdit {
	extent := d.Extent()
	size := extent.Rows
	if axis == tsvt.AxisCol {
		size = extent.Cols
	}
	return directiveEdit{axis: axis, at: tsvt.Offset(index + 1), size: tsvt.Offset(size)}
}

// gridIndex is a 0-based row or column index, as the grid stores it.
type gridIndex int
