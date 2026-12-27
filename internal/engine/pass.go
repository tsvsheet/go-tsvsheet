package engine

// Pass evaluates many bare expressions as one compute pass, as if each were a
// cell of the same sheet: the clock is read once, and each random function takes
// the next draw instead of the first one again. A Pass is for one goroutine,
// because its evaluations share the sequence of draws.
type Pass struct {
	rng  passRNG
	opts ComputeOptions
}

// NewPass starts a pass. The options are those of ComputeWith.
func NewPass(opts ComputeOptions) Pass {
	return Pass{opts: opts, rng: passComputer(Sheet{}, opts).rng}
}

// Eval evaluates the expression against g with the semantics of Expr.Eval,
// within the pass.
func (p Pass) Eval(e Expr, g Grid) Value {
	comp := passComputer(literalSheet(g), p.opts)
	comp.rng = p.rng
	return resolver{comp: comp}.eval(e.expr)
}
