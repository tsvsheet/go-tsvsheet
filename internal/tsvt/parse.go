package tsvt

import (
	"github.com/antlr4-go/antlr/v4"

	"github.com/tsvsheet/go-tsvsheet/internal/constants"
	grammar "github.com/tsvsheet/go-tsvsheet/internal/grammar"
)

// maxTokens is how many tokens one formula or directive value may have. The
// parser nests once for each open parenthesis and sign, and each operator nests
// the tree one level deeper, so the number of tokens bounds the stack that the
// parser and every walk of the tree can use.
const maxTokens = 1 << 15

// source is text for the sublanguage parser: a formula or a directive value.
type source string

// newParser builds a parser over src with the default error listeners replaced
// by a collector, so a syntax error becomes constants.ErrSyntax instead of a
// message printed to stderr. A source with more than maxTokens tokens is refused
// before it is parsed: the sink then holds the error, and the parser is empty.
func newParser(src source) (*grammar.TsvsheetParser, *errorSink) {
	collector := &errorCollector{sink: &errorSink{}}

	lexer := grammar.NewTsvsheetLexer(antlr.NewInputStream(string(src)))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(collector)

	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	tokens.Fill()
	if count := len(tokens.GetAllTokens()); count > maxTokens {
		collector.sink.err = constants.ErrSyntax.With(
			nil,
			"message",
			"too many tokens",
			"tokens",
			count,
			"max",
			maxTokens,
		)
		tokens = antlr.NewCommonTokenStream(
			grammar.NewTsvsheetLexer(antlr.NewInputStream("")),
			antlr.TokenDefaultChannel,
		)
	}
	parser := grammar.NewTsvsheetParser(tokens)
	parser.RemoveErrorListeners()
	parser.AddErrorListener(collector)
	return parser, collector.sink
}

// errorSink holds the first collected syntax error so an errorCollector can
// record it from a value-receiver method (the sink is shared by pointer).
type errorSink struct {
	err error
}

// errorCollector records the first syntax error as a sentinel. The mutable
// error lives behind the sink pointer, so the antlr ErrorListener callback is a
// value-receiver method whose write still persists.
type errorCollector struct {
	antlr.DefaultErrorListener
	sink *errorSink
}

// SyntaxError implements antlr.ErrorListener, converting the report into
// constants.ErrSyntax; only the first error is kept.
func (c errorCollector) SyntaxError(
	_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException,
) {
	if c.sink.err == nil {
		c.sink.err = constants.ErrSyntax.With(nil, "line", line, "column", column, "message", msg)
	}
}
