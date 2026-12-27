// Package engine's regex family: the three REGEX* builtins over Go's RE2
// syntax, kept apart from the plain text builtins because a bad pattern is a
// value error rather than a text operation.
package engine

import (
	"regexp"
	"strings"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// fnRegexMatch reports whether text matches a regular expression.
func fnRegexMatch(args []Value) Value {
	re, bad := compileRegex(textVal(argText(args, 1)))
	if bad.isError() {
		return bad
	}
	return boolValue(boolResult(re.MatchString(argText(args, 0))))
}

// fnRegexExtract returns the first match of a regular expression; no match is
// #N/A.
func fnRegexExtract(args []Value) Value {
	re, bad := compileRegex(textVal(argText(args, 1)))
	if bad.isError() {
		return bad
	}
	subject := argText(args, 0)
	if !re.MatchString(subject) {
		return errorValue(ErrNA)
	}
	return stringValue(textVal(re.FindString(subject)))
}

// evalRegexReplace evaluates REGEXREPLACE(text, pattern, replacement) — every
// match replaced — under the byte budget.
func (r resolver) evalRegexReplace(args []tsvt.Expr) Value {
	if len(args) != 3 {
		return errorValue(ErrValue)
	}
	values := r.argValues(args, paramModes{})
	if bad, found := firstError(values); found {
		return bad
	}
	re, bad := compileRegex(textVal(argText(values, 1)))
	if bad.isError() {
		return bad
	}
	return replaceMatches(re, textVal(argText(values, 0)), textVal(argText(values, 2)), r.comp.limits.textBudget())
}

// replacing is one REGEXREPLACE under way: the pattern, the text it runs over,
// and the byte budget of the result.
type replacing struct {
	pattern *regexp.Regexp
	text    textVal
	limit   byteBudget
}

// replaceMatches is regexp's ReplaceAllString, refusing with #LIMIT! as soon as
// the result passes the byte budget.
func replaceMatches(re *regexp.Regexp, text, replacement textVal, limit byteBudget) Value {
	run := replacing{pattern: re, text: text, limit: limit}
	template := templatePieces(replacement)
	var out []byte
	end := 0
	for _, match := range re.FindAllStringSubmatchIndex(string(text), -1) {
		out = append(out, text[end:match[0]]...)
		expanded, isWithin := run.expand(out, template, match)
		if !isWithin {
			return errorValue(ErrLimit)
		}
		out, end = expanded, match[1]
	}
	return stringValue(textVal(string(out) + string(text[end:])))
}

// expand appends the replacement of one match, reporting false once the result
// is over the budget. The replacement goes in piece by piece, so the most that
// one step can add past the budget is the text itself.
func (r replacing) expand(out []byte, template []string, match []int) ([]byte, bool) {
	for _, piece := range template {
		out = r.pattern.ExpandString(out, piece, string(r.text), match)
		if len(out) > int(r.limit) {
			return nil, false
		}
	}
	return out, true
}

// templatePieces cuts a replacement before each `$`, keeping the escape `$$`
// whole, so that each piece names one group at most.
func templatePieces(replacement textVal) []string {
	var pieces []string
	for rest := string(replacement); rest != ""; {
		size := pieceSize(textVal(rest))
		pieces = append(pieces, rest[:size])
		rest = rest[size:]
	}
	return pieces
}

// pieceSize is the length of the first piece of a non-empty replacement.
func pieceSize(rest textVal) int {
	if strings.HasPrefix(string(rest), "$$") {
		return len("$$")
	}
	if next := strings.Index(string(rest[1:]), "$"); next >= 0 {
		return next + 1
	}
	return len(rest)
}

// compileRegex compiles a pattern, reporting an invalid pattern as #VALUE!.
func compileRegex(pattern textVal) (*regexp.Regexp, Value) {
	re, err := regexp.Compile(string(pattern))
	if err != nil {
		return nil, errorValue(ErrValue)
	}
	return re, Value{}
}
