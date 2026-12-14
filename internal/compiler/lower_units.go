package compiler

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
)

func (l *lowerer) functionUnit(node ast.Node, parent *lowerContext) *ir.Function {
	if fn := l.units[node]; fn != nil {
		return fn
	}

	var fn *ir.Function
	switch n := node.(type) {
	case *ast.FunctionDef:
		fi := l.info.Functions[n]
		scope := l.info.ScopeOf[n]
		fn = l.newUnit(parent.fn, ir.FunctionUnit, n.Name, fi.Qualname, n.Span(), scope, fi, false)
		l.units[node] = fn
		ctx := l.unitContextWithEntry(fn, scope)
		l.lowerStmts(ctx, n.Body)
		if ctx.block != nil {
			l.terminateReturn(ctx, nil)
		}
	case *ast.Lambda:
		fi := l.info.Functions[n]
		scope := l.info.ScopeOf[n]
		fn = l.newUnit(parent.fn, ir.LambdaUnit, "<lambda>", fi.Qualname, n.Span(), scope, fi, false)
		l.units[node] = fn
		ctx := l.unitContextWithEntry(fn, scope)
		value := l.lowerExpr(ctx, n.Body)
		l.terminateReturn(ctx, value)
	case *ast.ClassDef:
		info := l.info.Classes[n]
		scope := l.info.ScopeOf[n]
		fn = l.newUnit(parent.fn, ir.ClassBodyUnit, n.Name, info.Qualname, n.Span(), scope, nil, false)
		l.units[node] = fn
		ctx := l.unitContextWithEntry(fn, scope)
		l.lowerStmts(ctx, n.Body)
		if ctx.block != nil {
			l.terminateReturn(ctx, nil)
		}
	case *ast.ListComp, *ast.SetComp, *ast.DictComp, *ast.GeneratorExp:
		compExpr := node.(ast.Expr)
		scope := l.info.ScopeOf[node]
		label := comprehensionLabelOf(node)
		fn = l.newUnit(parent.fn, ir.ComprehensionUnit, label, fnQualname(scope), node.Span(), scope, nil, true)
		l.units[node] = fn
		fn.IsGenerator = isGeneratorComprehension(node)
		fn.IsAsync = anyAsyncComprehension(node) || (scope != nil && scope.HasAwait)
		if fn.IsGenerator && fn.IsAsync {
			fn.IsAsyncGenerator = true
		} else if fn.IsAsync {
			fn.IsCoroutine = true
		}
		ctx := l.unitContextWithEntry(fn, scope)
		l.lowerComprehensionUnit(ctx, compExpr)
	case *ast.TypeAlias:
		info := l.info.Annotations[n]
		scope := info.Scope
		fn = l.newUnit(parent.fn, ir.TypeAliasUnit, typeAliasLabel(n), fnQualname(scope), n.Span(), scope, nil, false)
		l.units[node] = fn
		ctx := l.unitContextWithEntry(fn, scope)
		value := l.lowerExpr(ctx, n.Value)
		l.terminateReturn(ctx, value)
	default:
		l.bug("unsupported function unit node %T", node)
	}
	return fn
}

func fnQualname(scope *semantic.Scope) string {
	if scope == nil {
		return ""
	}
	return scope.Qualname
}

func comprehensionLabelOf(node ast.Node) string {
	switch node.(type) {
	case *ast.ListComp:
		return "<listcomp>"
	case *ast.SetComp:
		return "<setcomp>"
	case *ast.DictComp:
		return "<dictcomp>"
	case *ast.GeneratorExp:
		return "<genexpr>"
	default:
		return "<comprehension>"
	}
}

func typeAliasLabel(n *ast.TypeAlias) string {
	if name, ok := n.Name.(*ast.Name); ok {
		return "<type alias " + name.ID + ">"
	}
	return "<type alias>"
}

func isGeneratorComprehension(node ast.Node) bool {
	_, ok := node.(*ast.GeneratorExp)
	return ok
}

func anyAsyncComprehension(node ast.Node) bool {
	var gens []*ast.Comprehension
	switch n := node.(type) {
	case *ast.ListComp:
		gens = n.Generators
	case *ast.SetComp:
		gens = n.Generators
	case *ast.DictComp:
		gens = n.Generators
	case *ast.GeneratorExp:
		gens = n.Generators
	}
	for _, gen := range gens {
		if gen.Async {
			return true
		}
	}
	return false
}

func (l *lowerer) lowerComprehensionExpr(ctx *lowerContext, node ast.Expr) *ir.Value {
	gens := comprehensionGens(node)
	first := l.lowerExpr(ctx, gens[0].Iter)
	// CPython evaluates the outermost iterable and calls iter() on it in the
	// enclosing scope, so a non-iterable argument raises when the comprehension
	// or generator expression is created, not on the first step. The hidden
	// parameter therefore receives an iterator. Async comprehensions keep the
	// raw iterable because their __aiter__ step is part of the async unit.
	if !gens[0].Async {
		getIter := l.emit(ctx, ir.OpGetIter, gens[0].Span())
		getIter.Args = []*ir.Value{first}
		first = l.resultFor(getIter, ir.DynType)
	}
	unit := l.functionUnit(node, ctx)
	cells := l.closureCells(unit, ctx)
	makeInstr := l.emit(ctx, ir.OpMakeFunction, node.Span())
	makeInstr.Func = unit
	makeInstr.Cells = cells
	fnValue := l.resultFor(makeInstr, ir.DynType)

	call := l.emit(ctx, ir.OpCall, node.Span())
	call.Args = []*ir.Value{fnValue}
	call.Call = []ir.CallArg{{Value: first, Kind: ir.PositionalArg}}
	result := l.resultFor(call, ir.DynType)
	// CPython implicitly awaits an asynchronous list/set/dict comprehension:
	// the hidden function is a coroutine and the enclosing expression consumes
	// its result. An async generator expression instead produces an async
	// generator object, which remains unsupported (P7.22).
	if _, isGenExp := node.(*ast.GeneratorExp); !isGenExp && anyAsyncComprehension(node) {
		awaitInstr := l.emit(ctx, ir.OpAwait, node.Span())
		awaitInstr.Args = []*ir.Value{result}
		result = l.resultFor(awaitInstr, ir.DynType)
	}
	return result
}

func comprehensionGens(node ast.Expr) []*ast.Comprehension {
	switch n := node.(type) {
	case *ast.ListComp:
		return n.Generators
	case *ast.SetComp:
		return n.Generators
	case *ast.DictComp:
		return n.Generators
	case *ast.GeneratorExp:
		return n.Generators
	default:
		return nil
	}
}

func (l *lowerer) lowerComprehensionUnit(ctx *lowerContext, node ast.Expr) {
	gens := comprehensionGens(node)
	hidden := l.comprehensionHiddenSlot(ctx.fn)
	if hidden == nil {
		l.bug("comprehension unit has no hidden first-iterable parameter")
	}

	var acc *ir.Value
	switch n := node.(type) {
	case *ast.ListComp:
		instr := l.emit(ctx, ir.OpBuildList, n.Span())
		acc = l.resultFor(instr, ir.DynType)
	case *ast.SetComp:
		instr := l.emit(ctx, ir.OpBuildSet, n.Span())
		acc = l.resultFor(instr, ir.DynType)
	case *ast.DictComp:
		instr := l.emit(ctx, ir.OpBuildMap, n.Span())
		acc = l.resultFor(instr, ir.DynType)
	}
	_ = acc

	l.lowerCompClauses(ctx, node, gens, 0, hidden)
	if ctx.block == nil {
		return
	}
	if _, ok := node.(*ast.GeneratorExp); ok {
		l.terminateReturn(ctx, nil)
		return
	}
	l.terminateReturn(ctx, acc)
}

func (l *lowerer) lowerCompClauses(ctx *lowerContext, node ast.Expr, gens []*ast.Comprehension, index int, hidden *ir.Slot) {
	if index == len(gens) {
		l.lowerCompBody(ctx, node)
		return
	}
	gen := gens[index]
	var iterator *ir.Value
	if index == 0 {
		load := l.emit(ctx, ir.OpLoadLocal, gen.Span())
		load.Slot = hidden
		iterable := l.resultFor(load, ir.DynType)
		if gen.Async {
			getIter := l.emit(ctx, ir.OpGetIter, gen.Span())
			getIter.Args = []*ir.Value{iterable}
			getIter.Async = gen.Async
			iterator = l.resultFor(getIter, ir.DynType)
		} else {
			// The hidden parameter already carries the eagerly created
			// iterator, matching CPython's outermost-iterable handling.
			iterator = iterable
		}
	} else {
		iterable := l.lowerExpr(ctx, gen.Iter)
		getIter := l.emit(ctx, ir.OpGetIter, gen.Span())
		getIter.Args = []*ir.Value{iterable}
		getIter.Async = gen.Async
		iterator = l.resultFor(getIter, ir.DynType)
	}

	loopBlock := l.newBlock(ctx, "comp.loop", gen.Span())
	bodyBlock := l.newBlock(ctx, "comp.body", gen.Span())
	afterBlock := l.newBlock(ctx, "comp.after", gen.Span())
	l.terminateJump(ctx, loopBlock, gen.Span())

	ctx.block = loopBlock
	next := l.emitResults(ctx, ir.OpIterNext, gen.Span(), ir.DynType, ir.BoolType)
	next[0].Def.Args = []*ir.Value{iterator}
	next[0].Def.Async = gen.Async
	l.terminateBranch(ctx, next[1], afterBlock, bodyBlock, gen.Span())

	ctx.block = bodyBlock
	l.lowerTarget(ctx, gen.Target, next[0], false)
	for _, cond := range gen.Ifs {
		value := l.lowerExpr(ctx, cond)
		truth := l.emitResult(ctx, ir.OpTruth, cond.Span(), ir.BoolType)
		truth.Def.Args = []*ir.Value{value}
		passBlock := l.newBlock(ctx, "comp.if", cond.Span())
		l.terminateBranch(ctx, truth, passBlock, loopBlock, cond.Span())
		ctx.block = passBlock
	}
	l.lowerCompClauses(ctx, node, gens, index+1, hidden)
	if ctx.block != nil {
		l.terminateJump(ctx, loopBlock, gen.Span())
	}
	ctx.block = afterBlock
}

func (l *lowerer) lowerCompBody(ctx *lowerContext, node ast.Expr) {
	switch n := node.(type) {
	case *ast.ListComp:
		value := l.lowerExpr(ctx, n.Elt)
		l.compAppend(ctx, ir.OpListAppend, value, n.Span())
	case *ast.SetComp:
		value := l.lowerExpr(ctx, n.Elt)
		l.compAppend(ctx, ir.OpSetAdd, value, n.Span())
	case *ast.DictComp:
		key := l.lowerExpr(ctx, n.Key)
		value := l.lowerExpr(ctx, n.Value)
		l.compMapSet(ctx, key, value, n.Span())
	case *ast.GeneratorExp:
		value := l.lowerExpr(ctx, n.Elt)
		instr := l.emit(ctx, ir.OpYield, n.Span())
		instr.Args = []*ir.Value{value}
		l.resultFor(instr, ir.DynType)
	}
}

// comprehension accumulator is found from the unit entry instruction.
func (l *lowerer) compAppend(ctx *lowerContext, op ir.Op, value *ir.Value, span source.Range) {
	acc := l.comprehensionAccumulator(ctx)
	instr := l.emit(ctx, op, span)
	instr.Args = []*ir.Value{acc, value}
}

func (l *lowerer) compMapSet(ctx *lowerContext, key, value *ir.Value, span source.Range) {
	acc := l.comprehensionAccumulator(ctx)
	instr := l.emit(ctx, ir.OpMapSet, span)
	instr.Args = []*ir.Value{acc, key, value}
}

func (l *lowerer) comprehensionAccumulator(ctx *lowerContext) *ir.Value {
	if len(ctx.fn.Entry.Instructions) == 0 {
		l.bug("comprehension entry has no accumulator")
	}
	instr := ctx.fn.Entry.Instructions[0]
	if len(instr.Results) == 0 {
		l.bug("comprehension accumulator instruction has no result")
	}
	return instr.Results[0]
}

func (l *lowerer) comprehensionHiddenSlot(fn *ir.Function) *ir.Slot {
	for _, slot := range fn.Params {
		if slot.Hidden {
			return slot
		}
	}
	return nil
}
