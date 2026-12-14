package optimizer_test

import "github.com/ddosian/scute/internal/ir"

// Instruction generation for the structural IR generator: every emitted
// instruction picks its operands before being appended to the block so that
// constants created on demand always precede their uses.

func (g *irGenerator) genOps(pool *valuePool, max int) {
	count := g.src.intn(max + 1)
	for i := 0; i < count; i++ {
		g.genOp(pool)
	}
}

func (g *irGenerator) pickN(pool *valuePool, n int) []*ir.Value {
	values := make([]*ir.Value, n)
	for i := range values {
		values[i] = g.pick(pool)
	}
	return values
}

func (g *irGenerator) genOp(pool *valuePool) {
	fn := pool.fn
	switch g.src.intn(32) {
	case 0, 1:
		g.emitConst(pool)
	case 2, 3:
		slot := g.pickSlot(fn, ir.LocalSlot)
		if slot == nil {
			g.emitConst(pool)
			return
		}
		instr := g.emit(pool, ir.OpLoadLocal)
		instr.Slot = slot
		g.define(pool, instr, slot.Type)
	case 4:
		slot := g.pickSlot(fn, ir.LocalSlot)
		if slot == nil {
			g.emitConst(pool)
			return
		}
		value := g.pickAssignable(pool, slot)
		instr := g.emit(pool, ir.OpStoreLocal)
		instr.Slot = slot
		instr.Args = []*ir.Value{value}
	case 5:
		slot := g.pickSlot(fn, ir.LocalSlot)
		if slot == nil {
			g.emitConst(pool)
			return
		}
		instr := g.emit(pool, ir.OpDeleteLocal)
		instr.Slot = slot
	case 6:
		slot := g.pickSlot(fn, ir.CellSlot)
		if slot == nil {
			g.emitConst(pool)
			return
		}
		switch g.src.intn(3) {
		case 0:
			instr := g.emit(pool, ir.OpLoadCell)
			instr.Slot = slot
			g.define(pool, instr, slot.Type)
		case 1:
			value := g.pickAssignable(pool, slot)
			instr := g.emit(pool, ir.OpStoreCell)
			instr.Slot = slot
			instr.Args = []*ir.Value{value}
		default:
			instr := g.emit(pool, ir.OpDeleteCell)
			instr.Slot = slot
		}
	case 7:
		slot := g.pickSlot(fn, ir.FreeSlot)
		if slot == nil {
			g.emitConst(pool)
			return
		}
		switch g.src.intn(3) {
		case 0:
			instr := g.emit(pool, ir.OpLoadFree)
			instr.Slot = slot
			g.define(pool, instr, slot.Type)
		case 1:
			value := g.pickAssignable(pool, slot)
			instr := g.emit(pool, ir.OpStoreFree)
			instr.Slot = slot
			instr.Args = []*ir.Value{value}
		default:
			instr := g.emit(pool, ir.OpDeleteFree)
			instr.Slot = slot
		}
	case 8:
		g.genGlobalOp(pool, ir.OpLoadGlobal, ir.OpStoreGlobal, ir.OpDeleteGlobal, []string{"print", "g", "f"})
	case 9:
		g.genGlobalOp(pool, ir.OpLoadName, ir.OpStoreName, ir.OpDeleteName, []string{"C", "x"})
	case 10:
		op := ir.UnaryOp(g.src.intn(4))
		operand := g.pick(pool)
		instr := g.emit(pool, ir.OpUnary)
		instr.Int = int(op)
		instr.Args = []*ir.Value{operand}
		g.define(pool, instr, ir.DynType)
	case 11, 12:
		op := ir.BinaryOp(g.src.intn(int(ir.BinaryFloorDiv) + 1))
		args := g.pickN(pool, 2)
		instr := g.emit(pool, ir.OpBinary)
		instr.Int = int(op)
		instr.Args = args
		g.define(pool, instr, ir.DynType)
	case 13:
		op := ir.BinaryOp(g.src.intn(int(ir.BinaryFloorDiv) + 1))
		args := g.pickN(pool, 2)
		instr := g.emit(pool, ir.OpInPlaceBinary)
		instr.Int = int(op)
		instr.Args = args
		g.define(pool, instr, ir.DynType)
	case 14:
		op := ir.CompareOp(g.src.intn(int(ir.CompareNotIn) + 1))
		args := g.pickN(pool, 2)
		instr := g.emit(pool, ir.OpCompare)
		instr.Int = int(op)
		instr.Args = args
		g.define(pool, instr, ir.BoolType)
	case 15:
		operand := g.pick(pool)
		instr := g.emit(pool, ir.OpTruth)
		instr.Args = []*ir.Value{operand}
		g.define(pool, instr, ir.BoolType)
	case 16:
		args := g.pickN(pool, g.src.intn(4))
		instr := g.emit(pool, ir.OpBuildString)
		instr.Args = args
		g.define(pool, instr, ir.StrType)
	case 17:
		args := []*ir.Value{g.pick(pool)}
		if g.src.next()&1 == 0 {
			args = append(args, g.pick(pool))
		}
		conversion := g.src.intn(4)
		instr := g.emit(pool, ir.OpFormattedValue)
		instr.Args = args
		instr.Int = conversion
		g.define(pool, instr, ir.StrType)
	case 18, 19:
		g.genCall(pool)
	case 20:
		op := []ir.Op{ir.OpBuildList, ir.OpBuildTuple, ir.OpBuildSet}[g.src.intn(3)]
		n := g.src.intn(4)
		items := make([]ir.Item, n)
		for i := range items {
			items[i] = ir.Item{Value: g.pick(pool), Starred: g.src.next()&3 == 0}
		}
		instr := g.emit(pool, op)
		instr.Items = items
		g.define(pool, instr, ir.DynType)
	case 21:
		n := g.src.intn(3)
		items := make([]ir.MapItem, n)
		for i := range items {
			if g.src.next()&3 == 0 {
				items[i] = ir.MapItem{Value: g.pick(pool), Unpack: true}
				continue
			}
			key := g.pick(pool)
			value := g.pick(pool)
			items[i] = ir.MapItem{Key: key, Value: value}
		}
		instr := g.emit(pool, ir.OpBuildMap)
		instr.Map = items
		g.define(pool, instr, ir.DynType)
	case 22:
		name := []string{"attr", "value", "__class__"}[g.src.intn(3)]
		switch g.src.intn(3) {
		case 0:
			obj := g.pick(pool)
			instr := g.emit(pool, ir.OpLoadAttr)
			instr.Name = name
			instr.Args = []*ir.Value{obj}
			g.define(pool, instr, ir.DynType)
		case 1:
			args := g.pickN(pool, 2)
			instr := g.emit(pool, ir.OpStoreAttr)
			instr.Name = name
			instr.Args = args
		default:
			obj := g.pick(pool)
			instr := g.emit(pool, ir.OpDeleteAttr)
			instr.Name = name
			instr.Args = []*ir.Value{obj}
		}
	case 23:
		switch g.src.intn(3) {
		case 0:
			args := g.pickN(pool, 2)
			instr := g.emit(pool, ir.OpLoadItem)
			instr.Args = args
			g.define(pool, instr, ir.DynType)
		case 1:
			args := g.pickN(pool, 3)
			instr := g.emit(pool, ir.OpStoreItem)
			instr.Args = args
		default:
			args := g.pickN(pool, 2)
			instr := g.emit(pool, ir.OpDeleteItem)
			instr.Args = args
		}
	case 24:
		args := g.pickN(pool, 3)
		instr := g.emit(pool, ir.OpBuildSlice)
		instr.Args = args
		g.define(pool, instr, ir.DynType)
	case 25:
		switch g.src.intn(3) {
		case 0:
			args := g.pickN(pool, 2)
			instr := g.emit(pool, ir.OpListAppend)
			instr.Args = args
		case 1:
			args := g.pickN(pool, 2)
			instr := g.emit(pool, ir.OpSetAdd)
			instr.Args = args
		default:
			args := g.pickN(pool, 3)
			instr := g.emit(pool, ir.OpMapSet)
			instr.Args = args
		}
	case 26:
		switch g.src.intn(3) {
		case 0:
			arg := g.pick(pool)
			instr := g.emit(pool, ir.OpGetIter)
			instr.Args = []*ir.Value{arg}
			g.define(pool, instr, ir.DynType)
		case 1:
			arg := g.pick(pool)
			instr := g.emit(pool, ir.OpIterNext)
			instr.Args = []*ir.Value{arg}
			g.define(pool, instr, ir.DynType)
			g.define(pool, instr, ir.BoolType)
		default:
			arg := g.pick(pool)
			before := g.src.intn(3)
			after := g.src.intn(2)
			star := g.src.intn(2)
			if before+after+star == 0 {
				before = 1
			}
			instr := g.emit(pool, ir.OpUnpack)
			instr.Args = []*ir.Value{arg}
			instr.Ints = []int{before, after, star}
			for i := 0; i < before+after+star; i++ {
				g.define(pool, instr, ir.DynType)
			}
		}
	case 27:
		arg := g.pick(pool)
		instr := g.emit(pool, ir.OpStoreAnnotation)
		instr.Name = "ann"
		instr.Args = []*ir.Value{arg}
	case 28:
		if g.src.next()&1 == 0 {
			instr := g.emit(pool, ir.OpImport)
			instr.Imports = []ir.ImportSpec{{Module: "math", Name: "sqrt", AsName: "sqrt"}}
			g.define(pool, instr, ir.DynType)
		} else {
			instr := g.emit(pool, ir.OpImportStar)
			instr.Name = "math"
		}
	case 29:
		switch g.src.intn(3) {
		case 0:
			instr := g.emit(pool, ir.OpCatch)
			g.define(pool, instr, ir.DynType)
		case 1:
			arg := g.pick(pool)
			instr := g.emit(pool, ir.OpPushExcept)
			instr.Args = []*ir.Value{arg}
		default:
			g.emit(pool, ir.OpPopExcept)
		}
	case 30:
		if g.src.next()&1 == 0 {
			arg := g.pick(pool)
			instr := g.emit(pool, ir.OpWithEnter)
			instr.Args = []*ir.Value{arg}
			g.define(pool, instr, ir.DynType)
			g.define(pool, instr, ir.DynType)
			g.define(pool, instr, ir.DynType)
		} else {
			args := g.pickN(pool, 3)
			instr := g.emit(pool, ir.OpWithExit)
			instr.Args = args
			g.define(pool, instr, ir.BoolType)
		}
	default:
		g.emitConst(pool)
	}
}

func (g *irGenerator) genGlobalOp(pool *valuePool, load, store, del ir.Op, names []string) {
	name := names[g.src.intn(len(names))]
	switch g.src.intn(3) {
	case 0:
		instr := g.emit(pool, load)
		instr.Name = name
		g.define(pool, instr, ir.DynType)
	case 1:
		value := g.pick(pool)
		instr := g.emit(pool, store)
		instr.Name = name
		instr.Args = []*ir.Value{value}
	default:
		instr := g.emit(pool, del)
		instr.Name = name
	}
}

func (g *irGenerator) genCall(pool *valuePool) {
	var callee *ir.Value
	if g.src.next()&1 == 0 {
		name := []string{"print", "f", "len"}[g.src.intn(3)]
		instr := g.emit(pool, ir.OpLoadGlobal)
		instr.Name = name
		callee = g.define(pool, instr, ir.DynType)
	} else {
		callee = g.pick(pool)
	}
	n := g.src.intn(4)
	callArgs := make([]ir.CallArg, n)
	for i := range callArgs {
		value := g.pick(pool)
		arg := ir.CallArg{Value: value}
		if g.src.next()&3 == 0 {
			arg.Kind = ir.KeywordArg
			arg.Name = "k"
		}
		callArgs[i] = arg
	}
	instr := g.emit(pool, ir.OpCall)
	instr.Args = []*ir.Value{callee}
	instr.Call = callArgs
	g.define(pool, instr, ir.DynType)
}

func (g *irGenerator) emitBranchCond(pool *valuePool) *ir.Value {
	var candidates []*ir.Value
	for _, value := range pool.values() {
		if value.Type == ir.BoolType || value.Type == ir.DynType {
			candidates = append(candidates, value)
		}
	}
	if len(candidates) > 0 && g.src.next()&1 == 0 {
		return candidates[g.src.intn(len(candidates))]
	}
	switch g.src.intn(3) {
	case 0:
		return g.emitLiteral(pool, ir.Literal{Type: ir.BoolType, Bool: g.src.next()&1 == 1})
	case 1:
		operand := g.pick(pool)
		instr := g.emit(pool, ir.OpTruth)
		instr.Args = []*ir.Value{operand}
		return g.define(pool, instr, ir.BoolType)
	default:
		op := ir.CompareOp(g.src.intn(int(ir.CompareNotIn) + 1))
		args := g.pickN(pool, 2)
		instr := g.emit(pool, ir.OpCompare)
		instr.Int = int(op)
		instr.Args = args
		return g.define(pool, instr, ir.BoolType)
	}
}

func (g *irGenerator) terminatedReturn(pool *valuePool) {
	var args []*ir.Value
	if g.src.next()&1 == 0 {
		args = []*ir.Value{g.pick(pool)}
	}
	instr := g.emit(pool, ir.OpReturn)
	instr.Args = args
}
