// Two-dimensional arguments: the range-shaped builtins (lookups, dynamic
// arrays, criteria, digests) read an argument as rows and columns rather than
// as a flat list.
package engine

import (
	"slices"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// argMatrix resolves an argument to a 2-D block of values: a range keeps its
// rows×columns shape (for lookups), and an expression that evaluates to an
// array contributes that shape — consumed exactly like a range, so
// `index(sort(…), 2)` reads the sorted block (ADR 0004 §2 array-valued
// arguments). Any other expression is a 1×1 block. refused is the wholesale
// refusal to propagate when the range (or a nested consumer of one) could not
// be resolved at all — returned out of band precisely so no caller can mistake
// it for a block of one error cell and step over it.
func (r resolver) argMatrix(arg tsvt.Expr) (block [][]Value, refused Value) {
	if ref, isRef := arg.(tsvt.RefOperand); isRef {
		m := r.rangeMatrix(ref.Ref)
		if m[0][0].isRefusal() {
			return nil, m[0][0]
		}
		return m, Value{}
	}
	return r.evalMatrix(arg)
}

// evalMatrix shapes a non-reference argument: an array keeps its shape, a
// refusal propagated out of a nested call (sort over a refused range) stays a
// refusal, anything else is a 1×1 block.
func (r resolver) evalMatrix(arg tsvt.Expr) (block [][]Value, refused Value) {
	v := r.eval(arg)
	if v.isRefusal() {
		return nil, v
	}
	if v.isArray() {
		return v.arr, Value{}
	}
	return [][]Value{{v}}, Value{}
}

// rangeMatrix resolves an A1 reference to its rows×columns of values; an
// off-grid endpoint yields a 1×1 #REF! block. A `"file"!` qualifier reads the
// block from another sheet.
func (r resolver) rangeMatrix(ref tsvt.Reference) [][]Value {
	rangeRef := ref.(tsvt.RangeRef)
	if rangeRef.File != "" {
		return r.foreignMatrix(rangeRef)
	}
	from, to, isAddressable := rangeCorners(rangeRef)
	if !isAddressable {
		return [][]Value{{refusalValue(ErrRef)}}
	}
	if r.overBudget(from, to) {
		return [][]Value{{refusalValue(ErrLimit)}}
	}
	return r.block(from, to)
}

// hull reads every cell in the inclusive rectangle spanned by two corners, in
// row-major order; the corners come in any order.
func (r resolver) hull(from, to Address) []Value {
	r0, r1 := ordered(gridPos(from.Row), gridPos(to.Row))
	c0, c1 := ordered(gridPos(from.Col), gridPos(to.Col))
	values := make([]Value, 0, int(r1-r0+1)*int(c1-c0+1))
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			values = append(values, r.comp.readReference(rowIndex(row), colIndex(col)))
		}
	}
	return values
}

// block is the hull of two corners as rows of columns.
func (r resolver) block(from, to Address) [][]Value {
	c0, c1 := ordered(gridPos(from.Col), gridPos(to.Col))
	return slices.Collect(slices.Chunk(r.hull(from, to), int(c1-c0+1)))
}

// rangeCorners resolves a local range's two corner addresses; a single-cell
// reference is its own second corner. isAddressable is false when either corner is
// unaddressable (a row below 1, or a column past the bound) — #REF! at the
// caller.
func rangeCorners(rangeRef tsvt.RangeRef) (from, to Address, isAddressable boolResult) {
	from, fromOK := a1Address(rangeRef.From)
	to, toOK := from, fromOK
	if rangeRef.To != nil {
		to, toOK = a1Address(*rangeRef.To)
	}
	return from, to, fromOK && toOK
}
