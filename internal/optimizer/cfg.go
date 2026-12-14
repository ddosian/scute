package optimizer

import "github.com/ddosian/scute/internal/ir"

// simplifyControlFlow folds constant branches, threads jumps through empty
// trampoline blocks and merges trivial single-predecessor blocks.
//
// It preserves exception semantics: a block is never merged into a protected or
// handler block unless both carry exactly the same active exception regions,
// and handler blocks are never merged at all.
func simplifyControlFlow(p *ir.Program) (int, error) {
	return simplifyControlFlowWith(p, newProgramAnalysis())
}

func simplifyControlFlowWith(p *ir.Program, analysis *programAnalysis) (int, error) {
	if p == nil {
		return 0, errNilProgram
	}
	changes := 0
	for _, fn := range p.Functions {
		for {
			round := simplifyBranchesWith(fn, analysis)
			round += threadJumpsWith(fn, analysis)
			round += mergeBlocksWith(fn, analysis)
			changes += round
			if round == 0 {
				break
			}
		}
	}
	return changes, nil
}

// simplifyBranches turns `branch cond, a, a` into `jump a` and a branch on a
// known constant into a jump to the selected successor. The condition must be
// defined by a CONST, so no side-effecting evaluation is removed.
func simplifyBranches(fn *ir.Function) int {
	return simplifyBranchesWith(fn, newProgramAnalysis())
}

func simplifyBranchesWith(fn *ir.Function, analysis *programAnalysis) int {
	defs := analysis.definitions(fn)
	changes := 0
	for _, block := range fn.Blocks {
		term := block.Terminator()
		if term == nil || term.Op != ir.OpBranch || len(term.Blocks) != 2 {
			continue
		}
		if term.Blocks[0] == term.Blocks[1] {
			makeJump(term, term.Blocks[0])
			changes++
			continue
		}
		if len(term.Args) != 1 {
			continue
		}
		lit, ok := constantValue(term.Args[0], defs)
		if !ok {
			continue
		}
		truth, ok := truthiness(lit)
		if !ok {
			continue
		}
		target := term.Blocks[1]
		if truth {
			target = term.Blocks[0]
		}
		makeJump(term, target)
		changes++
	}
	if changes > 0 {
		analysis.invalidate(fn)
	}
	return changes
}

func makeJump(term *ir.Instruction, target *ir.Block) {
	term.Op = ir.OpJump
	term.Args = nil
	term.Blocks = []*ir.Block{target}
}

// threadJumps retargets a jump that lands on an empty trampoline block to the
// trampoline's own destination. The trampoline becomes unreachable and dead
// code elimination removes it.
func threadJumps(fn *ir.Function) int {
	return threadJumpsWith(fn, newProgramAnalysis())
}

func threadJumpsWith(fn *ir.Function, analysis *programAnalysis) int {
	handlers := analysis.handlerBlocks(fn)
	trampolines := make(map[*ir.Block]bool)
	for _, block := range fn.Blocks {
		if block == fn.Entry || handlers[block] {
			continue
		}
		if len(block.ExceptionRegions) != 0 {
			continue
		}
		if len(block.Instructions) == 1 &&
			block.Instructions[0].Op == ir.OpJump &&
			len(block.Instructions[0].Blocks) == 1 {
			trampolines[block] = true
		}
	}
	changes := 0
	for _, block := range fn.Blocks {
		term := block.Terminator()
		if term == nil || term.Op != ir.OpJump || len(term.Blocks) != 1 {
			continue
		}
		target := term.Blocks[0]
		if target == nil || !trampolines[target] {
			continue
		}
		final := target
		seen := map[*ir.Block]bool{block: true}
		for trampolines[final] && !seen[final] {
			seen[final] = true
			next := final.Instructions[0].Blocks[0]
			if next == nil {
				break
			}
			final = next
		}
		if final == target || final == block {
			continue
		}
		term.Blocks[0] = final
		changes++
	}
	if changes > 0 {
		analysis.invalidate(fn)
	}
	return changes
}

// mergeBlocks appends a block's instructions to its sole predecessor when the
// edge is an unconditional jump and both blocks have identical exception
// regions. This is safe because the predecessor dominates the target, the
// removed jump has no effect, and instruction order within the merged block is
// preserved.
func mergeBlocks(fn *ir.Function) int {
	return mergeBlocksWith(fn, newProgramAnalysis())
}

func mergeBlocksWith(fn *ir.Function, analysis *programAnalysis) int {
	// Removing a non-handler block does not change fn.Regions, so the handler
	// set stays valid for this call even though the cache is invalidated after
	// each merge.
	handlers := analysis.handlerBlocks(fn)
	changes := 0
	for {
		predecessors := analysis.predecessors(fn)
		merged := false
		for _, block := range fn.Blocks {
			term := block.Terminator()
			if term == nil || term.Op != ir.OpJump || len(term.Blocks) != 1 {
				continue
			}
			target := term.Blocks[0]
			if target == nil || target == block || target == fn.Entry || handlers[target] {
				continue
			}
			if predecessors[target] != 1 {
				continue
			}
			if !sameRegions(block.ExceptionRegions, target.ExceptionRegions) {
				continue
			}
			instructions := make([]*ir.Instruction, 0, len(block.Instructions)-1+len(target.Instructions))
			instructions = append(instructions, block.Instructions[:len(block.Instructions)-1]...)
			instructions = append(instructions, target.Instructions...)
			block.Instructions = instructions
			removeBlock(fn, target)
			analysis.invalidate(fn)
			changes++
			merged = true
			break
		}
		if !merged {
			break
		}
	}
	return changes
}

func buildPredecessorCounts(fn *ir.Function) map[*ir.Block]int {
	counts := make(map[*ir.Block]int, len(fn.Blocks))
	for _, block := range fn.Blocks {
		for _, next := range successors(block) {
			if next != nil {
				counts[next]++
			}
		}
		for _, region := range block.ExceptionRegions {
			if region != nil && region.Handler != nil {
				counts[region.Handler]++
			}
		}
	}
	return counts
}

func sameRegions(a, b []*ir.ExceptionRegion) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func removeBlock(fn *ir.Function, target *ir.Block) {
	kept := make([]*ir.Block, 0, len(fn.Blocks)-1)
	for _, block := range fn.Blocks {
		if block != target {
			kept = append(kept, block)
		}
	}
	fn.Blocks = kept
}
