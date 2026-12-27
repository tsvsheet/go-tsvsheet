// Long chains of cells. A running balance with its newest row first makes each
// cell read the next one, so a plain recursive evaluation nests once for every
// row of the sheet. This file computes such a chain from its far end, in runs
// that each nest a little.
package engine

// deepEvaluation is the depth at which a cell's precedents are computed in runs
// instead of by recursion. An ordinary sheet does not reach it.
const deepEvaluation = maxDepth / 4

// chainRun is how many cells of a chain one run may nest. It leaves each cell of
// a run about 24 levels for the nesting of its own formula.
const chainRun = 512

// chainLink is one cell on the path from a deep cell to the far end of its
// chain: the spans it still has to visit, the position in the first of them, and
// the longest run of uncomputed cells below it.
type chainLink struct {
	spans  []Span
	at     Address
	offset int
	run    int
}

// next is the next cell that the link reads, and the link after that step.
// isFound is false when no cell is left.
func (l chainLink) next() (at Address, rest chainLink, isFound bool) {
	for ; len(l.spans) > 0; l.spans, l.offset = l.spans[1:], 0 {
		from, to := l.spans[0].corners()
		width := to.Col - from.Col + 1
		if l.offset < width*(to.Row-from.Row+1) {
			at = Address{Row: from.Row + l.offset/width, Col: from.Col + l.offset%width}
			l.offset++
			return at, l, true
		}
	}
	return Address{}, l, false
}

// extended is the link with a run of the given length below it.
func (l chainLink) extended(run int) chainLink {
	l.run = max(l.run, run)
	return l
}

// isDeep reports whether a read must settle the cell's chain first.
func (c computer) isDeep() bool { return c.depth >= deepEvaluation && !c.isSettled }

// settled computes the far cells of the chain that starts at a cell, and returns
// the computer that reads the rest. It walks the references with a path of its
// own, so the walk does not nest. It computes a cell when chainRun uncomputed
// cells lie below it: after the walk, no cell of the chain has a longer run left.
// The walk visits at most as many formulas as one evaluation may touch.
func (c computer) settled(at Address) computer {
	c.isSettled = true
	walk := chainWalk{comp: c, runs: map[Address]int{at: 0}, path: []chainLink{c.link(at)}}
	for len(walk.path) > 0 && len(walk.runs) <= int(c.limits.touchedBudget()) {
		walk.path = walk.step()
	}
	return c
}

// chainWalk is the state of one walk: the open links, and for each formula that
// the walk met, the run of uncomputed cells below it.
type chainWalk struct {
	runs map[Address]int
	path []chainLink
	comp computer
}

// step advances the last link of the path by one cell, and returns the new path.
func (w chainWalk) step() []chainLink {
	last := len(w.path) - 1
	below, rest, isFound := w.path[last].next()
	if !isFound {
		return w.closeLink()
	}
	w.path[last] = rest
	if run, isKnown := w.runs[below]; isKnown {
		w.path[last] = rest.extended(run + 1)
		return w.path
	}
	if !w.comp.isPending(below) {
		return w.path
	}
	w.runs[below] = 0
	return append(w.path, w.comp.link(below))
}

// closeLink takes the last link off the path. It computes the cell if the run
// below is long enough, and extends the run of the link before it.
func (w chainWalk) closeLink() []chainLink {
	last := len(w.path) - 1
	link := w.path[last]
	if link.run >= chainRun {
		w.comp.read(rowIndex(link.at.Row), colIndex(link.at.Col))
		link.run = 0
	}
	w.runs[link.at] = link.run
	if last > 0 {
		w.path[last-1] = w.path[last-1].extended(link.run + 1)
	}
	return w.path[:last]
}

// link is the start of a cell's walk. A span over the budget is left out,
// because the evaluation refuses it without a read.
func (c computer) link(at Address) chainLink {
	link := chainLink{at: at}
	for _, span := range c.sheet.precedents(at, c.names) {
		from, to := span.corners()
		if !c.limits.spanTooLarge(resultDim(to.Row-from.Row+1), resultDim(to.Col-from.Col+1)) {
			link.spans = append(link.spans, span)
		}
	}
	return link
}

// isPending reports whether a cell holds a formula that is not computed yet.
func (c computer) isPending(at Address) bool {
	_, phase := c.memo.lookup(rowIndex(at.Row), colIndex(at.Col))
	switch phase {
	case phaseVisiting, phaseDone:
		return false
	case phaseUnvisited:
	}
	cl, _ := c.sheet.at(rowIndex(at.Row), colIndex(at.Col)) // a position off the grid is an empty cell
	return bool(cl.isFormula())
}
