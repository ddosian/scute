package compiler

import (
	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/source"
)

type withEnteredItem struct {
	manager *ir.Value
	exit    *ir.Value
}

// lowerWith emits a with statement. Every context manager is entered
// left-to-right. The block that enters item i is protected by a handler that
// calls the exits of items 0..i-1, so a failing expression, hook lookup or
// __enter__ still runs the exits of the managers that were already entered.
// The target binding and the body run under the handler for the last item,
// which calls every exit in reverse order and suppresses the pending exception
// when one of them returns a truthy value.
//
// Handlers use a current-exception slot: an exit that suppresses replaces the
// slot with None, so outer exits receive (None, None, None), matching CPython's
// ordering for multiple managers. The transfer sites for return/break/continue
// emit the same exits through the cleanup stack.
func (l *lowerer) lowerWith(ctx *lowerContext, n *ast.With) {
	base := append([]*ir.ExceptionRegion(nil), ctx.regions...)
	after := l.newBlock(ctx, "with.after", n.Span())
	after.ExceptionRegions = append([]*ir.ExceptionRegion(nil), base...)

	var entered []withEnteredItem
	var bodyRegion *ir.ExceptionRegion
	for _, item := range n.Items {
		contextValue := l.lowerExpr(ctx, item.Context)
		values := l.emitResults(ctx, ir.OpWithEnter, item.Span(), ir.DynType, ir.DynType, ir.DynType)
		instr := values[0].Def
		instr.Args = []*ir.Value{contextValue}
		instr.Async = n.Async
		entered = append(entered, withEnteredItem{manager: values[0], exit: values[1]})

		handler := l.newBlock(ctx, "with.handler", n.Span())
		handler.ExceptionRegions = append([]*ir.ExceptionRegion(nil), base...)
		region := &ir.ExceptionRegion{ID: l.nextRegion, Handler: handler, Span: n.Span()}
		l.nextRegion++
		ctx.fn.Regions = append(ctx.fn.Regions, region)
		bodyRegion = region

		l.emitWithHandler(ctx, base, handler, entered, n, after)

		entryEnd := ctx.block
		if entryEnd == nil {
			l.bug("with entry terminated before its body")
		}
		next := l.newBlock(ctx, "with.entered", n.Span())
		next.ExceptionRegions = append(append([]*ir.ExceptionRegion(nil), base...), region)
		ctx.block = entryEnd
		l.terminateJump(ctx, next, item.Span())
		ctx.block = next
		ctx.regions = next.ExceptionRegions
		if item.OptionalVars != nil {
			l.lowerTarget(ctx, item.OptionalVars, values[2], false)
		}
	}

	for _, item := range entered {
		ctx.cleanups = append(ctx.cleanups, cleanup{
			kind:    cleanupWith,
			manager: item.manager,
			exit:    item.exit,
			async:   n.Async,
			span:    n.Span(),
			regions: []*ir.ExceptionRegion{bodyRegion},
		})
	}
	l.lowerStmts(ctx, n.Body)
	ctx.cleanups = ctx.cleanups[:len(ctx.cleanups)-len(entered)]
	ctx.regions = base
	bodyEnd := ctx.block

	if bodyEnd != nil {
		exitBlock := l.newBlock(ctx, "with.exit", n.Span())
		exitBlock.ExceptionRegions = append([]*ir.ExceptionRegion(nil), base...)
		ctx.block = bodyEnd
		l.terminateJump(ctx, exitBlock, n.Span())
		ctx.block = exitBlock
		none := l.none(ctx, n.Span())
		for i := len(entered) - 1; i >= 0; i-- {
			exit := l.emit(ctx, ir.OpWithExit, n.Span())
			exit.Args = []*ir.Value{entered[i].manager, entered[i].exit, none}
			exit.Async = n.Async
			l.resultFor(exit, ir.BoolType)
		}
		l.terminateJump(ctx, after, n.Span())
	}

	ctx.regions = base
	ctx.block = after
}

// emitWithHandler fills a with handler. It catches the pending exception, calls
// the active exits from innermost to outermost, clears the exception as soon as
// one suppresses it, and finally either resumes after the statement or
// re-raises the remaining exception.
func (l *lowerer) emitWithHandler(ctx *lowerContext, base []*ir.ExceptionRegion, handler *ir.Block, entered []withEnteredItem, n *ast.With, after *ir.Block) {
	savedBlock := ctx.block
	savedRegions := ctx.regions
	ctx.block = handler
	ctx.regions = base

	caught := l.emitResult(ctx, ir.OpCatch, n.Span(), ir.DynType)
	excSlot := l.tempSlot(ctx.fn, ".with.exc", ir.DynType, n.Span())
	l.storeLocal(ctx, excSlot, caught, n.Span())

	// An exception raised by an exit hook replaces the in-flight exception.
	// This implicit region removes the escape entry and the with handler's
	// handled-state entry before re-raising, so an outer handler starts from the
	// state that surrounded the statement.
	escapeHandler := l.newBlock(ctx, "with.escape", n.Span())
	escapeHandler.ExceptionRegions = append([]*ir.ExceptionRegion(nil), base...)
	escapeRegion := &ir.ExceptionRegion{ID: l.nextRegion, Handler: escapeHandler, Span: n.Span()}
	l.nextRegion++
	ctx.fn.Regions = append(ctx.fn.Regions, escapeRegion)
	escapeBlock := ctx.block
	escapeRegions := ctx.regions
	ctx.block = escapeHandler
	ctx.regions = base
	escaped := l.emitResult(ctx, ir.OpCatch, n.Span(), ir.DynType)
	l.emit(ctx, ir.OpPopExcept, n.Span())
	l.emit(ctx, ir.OpPopExcept, n.Span())
	l.terminateRaise(ctx, escaped, nil, n.Span(), true)
	ctx.block = escapeBlock
	ctx.regions = escapeRegions

	ctx.regions = append(append([]*ir.ExceptionRegion(nil), base...), escapeRegion)
	for i := len(entered) - 1; i >= 0; i-- {
		exc := l.emitResult(ctx, ir.OpLoadLocal, n.Span(), ir.DynType)
		exc.Def.Slot = excSlot
		exit := l.emit(ctx, ir.OpWithExit, n.Span())
		exit.Args = []*ir.Value{entered[i].manager, entered[i].exit, exc}
		exit.Async = n.Async
		result := l.resultFor(exit, ir.BoolType)
		setBlock := l.newBlock(ctx, "with.suppressed", n.Span())
		nextBlock := l.newBlock(ctx, "with.exit.next", n.Span())
		l.terminateBranch(ctx, result, setBlock, nextBlock, n.Span())
		ctx.block = setBlock
		l.storeLocal(ctx, excSlot, l.none(ctx, n.Span()), n.Span())
		l.terminateJump(ctx, nextBlock, n.Span())
		ctx.block = nextBlock
	}
	exc := l.emitResult(ctx, ir.OpLoadLocal, n.Span(), ir.DynType)
	exc.Def.Slot = excSlot
	none := l.none(ctx, n.Span())
	cmp := l.emit(ctx, ir.OpCompare, n.Span())
	cmp.Args = []*ir.Value{exc, none}
	cmp.Int = int(ir.CompareIs)
	suppress := l.resultFor(cmp, ir.BoolType)
	suppressBlock := l.newBlock(ctx, "with.suppress", n.Span())
	reraiseBlock := l.newBlock(ctx, "with.reraise", n.Span())
	l.terminateBranch(ctx, suppress, suppressBlock, reraiseBlock, n.Span())
	ctx.block = suppressBlock
	l.emit(ctx, ir.OpPopExcept, n.Span())
	l.terminateJump(ctx, after, n.Span())
	ctx.block = reraiseBlock
	l.terminateRaise(ctx, nil, nil, n.Span(), true)

	ctx.block = savedBlock
	ctx.regions = savedRegions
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
		ctx.cleanups = append(ctx.cleanups, cleanup{
			kind:    cleanupFinally,
			body:    n.Finally,
			span:    n.Span(),
			regions: []*ir.ExceptionRegion{region, finallyRegion},
		})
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
			// `except E as name` unbinds name on every exit path, and handler
			// bodies always leave the caught exception's handled-state entry:
			// CATCH pushed it, so the normal path, transfers and the escape
			// region each pop it exactly once.
			cleanupLen := len(ctx.cleanups)
			if handler.Name != "" {
				ctx.cleanups = append(ctx.cleanups, cleanup{
					kind: cleanupExceptName,
					name: handler.Name,
					span: handler.Span(),
				})
			}
			ctx.cleanups = append(ctx.cleanups, cleanup{
				kind: cleanupExceptState,
				pops: 1,
				span: handler.Span(),
			})
			bodyRegion := l.exceptEscapeRegion(ctx, handler.Name, 1, handler.Span(), handlerRegions)
			ctx.regions = append(append([]*ir.ExceptionRegion(nil), handlerRegions...), bodyRegion)
			// matchBody was created before the region existed; update its
			// protection so the first body statement is covered too.
			matchBody.ExceptionRegions = append([]*ir.ExceptionRegion(nil), ctx.regions...)
			ctx.excepts = append(ctx.excepts, caught)
			l.lowerStmts(ctx, handler.Body)
			ctx.excepts = ctx.excepts[:len(ctx.excepts)-1]
			ctx.cleanups = ctx.cleanups[:cleanupLen]
			ctx.regions = handlerRegions
			if ctx.block != nil {
				if handler.Name != "" {
					l.deleteByName(ctx, handler.Name, handler.Span())
				}
				l.emit(ctx, ir.OpPopExcept, handler.Span())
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
			// No clause matched: restore the handled-exception state the CATCH
			// pushed, then re-raise the caught exception explicitly.
			l.emit(ctx, ir.OpPopExcept, n.Span())
			l.terminateRaise(ctx, caught, nil, n.Span(), true)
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
		finallyBlock.ExceptionRegions = append(finallyBlock.ExceptionRegions,
			l.finallyEscapeRegion(ctx, n.Span(), savedRegions, reasonSlot))
		ctx.block = finallyBlock
		ctx.regions = finallyBlock.ExceptionRegions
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
			l.emit(ctx, ir.OpPopExcept, n.Span())
			l.terminateRaise(ctx, value, nil, n.Span(), false)
		}
	}
	ctx.block = after
}

// exceptEscapeRegion builds the implicit handler that runs when an except (or
// except*) clause body leaves with a different exception. It unbinds an `as`
// name, pops the handled-exception state the handler pushed (plus its own
// escape entry) and re-raises the in-flight exception, so an outer handler sees
// the original exception and the state is not left stale.
func (l *lowerer) exceptEscapeRegion(ctx *lowerContext, name string, pushed int, span source.Range, outer []*ir.ExceptionRegion) *ir.ExceptionRegion {
	handler := l.newBlock(ctx, "except.escape", span)
	handler.ExceptionRegions = append([]*ir.ExceptionRegion(nil), outer...)
	region := &ir.ExceptionRegion{ID: l.nextRegion, Handler: handler, Span: span}
	l.nextRegion++
	ctx.fn.Regions = append(ctx.fn.Regions, region)

	savedBlock := ctx.block
	savedRegions := ctx.regions
	ctx.block = handler
	ctx.regions = handler.ExceptionRegions
	escaped := l.emitResult(ctx, ir.OpCatch, span, ir.DynType)
	if name != "" {
		l.deleteByName(ctx, name, span)
	}
	for i := 0; i < pushed+1; i++ {
		l.emit(ctx, ir.OpPopExcept, span)
	}
	l.terminateRaise(ctx, escaped, nil, span, true)
	ctx.block = savedBlock
	ctx.regions = savedRegions
	return region
}

// finallyEscapeRegion builds the implicit handler for an exception raised by
// the finally suite itself. The suite is shared between normal and exceptional
// entry, so it pops the handled-exception entry only when the reason slot says
// the suite ran for an in-flight exception, and always removes its own escape
// entry before re-raising.
func (l *lowerer) finallyEscapeRegion(ctx *lowerContext, span source.Range, outer []*ir.ExceptionRegion, reasonSlot *ir.Slot) *ir.ExceptionRegion {
	handler := l.newBlock(ctx, "finally.escape", span)
	handler.ExceptionRegions = append([]*ir.ExceptionRegion(nil), outer...)
	region := &ir.ExceptionRegion{ID: l.nextRegion, Handler: handler, Span: span}
	l.nextRegion++
	ctx.fn.Regions = append(ctx.fn.Regions, region)

	savedBlock := ctx.block
	savedRegions := ctx.regions
	ctx.block = handler
	ctx.regions = handler.ExceptionRegions
	escaped := l.emitResult(ctx, ir.OpCatch, span, ir.DynType)
	// CATCH pushed the escaping exception; remove that entry before deciding
	// whether the suite also owns the in-flight exception's entry.
	l.emit(ctx, ir.OpPopExcept, span)
	reasonInstr := l.emit(ctx, ir.OpLoadLocal, span)
	reasonInstr.Slot = reasonSlot
	reason := l.resultFor(reasonInstr, reasonSlot.Type)
	zero := l.intConst(ctx, 0, span)
	cmp := l.emit(ctx, ir.OpCompare, span)
	cmp.Args = []*ir.Value{reason, zero}
	cmp.Int = int(ir.CompareEq)
	normal := l.resultFor(cmp, ir.BoolType)
	popBlock := l.newBlock(ctx, "finally.escape.pop", span)
	doneBlock := l.newBlock(ctx, "finally.escape.done", span)
	l.terminateBranch(ctx, normal, doneBlock, popBlock, span)
	ctx.block = popBlock
	l.emit(ctx, ir.OpPopExcept, span)
	l.terminateJump(ctx, doneBlock, span)
	ctx.block = doneBlock
	l.terminateRaise(ctx, escaped, nil, span, true)
	ctx.block = savedBlock
	ctx.regions = savedRegions
	return region
}

func (l *lowerer) lowerTryStarHandlers(ctx *lowerContext, n *ast.Try, caught *ir.Value, handlerBlock, after, finallyBlock *ir.Block, reasonSlot *ir.Slot) {
	base := append([]*ir.ExceptionRegion(nil), ctx.regions...)
	origSlot := l.tempSlot(ctx.fn, ".try.group", ir.DynType, n.Span())
	l.storeLocal(ctx, origSlot, caught, n.Span())
	restSlot := l.tempSlot(ctx.fn, ".try.rest", ir.DynType, n.Span())
	l.storeLocal(ctx, restSlot, caught, n.Span())
	// Each clause records the exception its body raised, or None. The final
	// rest goes into the last slot, exactly the list CPython's except* bytecode
	// builds before INTRINSIC_PREP_RERAISE_STAR.
	clauseSlots := make([]*ir.Slot, 0, len(n.Handlers)+1)
	for _, handler := range n.Handlers {
		slot := l.tempSlot(ctx.fn, ".try.clause", ir.DynType, handler.Span())
		l.storeLocal(ctx, slot, l.none(ctx, handler.Span()), handler.Span())
		clauseSlots = append(clauseSlots, slot)
	}
	finalSlot := l.tempSlot(ctx.fn, ".try.rest.final", ir.DynType, n.Span())
	l.storeLocal(ctx, finalSlot, l.none(ctx, n.Span()), n.Span())
	clauseSlots = append(clauseSlots, finalSlot)

	current := handlerBlock
	for index, handler := range n.Handlers {
		ctx.block = current
		ctx.regions = base
		group := l.emitResult(ctx, ir.OpLoadLocal, handler.Span(), ir.DynType)
		group.Def.Slot = restSlot
		typeValue := l.lowerExpr(ctx, handler.Type)
		wrapFlag := l.intConst(ctx, 1, handler.Span())
		split := l.emitResults(ctx, ir.OpSplitExceptionGroup, handler.Span(), ir.DynType, ir.DynType)
		split[0].Def.Args = []*ir.Value{group, typeValue, wrapFlag}
		matched, rest := split[0], split[1]
		l.storeLocal(ctx, restSlot, rest, handler.Span())

		matchBody := l.newBlock(ctx, "except.body", handler.Span())
		nextBlock := l.newBlock(ctx, "except.next", handler.Span())
		truth := l.emitResult(ctx, ir.OpTruth, handler.Span(), ir.BoolType)
		truth.Def.Args = []*ir.Value{matched}
		l.terminateBranch(ctx, truth, matchBody, nextBlock, handler.Span())

		ctx.block = matchBody
		// A clause body sees the matched part as the handled exception, like
		// CHECK_EG_MATCH. The whole try already pushed the original caught
		// value, so transfers inside the body unwind two entries.
		push := l.emit(ctx, ir.OpPushExcept, handler.Span())
		push.Args = []*ir.Value{matched}
		if handler.Name != "" {
			l.storeByName(ctx, handler.Name, matched, handler.Span())
		}
		cleanupLen := len(ctx.cleanups)
		if handler.Name != "" {
			ctx.cleanups = append(ctx.cleanups, cleanup{
				kind: cleanupExceptName,
				name: handler.Name,
				span: handler.Span(),
			})
		}
		ctx.cleanups = append(ctx.cleanups, cleanup{
			kind: cleanupExceptState,
			pops: 2,
			span: handler.Span(),
		})
		bodyRegion := l.exceptClauseEscape(ctx, handler.Name, 1, clauseSlots[index], nextBlock, handler.Span(), base)
		ctx.regions = append(append([]*ir.ExceptionRegion(nil), base...), bodyRegion)
		matchBody.ExceptionRegions = append([]*ir.ExceptionRegion(nil), ctx.regions...)
		l.lowerStmts(ctx, handler.Body)
		ctx.cleanups = ctx.cleanups[:cleanupLen]
		ctx.regions = base
		if ctx.block != nil {
			if handler.Name != "" {
				l.deleteByName(ctx, handler.Name, handler.Span())
			}
			l.emit(ctx, ir.OpPopExcept, handler.Span())
			l.terminateJump(ctx, nextBlock, handler.Span())
		}
		current = nextBlock
	}

	ctx.block = current
	ctx.regions = base
	rest := l.emitResult(ctx, ir.OpLoadLocal, n.Span(), ir.DynType)
	rest.Def.Slot = restSlot
	l.storeLocal(ctx, finalSlot, rest, n.Span())

	orig := l.emitResult(ctx, ir.OpLoadLocal, n.Span(), ir.DynType)
	orig.Def.Slot = origSlot
	args := []*ir.Value{orig}
	for _, slot := range clauseSlots {
		value := l.emitResult(ctx, ir.OpLoadLocal, n.Span(), ir.DynType)
		value.Def.Slot = slot
		args = append(args, value)
	}
	merge := l.emit(ctx, ir.OpMergeExceptionGroup, n.Span())
	merge.Args = args
	merged := l.resultFor(merge, ir.DynType)
	l.emit(ctx, ir.OpPopExcept, n.Span())
	none := l.none(ctx, n.Span())
	cmp := l.emit(ctx, ir.OpCompare, n.Span())
	cmp.Args = []*ir.Value{merged, none}
	cmp.Int = int(ir.CompareIs)
	noResidual := l.resultFor(cmp, ir.BoolType)

	doneBlock := after
	if finallyBlock != nil {
		doneBlock = l.newBlock(ctx, "except.group.done", n.Span())
	}
	raiseBlock := l.newBlock(ctx, "except.group", n.Span())
	l.terminateBranch(ctx, noResidual, doneBlock, raiseBlock, n.Span())
	ctx.block = raiseBlock
	residual := l.emit(ctx, ir.OpRaise, n.Span())
	residual.Args = []*ir.Value{merged}
	residual.NoChain = true
	ctx.block = doneBlock
	if finallyBlock != nil {
		l.storeLocal(ctx, reasonSlot, l.intConst(ctx, 0, n.Span()), n.Span())
		l.terminateJump(ctx, finallyBlock, n.Span())
	}
	ctx.block = after
}

// exceptClauseEscape builds the implicit handler for an except* clause body. It
// records the exception the body raised as the clause's merge input, restores
// the handled-exception state and continues with the next clause, matching
// CPython's LIST_APPEND in the except* bytecode.
func (l *lowerer) exceptClauseEscape(ctx *lowerContext, name string, pushed int, slot *ir.Slot, next *ir.Block, span source.Range, outer []*ir.ExceptionRegion) *ir.ExceptionRegion {
	handler := l.newBlock(ctx, "except.clause.escape", span)
	handler.ExceptionRegions = append([]*ir.ExceptionRegion(nil), outer...)
	region := &ir.ExceptionRegion{ID: l.nextRegion, Handler: handler, Span: span}
	l.nextRegion++
	ctx.fn.Regions = append(ctx.fn.Regions, region)

	savedBlock := ctx.block
	savedRegions := ctx.regions
	ctx.block = handler
	ctx.regions = handler.ExceptionRegions
	escaped := l.emitResult(ctx, ir.OpCatch, span, ir.DynType)
	if name != "" {
		l.deleteByName(ctx, name, span)
	}
	l.storeLocal(ctx, slot, escaped, span)
	for i := 0; i < pushed+1; i++ {
		l.emit(ctx, ir.OpPopExcept, span)
	}
	l.terminateJump(ctx, next, span)
	ctx.block = savedBlock
	ctx.regions = savedRegions
	return region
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
//
// Each action runs in a fresh block whose exception regions exclude the
// regions belonging to already-running cleanups. A with exit therefore cannot
// re-enter its own body handler, a nested exit cannot re-enter the inner one,
// and a finally suite running for a transfer cannot be caught by its try's
// except clauses.
func (l *lowerer) emitCleanups(ctx *lowerContext, cleanupLen int) bool {
	excluded := make(map[*ir.ExceptionRegion]bool)
	original := ctx.regions
	for i := len(ctx.cleanups) - 1; i >= cleanupLen; i-- {
		action := ctx.cleanups[i]
		saved := ctx.cleanups
		ctx.cleanups = ctx.cleanups[:i]
		for _, region := range action.regions {
			if region != nil {
				excluded[region] = true
			}
		}
		if len(excluded) > 0 {
			if ctx.block == nil {
				ctx.cleanups = saved
				return false
			}
			block := l.newBlock(ctx, "cleanup", action.span)
			block.ExceptionRegions = filterRegions(ctx.regions, excluded)
			previous := ctx.block
			ctx.block = previous
			l.terminateJump(ctx, block, action.span)
			ctx.block = block
			ctx.regions = block.ExceptionRegions
		}
		switch action.kind {
		case cleanupWith:
			none := l.none(ctx, action.span)
			exit := l.emit(ctx, ir.OpWithExit, action.span)
			exit.Args = []*ir.Value{action.manager, action.exit, none}
			exit.Async = action.async
			l.resultFor(exit, ir.BoolType)
		case cleanupFinally:
			l.lowerStmts(ctx, action.body)
		case cleanupExceptName:
			l.deleteByName(ctx, action.name, action.span)
		case cleanupExceptState:
			for i := 0; i < action.pops; i++ {
				l.emit(ctx, ir.OpPopExcept, action.span)
			}
		}
		ctx.regions = original
		ctx.cleanups = saved
		if ctx.block == nil {
			return false
		}
	}
	return true
}

// filterRegions returns regions without the excluded handlers, preserving the
// innermost-last order.
func filterRegions(regions []*ir.ExceptionRegion, excluded map[*ir.ExceptionRegion]bool) []*ir.ExceptionRegion {
	var kept []*ir.ExceptionRegion
	for _, region := range regions {
		if !excluded[region] {
			kept = append(kept, region)
		}
	}
	return kept
}
