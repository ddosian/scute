package optimizer_test

import (
	"math/big"

	"github.com/ddosian/scute/internal/ir"
)

// Program shapes for the structural IR generator: straight-line blocks,
// diamonds, loops, exception regions, nested calls and closures.

func (g *irGenerator) emitMakeFunction(pool *valuePool, child *ir.Function, cells []ir.ClosureCell) *ir.Value {
	instr := g.emit(pool, ir.OpMakeFunction)
	instr.Func = child
	instr.Cells = cells
	return g.define(pool, instr, ir.DynType)
}

func (g *irGenerator) buildChild(module *ir.Function, withClosure bool) *ir.Function {
	child := g.newFunction(ir.FunctionUnit, "child", "module.child", module)
	param := g.newSlot(child, "a", ir.LocalSlot, ir.DynType)
	param.Param = ir.PositionalParam
	child.Params = append(child.Params, param)
	g.setupSlots(child)
	entry := g.newBlock(child, "entry")
	pool := newValuePool(child, entry, nil)
	if withClosure {
		instr := g.emit(pool, ir.OpLoadFree)
		instr.Slot = g.pickSlot(child, ir.FreeSlot)
		g.define(pool, instr, ir.DynType)
	}
	g.genOps(pool, 3)
	g.terminatedReturn(pool)
	return child
}

func (g *irGenerator) buildModuleSlots(module *ir.Function) {
	g.setupSlots(module)
}

// buildStructuralProgram builds a complete verifier-accepted program covering
// constants, locals/cells, branches, loops, calls, displays, strings,
// comparisons and exception regions.
func (g *irGenerator) buildStructuralProgram() *ir.Program {
	module := g.program.Module
	// The first byte selects the program shape so handcrafted seed tapes can
	// choose a feature family deterministically.
	shape := g.src.intn(6)
	g.buildModuleSlots(module)
	switch shape {
	case 0:
		g.buildStraight(module)
	case 1:
		g.buildDiamond(module)
	case 2:
		g.buildLoop(module)
	case 3:
		g.buildException(module)
	case 4:
		g.buildNestedCall(module)
	default:
		g.buildClosureCall(module)
	}
	return g.program
}

func (g *irGenerator) buildStraight(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	pool := newValuePool(fn, entry, nil)
	g.genOps(pool, maxGeneratedOpsPerBlock)
	g.terminatedReturn(pool)
}

func (g *irGenerator) buildDiamond(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	thenBlock := g.newBlock(fn, "then")
	elseBlock := g.newBlock(fn, "else")
	merge := g.newBlock(fn, "merge")

	entryPool := newValuePool(fn, entry, nil)
	g.genOps(entryPool, maxGeneratedOpsPerBlock)
	cond := g.emitBranchCond(entryPool)
	branch := g.emit(entryPool, ir.OpBranch)
	branch.Args = []*ir.Value{cond}
	branch.Blocks = []*ir.Block{thenBlock, elseBlock}

	for _, block := range []*ir.Block{thenBlock, elseBlock} {
		pool := newValuePool(fn, block, entryPool.shared)
		g.genOps(pool, maxGeneratedOpsPerBlock)
		jump := g.emit(pool, ir.OpJump)
		jump.Blocks = []*ir.Block{merge}
	}

	mergePool := newValuePool(fn, merge, entryPool.shared)
	g.genOps(mergePool, maxGeneratedOpsPerBlock)
	g.terminatedReturn(mergePool)
}

func (g *irGenerator) buildLoop(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	header := g.newBlock(fn, "header")
	body := g.newBlock(fn, "body")
	exit := g.newBlock(fn, "exit")

	counter := g.newSlot(fn, "i", ir.LocalSlot, ir.DynType)
	limit := g.src.intn(4) + 1

	entryPool := newValuePool(fn, entry, nil)
	g.genOps(entryPool, 3)
	initValue := g.emitLiteral(entryPool, g.literalOfType(counter.Type))
	store := g.emit(entryPool, ir.OpStoreLocal)
	store.Slot = counter
	store.Args = []*ir.Value{initValue}
	limitValue := g.emitLiteral(entryPool, ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(limit))})
	jumpHeader := g.emit(entryPool, ir.OpJump)
	jumpHeader.Blocks = []*ir.Block{header}

	headerPool := newValuePool(fn, header, entryPool.shared)
	load := g.emit(headerPool, ir.OpLoadLocal)
	load.Slot = counter
	loadValue := g.define(headerPool, load, counter.Type)
	compare := g.emit(headerPool, ir.OpCompare)
	compare.Int = int(ir.CompareLt)
	compare.Args = []*ir.Value{loadValue, limitValue}
	cond := g.define(headerPool, compare, ir.BoolType)
	branch := g.emit(headerPool, ir.OpBranch)
	branch.Args = []*ir.Value{cond}
	branch.Blocks = []*ir.Block{body, exit}

	bodyPool := newValuePool(fn, body, entryPool.shared)
	bodyLoad := g.emit(bodyPool, ir.OpLoadLocal)
	bodyLoad.Slot = counter
	bodyLoadValue := g.define(bodyPool, bodyLoad, counter.Type)
	one := g.emitLiteral(bodyPool, ir.Literal{Type: ir.IntType, Int: big.NewInt(1)})
	add := g.emit(bodyPool, ir.OpBinary)
	add.Int = int(ir.BinaryAdd)
	add.Args = []*ir.Value{bodyLoadValue, one}
	nextValue := g.define(bodyPool, add, ir.DynType)
	bodyStore := g.emit(bodyPool, ir.OpStoreLocal)
	bodyStore.Slot = counter
	bodyStore.Args = []*ir.Value{nextValue}
	g.genOps(bodyPool, 4)
	jumpBack := g.emit(bodyPool, ir.OpJump)
	jumpBack.Blocks = []*ir.Block{header}

	exitPool := newValuePool(fn, exit, entryPool.shared)
	g.genOps(exitPool, 4)
	g.terminatedReturn(exitPool)
}

func (g *irGenerator) buildException(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	handler := g.newBlock(fn, "handler")
	region := &ir.ExceptionRegion{ID: g.nextReg, Handler: handler}
	g.nextReg++
	fn.Regions = append(fn.Regions, region)
	entry.ExceptionRegions = append(entry.ExceptionRegions, region)

	entryPool := newValuePool(fn, entry, nil)
	g.genOps(entryPool, maxGeneratedOpsPerBlock)
	if g.src.next()&1 == 0 {
		// Make sure the protected block has an operation that can raise.
		calleeInstr := g.emit(entryPool, ir.OpLoadGlobal)
		calleeInstr.Name = "f"
		callee := g.define(entryPool, calleeInstr, ir.DynType)
		call := g.emit(entryPool, ir.OpCall)
		call.Args = []*ir.Value{callee}
		g.define(entryPool, call, ir.DynType)
	}

	handlerPool := newValuePool(fn, handler, entryPool.shared)
	if g.src.next()&1 == 0 {
		normal := g.newBlock(fn, "normal")
		normalPool := newValuePool(fn, normal, entryPool.shared)
		g.genOps(normalPool, 4)
		g.terminatedReturn(normalPool)
		jump := g.emit(entryPool, ir.OpJump)
		jump.Blocks = []*ir.Block{normal}

		catch := g.emit(handlerPool, ir.OpCatch)
		caught := g.define(handlerPool, catch, ir.DynType)
		push := g.emit(handlerPool, ir.OpPushExcept)
		push.Args = []*ir.Value{caught}
		g.emit(handlerPool, ir.OpPopExcept)
		g.genOps(handlerPool, 3)
		g.terminatedReturn(handlerPool)
		return
	}

	matched := g.newBlock(fn, "matched")
	unmatched := g.newBlock(fn, "unmatched")
	jump := g.emit(entryPool, ir.OpJump)
	normal := g.newBlock(fn, "normal")
	normalPool := newValuePool(fn, normal, entryPool.shared)
	g.terminatedReturn(normalPool)
	jump.Blocks = []*ir.Block{normal}

	catch := g.emit(handlerPool, ir.OpCatch)
	caught := g.define(handlerPool, catch, ir.DynType)
	push := g.emit(handlerPool, ir.OpPushExcept)
	push.Args = []*ir.Value{caught}
	typeLoad := g.emit(handlerPool, ir.OpLoadGlobal)
	typeLoad.Name = "ValueError"
	typeValue := g.define(handlerPool, typeLoad, ir.DynType)
	match := g.emit(handlerPool, ir.OpMatchException)
	match.Args = []*ir.Value{caught, typeValue}
	match.Blocks = []*ir.Block{matched, unmatched}

	matchedPool := newValuePool(fn, matched, entryPool.shared)
	g.emit(matchedPool, ir.OpPopExcept)
	g.genOps(matchedPool, 3)
	g.terminatedReturn(matchedPool)

	unmatchedPool := newValuePool(fn, unmatched, entryPool.shared)
	g.emit(unmatchedPool, ir.OpReraise)
}

func (g *irGenerator) buildNestedCall(fn *ir.Function) {
	child := g.buildChild(fn, false)
	entry := g.newBlock(fn, "entry")
	pool := newValuePool(fn, entry, nil)
	g.genOps(pool, 4)
	makeFn := g.emitMakeFunction(pool, child, nil)
	store := g.emit(pool, ir.OpStoreGlobal)
	store.Name = "f"
	store.Args = []*ir.Value{makeFn}
	load := g.emit(pool, ir.OpLoadGlobal)
	load.Name = "f"
	callee := g.define(pool, load, ir.DynType)
	call := g.emit(pool, ir.OpCall)
	call.Args = []*ir.Value{callee}
	argCount := g.src.intn(3)
	for i := 0; i < argCount; i++ {
		call.Call = append(call.Call, ir.CallArg{Value: g.pick(pool)})
	}
	result := g.define(pool, call, ir.DynType)
	instr := g.emit(pool, ir.OpReturn)
	instr.Args = []*ir.Value{result}
}

func (g *irGenerator) buildClosureCall(fn *ir.Function) {
	cell := g.pickSlot(fn, ir.CellSlot)
	if cell == nil {
		g.buildStraight(fn)
		return
	}
	child := g.buildChild(fn, true)
	entry := g.newBlock(fn, "entry")
	pool := newValuePool(fn, entry, nil)
	stored := g.emitLiteral(pool, g.randomLiteral())
	storeCell := g.emit(pool, ir.OpStoreCell)
	storeCell.Slot = cell
	storeCell.Args = []*ir.Value{stored}
	makeFn := g.emitMakeFunction(pool, child, []ir.ClosureCell{{Name: "free", Slot: cell}})
	store := g.emit(pool, ir.OpStoreGlobal)
	store.Name = "f"
	store.Args = []*ir.Value{makeFn}
	g.genOps(pool, 4)
	g.terminatedReturn(pool)
}

func generateProgram(data []byte) *ir.Program {
	return newIRGenerator(data).buildStructuralProgram()
}
