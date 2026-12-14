package optimizer

import (
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func TestPropagateConstantsReplacesLoad(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	b.storeLocal(b.entry, x, b.constInt(b.entry, 2))
	load := b.loadLocal(b.entry, x)
	sum := b.binary(b.entry, ir.BinaryAdd, load.Results[0], b.constInt(b.entry, 3))
	b.ret(b.entry, sum.Results[0])
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := propagateConstants(b.program)
	if err != nil {
		t.Fatalf("propagateConstants: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if load.Op != ir.OpConst {
		t.Fatalf("load op = %s, want CONST", load.Op)
	}
	if !sameLiteral(load.Literal, ir.Literal{Type: ir.IntType, Int: bigInt(2)}) {
		t.Fatalf("load literal = %s", literalDebug(load.Literal))
	}
	if got := load.Results[0].Type; got != ir.IntType {
		t.Fatalf("load result type = %s, want Int", got)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("propagated program is invalid: %v", err)
	}

	if _, err := foldConstants(b.program); err != nil {
		t.Fatalf("foldConstants: %v", err)
	}
	if sum.Op != ir.OpConst || !sameLiteral(sum.Literal, ir.Literal{Type: ir.IntType, Int: bigInt(5)}) {
		t.Fatalf("sum was not folded through propagation: %s %s", sum.Op, literalDebug(sum.Literal))
	}
}

func TestPropagateConstantsDecodesRawLiterals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value ir.Literal
		want  ir.Literal
	}{
		{
			"decoded_string",
			ir.Literal{Type: ir.StrType, Raw: `"""a
b""" "c\x41"`},
			ir.Literal{Type: ir.StrType, Str: "a\nb" + "cA"},
		},
		{
			"big_integer",
			ir.Literal{Type: ir.IntType, Raw: "1329227995784915872903807060280344576"},
			ir.Literal{Type: ir.IntType, Int: mustBigInt("1329227995784915872903807060280344576")},
		},
	}
	for _, tt := range cases {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := newTestModule()
			x := b.newSlot("x", ir.LocalSlot, ir.DynType)
			b.storeLocal(b.entry, x, b.constLiteral(b.entry, tt.value))
			load := b.loadLocal(b.entry, x)
			b.ret(b.entry, load.Results[0])
			if err := ir.Verify(b.program); err != nil {
				t.Fatalf("verify: %v", err)
			}
			changes, err := propagateConstants(b.program)
			if err != nil {
				t.Fatalf("propagateConstants: %v", err)
			}
			if changes != 1 {
				t.Fatalf("changes = %d, want 1", changes)
			}
			if !sameLiteral(load.Literal, tt.want) {
				t.Fatalf("load literal = %s, want %s", literalDebug(load.Literal), literalDebug(tt.want))
			}
		})
	}
}

func TestPropagateConstantsDoesNotFire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(*testBuilder) (*ir.Instruction, *ir.Instruction)
	}{
		{
			"dynamic_store",
			func(b *testBuilder) (*ir.Instruction, *ir.Instruction) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				b.storeLocal(b.entry, x, b.loadGlobal(b.entry, "value"))
				load := b.loadLocal(b.entry, x)
				b.ret(b.entry, load.Results[0])
				return nil, load
			},
		},
		{
			"deleted_local",
			func(b *testBuilder) (*ir.Instruction, *ir.Instruction) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				b.deleteLocal(b.entry, x)
				load := b.loadLocal(b.entry, x)
				b.ret(b.entry, load.Results[0])
				return nil, load
			},
		},
		{
			"join_disagreement",
			func(b *testBuilder) (*ir.Instruction, *ir.Instruction) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				thenBlock := b.newBlock("then")
				elseBlock := b.newBlock("else")
				merge := b.newBlock("merge")
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				b.branch(b.entry, b.loadGlobal(b.entry, "cond"), thenBlock, elseBlock)
				b.jump(thenBlock, merge)
				b.storeLocal(elseBlock, x, b.constInt(elseBlock, 2))
				b.jump(elseBlock, merge)
				load := b.loadLocal(merge, x)
				b.ret(merge, load.Results[0])
				return nil, load
			},
		},
		{
			"exception_handler",
			func(b *testBuilder) (*ir.Instruction, *ir.Instruction) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				handler := b.newBlock("handler")
				normal := b.newBlock("normal")
				region := &ir.ExceptionRegion{ID: 1, Handler: handler}
				b.fn.Regions = []*ir.ExceptionRegion{region}
				b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				b.jump(b.entry, normal)
				b.ret(normal, nil)
				load := b.loadLocal(handler, x)
				b.ret(handler, load.Results[0])
				return nil, load
			},
		},
		{
			"pattern_capture",
			func(b *testBuilder) (*ir.Instruction, *ir.Instruction) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				success := b.newBlock("success")
				failure := b.newBlock("failure")
				merge := b.newBlock("merge")
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				subject := b.loadGlobal(b.entry, "value")
				match := b.emit(b.entry, ir.OpMatchPattern)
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
				return match, load
			},
		},
		{
			"narrow_to_typed_store",
			func(b *testBuilder) (*ir.Instruction, *ir.Instruction) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				s := b.newSlot("s", ir.LocalSlot, ir.StrType)
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				load := b.loadLocal(b.entry, x)
				b.storeLocal(b.entry, s, load.Results[0])
				b.ret(b.entry, nil)
				return nil, load
			},
		},
		{
			"narrow_to_branch_condition",
			func(b *testBuilder) (*ir.Instruction, *ir.Instruction) {
				x := b.newSlot("x", ir.LocalSlot, ir.DynType)
				thenBlock := b.newBlock("then")
				elseBlock := b.newBlock("else")
				b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
				load := b.loadLocal(b.entry, x)
				b.branch(b.entry, load.Results[0], thenBlock, elseBlock)
				b.ret(thenBlock, nil)
				b.ret(elseBlock, nil)
				return nil, load
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := newTestModule()
			_, load := tt.build(b)
			if err := ir.Verify(b.program); err != nil {
				t.Fatalf("test program is invalid: %v\n%s", err, ir.Sprint(b.program))
			}
			changes, err := propagateConstants(b.program)
			if err != nil {
				t.Fatalf("propagateConstants: %v", err)
			}
			if changes != 0 {
				t.Fatalf("changes = %d, want 0", changes)
			}
			if load.Op != ir.OpLoadLocal {
				t.Fatalf("load op = %s, want LOAD_LOCAL", load.Op)
			}
		})
	}
}

func TestPropagateConstantsThroughLoopBackEdge(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	loop := b.newBlock("loop")
	exit := b.newBlock("exit")
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	b.jump(b.entry, loop)
	load := b.loadLocal(loop, x)
	_ = load
	b.branch(loop, b.loadGlobal(loop, "cond"), loop, exit)
	b.ret(exit, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := propagateConstants(b.program)
	if err != nil {
		t.Fatalf("propagateConstants: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if load.Op != ir.OpConst {
		t.Fatalf("load op = %s, want CONST", load.Op)
	}
}

func TestPropagateConstantsUsesOnlyPrecedingStores(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	first := b.loadLocal(b.entry, x)
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	second := b.loadLocal(b.entry, x)
	b.ret(b.entry, second.Results[0])
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := propagateConstants(b.program)
	if err != nil {
		t.Fatalf("propagateConstants: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if first.Op != ir.OpLoadLocal {
		t.Fatalf("first load op = %s, want LOAD_LOCAL", first.Op)
	}
	if second.Op != ir.OpConst {
		t.Fatalf("second load op = %s, want CONST", second.Op)
	}
}
