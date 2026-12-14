package optimizer

import (
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// inlineCallee is a tiny independent builder for a child function unit with
// its own per-function ID spaces.
type inlineCallee struct {
	fn        *ir.Function
	nextValue int
	nextBlock int
	nextSlot  int
}

func newInlineCallee(b *testBuilder, name string, params ...string) *inlineCallee {
	fnID := 1
	for _, existing := range b.program.Functions {
		if existing.ID >= fnID {
			fnID = existing.ID + 1
		}
	}
	fn := &ir.Function{
		ID:       fnID,
		Name:     name,
		Qualname: name,
		Kind:     ir.FunctionUnit,
		Parent:   b.fn,
	}
	b.fn.Children = append(b.fn.Children, fn)
	b.program.Functions = append(b.program.Functions, fn)
	c := &inlineCallee{fn: fn, nextValue: 1, nextBlock: 1, nextSlot: 1}
	entry := c.newBlock("entry")
	fn.Entry = entry
	for _, param := range params {
		slot := c.slot(param, ir.LocalSlot, ir.DynType, ir.PositionalParam)
		fn.Params = append(fn.Params, slot)
	}
	return c
}

func (c *inlineCallee) newBlock(name string) *ir.Block {
	block := &ir.Block{ID: c.nextBlock, Name: name, Function: c.fn}
	c.nextBlock++
	c.fn.Blocks = append(c.fn.Blocks, block)
	return block
}

func (c *inlineCallee) slot(name string, kind ir.SlotKind, typ ir.Type, param ir.ParamKind) *ir.Slot {
	slot := &ir.Slot{ID: c.nextSlot, Name: name, Kind: kind, Type: typ, Param: param}
	c.nextSlot++
	c.fn.Slots = append(c.fn.Slots, slot)
	return slot
}

func (c *inlineCallee) param(name string) *ir.Slot {
	for _, slot := range c.fn.Params {
		if slot.Name == name {
			return slot
		}
	}
	return nil
}

func (c *inlineCallee) emit(block *ir.Block, op ir.Op) *ir.Instruction {
	instr := &ir.Instruction{Op: op}
	block.Instructions = append(block.Instructions, instr)
	return instr
}

func (c *inlineCallee) value(typ ir.Type, def *ir.Instruction) *ir.Value {
	value := &ir.Value{ID: c.nextValue, Type: typ, Def: def}
	c.nextValue++
	def.Results = append(def.Results, value)
	return value
}

func (c *inlineCallee) constInt(block *ir.Block, n int64) *ir.Value {
	instr := c.emit(block, ir.OpConst)
	instr.Literal = ir.Literal{Type: ir.IntType, Int: bigInt(n)}
	return c.value(ir.IntType, instr)
}

func (c *inlineCallee) constBool(block *ir.Block, v bool) *ir.Value {
	instr := c.emit(block, ir.OpConst)
	instr.Literal = ir.Literal{Type: ir.BoolType, Bool: v}
	return c.value(ir.BoolType, instr)
}

func (c *inlineCallee) constNone(block *ir.Block) *ir.Value {
	instr := c.emit(block, ir.OpConst)
	instr.Literal = ir.Literal{Type: ir.NoneType}
	return c.value(ir.NoneType, instr)
}

func (c *inlineCallee) loadLocal(block *ir.Block, slot *ir.Slot) *ir.Value {
	instr := c.emit(block, ir.OpLoadLocal)
	instr.Slot = slot
	return c.value(slot.Type, instr)
}

func (c *inlineCallee) storeLocal(block *ir.Block, slot *ir.Slot, value *ir.Value) *ir.Instruction {
	instr := c.emit(block, ir.OpStoreLocal)
	instr.Slot = slot
	instr.Args = []*ir.Value{value}
	return instr
}

func (c *inlineCallee) ret(block *ir.Block, value *ir.Value) *ir.Instruction {
	instr := c.emit(block, ir.OpReturn)
	if value != nil {
		instr.Args = []*ir.Value{value}
	}
	return instr
}

func (c *inlineCallee) jump(block *ir.Block, target *ir.Block) *ir.Instruction {
	instr := c.emit(block, ir.OpJump)
	instr.Blocks = []*ir.Block{target}
	return instr
}

func (c *inlineCallee) branch(block *ir.Block, cond *ir.Value, yes, no *ir.Block) *ir.Instruction {
	instr := c.emit(block, ir.OpBranch)
	instr.Args = []*ir.Value{cond}
	instr.Blocks = []*ir.Block{yes, no}
	return instr
}

func (c *inlineCallee) compare(block *ir.Block, op ir.CompareOp, left, right *ir.Value) *ir.Value {
	instr := c.emit(block, ir.OpCompare)
	instr.Int = int(op)
	instr.Args = []*ir.Value{left, right}
	return c.value(ir.BoolType, instr)
}

func (c *inlineCallee) truth(block *ir.Block, operand *ir.Value) *ir.Value {
	instr := c.emit(block, ir.OpTruth)
	instr.Args = []*ir.Value{operand}
	return c.value(ir.BoolType, instr)
}

func (c *inlineCallee) nop(block *ir.Block) *ir.Instruction {
	return c.emit(block, ir.OpNop)
}

func (c *inlineCallee) binary(block *ir.Block, op ir.BinaryOp, left, right *ir.Value) *ir.Value {
	instr := c.emit(block, ir.OpBinary)
	instr.Int = int(op)
	instr.Args = []*ir.Value{left, right}
	return c.value(ir.DynType, instr)
}

func (c *inlineCallee) call(block *ir.Block, callee *ir.Value, args ...*ir.Value) *ir.Value {
	instr := c.emit(block, ir.OpCall)
	instr.Args = []*ir.Value{callee}
	for _, arg := range args {
		instr.Call = append(instr.Call, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
	}
	return c.value(ir.DynType, instr)
}

func attachMakeFunction(b *testBuilder, block *ir.Block, c *inlineCallee) *ir.Instruction {
	instr := b.emit(block, ir.OpMakeFunction)
	instr.Func = c.fn
	b.value(ir.DynType, instr)
	return instr
}

func makeIdentityCallee(b *testBuilder, name string) *inlineCallee {
	c := newInlineCallee(b, name, "x")
	c.ret(c.fn.Entry, c.loadLocal(c.fn.Entry, c.param("x")))
	return c
}

func positionalArgs(values ...*ir.Value) []ir.CallArg {
	args := make([]ir.CallArg, 0, len(values))
	for _, value := range values {
		args = append(args, ir.CallArg{Value: value, Kind: ir.PositionalArg})
	}
	return args
}

func verifyInlineTestProgram(t *testing.T, p *ir.Program) {
	t.Helper()
	if err := ir.Verify(p); err != nil {
		t.Fatalf("test program is invalid: %v\n%s", err, ir.Sprint(p))
	}
}

func TestInlineSimpleFunction(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := newInlineCallee(b, "answer")
	answer := callee.constInt(callee.fn.Entry, 42)
	callee.ret(callee.fn.Entry, answer)
	originalConst := callee.fn.Entry.Instructions[0]
	fval := attachMakeFunction(b, b.entry, callee).Results[0]
	call := b.call(b.entry, fval)
	b.ret(b.entry, call.Results[0])
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	verifyInlineTestProgram(t, b.program)
	if hasOp(b.fn, ir.OpCall) {
		t.Fatalf("caller still contains a CALL:\n%s", ir.Sprint(b.program))
	}
	if len(callee.fn.Blocks) != 1 || callee.fn.Entry.Instructions[0] != originalConst ||
		callee.fn.Entry.Instructions[0].Results[0] != answer {
		t.Fatalf("callee IR was mutated:\n%s", ir.Sprint(b.program))
	}
	// The cloned constant must be a fresh value and fresh instruction.
	cloned := findConstInt(fnBlocks(b.fn), 42)
	if cloned == nil || cloned == originalConst || cloned.Results[0] == answer {
		t.Fatalf("expected a fresh cloned constant instruction in the caller:\n%s", ir.Sprint(b.program))
	}
}

func TestInlineIdentityAndOptimize(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := makeIdentityCallee(b, "identity")
	fval := attachMakeFunction(b, b.entry, callee).Results[0]
	arg := b.constInt(b.entry, 7)
	call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
	b.ret(b.entry, call.Results[0])
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	verifyInlineTestProgram(t, b.program)
	if hasOp(b.fn, ir.OpCall) {
		t.Fatalf("caller still contains a CALL:\n%s", ir.Sprint(b.program))
	}
	wrapper := findBlockByName(b.fn, "inline.entry")
	if wrapper == nil || len(wrapper.Instructions) != 2 ||
		wrapper.Instructions[0].Op != ir.OpStoreLocal || wrapper.Instructions[0].Args[0] != arg {
		t.Fatalf("wrapper did not store the positional argument before entering the body:\n%s", ir.Sprint(b.program))
	}
	if err := Optimize(b.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	verifyInlineTestProgram(t, b.program)
	if hasOp(b.fn, ir.OpCall) {
		t.Fatalf("optimised caller still contains a CALL:\n%s", ir.Sprint(b.program))
	}
}

func TestInlineMultipleReturns(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := newInlineCallee(b, "pick", "x")
	entry := callee.fn.Entry
	x := callee.param("x")
	y := callee.slot("y", ir.LocalSlot, ir.DynType, ir.NoParam)
	loadX := callee.loadLocal(entry, x)
	callee.storeLocal(entry, y, loadX)
	cmp := callee.compare(entry, ir.CompareIs, loadX, callee.constNone(entry))
	cond := callee.truth(entry, cmp)
	yesBlock := callee.newBlock("is_none")
	noBlock := callee.newBlock("not_none")
	callee.branch(entry, cond, yesBlock, noBlock)
	callee.ret(yesBlock, callee.loadLocal(yesBlock, y))
	callee.ret(noBlock, callee.constInt(noBlock, 1))

	fval := attachMakeFunction(b, b.entry, callee).Results[0]
	arg := b.constInt(b.entry, 5)
	call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
	b.ret(b.entry, call.Results[0])
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	verifyInlineTestProgram(t, b.program)
	if hasOp(b.fn, ir.OpCall) {
		t.Fatalf("caller still contains a CALL:\n%s", ir.Sprint(b.program))
	}
	if got, want := len(b.fn.Blocks), 1+1+3+1; got != want {
		t.Fatalf("caller blocks = %d, want %d:\n%s", got, want, ir.Sprint(b.program))
	}
	retStores := 0
	retLoads := 0
	for _, block := range b.fn.Blocks {
		for _, instr := range block.Instructions {
			if instr.Op == ir.OpStoreLocal && instr.Slot != nil && instr.Slot.Name == ".inline.ret" {
				retStores++
			}
			if instr.Op == ir.OpLoadLocal && instr.Slot != nil && instr.Slot.Name == ".inline.ret" {
				retLoads++
			}
		}
	}
	if retStores != 2 || retLoads != 1 {
		t.Fatalf("return slots: stores=%d loads=%d, want 2 and 1:\n%s", retStores, retLoads, ir.Sprint(b.program))
	}
}

func TestInlineGlobalDirectCall(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := makeIdentityCallee(b, "helper")
	fvalInstr := attachMakeFunction(b, b.entry, callee)
	store := b.emit(b.entry, ir.OpStoreGlobal)
	store.Name = "helper"
	store.Args = []*ir.Value{fvalInstr.Results[0]}
	loaded := b.loadGlobal(b.entry, "helper")
	arg := b.constInt(b.entry, 9)
	call := b.call(b.entry, loaded, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
	b.ret(b.entry, call.Results[0])
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	verifyInlineTestProgram(t, b.program)
	if hasOp(b.fn, ir.OpCall) {
		t.Fatalf("caller still contains a CALL:\n%s", ir.Sprint(b.program))
	}
}

func TestInlinePreservesArgumentEvaluationOrder(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := newInlineCallee(b, "second_of", "a", "b")
	entry := callee.fn.Entry
	callee.ret(entry, callee.loadLocal(entry, callee.param("b")))
	fval := attachMakeFunction(b, b.entry, callee).Results[0]

	firstCallee := b.loadGlobal(b.entry, "first")
	firstCall := b.call(b.entry, firstCallee)
	secondCallee := b.loadGlobal(b.entry, "second")
	secondCall := b.call(b.entry, secondCallee)
	call := b.call(b.entry, fval, positionalArgs(firstCall.Results[0], secondCall.Results[0])...)
	b.ret(b.entry, call.Results[0])
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	verifyInlineTestProgram(t, b.program)
	firstIndex, secondIndex := -1, -1
	for i, instr := range b.entry.Instructions {
		if instr == firstCall {
			firstIndex = i
		}
		if instr == secondCall {
			secondIndex = i
		}
		if instr == call {
			t.Fatalf("inlined CALL instruction is still present")
		}
	}
	if firstIndex < 0 || secondIndex < 0 || firstIndex >= secondIndex {
		t.Fatalf("argument side effects reordered: first=%d second=%d\n%s",
			firstIndex, secondIndex, ir.Sprint(b.program))
	}
	wrapper := findBlockByName(b.fn, "inline.entry")
	if wrapper == nil {
		t.Fatalf("missing inline entry block:\n%s", ir.Sprint(b.program))
	}
	stores := 0
	for _, instr := range wrapper.Instructions {
		if instr.Op == ir.OpStoreLocal {
			want := firstCall.Results[0]
			if stores == 1 {
				want = secondCall.Results[0]
			}
			if len(instr.Args) != 1 || instr.Args[0] != want {
				t.Fatalf("parameter store %d has wrong argument:\n%s", stores, ir.Sprint(b.program))
			}
			stores++
		}
	}
	if stores != 2 {
		t.Fatalf("parameter stores = %d, want 2:\n%s", stores, ir.Sprint(b.program))
	}
}

func TestInlinePreservesCallerExceptionRegion(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := makeIdentityCallee(b, "identity")
	handler := b.newBlock("handler")
	normal := b.newBlock("normal")
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	b.fn.Regions = []*ir.ExceptionRegion{region}
	b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
	fval := attachMakeFunction(b, b.entry, callee).Results[0]
	arg := b.constInt(b.entry, 3)
	call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
	b.jump(b.entry, normal)
	b.ret(normal, call.Results[0])
	b.ret(handler, b.constInt(handler, -1))
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	verifyInlineTestProgram(t, b.program)
	if len(b.fn.Regions) != 1 || b.fn.Regions[0] != region {
		t.Fatalf("exception region was lost")
	}
	if !containsBlock(b.fn, handler) || !containsBlock(b.fn, normal) {
		t.Fatalf("handler or normal block was lost")
	}
	for _, block := range b.fn.Blocks {
		if block.Name == "inline.continue" && !containsRegion(block.ExceptionRegions, region) {
			t.Fatalf("continuation lost the call block's exception region:\n%s", ir.Sprint(b.program))
		}
	}
}

func TestInlineMultipleCallSites(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := makeIdentityCallee(b, "identity")
	fval := attachMakeFunction(b, b.entry, callee).Results[0]
	arg1 := b.constInt(b.entry, 1)
	call1 := b.call(b.entry, fval, ir.CallArg{Value: arg1, Kind: ir.PositionalArg})
	_ = call1
	arg2 := b.constInt(b.entry, 2)
	call2 := b.call(b.entry, fval, ir.CallArg{Value: arg2, Kind: ir.PositionalArg})
	b.ret(b.entry, call2.Results[0])
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	if changes != 2 {
		t.Fatalf("changes = %d, want 2:\n%s", changes, ir.Sprint(b.program))
	}
	verifyInlineTestProgram(t, b.program)
	if hasOp(b.fn, ir.OpCall) {
		t.Fatalf("caller still contains a CALL:\n%s", ir.Sprint(b.program))
	}
}

func TestInlineGrowthBudget(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := newInlineCallee(b, "medium")
	for i := 0; i < 10; i++ {
		callee.nop(callee.fn.Entry)
	}
	callee.ret(callee.fn.Entry, callee.constInt(callee.fn.Entry, 1))
	fval := attachMakeFunction(b, b.entry, callee).Results[0]
	var last *ir.Instruction
	for i := 0; i < 100; i++ {
		last = b.call(b.entry, fval)
	}
	b.ret(b.entry, last.Results[0])
	verifyInlineTestProgram(t, b.program)

	changes, err := inlineFunctions(b.program)
	if err != nil {
		t.Fatalf("inlineFunctions: %v", err)
	}
	verifyInlineTestProgram(t, b.program)
	if changes == 0 || changes >= 100 {
		t.Fatalf("changes = %d, want a bounded positive number below 100", changes)
	}
	remaining := countOp(b.fn, ir.OpCall)
	if remaining == 0 {
		t.Fatalf("growth budget did not stop inlining; all 100 calls were expanded")
	}
}

func TestInlineMustNotFire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(t *testing.T) *ir.Program
	}{
		{
			name: "recursive_call_inside_callee",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "recursive")
				entry := callee.fn.Entry
				self := callee.emit(entry, ir.OpLoadGlobal)
				self.Name = "recursive"
				selfValue := callee.value(ir.DynType, self)
				result := callee.call(entry, selfValue)
				callee.ret(entry, result)
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "closure_cells",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "closure")
				callee.slot("captured", ir.CellSlot, ir.DynType, ir.NoParam)
				parentCell := b.newSlot("captured", ir.CellSlot, ir.DynType)
				makeInstr := attachMakeFunction(b, b.entry, callee)
				makeInstr.Cells = []ir.ClosureCell{{Name: "captured", Slot: parentCell}}
				fval := makeInstr.Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "defaults",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "with_default")
				defaultValue := b.constInt(b.entry, 5)
				makeInstr := attachMakeFunction(b, b.entry, callee)
				makeInstr.Defaults = []*ir.Value{defaultValue}
				fval := makeInstr.Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "keyword_argument",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "identity")
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.KeywordArg, Name: "x"})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "keyword_only_parameter",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "kwonly")
				callee.param("x").Param = ir.KeywordOnlyParam
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "vararg_parameter",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "varargs")
				callee.param("x").Param = ir.VarArgParam
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "raising_binary",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "add", "a", "b")
				entry := callee.fn.Entry
				sum := callee.binary(entry, ir.BinaryAdd,
					callee.loadLocal(entry, callee.param("a")),
					callee.loadLocal(entry, callee.param("b")))
				callee.ret(entry, sum)
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval,
					ir.CallArg{Value: b.constInt(b.entry, 1), Kind: ir.PositionalArg},
					ir.CallArg{Value: b.constInt(b.entry, 2), Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "explicit_raise",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "boom")
				entry := callee.fn.Entry
				exc := callee.constInt(entry, 1)
				raise := callee.emit(entry, ir.OpRaise)
				raise.Args = []*ir.Value{exc}
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "generator_flag",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "gen")
				callee.ret(callee.fn.Entry, callee.constInt(callee.fn.Entry, 1))
				callee.fn.IsGenerator = true
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "async_flag",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "coro")
				callee.ret(callee.fn.Entry, callee.constInt(callee.fn.Entry, 1))
				callee.fn.IsAsync = true
				callee.fn.IsCoroutine = true
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "indirect_call",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				calleeVal := b.loadGlobal(b.entry, "f")
				call := b.call(b.entry, calleeVal)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "large_body",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "large")
				entry := callee.fn.Entry
				for i := 0; i < maxInlineCalleeInstructions+1; i++ {
					callee.nop(entry)
				}
				callee.ret(entry, callee.constInt(entry, 1))
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "exception_region_in_callee",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "catchy")
				entry := callee.fn.Entry
				handler := callee.newBlock("handler")
				region := &ir.ExceptionRegion{ID: 1, Handler: handler}
				callee.fn.Regions = []*ir.ExceptionRegion{region}
				entry.ExceptionRegions = []*ir.ExceptionRegion{region}
				callee.ret(entry, callee.constInt(entry, 1))
				callee.ret(handler, nil)
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "unbound_local_load",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "unbound")
				entry := callee.fn.Entry
				local := callee.slot("x", ir.LocalSlot, ir.DynType, ir.NoParam)
				callee.ret(entry, callee.loadLocal(entry, local))
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "dynamic_truth",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "truthy", "x")
				entry := callee.fn.Entry
				cond := callee.truth(entry, callee.loadLocal(entry, callee.param("x")))
				yes := callee.newBlock("yes")
				no := callee.newBlock("no")
				callee.branch(entry, cond, yes, no)
				callee.ret(yes, callee.constInt(yes, 1))
				callee.ret(no, callee.constInt(no, 0))
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "equality_comparison",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "eq", "a", "b")
				entry := callee.fn.Entry
				result := callee.compare(entry, ir.CompareEq,
					callee.loadLocal(entry, callee.param("a")),
					callee.loadLocal(entry, callee.param("b")))
				callee.ret(entry, result)
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval,
					ir.CallArg{Value: b.constInt(b.entry, 1), Kind: ir.PositionalArg},
					ir.CallArg{Value: b.constInt(b.entry, 2), Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "dynamic_branch_condition",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "branchy", "x")
				entry := callee.fn.Entry
				yes := callee.newBlock("yes")
				no := callee.newBlock("no")
				callee.branch(entry, callee.loadLocal(entry, callee.param("x")), yes, no)
				callee.ret(yes, callee.constInt(yes, 1))
				callee.ret(no, callee.constInt(no, 0))
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "call_result_used_in_handler",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "identity")
				handler := b.newBlock("handler")
				normal := b.newBlock("normal")
				region := &ir.ExceptionRegion{ID: 1, Handler: handler}
				b.fn.Regions = []*ir.ExceptionRegion{region}
				b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.jump(b.entry, normal)
				b.ret(normal, call.Results[0])
				b.ret(handler, call.Results[0])
				return b.program
			},
		},
		{
			name: "suffix_value_used_after_handler",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "identity")
				handler := b.newBlock("handler")
				normal := b.newBlock("normal")
				merge := b.newBlock("merge")
				region := &ir.ExceptionRegion{ID: 1, Handler: handler}
				b.fn.Regions = []*ir.ExceptionRegion{region}
				b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				suffixValue := b.constInt(b.entry, 7)
				b.jump(b.entry, normal)
				b.jump(handler, merge)
				b.jump(normal, merge)
				b.ret(merge, suffixValue)
				return b.program
			},
		},
		{
			name: "return_type_mismatch",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := newInlineCallee(b, "flag")
				callee.ret(callee.fn.Entry, callee.constBool(callee.fn.Entry, true))
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				call.Results[0].Type = ir.IntType
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "wrong_arity",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "identity")
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				call := b.call(b.entry, fval)
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
		{
			name: "hidden_parameter",
			build: func(t *testing.T) *ir.Program {
				b := newTestModule()
				callee := makeIdentityCallee(b, "hidden")
				callee.param("x").Hidden = true
				fval := attachMakeFunction(b, b.entry, callee).Results[0]
				arg := b.constInt(b.entry, 1)
				call := b.call(b.entry, fval, ir.CallArg{Value: arg, Kind: ir.PositionalArg})
				b.ret(b.entry, call.Results[0])
				return b.program
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := tt.build(t)
			verifyInlineTestProgram(t, p)
			before := ir.Sprint(p)
			changes, err := inlineFunctions(p)
			if err != nil {
				t.Fatalf("inlineFunctions: %v", err)
			}
			if changes != 0 {
				t.Fatalf("changes = %d, want 0 (must not inline):\n%s", changes, ir.Sprint(p))
			}
			if after := ir.Sprint(p); after != before {
				t.Fatalf("program changed despite zero changes:\n--- before ---\n%s\n--- after ---\n%s", before, after)
			}
		})
	}
}

func hasOp(fn *ir.Function, op ir.Op) bool {
	return countOp(fn, op) != 0
}

func fnBlocks(fn *ir.Function) []*ir.Block { return fn.Blocks }

func findConstInt(blocks []*ir.Block, want int64) *ir.Instruction {
	for _, block := range blocks {
		for _, instr := range block.Instructions {
			if instr.Op == ir.OpConst && instr.Literal.Type == ir.IntType &&
				instr.Literal.Int != nil && instr.Literal.Int.Int64() == want {
				return instr
			}
		}
	}
	return nil
}

func findBlockByName(fn *ir.Function, name string) *ir.Block {
	for _, block := range fn.Blocks {
		if block.Name == name {
			return block
		}
	}
	return nil
}

func containsRegion(regions []*ir.ExceptionRegion, target *ir.ExceptionRegion) bool {
	for _, region := range regions {
		if region == target {
			return true
		}
	}
	return false
}
