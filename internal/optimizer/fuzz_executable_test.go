package optimizer_test

import (
	"math/big"

	"github.com/ddosian/scute/internal/ir"
)

// This file contains a second, deliberately smaller deterministic generator
// whose programs stay inside the natively executable, non-raising subset. It
// is used by TestGeneratedProgramNativeEquivalence to compare optimised and
// unoptimised native execution of generated IR, not by the fuzz target, since
// invoking clang per fuzz iteration would be far too slow.

type execKind uint8

const (
	execInt execKind = iota
	execFloat
	execStr
	execBool
	execNone
)

type execVal struct {
	value *ir.Value
	kind  execKind
}

type execPool struct {
	fn     *ir.Function
	block  *ir.Block
	shared []execVal
	local  []execVal
}

func newExecPool(fn *ir.Function, block *ir.Block, shared []execVal) *execPool {
	return &execPool{fn: fn, block: block, shared: shared}
}

func (p *execPool) add(value execVal) {
	if p.block == p.fn.Entry {
		p.shared = append(p.shared, value)
		return
	}
	p.local = append(p.local, value)
}

func (p *execPool) values() []execVal {
	if p.block == p.fn.Entry {
		return p.shared
	}
	out := make([]execVal, 0, len(p.shared)+len(p.local))
	out = append(out, p.shared...)
	out = append(out, p.local...)
	return out
}

type execGenerator struct {
	src       *genByteSource
	program   *ir.Program
	nextBlock int
	nextSlot  int
	nextValue int
}

func newExecGenerator(data []byte) *execGenerator {
	module := &ir.Function{
		ID:       1,
		Name:     "<module>",
		Qualname: "<module>",
		Kind:     ir.ModuleUnit,
	}
	return &execGenerator{
		src:       newGenByteSource(data),
		program:   &ir.Program{Module: module, Functions: []*ir.Function{module}},
		nextBlock: 1,
		nextSlot:  1,
		nextValue: 1,
	}
}

func (g *execGenerator) newBlock(fn *ir.Function, name string) *ir.Block {
	block := &ir.Block{ID: g.nextBlock, Name: name, Function: fn}
	g.nextBlock++
	fn.Blocks = append(fn.Blocks, block)
	if fn.Entry == nil {
		fn.Entry = block
	}
	return block
}

func (g *execGenerator) newSlot(fn *ir.Function, name string) *ir.Slot {
	slot := &ir.Slot{ID: g.nextSlot, Name: name, Kind: ir.LocalSlot, Type: ir.DynType}
	g.nextSlot++
	fn.Slots = append(fn.Slots, slot)
	return slot
}

func (g *execGenerator) emit(pool *execPool, op ir.Op) *ir.Instruction {
	instr := &ir.Instruction{Op: op}
	pool.block.Instructions = append(pool.block.Instructions, instr)
	return instr
}

func (g *execGenerator) define(pool *execPool, instr *ir.Instruction, typ ir.Type, kind execKind) *ir.Value {
	value := &ir.Value{ID: g.nextValue, Type: typ, Def: instr}
	g.nextValue++
	instr.Results = append(instr.Results, value)
	pool.add(execVal{value: value, kind: kind})
	return value
}

func (g *execGenerator) emitLiteral(pool *execPool, lit ir.Literal, kind execKind) execVal {
	instr := g.emit(pool, ir.OpConst)
	instr.Literal = lit
	return execVal{value: g.define(pool, instr, lit.Type, kind), kind: kind}
}

func (g *execGenerator) emitConst(pool *execPool, kind execKind) execVal {
	switch kind {
	case execInt:
		n := int64(g.src.intn(19) - 9)
		return g.emitLiteral(pool, ir.Literal{Type: ir.IntType, Int: big.NewInt(n)}, execInt)
	case execFloat:
		values := []float64{0.0, 0.5, -1.5, 2.25, 10.0, -0.0}
		return g.emitLiteral(pool, ir.Literal{Type: ir.FloatType, Float: values[g.src.intn(len(values))]}, execFloat)
	case execStr:
		values := []string{"", "a", "hi", "xy", "!"}
		return g.emitLiteral(pool, ir.Literal{Type: ir.StrType, Str: values[g.src.intn(len(values))]}, execStr)
	case execBool:
		return g.emitLiteral(pool, ir.Literal{Type: ir.BoolType, Bool: g.src.next()&1 == 1}, execBool)
	default:
		return g.emitLiteral(pool, ir.Literal{Type: ir.NoneType}, execNone)
	}
}

func (g *execGenerator) pick(pool *execPool, kind execKind) execVal {
	var candidates []execVal
	for _, value := range pool.values() {
		if value.kind == kind {
			candidates = append(candidates, value)
		}
	}
	if len(candidates) == 0 {
		return g.emitConst(pool, kind)
	}
	return candidates[g.src.intn(len(candidates))]
}

func (g *execGenerator) pickNumeric(pool *execPool) execVal {
	var candidates []execVal
	for _, value := range pool.values() {
		if value.kind == execInt || value.kind == execFloat {
			candidates = append(candidates, value)
		}
	}
	if len(candidates) == 0 {
		if g.src.next()&1 == 0 {
			return g.emitConst(pool, execInt)
		}
		return g.emitConst(pool, execFloat)
	}
	return candidates[g.src.intn(len(candidates))]
}

func (g *execGenerator) freshNonZeroInt(pool *execPool) execVal {
	n := int64(g.src.intn(9) + 1)
	return g.emitLiteral(pool, ir.Literal{Type: ir.IntType, Int: big.NewInt(n)}, execInt)
}

func (g *execGenerator) freshNonZeroFloat(pool *execPool) execVal {
	values := []float64{0.5, 1.25, -2.0, 3.0}
	return g.emitLiteral(pool, ir.Literal{Type: ir.FloatType, Float: values[g.src.intn(len(values))]}, execFloat)
}

func (g *execGenerator) unary(pool *execPool, value execVal) execVal {
	op := ir.UnaryOp(g.src.intn(4))
	if op == ir.UnaryNot {
		instr := g.emit(pool, ir.OpUnary)
		instr.Int = int(op)
		instr.Args = []*ir.Value{value.value}
		return execVal{value: g.define(pool, instr, ir.DynType, execBool), kind: execBool}
	}
	if value.kind != execInt && value.kind != execFloat {
		value = g.emitConst(pool, execInt)
	}
	resultKind := value.kind
	instr := g.emit(pool, ir.OpUnary)
	instr.Int = int(op)
	instr.Args = []*ir.Value{value.value}
	return execVal{value: g.define(pool, instr, ir.DynType, resultKind), kind: resultKind}
}

func (g *execGenerator) binary(pool *execPool, op ir.BinaryOp, left, right execVal) execVal {
	instr := g.emit(pool, ir.OpBinary)
	instr.Int = int(op)
	instr.Args = []*ir.Value{left.value, right.value}
	resultKind := left.kind
	if left.kind == execFloat || right.kind == execFloat || op == ir.BinaryDiv {
		resultKind = execFloat
	}
	if left.kind == execStr {
		resultKind = execStr
	}
	return execVal{value: g.define(pool, instr, ir.DynType, resultKind), kind: resultKind}
}

func (g *execGenerator) compare(pool *execPool, op ir.CompareOp, left, right execVal) execVal {
	instr := g.emit(pool, ir.OpCompare)
	instr.Int = int(op)
	instr.Args = []*ir.Value{left.value, right.value}
	return execVal{value: g.define(pool, instr, ir.BoolType, execBool), kind: execBool}
}

func (g *execGenerator) truth(pool *execPool, value execVal) execVal {
	instr := g.emit(pool, ir.OpTruth)
	instr.Args = []*ir.Value{value.value}
	return execVal{value: g.define(pool, instr, ir.BoolType, execBool), kind: execBool}
}

func (g *execGenerator) store(pool *execPool, slot *ir.Slot, value execVal) {
	instr := g.emit(pool, ir.OpStoreLocal)
	instr.Slot = slot
	instr.Args = []*ir.Value{value.value}
}

func (g *execGenerator) load(pool *execPool, slot *ir.Slot, kind execKind) execVal {
	instr := g.emit(pool, ir.OpLoadLocal)
	instr.Slot = slot
	return execVal{value: g.define(pool, instr, ir.DynType, kind), kind: kind}
}

func (g *execGenerator) intExpr(pool *execPool) execVal {
	switch g.src.intn(7) {
	case 0:
		return g.emitConst(pool, execInt)
	case 1:
		left := g.pick(pool, execInt)
		right := g.pick(pool, execInt)
		op := []ir.BinaryOp{ir.BinaryAdd, ir.BinarySub, ir.BinaryMult}[g.src.intn(3)]
		return g.binary(pool, op, left, right)
	case 2:
		left := g.pick(pool, execInt)
		right := g.freshNonZeroInt(pool)
		op := []ir.BinaryOp{ir.BinaryFloorDiv, ir.BinaryMod}[g.src.intn(2)]
		return g.binary(pool, op, left, right)
	case 3:
		left := g.pick(pool, execInt)
		right := g.emitConst(pool, execInt)
		op := []ir.BinaryOp{ir.BinaryBitAnd, ir.BinaryBitOr, ir.BinaryBitXor}[g.src.intn(3)]
		return g.binary(pool, op, left, right)
	case 4:
		value := g.pick(pool, execInt)
		ops := []ir.UnaryOp{ir.UnaryUAdd, ir.UnaryUSub, ir.UnaryInvert}
		instr := g.emit(pool, ir.OpUnary)
		instr.Int = int(ops[g.src.intn(len(ops))])
		instr.Args = []*ir.Value{value.value}
		return execVal{value: g.define(pool, instr, ir.DynType, execInt), kind: execInt}
	case 5:
		left := g.pick(pool, execInt)
		exponent := g.emitLiteral(pool, ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(g.src.intn(3)))}, execInt)
		return g.binary(pool, ir.BinaryPow, left, exponent)
	default:
		left := g.pick(pool, execInt)
		shift := g.emitLiteral(pool, ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(g.src.intn(3)))}, execInt)
		return g.binary(pool, ir.BinaryRShift, left, shift)
	}
}

func (g *execGenerator) emitPrint(pool *execPool, value execVal) {
	calleeInstr := g.emit(pool, ir.OpLoadGlobal)
	calleeInstr.Name = "print"
	callee := g.define(pool, calleeInstr, ir.DynType, execNone)
	call := g.emit(pool, ir.OpCall)
	call.Args = []*ir.Value{callee}
	call.Call = []ir.CallArg{{Value: value.value, Kind: ir.PositionalArg}}
	g.define(pool, call, ir.DynType, execNone)
	g.emit(pool, ir.OpReturn)
}

func (g *execGenerator) buildStraightInt(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	pool := newExecPool(fn, entry, nil)
	slot := g.newSlot(fn, "x")
	initial := g.emitConst(pool, execInt)
	g.store(pool, slot, initial)
	last := initial
	for i := 0; i < 1+g.src.intn(4); i++ {
		switch g.src.intn(5) {
		case 0, 1:
			last = g.intExpr(pool)
		case 2:
			left := g.pick(pool, execInt)
			right := g.freshNonZeroInt(pool)
			last = g.binary(pool, ir.BinaryDiv, left, right)
		case 3:
			value := g.pick(pool, execInt)
			g.store(pool, slot, value)
			last = g.load(pool, slot, execInt)
		default:
			last = g.unary(pool, g.pick(pool, execInt))
		}
	}
	g.emitPrint(pool, last)
}

func (g *execGenerator) buildStraightString(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	pool := newExecPool(fn, entry, nil)
	slot := g.newSlot(fn, "s")
	initial := g.emitConst(pool, execStr)
	g.store(pool, slot, initial)
	last := initial
	for i := 0; i < 1+g.src.intn(3); i++ {
		switch g.src.intn(4) {
		case 0:
			left := g.pick(pool, execStr)
			right := g.pick(pool, execStr)
			last = g.binary(pool, ir.BinaryAdd, left, right)
		case 1:
			instr := g.emit(pool, ir.OpBuildString)
			parts := 1 + g.src.intn(3)
			for j := 0; j < parts; j++ {
				instr.Args = append(instr.Args, g.pick(pool, execStr).value)
			}
			last = execVal{value: g.define(pool, instr, ir.StrType, execStr), kind: execStr}
		case 2:
			value := g.pick(pool, execStr)
			g.store(pool, slot, value)
			last = g.load(pool, slot, execStr)
		default:
			last = g.emitConst(pool, execStr)
		}
	}
	g.emitPrint(pool, last)
}

func (g *execGenerator) buildDiamond(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	thenBlock := g.newBlock(fn, "then")
	elseBlock := g.newBlock(fn, "else")
	merge := g.newBlock(fn, "merge")

	out := g.newSlot(fn, "out")
	entryPool := newExecPool(fn, entry, nil)
	initial := g.emitConst(entryPool, execInt)
	g.store(entryPool, out, initial)
	var cond execVal
	switch g.src.intn(3) {
	case 0:
		cond = g.emitConst(entryPool, execBool)
	case 1:
		left := g.pick(entryPool, execInt)
		right := g.pick(entryPool, execInt)
		op := []ir.CompareOp{ir.CompareEq, ir.CompareNotEq, ir.CompareLt, ir.CompareLtE, ir.CompareGt, ir.CompareGtE}[g.src.intn(6)]
		cond = g.compare(entryPool, op, left, right)
	default:
		cond = g.truth(entryPool, g.pick(entryPool, execInt))
	}
	branch := g.emit(entryPool, ir.OpBranch)
	branch.Args = []*ir.Value{cond.value}
	branch.Blocks = []*ir.Block{thenBlock, elseBlock}

	for _, block := range []*ir.Block{thenBlock, elseBlock} {
		pool := newExecPool(fn, block, entryPool.shared)
		value := g.intExpr(pool)
		if value.kind != execInt {
			value = g.emitConst(pool, execInt)
		}
		g.store(pool, out, value)
		jump := g.emit(pool, ir.OpJump)
		jump.Blocks = []*ir.Block{merge}
	}

	mergePool := newExecPool(fn, merge, entryPool.shared)
	loaded := g.load(mergePool, out, execInt)
	g.emitPrint(mergePool, loaded)
}

func (g *execGenerator) buildLoop(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	header := g.newBlock(fn, "header")
	body := g.newBlock(fn, "body")
	exit := g.newBlock(fn, "exit")

	counter := g.newSlot(fn, "i")
	acc := g.newSlot(fn, "acc")
	limit := int64(g.src.intn(5) + 1)

	entryPool := newExecPool(fn, entry, nil)
	zero := g.emitLiteral(entryPool, ir.Literal{Type: ir.IntType, Int: big.NewInt(0)}, execInt)
	g.store(entryPool, counter, zero)
	g.store(entryPool, acc, zero)
	limitValue := g.emitLiteral(entryPool, ir.Literal{Type: ir.IntType, Int: big.NewInt(limit)}, execInt)
	jumpHeader := g.emit(entryPool, ir.OpJump)
	jumpHeader.Blocks = []*ir.Block{header}

	headerPool := newExecPool(fn, header, entryPool.shared)
	loadedCounter := g.load(headerPool, counter, execInt)
	cond := g.compare(headerPool, ir.CompareLt, loadedCounter, limitValue)
	branch := g.emit(headerPool, ir.OpBranch)
	branch.Args = []*ir.Value{cond.value}
	branch.Blocks = []*ir.Block{body, exit}

	bodyPool := newExecPool(fn, body, entryPool.shared)
	loadedAcc := g.load(bodyPool, acc, execInt)
	loadedI := g.load(bodyPool, counter, execInt)
	step := g.emitLiteral(bodyPool, ir.Literal{Type: ir.IntType, Int: big.NewInt(int64(g.src.intn(3) + 1))}, execInt)
	nextAcc := g.binary(bodyPool, ir.BinaryAdd, loadedAcc, g.binary(bodyPool, ir.BinaryMult, loadedI, step))
	g.store(bodyPool, acc, nextAcc)
	increment := g.emitLiteral(bodyPool, ir.Literal{Type: ir.IntType, Int: big.NewInt(1)}, execInt)
	nextI := g.binary(bodyPool, ir.BinaryAdd, loadedI, increment)
	g.store(bodyPool, counter, nextI)
	jumpBack := g.emit(bodyPool, ir.OpJump)
	jumpBack.Blocks = []*ir.Block{header}

	exitPool := newExecPool(fn, exit, entryPool.shared)
	result := g.load(exitPool, acc, execInt)
	g.emitPrint(exitPool, result)
}

func (g *execGenerator) buildMixedFloat(fn *ir.Function) {
	entry := g.newBlock(fn, "entry")
	pool := newExecPool(fn, entry, nil)
	last := g.emitConst(pool, execFloat)
	for i := 0; i < 1+g.src.intn(3); i++ {
		switch g.src.intn(5) {
		case 0, 1:
			left := g.pick(pool, execFloat)
			right := g.pickNumeric(pool)
			op := []ir.BinaryOp{ir.BinaryAdd, ir.BinarySub, ir.BinaryMult}[g.src.intn(3)]
			last = g.binary(pool, op, left, right)
		case 2:
			left := g.pickNumeric(pool)
			right := g.freshNonZeroFloat(pool)
			last = g.binary(pool, ir.BinaryDiv, left, right)
		case 3:
			operand := g.pickNumeric(pool)
			last = g.unary(pool, operand)
		default:
			last = g.emitConst(pool, execInt)
		}
	}
	g.emitPrint(pool, last)
}

func generateExecutableProgram(data []byte) *ir.Program {
	g := newExecGenerator(data)
	module := g.program.Module
	switch g.src.intn(5) {
	case 0:
		g.buildStraightInt(module)
	case 1:
		g.buildStraightString(module)
	case 2:
		g.buildDiamond(module)
	case 3:
		g.buildLoop(module)
	default:
		g.buildMixedFloat(module)
	}
	return g.program
}
