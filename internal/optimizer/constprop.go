package optimizer

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// constants maps a local slot to a value that is provably stored on every path
// reaching the current program point. Cell and free slots are deliberately
// excluded: nested scopes can mutate them.
type constants map[*ir.Slot]ir.Literal

// propagateConstants replaces LOAD_LOCAL instructions with a CONST when a
// forward must-analysis proves the local slot holds that exact constant on
// every path reaching the load.
//
// The analysis is conservative around exceptions: a handler block starts with
// no known constants because an exception can interrupt a protected block
// before or after any store. It also stops at control-flow joins where the
// predecessors disagree, and it treats deletion as an unknown value.
func propagateConstants(p *ir.Program) (int, error) {
	return propagateConstantsWith(p, newProgramAnalysis())
}

func propagateConstantsWith(p *ir.Program, analysis *programAnalysis) (int, error) {
	if p == nil {
		return 0, errNilProgram
	}
	changes := 0
	for _, fn := range p.Functions {
		n, err := propagateFunction(fn, analysis)
		if err != nil {
			return 0, err
		}
		if n > 0 {
			analysis.invalidate(fn)
		}
		changes += n
	}
	return changes, nil
}

func propagateFunction(fn *ir.Function, analysis *programAnalysis) (int, error) {
	if len(fn.Blocks) == 0 {
		return 0, nil
	}
	index := make(map[*ir.Block]int, len(fn.Blocks))
	for i, block := range fn.Blocks {
		index[block] = i
	}
	defs := analysis.definitions(fn)
	handlers := analysis.handlerBlocks(fn)
	unsafe := analysis.narrowingTable(fn)

	states := make([]constants, len(fn.Blocks))
	active := make([]bool, len(fn.Blocks))
	for i, block := range fn.Blocks {
		if handlers[block] {
			states[i] = constants{}
			active[i] = true
		}
	}
	entry, ok := index[fn.Entry]
	if !ok {
		return 0, fmt.Errorf("entry block is not in the block list")
	}
	states[entry] = constants{}
	active[entry] = true

	// The analysis is a monotone must-analysis: once a block is active its
	// state only loses entries. The cap proves termination even if a future
	// edit breaks monotonicity; exceeding it is a compiler bug.
	maxIterations := (len(fn.Blocks)+1)*(len(fn.Slots)+2) + 1
	for iteration := 0; ; iteration++ {
		if iteration > maxIterations {
			return 0, fmt.Errorf("constant propagation did not converge in %s", fn.Qualname)
		}
		changed := false
		for i, block := range fn.Blocks {
			if !active[i] {
				continue
			}
			out := transferState(block, states[i], defs)
			for _, next := range successors(block) {
				if next == nil || handlers[next] {
					continue
				}
				j, ok := index[next]
				if !ok {
					continue
				}
				if !active[j] {
					states[j] = cloneConstants(out)
					active[j] = true
					changed = true
					continue
				}
				if intersectConstants(states[j], out) {
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	changes := 0
	for i, block := range fn.Blocks {
		if !active[i] {
			continue
		}
		state := cloneConstants(states[i])
		for _, instr := range block.Instructions {
			switch instr.Op {
			case ir.OpStoreLocal:
				applyStore(state, instr, defs)
			case ir.OpDeleteLocal:
				if instr.Slot != nil {
					delete(state, instr.Slot)
				}
			case ir.OpLoadLocal:
				if instr.Slot == nil || instr.Slot.Kind != ir.LocalSlot {
					continue
				}
				if len(instr.Results) != 1 || instr.Results[0] == nil {
					continue
				}
				lit, ok := state[instr.Slot]
				if !ok {
					continue
				}
				if !narrowingIsSafe(unsafe, instr.Results[0], lit.Type) {
					continue
				}
				replaceWithConst(instr, lit)
				changes++
			}
			invalidatePatternCaptures(state, instr.Pattern)
		}
	}
	return changes, nil
}

// invalidatePatternCaptures removes any local slot written by a successful
// pattern match. MATCH_PATTERN binds captures as a side effect, so the slot is
// no longer known to hold its previous constant.
func invalidatePatternCaptures(state constants, p *ir.Pattern) {
	if p == nil {
		return
	}
	kill := func(capture *ir.Capture) {
		if capture != nil && capture.Store == ir.StoreLocal && capture.Slot != nil {
			delete(state, capture.Slot)
		}
	}
	kill(p.Capture)
	kill(p.Rest)
	for _, sub := range p.Patterns {
		invalidatePatternCaptures(state, sub)
	}
	for _, sub := range p.KwdPatterns {
		invalidatePatternCaptures(state, sub)
	}
}

func transferState(block *ir.Block, in constants, defs map[*ir.Value]*ir.Instruction) constants {
	out := cloneConstants(in)
	for _, instr := range block.Instructions {
		switch instr.Op {
		case ir.OpStoreLocal:
			applyStore(out, instr, defs)
		case ir.OpDeleteLocal:
			if instr.Slot != nil {
				delete(out, instr.Slot)
			}
		}
		invalidatePatternCaptures(out, instr.Pattern)
	}
	return out
}

func applyStore(state constants, instr *ir.Instruction, defs map[*ir.Value]*ir.Instruction) {
	slot := instr.Slot
	if slot == nil || slot.Kind != ir.LocalSlot {
		return
	}
	if len(instr.Args) != 1 {
		delete(state, slot)
		return
	}
	lit, ok := constantValue(instr.Args[0], defs)
	if !ok {
		delete(state, slot)
		return
	}
	state[slot] = lit
}

func cloneConstants(in constants) constants {
	out := make(constants, len(in))
	for slot, lit := range in {
		out[slot] = lit
	}
	return out
}

// intersectConstants keeps only entries that are identical in both states and
// reports whether dst changed.
func intersectConstants(dst, other constants) bool {
	changed := false
	for slot, lit := range dst {
		otherLit, ok := other[slot]
		if !ok || !sameLiteral(lit, otherLit) {
			delete(dst, slot)
			changed = true
		}
	}
	return changed
}
