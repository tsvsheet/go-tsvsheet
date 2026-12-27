package tsvt_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/constants"
	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// TestParse_TooManyTokensIsASyntaxError states the refusal: a source that could
// nest the parser past the stack of the process is refused before it is parsed,
// complete or not, and a long text is one token.
func TestParse_TooManyTokensIsASyntaxError(t *testing.T) {
	t.Parallel()

	const million = 1_000_000
	for _, src := range []string{
		strings.Repeat("(", million), strings.Repeat("-", million) + "1", strings.Repeat("1+", million) + "1",
	} {
		_, _, err := tsvt.ParseFormula(tsvt.FormulaText(src))
		require.ErrorIs(t, err, constants.ErrSyntax)
		assert.Contains(t, err.Error(), "too many tokens")
	}

	_, _, err := tsvt.ParseFormula(tsvt.FormulaText(`"` + strings.Repeat("(", million) + `"`))
	require.NoError(t, err)
	_, err = tsvt.ParseDirectiveValue(tsvt.ValueText("rows(" + strings.Repeat("1,", million) + "1)"))
	require.ErrorIs(t, err, constants.ErrSyntax)
}

// TestParse_TheMostTokens states the boundary: 2^15 tokens are allowed, the end
// of the source included, and one more pair is not.
func TestParse_TheMostTokens(t *testing.T) {
	t.Parallel()

	signs := 1<<15 - 2 // the number and the end of the source are tokens too
	_, _, err := tsvt.ParseFormula(tsvt.FormulaText(strings.Repeat("-", signs) + "1"))
	require.NoError(t, err)
	_, _, err = tsvt.ParseFormula(tsvt.FormulaText(strings.Repeat("-", signs+1) + "1"))
	require.ErrorIs(t, err, constants.ErrSyntax)
}
