package engine

import (
	"time"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// computer memoizes cell values as they are evaluated in dependency order. Its
// cache and phase slices are allocated once and shared, so value-receiver
// methods mutate them in place (no reassignment) and every recursive read sees
// the same state. now is the wall clock sampled once for the pass (volatile
// functions).
// rng is the pass PRNG, seeded from now so rand()/randbetween()/randarray()
// re-roll each pass yet reproduce for a fixed clock (there is one engine, R1, so
// its dependency-order draw sequence is the semantics); it is a shared pointer
// because the computer is copied by value. tick is the injected recompute-pass
// ordinal read by tick()/frame(). depth counts the evaluations that are open
// around this one: each level hands its own copy of the computer to the next.
// isSettled marks a computer whose long chains are already computed (chain.go).
type computer struct {
	env     embedEnv
	now     time.Time
	memo    memo
	fetcher Fetcher
	rng     passRNG
	names   nameBindings
	sheet   Sheet
	limits  Limits
	tick    Tick
	depth   int

	isSettled bool
}

// newComputer builds a computer sized to the sheet, with the pass clock, the
// engine's generous DefaultLimits (the plain Compute/ComputeAt path; the
// embedding path overrides them with the injected limits), and the sheet's
// name bindings collected up front — so an embedded or foreign sub-sheet's
// computer carries that sheet's own names and no other's, which is what makes
// names sheet-local (SPECIFICATION §5.6) without a scoping mechanism.
func newComputer(s Sheet, now time.Time) computer {
	rng := newPassRNG(prngSeed(now.UnixNano()))
	return computer{
		now:    now,
		rng:    rng,
		sheet:  s,
		names:  collectBindings(s.rowsView()),
		memo:   newDenseMemo(s),
		limits: DefaultLimits(),
	}
}

// cellValue is a cell's evaluated Value: a literal parsed, a formula computed
// (which may be a dynamic array that later spills).
func (c computer) cellValue(row rowIndex, col colIndex, cl cell) Value {
	if !cl.isFormula() {
		return value(textVal(cl.text))
	}
	return c.read(row, col)
}

// read returns the value at (row, col), evaluating and memoizing it on first
// visit. A cell already on the evaluation stack is a circular reference; an
// out-of-grid position is #REF! (memoized like any answer, so it consumes
// budget exactly once). The admit check runs BEFORE the cell is fetched: on
// the windowed path a fetch is real I/O into a bounded cache, and a budget
// that only bounded computed values would leave a refused range reading and
// caching every cell it names.
func (c computer) read(row rowIndex, col colIndex) Value {
	cached, phase := c.memo.lookup(row, col)
	switch phase {
	case phaseDone:
		return cached
	case phaseVisiting:
		return errorValue(ErrCirc)
	case phaseUnvisited:
	}
	if c.isDeep() {
		return c.settled(Address{Row: int(row), Col: int(col)}).read(row, col)
	}
	if !c.memo.admit(row, col) {
		return errorValue(ErrLimit) // over the touched budget: refused BEFORE any fetch
	}
	cl, inGrid := c.sheet.at(row, col)
	if !inGrid {
		c.memo.finish(row, col, errorValue(ErrRef))
		return errorValue(ErrRef)
	}
	result := c.unblocked(Address{Row: int(row), Col: int(col)}, c.evalCell(cl).asCellResult())
	c.memo.finish(row, col, result)
	return result
}

// unblocked is a cell's result, or #SPILL! for an array whose spill is blocked
// by an occupied cell. The refusal is decided here, where the cell gets its
// value, so a formula that reads the cell sees the error the grid shows.
func (c computer) unblocked(at Address, result Value) Value {
	if result.isArray() && bool(c.sheet.spillBlocked(at, result.arr)) {
		return errorValue(ErrSpill)
	}
	return result
}

// readReference is the value a reference to (row, col) reads: the value the
// grid shows in that one cell. A cell that holds an array result shows its
// top-left element, and the rest of the array belongs to the cells it spills
// into.
func (c computer) readReference(row rowIndex, col colIndex) Value {
	return c.read(row, col).scalar()
}

// evalCell evaluates one cell: a literal parses to its value, a formula
// evaluates its expression (which reads other cells).
func (c computer) evalCell(cl cell) Value {
	if !cl.isFormula() {
		return value(textVal(cl.text))
	}
	return resolver{comp: c}.eval(cl.formula)
}

// resolver evaluates expressions against the computer, resolving A1 references.
type resolver struct {
	comp computer
}

// cellset is a resolved reference: the referenced cells' values, and whether it
// was a single cell (a range is not single).
type cellset struct {
	values   []Value
	isSingle boolResult
}

// scalar reduces a cellset to one value: a single cell is its value; a
// multi-cell range used where a scalar is required is #VALUE!.
func (c cellset) scalar() Value {
	if c.isSingle && len(c.values) == 1 {
		return c.values[0]
	}
	return errorValue(ErrValue)
}

// resolveOperand resolves a reference operand: a single A1 cell or an A1 range,
// read from another sheet when the reference carries a `"file"!` qualifier.
func (r resolver) resolveOperand(ref tsvt.Reference) cellset {
	rangeRef := ref.(tsvt.RangeRef)
	if rangeRef.File != "" {
		return r.foreignCells(rangeRef)
	}
	if rangeRef.To == nil {
		return r.resolveSingle(rangeRef.From)
	}
	return r.resolveMatrix(rangeRef.From, *rangeRef.To)
}

// resolveName resolves a `@name` reference (SPECIFICATION §5.6): the binding
// cell's value, read through the same memoized path a cell reference takes —
// which is what makes a name in its own binding cell an ordinary #CIRC! and a
// name's dependency edge indistinguishable from a reference's. An unbound or
// duplicated name is #NAME?; a windowed source whose declarations exceeded the
// budget is #LIMIT!.
func (r resolver) resolveName(ref tsvt.NameRef) Value {
	at, refusal := r.comp.names.resolve(ref.Name)
	if refusal != "" {
		return errorValue(refusal)
	}
	return r.comp.readReference(rowIndex(at.Row), colIndex(at.Col))
}

// resolveSingle resolves a single-cell reference; an unaddressable position
// (`A0`, an over-bound column) is a wholesale #REF! refusal, kept isSingle so
// it propagates through scalar() — and marked, so a lazy consumer reached
// through a dispatcher branch (`countif(if(…, A0, …), …)`) propagates it
// rather than stepping over an unresolved reference (pinned by the
// dispatcher-branch cases in TestCriteria_RefusedRangePropagates).
func (r resolver) resolveSingle(cell tsvt.CellRef) cellset {
	at, ok := a1Address(cell)
	if !ok {
		return cellset{values: []Value{refusalValue(ErrRef)}, isSingle: true}
	}
	return cellset{values: []Value{r.comp.readReference(rowIndex(at.Row), colIndex(at.Col))}, isSingle: true}
}

// resolveMatrix resolves the rectangular hull of two A1 corners (`A1:B3`). When
// both corners are the same cell (`A1:A1`, directly or after a structural edit
// collapses a span), the result is a single cell — so it reads as that cell's
// value in a scalar context rather than #VALUE!.
func (r resolver) resolveMatrix(from, to tsvt.CellRef) cellset {
	a, aok := a1Address(from)
	b, bok := a1Address(to)
	if !aok || !bok {
		return cellset{values: []Value{refusalValue(ErrRef)}}
	}
	if r.overBudget(a, b) {
		return cellset{values: []Value{refusalValue(ErrLimit)}}
	}
	return cellset{values: r.hull(a, b), isSingle: boolResult(a == b)}
}

// overBudget reports whether the inclusive rectangle spanned by a and b holds
// more cells than the pass's span budget. It is checked from the corners alone
// — before any allocation or read — so a written reference can never drive the
// materialization it names; the refusal reuses the same overflow-safe
// dimension-first bound an array result answers to.
func (r resolver) overBudget(a, b Address) boolResult {
	r0, r1 := ordered(gridPos(a.Row), gridPos(b.Row))
	c0, c1 := ordered(gridPos(a.Col), gridPos(b.Col))
	return boolResult(r.comp.limits.spanTooLarge(resultDim(r1-r0+1), resultDim(c1-c0+1)))
}

// a1Address converts an A1 cell to a 0-based (row, col). ok is false for a row
// below 1 (`A0`) and for a column-letter run past the addressable bound (no
// grid can contain it, so it is out of every grid — #REF! at the caller); the
// grammar admits only a column label followed by an integer row, so no other
// shape reaches here.
func a1Address(cell tsvt.CellRef) (Address, boolResult) {
	if cell.Row < 1 {
		return Address{}, false
	}
	col, ok := lettersToIndex(columnLetters(cell.Col))
	if !ok {
		return Address{}, false
	}
	return Address{Row: cell.Row - 1, Col: col}, true
}

// ordered returns its two coordinates low-first.
func ordered(x, y gridPos) (gridPos, gridPos) {
	if x <= y {
		return x, y
	}
	return y, x
}
