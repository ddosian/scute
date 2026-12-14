package optimizer

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// eliminateLocals removes dead stores to ordinary local slots and eliminates
// redundant local loads.
//
// Cells and free variables are deliberately excluded: a nested scope can read
// or write them at any call, so their stores are observable. Globals,
// attributes, items, deletions and stores whose right-hand side may raise are
// also left untouched. Only LocalSlot storage is analysed.
//
// The two transformations share the same conservative CFG model. Exception
// handlers are separate entry points: liveness propagates from a handler back to
// potentially raising instructions in protected blocks, and forward state never
// crosses into a handler because it may be entered before or after any store.
// eliminateLocalsWith adapts the local-elimination pass to the shared pipeline
// signature. The pass computes its own liveness state and does not consume the
// cached program analyses.
func eliminateLocalsWith(p *ir.Program, _ *programAnalysis) (int, error) {
	return eliminateLocals(p)
}

func eliminateLocals(p *ir.Program) (int, error) {
	if p == nil {
		return 0, errNilProgram
	}
	changes := 0
	for _, fn := range p.Functions {
		loads, err := forwardLocalLoads(fn)
		if err != nil {
			return 0, err
		}
		changes += loads
		stores, err := eliminateDeadLocalStores(fn)
		if err != nil {
			return 0, err
		}
		changes += stores
	}
	return changes, nil
}

// markLocalSlot adds slot to set if it is a declared ordinary local slot.
func markLocalSlot(set []bool, slot *ir.Slot, index map[*ir.Slot]int) {
	if slot == nil || slot.Kind != ir.LocalSlot {
		return
	}
	if i, ok := index[slot]; ok {
		set[i] = true
	}
}

func localSlotIndexed(slot *ir.Slot, index map[*ir.Slot]int, set []bool) bool {
	if slot == nil || slot.Kind != ir.LocalSlot {
		return false
	}
	i, ok := index[slot]
	return ok && set[i]
}

func unionInto(dst, src []bool) {
	for i := range dst {
		if src[i] {
			dst[i] = true
		}
	}
}

func sameSlotSet(a, b []bool) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// walkPatternCaptures visits every capture in p, including rest and nested
// patterns.
func walkPatternCaptures(p *ir.Pattern, visit func(*ir.Capture)) {
	if p == nil {
		return
	}
	if p.Capture != nil {
		visit(p.Capture)
	}
	if p.Rest != nil {
		visit(p.Rest)
	}
	for _, sub := range p.Patterns {
		walkPatternCaptures(sub, visit)
	}
	for _, sub := range p.KwdPatterns {
		walkPatternCaptures(sub, visit)
	}
}

// applyLivenessTransfer removes slots written by instr from live and adds slots
// read by instr. A delete is both a read and a write: whether the slot is bound
// decides whether the delete raises.
func applyLivenessTransfer(instr *ir.Instruction, index map[*ir.Slot]int, live []bool) {
	uses := make([]bool, len(live))
	kills := make([]bool, len(live))
	switch instr.Op {
	case ir.OpLoadLocal:
		markLocalSlot(uses, instr.Slot, index)
	case ir.OpStoreLocal:
		markLocalSlot(kills, instr.Slot, index)
	case ir.OpDeleteLocal:
		markLocalSlot(uses, instr.Slot, index)
		markLocalSlot(kills, instr.Slot, index)
	}
	// Pattern captures write a slot on the success path only. Treating them as
	// reads is conservative on both successors and keeps stores before a match
	// whose failure path might still observe the old binding.
	walkPatternCaptures(instr.Pattern, func(c *ir.Capture) {
		if c.Store == ir.StoreLocal {
			markLocalSlot(uses, c.Slot, index)
		}
	})
	for i := range live {
		if kills[i] {
			live[i] = false
		}
		if uses[i] {
			live[i] = true
		}
	}
}

// mayRaiseInstruction reports whether instr can transfer control to an active
// exception handler. Only instructions with no observable failure are exempt.
// In particular, loading a local can raise UnboundLocalError and deleting a
// local can raise NameError.
func mayRaiseInstruction(instr *ir.Instruction) bool {
	switch instr.Op {
	case ir.OpNop, ir.OpConst, ir.OpStoreLocal,
		ir.OpJump, ir.OpReturn, ir.OpUnreachable:
		return false
	default:
		return true
	}
}

// computeLiveness returns the live-in local-slot set for every block. The data
// flow is a backward may-analysis over the CFG, including an exception edge
// from each potentially raising instruction to every active handler of its
// block.
func computeLiveness(fn *ir.Function) (map[*ir.Block][]bool, map[*ir.Slot]int, error) {
	index := make(map[*ir.Slot]int, len(fn.Slots))
	for i, slot := range fn.Slots {
		index[slot] = i
	}
	n := len(fn.Slots)
	liveIn := make(map[*ir.Block][]bool, len(fn.Blocks))
	for _, block := range fn.Blocks {
		liveIn[block] = make([]bool, n)
	}
	maxIterations := (len(fn.Blocks)+1)*(n+2) + 1
	for iteration := 0; ; iteration++ {
		if iteration > maxIterations {
			return nil, nil, fmt.Errorf("local liveness did not converge in %s", fn.Qualname)
		}
		changed := false
		for _, block := range fn.Blocks {
			live := make([]bool, n)
			for _, next := range successors(block) {
				if next != nil {
					unionInto(live, liveIn[next])
				}
			}
			for i := len(block.Instructions) - 1; i >= 0; i-- {
				instr := block.Instructions[i]
				if mayRaiseInstruction(instr) {
					for _, region := range block.ExceptionRegions {
						if region != nil && region.Handler != nil {
							unionInto(live, liveIn[region.Handler])
						}
					}
				}
				applyLivenessTransfer(instr, index, live)
			}
			if !sameSlotSet(liveIn[block], live) {
				liveIn[block] = live
				changed = true
			}
		}
		if !changed {
			return liveIn, index, nil
		}
	}
}

// valueMayRaise reports whether evaluating the defining instruction of value
// could raise. Dead-store elimination only removes stores whose right-hand side
// is known non-raising, so an observable failure cannot disappear with the
// store.
func valueMayRaise(value *ir.Value, defs map[*ir.Value]*ir.Instruction) bool {
	if value == nil {
		return true
	}
	def := defs[value]
	if def == nil {
		return true
	}
	return def.Op != ir.OpConst
}

func eliminateDeadLocalStores(fn *ir.Function) (int, error) {
	if len(fn.Blocks) == 0 {
		return 0, nil
	}
	liveIn, index, err := computeLiveness(fn)
	if err != nil {
		return 0, err
	}
	defs := buildDefinitions(fn)
	n := len(fn.Slots)
	changes := 0
	for _, block := range fn.Blocks {
		live := make([]bool, n)
		for _, next := range successors(block) {
			if next != nil {
				unionInto(live, liveIn[next])
			}
		}
		// Walk backward so each store is tested against the live set after it.
		for i := len(block.Instructions) - 1; i >= 0; i-- {
			instr := block.Instructions[i]
			if instr.Op == ir.OpStoreLocal &&
				instr.Slot != nil && instr.Slot.Kind == ir.LocalSlot &&
				len(instr.Args) == 1 &&
				!localSlotIndexed(instr.Slot, index, live) &&
				!valueMayRaise(instr.Args[0], defs) {
				changes++
				// Removing a dead store does not change liveness: the slot is
				// not live after it, and the transfer below only kills it.
				block.Instructions = append(block.Instructions[:i], block.Instructions[i+1:]...)
				continue
			}
			// A store that is kept is not necessarily raising, but liveness
			// must still account for handler edges at the instructions that are.
			if mayRaiseInstruction(instr) {
				for _, region := range block.ExceptionRegions {
					if region != nil && region.Handler != nil {
						unionInto(live, liveIn[region.Handler])
					}
				}
			}
			applyLivenessTransfer(instr, index, live)
		}
	}
	return changes, nil
}

// forwardState maps a local slot to the SSA value it provably holds on every
// path reaching the state. A nil map value means the slot is provably bound but
// its exact value is not tracked (for example a parameter or a join of two
// different stores).
type forwardState map[*ir.Slot]*ir.Value

func cloneForwardState(in forwardState) forwardState {
	out := make(forwardState, len(in))
	for slot, value := range in {
		out[slot] = value
	}
	return out
}

// applyForwardTransfer updates state for one instruction. Pattern captures
// invalidate the captured slots because the capture only happens on the
// success path; dropping the fact on both paths is conservative.
func applyForwardTransfer(instr *ir.Instruction, state forwardState) {
	switch instr.Op {
	case ir.OpStoreLocal:
		if instr.Slot != nil && instr.Slot.Kind == ir.LocalSlot {
			if len(instr.Args) == 1 && instr.Args[0] != nil {
				state[instr.Slot] = instr.Args[0]
			} else {
				delete(state, instr.Slot)
			}
		}
	case ir.OpDeleteLocal:
		if instr.Slot != nil && instr.Slot.Kind == ir.LocalSlot {
			delete(state, instr.Slot)
		}
	}
	walkPatternCaptures(instr.Pattern, func(c *ir.Capture) {
		if c.Store == ir.StoreLocal && c.Slot != nil && c.Slot.Kind == ir.LocalSlot {
			delete(state, c.Slot)
		}
	})
}

func transferForwardState(block *ir.Block, in forwardState) forwardState {
	out := cloneForwardState(in)
	for _, instr := range block.Instructions {
		applyForwardTransfer(instr, out)
	}
	return out
}

// intersectForwardState keeps only facts present in both states and reports
// whether dst changed.
func intersectForwardState(dst, other forwardState) bool {
	changed := false
	for slot, value := range dst {
		otherValue, ok := other[slot]
		if !ok {
			delete(dst, slot)
			changed = true
			continue
		}
		if value != otherValue && value != nil {
			dst[slot] = nil
			changed = true
		}
	}
	return changed
}

// forwardLocalLoads replaces local loads with the SSA value most recently
// stored into the slot when a forward must-analysis proves the binding on every
// normal path, and removes local loads whose results are unused when the slot
// is provably bound. Removing a provably bound load cannot turn a raising
// UnboundLocalError into silent execution.
func forwardLocalLoads(fn *ir.Function) (int, error) {
	if len(fn.Blocks) == 0 || fn.Entry == nil {
		return 0, nil
	}
	index := make(map[*ir.Block]int, len(fn.Blocks))
	for i, block := range fn.Blocks {
		index[block] = i
	}
	handlers := buildHandlerBlocks(fn)
	states := make([]forwardState, len(fn.Blocks))
	active := make([]bool, len(fn.Blocks))

	entryIndex, ok := index[fn.Entry]
	if !ok {
		return 0, fmt.Errorf("entry block is not in the block list")
	}
	entryState := forwardState{}
	for _, param := range fn.Params {
		if param != nil && param.Kind == ir.LocalSlot {
			entryState[param] = nil
		}
	}
	states[entryIndex] = entryState
	active[entryIndex] = true
	for i, block := range fn.Blocks {
		if block == fn.Entry || !handlers[block] {
			continue
		}
		states[i] = forwardState{}
		active[i] = true
	}

	maxIterations := (len(fn.Blocks)+1)*(len(fn.Slots)+2) + 1
	for iteration := 0; ; iteration++ {
		if iteration > maxIterations {
			return 0, fmt.Errorf("local load forwarding did not converge in %s", fn.Qualname)
		}
		changed := false
		for i, block := range fn.Blocks {
			if !active[i] {
				continue
			}
			out := transferForwardState(block, states[i])
			for _, next := range successors(block) {
				if next == nil || handlers[next] {
					continue
				}
				j, ok := index[next]
				if !ok {
					continue
				}
				if !active[j] {
					states[j] = cloneForwardState(out)
					active[j] = true
					changed = true
					continue
				}
				if intersectForwardState(states[j], out) {
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	replacements := make(map[*ir.Value]*ir.Value)
	boundLoads := make(map[*ir.Instruction]bool)
	for i, block := range fn.Blocks {
		if !active[i] {
			continue
		}
		state := cloneForwardState(states[i])
		for _, instr := range block.Instructions {
			if instr.Op == ir.OpLoadLocal &&
				instr.Slot != nil && instr.Slot.Kind == ir.LocalSlot {
				if value, ok := state[instr.Slot]; ok {
					boundLoads[instr] = true
					if value != nil && len(instr.Results) == 1 && instr.Results[0] != nil &&
						instr.Results[0].Type == value.Type {
						replacements[instr.Results[0]] = value
					}
				}
			}
			applyForwardTransfer(instr, state)
		}
	}
	if len(replacements) > 0 {
		resolved := make(map[*ir.Value]*ir.Value, len(replacements))
		for old := range replacements {
			resolved[old] = resolveForwardedValue(old, replacements)
		}
		replaceLocalValueUses(fn, resolved)
	}

	// Recompute uses after forwarding so dead-load removal sees the final
	// operand graph. Forwarded loads no longer have any uses, and bound loads
	// with unused results can also be deleted because they cannot raise.
	used := make(map[*ir.Value]bool)
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			instructionUses(instr, used)
		}
	}
	remove := make(map[*ir.Instruction]bool)
	for old := range replacements {
		if def := definitionsOfValue(fn, old); def != nil {
			remove[def] = true
		}
	}
	for instr := range boundLoads {
		if len(instr.Results) == 1 && instr.Results[0] != nil && !used[instr.Results[0]] {
			remove[instr] = true
		}
	}
	if len(remove) == 0 {
		return 0, nil
	}
	changes := 0
	for _, block := range fn.Blocks {
		kept := make([]*ir.Instruction, 0, len(block.Instructions))
		for _, instr := range block.Instructions {
			if remove[instr] {
				changes++
				continue
			}
			kept = append(kept, instr)
		}
		block.Instructions = kept
	}
	return changes, nil
}

func resolveForwardedValue(value *ir.Value, replacements map[*ir.Value]*ir.Value) *ir.Value {
	seen := make(map[*ir.Value]bool)
	for {
		next, ok := replacements[value]
		if !ok || next == nil || next == value || seen[next] {
			return value
		}
		seen[value] = true
		value = next
	}
}

// definitionsOfValue finds the instruction defining value in fn.
func definitionsOfValue(fn *ir.Function, value *ir.Value) *ir.Instruction {
	if value == nil {
		return nil
	}
	if value.Def != nil {
		return value.Def
	}
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			for _, result := range instr.Results {
				if result == value {
					return instr
				}
			}
		}
	}
	return nil
}

// replaceLocalValueUses rewrites every operand use of each old value to its
// replacement in one deterministic pass over all instructions.
func replaceLocalValueUses(fn *ir.Function, replacements map[*ir.Value]*ir.Value) {
	rewrite := func(v *ir.Value) *ir.Value {
		if v == nil {
			return nil
		}
		if next, ok := replacements[v]; ok {
			return next
		}
		return v
	}
	var rewritePattern func(*ir.Pattern)
	rewritePattern = func(p *ir.Pattern) {
		if p == nil {
			return
		}
		p.Value = rewrite(p.Value)
		p.Class = rewrite(p.Class)
		for i := range p.Keys {
			p.Keys[i] = rewrite(p.Keys[i])
		}
		for _, sub := range p.Patterns {
			rewritePattern(sub)
		}
		for _, sub := range p.KwdPatterns {
			rewritePattern(sub)
		}
	}
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			for i := range instr.Args {
				instr.Args[i] = rewrite(instr.Args[i])
			}
			for i := range instr.Defaults {
				instr.Defaults[i] = rewrite(instr.Defaults[i])
			}
			for i := range instr.KwDefaults {
				instr.KwDefaults[i] = rewrite(instr.KwDefaults[i])
			}
			for i := range instr.Annotations {
				instr.Annotations[i] = rewrite(instr.Annotations[i])
			}
			for i := range instr.Call {
				instr.Call[i].Value = rewrite(instr.Call[i].Value)
			}
			for i := range instr.Items {
				instr.Items[i].Value = rewrite(instr.Items[i].Value)
			}
			for i := range instr.Map {
				instr.Map[i].Key = rewrite(instr.Map[i].Key)
				instr.Map[i].Value = rewrite(instr.Map[i].Value)
			}
			rewritePattern(instr.Pattern)
		}
	}
}
