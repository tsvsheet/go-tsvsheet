package engine

import "github.com/tsvsheet/go-tsvsheet/internal/tsvt"

// maxDepth is how many evaluations may be open inside each other. Every nested
// operand opens one, and so does a reference to a cell that is not computed yet,
// so the count covers a deep formula, a long chain of cells, and a chain of
// deep formulas alike. Go ends the whole process when a stack passes its
// ceiling, and no caller can recover from that, so the engine refuses first.
//
// One level takes up to 13 KB of stack on a 64-bit computer, so the limit stays
// below a quarter of the 1 GB that Go allows, and below the 250 MB that it allows
// on a 32-bit computer.
const maxDepth = 1 << 14

// eval evaluates a §11 expression to a Value; error values propagate strictly
// (ADR 0003 rule 3), left operand first. An evaluation nested deeper than
// maxDepth is #LIMIT!.
func (r resolver) eval(expr tsvt.Expr) Value {
	if r.comp.depth >= maxDepth {
		return errorValue(ErrLimit)
	}
	r.comp.depth++
	return r.evalNode(expr)
}

// evalNode evaluates one expression node, one level below its parent.
func (r resolver) evalNode(expr tsvt.Expr) Value {
	switch e := expr.(type) {
	case tsvt.Number:
		return value(textVal(e.Text))
	case tsvt.StringLit:
		return stringValue(textVal(e.Value))
	case tsvt.BoolLit:
		return boolValue(boolResult(e.IsTrue))
	case tsvt.ErrorLit:
		return errorValue(ErrorValue(e.Code))
	case tsvt.RefOperand:
		return r.resolveOperand(e.Ref).scalar()
	case tsvt.NameRef:
		return r.resolveName(e)
	case tsvt.Unary:
		return r.evalUnary(e)
	case tsvt.Percent:
		return r.evalPercent(e)
	case tsvt.Binary:
		return r.evalBinary(e)
	default: // tsvt.Call
		return r.evalCall(expr.(tsvt.Call))
	}
}

// evalPercent applies a postfix percent: `50%` is 0.5. A non-numeric operand is
// #VALUE!; an error propagates.
func (r resolver) evalPercent(e tsvt.Percent) Value {
	n, v := r.argScalar(e.X).asNumber()
	if v.isError() {
		return v
	}
	return numberValue(floatVal(n / 100))
}

// evalUnary applies a unary sign; a non-numeric operand is #VALUE!, an error
// propagates.
func (r resolver) evalUnary(e tsvt.Unary) Value {
	n, v := r.argScalar(e.X).asNumber()
	if v.isError() {
		return v
	}
	if e.Op == tsvt.OpNeg {
		return numberValue(floatVal(-n))
	}
	return numberValue(floatVal(n))
}

// evalBinary evaluates a binary operation, propagating an error operand before
// dispatching comparison, text concatenation, or arithmetic.
func (r resolver) evalBinary(e tsvt.Binary) Value {
	left := r.argScalar(e.Left)
	if left.isError() {
		return left
	}
	right := r.argScalar(e.Right)
	if right.isError() {
		return right
	}
	switch {
	case isComparison(e.Op):
		return compare(e.Op, left, right)
	case e.Op == tsvt.OpCat:
		return joinText([]Value{left, right}, "", false, r.comp.limits.textBudget())
	default:
		return arithmetic(e.Op, left, right)
	}
}

// isComparison reports whether op is a §11 comparison operator (level 5).
func isComparison(op tsvt.BinaryOp) bool {
	switch op {
	case tsvt.OpEq, tsvt.OpNe, tsvt.OpLt, tsvt.OpLe, tsvt.OpGt, tsvt.OpGe:
		return true
	case tsvt.OpAdd, tsvt.OpSub, tsvt.OpMul, tsvt.OpDiv, tsvt.OpPow, tsvt.OpCat:
	}
	return false
}

// arithmetic applies a multiplicative/additive operator over numeric operands
// (ADR 0003 rules 8, 14).
func arithmetic(op tsvt.BinaryOp, left, right Value) Value {
	l, lv := left.asNumber()
	if lv.isError() {
		return lv
	}
	r, rv := right.asNumber()
	if rv.isError() {
		return rv
	}
	return apply(op, floatVal(l), floatVal(r))
}

// apply computes a numeric binary result, guarding division by zero and mapping
// a non-finite result (overflow to ±Inf, or a domain error such as a negative
// base to a fractional power) to #NUM! rather than leaking a Go "NaN"/"+Inf"
// token into the cell — matching Excel and the POWER/SQRT builtins.
func apply(op tsvt.BinaryOp, l, r floatVal) Value {
	switch op {
	case tsvt.OpMul:
		return mathResult(l * r)
	case tsvt.OpAdd:
		return mathResult(l + r)
	case tsvt.OpSub:
		return mathResult(l - r)
	case tsvt.OpPow:
		return mathResult(mPow(l, r))
	case tsvt.OpDiv,
		tsvt.OpCat, tsvt.OpEq, tsvt.OpNe, tsvt.OpLt, tsvt.OpLe, tsvt.OpGt, tsvt.OpGe: // evalBinary answers these
	}
	return divide(l, r)
}

// divide applies division, yielding #DIV/0! on a zero divisor and #NUM! on a
// non-finite (overflow) quotient.
func divide(l, r floatVal) Value {
	if r == 0 {
		return errorValue(ErrDiv)
	}
	return mathResult(l / r)
}
