package engine

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// intArg reads a value as a (truncated) character position/count; a non-numeric
// value yields the value's #VALUE! error.
//
// A magnitude no int can hold is refused rather than converted. Go leaves an
// out-of-range float-to-int conversion implementation-defined, and on a 64-bit
// target it saturates: 9.3e18 becomes the maximum int, which then wraps
// negative when a caller adds a length to it and slices with the result. Every
// caller's range guard passes before that wrap, so the refusal has to happen
// here, at the conversion, rather than at each use.
func intArg(v Value) (charPos, Value) {
	n, nv := v.asNumber()
	if nv.isError() {
		return 0, nv
	}
	truncated, ok := boundedInt(floatVal(n))
	if !ok {
		return 0, errorValue(ErrValue)
	}
	return charPos(truncated), Value{}
}

// argText is the string form of the i-th argument (arguments are error-free by
// the time an eager builtin runs).
func argText(args []Value, i argCount) string { return args[int(i)].String() }

// fnLower and fnUpper change case.
func fnLower(args []Value) Value { return stringValue(textVal(strings.ToLower(argText(args, 0)))) }
func fnUpper(args []Value) Value { return stringValue(textVal(strings.ToUpper(argText(args, 0)))) }

// fnProper capitalizes the first letter of each word, lowercasing the rest.
func fnProper(args []Value) Value {
	afterLetter := false
	proper := strings.Map(func(r rune) rune {
		mapped := unicode.ToUpper(r)
		if afterLetter {
			mapped = unicode.ToLower(r)
		}
		afterLetter = unicode.IsLetter(r)
		return mapped
	}, argText(args, 0))
	return stringValue(textVal(proper))
}

// fnTrim removes leading/trailing spaces and collapses interior runs to one.
// Only the space character counts, as in Excel: a no-break space is text.
func fnTrim(args []Value) Value {
	words := strings.FieldsFunc(argText(args, 0), func(r rune) bool { return r == ' ' })
	return stringValue(textVal(strings.Join(words, " ")))
}

// fnClean removes non-printable (control) characters.
func fnClean(args []Value) Value {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, argText(args, 0))
	return stringValue(textVal(cleaned))
}

// fnLeft and fnRight take a prefix/suffix of a given length (default 1).
func fnLeft(args []Value) Value  { return sideChars(args, true) }
func fnRight(args []Value) Value { return sideChars(args, false) }

// sideChars returns the leading (isFromLeft) or trailing n runes of the text.
func sideChars(args []Value, isFromLeft boolResult) Value {
	runes := []rune(argText(args, 0))
	n, bad := countArg(args)
	if bad.isError() {
		return bad
	}
	n = clampPos(n, charPos(len(runes)))
	if isFromLeft {
		return stringValue(textVal(runes[:n]))
	}
	return stringValue(textVal(runes[charPos(len(runes))-n:]))
}

// countArg reads the optional length argument (default 1); a negative count is
// #VALUE!.
func countArg(args []Value) (charPos, Value) {
	if len(args) < 2 {
		return 1, Value{}
	}
	n, bad := intArg(args[1])
	if bad.isError() {
		return 0, bad
	}
	if n < 0 {
		return 0, errorValue(ErrValue)
	}
	return n, Value{}
}

// clampPos bounds a position/count to the available length.
func clampPos(n, length charPos) charPos {
	if n > length {
		return length
	}
	return n
}

// fnMid returns length runes of text starting at the 1-based position start.
func fnMid(args []Value) Value {
	runes := []rune(argText(args, 0))
	start, bad := intArg(args[1])
	if bad.isError() {
		return bad
	}
	length, bad := intArg(args[2])
	if bad.isError() {
		return bad
	}
	if start < 1 || length < 0 {
		return errorValue(ErrValue)
	}
	from := clampPos(start-1, charPos(len(runes)))
	to := clampPos(from+length, charPos(len(runes)))
	return stringValue(textVal(runes[from:to]))
}

// repeatText repeats text a whole number of times (Excel REPT); a negative
// count is #VALUE!, and a result exceeding the byte budget is #LIMIT! — a
// budget refusal, not a type error (SPECIFICATION §6). REPT dispatches lazily
// (evalRept) so it can read the injected byte limit.
func repeatText(args []Value, limit byteBudget) Value {
	n, bad := intArg(args[1])
	if bad.isError() {
		return bad
	}
	if n < 0 {
		return errorValue(ErrValue)
	}
	text := argText(args, 0)
	if len(text) > 0 && int64(n)*int64(len(text)) > int64(limit) {
		return errorValue(ErrLimit) // result exceeds the byte budget
	}
	return stringValue(textVal(strings.Repeat(text, int(n))))
}

// fnExact is TRUE iff two operands have identical (case-sensitive) text.
func fnExact(args []Value) Value {
	return boolValue(boolResult(argText(args, 0) == argText(args, 1)))
}

// fnT is the operand's text if it is text, else the empty string.
func fnT(args []Value) Value {
	return stringValue(textVal(args[0].str))
}

// fnChar and fnCode convert between a character and its code point. A number
// that is no character — a surrogate half included — is #VALUE!.
func fnChar(args []Value) Value {
	code, bad := intArg(args[0])
	if bad.isError() {
		return bad
	}
	if code < 1 || code > unicode.MaxRune || !utf8.ValidRune(rune(code)) {
		return errorValue(ErrValue)
	}
	return stringValue(textVal(rune(code)))
}

func fnCode(args []Value) Value {
	runes := []rune(argText(args, 0))
	if len(runes) == 0 {
		return errorValue(ErrValue)
	}
	return numberValue(floatVal(runes[0]))
}

// fnValue is a number itself, a date's serial, or the number a text names; any
// other text is #VALUE!.
func fnValue(args []Value) Value {
	if args[0].isNumeric() {
		return numberValue(floatVal(args[0].num))
	}
	n, isNumber := decimalNumber(textVal(strings.TrimSpace(argText(args, 0))))
	if !isNumber {
		return errorValue(ErrValue)
	}
	return numberValue(n)
}
