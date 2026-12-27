// Spilling: rendering a computed sheet's scalars and dynamic-array results
// into the output grid. fillScalars lays down each cell's own value;
// spillArrays then writes each array result from its anchor, or #SPILL! when an
// earlier array already spilled into one of its cells. An array blocked by a
// cell that holds content never gets here: the evaluation already answered
// #SPILL! for it (computer.unblocked).
package engine

import "slices"

// fillScalars renders each cell at its own position: a literal verbatim, a
// formula's computed value (an array renders its top-left anchor here;
// spillArrays overwrites the spilled cells).
func (s Sheet) fillScalars(values [][]Value, d dims) Grid {
	out := make(Grid, d.rows)
	for r := range out {
		out[r] = make([]string, d.cols)
		for c := range out[r] {
			out[r][c] = s.scalarText(values, Address{Row: r, Col: c})
		}
	}
	return out
}

// scalarText renders one cell's own text: a literal verbatim, a formula's value,
// empty when beyond the source grid.
func (s Sheet) scalarText(values [][]Value, at Address) string {
	if at.Row >= len(values) || at.Col >= len(values[at.Row]) {
		return ""
	}
	if cl := s.rowsView()[at.Row][at.Col]; !cl.isFormula() {
		return cl.text
	}
	return values[at.Row][at.Col].String()
}

// spillArrays writes each array result into the output grid, in row-major order
// of the anchors: when two arrays want one cell, the first one gets it.
func spillArrays(out Grid, values [][]Value) {
	taken := make(spilledCells, len(out))
	for r := range values {
		for c := range values[r] {
			if values[r][c].isArray() {
				taken.spill(out, Address{Row: r, Col: c}, values[r][c].arr)
			}
		}
	}
}

// spilledCells marks the output cells that an array has spilled into, one row
// at a time; a row that no array reached stays nil.
type spilledCells [][]bool

// spill writes an array from its anchor and marks its cells, or writes #SPILL!
// at the anchor when an earlier array holds one of them.
func (t spilledCells) spill(out Grid, anchor Address, arr [][]Value) {
	if t.overlaps(anchor, arr) {
		out[anchor.Row][anchor.Col] = string(ErrSpill)
		return
	}
	for i, row := range arr {
		at := anchor.Row + i
		if t[at] == nil {
			t[at] = make([]bool, len(out[at]))
		}
		for j, v := range row {
			out[at][anchor.Col+j] = v.String()
			t[at][anchor.Col+j] = true
		}
	}
}

// overlaps reports whether an earlier array spilled into one of the cells that
// arr would take.
func (t spilledCells) overlaps(anchor Address, arr [][]Value) bool {
	for i, row := range arr {
		reached := t[anchor.Row+i]
		if reached != nil && slices.Contains(reached[anchor.Col:anchor.Col+len(row)], true) {
			return true
		}
	}
	return false
}

// spillBlocked reports whether any non-anchor target cell already holds content.
func (s Sheet) spillBlocked(anchor Address, arr [][]Value) boolResult {
	for i := range arr {
		for j := range arr[i] {
			target := Address{Row: anchor.Row + i, Col: anchor.Col + j}
			if s.blocksSpill(anchor, target) {
				return true
			}
		}
	}
	return false
}

// blocksSpill reports whether target (a spill destination other than the anchor
// itself) already holds content and so blocks the spill.
func (s Sheet) blocksSpill(anchor, target Address) boolResult {
	return boolResult(target != anchor && !bool(s.isEmptyCell(target)))
}

// isEmptyCell reports whether a source cell is empty (spillable): out of the
// source grid, or a blank non-formula cell. It reads through at(), the one
// seam both backings share, so spill blocking answers identically for
// resident and windowed sheets.
func (s Sheet) isEmptyCell(at Address) boolResult {
	cl, inGrid := s.at(rowIndex(at.Row), colIndex(at.Col))
	if !inGrid {
		return true
	}
	return boolResult(cl.text == "" && !bool(cl.isFormula()))
}
