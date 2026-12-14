package optimizer

import "github.com/ddosian/scute/internal/ir"

// eliminateDeadCode removes blocks that cannot be reached from the entry block
// and pure instructions whose results are unused.
//
// Only CONST and NOP qualify as pure, non-raising instructions today. Loads can
// raise (for example an unbound local or a missing global), arithmetic can raise
// a Python exception, and calls and displays have side effects, so they are
// retained even when their results are unused.
func eliminateDeadCode(p *ir.Program) (int, error) {
	return eliminateDeadCodeWith(p, newProgramAnalysis())
}

func eliminateDeadCodeWith(p *ir.Program, analysis *programAnalysis) (int, error) {
	if p == nil {
		return 0, errNilProgram
	}
	changes := 0
	for _, fn := range p.Functions {
		changes += removeUnreachableBlocksWith(fn, analysis)
		changes += removeUnusedInstructionsWith(fn, analysis)
	}
	return changes, nil
}

func removeUnreachableBlocks(fn *ir.Function) int {
	return removeUnreachableBlocksWith(fn, newProgramAnalysis())
}

func removeUnreachableBlocksWith(fn *ir.Function, analysis *programAnalysis) int {
	if fn.Entry == nil {
		return 0
	}
	reachable := map[*ir.Block]bool{fn.Entry: true}
	queue := []*ir.Block{fn.Entry}
	for len(queue) > 0 {
		block := queue[0]
		queue = queue[1:]
		visit := func(next *ir.Block) {
			if next == nil || reachable[next] {
				return
			}
			reachable[next] = true
			queue = append(queue, next)
		}
		for _, next := range successors(block) {
			visit(next)
		}
		for _, region := range block.ExceptionRegions {
			if region != nil {
				visit(region.Handler)
			}
		}
	}

	removedBlocks := 0
	blocks := make([]*ir.Block, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if reachable[block] {
			blocks = append(blocks, block)
		} else {
			removedBlocks++
		}
	}
	if removedBlocks == 0 {
		return 0
	}
	fn.Blocks = blocks

	liveRegions := make(map[*ir.ExceptionRegion]bool, len(fn.Regions))
	regions := make([]*ir.ExceptionRegion, 0, len(fn.Regions))
	removedRegions := 0
	for _, region := range fn.Regions {
		if region != nil && region.Handler != nil && reachable[region.Handler] {
			liveRegions[region] = true
			regions = append(regions, region)
		} else {
			removedRegions++
		}
	}
	fn.Regions = regions

	for _, block := range fn.Blocks {
		if len(block.ExceptionRegions) == 0 {
			continue
		}
		kept := make([]*ir.ExceptionRegion, 0, len(block.ExceptionRegions))
		for _, region := range block.ExceptionRegions {
			if region != nil && liveRegions[region] {
				kept = append(kept, region)
			}
		}
		block.ExceptionRegions = kept
	}
	total := removedBlocks + removedRegions
	if total > 0 {
		analysis.invalidate(fn)
	}
	return total
}

func removeUnusedInstructions(fn *ir.Function) int {
	return removeUnusedInstructionsWith(fn, newProgramAnalysis())
}

func removeUnusedInstructionsWith(fn *ir.Function, analysis *programAnalysis) int {
	changes := 0
	for {
		used := analysis.uses(fn)
		removed := 0
		for _, block := range fn.Blocks {
			kept := make([]*ir.Instruction, 0, len(block.Instructions))
			for _, instr := range block.Instructions {
				if removableInstruction(instr) && !resultsUsed(instr, used) {
					removed++
					continue
				}
				kept = append(kept, instr)
			}
			block.Instructions = kept
		}
		if removed == 0 {
			break
		}
		changes += removed
		analysis.invalidate(fn)
	}
	return changes
}

func removableInstruction(instr *ir.Instruction) bool {
	if instr.Op.IsTerminator() {
		return false
	}
	switch instr.Op {
	case ir.OpConst, ir.OpNop:
		return true
	default:
		return false
	}
}

func resultsUsed(instr *ir.Instruction, used map[*ir.Value]bool) bool {
	for _, result := range instr.Results {
		if result != nil && used[result] {
			return true
		}
	}
	return false
}
