package engine_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tsvsheet/go-tsvsheet/internal/constants"
	"github.com/tsvsheet/go-tsvsheet/internal/engine"
)

// structuralEdits pairs each structural op of the edit language with the
// Document method that does the same.
var structuralEdits = map[string]func(engine.Document) engine.Document{
	"insertRow\t1":    func(d engine.Document) engine.Document { return d.InsertRow(engine.Address{Row: 0}) },
	"insertRow\t2":    func(d engine.Document) engine.Document { return d.InsertRow(engine.Address{Row: 1}) },
	"deleteRow\t1":    func(d engine.Document) engine.Document { return d.DeleteRow(engine.Address{Row: 0}) },
	"deleteRow\t2":    func(d engine.Document) engine.Document { return d.DeleteRow(engine.Address{Row: 1}) },
	"deleteRow\t9":    func(d engine.Document) engine.Document { return d.DeleteRow(engine.Address{Row: 8}) },
	"duplicateRow\t1": func(d engine.Document) engine.Document { return d.DuplicateRow(engine.Address{Row: 0}) },
	"duplicateRow\t2": func(d engine.Document) engine.Document { return d.DuplicateRow(engine.Address{Row: 1}) },
	"duplicateRow\t9": func(d engine.Document) engine.Document { return d.DuplicateRow(engine.Address{Row: 8}) },
	"insertCol\tA":    func(d engine.Document) engine.Document { return d.InsertCol(engine.Address{Col: 0}) },
	"insertCol\tB":    func(d engine.Document) engine.Document { return d.InsertCol(engine.Address{Col: 1}) },
	"deleteCol\tA":    func(d engine.Document) engine.Document { return d.DeleteCol(engine.Address{Col: 0}) },
	"deleteCol\tB":    func(d engine.Document) engine.Document { return d.DeleteCol(engine.Address{Col: 1}) },
	"deleteCol\tZ":    func(d engine.Document) engine.Document { return d.DeleteCol(engine.Address{Col: 25}) },
	"duplicateCol\tA": func(d engine.Document) engine.Document { return d.DuplicateCol(engine.Address{Col: 0}) },
	"duplicateCol\tB": func(d engine.Document) engine.Document { return d.DuplicateCol(engine.Address{Col: 1}) },
	"duplicateCol\tZ": func(d engine.Document) engine.Document { return d.DuplicateCol(engine.Address{Col: 25}) },
	"fill\tB1\tA1": func(d engine.Document) engine.Document {
		return d.Fill(engine.Address{Col: 1}, engine.Span{})
	},
}

func TestStructuralEdit_KeepsTheViewOnTheLinesItNamed(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, doc, edit, want string }{
		{
			"a duplicated row pushes the lines below it",
			"#.hide\trows(range(2:2))\na\nb\n",
			"duplicateRow\t1",
			"#.hide\trows(range(3:3))\na\na\nb\n",
		},
		{
			"a duplicate of a hidden row is not hidden",
			"#.hide\trows(range(1:1))\na\nb\n",
			"duplicateRow\t1",
			"#.hide\trows(range(1:1))\na\na\nb\n",
		},
		{
			"a duplicated row inside a range widens it",
			"#.hide\trows(range(1:2))\na\nb\n",
			"duplicateRow\t1",
			"#.hide\trows(range(1:3))\na\na\nb\n",
		},
		{
			"a duplicated column pushes the ones after it",
			"#.hide\tcols(range(B:B))\na\tb\n",
			"duplicateCol\tA",
			"#.hide\tcols(range(C:C))\na\ta\tb\n",
		},
		{
			"a duplicate of a hidden column is not hidden",
			"#.hide\tcols(range(A:A))\na\tb\n",
			"duplicateCol\tA",
			"#.hide\tcols(range(A:A))\na\ta\tb\n",
		},
		{"the last named row takes its line along", "#.hide\trows(range(2:2))\na\nb\n", "deleteRow\t2", "a\n"},
		{"the last named column takes its line along", "#.hide\tcols(range(B:B))\na\tb\n", "deleteCol\tB", "a\n"},
		{
			"only the emptied value goes",
			"#.hide\trows(range(2:2))\tfreeze\trows(count(1))\na\nb\n",
			"deleteRow\t2",
			"#.freeze\trows(count(1))\na\n",
		},
		{
			"prose and other values stay",
			"#. note\n#.hide\tcols(range(A:A))\na\nb\n",
			"deleteRow\t2",
			"#. note\n#.hide\tcols(range(A:A))\na\n",
		},
		{
			"a column past the grid is not deleted",
			"#.hide\tcols(range(A:Z))\na\tb\n",
			"deleteCol\tZ",
			"#.hide\tcols(range(A:Z))\na\tb\n",
		},
		{
			"a column past the grid is not duplicated",
			"#.hide\tcols(range(A:Z))\na\tb\n",
			"duplicateCol\tZ",
			"#.hide\tcols(range(A:Z))\na\tb\n",
		},
		{
			"the widest row sets the last column",
			"#.freeze\tcols(count(-1))\na\na\tb\tc\n",
			"deleteCol\tB",
			"#.freeze\tcols(count(-1))\na\na\tc\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, c.want, applied(t, c.doc, c.edit+"\n"))
			assert.Equal(t, c.want, string(structuralEdits[c.edit](parseDoc(t, c.doc)).Text()))
		})
	}
}

// TestStructuralEdit_OneColumnPastTheWidestChangesNothing covers the first
// column that is not there, whose directives must stay where they are too.
func TestStructuralEdit_OneColumnPastTheWidestChangesNothing(t *testing.T) {
	t.Parallel()

	const src = "#.hide\tcols(range(D:E))\na\tb\nc\n"
	doc, past := parseDoc(t, src), engine.Address{Col: 2}
	assert.Equal(t, src, string(doc.DeleteCol(past).Text()))
	assert.Equal(t, src, string(doc.DuplicateCol(past).Text()))
	assert.Equal(t, src, string(doc.DuplicateRow(engine.Address{Row: 2}).Text()))
}

func TestStructuralEdit_NegativePositionsChangeNothing(t *testing.T) {
	t.Parallel()

	const src = "#.hide\tcols(range(A:B))\n#.hide\trows(range(1:2))\n=A2\tb\nc\n"
	doc, before := parseDoc(t, src), engine.Address{Row: -1, Col: -1}
	edits := []func(engine.Address) engine.Document{
		doc.InsertRow, doc.DeleteRow, doc.DuplicateRow, doc.InsertCol, doc.DeleteCol, doc.DuplicateCol,
	}
	for _, edit := range edits {
		assert.Equal(t, src, string(edit(before).Text()))
	}
	assert.Equal(t, src, string(doc.Fill(before, engine.Span{}).Text()))
}

func TestStructuralEdit_RefusesARowThatWouldReadAsAComment(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, doc, edit string }{
		{"a directive marker moves into column A", "a\t#.hide\n", "deleteCol\tA"},
		{"a hash-space marker moves into column A", "x\ny\t# z\n", "deleteCol\tA"},
		{"a shebang marker moves onto the first line", "a\t#!x\n", "deleteCol\tA"},
		{"the row of a shebang marker moves onto the first line", "a\n#!x\n", "deleteRow\t1"},
		{"the line above it goes with its last value", "#.hide\trows(range(2:2))\n#!x\nb\n", "deleteRow\t2"},
		{"a marker is copied into column A", "a\t#.x\n", "fill\tB1\tA1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			doc := parseDoc(t, c.doc)
			_, err := engine.Apply(doc, parseEdits(t, c.edit+"\n"), engine.DefaultLimits())
			require.ErrorIs(t, err, constants.ErrEditsApply)
			require.ErrorIs(t, err, constants.ErrCommentCell)
			assert.Equal(t, c.doc, string(structuralEdits[c.edit](doc).Text()), "the method leaves the document alone")
		})
	}
}

func TestStructuralEdit_AcceptsAShebangMarkerBelowTheFirstLine(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a\n\n#!x\n", applied(t, "a\n#!x\n", "insertRow\t2\n"))
	assert.Equal(t, "# c\n#!x\n", applied(t, "# c\na\n#!x\n", "deleteRow\t1\n"))
}

func TestEdits_RefuseARowLongerThanALine(t *testing.T) {
	t.Parallel()

	const longest = 1<<20 - 1 // a reader takes a mebibyte, the newline included
	doc := parseDoc(t, "\n")
	fits, err := doc.SetCell(engine.Address{}, strings.Repeat("x", longest), engine.DefaultLimits())
	require.NoError(t, err)
	_, err = engine.ParseDocument(fits.Text())
	require.NoError(t, err)

	_, err = doc.SetCell(engine.Address{}, strings.Repeat("x", longest+1), engine.DefaultLimits())
	require.ErrorIs(t, err, constants.ErrInvalidValue)
	_, err = fits.Paste(engine.Address{Col: 1}, engine.Address{}, engine.Grid{{""}}, engine.DefaultLimits())
	require.ErrorIs(t, err, constants.ErrInvalidValue)
	assert.Equal(t, fits.Text(), fits.InsertCol(engine.Address{}).Text())
}

func TestEdits_RefuseATextThatWouldReadAsMoreCells(t *testing.T) {
	t.Parallel()

	doc := parseDoc(t, "a\tb\n")
	for _, text := range []string{"x\ty", "x\ny", "x\ry", "\r", "=A1\r"} {
		_, err := doc.SetCell(engine.Address{Col: 1}, text, engine.DefaultLimits())
		require.ErrorIs(t, err, constants.ErrInvalidValue, "%q", text)
		_, err = doc.Paste(engine.Address{Col: 1}, engine.Address{}, engine.Grid{{text}}, engine.DefaultLimits())
		require.ErrorIs(t, err, constants.ErrInvalidValue, "%q", text)
	}
	_, err := engine.Apply(doc, parseEdits(t, "setCell\tB1\tx\ry\n"), engine.DefaultLimits())
	require.ErrorIs(t, err, constants.ErrInvalidValue)
}

func TestStructuralEdit_ReservesTheParenthesesANameNeeds(t *testing.T) {
	t.Parallel()

	const src = "a\t=A1 | sha256()\t=LOG10(A1)\t=A1 | len()\t=A1 & pi()\n"
	moved := applied(t, src, "insertRow\t1\n")
	assert.Equal(t, "\t\t\t\t\na\t=A2 | sha256()\t=LOG10(A2)\t=A2 | len\t=A2 & pi\n", moved)
	assert.Equal(t, moved, string(parseDoc(t, moved).Text()))
}

// TestEdits_ABlankLineIsARowWithOneCell holds the sheet an edit makes equal to
// the sheet its text reads as, so a reference to a blank row gives the same
// answer before and after a save.
func TestEdits_ABlankLineIsARowWithOneCell(t *testing.T) {
	t.Parallel()

	for _, edits := range []string{
		"setCell\tB4\t=A3+1\n", "paste\tB4\tB4\tPUEzKzE=\n", "setCell\tB4\t=A3+1\nfill\tB4\tB6\n",
		"deleteCol\tA\nsetCell\tB2\t=A1+1\n", "deleteRow\t1\ninsertRow\t1\nsetCell\tB1\t=A1+1\n",
		"deleteRow\t1\ninsertRow\t1\n",
	} {
		doc, err := engine.Apply(parseDoc(t, "a\n"), parseEdits(t, edits), engine.DefaultLimits())
		require.NoError(t, err)
		again := parseDoc(t, string(doc.Text()))
		assert.Equal(t, again.Sheet().Source(), doc.Sheet().Source(), edits)
		assert.Equal(t, again.Sheet().Compute(), doc.Sheet().Compute(), edits)
		assert.NotContains(t, strings.Join(doc.Sheet().Compute()[doc.Extent().Rows-1], ""), "#", edits)
	}
}
