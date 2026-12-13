package ir

import "fmt"

func verifyCFGAndDominance(fn *Function, blocks map[*Block]bool, values map[*Value]*Instruction) error {
	successors := make(map[*Block][]*Block, len(fn.Blocks))
	predecessors := make(map[*Block][]*Block, len(fn.Blocks))
	addEdge := func(from, to *Block) {
		if to == nil {
			return
		}
		successors[from] = append(successors[from], to)
		predecessors[to] = append(predecessors[to], from)
	}
	for _, block := range fn.Blocks {
		term := block.Terminator()
		if term == nil {
			continue
		}
		switch term.Op {
		case OpJump:
			addEdge(block, term.Blocks[0])
		case OpBranch:
			addEdge(block, term.Blocks[0])
			addEdge(block, term.Blocks[1])
		case OpMatchException, OpMatchPattern:
			addEdge(block, term.Blocks[0])
			addEdge(block, term.Blocks[1])
		}
		// Exception handlers are reachable from every protected block.
		for _, region := range block.ExceptionRegions {
			addEdge(block, region.Handler)
		}
	}

	reachable := make(map[*Block]bool)
	queue := []*Block{fn.Entry}
	reachable[fn.Entry] = true
	for len(queue) > 0 {
		block := queue[0]
		queue = queue[1:]
		for _, next := range successors[block] {
			if !reachable[next] {
				reachable[next] = true
				queue = append(queue, next)
			}
		}
	}

	dominators := make(map[*Block]map[*Block]bool, len(reachable))
	all := make([]*Block, 0, len(reachable))
	for block := range reachable {
		all = append(all, block)
	}
	for block := range reachable {
		set := make(map[*Block]bool, len(all))
		if block == fn.Entry {
			set[block] = true
		} else {
			for _, candidate := range all {
				set[candidate] = true
			}
		}
		dominators[block] = set
	}
	changed := true
	for changed {
		changed = false
		for block := range reachable {
			if block == fn.Entry {
				continue
			}
			var next map[*Block]bool
			for _, pred := range predecessors[block] {
				if !reachable[pred] {
					continue
				}
				if next == nil {
					next = cloneSet(dominators[pred])
				} else {
					intersectSet(next, dominators[pred])
				}
			}
			if next == nil {
				next = make(map[*Block]bool)
			}
			next[block] = true
			if !sameSet(next, dominators[block]) {
				dominators[block] = next
				changed = true
			}
		}
	}

	for _, block := range fn.Blocks {
		if !reachable[block] {
			continue
		}
		definedHere := make(map[*Value]bool)
		for _, instr := range block.Instructions {
			for _, value := range instructionValues(instr) {
				if value == nil {
					continue
				}
				def := values[value]
				if def == nil {
					return fail(fn, block, instr, "%s", fmt.Sprintf("operand %s has no definition", valueName(value)))
				}
				defBlock := findInstructionBlock(fn, def)
				if defBlock == nil {
					return fail(fn, block, instr, "operand definition has no block")
				}
				if defBlock == block {
					if !definedHere[value] {
						return fail(fn, block, instr, "%s", fmt.Sprintf("operand %s is used before definition", valueName(value)))
					}
					continue
				}
				if !dominators[block][defBlock] {
					return fail(fn, block, instr, "%s", fmt.Sprintf("operand %s does not dominate this block", valueName(value)))
				}
			}
			for _, result := range instr.Results {
				definedHere[result] = true
			}
		}
	}
	return nil
}

func instructionValues(instr *Instruction) []*Value {
	out := make([]*Value, 0, len(instr.Args)+len(instr.Defaults)+len(instr.KwDefaults)+len(instr.Annotations)+len(instr.Call)+len(instr.Items)+2*len(instr.Map))
	out = append(out, instr.Args...)
	out = append(out, instr.Defaults...)
	out = append(out, instr.KwDefaults...)
	out = append(out, instr.Annotations...)
	for _, arg := range instr.Call {
		out = append(out, arg.Value)
	}
	for _, item := range instr.Items {
		out = append(out, item.Value)
	}
	for _, item := range instr.Map {
		out = append(out, item.Key, item.Value)
	}
	out = append(out, patternValues(instr.Pattern)...)
	return out
}

func patternValues(pattern *Pattern) []*Value {
	if pattern == nil {
		return nil
	}
	var out []*Value
	if pattern.Value != nil {
		out = append(out, pattern.Value)
	}
	if pattern.Class != nil {
		out = append(out, pattern.Class)
	}
	out = append(out, pattern.Keys...)
	for _, sub := range pattern.Patterns {
		out = append(out, patternValues(sub)...)
	}
	for _, sub := range pattern.KwdPatterns {
		out = append(out, patternValues(sub)...)
	}
	return out
}

func findInstructionBlock(fn *Function, instr *Instruction) *Block {
	for _, block := range fn.Blocks {
		for _, candidate := range block.Instructions {
			if candidate == instr {
				return block
			}
		}
	}
	return nil
}

func cloneSet(set map[*Block]bool) map[*Block]bool {
	out := make(map[*Block]bool, len(set))
	for key := range set {
		out[key] = true
	}
	return out
}

func intersectSet(dst, other map[*Block]bool) {
	for key := range dst {
		if !other[key] {
			delete(dst, key)
		}
	}
}

func sameSet(a, b map[*Block]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if !b[key] {
			return false
		}
	}
	return true
}
