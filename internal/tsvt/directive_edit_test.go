package tsvt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mustParse parses a directive value a test states as source.
func mustParse(t *testing.T, text ValueText) DirectiveValue {
	t.Helper()
	v, err := ParseDirectiveValue(text)
	require.NoError(t, err)
	return v
}

// TestRenderRoundTrips proves a canonically written value comes back out
// byte-identical, so a sheet the engine has not edited keeps its own spelling.
// Grouping is part of that: `range(20:31, 40:40)` is one call of two spans and
// must not come back as two calls.
func TestRenderRoundTrips(t *testing.T) {
	t.Parallel()

	for _, text := range []ValueText{
		"rows(range(20:31))",
		"rows(range(20:31, 40:40))",
		"rows(count(3))",
		"rows(count(-1))",
		"rows(range(20:-1))",
		"rows(count(2), count(-1))",
		"rows(range(1:3), count(2))",
		"cols(range(B:M))",
		"cols(range(A:A, Z:AA))",
		"cols(count(-1))",
		"cols(range(B:-1))",
	} {
		t.Run(string(text), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, text, mustParse(t, text).Render())
		})
	}
}

// TestRenderNormalisesSpacingOnly proves the one thing a rewrite may change
// about spelling: incidental padding. Everything structural — order, grouping,
// which form each item takes — survives untouched.
func TestRenderNormalisesSpacingOnly(t *testing.T) {
	t.Parallel()

	got := mustParse(t, "rows( range( 20 : 31 ) , count( 3 ) )").Render()
	assert.Equal(t, ValueText("rows(range(20:31), count(3))"), got)
}

// TestInsertShiftsAbsoluteOnly is the heart of the anchoring-class rule: an
// insertion moves the spans that name fixed places and leaves alone everything
// anchored to an edge. It is why count(3) is not a spelling of range(1:3), and
// why a lint pass may not swap one for the other.
func TestInsertShiftsAbsoluteOnly(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name string
		from ValueText
		want ValueText
		at   Offset
		size Offset
	}{
		{name: "span below the insertion moves", from: "rows(range(5:9))", at: 1, size: 20, want: "rows(range(6:10))"},
		{name: "span above it stands still", from: "rows(range(5:9))", at: 20, size: 30, want: "rows(range(5:9))"},
		{name: "an insertion inside a span widens it", from: "rows(range(3:7))", at: 5, size: 20, want: "rows(range(3:8))"},
		{name: "an insertion at the start pushes it down", from: "rows(range(3:7))", at: 3, size: 20, want: "rows(range(4:8))"},
		{name: "an insertion inside a count widens the block", from: "rows(count(3))", at: 2, size: 20, want: "rows(count(4))"},
		{name: "an insertion at the counted edge widens it too", from: "rows(count(3))", at: 1, size: 20, want: "rows(count(4))"},
		{name: "an insertion below the block leaves the count alone", from: "rows(count(3))", at: 4, size: 20, want: "rows(count(3))"},
		{name: "an insertion inside a from-the-end count widens it", from: "rows(count(-2))", at: 19, size: 20, want: "rows(count(-3))"},
		{name: "an insertion above a from-the-end count leaves it", from: "rows(count(-2))", at: 3, size: 20, want: "rows(count(-2))"},
		{name: "a from-the-end endpoint never moves", from: "rows(range(5:-1))", at: 1, size: 20, want: "rows(range(6:-1))"},
		{name: "one list, both behaviours", from: "rows(count(3), range(5:9))", at: 1, size: 20, want: "rows(count(4), range(6:10))"},
		{name: "columns shift on their own axis", from: "cols(range(B:D))", at: 1, size: 8, want: "cols(range(C:E))"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := mustParse(t, c.from)
			got := v.Insert(Insertion{Axis: v.Axis, At: c.at, Size: c.size})
			assert.Equal(t, c.want, got.Render())
		})
	}
}

// TestInsertIgnoresTheOtherAxis proves a row insert leaves a column directive
// alone and the reverse, since the axes are independent.
func TestInsertIgnoresTheOtherAxis(t *testing.T) {
	t.Parallel()

	cols := mustParse(t, "cols(range(B:D))")
	assert.Equal(t, ValueText("cols(range(B:D))"),
		cols.Insert(Insertion{Axis: AxisRow, At: 1, Size: 10}).Render())

	rows := mustParse(t, "rows(range(2:4))")
	assert.Equal(t, ValueText("rows(range(2:4))"),
		rows.Delete(Deletion{Axis: AxisCol, At: 1, Size: 10}).Render())
}

// TestDeleteShiftsAndDrops covers removal, where the two endpoints move by
// different rules: a span starting at the removed position starts at whatever
// moved up into it, a span ending there ends one earlier, and a span that named
// only the removed position is dropped rather than left backwards.
func TestDeleteShiftsAndDrops(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name string
		from ValueText
		want ValueText
		at   Offset
		size Offset
	}{
		{name: "span below the deletion moves up", from: "rows(range(5:9))", at: 1, size: 20, want: "rows(range(4:8))"},
		{name: "span above it stands still", from: "rows(range(5:9))", at: 20, size: 30, want: "rows(range(5:9))"},
		{name: "a deletion inside a span narrows it", from: "rows(range(3:7))", at: 5, size: 20, want: "rows(range(3:6))"},
		{name: "deleting the last row of a span narrows it", from: "rows(range(3:7))", at: 7, size: 20, want: "rows(range(3:6))"},
		{name: "deleting the first row of a span narrows it", from: "rows(range(3:7))", at: 3, size: 20, want: "rows(range(3:6))"},
		{name: "a deletion inside a count narrows the block", from: "rows(count(3))", at: 2, size: 20, want: "rows(count(2))"},
		{name: "a deletion below the block leaves the count alone", from: "rows(count(3))", at: 9, size: 20, want: "rows(count(3))"},
		{name: "a deletion inside a from-the-end count narrows it", from: "rows(count(-3))", at: 19, size: 20, want: "rows(count(-2))"},
		{name: "columns delete on their own axis", from: "cols(range(C:E))", at: 1, size: 8, want: "cols(range(B:D))"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := mustParse(t, c.from)
			got := v.Delete(Deletion{Axis: v.Axis, At: c.at, Size: c.size})
			assert.Equal(t, c.want, got.Render())
		})
	}
}

// TestDeleteDropsAnEmptiedSpan covers the case that cannot be written down: a
// one-row span whose row is removed. The span goes, its neighbours stay, and an
// item left with no spans goes with it.
func TestDeleteDropsAnEmptiedSpan(t *testing.T) {
	t.Parallel()

	both := mustParse(t, "rows(range(5:5, 8:9))").Delete(Deletion{Axis: AxisRow, At: 5, Size: 20})
	assert.Equal(t, ValueText("rows(range(7:8))"), both.Render(),
		"the emptied span goes; the one beside it moves up")

	only := mustParse(t, "rows(range(5:5), count(2))").Delete(Deletion{Axis: AxisRow, At: 5, Size: 20})
	assert.Equal(t, ValueText("rows(count(2))"), only.Render(),
		"an item left with no spans goes too, and the count is untouched")
}

// TestDeleteDropsAnEmptiedCount covers the count equivalent of an emptied
// span: deleting the only row a count named leaves nothing to declare, so the
// item goes rather than becoming count(0), which the language refuses.
func TestDeleteDropsAnEmptiedCount(t *testing.T) {
	t.Parallel()

	only := mustParse(t, "rows(count(1))").Delete(Deletion{Axis: AxisRow, At: 1, Size: 20})
	assert.Empty(t, only.Items, "a header of one row whose row is deleted declares nothing")

	tail := mustParse(t, "rows(count(-1))").Delete(Deletion{Axis: AxisRow, At: 20, Size: 20})
	assert.Empty(t, tail.Items, "and the same at the far edge")
}

// selectedOf lists the positions that one item names in an axis of a size.
func selectedOf(v DirectiveValue, size Offset) []Offset {
	var selected []Offset
	for _, item := range v.Items {
		first, last := Offset(1), item.Count
		if item.Count < 0 {
			first, last = size+item.Count+1, size
		}
		if item.Kind == ItemRange {
			first, last = item.Spans[0].First, item.Spans[0].Last
		}
		for at := first; at <= last; at++ {
			selected = append(selected, at)
		}
	}
	return selected
}

// TestEdits_KeepExactlyTheLinesASelectionNamed makes every edit of an axis of
// five lines, and follows each line that a range or a count named to its new
// position.
func TestEdits_KeepExactlyTheLinesASelectionNamed(t *testing.T) {
	t.Parallel()

	const size = 5
	var values []DirectiveValue
	for first := Offset(1); first <= size; first++ {
		for last := first; last <= size; last++ {
			spans := []Span{{First: first, Last: last}}
			values = append(values, DirectiveValue{Items: []Item{{Kind: ItemRange, Spans: spans}}})
		}
		values = append(values, DirectiveValue{Items: []Item{{Kind: ItemCount, Count: first}}},
			DirectiveValue{Items: []Item{{Kind: ItemCount, Count: -first}}})
	}
	for _, v := range values {
		for at := Offset(1); at <= size; at++ {
			var kept, moved []Offset
			for _, line := range selectedOf(v, size) {
				if line != at {
					kept = append(kept, deleteFirst(line, at))
				}
				moved = append(moved, shiftFor(line, at, 1))
			}
			deleted := v.Delete(Deletion{At: at, Size: size})
			assert.Equal(t, kept, selectedOf(deleted, size-1), "%s without %d", v.Render(), at)
			inserted := v.Insert(Insertion{At: at, Size: size})
			assert.Subset(t, selectedOf(inserted, size+1), moved, "%s with a line at %d", v.Render(), at)
			assert.LessOrEqual(t, len(selectedOf(inserted, size+1)), len(moved)+1)
		}
	}
}

// TestEditsPreserveGroupingAndOrder proves the rule a rewrite must not break:
// endpoints move, and nothing else does. Overlapping spans are not merged and
// items are not reordered, because canonical means one spelling per value, not
// a normalised set.
func TestEditsPreserveGroupingAndOrder(t *testing.T) {
	t.Parallel()

	v := mustParse(t, "rows(range(2:3, 3:5), count(1))")
	got := v.Insert(Insertion{Axis: AxisRow, At: 1, Size: 20})
	assert.Equal(t, ValueText("rows(range(3:4, 4:6), count(2))"), got.Render())
}

// TestAxisNames_SpellEachAxisBackOut pins the claim that a rewritten line reads
// exactly as an author would have written it: the axis comes back as its own
// keyword, not a code or an abbreviation.
func TestAxisNames_SpellEachAxisBackOut(t *testing.T) {
	t.Parallel()

	for _, src := range []ValueText{"rows(range(2:4))", "cols(range(B:D))"} {
		v, err := ParseDirectiveValue(src)
		require.NoError(t, err)
		assert.Equal(t, string(src), string(v.Render()), "axis name round-trips verbatim")
	}
}
