package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCriterion_WhatEachConditionMatches(t *testing.T) {
	t.Parallel()

	// A2 1, A3 10, A4 done, A5 blank, A6 TRUE (computed), A7 a date, A8 #N/A, A9 open
	const cells = "\n1\n10\ndone\n\n=1=1\n=date(2026,12,26)\n=na()\nopen\n"
	cases := map[string]string{
		// rule 1: the same value, or the same shown text
		`"done"`: "1", `"=done"`: "1", `10`: "1", `"10"`: "1", `"=10"`: "1", `"TRUE"`: "1",
		`TRUE`: "2", `1`: "2", // TRUE equals 1 in this language
		`"2026-12-26"`: "1", `date(2026,12,26)`: "1", `"#N/A"`: "1", `"DONE"`: "0", `0`: "0",
		// rule 2: the complement, blanks included
		`"<>done"`: "7", `"<>10"`: "7", `"="`: "1", `""`: "1", `"<>2026-12-26"`: "7", `"<>#N/A"`: "7", `"<>"`: "7",
		// rule 3: orders
		`"<5"`: "2", `"<=10"`: "3", `">1"`: "2", `">=1"`: "4", `">10"`: "1", `">0"`: "4",
		`">e"`: "1", `"<e"`: "2", `"<="`: "0",
		// rule 4: a broken condition is the result
		`na()`: "#N/A", `A8`: "#N/A", `A2:A3`: "#VALUE!", `"z"!A1`: "#REF!",
	}
	for condition, want := range cases {
		t.Run(condition, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, cellAt(t, compute(t, "=countif(A2:A9,"+condition+")"+cells), 0, 0))
		})
	}
}

func TestCriterion_SumsAndAveragesSkipBlankOperands(t *testing.T) {
	t.Parallel()

	const cells = "\na\t2\na\t\nb\t5\na\t4\n"
	cases := map[string]string{
		`sumif(A2:A5,"a",B2:B5)`:     "6",
		`sumif(A2:A5,"<>a",B2:B5)`:   "5",
		`averageif(A2:A5,"a",B2:B5)`: "3", // two operands, not three
		`averageif(A2:A5,"z",B2:B5)`: "#DIV/0!",
		`averageif(B2:B5,">2")`:      "4.5",
		`sumif(A2:A5,"a",B2:B3)`:     "2", // a shorter sum range ends the sum
		`sumif(A2:A5,"z"!A1,B2:B5)`:  "#REF!",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, cellAt(t, compute(t, "="+expr+cells), 0, 0))
		})
	}
}
