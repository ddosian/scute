package semantic

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/source"
)

// computeMROs performs a static C3 linearisation for classes whose bases all
// resolve to other classes in this module (or object). Classes with runtime
// bases are marked deferred; the runtime remains the final authority for MRO.
func (b *builder) computeMROs() {
	g := &classGraph{
		b:             b,
		byBinding:     make(map[*Binding]*ClassInfo),
		bases:         make(map[*ClassInfo][]baseRef),
		known:         make(map[*ClassInfo]bool),
		state:         make(map[*ClassInfo]int),
		linear:        make(map[*ClassInfo][]string),
		failed:        make(map[*ClassInfo]bool),
		reportedCycle: make(map[*ClassInfo]bool),
	}

	var classes []*ClassInfo
	for _, scope := range b.scopes {
		if scope.Kind != ClassScope {
			continue
		}
		def, ok := scope.Node.(*ast.ClassDef)
		if !ok {
			continue
		}
		info := b.info.Classes[def]
		if info == nil {
			continue
		}
		classes = append(classes, info)
		if binding := definingBinding(info.Scope, info.Name); binding != nil {
			g.byBinding[binding] = info
		}
	}

	for _, info := range classes {
		g.bases[info], g.known[info] = g.directBases(info)
	}
	g.detectCycles(classes)
	for _, info := range classes {
		if !g.known[info] || g.failed[info] {
			info.MRODeferred = true
			continue
		}
		mro, ok := g.linearize(info)
		if !ok {
			info.MRODeferred = true
			continue
		}
		info.MRO = mro
	}
}

type classGraph struct {
	b             *builder
	byBinding     map[*Binding]*ClassInfo
	bases         map[*ClassInfo][]baseRef
	known         map[*ClassInfo]bool
	state         map[*ClassInfo]int // 1 visiting, 2 done
	linear        map[*ClassInfo][]string
	failed        map[*ClassInfo]bool
	reportedCycle map[*ClassInfo]bool
}

type baseRef struct {
	class  *ClassInfo
	object bool
}

// definingBinding finds the binding that names a class, skipping an annotation
// scope created for PEP 695 type parameters.
func definingBinding(scope *Scope, name string) *Binding {
	for parent := scope.Parent; parent != nil; parent = parent.Parent {
		if binding := parent.Bindings[name]; binding != nil {
			return binding
		}
		if parent.Kind != AnnotationScope {
			return nil
		}
	}
	return nil
}

// directBases resolves a class's base expressions. A false result means the
// hierarchy depends on runtime values or cannot be proven statically.
func (g *classGraph) directBases(info *ClassInfo) ([]baseRef, bool) {
	var out []baseRef
	seen := make(map[string]source.Range)
	for _, expr := range info.Bases {
		name, ok := expr.(*ast.Name)
		if !ok {
			return nil, false
		}
		if occurrence := g.b.info.Names[name]; occurrence != nil && occurrence.Binding != nil {
			binding := occurrence.Binding
			if binding.Kind == ClassBinding && len(binding.Defs) == 1 {
				if base := g.byBinding[binding]; base != nil {
					// A class used before its definition would fail at run time.
					if base.Node.Span().Start >= info.Node.Span().Start {
						return nil, false
					}
					if _, duplicate := seen[base.Qualname]; duplicate {
						g.b.errorf(name.Span(), CodeDuplicateBase,
							"duplicate base class %q", base.Name)
						return nil, false
					}
					seen[base.Qualname] = name.Span()
					out = append(out, baseRef{class: base})
					continue
				}
			}
		}
		if name.ID == "object" {
			out = append(out, baseRef{object: true})
			continue
		}
		return nil, false
	}
	return out, true
}

// detectCycles reports inheritance cycles independently of source order so a
// cycle is diagnosed even when the runtime would fail while creating a class.
func (g *classGraph) detectCycles(classes []*ClassInfo) {
	colors := make(map[*ClassInfo]int)
	var visit func(*ClassInfo)
	visit = func(info *ClassInfo) {
		colors[info] = 1
		for _, expr := range info.Bases {
			name, ok := expr.(*ast.Name)
			if !ok {
				continue
			}
			occurrence := g.b.info.Names[name]
			if occurrence == nil || occurrence.Binding == nil || len(occurrence.Binding.Defs) != 1 {
				continue
			}
			base := g.byBinding[occurrence.Binding]
			if base == nil {
				continue
			}
			switch colors[base] {
			case 1:
				if !g.reportedCycle[base] {
					g.b.errorf(info.Node.Span(), CodeInheritanceCycle,
						"inheritance cycle involving %q", base.Name)
					g.reportedCycle[base] = true
				}
				g.failed[base] = true
				g.failed[info] = true
			case 0:
				visit(base)
				if g.failed[base] {
					g.failed[info] = true
				}
			}
		}
		colors[info] = 2
	}
	for _, info := range classes {
		if colors[info] == 0 {
			visit(info)
		}
	}
}

func (g *classGraph) linearize(info *ClassInfo) ([]string, bool) {
	switch g.state[info] {
	case 1:
		if !g.reportedCycle[info] {
			g.b.errorf(info.Node.Span(), CodeInheritanceCycle,
				"inheritance cycle involving %q", info.Name)
			g.reportedCycle[info] = true
		}
		g.failed[info] = true
		return nil, false
	case 2:
		return g.linear[info], !g.failed[info]
	}
	g.state[info] = 1

	bases := g.bases[info]
	if len(bases) == 0 {
		g.state[info] = 2
		g.linear[info] = []string{info.Qualname, "object"}
		return g.linear[info], true
	}

	sequences := make([][]string, 0, len(bases)+2)
	sequences = append(sequences, []string{info.Qualname})
	direct := make([]string, 0, len(bases))
	for _, base := range bases {
		if base.object {
			sequences = append(sequences, []string{"object"})
			direct = append(direct, "object")
			continue
		}
		if !g.known[base.class] || g.failed[base.class] {
			g.failed[info] = true
			g.state[info] = 2
			return nil, false
		}
		mro, ok := g.linearize(base.class)
		if !ok {
			g.failed[info] = true
			g.state[info] = 2
			return nil, false
		}
		sequences = append(sequences, mro)
		direct = append(direct, base.class.Qualname)
	}
	sequences = append(sequences, direct)

	merged, ok := mergeC3(sequences)
	if !ok {
		g.b.errorf(info.Node.Span(), CodeMROConflict,
			"cannot create a consistent method resolution order (MRO) for class %q", info.Name)
		g.failed[info] = true
		g.state[info] = 2
		return nil, false
	}
	g.state[info] = 2
	g.linear[info] = merged
	return merged, true
}

// mergeC3 merges C3 sequences. It returns false when no consistent
// linearisation exists.
func mergeC3(sequences [][]string) ([]string, bool) {
	var out []string
	for {
		// Drop exhausted sequences.
		kept := sequences[:0]
		for _, seq := range sequences {
			if len(seq) > 0 {
				kept = append(kept, seq)
			}
		}
		sequences = kept
		if len(sequences) == 0 {
			return out, true
		}

		candidate := ""
		found := false
		for _, seq := range sequences {
			head := seq[0]
			inTail := false
			for _, other := range sequences {
				for _, item := range other[1:] {
					if item == head {
						inTail = true
						break
					}
				}
				if inTail {
					break
				}
			}
			if !inTail {
				candidate = head
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
		out = append(out, candidate)
		for i, seq := range sequences {
			if len(seq) > 0 && seq[0] == candidate {
				sequences[i] = seq[1:]
			}
		}
	}
}
