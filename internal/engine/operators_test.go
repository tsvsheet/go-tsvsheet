package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

func TestOperators_AnEmptyCellTakesTheKindOfTheOtherOperand(t *testing.T) {
	t.Parallel()

	// A9 is off the grid's data: use A2, which is blank.
	const cells = "\n\tx\n"
	cases := map[string]string{
		"A2=0": "TRUE", "0=A2": "TRUE", "A2<5": "TRUE", "A2>5": "FALSE", "A2<>0": "FALSE", "A2=1": "FALSE",
		"A2=FALSE": "TRUE", "A2<date(2026,1,1)": "TRUE", "A2=A2": "TRUE", "A2=\"\"": "TRUE", "A2<\"a\"": "TRUE",
		"B2=0": "#VALUE!", "B2>A2": "TRUE", "1=\"1\"": "#VALUE!",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, cellAt(t, compute(t, "="+expr+cells), 0, 0))
		})
	}
}

func TestOperators_ASearchForZeroPassesABlank(t *testing.T) {
	t.Parallel()

	const cells = "\n\ta\n0\tb\n"
	cases := map[string]string{
		"match(0,A2:A3)": "2", "vlookup(0,A2:B3,2)": "b", "countif(A2:A3,0)": "1", "countif(A2:A3,\"=0\")": "1",
		"switch(A2,0,\"zero\",\"blank\")": "blank", "switch(A3,0,\"zero\",\"blank\")": "zero", "match(\"\",A2:A3)": "1",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, cellAt(t, compute(t, "="+expr+cells), 0, 0))
		})
	}
}

func TestOperators_ModIsExactAtEveryMagnitude(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"mod(10^21,7)": "6", "mod(-10^21,7)": "1", "mod(-3,2)": "1", "mod(3,-2)": "-1", "mod(-3,-2)": "-1",
		"mod(0.5,2)": "0.5", "mod(-0.5,2)": "1.5", "mod(0.5,-2)": "-1.5", "mod(0.75,0.5)": "0.25", "mod(-0.75,0.5)": "0.25",
		"mod(6,-3)": "0", "mod(6,3)": "0", "mod(-6,3)": "0", "mod(5.5,2)": "1.5", "mod(5,0)": "#DIV/0!", "mod(1,10^300)": "1",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}

func TestOperators_AJoinedTextStaysWithinTheByteBudget(t *testing.T) {
	t.Parallel()

	limits := engine.DefaultLimits()
	limits.ResultBytes = 4
	assert.Equal(t, "abcd", computeWithCell(t, "=\"ab\"&\"cd\"\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, "=\"ab\"&\"cde\"\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, "=concatenate(\"ab\",\"cde\")\n", limits))
	assert.Equal(t, "#LIMIT!", computeWithCell(t, "=base64(\"abcd\")\n", limits))
	assert.Equal(t, "abcde", computeWithCell(t, "=A2\nabcde\n", limits), "a stored text is no result")
}

func TestOperators_AnArrayResultStaysWithinTheCellBudget(t *testing.T) {
	t.Parallel()

	limits := engine.DefaultLimits()
	limits.ResultCells, limits.SpanCells = 2, 9
	const cells = "\t\t3\n\t\t1\n\t\t2\n"
	assert.Equal(t, "1", computeWithCell(t, "=sort(C1:C2)"+cells, limits))
	for _, expr := range []string{"sort(C1:C3)", "transpose(C1:C3)", "unique(C1:C3)", "flatten(C1:C3)"} {
		assert.Equal(t, "#LIMIT!", computeWithCell(t, "="+expr+cells, limits), expr)
	}
}
