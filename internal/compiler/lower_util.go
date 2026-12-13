package compiler

import (
	"sort"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/semantic"
)

func (l *lowerer) closureCells(child *ir.Function, ctx *lowerContext) []ir.ClosureCell {
	var cells []ir.ClosureCell
	ss := l.slots[ctx.scope]
	for _, slot := range child.Slots {
		if slot.Kind != ir.FreeSlot {
			continue
		}
		name := slot.Name
		var parentSlot *ir.Slot
		if ss != nil {
			if binding := ctx.scope.Bindings[name]; binding != nil {
				parentSlot = ss.binding[binding]
			}
			if parentSlot == nil {
				parentSlot = ss.free[name]
			}
		}
		if parentSlot == nil {
			l.bug("no closure slot for %q in %s", name, ctx.fn.Qualname)
		}
		if parentSlot.Kind != ir.CellSlot && parentSlot.Kind != ir.FreeSlot {
			l.bug("closure slot for %q is %s", name, parentSlot.Kind)
		}
		cells = append(cells, ir.ClosureCell{Name: name, Slot: parentSlot})
	}
	return cells
}

func irParamKind(kind semantic.ParamKind) ir.ParamKind {
	switch kind {
	case semantic.PositionalOnlyParam:
		return ir.PositionalOnlyParam
	case semantic.PositionalParam:
		return ir.PositionalParam
	case semantic.VarArgParam:
		return ir.VarArgParam
	case semantic.KeywordOnlyParam:
		return ir.KeywordOnlyParam
	case semantic.KwArgParam:
		return ir.KwArgParam
	default:
		return ir.NoParam
	}
}

func nodeOf(scope *semantic.Scope) ast.Node {
	if scope == nil {
		return nil
	}
	return scope.Node
}

func sortedNameKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for name := range m {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
