package optimizer

import "github.com/ddosian/scute/internal/ir"

type loopGraph struct {
	fn        *ir.Function
	preds     map[*ir.Block][]*ir.Block
	reachable map[*ir.Block]bool
	dom       map[*ir.Block]map[*ir.Block]bool
}

func buildLoopGraph(fn *ir.Function) *loopGraph {
	g := &loopGraph{
		fn:        fn,
		preds:     make(map[*ir.Block][]*ir.Block, len(fn.Blocks)),
		reachable: make(map[*ir.Block]bool, len(fn.Blocks)),
	}
	for _, block := range fn.Blocks {
		if block == nil {
			continue
		}
		// Record handler edges as predecessors too: they are real CFG entries
		// for dominance and loop-entry analysis.
		for _, region := range block.ExceptionRegions {
			if region != nil && region.Handler != nil {
				g.preds[region.Handler] = append(g.preds[region.Handler], block)
			}
		}
		for _, next := range successors(block) {
			if next != nil {
				g.preds[next] = append(g.preds[next], block)
			}
		}
	}
	if fn.Entry != nil {
		queue := []*ir.Block{fn.Entry}
		g.reachable[fn.Entry] = true
		for len(queue) > 0 {
			block := queue[0]
			queue = queue[1:]
			for _, next := range successors(block) {
				if next != nil && !g.reachable[next] {
					g.reachable[next] = true
					queue = append(queue, next)
				}
			}
			for _, region := range block.ExceptionRegions {
				if region != nil && region.Handler != nil && !g.reachable[region.Handler] {
					g.reachable[region.Handler] = true
					queue = append(queue, region.Handler)
				}
			}
		}
	}

	g.dom = make(map[*ir.Block]map[*ir.Block]bool, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block == nil || !g.reachable[block] {
			continue
		}
		set := make(map[*ir.Block]bool)
		if block == fn.Entry {
			set[block] = true
		} else {
			for _, candidate := range fn.Blocks {
				if g.reachable[candidate] {
					set[candidate] = true
				}
			}
		}
		g.dom[block] = set
	}
	for {
		changed := false
		for _, block := range fn.Blocks {
			if block == nil || !g.reachable[block] || block == fn.Entry {
				continue
			}
			var next map[*ir.Block]bool
			for _, pred := range g.preds[block] {
				if !g.reachable[pred] {
					continue
				}
				if next == nil {
					next = cloneLoopSet(g.dom[pred])
				} else {
					intersectLoopSet(next, g.dom[pred])
				}
			}
			if next == nil {
				next = make(map[*ir.Block]bool)
			}
			next[block] = true
			if !sameLoopSet(next, g.dom[block]) {
				g.dom[block] = next
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return g
}

func cloneLoopSet(in map[*ir.Block]bool) map[*ir.Block]bool {
	out := make(map[*ir.Block]bool, len(in))
	for key := range in {
		out[key] = true
	}
	return out
}

func intersectLoopSet(dst, other map[*ir.Block]bool) {
	for key := range dst {
		if !other[key] {
			delete(dst, key)
		}
	}
}

func sameLoopSet(a, b map[*ir.Block]bool) bool {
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

func (g *loopGraph) dominates(block, dominator *ir.Block) bool {
	if block == nil || dominator == nil {
		return false
	}
	return g.dom[block][dominator]
}

func (g *loopGraph) backEdgesTo(header *ir.Block) []*ir.Block {
	seen := make(map[*ir.Block]bool)
	var backedges []*ir.Block
	for _, pred := range g.preds[header] {
		if pred == nil || seen[pred] || !g.reachable[pred] {
			continue
		}
		if g.dominates(pred, header) {
			seen[pred] = true
			backedges = append(backedges, pred)
		}
	}
	return backedges
}

func naturalLoopNodes(header *ir.Block, backedges []*ir.Block, preds map[*ir.Block][]*ir.Block) map[*ir.Block]bool {
	loop := map[*ir.Block]bool{header: true}
	stack := make([]*ir.Block, 0, len(backedges))
	for _, source := range backedges {
		if !loop[source] {
			loop[source] = true
			stack = append(stack, source)
		}
	}
	for len(stack) > 0 {
		block := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, pred := range preds[block] {
			if pred == nil || loop[pred] {
				continue
			}
			loop[pred] = true
			stack = append(stack, pred)
		}
	}
	return loop
}

func (g *loopGraph) headerDominatesLoop(header *ir.Block, loop map[*ir.Block]bool) bool {
	for block := range loop {
		if !g.dominates(block, header) {
			return false
		}
	}
	return true
}
