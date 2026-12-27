// Package engine's operator layer: the arithmetic and comparison semantics
// behind the §5.2 binary operators, kept apart from the function registry that
// dispatches named calls.
package engine

import (
	"math"
	"strings"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// mod is Excel's MOD remainder: it takes the sign of the divisor, unlike Go's
// math.Mod, which takes the sign of the dividend. So MOD(-3,2) is 1 (not -1)
// and MOD(3,-2) is -1 (not 1). The remainder is exact at every magnitude: the
// quotient, which a float cannot hold past 2^53, is never formed.
func mod(l, r floatVal) floatVal {
	remainder := floatVal(math.Mod(float64(l), float64(r)))
	if remainder != 0 && (remainder < 0) != (r < 0) {
		return remainder + r
	}
	return remainder
}

// compare applies a comparison, yielding a boolean TRUE/FALSE (ADR 0004 §1):
// numeric when both operands are numeric (a bool compares as its 1/0), and
// lexicographic when both are strings; a mixed pair is #VALUE!. An empty cell
// takes the kind of the other operand: 0 beside a number, "" beside a text.
func compare(op tsvt.BinaryOp, left, right Value) Value {
	if textual(left) && textual(right) {
		return boolValue(boolResult(stringOrder(op, textVal(left.str), textVal(right.str))))
	}
	if countable(left) && countable(right) {
		return boolValue(boolResult(numberOrder(op, floatVal(left.num), floatVal(right.num))))
	}
	return errorValue(ErrValue)
}

// numericish reports whether a value participates in numeric comparison — a
// number or a boolean (whose 1/0 lives in the number field).
func numericish(v Value) bool { return v.isNumeric() || v.kind == kindBool }

// countable reports whether a value has a number to compare: a numeric value,
// or an empty cell, which counts as 0.
func countable(v Value) bool { return numericish(v) || v.isEmpty() }

// textual reports whether a value has a text to compare: a string, or an empty
// cell, which reads as the empty text.
func textual(v Value) bool { return v.kind == kindString || v.isEmpty() }

// sameValue reports whether two values are the same one, which is what a
// lookup, a criterion and SWITCH ask. It is the `=` comparison, except that an
// empty cell is not the number 0: a search for 0 does not stop at a blank.
func sameValue(a, b Value) boolResult {
	if a.isEmpty() != b.isEmpty() && (numericish(a) || numericish(b)) {
		return false
	}
	return compare(tsvt.OpEq, a, b).num != 0 // the number of a refusal is 0, which reads as "not the same"
}

// numberOrder evaluates a comparison over two numbers.
func numberOrder(op tsvt.BinaryOp, l, r floatVal) bool { return applyOrder(op, orderOf(l, r)) }

// stringOrder evaluates a comparison over two strings lexicographically.
func stringOrder(op tsvt.BinaryOp, l, r textVal) bool {
	return applyOrder(op, rankOrder(strings.Compare(string(l), string(r))))
}
