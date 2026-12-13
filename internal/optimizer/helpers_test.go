package optimizer

import (
	"math/big"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/source"
)

// testBuilder constructs small, valid IR programs for pass tests. It keeps IDs
// dense and deterministic, mirroring lowering's style.
type testBuilder struct {
	program   *ir.Program
	fn        *ir.Function
	entry     *ir.Block
	nextValue int
	nextBlock int
	nextSlot  int
}

func newTestModule() *testBuilder {
	fn := &ir.Function{
		ID:       1,
		Name:     "<module>",
		Qualname: "<module>",
		Kind:     ir.ModuleUnit,
	}
	b := &testBuilder{program: &ir.Program{Module: fn, Functions: []*ir.Function{fn}}, fn: fn}
	b.fn = fn
	b.entry = b.newBlock("entry")
	b.fn.Entry = b.entry
	return b
}

func (b *testBuilder) newBlock(name string) *ir.Block {
	block := &ir.Block{ID: b.nextBlock, Name: name, Function: b.fn}
	b.nextBlock++
	b.fn.Blocks = append(b.fn.Blocks, block)
	if b.entry == nil {
		b.entry = block
	}
	return block
}

func (b *testBuilder) emit(block *ir.Block, op ir.Op) *ir.Instruction {
	instr := &ir.Instruction{Op: op}
	block.Instructions = append(block.Instructions, instr)
	return instr
}

func (b *testBuilder) value(typ ir.Type, def *ir.Instruction) *ir.Value {
	value := &ir.Value{ID: b.nextValue, Type: typ, Def: def}
	b.nextValue++
	def.Results = append(def.Results, value)
	return value
}

func (b *testBuilder) newSlot(name string, kind ir.SlotKind, typ ir.Type) *ir.Slot {
	slot := &ir.Slot{ID: b.nextSlot, Name: name, Kind: kind, Type: typ}
	b.nextSlot++
	b.fn.Slots = append(b.fn.Slots, slot)
	return slot
}

func (b *testBuilder) constLiteral(block *ir.Block, lit ir.Literal) *ir.Value {
	instr := b.emit(block, ir.OpConst)
	instr.Literal = lit
	return b.value(lit.Type, instr)
}

func (b *testBuilder) constInt(block *ir.Block, n int64) *ir.Value {
	return b.constLiteral(block, ir.Literal{Type: ir.IntType, Int: big.NewInt(n)})
}

func (b *testBuilder) constRaw(block *ir.Block, typ ir.Type, raw string) *ir.Value {
	return b.constLiteral(block, ir.Literal{Type: typ, Raw: raw})
}

func (b *testBuilder) constBool(block *ir.Block, v bool) *ir.Value {
	return b.constLiteral(block, ir.Literal{Type: ir.BoolType, Bool: v})
}

func (b *testBuilder) constNone(block *ir.Block) *ir.Value {
	return b.constLiteral(block, ir.Literal{Type: ir.NoneType})
}

func (b *testBuilder) constFloat(block *ir.Block, v float64) *ir.Value {
	return b.constLiteral(block, ir.Literal{Type: ir.FloatType, Float: v})
}

func (b *testBuilder) constStr(block *ir.Block, v string) *ir.Value {
	return b.constLiteral(block, ir.Literal{Type: ir.StrType, Str: v})
}

func (b *testBuilder) loadGlobal(block *ir.Block, name string) *ir.Value {
	instr := b.emit(block, ir.OpLoadGlobal)
	instr.Name = name
	return b.value(ir.DynType, instr)
}

func (b *testBuilder) binary(block *ir.Block, op ir.BinaryOp, left, right *ir.Value) *ir.Instruction {
	instr := b.emit(block, ir.OpBinary)
	instr.Int = int(op)
	instr.Args = []*ir.Value{left, right}
	b.value(ir.DynType, instr)
	return instr
}

func (b *testBuilder) unary(block *ir.Block, op ir.UnaryOp, operand *ir.Value) *ir.Instruction {
	instr := b.emit(block, ir.OpUnary)
	instr.Int = int(op)
	instr.Args = []*ir.Value{operand}
	b.value(ir.DynType, instr)
	return instr
}

func (b *testBuilder) compare(block *ir.Block, op ir.CompareOp, left, right *ir.Value) *ir.Instruction {
	instr := b.emit(block, ir.OpCompare)
	instr.Int = int(op)
	instr.Args = []*ir.Value{left, right}
	b.value(ir.BoolType, instr)
	return instr
}

func (b *testBuilder) truth(block *ir.Block, operand *ir.Value) *ir.Instruction {
	instr := b.emit(block, ir.OpTruth)
	instr.Args = []*ir.Value{operand}
	b.value(ir.BoolType, instr)
	return instr
}

func (b *testBuilder) buildString(block *ir.Block, parts ...*ir.Value) *ir.Instruction {
	instr := b.emit(block, ir.OpBuildString)
	instr.Args = parts
	b.value(ir.StrType, instr)
	return instr
}

func (b *testBuilder) call(block *ir.Block, callee *ir.Value, args ...ir.CallArg) *ir.Instruction {
	instr := b.emit(block, ir.OpCall)
	instr.Args = []*ir.Value{callee}
	instr.Call = args
	b.value(ir.DynType, instr)
	return instr
}

func (b *testBuilder) storeLocal(block *ir.Block, slot *ir.Slot, value *ir.Value) *ir.Instruction {
	instr := b.emit(block, ir.OpStoreLocal)
	instr.Slot = slot
	instr.Args = []*ir.Value{value}
	return instr
}

func (b *testBuilder) loadLocal(block *ir.Block, slot *ir.Slot) *ir.Instruction {
	instr := b.emit(block, ir.OpLoadLocal)
	instr.Slot = slot
	b.value(slot.Type, instr)
	return instr
}

func (b *testBuilder) deleteLocal(block *ir.Block, slot *ir.Slot) *ir.Instruction {
	instr := b.emit(block, ir.OpDeleteLocal)
	instr.Slot = slot
	return instr
}

func (b *testBuilder) jump(block *ir.Block, target *ir.Block) *ir.Instruction {
	instr := b.emit(block, ir.OpJump)
	instr.Blocks = []*ir.Block{target}
	return instr
}

func (b *testBuilder) branch(block *ir.Block, cond *ir.Value, then, otherwise *ir.Block) *ir.Instruction {
	instr := b.emit(block, ir.OpBranch)
	instr.Args = []*ir.Value{cond}
	instr.Blocks = []*ir.Block{then, otherwise}
	return instr
}

func (b *testBuilder) ret(block *ir.Block, value *ir.Value) *ir.Instruction {
	instr := b.emit(block, ir.OpReturn)
	if value != nil {
		instr.Args = []*ir.Value{value}
	}
	return instr
}

func (b *testBuilder) nop(block *ir.Block) *ir.Instruction {
	return b.emit(block, ir.OpNop)
}

func (b *testBuilder) span(instr *ir.Instruction, start, end int) *ir.Instruction {
	instr.Span = source.Range{Start: start, End: end}
	return instr
}

func bigInt(n int64) *big.Int { return big.NewInt(n) }
