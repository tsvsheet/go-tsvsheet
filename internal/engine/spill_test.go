package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

// TestSpill_ArrayFillsEmptyCells states the spill contract at its own seam: an
// array result writes from its anchor into empty cells, and every spilled cell
// renders the array's value rather than its own emptiness.
func TestSpill_ArrayFillsEmptyCells(t *testing.T) {
	t.Parallel()

	g := compute(t, "=sequence(3)\t\n\t\n\t\n")
	assert.Equal(t, "1", cellAt(t, g, 0, 0))
	assert.Equal(t, "2", cellAt(t, g, 1, 0))
	assert.Equal(t, "3", cellAt(t, g, 2, 0))
}

// TestSpill_BlockedByOccupiedCellIsSpillError states the refusal: a spill
// whose target holds content answers #SPILL! at the anchor and writes nothing
// over the occupant.
func TestSpill_BlockedByOccupiedCellIsSpillError(t *testing.T) {
	t.Parallel()

	g := compute(t, "=sequence(3)\t\nblocker\t\n\t\n")
	assert.Equal(t, "#SPILL!", cellAt(t, g, 0, 0))
	assert.Equal(t, "blocker", cellAt(t, g, 1, 0), "the occupant is never overwritten")
}

// TestSpill_AnchorCellDoesNotBlockItself states the anchor rule: the formula's
// own cell is the spill's first target and never counts as an occupant.
// TestSpill_OnlyTheCellsOfTheResultBlockIt puts text on every side of an array:
// in its last cells it blocks the spill, and next to it it does not.
func TestSpill_OnlyTheCellsOfTheResultBlockIt(t *testing.T) {
	t.Parallel()

	for at, want := range map[engine.Address]string{
		addr(4, 4): "#SPILL!", addr(4, 2): "#SPILL!", addr(2, 4): "#SPILL!", addr(3, 3): "#SPILL!",
		addr(0, 0): "1", addr(1, 2): "1", addr(2, 1): "1", addr(1, 1): "1", addr(5, 2): "1", addr(2, 5): "1", addr(5, 5): "1",
	} {
		s, err := parse(t, "\n").Set(addr(2, 2), "=sequence(3,3)", engine.DefaultLimits())
		require.NoError(t, err)
		s, err = s.Set(at, "x", engine.DefaultLimits())
		require.NoError(t, err)
		assert.Equal(t, want, s.Compute()[2][2], at.String())
	}
}

func TestSpill_AnchorCellDoesNotBlockItself(t *testing.T) {
	t.Parallel()

	g := compute(t, "=sequence(2)\n\n")
	assert.Equal(t, "1", cellAt(t, g, 0, 0))
	assert.Equal(t, "2", cellAt(t, g, 1, 0))
}

// TestSpill_TheFirstOfTwoOverlappingArraysWins states what happens when two
// arrays want one cell: the first anchor in reading order gets it, and the
// other one answers #SPILL! rather than writing over it.
func TestSpill_TheFirstOfTwoOverlappingArraysWins(t *testing.T) {
	t.Parallel()

	// A2 spills right over B2:C2; B1 spills down over B2:B3.
	g := compute(t, "\t=sequence(3)\t\n=sequence(1,3)\t\t\n\t\t\n")
	assert.Equal(t, engine.Grid{{"", "1", ""}, {"#SPILL!", "2", ""}, {"", "3", ""}}, g)

	// The refused array takes nothing, so a third one has room where it does not
	// meet the first.
	g = compute(t, "=sequence(1,2)\t\t\n\t=sequence(2,2)\t\n\t\t\n")
	assert.Equal(t, engine.Grid{{"1", "2", ""}, {"", "1", "2"}, {"", "3", "4"}}, g)

	g = compute(t, "\t=sequence(3)\t=sequence(3)\n=sequence(1,3)\t\t\n\t\t\n")
	assert.Equal(t, engine.Grid{{"", "1", "1"}, {"#SPILL!", "2", "2"}, {"", "3", "3"}}, g)
}
