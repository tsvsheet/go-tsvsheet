package engine_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

// TestPass_DrawsLikeTheCellsOfOneSheet states what a pass adds to Expr.Eval: its
// random draws continue from one evaluation to the next, in the sequence that a
// sheet with the same formulas shows.
func TestPass_DrawsLikeTheCellsOfOneSheet(t *testing.T) {
	t.Parallel()

	opts := engine.ComputeOptions{At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	sheet, err := engine.Parse([]byte("=rand()\t=rand()\n=rand()\n"))
	require.NoError(t, err)
	want := sheet.ComputeWith(opts)
	expr, err := engine.CompileExpr([]byte("rand()"))
	require.NoError(t, err)

	pass := engine.NewPass(opts)
	draw := func() string { return engine.FormatValue(pass.Eval(expr, nil)) }
	first, second, third := draw(), draw(), draw()
	assert.Equal(t, []string{want[0][0], want[0][1], want[1][0]}, []string{first, second, third})
	assert.NotEqual(t, first, second)
	assert.Equal(t, first, engine.FormatValue(expr.Eval(nil, opts)), "Expr.Eval is a pass of one")
}

// TestPass_UsesItsOptions states that a pass reads the grid, the clock, the tick
// and the limits as ComputeWith does.
func TestPass_UsesItsOptions(t *testing.T) {
	t.Parallel()

	limits := engine.DefaultLimits()
	limits.ResultBytes = 3
	pass := engine.NewPass(engine.ComputeOptions{
		At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Tick: 7, Limits: limits,
	})
	for src, want := range map[string]string{
		"A1+B1": "5", "year(now())": "2026", "tick()": "7", `rept("x",4)`: "#LIMIT!", "C1": "#REF!",
	} {
		expr, err := engine.CompileExpr([]byte(src))
		require.NoError(t, err)
		assert.Equal(t, want, engine.FormatValue(pass.Eval(expr, engine.Grid{{"2", "3"}})), src)
	}
}
