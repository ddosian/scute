package optimizer

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/source"
)

// rotateLoops rotates natural single-entry loops so that the loop condition is
// tested at the bottom. The common while/for shape
//
//	preheader -> header(cond; branch body, exit)
//	body -> header
//
// becomes
//
//	preheader/guard(cond; branch body, exit)
//	body -> header(cond; branch body, exit)
//
// The condition instructions are copied once into the first-iteration guard;
// every check still evaluates the condition exactly once, in the same order,
// with the same side effects and exception regions. The original header stays
// in place as the bottom test, so break/continue targets and the loop-else
// exit keep their meaning.
//
// Rotation is conservative. It requires a natural loop with a single external
// jump predecessor, a single-block condition header whose branch selects the
// loop body and one dedicated exit, no exception-handler entry into the loop,
// and a dedicated exit block. Values defined by the condition header that are
// used by the body are carried through a fresh local slot when their uses are
// dominated by the body. Multi-block conditions, non-cloneable suspension
// instructions, irreducible entries and ambiguous handler edges are skipped.
func rotateLoops(p *ir.Program) (int, error) {
	return rotateLoopsWith(p, newProgramAnalysis())
}

func rotateLoopsWith(p *ir.Program, analysis *programAnalysis) (int, error) {
	if p == nil {
		return 0, errNilProgram
	}
	changes := 0
	ids := newLoopIDAllocator(p)
	for _, fn := range p.Functions {
		for {
			if !rotateOneLoop(fn, ids) {
				break
			}
			changes++
			analysis.invalidate(fn)
		}
	}
	return changes, nil
}

// loopIDAllocator hands out IDs that are unique across the whole program, not
// just within one function. The IR verifier only requires per-function
// uniqueness, but the native emitter keys value analyses by numeric ID across
// the program, so cloned values must not collide with any existing unit.
type loopIDAllocator struct {
	nextValue int
	nextBlock int
	nextSlot  int
}

func newLoopIDAllocator(p *ir.Program) *loopIDAllocator {
	alloc := &loopIDAllocator{}
	for _, fn := range p.Functions {
		if fn == nil {
			continue
		}
		for _, slot := range fn.Slots {
			if slot != nil && slot.ID >= alloc.nextSlot {
				alloc.nextSlot = slot.ID + 1
			}
		}
		for _, block := range fn.Blocks {
			if block == nil {
				continue
			}
			if block.ID >= alloc.nextBlock {
				alloc.nextBlock = block.ID + 1
			}
			for _, instr := range block.Instructions {
				for _, result := range instr.Results {
					if result != nil && result.ID >= alloc.nextValue {
						alloc.nextValue = result.ID + 1
					}
				}
			}
		}
	}
	return alloc
}

// rotateOneLoop attempts to rotate the first eligible loop in fn, scanning
// blocks in deterministic order. It reports whether a loop was rotated.
func rotateOneLoop(fn *ir.Function, ids *loopIDAllocator) bool {
	if fn == nil || fn.Entry == nil || len(fn.Blocks) == 0 {
		return false
	}
	graph := buildLoopGraph(fn)
	handlers := buildHandlerBlocks(fn)
	defs := buildDefinitions(fn)

	for _, header := range fn.Blocks {
		if header == nil || header == fn.Entry || handlers[header] {
			continue
		}
		if !graph.reachable[header] {
			continue
		}
		term := header.Terminator()
		if term == nil || term.Op != ir.OpBranch || len(term.Blocks) != 2 || len(term.Args) != 1 {
			continue
		}
		if len(header.Instructions) < 2 {
			continue
		}
		if term.Blocks[0] == nil || term.Blocks[1] == nil || term.Blocks[0] == term.Blocks[1] {
			continue
		}

		// The branch condition must be evaluated by this header, otherwise
		// cloning the header would not reproduce the loop test.
		cond := term.Args[0]
		if cond == nil || !definedInBlock(defs[cond], header) {
			continue
		}
		if !cloneableHeaderInstructions(header) {
			continue
		}

		backedges := graph.backEdgesTo(header)
		if len(backedges) == 0 {
			continue
		}
		loop := naturalLoopNodes(header, backedges, graph.preds)
		if !graph.headerDominatesLoop(header, loop) {
			continue
		}

		// The header's branch must leave the loop through one successor and
		// continue through the other. Both must be reachable and distinct.
		inLoop0 := loop[term.Blocks[0]]
		inLoop1 := loop[term.Blocks[1]]
		if inLoop0 == inLoop1 {
			continue
		}
		var body, exit *ir.Block
		if inLoop0 {
			body, exit = term.Blocks[0], term.Blocks[1]
		} else {
			body, exit = term.Blocks[1], term.Blocks[0]
		}
		if body == header || exit == header || exit == fn.Entry || body == exit {
			continue
		}
		if handlers[body] || handlers[exit] {
			continue
		}

		// A dedicated exit has only the header as its predecessor. Shared
		// exits (for example a break target that also receives the normal
		// loop exit) are left unrotated to keep the guard unambiguous.
		if len(graph.preds[exit]) != 1 || graph.preds[exit][0] != header {
			continue
		}

		// The loop must have exactly one external predecessor, an
		// unconditional jump (the preheader). Every other incoming edge in the
		// loop must come from inside the loop.
		var preheader *ir.Block
		external := 0
		valid := true
		for node := range loop {
			for _, pred := range graph.preds[node] {
				if loop[pred] {
					continue
				}
				if node != header {
					valid = false
					break
				}
				external++
				preheader = pred
			}
			if !valid {
				break
			}
		}
		if !valid || external != 1 || preheader == nil {
			continue
		}
		preTerm := preheader.Terminator()
		if preTerm == nil || preTerm.Op != ir.OpJump || len(preTerm.Blocks) != 1 || preTerm.Blocks[0] != header {
			continue
		}

		// Values defined by the condition header may be used by loop body
		// blocks. They must be inside the loop and dominated by the body entry
		// so a fresh slot store/load can carry them across both entries.
		headerDefs := make(map[*ir.Value]bool)
		for _, instr := range header.Instructions {
			for _, result := range instr.Results {
				if result != nil {
					headerDefs[result] = true
				}
			}
		}
		outsideUses := make(map[*ir.Value]bool)
		for _, block := range fn.Blocks {
			if block == header {
				continue
			}
			used := make(map[*ir.Value]bool)
			for _, instr := range block.Instructions {
				instructionUses(instr, used)
			}
			for value := range used {
				if !headerDefs[value] {
					continue
				}
				if !loop[block] || !graph.dominates(block, body) {
					valid = false
					break
				}
				outsideUses[value] = true
			}
			if !valid {
				break
			}
		}
		if !valid {
			continue
		}
		escaping := make([]*ir.Value, 0)
		for _, instr := range header.Instructions {
			for _, result := range instr.Results {
				if result != nil && outsideUses[result] {
					escaping = append(escaping, result)
				}
			}
		}

		rotateLoop(fn, header, preheader, body, escaping, ids)
		return true
	}
	return false
}

func definedInBlock(instr *ir.Instruction, block *ir.Block) bool {
	if instr == nil || block == nil {
		return false
	}
	for _, candidate := range block.Instructions {
		if candidate == instr {
			return true
		}
	}
	return false
}

// cloneableHeaderInstructions rejects headers whose instructions cannot be
// copied without breaking generator/coroutine suspension semantics.
func cloneableHeaderInstructions(header *ir.Block) bool {
	for _, instr := range header.Instructions[:len(header.Instructions)-1] {
		if instr == nil {
			return false
		}
		switch instr.Op {
		case ir.OpYield, ir.OpYieldFrom, ir.OpAwait:
			return false
		}
	}
	return true
}

// rotateLoop rewrites one eligible loop. It assumes every eligibility check
// has already passed.
func rotateLoop(fn *ir.Function, header, preheader, body *ir.Block, escaping []*ir.Value, ids *loopIDAllocator) {
	term := header.Terminator()
	preheaderIndex := indexOfBlock(fn, preheader)

	type escapingSlot struct {
		slot *ir.Slot
	}
	carried := make([]escapingSlot, 0, len(escaping))
	for _, value := range escaping {
		slot := &ir.Slot{
			ID:    ids.nextSlot,
			Name:  fmt.Sprintf(".loop%d", ids.nextSlot),
			Kind:  ir.LocalSlot,
			Type:  value.Type,
			Param: ir.NoParam,
			Span:  valueDefSpan(value, header),
		}
		ids.nextSlot++
		fn.Slots = append(fn.Slots, slot)
		carried = append(carried, escapingSlot{slot: slot})
	}

	// Clone the condition instructions with fresh SSA results.
	remap := make(map[*ir.Value]*ir.Value)
	cloned := make([]*ir.Instruction, 0, len(header.Instructions)-1)
	for _, instr := range header.Instructions[:len(header.Instructions)-1] {
		copyInstr := cloneLoopInstruction(instr, remap)
		for i, result := range instr.Results {
			if result == nil {
				continue
			}
			value := &ir.Value{ID: ids.nextValue, Type: result.Type, Def: copyInstr}
			ids.nextValue++
			copyInstr.Results[i] = value
			remap[result] = value
		}
		cloned = append(cloned, copyInstr)
	}

	// Store carried header values into their fresh slots: the bottom test
	// stores the original header values, the guard stores the clone.
	headerStores := make([]*ir.Instruction, 0, len(carried))
	guardStores := make([]*ir.Instruction, 0, len(carried))
	for i, value := range escaping {
		slot := carried[i].slot
		headerStore := &ir.Instruction{
			Op:   ir.OpStoreLocal,
			Span: term.Span,
			Slot: slot,
			Args: []*ir.Value{value},
		}
		guardStore := &ir.Instruction{
			Op:   ir.OpStoreLocal,
			Span: term.Span,
			Slot: slot,
			Args: []*ir.Value{remapValue(value, remap)},
		}
		headerStores = append(headerStores, headerStore)
		guardStores = append(guardStores, guardStore)
	}

	// The clone's terminator keeps the original successor order and spans; it
	// branches on the cloned condition value.
	guardTerm := &ir.Instruction{
		Op:     ir.OpBranch,
		Span:   term.Span,
		Args:   []*ir.Value{remapValue(term.Args[0], remap)},
		Blocks: append([]*ir.Block(nil), term.Blocks...),
	}

	if sameRegions(preheader.ExceptionRegions, header.ExceptionRegions) {
		kept := append([]*ir.Instruction(nil), preheader.Instructions[:len(preheader.Instructions)-1]...)
		kept = append(kept, cloned...)
		kept = append(kept, guardStores...)
		kept = append(kept, guardTerm)
		preheader.Instructions = kept
	} else {
		guard := &ir.Block{
			ID:       ids.nextBlock,
			Name:     "loop.guard",
			Function: fn,
			Span:     header.Span,
			// The condition clone keeps the exact exception regions of the
			// original header so exceptions reach the same handler.
			ExceptionRegions: cloneRegions(header.ExceptionRegions),
			Instructions:     append(append(append([]*ir.Instruction(nil), cloned...), guardStores...), guardTerm),
		}
		ids.nextBlock++
		insertBlockAfter(fn, preheaderIndex, guard)
		targetTerm := preheader.Terminator()
		targetTerm.Blocks[0] = guard
	}

	// The original header becomes the bottom test, with carried values stored
	// before its branch.
	if len(headerStores) > 0 {
		kept := append([]*ir.Instruction(nil), header.Instructions[:len(header.Instructions)-1]...)
		kept = append(kept, headerStores...)
		kept = append(kept, term)
		header.Instructions = kept
	}

	// Carry the values to the body through fresh local loads, then route all
	// loop-body uses to those loads. Uses inside the header keep the header's
	// own SSA values.
	loads := make([]*ir.Instruction, 0, len(carried))
	replacements := make(map[*ir.Value]*ir.Value, len(escaping))
	for i, value := range escaping {
		slot := carried[i].slot
		load := &ir.Instruction{Op: ir.OpLoadLocal, Span: body.Span, Slot: slot}
		loadValue := &ir.Value{ID: ids.nextValue, Type: slot.Type, Def: load}
		ids.nextValue++
		load.Results = []*ir.Value{loadValue}
		loads = append(loads, load)
		replacements[value] = loadValue
	}
	if len(loads) > 0 {
		body.Instructions = append(loads, body.Instructions...)
		for _, block := range fn.Blocks {
			if block == header {
				continue
			}
			replaceValueUsesInBlock(block, replacements)
		}
	}
}

func indexOfBlock(fn *ir.Function, target *ir.Block) int {
	for i, block := range fn.Blocks {
		if block == target {
			return i
		}
	}
	return -1
}

func insertBlockAfter(fn *ir.Function, index int, block *ir.Block) {
	if index < 0 {
		index = len(fn.Blocks) - 1
	}
	if index < 0 {
		fn.Blocks = append(fn.Blocks, block)
		return
	}
	kept := make([]*ir.Block, 0, len(fn.Blocks)+1)
	kept = append(kept, fn.Blocks[:index+1]...)
	kept = append(kept, block)
	kept = append(kept, fn.Blocks[index+1:]...)
	fn.Blocks = kept
}

func cloneRegions(regions []*ir.ExceptionRegion) []*ir.ExceptionRegion {
	if len(regions) == 0 {
		return nil
	}
	out := make([]*ir.ExceptionRegion, len(regions))
	copy(out, regions)
	return out
}

func valueDefSpan(value *ir.Value, fallback *ir.Block) source.Range {
	if value != nil && value.Def != nil {
		return value.Def.Span
	}
	if fallback != nil {
		return fallback.Span
	}
	return source.Range{}
}

// cloneLoopInstruction deep-copies instr and remaps operand values through
// remap. Result values are left for the caller to allocate so they can be
// registered in remap before later instructions are rewritten.
