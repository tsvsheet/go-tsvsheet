// Package tsvsheet's expression facade: one compiled bare expression, detached
// from any sheet.
package tsvsheet

import "github.com/tsvsheet/go-tsvsheet/internal/engine"

// Expr is one compiled bare expression — the text that would follow `=` in a
// formula cell — detached from any sheet: compile once with CompileExpr, then
// evaluate against any number of grids, including concurrently.
type Expr = engine.Expr

// CompileExpr parses and compiles one bare expression — the text that would
// follow `=` in a formula cell. A malformed expression is ErrSyntax carrying
// line/column detail via With. The compiled Expr is an immutable value, safe
// for concurrent reuse; its Eval(g, opts) evaluates against a Grid with the
// exact semantics of a formula cell in a sheet over that grid — reference
// resolution, literal coercion, ranges, dynamic arrays, error-value
// propagation, volatile functions from opts.At, Limits enforcement, and
// Loader/Fetcher gating — returning error values, never Go errors.
func CompileExpr(src []byte) (Expr, error) { return engine.CompileExpr(src) }

// Pass evaluates many bare expressions as one compute pass, as if each were a
// cell of the same sheet: each random function takes the next draw instead of
// the first one again. A Pass is for one goroutine.
type Pass = engine.Pass

// NewPass starts a pass with the options of ComputeWith. Its Eval has the
// semantics of Expr.Eval.
func NewPass(opts ComputeOptions) Pass { return engine.NewPass(opts) }

// ParseValue is the value that a sheet reads from the text of a literal cell: a
// decimal number, an error value, empty, or text.
func ParseValue(text CellText) Value { return engine.ParseValue(text) }

// CellText is the text of one cell.
type CellText = engine.CellText
