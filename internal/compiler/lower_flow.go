package compiler

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/source"
)

func (l *lowerer) lowerWith(ctx *lowerContext, n *ast.With) {
	type enteredItem struct {
		manager *ir.Value
		exit    *ir.Value
	}
	var entered []enteredItem
	for _, item := range n.Items {
		contextValue := l.lowerExpr(ctx, item.Context)
		values := l.emitResults(ctx, ir.OpWithEnter, item.Span(), ir.DynType, ir.DynType, ir.DynType)
		instr := values[0].Def
		instr.Args = []*ir.Value{contextValue}
		instr.Async = n.Async
		entered = append(entered, enteredItem{manager: values[0], exit: values[1]})
		if item.OptionalVars != nil {
			l.lowerTarget(ctx, item.OptionalVars, values[2], false)
		}
	}

	handler := l.newBlock(ctx, "with.handler", n.Span())
	region := &ir.ExceptionRegion{ID: l.nextRegion, Handler: handler, Span: n.Span()}
	l.nextRegion++
	ctx.fn.Regions = append(ctx.fn.Regions, region)

	savedRegions := ctx.regions
	ctx.regions = append(append([]*ir.ExceptionRegion(nil), ctx.regions...), region)
	bodyBlock := l.newBlock(ctx, "with.body", n.Span())
	entryBlock := ctx.block
	ctx.block = entryBlock
	l.terminateJump(ctx, bodyBlock, n.Span())
	ctx.block = bodyBlock
	for _, item := range entered {
		ctx.cleanups = append(ctx.cleanups, cleanup{kind: cleanupWith, manager: item.manager, exit: item.exit, span: n.Span()})
	}
	l.lowerStmts(ctx, n.Body)
	ctx.cleanups = ctx.cleanups[:len(ctx.cleanups)-len(entered)]
	ctx.regions = savedRegions
	bodyEnd := ctx.block

	after := l.newBlock(ctx, "with.after", n.Span())
	if bodyEnd != nil {
		ctx.block = bodyEnd
		none := l.none(ctx, n.Span())
		for i := len(entered) - 1; i >= 0; i-- {
			exit := l.emit(ctx, ir.OpWithExit, n.Span())
			exit.Args = []*ir.Value{entered[i].manager, entered[i].exit, none}
			exit.Async = n.Async
			l.resultFor(exit, ir.BoolType)
		}
		l.terminateJump(ctx, after, n.Span())
	}

	ctx.block = handler
	caught := l.emitResult(ctx, ir.OpCatch, n.Span(), ir.DynType)
	suppression := l.tempSlot(ctx.fn, ".with.suppress", ir.BoolType, n.Span())
	l.storeLocal(ctx, suppression, l.boolConst(ctx, false, n.Span()), n.Span())
	for i := len(entered) - 1; i >= 0; i-- {
		exit := l.emit(ctx, ir.OpWithExit, n.Span())
		exit.Args = []*ir.Value{entered[i].manager, entered[i].exit, caught}
		exit.Async = n.Async
		result := l.resultFor(exit, ir.BoolType)
		setBlock := l.newBlock(ctx, "with.suppressed", n.Span())
		nextBlock := l.newBlock(ctx, "with.exit.next", n.Span())
		l.terminateBranch(ctx, result, setBlock, nextBlock, n.Span())
		ctx.block = setBlock
		l.storeLocal(ctx, suppression, l.boolConst(ctx, true, n.Span()), n.Span())
		l.terminateJump(ctx, nextBlock, n.Span())
		ctx.block = nextBlock
	}
	suppressInstr := l.emit(ctx, ir.OpLoadLocal, n.Span())
	suppressInstr.Slot = suppression
	suppress := l.resultFor(suppressInstr, suppression.Type)
	suppressBlock := l.newBlock(ctx, "with.suppress", n.Span())
	reraiseBlock := l.newBlock(ctx, "with.reraise", n.Span())
	l.terminateBranch(ctx, suppress, suppressBlock, reraiseBlock, n.Span())
	ctx.block = suppressBlock
	l.terminateJump(ctx, after, n.Span())
	ctx.block = reraiseBlock
	l.terminateRaise(ctx, nil, nil, n.Span(), true)

	ctx.block = after
}

func (l *lowerer) lowerTry(ctx *lowerContext, n *ast.Try) {
	after := l.newBlock(ctx, "try.after", n.Span())
	handlerBlock := l.newBlock(ctx, "try.handler", n.Span())
	var finallyBlock, finallyHandler *ir.Block
	var finallyRegion *ir.ExceptionRegion
	var reasonSlot, excSlot *ir.Slot
	if n.Finally != nil {
		finallyBlock = l.newBlock(ctx, "try.finally", n.Span())
		reasonSlot = l.tempSlot(ctx.fn, ".try.reason", ir.IntType, n.Span())
		excSlot = l.tempSlot(ctx.fn, ".try.exc", ir.DynType, n.Span())
		finallyHandler = l.newBlock(ctx, "try.finally.handler", n.Span())
		finallyRegion = &ir.ExceptionRegion{ID: l.nextRegion, Handler: finallyHandler, Span: n.Span()}
		l.nextRegion++
		ctx.fn.Regions = append(ctx.fn.Regions, finallyRegion)
	}

	region := &ir.ExceptionRegion{ID: l.nextRegion, Handler: handlerBlock, Span: n.Span()}
	l.nextRegion++
	ctx.fn.Regions = append(ctx.fn.Regions, region)
	savedRegions := ctx.regions
	ctx.regions = append(append([]*ir.ExceptionRegion(nil), ctx.regions...), region)
	bodyBlock := l.newBlock(ctx, "try.body", n.Span())
	entryBlock := ctx.block
	ctx.block = entryBlock
	l.terminateJump(ctx, bodyBlock, n.Span())
	ctx.block = bodyBlock
	if finallyBlock != nil {
		ctx.cleanups = append(ctx.cleanups, cleanup{kind: cleanupFinally, body: n.Finally, span: n.Span()})
	}
	l.lowerStmts(ctx, n.Body)
	ctx.regions = savedRegions
	bodyEnd := ctx.block

	// Except handlers and the else suite run outside the except-matching region
	// but inside the finally region: an exception raised there still runs the
	// finally suite before propagating.
	handlerRegions := savedRegions
	if finallyRegion != nil {
		handlerRegions = append(append([]*ir.ExceptionRegion(nil), savedRegions...), finallyRegion)
		handlerBlock.ExceptionRegions = append(handlerBlock.ExceptionRegions, finallyRegion)
	}

	if bodyEnd != nil {
		ctx.regions = handlerRegions
		ctx.block = bodyEnd
		if len(n.Else) > 0 {
			elseBlock := l.newBlock(ctx, "try.else", n.Span())
			l.terminateJump(ctx, elseBlock, n.Span())
			ctx.block = elseBlock
			l.lowerStmts(ctx, n.Else)
		}
		if ctx.block != nil {
			if finallyBlock != nil {
				l.storeLocal(ctx, reasonSlot, l.intConst(ctx, 0, n.Span()), n.Span())
				l.terminateJump(ctx, finallyBlock, n.Span())
			} else {
				l.terminateJump(ctx, after, n.Span())
			}
		}
	}

	ctx.regions = handlerRegions
	ctx.block = handlerBlock
	caught := l.emitResult(ctx, ir.OpCatch, n.Span(), ir.DynType)
	if n.Star {
		l.lowerTryStarHandlers(ctx, n, caught, handlerBlock, after, finallyBlock, reasonSlot)
	} else {
		nextHandler := handlerBlock
		for i, handler := range n.Handlers {
			if i > 0 {
				ctx.block = nextHandler
			}
			matchBody := l.newBlock(ctx, "except.body", handler.Span())
			noMatch := l.newBlock(ctx, "except.next", handler.Span())
			if handler.Type == nil {
				l.terminateJump(ctx, matchBody, handler.Span())
			} else {
				typeValue := l.lowerExpr(ctx, handler.Type)
				instr := l.emit(ctx, ir.OpMatchException, handler.Span())
				instr.Args = []*ir.Value{caught, typeValue}
				instr.Blocks = []*ir.Block{matchBody, noMatch}
				ctx.block = nil
			}
			ctx.block = matchBody
			if handler.Name != "" {
				l.storeByName(ctx, handler.Name, caught, handler.Span())
			}
			l.lowerStmts(ctx, handler.Body)
			if ctx.block != nil {
				if finallyBlock != nil {
					l.storeLocal(ctx, reasonSlot, l.intConst(ctx, 0, handler.Span()), handler.Span())
					l.terminateJump(ctx, finallyBlock, handler.Span())
				} else {
					l.terminateJump(ctx, after, handler.Span())
				}
			}
			nextHandler = noMatch
		}

		ctx.block = nextHandler
		if finallyBlock != nil {
			l.storeLocal(ctx, excSlot, caught, n.Span())
			l.storeLocal(ctx, reasonSlot, l.intConst(ctx, 1, n.Span()), n.Span())
			l.terminateJump(ctx, finallyBlock, n.Span())
		} else {
			l.terminateRaise(ctx, nil, nil, n.Span(), true)
		}
	}

	if finallyBlock != nil {
		ctx.regions = savedRegions
		ctx.block = finallyHandler
		thrown := l.emitResult(ctx, ir.OpCatch, n.Span(), ir.DynType)
		l.storeLocal(ctx, excSlot, thrown, n.Span())
		l.storeLocal(ctx, reasonSlot, l.intConst(ctx, 1, n.Span()), n.Span())
		l.terminateJump(ctx, finallyBlock, n.Span())

		ctx.cleanups = ctx.cleanups[:len(ctx.cleanups)-1]
		ctx.block = finallyBlock
		l.lowerStmts(ctx, n.Finally)
		if ctx.block != nil {
			reasonInstr := l.emit(ctx, ir.OpLoadLocal, n.Span())
			reasonInstr.Slot = reasonSlot
			reason := l.resultFor(reasonInstr, reasonSlot.Type)
			zero := l.intConst(ctx, 0, n.Span())
			cmp := l.emit(ctx, ir.OpCompare, n.Span())
			cmp.Args = []*ir.Value{reason, zero}
			cmp.Int = int(ir.CompareEq)
			cmpValue := l.resultFor(cmp, ir.BoolType)
			normalBlock := l.newBlock(ctx, "finally.normal", n.Span())
			excBlock := l.newBlock(ctx, "finally.exc", n.Span())
			l.terminateBranch(ctx, cmpValue, normalBlock, excBlock, n.Span())
			ctx.block = normalBlock
			l.terminateJump(ctx, after, n.Span())
			ctx.block = excBlock
			exc := l.emit(ctx, ir.OpLoadLocal, n.Span())
			exc.Slot = excSlot
			value := l.resultFor(exc, ir.DynType)
			l.terminateRaise(ctx, value, nil, n.Span(), false)
		}
	}
	ctx.block = after
}

func (l *lowerer) lowerTryStarHandlers(ctx *lowerContext, n *ast.Try, caught *ir.Value, handlerBlock, after, finallyBlock *ir.Block, reasonSlot *ir.Slot) {
	groupSlot := l.tempSlot(ctx.fn, ".try.group", ir.DynType, n.Span())
	l.storeLocal(ctx, groupSlot, caught, n.Span())
	current := handlerBlock
	for _, handler := range n.Handlers {
		ctx.block = current
		group := l.emitResult(ctx, ir.OpLoadLocal, handler.Span(), ir.DynType)
		group.Def.Slot = groupSlot
		typeValue := l.lowerExpr(ctx, handler.Type)
		split := l.emitResults(ctx, ir.OpSplitExceptionGroup, handler.Span(), ir.DynType, ir.DynType)
		split[0].Def.Args = []*ir.Value{group, typeValue}
		matched, rest := split[0], split[1]
		l.storeLocal(ctx, groupSlot, rest, handler.Span())

		matchBody := l.newBlock(ctx, "except.body", handler.Span())
		nextBlock := l.newBlock(ctx, "except.next", handler.Span())
		truth := l.emitResult(ctx, ir.OpTruth, handler.Span(), ir.BoolType)
		truth.Def.Args = []*ir.Value{matched}
		l.terminateBranch(ctx, truth, matchBody, nextBlock, handler.Span())

		ctx.block = matchBody
		if handler.Name != "" {
			l.storeByName(ctx, handler.Name, matched, handler.Span())
		}
		l.lowerStmts(ctx, handler.Body)
		if ctx.block != nil {
			l.terminateJump(ctx, nextBlock, handler.Span())
		}
		current = nextBlock
	}

	ctx.block = current
	group := l.emitResult(ctx, ir.OpLoadLocal, n.Span(), ir.DynType)
	group.Def.Slot = groupSlot
	truth := l.emitResult(ctx, ir.OpTruth, n.Span(), ir.BoolType)
	truth.Def.Args = []*ir.Value{group}
	raiseBlock := l.newBlock(ctx, "except.group", n.Span())
	doneBlock := after
	if finallyBlock != nil {
		doneBlock = l.newBlock(ctx, "except.group.done", n.Span())
	}
	l.terminateBranch(ctx, truth, raiseBlock, doneBlock, n.Span())
	ctx.block = raiseBlock
	l.terminateRaise(ctx, group, nil, n.Span(), false)
	ctx.block = doneBlock
	if finallyBlock != nil {
		l.storeLocal(ctx, reasonSlot, l.intConst(ctx, 0, n.Span()), n.Span())
		l.terminateJump(ctx, finallyBlock, n.Span())
	}
	ctx.block = after
}

func (l *lowerer) returnWithCleanup(ctx *lowerContext, value *ir.Value, span source.Range) {
	if !l.emitCleanups(ctx, 0) {
		return
	}
	l.terminateReturn(ctx, value)
}

func (l *lowerer) transferWithCleanup(ctx *lowerContext, target *ir.Block, cleanupLen int, span source.Range) {
	if !l.emitCleanups(ctx, cleanupLen) {
		return
	}
	l.terminateJump(ctx, target, span)
}

// emitCleanups emits active finally/with cleanup actions from innermost to
// outermost, stopping before cleanupLen. It returns false when a cleanup
// terminated the current block.
func (l *lowerer) emitCleanups(ctx *lowerContext, cleanupLen int) bool {
	for i := len(ctx.cleanups) - 1; i >= cleanupLen; i-- {
		action := ctx.cleanups[i]
		saved := ctx.cleanups
		ctx.cleanups = ctx.cleanups[:i]
		switch action.kind {
		case cleanupWith:
			none := l.none(ctx, action.span)
			exit := l.emit(ctx, ir.OpWithExit, action.span)
			exit.Args = []*ir.Value{action.manager, action.exit, none}
			l.resultFor(exit, ir.BoolType)
		case cleanupFinally:
			l.lowerStmts(ctx, action.body)
		}
		ctx.cleanups = saved
		if ctx.block == nil {
			return false
		}
	}
	return true
}
