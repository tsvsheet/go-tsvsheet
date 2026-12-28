package engine_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

// errNoSheet is what the in-memory loader returns for an unknown reference.
var errNoSheet = errors.New("no such sheet")

// memLoader is an in-memory Loader over a name→source map; the resolved
// path is the reference itself (a flat namespace), which is enough to exercise
// embedding and cycle detection without a filesystem.
func memLoader(sheets map[string]string) engine.Loader {
	return func(_, ref engine.Path) (engine.Sheet, engine.Path, error) {
		src, ok := sheets[string(ref)]
		if !ok {
			return engine.Sheet{}, "", errNoSheet
		}
		s, err := engine.Parse([]byte(src))
		return s, ref, err
	}
}

// embedGrid parses root and computes it with the loader and a base path.
func embedGrid(t *testing.T, root string, sheets map[string]string) engine.Grid {
	t.Helper()
	s, err := engine.Parse([]byte(root))
	require.NoError(t, err)
	return s.ComputeWith(engine.ComputeOptions{Loader: memLoader(sheets), Base: "root"})
}

func TestEmbed_OutputValueFlowsIntoCell(t *testing.T) {
	t.Parallel()

	// The root's A1 embeds "child", whose OUTPUT cell sums a column.
	g := embedGrid(t, "=sheet(\"child\")\n", map[string]string{
		"child": "1\n2\n3\n=output(sum(A1:A3))\n",
	})
	assert.Equal(t, "6", cellAt(t, g, 0, 0))
}

func TestEmbed_InputsParameteriseTheSubSheet(t *testing.T) {
	t.Parallel()

	// SHEET passes two arguments; the child reads them with INPUT and outputs
	// their sum — a spreadsheet used as a function.
	g := embedGrid(t, "=sheet(\"add\", 10, 20)\n", map[string]string{
		"add": "=output(input(1) + input(2))\n",
	})
	assert.Equal(t, "30", cellAt(t, g, 0, 0))
}

func TestEmbed_NestedSubSheets(t *testing.T) {
	t.Parallel()

	// root embeds "outer", which itself embeds "inner"; values flow up the chain.
	g := embedGrid(t, "=sheet(\"outer\")\n", map[string]string{
		"outer": "=output(sheet(\"inner\") * 2)\n",
		"inner": "=output(21)\n",
	})
	assert.Equal(t, "42", cellAt(t, g, 0, 0))
}

func TestEmbed_NoLoaderIsRef(t *testing.T) {
	t.Parallel()

	// A plain compute has no loader, so SHEET cannot resolve → #REF!.
	assert.Equal(t, "#REF!", cellAt(t, compute(t, "=sheet(\"child\")\n"), 0, 0))
}

func TestEmbed_FailureModes(t *testing.T) {
	t.Parallel()

	sheets := map[string]string{
		"noout":  "1\n2\n",                   // no OUTPUT cell
		"twoout": "=output(1)\t=output(2)\n", // two OUTPUT cells
		"needs":  "=output(input(1))\n",      // needs an argument
		"badidx": "=output(input(\"x\"))\n",  // non-numeric INPUT index
	}
	cases := map[string]string{
		"=sheet()":            string(engine.ErrValue), // SHEET arity
		"=sheet(1/0)":         string(engine.ErrDiv),   // path expression errors through
		"=sheet(\"missing\")": string(engine.ErrRef),   // loader cannot resolve
		"=sheet(\"noout\")":   string(engine.ErrRef),   // no OUTPUT cell
		"=sheet(\"twoout\")":  string(engine.ErrRef),   // ambiguous OUTPUT
		"=sheet(\"needs\")":   string(engine.ErrRef),   // INPUT(1) with no args
		"=sheet(\"badidx\")":  string(engine.ErrValue), // INPUT with a text index
	}
	for expr, want := range cases {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, cellAt(t, embedGrid(t, expr+"\n", sheets), 0, 0))
		})
	}
}

func TestEmbed_InputArityAndOutOfRange(t *testing.T) {
	t.Parallel()

	// INPUT with the wrong arity is #VALUE!; an out-of-range index is #REF!.
	sheets := map[string]string{
		"arity": "=output(input())\n",  // INPUT needs exactly one argument
		"range": "=output(input(5))\n", // only one argument is passed
	}
	assert.Equal(t, "#VALUE!", cellAt(t, embedGrid(t, "=sheet(\"arity\", 1)\n", sheets), 0, 0))
	assert.Equal(t, "#REF!", cellAt(t, embedGrid(t, "=sheet(\"range\", 1)\n", sheets), 0, 0))
}

func TestEmbed_CycleIsCirc(t *testing.T) {
	t.Parallel()

	// root embeds "child", which embeds "root" back — a cross-sheet cycle.
	g := embedGrid(t, "=sheet(\"child\")\n", map[string]string{
		"root":  "=sheet(\"child\")\n",
		"child": "=output(sheet(\"root\"))\n",
	})
	assert.Equal(t, "#CIRC!", cellAt(t, g, 0, 0))
}

// TestEmbed_ACycleIsRefusedWhereItCloses proves that a cycle is seen the first
// time a sheet comes back, whether or not the root sheet is part of it.
func TestEmbed_ACycleIsRefusedWhereItCloses(t *testing.T) {
	t.Parallel()

	sheets := map[string]string{
		"root": "=sheet(\"a\")\n", "a": "=output(sheet(\"b\"))\n", "b": "=output(sheet(\"a\"))\n",
		"self": "=output(sheet(\"self\"))\n",
	}
	for base, want := range map[string][]engine.Path{"root": {"a", "b", "a"}, "self": {"self"}} {
		var loaded []engine.Path
		load := memLoader(sheets)
		g := parse(t, sheets[base]).ComputeWith(engine.ComputeOptions{
			Base: engine.Path(base),
			Loader: func(from, path engine.Path) (engine.Sheet, engine.Path, error) {
				loaded = append(loaded, path)
				return load(from, path)
			},
		})
		assert.Equal(t, "#CIRC!", cellAt(t, g, 0, 0), base)
		assert.Equal(t, want, loaded, base)
	}
}

func TestEmbed_CheckAcceptsBuiltins(t *testing.T) {
	t.Parallel()

	// SHEET, INPUT, and OUTPUT are known functions — Check must not flag them.
	s, err := engine.Parse([]byte("=sheet(\"x\", input(1))\t=output(A1)\n"))
	require.NoError(t, err)
	assert.Empty(t, engine.Check(s))
}

func TestEmbeddedGrid_ReturnsSubSheet(t *testing.T) {
	t.Parallel()

	// The embed cell's sub-sheet computes with the passed argument; its whole
	// grid is returned for nested rendering.
	s, err := engine.Parse([]byte("=sheet(\"child\", 5)\n"))
	require.NoError(t, err)
	path, grid, ok := s.EmbeddedGrid(addr(0, 0), engine.ComputeOptions{
		Loader: memLoader(map[string]string{"child": "=input(1)\t=output(A1 * 2)\n"}),
		Base:   "root",
	})
	require.True(t, ok)
	assert.Equal(t, engine.Path("child"), path)
	assert.Equal(t, "5", grid[0][0])  // A1 = INPUT(1)
	assert.Equal(t, "10", grid[0][1]) // B1 = OUTPUT(A1*2)
}

func TestEmbeddedGrid_NotAnEmbed(t *testing.T) {
	t.Parallel()

	s, err := engine.Parse([]byte("hi\t=A1\n"))
	require.NoError(t, err)

	_, _, litOK := s.EmbeddedGrid(addr(0, 0), engine.ComputeOptions{})
	assert.False(t, litOK) // a literal
	_, _, refOK := s.EmbeddedGrid(addr(0, 1), engine.ComputeOptions{})
	assert.False(t, refOK) // a formula, but not a SHEET call
	call, err := engine.Parse([]byte("=upper(\"child\")\n"))
	require.NoError(t, err)
	_, _, callOK := call.EmbeddedGrid(
		addr(0, 0),
		engine.ComputeOptions{Loader: memLoader(map[string]string{"child": "1\n"})},
	)
	assert.False(t, callOK) // a call, but not of SHEET
	_, _, offOK := s.EmbeddedGrid(addr(9, 9), engine.ComputeOptions{})
	assert.False(t, offOK) // off the grid
}

func TestEmbeddedGrid_UnresolvedIsNotOK(t *testing.T) {
	t.Parallel()

	s, err := engine.Parse([]byte("=sheet(\"missing\")\n"))
	require.NoError(t, err)
	_, _, ok := s.EmbeddedGrid(addr(0, 0), engine.ComputeOptions{
		Loader: memLoader(map[string]string{}),
		Base:   "root",
	})
	assert.False(t, ok)
}

func TestComputeWith_ThreadsTick(t *testing.T) {
	t.Parallel()
	// The ComputeWith path (used by refreshing frontends) carries the pass
	// ordinal, so tick()/frame() advance with it.
	s, err := engine.Parse([]byte("=tick()\t=frame()\n"))
	require.NoError(t, err)
	g := s.ComputeWith(engine.ComputeOptions{At: time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC), Tick: 7})
	assert.Equal(t, "7", g[0][0])
	assert.Equal(t, "7", g[0][1])
}

// TestPassComputerKeepsASheetPassAndABareExpressionFromDiverging pins the
// single-environment rule. ComputeWith and Expr.Eval route through the same
// constructor precisely so a value computed in a grid and the same expression
// evaluated on its own cannot disagree — two evaluators would drift, and the
// drift would show up as a cell that changes meaning depending on who asked.
func TestPassComputerKeepsASheetPassAndABareExpressionFromDiverging(t *testing.T) {
	t.Parallel()
	const expression = "round(2/3, 4) & \"|\" & (1+2)*3"
	sheet, err := engine.Parse([]byte("=" + expression + "\n"))
	require.NoError(t, err)
	expr, err := engine.CompileExpr([]byte(expression))
	require.NoError(t, err)

	inGrid := sheet.Compute()[0][0]
	alone := expr.Eval(engine.Grid{{""}}, engine.ComputeOptions{})

	assert.Equal(t, inGrid, alone.String(), "the same text means the same thing either way")
}

// TestNewEmbedComputerKeepsAChildSheetUnderTheParentCeiling pins inheritance of
// the resource limits. A sub-sheet that allocated against its own fresh ceiling
// would make the parent's limit advisory — embed deeply enough and the ceiling
// stops existing, which is exactly the shape of an untrusted-input exhaustion.
func TestNewEmbedComputerKeepsAChildSheetUnderTheParentCeiling(t *testing.T) {
	t.Parallel()
	sheet, err := engine.Parse([]byte("=sheet(\"child\")\n"))
	require.NoError(t, err)

	tight := engine.Limits{GridDim: 8, ResultCells: 4, ResultBytes: 64}
	computed := sheet.ComputeWith(engine.ComputeOptions{
		Limits: tight,
		Loader: memLoader(map[string]string{"child": "=sequence(1000,1000)\n"}),
		Base:   "root",
	})

	assert.NotEqual(t, "", computed[0][0], "the child computes")
	assert.Contains(t, []string{"#NUM!", "#VALUE!", "#REF!", "#IMPORT!"}, computed[0][0],
		"and is refused by the parent's ceiling rather than allocating against its own")
}

// TestEmbed_ANestedSheetReadsTheSameTick holds the pass state a child sheet
// inherits, by each of the three ways to reach one.
func TestEmbed_ANestedSheetReadsTheSameTick(t *testing.T) {
	t.Parallel()

	opts := engine.ComputeOptions{
		Loader: memLoader(map[string]string{"child": "=output(tick())\n"}), Base: "root", Tick: 7,
	}
	sheet := parse(t, "=tick()\t=sheet(\"child\")\t=\"child\"!A1\n")
	assert.Equal(t, engine.Grid{{"7", "7", "7"}}, sheet.ComputeWith(opts))
	_, grid, ok := sheet.EmbeddedGrid(engine.Address{Col: 1}, opts)
	require.True(t, ok)
	assert.Equal(t, engine.Grid{{"7"}}, grid)
}
