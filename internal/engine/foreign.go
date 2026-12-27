package engine

import "github.com/tsvsheet/go-tsvsheet/internal/tsvt"

// foreign loads and computes the sheet named by a `"file"!` qualifier (resolved
// relative to this computer's own path) and returns a computer to read its cells
// from. The error value is empty on success, #REF! for a missing loader or an
// unresolved path, and #CIRC! for a target already on the embedding stack.
func (r resolver) foreign(file string) (computer, ErrorValue) {
	if r.comp.env.loader == nil {
		return computer{}, ErrRef
	}
	sub, resolved, err := r.comp.env.loader(r.comp.env.base, Path(file))
	if err != nil {
		return computer{}, ErrRef
	}
	if r.comp.env.visiting[resolved] {
		return computer{}, ErrCirc
	}
	return r.comp.child(sub, resolved, nil), ""
}

// foreignCells resolves a `"file"!` reference to a cellset read from the target
// sheet; an unresolvable target is a single #REF!/#CIRC! value.
func (r resolver) foreignCells(ref tsvt.RangeRef) cellset {
	target, refusal := r.foreign(ref.File)
	if refusal != "" {
		return cellset{values: []Value{refusalValue(refusal)}, isSingle: boolResult(ref.To == nil)}
	}
	return resolver{comp: target}.resolveOperand(stripFile(ref))
}

// foreignMatrix resolves a `"file"!` range to its rows×columns of values from
// the target sheet; an unresolvable target is a 1×1 #REF!/#CIRC! block.
func (r resolver) foreignMatrix(ref tsvt.RangeRef) [][]Value {
	target, refusal := r.foreign(ref.File)
	if refusal != "" {
		return [][]Value{{refusalValue(refusal)}}
	}
	return resolver{comp: target}.rangeMatrix(stripFile(ref))
}

// stripFile returns ref addressed at the current sheet — its `"file"!` qualifier
// removed — so a foreign resolver reads it as a local reference.
func stripFile(ref tsvt.RangeRef) tsvt.RangeRef {
	ref.File = ""
	return ref
}
