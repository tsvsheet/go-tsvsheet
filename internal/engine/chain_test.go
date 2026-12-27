package engine_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

// chainOf is a sheet of n rows in which each cell reads the row below: link is a
// format with one place for that row's number. The last row is the number 1.
func chainOf(n int, link string) string {
	var b strings.Builder
	for row := 2; row <= n; row++ {
		_, _ = fmt.Fprintf(&b, link+"\n", row)
	}
	return b.String() + "1\n"
}

// TestChain_LongChainsCompute states that the length of a chain is no limit: the
// first cell of a sheet reads through every row, whatever form the reference has.
// Without the runs, each of these ends in #LIMIT!.
func TestChain_LongChainsCompute(t *testing.T) {
	t.Parallel()

	const rows = 30_000
	for link, want := range map[string]string{
		"=A%d+1":                             strconv.Itoa(rows),
		"=sum(A%d,1)":                        strconv.Itoa(rows),
		"=if(TRUE,iferror(A%d+1,0),0)":       strconv.Itoa(rows),
		"=A%[1]d+0*sum(A%[1]d:A%[1]d)":       "1",
		"=A%d+iferror(sum(A1:ZZZ9999999),1)": strconv.Itoa(rows),
		"=max(A%[1]d:A%[1]d)+1":              strconv.Itoa(rows),
	} {
		t.Run(link, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, compute(t, chainOf(rows, link))[0][0])
		})
	}
}

// TestChain_EveryCellOfAChainIsComputed states that the runs leave no wrong cell
// behind: each row holds its own distance from the end.
func TestChain_EveryCellOfAChainIsComputed(t *testing.T) {
	t.Parallel()

	const rows = 12_345
	grid := compute(t, chainOf(rows, "=A%d+1"))
	for row := range grid {
		require.Equal(t, strconv.Itoa(rows-row), grid[row][0], "row %d", row+1)
	}
}

// TestChain_ThroughNames states that a name is a link like a reference.
func TestChain_ThroughNames(t *testing.T) {
	t.Parallel()

	const rows = 9_000
	var b strings.Builder
	for row := 1; row < rows; row++ {
		_, _ = fmt.Fprintf(&b, "=@%s+1 |@ named(%s)\n", nameOf(row+1), nameOf(row))
	}
	_, _ = fmt.Fprintf(&b, "=1 |@ named(%s)\n", nameOf(rows))
	assert.Equal(t, strconv.Itoa(rows), compute(t, b.String())[0][0])
}

// nameOf spells a number with letters, because a name holds no leading digits.
func nameOf(n int) string {
	return "n" + strings.Map(func(digit rune) rune { return digit - '0' + 'a' }, strconv.Itoa(n))
}

// TestChain_LongCycleIsCirc states that a chain that closes on itself is #CIRC!
// in every cell, at any length.
func TestChain_LongCycleIsCirc(t *testing.T) {
	t.Parallel()

	const rows = 20_000
	grid := compute(t, strings.TrimSuffix(chainOf(rows, "=A%d+1"), "1\n")+"=A1\n")
	for row := range grid {
		require.Equal(t, "#CIRC!", grid[row][0], "row %d", row+1)
	}
}

// TestChain_WideCellsVisitEachFormulaOnce states the cost of a chain whose cells
// also read a wide range: the walk visits a formula once, so a triangle of
// running totals stays quick.
func TestChain_WideCellsVisitEachFormulaOnce(t *testing.T) {
	t.Parallel()

	const rows = 3_000
	grid := compute(t, chainOf(rows, "=A%[1]d+0*(0+(0+(0+sum(A%[1]d:A3000))))"))
	assert.Equal(t, "1", grid[0][0])
}

// TestChain_EmbeddedSheet states that a nested sheet's chain computes too.
func TestChain_EmbeddedSheet(t *testing.T) {
	t.Parallel()

	const rows = 20_000
	child := strings.Replace(chainOf(rows, "=A%d+1"), "=A2+1", "=output(A2+1)", 1)
	grid := embedGrid(t, "=sheet(\"child.tsvt\")\n", map[string]string{"child.tsvt": child})
	assert.Equal(t, strconv.Itoa(rows), grid[0][0])
}

// TestChain_WindowReadsAChainWithinItsBudget states both answers of a window
// whose cell reads through the whole document: the value when the budget covers
// the chain, and #LIMIT! when it does not.
func TestChain_WindowReadsAChainWithinItsBudget(t *testing.T) {
	t.Parallel()

	const rows = 20_000
	limits := windowedLimits()
	_, windowed := open(t, chainOf(rows, "=A%d+1"), limits)
	require.NotNil(t, windowed)

	grid, err := windowed.ComputeRows(0, 1, engine.ComputeOptions{Limits: limits})
	require.NoError(t, err)
	assert.Equal(t, strconv.Itoa(rows), grid[0][0])

	limits.TouchedCells = rows / 2
	grid, err = windowed.ComputeRows(0, 1, engine.ComputeOptions{Limits: limits})
	require.NoError(t, err)
	assert.Equal(t, "#LIMIT!", grid[0][0])
}

// TestEval_NestingIsLimited states the refusal: a formula that nests deeper than
// the engine evaluates is #LIMIT!, and one that nests less has its value.
func TestEval_NestingIsLimited(t *testing.T) {
	t.Parallel()

	signs := func(count int) string { return "=" + strings.Repeat("-", count) + "1\n" }
	assert.Equal(t, "-1", compute(t, signs(1<<14-1))[0][0])
	assert.Equal(t, "#LIMIT!", compute(t, signs(1<<14))[0][0])
}

// TestChain_ThroughTheLaterCellsOfARange states that every cell of a range is a
// link: the next formula of these chains is not the first cell that a range names.
func TestChain_ThroughTheLaterCellsOfARange(t *testing.T) {
	t.Parallel()

	const links = 15_000
	var across, down strings.Builder
	for link := 1; link < links; link++ {
		_, _ = fmt.Fprintf(&across, "0\t=sum(A%[1]d:B%[1]d)+1\n", link+1)
		_, _ = fmt.Fprintf(&down, "=sum(A%d:A%d)+1\n0\n", 2*link, 2*link+1)
	}
	assert.Equal(t, strconv.Itoa(links), compute(t, across.String()+"0\t1\n")[0][1])
	assert.Equal(t, strconv.Itoa(links), compute(t, down.String()+"1\n")[0][0])
}

// TestChain_MeetsRunsThatTheWalkAlreadyKnows states that a run counts on when the
// walk comes to a cell that it met before. The untaken branch leads the walk to
// every 400th cell first, so no piece of the long chain is a full run by itself.
func TestChain_MeetsRunsThatTheWalkAlreadyKnows(t *testing.T) {
	t.Parallel()

	const rows, lead = 30_000, 5_000
	var pieces, b strings.Builder
	for row := 400; row < rows; row += 400 {
		_, _ = fmt.Fprintf(&pieces, "A%d,", row)
	}
	for row := 1; row <= rows; row++ {
		link := fmt.Sprintf("=B%d", row+1)
		if row == lead {
			link = fmt.Sprintf("=if(FALSE,sum(%s1),A%d)", pieces.String(), rows)
		}
		if row > lead {
			link = ""
		}
		_, _ = fmt.Fprintf(&b, "=A%d+1\t%s\n", row-1, link)
	}
	src := strings.Replace(b.String(), "=A0+1", "1", 1)
	assert.Equal(t, strconv.Itoa(rows), compute(t, src)[0][1])
}

// countingSource counts the bytes that a windowed sheet reads.
type countingSource struct {
	src  *strings.Reader
	read *int
}

// ReadAt implements io.ReaderAt.
func (s countingSource) ReadAt(p []byte, off int64) (int, error) {
	n, err := s.src.ReadAt(p, off)
	*s.read += n
	return n, err
}

// TestChain_WindowStopsReadingAtItsBudget states that the walk of a chain costs
// no more than the budget allows: a window over a long chain does not read the
// rest of the document.
func TestChain_WindowStopsReadingAtItsBudget(t *testing.T) {
	t.Parallel()

	doc := chainOf(100_000, "=A%d+1")
	limits := windowedLimits()
	limits.TouchedCells = 5_000
	read := 0
	source := engine.ByteSource{ReadAt: countingSource{src: strings.NewReader(doc), read: &read}, Size: int64(len(doc))}
	_, windowed, err := engine.OpenSheet(source, limits)
	require.NoError(t, err)

	read = 0
	grid, err := windowed.ComputeRows(0, 1, engine.ComputeOptions{Limits: limits})
	require.NoError(t, err)
	assert.Equal(t, "#LIMIT!", grid[0][0])
	assert.Less(t, read, len(doc)/2)
}

// TestEval_NestingCountsAcrossSheets states that a nested sheet continues the
// count of the sheet that embeds it: two formulas that are each within the limit
// are refused together.
func TestEval_NestingCountsAcrossSheets(t *testing.T) {
	t.Parallel()

	signs := strings.Repeat("-", 10_000)
	grid := embedGrid(t, "="+signs+"sheet(\"child.tsvt\")\t=sheet(\"child.tsvt\")\n", map[string]string{
		"child.tsvt": "=output(" + signs + "1)\n",
	})
	assert.Equal(t, []string{"#LIMIT!", "1"}, grid[0])
}
