package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

// addr is a test helper: a 0-based cell address.
func addr(row, col int) engine.Address { return engine.Address{Row: row, Col: col} }

func TestPrecedents_SingleAndRange(t *testing.T) {
	t.Parallel()

	// C1 = A1 + sum(A1:B2): a single-cell ref and a two-cell range.
	s := parse(t, "1\t2\t=A1 + sum(A1:B2)\n")
	spans := s.Precedents(addr(0, 2))
	require.Len(t, spans, 2)
	assert.Equal(t, engine.Span{From: addr(0, 0), To: addr(0, 0)}, spans[0]) // A1
	assert.Equal(t, engine.Span{From: addr(0, 0), To: addr(1, 1)}, spans[1]) // A1:B2
}

func TestPrecedents_LiteralOrOffGridOrNoRefs(t *testing.T) {
	t.Parallel()

	s := parse(t, "5\t=1 + 2\n")
	assert.Nil(t, s.Precedents(addr(0, 0))) // literal cell
	assert.Nil(t, s.Precedents(addr(0, 1))) // formula with no references
	assert.Nil(t, s.Precedents(addr(9, 9))) // off the grid
}

func TestPrecedents_MalformedRowZeroReferenceSkipped(t *testing.T) {
	t.Parallel()

	// The grammar admits A0 / A1:B0, but a flat grid has no row 0 — refSpan
	// drops such references (both the From and the To endpoint paths).
	assert.Nil(t, parse(t, "=A0\n").Precedents(addr(0, 0)))
	assert.Nil(t, parse(t, "=A1:B0\n").Precedents(addr(0, 0)))
}

func TestDependents_ReverseEdge(t *testing.T) {
	t.Parallel()

	// A1 is read by B1 (=A1) and C1 (=sum(A1:A2)); A2 only by C1.
	s := parse(t, "1\t=A1\t=sum(A1:A2)\n10\n")
	assert.Equal(t, []engine.Address{addr(0, 1), addr(0, 2)}, s.Dependents(addr(0, 0)))
	assert.Equal(t, []engine.Address{addr(0, 2)}, s.Dependents(addr(1, 0)))
}

func TestDependents_None(t *testing.T) {
	t.Parallel()

	// A cell no formula references has no dependents.
	assert.Nil(t, parse(t, "1\t2\t=A1\n").Dependents(addr(0, 1)))
}

func TestReferences_ANameIsAnEdge(t *testing.T) {
	t.Parallel()

	sheet := parse(t, "=1+1 |@ named(Rate)\t=@rate*C1\t3\n=@Rate\t=@gone\t=sum(A1:C1)\n")
	a1, c1 := engine.Address{}, engine.Address{Col: 2}
	assert.Equal(t, []engine.Span{{From: c1, To: c1}, {From: a1, To: a1}}, sheet.Precedents(engine.Address{Col: 1}))
	assert.Empty(t, sheet.Precedents(engine.Address{Row: 1, Col: 1}), "an unbound name reads nothing")
	assert.Equal(t, []engine.Address{{Col: 1}, {Row: 1}, {Row: 1, Col: 2}}, sheet.Dependents(a1))
}
