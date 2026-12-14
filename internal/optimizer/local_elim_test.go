package optimizer

import (
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func storeSlot(b *testBuilder, block *ir.Block, op ir.Op, slot *ir.Slot, value *ir.Value) *ir.Instruction {
	instr := b.emit(block, op)
	instr.Slot = slot
	instr.Args = []*ir.Value{value}
	return instr
}

func loadSlot(b *testBuilder, block *ir.Block, op ir.Op, slot *ir.Slot) *ir.Instruction {
	instr := b.emit(block, op)
	instr.Slot = slot
	b.value(slot.Type, instr)
	return instr
}

func countOp(fn *ir.Function, op ir.Op) int {
	n := 0
	for _, block := range fn.Blocks {
		for _, instr := range block.Instructions {
			if instr.Op == op {
				n++
			}
		}
	}
	return n
}

func runLocalElim(t *testing.T, b *testBuilder) int {
	t.Helper()
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("test program is invalid: %v\n%s", err, ir.Sprint(b.program))
	}
	changes, err := eliminateLocals(b.program)
	if err != nil {
		t.Fatalf("eliminateLocals: %v", err)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("eliminated program is invalid: %v\n%s", err, ir.Sprint(b.program))
	}
	return changes
}

func TestEliminateDeadLocalStore(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	b.ret(b.entry, nil)
	if changes := runLocalElim(t, b); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if got := countOp(b.fn, ir.OpStoreLocal); got != 0 {
		t.Fatalf("STORE_LOCAL count = %d, want 0", got)
	}
}

func TestEliminateDeadLocalStoreBeforeOverwrite(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	b.storeLocal(b.entry, x, b.constInt(b.entry, 2))
	load := b.loadLocal(b.entry, x)
	b.ret(b.entry, load.Results[0])
	if changes := runLocalElim(t, b); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if got := countOp(b.fn, ir.OpStoreLocal); got != 1 {
		t.Fatalf("STORE_LOCAL count = %d, want 1", got)
	}
	if got := countOp(b.fn, ir.OpLoadLocal); got != 1 {
		t.Fatalf("LOAD_LOCAL count = %d, want 1", got)
	}
}

func TestEliminateDeadLocalStoreAcrossBranches(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	thenBlock := b.newBlock("then")
	elseBlock := b.newBlock("else")
	merge := b.newBlock("merge")
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	b.branch(b.entry, b.loadGlobal(b.entry, "cond"), thenBlock, elseBlock)
	b.storeLocal(thenBlock, x, b.constInt(thenBlock, 2))
	b.jump(thenBlock, merge)
	b.storeLocal(elseBlock, x, b.constInt(elseBlock, 3))
	b.jump(elseBlock, merge)
	load := b.loadLocal(merge, x)
	b.ret(merge, load.Results[0])
	if changes := runLocalElim(t, b); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if got := countOp(b.fn, ir.OpStoreLocal); got != 2 {
		t.Fatalf("STORE_LOCAL count = %d, want 2", got)
	}
}

func TestEliminateDeadLocalStoreInProtectedBlockWhenHandlerDoesNotRead(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	handler := b.newBlock("handler")
	normal := b.newBlock("normal")
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	b.fn.Regions = []*ir.ExceptionRegion{region}
	b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	b.loadGlobal(b.entry, "may_raise")
	b.jump(b.entry, normal)
	b.ret(normal, nil)
	caught := b.emit(handler, ir.OpCatch)
	b.value(ir.DynType, caught)
	b.ret(handler, caught.Results[0])
	if changes := runLocalElim(t, b); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if got := countOp(b.fn, ir.OpStoreLocal); got != 0 {
		t.Fatalf("STORE_LOCAL count = %d, want 0", got)
	}
}

func TestForwardLocalLoad(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	value := b.loadGlobal(b.entry, "value")
	b.storeLocal(b.entry, x, value)
	load := b.loadLocal(b.entry, x)
	b.ret(b.entry, load.Results[0])
	if changes := runLocalElim(t, b); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if got := countOp(b.fn, ir.OpLoadLocal); got != 0 {
		t.Fatalf("LOAD_LOCAL count = %d, want 0", got)
	}
	ret := b.entry.Instructions[len(b.entry.Instructions)-1]
	if ret.Op != ir.OpReturn || len(ret.Args) != 1 || ret.Args[0] != value {
		t.Fatalf("return does not use the stored value: %s", ir.Sprint(b.program))
	}
}

func TestForwardLocalLoadAcrossBlocksAndJoin(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	thenBlock := b.newBlock("then")
	elseBlock := b.newBlock("else")
	merge := b.newBlock("merge")
	value := b.loadGlobal(b.entry, "value")
	b.storeLocal(b.entry, x, value)
	b.branch(b.entry, b.loadGlobal(b.entry, "cond"), thenBlock, elseBlock)
	b.jump(thenBlock, merge)
	b.jump(elseBlock, merge)
	load := b.loadLocal(merge, x)
	b.ret(merge, load.Results[0])
	if changes := runLocalElim(t, b); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if got := countOp(b.fn, ir.OpLoadLocal); got != 0 {
		t.Fatalf("LOAD_LOCAL count = %d, want 0", got)
	}
	ret := merge.Instructions[len(merge.Instructions)-1]
	if ret.Op != ir.OpReturn || len(ret.Args) != 1 || ret.Args[0] != value {
		t.Fatalf("return does not use the stored value: %s", ir.Sprint(b.program))
	}
}

func TestRemoveUnusedBoundLocalLoad(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	param := b.newSlot("x", ir.LocalSlot, ir.DynType)
	param.Param = ir.PositionalParam
	b.fn.Params = []*ir.Slot{param}
	b.loadLocal(b.entry, param)
	b.ret(b.entry, nil)
	if changes := runLocalElim(t, b); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if got := countOp(b.fn, ir.OpLoadLocal); got != 0 {
		t.Fatalf("LOAD_LOCAL count = %d, want 0", got)
	}
}

func TestEliminateLocalsDoesNotFire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(*testBuilder)
		op    ir.Op
	}{
		{
			"captured_cell_store",
			func(b *testBuilder) {
				cell := b.newSlot("x", ir.CellSlot, ir.DynType)
				storeSlot(b, b.entry, ir.OpStoreCell, cell, b.constInt(b.entry, 1))
				b.ret(b.entry, nil)
			},
			ir.OpStoreCell,
		},
		{
			"free_slot_store",
			func(b *testBuilder) {
				free := b.newSlot("x", ir.FreeSlot, ir.DynType)
				storeSlot(b, b.entry, ir.OpStoreFree, free, b.constInt(b.entry, 1))
				b.ret(b.entry, nil)
			},
			ir.OpStoreFree,
		},
		{
			"global_store",
			func(b *testBuilder) {
				value := b.constInt(b.entry, 1)
				instr := b.emit(b.entry, ir.OpStoreGlobal)
				instr.Name = "x"
				instr.Args = []*ir.Value{value}
				b.ret(b.entry, nil)
			},
			ir.OpStoreGlobal,
		},
		{
			"attribute_store",
			func(b *testBuilder) {
				object := b.loadGlobal(b.entry, "obj")
				value := b.constInt(b.entry, 1)
				instr := b.emit(b.entry, ir.OpStoreAttr)
				instr.Name = "x"
				instr.Args = []*ir.Value{object, value}
				b.ret(b.entry, nil)
			},
			ir.OpStoreAttr,
		},
		{
			"item_store",
			func(b *testBuilder) {
				object := b.loadGlobal(b.entry, "obj")
				key := b.loadGlobal(b.entry, "key")
				value := b.constInt(b.entry, 1)
				instr := b.emit(b.entry, ir.OpStoreItem)
				instr.Args = []*ir.Value{object, key, value}
				b.ret(b.entry, nil)
			},
			ir.OpStoreItem,
		},
		{
			"raising_call_rhs",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				callee := b.loadGlobal(b.entry, "f")
				call := b.call(b.entry, callee)
				b.storeLocal(b.entry, x, call.Results[0])
				b.ret(b.entry, nil)
			},
			ir.OpStoreLocal,
		},
		{
			"raising_binary_rhs",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				expr := b.binary(b.entry, ir.BinaryAdd, b.loadGlobal(b.entry, "a"), b.loadGlobal(b.entry, "b"))
				b.storeLocal(b.entry, x, expr.Results[0])
				b.ret(b.entry, nil)
			},
			ir.OpStoreLocal,
		},
		{
			"raising_load_global_rhs",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				b.storeLocal(b.entry, x, b.loadGlobal(b.entry, "value"))
				b.ret(b.entry, nil)
			},
			ir.OpStoreLocal,
		},
		{
			"deleted_local",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				b.deleteLocal(b.entry, x)
				b.ret(b.entry, nil)
			},
			ir.OpDeleteLocal,
		},
		{
			"store_before_handler_reading_slot",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				handler := b.newBlock("handler")
				normal := b.newBlock("normal")
				region := &ir.ExceptionRegion{ID: 1, Handler: handler}
				b.fn.Regions = []*ir.ExceptionRegion{region}
				b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				b.loadGlobal(b.entry, "may_raise")
				b.jump(b.entry, normal)
				b.ret(normal, nil)
				caught := b.emit(handler, ir.OpCatch)
				b.value(ir.DynType, caught)
				load := b.loadLocal(handler, x)
				b.ret(handler, load.Results[0])
			},
			ir.OpStoreLocal,
		},
		{
			"handler_does_not_forward_entry_store",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				handler := b.newBlock("handler")
				normal := b.newBlock("normal")
				region := &ir.ExceptionRegion{ID: 1, Handler: handler}
				b.fn.Regions = []*ir.ExceptionRegion{region}
				b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
				value := b.loadGlobal(b.entry, "value")
				b.storeLocal(b.entry, x, value)
				b.loadGlobal(b.entry, "may_raise")
				b.jump(b.entry, normal)
				b.ret(normal, nil)
				caught := b.emit(handler, ir.OpCatch)
				b.value(ir.DynType, caught)
				load := b.loadLocal(handler, x)
				b.ret(handler, load.Results[0])
			},
			ir.OpLoadLocal,
		},
		{
			"live_store_across_branch",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				thenBlock := b.newBlock("then")
				elseBlock := b.newBlock("else")
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				b.branch(b.entry, b.loadGlobal(b.entry, "cond"), thenBlock, elseBlock)
				load := b.loadLocal(thenBlock, x)
				b.ret(thenBlock, load.Results[0])
				b.ret(elseBlock, nil)
			},
			ir.OpStoreLocal,
		},
		{
			"live_store_in_loop",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				loop := b.newBlock("loop")
				exit := b.newBlock("exit")
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				b.jump(b.entry, loop)
				load := b.loadLocal(loop, x)
				b.branch(loop, load.Results[0], loop, exit)
				b.ret(exit, nil)
			},
			ir.OpStoreLocal,
		},
		{
			"join_with_different_values",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				thenBlock := b.newBlock("then")
				elseBlock := b.newBlock("else")
				merge := b.newBlock("merge")
				v1 := b.loadGlobal(b.entry, "a")
				v2 := b.loadGlobal(b.entry, "b")
				b.branch(b.entry, b.loadGlobal(b.entry, "cond"), thenBlock, elseBlock)
				b.storeLocal(thenBlock, x, v1)
				b.jump(thenBlock, merge)
				b.storeLocal(elseBlock, x, v2)
				b.jump(elseBlock, merge)
				load := b.loadLocal(merge, x)
				b.ret(merge, load.Results[0])
			},
			ir.OpLoadLocal,
		},
		{
			"pattern_capture_invalidates_load_forwarding",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				success := b.newBlock("success")
				failure := b.newBlock("failure")
				merge := b.newBlock("merge")
				value := b.loadGlobal(b.entry, "value")
				b.storeLocal(b.entry, x, value)
				subject := b.loadGlobal(b.entry, "subject")
				// MATCH_PATTERN is a terminator, so put it in its own block
				// after the setup instructions.
				matchBlock := b.newBlock("match")
				b.jump(b.entry, matchBlock)
				match := b.emit(matchBlock, ir.OpMatchPattern)
				match.Args = []*ir.Value{subject}
				match.Blocks = []*ir.Block{success, failure}
				match.Pattern = &ir.Pattern{
					Kind:    ir.PatternAs,
					Capture: &ir.Capture{Name: "x", Store: ir.StoreLocal, Slot: x},
				}
				b.jump(success, merge)
				b.jump(failure, merge)
				load := b.loadLocal(merge, x)
				b.ret(merge, load.Results[0])
			},
			ir.OpLoadLocal,
		},
		{
			"unused_unbound_load",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				b.loadLocal(b.entry, x)
				b.ret(b.entry, nil)
			},
			ir.OpLoadLocal,
		},
		{
			"typed_slot_mismatch_not_forwarded",
			func(b *testBuilder) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				load := b.loadLocal(b.entry, x)
				b.ret(b.entry, load.Results[0])
			},
			ir.OpLoadLocal,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := newTestModule()
			tt.build(b)
			if changes := runLocalElim(t, b); changes != 0 {
				t.Fatalf("changes = %d, want 0\n%s", changes, ir.Sprint(b.program))
			}
			if got := countOp(b.fn, tt.op); got == 0 {
				t.Fatalf("%s count = 0, want instruction retained\n%s", tt.op, ir.Sprint(b.program))
			}
		})
	}
}

func TestEliminateLocalsKeepsDeletionAndStoreBeforeIt(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	b.deleteLocal(b.entry, x)
	b.ret(b.entry, nil)
	if changes := runLocalElim(t, b); changes != 0 {
		t.Fatalf("changes = %d, want 0", changes)
	}
	if got := countOp(b.fn, ir.OpStoreLocal); got != 1 {
		t.Fatalf("STORE_LOCAL count = %d, want 1", got)
	}
	if got := countOp(b.fn, ir.OpDeleteLocal); got != 1 {
		t.Fatalf("DELETE_LOCAL count = %d, want 1", got)
	}
}

func TestOptimizeIncludesLocalElimination(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	b.ret(b.entry, b.constInt(b.entry, 7))
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Optimize(b.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("optimised program is invalid: %v", err)
	}
	if got := countOp(b.fn, ir.OpStoreLocal); got != 0 {
		t.Fatalf("STORE_LOCAL count = %d, want 0\n%s", got, ir.Sprint(b.program))
	}
}
