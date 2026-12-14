package optimizer

import (
	"github.com/ddosian/scute/internal/ir"
)

// programAnalysis lazily caches per-function analyses for one Optimize call.
// It is owned by a single optimisation run, never shared globally, and is
// invalidated explicitly whenever a pass mutates the IR.
type programAnalysis struct {
	functions map[*ir.Function]*functionAnalysis
}

// functionAnalysis holds lazily computed analyses for one function. Maps
// returned to passes are read-only: mutate the IR through a pass and call
// programAnalysis.invalidate afterwards instead of modifying a cached map.
type functionAnalysis struct {
	fn *ir.Function

	defs           map[*ir.Value]*ir.Instruction
	defsReady      bool
	uses           map[*ir.Value]bool
	usesReady      bool
	handlers       map[*ir.Block]bool
	handlersReady  bool
	preds          map[*ir.Block]int
	predsReady     bool
	narrowing      map[*ir.Value]uint32
	narrowingReady bool
}

func newProgramAnalysis() *programAnalysis {
	return &programAnalysis{functions: make(map[*ir.Function]*functionAnalysis)}
}

func (a *programAnalysis) function(fn *ir.Function) *functionAnalysis {
	if fa, ok := a.functions[fn]; ok {
		return fa
	}
	fa := &functionAnalysis{fn: fn}
	a.functions[fn] = fa
	return fa
}

// invalidate discards every cached analysis for fn. A pass must call it after
// changing fn's blocks, instructions, slots or exception regions. The entry is
// retained so repeated invalidations do not reallocate the analysis holder.
func (a *programAnalysis) invalidate(fn *ir.Function) {
	if fa, ok := a.functions[fn]; ok {
		fa.invalidate()
	}
}

// invalidateAll discards every cached analysis for the program. Optimize calls
// it after any pass reporting changes so stale data never crosses a mutating
// pass boundary.
func (a *programAnalysis) invalidateAll() {
	for _, fa := range a.functions {
		fa.invalidate()
	}
}

func (fa *functionAnalysis) invalidate() {
	fa.defs = nil
	fa.defsReady = false
	fa.uses = nil
	fa.usesReady = false
	fa.handlers = nil
	fa.handlersReady = false
	fa.preds = nil
	fa.predsReady = false
	fa.narrowing = nil
	fa.narrowingReady = false
}

// definitions maps every SSA value in fn to its defining instruction.
func (a *programAnalysis) definitions(fn *ir.Function) map[*ir.Value]*ir.Instruction {
	fa := a.function(fn)
	if !fa.defsReady {
		fa.defs = buildDefinitions(fn)
		fa.defsReady = true
	}
	return fa.defs
}

// uses reports every SSA value read by an instruction in fn.
func (a *programAnalysis) uses(fn *ir.Function) map[*ir.Value]bool {
	fa := a.function(fn)
	if !fa.usesReady {
		used := make(map[*ir.Value]bool)
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				instructionUses(instr, used)
			}
		}
		fa.uses = used
		fa.usesReady = true
	}
	return fa.uses
}

// handlerBlocks reports every exception handler declared by fn.
func (a *programAnalysis) handlerBlocks(fn *ir.Function) map[*ir.Block]bool {
	fa := a.function(fn)
	if !fa.handlersReady {
		fa.handlers = buildHandlerBlocks(fn)
		fa.handlersReady = true
	}
	return fa.handlers
}

// predecessors counts the normal and exception-region incoming edges to each
// block in fn.
func (a *programAnalysis) predecessors(fn *ir.Function) map[*ir.Block]int {
	fa := a.function(fn)
	if !fa.predsReady {
		fa.preds = buildPredecessorCounts(fn)
		fa.predsReady = true
	}
	return fa.preds
}

// narrowingTable maps each SSA value to the concrete types that cannot safely
// be used in every context the value appears in.
func (a *programAnalysis) narrowingTable(fn *ir.Function) map[*ir.Value]uint32 {
	fa := a.function(fn)
	if !fa.narrowingReady {
		fa.narrowing = buildNarrowingTable(fn)
		fa.narrowingReady = true
	}
	return fa.narrowing
}

// buildDefinitions maps every SSA value in fn to its defining instruction.
func buildDefinitions(fn *ir.Function) map[*ir.Value]*ir.Instruction {
	defs := make(map[*ir.Value]*ir.Instruction)
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			for _, result := range instr.Results {
				if result != nil {
					defs[result] = instr
				}
			}
		}
	}
	return defs
}

// successors returns the blocks reached through b's terminator. Exception
// handler edges are not included; every pass that cares about them handles
// regions explicitly.
func successors(b *ir.Block) []*ir.Block {
	term := b.Terminator()
	if term == nil {
		return nil
	}
	switch term.Op {
	case ir.OpJump:
		if len(term.Blocks) == 1 {
			return term.Blocks[:1]
		}
	case ir.OpBranch, ir.OpMatchException, ir.OpMatchPattern:
		if len(term.Blocks) == 2 {
			return term.Blocks[:2]
		}
	}
	return nil
}

// buildHandlerBlocks returns every exception handler declared by fn.
func buildHandlerBlocks(fn *ir.Function) map[*ir.Block]bool {
	handlers := make(map[*ir.Block]bool, len(fn.Regions))
	for _, region := range fn.Regions {
		if region != nil && region.Handler != nil {
			handlers[region.Handler] = true
		}
	}
	return handlers
}

// instructionUses adds every SSA value read by instr to used.
func instructionUses(instr *ir.Instruction, used map[*ir.Value]bool) {
	add := func(value *ir.Value) {
		if value != nil {
			used[value] = true
		}
	}
	for _, value := range instr.Args {
		add(value)
	}
	for _, value := range instr.Defaults {
		add(value)
	}
	for _, value := range instr.KwDefaults {
		add(value)
	}
	for _, value := range instr.Annotations {
		add(value)
	}
	for _, arg := range instr.Call {
		add(arg.Value)
	}
	for _, item := range instr.Items {
		add(item.Value)
	}
	for _, item := range instr.Map {
		add(item.Key)
		add(item.Value)
	}
	patternUses(instr.Pattern, add)
}

func patternUses(p *ir.Pattern, add func(*ir.Value)) {
	if p == nil {
		return
	}
	add(p.Value)
	add(p.Class)
	for _, key := range p.Keys {
		add(key)
	}
	for _, sub := range p.Patterns {
		patternUses(sub, add)
	}
	for _, sub := range p.KwdPatterns {
		patternUses(sub, add)
	}
}

// replaceWithConst rewrites instr into a CONST definition while preserving its
// source span and result identity. Every result is retyped to the literal's
// type because the folded value's static type is now known exactly.
func replaceWithConst(instr *ir.Instruction, lit ir.Literal) {
	span := instr.Span
	results := instr.Results
	*instr = ir.Instruction{
		Op:      ir.OpConst,
		Span:    span,
		Results: results,
		Literal: lit,
	}
	for _, result := range results {
		if result != nil {
			result.Type = lit.Type
			result.Def = instr
		}
	}
}

// narrowingIsSafe reports whether changing value's type to typ keeps the
// program type-correct. Dyn operands are accepted in typed stores and in branch
// conditions; narrowing them to a concrete type could make an otherwise valid
// program fail verification, so the rewrite is skipped in that case.
func narrowingIsSafe(unsafe map[*ir.Value]uint32, value *ir.Value, typ ir.Type) bool {
	if value == nil || value.Type == typ {
		return true
	}
	return unsafe[value]&(uint32(1)<<uint(typ)) == 0
}

// buildNarrowingTable precomputes, per SSA value, the concrete types that
// cannot be used in every context the value appears in. A set bit means "do
// not narrow this value to that type". Building it once per function keeps the
// fold and propagation passes linear in the number of instructions.
func buildNarrowingTable(fn *ir.Function) map[*ir.Value]uint32 {
	unsafe := make(map[*ir.Value]uint32)
	mark := func(value *ir.Value, typ ir.Type) {
		if value != nil {
			unsafe[value] |= uint32(1) << uint(typ)
		}
	}
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			switch instr.Op {
			case ir.OpStoreLocal, ir.OpStoreCell, ir.OpStoreFree:
				if instr.Slot == nil {
					continue
				}
				for _, value := range instr.Args {
					for typ := ir.DynType; typ <= ir.EllipsisType; typ++ {
						if !typ.AssignableTo(instr.Slot.Type) {
							mark(value, typ)
						}
					}
				}
			case ir.OpBranch:
				for _, value := range instr.Args {
					for typ := ir.DynType; typ <= ir.EllipsisType; typ++ {
						if typ != ir.BoolType {
							mark(value, typ)
						}
					}
				}
			}
		}
	}
	return unsafe
}
