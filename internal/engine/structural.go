package engine

import (
	"math"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

var rowAxis = axis{
	get: func(c tsvt.CellRef) (lineIndex, boolResult) { return lineIndex(c.Row - 1), true },
	set: func(c tsvt.CellRef, i lineIndex) tsvt.CellRef { c.Row = int(i) + 1; return c },
	max: math.MaxInt - 1, // set adds 1; anything renderable as an int row is fine
}

var colAxis = axis{
	get: func(c tsvt.CellRef) (lineIndex, boolResult) {
		col, ok := lettersToIndex(columnLetters(c.Col))
		return lineIndex(col), ok
	},
	set: func(c tsvt.CellRef, i lineIndex) tsvt.CellRef { c.Col = indexToLetters(colIndex(i)); return c },
	max: maxColumnMagnitude - 1, // the last column lettersToIndex round-trips
}

// InsertRow returns a new sheet with a blank row inserted before at.Row; every
// reference to a row at or below it shifts down to follow its data. A negative
// row is a no-op (mirroring DeleteRow), never a slice-bounds panic. Only the row
// coordinate of at is used.
func (s Sheet) InsertRow(at Address) Sheet {
	if at.Row < 0 {
		return s
	}
	return rewriteAll(
		insertLine(s.grid(), rowIndex(min(at.Row, s.height()))),
		rowAxis,
		insertTransform(lineIndex(at.Row)),
	)
}

// DeleteRow returns a new sheet with row at.Row removed; references to it become
// #REF! and references below it shift up. An out-of-range row is a no-op. Only
// the row coordinate of at is used.
func (s Sheet) DeleteRow(at Address) Sheet {
	if at.Row < 0 || at.Row >= s.height() {
		return s
	}
	return rewriteAll(deleteLine(s.grid(), rowIndex(at.Row)), rowAxis, deleteTransform(lineIndex(at.Row)))
}

// InsertCol returns a new sheet with a blank column inserted before at.Col;
// every reference to a column at or right of it shifts right. A negative column
// is a no-op (mirroring DeleteCol), never a slice-bounds panic. Only the column
// coordinate of at is used.
func (s Sheet) InsertCol(at Address) Sheet {
	if at.Col < 0 {
		return s
	}
	return rewriteAll(insertColumn(s.grid(), colIndex(at.Col)), colAxis, insertTransform(lineIndex(at.Col)))
}

// DeleteCol returns a new sheet with column at.Col removed; references to it
// become #REF! and references to its right shift left. A column past every row
// is a no-op. Only the column coordinate of at is used.
func (s Sheet) DeleteCol(at Address) Sheet {
	if at.Col < 0 || at.Col >= s.widest() {
		return s
	}
	return rewriteAll(deleteColumn(s.grid(), colIndex(at.Col)), colAxis, deleteTransform(lineIndex(at.Col)))
}

// insertLine splices a blank row into the grid before at. The new row is a full
// span of empty cells (as wide as the widest row) so a reference into it
// resolves to an empty cell, not an off-grid #REF!.
func insertLine(src [][]cell, at rowIndex) [][]cell {
	out := make([][]cell, 0, len(src)+1)
	out = append(out, src[:at]...)
	out = append(out, blankRow(colIndex(widestRow(src))))
	return append(out, src[at:]...)
}

// deleteLine removes row at from the grid.
func deleteLine(src [][]cell, at rowIndex) [][]cell {
	out := make([][]cell, 0, len(src)-1)
	out = append(out, src[:at]...)
	return append(out, src[at+1:]...)
}

// insertColumn splices a blank cell into every row that reaches column at.
func insertColumn(src [][]cell, at colIndex) [][]cell {
	return mapRows(src, func(row []cell) []cell {
		if int(at) > len(row) {
			return row
		}
		spliced := make([]cell, 0, len(row)+1)
		spliced = append(spliced, row[:at]...)
		spliced = append(spliced, cell{})
		return append(spliced, row[at:]...)
	})
}

// deleteColumn removes column at from every row that reaches it. A row that
// loses its only cell stays as a blank row, since only DeleteRow removes rows.
func deleteColumn(src [][]cell, at colIndex) [][]cell {
	return mapRows(src, func(row []cell) []cell {
		if int(at) >= len(row) {
			return row
		}
		if len(row) == 1 {
			return blankRow(1)
		}
		return append(row[:at:at], row[at+1:]...)
	})
}

// mapRows applies f to each row, returning a new grid.
func mapRows(src [][]cell, f func([]cell) []cell) [][]cell {
	out := make([][]cell, len(src))
	for r, row := range src {
		out[r] = f(row)
	}
	return out
}

// widestRow is the column count of the widest row.
func widestRow(src [][]cell) int {
	widest := 0
	for _, row := range src {
		widest = max(widest, len(row))
	}
	return widest
}

// rewriteAll rebuilds the grid with every formula's references shifted by tr on
// the given axis.
func rewriteAll(cells [][]cell, ax axis, tr transform) Sheet {
	return Sheet{cells: mapRows(cells, func(row []cell) []cell {
		out := make([]cell, len(row))
		for c, cl := range row {
			out[c] = rewriteCell(cl, ax, tr)
		}
		return out
	})}
}

// rewriteCell shifts a formula cell's references and re-serialises it; a
// literal passes through untouched, and so does a formula none of whose
// references actually moved — re-rendering an untouched formula would reformat
// its text, diff noise the line format exists to avoid.
func rewriteCell(cl cell, ax axis, tr transform) cell {
	if !cl.isFormula() {
		return cl
	}
	moved := false
	shifted := mapRefs(cl.formula, func(ref tsvt.Reference) tsvt.Expr {
		out := shiftReference(ref, ax, tr)
		moved = moved || !sameReference(out, ref)
		return out
	})
	if !moved {
		return cl
	}
	// The meta clause survives a structural shift: the cell MOVED, and a name
	// travels with its cell (SPECIFICATION §5.6) — where fill, paste, and
	// duplication COPY, and a copy drops the clause (rebaseCell). Stripping it
	// here would silently unname every declaration an insertRow touches.
	return cell{formula: shifted, meta: cl.meta, text: formulaMarker + renderExpr(shifted) + renderMeta(cl.meta)}
}

// sameReference reports whether a shifted reference expression still names
// exactly what the original reference named (compared in rendered form, which
// is canonical for references).
func sameReference(shifted tsvt.Expr, original tsvt.Reference) bool {
	ref, isRef := shifted.(tsvt.RefOperand)
	return isRef && renderExpr(ref) == renderExpr(tsvt.RefOperand{Ref: original.(tsvt.RangeRef)})
}

// shiftReference shifts one A1 reference, returning a #REF! error literal when
// the edit deletes the cell (or collapses the range) it names.
func shiftReference(ref tsvt.Reference, ax axis, tr transform) tsvt.Expr {
	rangeRef := ref.(tsvt.RangeRef)
	if rangeRef.File != "" {
		return tsvt.RefOperand{Ref: rangeRef} // a cross-sheet ref addresses another sheet — never shift it
	}
	if rangeRef.To == nil {
		return shiftPoint(rangeRef, ax, tr)
	}
	return shiftSpan(rangeRef, ax, tr)
}

// shiftPoint shifts a single-cell reference, collapsing to #REF! when the edit
// deletes the cell it names — or shifts it past what the axis can render, so an
// edit never mints a reference the rest of the library refuses to parse. A
// coordinate already past the addressable bound is left verbatim: the edit
// cannot touch it, and it computes as an error regardless.
func shiftPoint(rangeRef tsvt.RangeRef, ax axis, tr transform) tsvt.Expr {
	coord, isAddressable := ax.get(rangeRef.From)
	if !isAddressable {
		return tsvt.RefOperand{Ref: rangeRef}
	}
	moved, ok := tr.point(coord)
	if !ok || !ax.inBounds(moved) {
		return refError()
	}
	return tsvt.RefOperand{Ref: tsvt.RangeRef{From: ax.set(rangeRef.From, moved)}}
}

// shiftSpan shifts a range's two endpoints. The low transform applies to the
// smaller axis coordinate and the high to the larger — ordered first, so a
// reversed range (D5:D2) is shifted by the same rule the compute path already
// normalizes it with, rather than spuriously collapsing to #REF! on any edit.
// The original From/To endpoint identity (and each endpoint's other-axis
// coordinate) is preserved.
func shiftSpan(rangeRef tsvt.RangeRef, ax axis, tr transform) tsvt.Expr {
	fromC, fromInBounds := ax.get(rangeRef.From)
	toC, toInBounds := ax.get(*rangeRef.To)
	if !fromInBounds || !toInBounds {
		return tsvt.RefOperand{Ref: rangeRef} // an unaddressable endpoint: the edit cannot touch it; left verbatim
	}
	loC, hiC := orderLines(fromC, toC)
	newLo, loOK := tr.lo(loC)
	newHi, hiOK := tr.hi(hiC)
	if !loOK || !hiOK || newLo > newHi || !ax.inBounds(newLo) || !ax.inBounds(newHi) {
		return refError()
	}
	fromCoord, toCoord := newLo, newHi
	if fromC > toC {
		fromCoord, toCoord = newHi, newLo
	}
	to := ax.set(*rangeRef.To, toCoord)
	return tsvt.RefOperand{Ref: tsvt.RangeRef{From: ax.set(rangeRef.From, fromCoord), To: &to}}
}

// orderLines returns its two coordinates low-first.
func orderLines(a, b lineIndex) (lineIndex, lineIndex) {
	if a > b {
		return b, a
	}
	return a, b
}

// refError is the #REF! literal a deleted reference collapses to.
func refError() tsvt.Expr { return tsvt.ErrorLit{Code: string(ErrRef)} }

// mapRefs returns expr with every reference operand replaced by f(ref) and its
// structure otherwise preserved.
func mapRefs(expr tsvt.Expr, f func(tsvt.Reference) tsvt.Expr) tsvt.Expr {
	switch e := expr.(type) {
	case tsvt.RefOperand:
		return f(e.Ref)
	case tsvt.Unary:
		return tsvt.Unary{Op: e.Op, X: mapRefs(e.X, f), IsGrouped: e.IsGrouped}
	case tsvt.Percent:
		return tsvt.Percent{X: mapRefs(e.X, f)}
	case tsvt.Binary:
		return tsvt.Binary{Op: e.Op, Left: mapRefs(e.Left, f), Right: mapRefs(e.Right, f), IsGrouped: e.IsGrouped}
	case tsvt.Call:
		return tsvt.Call{Name: e.Name, Args: mapArgs(e.Args, f), IsPiped: e.IsPiped}
	default:
		return expr
	}
}

// mapArgs applies mapRefs to each argument of a call.
func mapArgs(args []tsvt.Expr, f func(tsvt.Reference) tsvt.Expr) []tsvt.Expr {
	out := make([]tsvt.Expr, len(args))
	for i, arg := range args {
		out[i] = mapRefs(arg, f)
	}
	return out
}
