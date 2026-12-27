package engine

import (
	"math"
	"strconv"
	"strings"
)

// ErrorValue is a spreadsheet error value — a cell value, not a Go error. It
// propagates through expressions per ADR 0003 (rules 3, 8, 12, 14).
type ErrorValue string

// The error values. #REF! (out-of-grid), #VALUE! (type), #NAME? (unknown
// function), #DIV/0! (division by zero), #CIRC! (a formula whose evaluation
// depends on itself), #N/A (lookup miss / NA()), #NUM! (numeric domain), #NULL!
// (empty range intersection), #SPILL! (blocked dynamic-array spill), #IMPORT!
// (a content-typed import failed — disabled, denied, or a bad handshake),
// #LIMIT! (a reference or result larger than the configured cell budget).
const (
	ErrRef    ErrorValue = "#REF!"
	ErrValue  ErrorValue = "#VALUE!"
	ErrName   ErrorValue = "#NAME?"
	ErrDiv    ErrorValue = "#DIV/0!"
	ErrCirc   ErrorValue = "#CIRC!"
	ErrNA     ErrorValue = "#N/A"
	ErrNum    ErrorValue = "#NUM!"
	ErrNull   ErrorValue = "#NULL!"
	ErrSpill  ErrorValue = "#SPILL!"
	ErrImport ErrorValue = "#IMPORT!"
	ErrLimit  ErrorValue = "#LIMIT!"
)

// valueKind tags the inhabited value shapes plus empty.
type valueKind int

const (
	kindEmpty valueKind = iota
	kindNumber
	kindString
	kindBool
	kindDate
	kindArray
	kindError
)

// Value is an evaluated cell value: empty, number, string, boolean, date, error,
// or a 2-D array (a dynamic-array result that spills, or reduces to its top-left
// value in a scalar context). isRefused marks a wholesale range-resolution
// refusal (see refusalValue); it never survives past the cell that produced it
// (read strips it via asCellResult).
type Value struct {
	str       string
	arr       [][]Value
	kind      valueKind
	num       float64
	isRefused bool
}

// arrayValue wraps a non-empty rows×columns array result.
func arrayValue(m [][]Value) Value { return Value{kind: kindArray, arr: m} }

// emptyValue is the empty cell (§ ADR 0003 rule 8).
func emptyValue() Value { return Value{kind: kindEmpty} }

// numberValue wraps a float result, mapping a non-finite one to #NUM! — the
// error a spreadsheet shows for an overflow or a domain error.
//
// The check belongs here rather than at each call site because a numeric cell
// value must never hold an infinity, and enforcing that by discipline across
// forty constructors failed: `apply` mapped its results and the aggregates did
// not, so a sheet whose cells held 1e308 and 1e308 wrote the literal text
// "+Inf" into the cell summing them. (Exponent notation is a *cell literal*
// spelling, not a formula one — `=1e308` is a syntax error — so the leak was
// only ever reachable from stored data, which is exactly the input a document
// engine has least control over.) That text travels back into documents through
// Compute and Paste. Making the constructor total means no future builtin can
// reintroduce the leak.
func numberValue(n floatVal) Value {
	if f := float64(n); math.IsNaN(f) || math.IsInf(f, 0) {
		return errorValue(ErrNum)
	}
	return Value{kind: kindNumber, num: float64(n)}
}

// stringValue wraps a text result.
func stringValue(s textVal) Value { return Value{kind: kindString, str: string(s)} }

// boolValue wraps a boolean result; the number field carries 1 (true) or 0
// (false) so a bool coerces to a number for free.
func boolValue(isTrue boolResult) Value {
	if isTrue {
		return Value{kind: kindBool, num: 1}
	}
	return Value{kind: kindBool, num: 0}
}

// errorValue wraps an error value.
func errorValue(e ErrorValue) Value { return Value{kind: kindError, str: string(e)} }

// refusalValue wraps an error value that stands for an ENTIRE failed range
// resolution — an unaddressable corner, an over-budget span, an unresolvable
// `"file"!` target — as opposed to an error held by one cell within a resolved
// range. The distinction exists for the lazily-dispatched consumers: they may
// step over per-cell errors by design (a lookup scans past a #REF! hole in a
// ragged grid), but a wholesale refusal has no cells to step over, so every
// consumer must propagate it — otherwise the refusal launders into a plausible
// answer (a countif over a refused range answering 0).
func refusalValue(e ErrorValue) Value {
	return Value{kind: kindError, str: string(e), isRefused: true}
}

// isRefusal reports whether the value is a wholesale range-resolution refusal.
func (v Value) isRefusal() bool { return v.isRefused }

// asCellResult strips the wholesale-refusal marker: once a refusal has become a
// cell's computed value it is an ordinary error cell — a range over THAT cell
// has resolved cells to step over, exactly like a stored error literal — so the
// marker must not leak across the cell boundary and poison hole-tolerant
// consumers of unrelated ranges.
func (v Value) asCellResult() Value {
	v.isRefused = false
	return v
}

// value parses a raw cell string into a Value: empty stays empty, a numeric
// string becomes a number, a recognized error code round-trips as an error, and
// anything else is a string.
//
// "Numeric" means a decimal number, not everything Go's ParseFloat accepts.
// That grammar also admits "NaN", "Inf", "0x1p4" and "1_0", none of which any
// spreadsheet treats as a number — and a TSV exported from one of them
// routinely carries the literal text NaN in a column of otherwise real values.
// Reading that as a number made the cell a #NUM! and every aggregate over its
// column a #NUM! with it, turning one ordinary text cell into a poisoned range.
// A hex float was worse than that: `0x1p4` displayed as itself and computed as
// 16, so the cell said one thing and meant another.
func value(raw textVal) Value {
	if raw == "" {
		return emptyValue()
	}
	if n, ok := decimalNumber(raw); ok {
		return numberValue(n)
	}
	if isErrorCode(raw) {
		return Value{kind: kindError, str: string(raw)}
	}
	return stringValue(raw)
}

// ParseValue is the value that a sheet reads from the text of a literal cell: a
// decimal number, an error value, empty, or text. A literal cell has no boolean
// and no date, so TRUE and 2026-01-02 are text.
func ParseValue(text CellText) Value { return value(textVal(text)) }

// IsTrue reports whether the value is the boolean TRUE. The number 1 and the
// text TRUE are other values. An array reduces to its top-left value.
func (v Value) IsTrue() bool {
	top := v.scalar()
	return top.kind == kindBool && top.num != 0
}

// IsError reports whether the value is an error value, such as #N/A. The text
// "#N/A" that a formula writes is not. An array reduces to its top-left value.
func (v Value) IsError() bool { return v.scalar().isError() }

// Number is the value as a number. isNumber is false for each other kind,
// booleans and dates included. An array reduces to its top-left value.
func (v Value) Number() (number float64, isNumber bool) {
	top := v.scalar()
	return top.num, top.kind == kindNumber
}

// isErrorCode reports whether raw is one of the error values.
func isErrorCode(raw textVal) bool {
	switch ErrorValue(raw) {
	case ErrRef, ErrValue, ErrName, ErrDiv, ErrCirc, ErrNA, ErrNum, ErrNull, ErrSpill, ErrImport, ErrLimit:
		return true
	default:
		return false
	}
}

// isError reports whether the value is an error value.
func (v Value) isError() bool { return v.kind == kindError }

// isEmpty reports whether the value is the empty cell.
func (v Value) isEmpty() bool { return v.kind == kindEmpty }

// isArray reports whether the value is a dynamic-array result.
func (v Value) isArray() bool { return v.kind == kindArray }

// isNumeric reports whether the value is a number: a plain one, or a date,
// which is a number that renders as a calendar date.
func (v Value) isNumeric() bool { return v.kind == kindNumber || v.kind == kindDate }

// scalar is the value in a scalar context: an array reduces to its top-left
// element, any other value is itself.
func (v Value) scalar() Value {
	if v.isArray() {
		return v.arr[0][0]
	}
	return v
}

// String renders a Value as its cell text: empty is "", a number is formatted
// without a trailing zero fraction, a string is itself, an error is its code.
func (v Value) String() string {
	switch v.kind {
	case kindNumber:
		return formatNumber(floatVal(v.num))
	case kindBool:
		if v.num != 0 {
			return "TRUE"
		}
		return "FALSE"
	case kindDate:
		return renderSerial(floatVal(v.num))
	case kindArray:
		return v.arr[0][0].String()
	case kindString, kindError:
		return v.str
	case kindEmpty:
	}
	return ""
}

// asNumber coerces the value to a float for arithmetic: empty is 0, a number is
// itself, and a string is #VALUE! (a string here is non-numeric by
// construction — value() parses every numeric string as a number). An error
// value propagates unchanged.
func (v Value) asNumber() (float64, Value) {
	switch v.kind {
	case kindEmpty:
		return 0, emptyValue()
	case kindNumber, kindBool, kindDate:
		return v.num, v
	case kindError:
		return 0, v
	case kindString, kindArray: // argScalar reduced an array before it came here
	}
	return 0, errorValue(ErrValue)
}

// truthy evaluates §-`if` truthiness (ADR 0003 rule 9): a number is true iff
// non-zero, a string iff non-empty, empty is false; an error propagates via the
// returned Value (ok=false).
func (v Value) truthy() (bool, Value) {
	switch v.kind {
	case kindError:
		return false, v
	case kindNumber, kindBool, kindDate:
		return v.num != 0, v
	case kindString:
		return v.str != "", v
	case kindEmpty, kindArray: // argScalar reduced an array before it came here
	}
	return false, v
}

// decimalNumber reads a cell as a decimal number, refusing the spellings Go
// accepts and spreadsheets do not.
func decimalNumber(raw textVal) (floatVal, bool) {
	if strings.TrimLeft(string(raw), "0123456789+-.eE") != "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(string(raw), 64)
	return floatVal(n), err == nil
}
