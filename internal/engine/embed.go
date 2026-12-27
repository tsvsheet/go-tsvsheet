package engine

import (
	"strings"
	"time"

	"github.com/tsvsheet/go-tsvsheet/internal/tsvt"
)

// Path identifies a sheet to a Loader: the reference written in a
// SHEET(...) call, and (as the loader's result) the sheet's own resolved path.
type Path string

// Loader resolves the sheet referenced by ref, relative to the embedding
// sheet's own path base, returning the parsed sub-sheet and its resolved path
// (used for cycle detection and as the base for the sub-sheet's own SHEET
// calls). The frontend injects it, keeping the engine filesystem-free; a
// resolution or containment failure is reported as an error and surfaces as
// #REF!.
type Loader func(base, ref Path) (Sheet, Path, error)

// embedEnv is the cross-sheet context threaded through a compute pass: the
// loader, the sheet's own path, the arguments passed by the embedding SHEET
// call (read by INPUT), and the set of sheet paths on the embedding stack (for
// cycle detection).
type embedEnv struct {
	loader   Loader
	visiting map[Path]boolResult
	base     Path
	args     []Value
}

// ComputeOptions configures a compute pass. Loader and Base enable embedded
// sub-sheets; a zero Loader disables SHEET (it resolves to #REF!).
type ComputeOptions struct {
	At      time.Time
	Fetcher Fetcher
	Loader  Loader
	Base    Path
	Limits  Limits
	Tick    Tick
}

// ComputeWith computes the sheet with an injected sheet loader, so SHEET(...)
// cells embed other sheets. The sheet's own Base path seeds cycle detection; the
// injected Limits (or DefaultLimits when unset) bound every allocation.
func (s Sheet) ComputeWith(opts ComputeOptions) Grid {
	return s.computeGrid(passComputer(s, opts))
}

// passComputer builds the computer one compute pass uses over sheet s: the
// embedding environment from opts (its Base seeding cycle detection), the
// effective limits, and the injected fetcher. ComputeWith and Expr.Eval both
// route through it, so a sheet pass and a bare-expression evaluation cannot
// diverge.
func passComputer(s Sheet, opts ComputeOptions) computer {
	env := embedEnv{
		loader:   opts.Loader,
		base:     opts.Base,
		visiting: map[Path]boolResult{opts.Base: true},
	}
	c := newComputer(s, opts.At)
	c.env = env
	c.limits = effectiveLimits(opts.Limits)
	c.fetcher = opts.Fetcher
	c.tick = opts.Tick
	return c
}

// child is the computer for a sheet that this one embeds or refers to: the same
// clock, tick, limits, fetcher and loader, at the child's own path and with the
// arguments the embedding call passed. A nested sheet therefore cannot escape
// the ceilings, and its IMPORT* calls use the same fetcher.
func (c computer) child(sub Sheet, path Path, inputs []Value) computer {
	next := newComputer(sub, c.now)
	next.env = embedEnv{
		loader:   c.env.loader,
		base:     path,
		args:     inputs,
		visiting: withPath(c.env.visiting, path),
	}
	next.limits, next.fetcher, next.tick, next.depth = c.limits, c.fetcher, c.tick, c.depth
	return next
}

// evalEmbed dispatches the cross-sheet builtins SHEET and INPUT (OUTPUT is an
// ordinary identity function). ok is false for any other name.
func (r resolver) evalEmbed(name funcName, args []tsvt.Expr) (Value, boolResult) {
	switch name {
	case fnSheet:
		return r.evalSheet(args), true
	case "input":
		return r.evalInput(args), true
	}
	return Value{}, false
}

// isEmbed reports whether name is a lazily-dispatched cross-sheet builtin.
func isEmbed(name funcName) boolResult { return isAmong(name, embedFns) }

// fnSheet names the sheet-embedding builtin.
const fnSheet = "sheet"

// embedFns are the sheet-composition builtins ("output" is an ordinary
// identity function in the eager registry).
var embedFns = []funcName{fnSheet, "input"}

// evalInput resolves INPUT(n) to the nth (1-based) argument the embedding
// SHEET(...) call passed; out of range, or in a sheet that was not embedded, is
// #REF!.
func (r resolver) evalInput(args []tsvt.Expr) Value {
	if len(args) != 1 {
		return errorValue(ErrValue)
	}
	idx, bad := r.indexArg(args[0])
	if bad.isError() {
		return bad
	}
	if idx < 1 || int(idx) > len(r.comp.env.args) {
		return errorValue(ErrRef)
	}
	return r.comp.env.args[idx-1]
}

// evalSheet loads the sheet named by SHEET(path, args…), computes it, and
// returns its OUTPUT cell's value. A missing loader, a resolution failure, or a
// sheet without a single OUTPUT cell is #REF!; a sheet already on the embedding
// stack is #CIRC!.
func (r resolver) evalSheet(args []tsvt.Expr) Value {
	sub, path, inputs, bad, ok := r.sheetTarget(args)
	if !ok {
		return bad
	}
	return r.embed(sub, path, inputs)
}

// sheetTarget resolves a SHEET(path, args…) call to its sub-sheet, resolved
// path, and evaluated argument values. ok is false on any failure, and bad
// carries the error value to surface (#VALUE! arity, a propagated path error,
// #REF! for a missing loader/unresolved path, or #CIRC! for a cycle).
func (r resolver) sheetTarget(args []tsvt.Expr) (Sheet, Path, []Value, Value, boolResult) {
	if len(args) < 1 {
		return Sheet{}, "", nil, errorValue(ErrValue), false
	}
	pathVal := r.argScalar(args[0])
	if pathVal.isError() {
		return Sheet{}, "", nil, pathVal, false
	}
	if r.comp.env.loader == nil {
		return Sheet{}, "", nil, errorValue(ErrRef), false
	}
	sub, resolved, err := r.comp.env.loader(r.comp.env.base, Path(pathVal.String()))
	if err != nil {
		return Sheet{}, "", nil, errorValue(ErrRef), false
	}
	if r.comp.env.visiting[resolved] {
		return Sheet{}, "", nil, errorValue(ErrCirc), false
	}
	return sub, resolved, r.argValues(args[1:], cellsRest), Value{}, true
}

// EmbeddedGrid resolves the sub-sheet embedded by a SHEET(...) cell and returns
// its resolved path and its own computed grid — the projection a frontend
// renders as a nested sheet inside the cell. ok is false when the cell is not a
// top-level SHEET call or the reference cannot be resolved.
func (s Sheet) EmbeddedGrid(at Address, opts ComputeOptions) (Path, Grid, bool) {
	cl, inGrid := s.at(rowIndex(at.Row), colIndex(at.Col))
	if !inGrid || !cl.isFormula() {
		return "", nil, false
	}
	call, isCall := topLevelSheetCall(cl.formula)
	if !isCall {
		return "", nil, false
	}
	root := resolver{comp: passComputer(s, opts)}
	sub, path, inputs, _, ok := root.sheetTarget(call.Args)
	if !ok {
		return "", nil, false
	}
	return path, sub.computeGrid(root.comp.child(sub, path, inputs)), true
}

// topLevelSheetCall reports whether a formula is a bare SHEET(...) call and
// returns it.
func topLevelSheetCall(expr tsvt.Expr) (tsvt.Call, boolResult) {
	call, ok := expr.(tsvt.Call)
	return call, boolResult(ok && strings.EqualFold(call.Name, fnSheet))
}

// embed computes sub as a child sheet (carrying inputs for its INPUT calls and
// the extended visiting set) and returns its OUTPUT cell's value.
func (r resolver) embed(sub Sheet, path Path, inputs []Value) Value {
	out, ok := sub.outputCell()
	if !ok {
		return errorValue(ErrRef)
	}
	return r.comp.child(sub, path, inputs).read(rowIndex(out.Row), colIndex(out.Col))
}

// outputCell returns the address of the sheet's single OUTPUT cell; ok is false
// when the sheet has no OUTPUT cell or more than one.
func (s Sheet) outputCell() (Address, boolResult) {
	var found Address
	count := 0
	s.eachFormula(func(at Address) {
		if isOutputCall(s.rowsView()[at.Row][at.Col].formula) {
			found, count = at, count+1
		}
	})
	return found, boolResult(count == 1)
}

// isOutputCall reports whether a formula is a top-level OUTPUT(...) call.
func isOutputCall(expr tsvt.Expr) boolResult {
	call, ok := expr.(tsvt.Call)
	return boolResult(ok && strings.EqualFold(call.Name, "output"))
}

// withPath returns set extended with p (copied, so callers keep their own set).
func withPath(set map[Path]boolResult, p Path) map[Path]boolResult {
	next := make(map[Path]boolResult, len(set)+1)
	for k := range set {
		next[k] = true
	}
	next[p] = true
	return next
}

// outputValue is the OUTPUT(expr) builtin: it returns its argument unchanged,
// marking the cell (structurally) as the sheet's embeddable output.
func outputValue(args []Value) Value { return args[0] }
