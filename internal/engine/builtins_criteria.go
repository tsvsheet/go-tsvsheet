package engine

import "github.com/tsvsheet/go-tsvsheet/internal/tsvt"

// evalCriteria dispatches the conditional-aggregate builtins, which pair a range
// with a criterion. ok is false for any other name.
func (r resolver) evalCriteria(name funcName, args []tsvt.Expr) (Value, boolResult) {
	switch name {
	case fnCountif:
		return r.criteriaCount(args), true
	case "sumif":
		return r.criteriaSum(args, false), true
	case "averageif":
		return r.criteriaSum(args, true), true
	default:
		return Value{}, false
	}
}

// isCriteria reports whether name is one of the conditional-aggregate builtins.
func isCriteria(name funcName) boolResult { return isAmong(name, criteriaFns) }

// fnCountif names the counting criteria builtin.
const fnCountif = "countif"

// criteriaFns are the lazily-dispatched criteria builtins.
var criteriaFns = []funcName{fnCountif, "sumif", "averageif"}

// criteriaCount implements COUNTIF(range, criterion).
func (r resolver) criteriaCount(args []tsvt.Expr) Value {
	if len(args) != 2 {
		return errorValue(ErrValue)
	}
	m, refused := r.argMatrix(args[0])
	if refused.isError() {
		return refused
	}
	condition := r.argScalar(args[1])
	if condition.isError() {
		return condition
	}
	wanted := criterionOf(condition)
	count := 0
	for _, cell := range flatten1D(m) {
		if wanted.matches(cell) {
			count++
		}
	}
	return numberValue(floatVal(count))
}

// criteriaRanges resolves a criteria call's cell range (args[0]) and optional
// sum range (args[2], defaulting to the cell range), flattened row-major; a
// wholesale refusal of either range propagates.
func (r resolver) criteriaRanges(args []tsvt.Expr) (cells, sumCells []Value, refused Value) {
	m, refused := r.argMatrix(args[0])
	if refused.isError() {
		return nil, nil, refused
	}
	cells = flatten1D(m)
	sumCells = cells
	if len(args) == 3 {
		sm, sumRefused := r.argMatrix(args[2])
		if sumRefused.isError() {
			return nil, nil, sumRefused
		}
		sumCells = flatten1D(sm)
	}
	return cells, sumCells, Value{}
}

// criteriaSum implements SUMIF/AVERAGEIF(range, criterion, [sumRange]); when a
// sum range is given the matching positions are summed there.
func (r resolver) criteriaSum(args []tsvt.Expr, isAverage boolResult) Value {
	if len(args) < 2 || len(args) > 3 {
		return errorValue(ErrValue)
	}
	cells, sumCells, refused := r.criteriaRanges(args)
	if refused.isError() {
		return refused
	}
	condition := r.argScalar(args[1])
	if condition.isError() {
		return condition
	}
	total, matched, bad := foldMatches(cells, sumCells, criterionOf(condition))
	if bad.isError() {
		return bad
	}
	if isAverage {
		return divide(floatVal(total), floatVal(matched))
	}
	return numberValue(floatVal(total))
}

// foldMatches sums the sumCells at positions whose cells match the criterion,
// reporting the total, how many cells it summed, and any error operand in the
// sum. An empty cell is no operand, as in every aggregate (numerics).
func foldMatches(cells, sumCells []Value, wanted criterion) (float64, int, Value) {
	total := 0.0
	matched := 0
	for i, cell := range cells {
		if i >= len(sumCells) || sumCells[i].isEmpty() || !bool(wanted.matches(cell)) {
			continue
		}
		n, bad := sumCells[i].asNumber()
		if bad.isError() {
			return 0, 0, bad
		}
		total += n
		matched++
	}
	return total, matched, Value{}
}
