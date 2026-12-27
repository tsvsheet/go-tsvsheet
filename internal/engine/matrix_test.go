package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestReference_ReadsTheValueAnArrayCellShows holds the one reading of a cell
// that holds an array: every reference to it reads the value it shows.
func TestReference_ReadsTheValueAnArrayCellShows(t *testing.T) {
	t.Parallel()

	// B2 shows 3 and spills 1, 2 below itself.
	const cells = "\n3\t=sort(A2:A4)\n1\t\n2\t\n"
	cases := map[string]string{
		"B2": "1", "B2=1": "TRUE", "B2>1": "FALSE", "B2&\"x\"": "1x", "B2+1": "2", "isnumber(B2)": "TRUE",
		"type(B2)": "1", "n(B2)": "1", "count(B2)": "1", "count(B2:B2)": "1", "sum(B2:B2)": "1",
		"match(1,B2:B2)": "1", "vlookup(1,B2:B2,1)": "1", "countif(B2:B2,1)": "1", "switch(B2,1,\"one\")": "one",
		"if(B2=1,\"y\",\"n\")": "y", "transpose(B2:B2)": "1", "unique(B2:B2)": "1", "index(B2:B2,1,1)": "1",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, cellAt(t, compute(t, "="+expr+cells), 0, 0))
		})
	}
}

func TestReference_ReadsTheRefusalABlockedArrayShows(t *testing.T) {
	t.Parallel()

	// B2 is blocked by the x below it.
	const cells = "\n3\t=sort(A2:A4)\n1\tx\n2\t\n"
	for expr, want := range map[string]string{
		"B2": "#SPILL!", "B2+1": "#SPILL!", "iserror(B2)": "TRUE", "sum(B2:B2)": "#SPILL!", "iferror(B2,0)": "0",
	} {
		assert.Equal(t, want, cellAt(t, compute(t, "="+expr+cells), 0, 0), expr)
	}
}

// TestReference_AnArrayInAScalarSlotIsItsFirstElement holds the one reduction
// (no broadcasting) wherever a formula wants a single value.
func TestReference_AnArrayInAScalarSlotIsItsFirstElement(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"-sequence(3)": "-1", "sequence(3)%": "0.01", "1+sequence(3)": "2", "sequence(3)+1": "2", "1&sequence(3)": "11",
		"sequence(3)=1": "TRUE", "if(sequence(3),\"y\",\"n\")": "y", "ifs(sequence(3),\"y\")": "y",
		"choose(sequence(3),5,6)": "5", "match(sequence(3),C1:D1)": "#N/A", "iserror(sequence(3))": "FALSE",
		"upper(sequence(3))": "1", "sum(sequence(3))": "6",
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, formula1(t, expr))
		})
	}
}
