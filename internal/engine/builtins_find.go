// Finding and replacing inside a text: FIND, SEARCH, SUBSTITUTE and REPLACE.
// Positions and lengths count characters.
package engine

import (
	"strings"
	"unicode/utf8"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// fnFind and fnSearch report the 1-based position of a substring; FIND is
// case-sensitive, SEARCH is not. Not found is #VALUE!.
func fnFind(args []Value) Value   { return locate(args, true) }
func fnSearch(args []Value) Value { return locate(args, false) }

// locate finds needle in haystack from an optional 1-based start (default 1).
// Positions count characters, as LEN, MID and REPLACE do, so what FIND returns
// is what MID accepts.
func locate(args []Value, isCaseSensitive boolResult) Value {
	needle, haystack := argText(args, 0), argText(args, 1)
	if !isCaseSensitive {
		needle, haystack = strings.ToLower(needle), strings.ToLower(haystack)
	}
	start, bad := startArg(args)
	if bad.isError() {
		return bad
	}
	characters := []rune(haystack)
	if int(start) > len(characters) {
		return errorValue(ErrValue)
	}
	before, _, found := strings.Cut(string(characters[start:]), needle)
	if !found {
		return errorValue(ErrValue)
	}
	return numberValue(floatVal(int(start) + utf8.RuneCountInString(before) + 1))
}

// startArg reads the optional 1-based start position (default 1) as a 0-based
// offset; a start below 1 is #VALUE!.
func startArg(args []Value) (charPos, Value) {
	if len(args) < 3 {
		return 0, Value{}
	}
	n, bad := intArg(args[2])
	if bad.isError() {
		return 0, bad
	}
	if n < 1 {
		return 0, errorValue(ErrValue)
	}
	return n - 1, Value{}
}

// evalSubstitute evaluates SUBSTITUTE(text, old, new, [instance]) — every
// occurrence of old replaced, or only the 1-based instance — under the byte
// budget. An empty old text occurs nowhere, so the text comes back unchanged.
func (r resolver) evalSubstitute(args []tsvt.Expr) Value {
	if len(args) < 3 || len(args) > 4 {
		return errorValue(ErrValue)
	}
	values := r.argValues(args, paramModes{})
	if bad, found := firstError(values); found {
		return bad
	}
	nth, bad := instanceArg(values)
	if bad.isError() {
		return bad
	}
	return substitute(values, nth, r.comp.limits.textBudget())
}

// everyInstance asks SUBSTITUTE for each occurrence rather than one of them.
const everyInstance charPos = -1

// instanceArg reads SUBSTITUTE's optional instance number, which counts from 1;
// a number below 1 is #VALUE!.
func instanceArg(args []Value) (charPos, Value) {
	if len(args) < 4 {
		return everyInstance, Value{}
	}
	nth, bad := intArg(args[3])
	if bad.isError() {
		return 0, bad
	}
	if nth < 1 {
		return 0, errorValue(ErrValue)
	}
	return nth, Value{}
}

// substitute replaces old in the text, refusing with #LIMIT! before it builds a
// result over the byte budget.
func substitute(args []Value, nth charPos, limit byteBudget) Value {
	text, old, replacement := argText(args, 0), argText(args, 1), argText(args, 2)
	if old == "" {
		return stringValue(textVal(text))
	}
	if nth != everyInstance {
		return stringValue(substituteNth(textVal(text), textVal(old), textVal(replacement), nth))
	}
	grown := int64(strings.Count(text, old)) * int64(len(replacement)-len(old))
	if int64(len(text))+grown > int64(limit) {
		return errorValue(ErrLimit)
	}
	return stringValue(textVal(strings.ReplaceAll(text, old, replacement)))
}

// substituteNth replaces only the nth (1-based) occurrence of old; a text with
// fewer occurrences comes back unchanged.
func substituteNth(text, old, replacement textVal, nth charPos) textVal {
	pieces := strings.SplitN(string(text), string(old), int(nth)+1)
	if len(pieces) <= int(nth) {
		return text
	}
	tail := textVal(pieces[nth])
	return text[:len(text)-len(tail)-len(old)] + replacement + tail
}

// fnReplace replaces length characters of text starting at the 1-based start.
func fnReplace(args []Value) Value {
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
	return stringValue(textVal(string(runes[:from]) + argText(args, 3) + string(runes[to:])))
}
