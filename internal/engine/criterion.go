// The criterion of COUNTIF, SUMIF and AVERAGEIF: which cells a condition
// matches.
//
// A criterion is a value or a text. A text may begin with a comparison
// operator; without one it asks for equality. The rules:
//
//  1. Equality matches a cell of the same value, or a cell that shows the same
//     text: `"done"` matches the text done, `"5"` matches the number 5, and
//     `"#N/A"` matches that error.
//  2. `<>` matches each cell that equality does not match, blank cells
//     included. `"="` matches blank cells and `"<>"` matches the others.
//  3. An order (`<`, `<=`, `>`, `>=`) against a number matches numbers only.
//     Against a text it compares texts, and dates by the ISO text they show.
//     It does not match a blank cell.
//  4. A criterion that is itself an error is the result of the function: a
//     broken condition must not count as zero matches. To count an error, name
//     it as text: `"#N/A"`.
package engine

import (
	"strings"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// criterion is one parsed condition.
type criterion struct {
	op      tsvt.BinaryOp
	shown   string // the operand as text
	operand Value  // what a cell is compared with
}

// criterionOf reads a condition: a text may carry an operator, any other value
// asks for equality with itself.
func criterionOf(condition Value) criterion {
	if !textual(condition) {
		return criterion{op: tsvt.OpEq, operand: condition, shown: condition.String()}
	}
	op, rest := cutOperator(textVal(condition.str))
	return criterion{op: op, operand: value(rest), shown: string(rest)}
}

// cutOperator splits a leading comparison operator from a condition; a
// condition without one asks for equality.
func cutOperator(condition textVal) (tsvt.BinaryOp, textVal) {
	for _, op := range []tsvt.BinaryOp{tsvt.OpGe, tsvt.OpLe, tsvt.OpNe, tsvt.OpGt, tsvt.OpLt, tsvt.OpEq} {
		if rest, ok := strings.CutPrefix(string(condition), string(op)); ok {
			return op, textVal(rest)
		}
	}
	return tsvt.OpEq, condition
}

// matches reports whether a cell meets the condition.
func (c criterion) matches(cell Value) boolResult {
	switch c.op {
	case tsvt.OpEq:
		return c.equals(cell)
	case tsvt.OpNe:
		return !c.equals(cell)
	case tsvt.OpLt, tsvt.OpLe, tsvt.OpGt, tsvt.OpGe,
		tsvt.OpAdd, tsvt.OpSub, tsvt.OpMul, tsvt.OpDiv, tsvt.OpPow, tsvt.OpCat: // cutOperator yields comparisons only
	}
	return c.orders(cell)
}

// equals reports whether the cell holds the operand's value, or shows its text.
func (c criterion) equals(cell Value) boolResult {
	return sameValue(cell, c.operand) || cell.String() == c.shown
}

// orders reports whether the cell compares with the operand as the operator
// asks.
func (c criterion) orders(cell Value) boolResult {
	if c.operand.isNumeric() {
		return boolResult(numericish(cell) && numberOrder(c.op, floatVal(cell.num), floatVal(c.operand.num)))
	}
	hasText := cell.kind == kindString || cell.kind == kindDate
	return boolResult(hasText && stringOrder(c.op, textVal(cell.String()), textVal(c.shown)))
}
