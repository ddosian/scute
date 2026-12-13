package optimizer

import (
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func TestSimplifyBranchesOnConstant(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	thenBlock := b.newBlock("then")
	elseBlock := b.newBlock("else")
	cond := b.constBool(b.entry, true)
	term := b.branch(b.entry, cond, thenBlock, elseBlock)
	b.ret(thenBlock, b.constInt(thenBlock, 1))
	b.ret(elseBlock, b.constInt(elseBlock, 2))
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	if changes := simplifyBranches(b.fn); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if term.Op != ir.OpJump {
		t.Fatalf("terminator op = %s, want JUMP", term.Op)
	}
	if term.Blocks[0] != thenBlock {
		t.Fatalf("jump target = b%d, want b%d", term.Blocks[0].ID, thenBlock.ID)
	}
	if len(term.Args) != 0 {
		t.Fatalf("jump still has a condition operand")
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("simplified program is invalid: %v", err)
	}
}

func TestSimplifyBranchesDoesNotFire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(*testBuilder, *ir.Block) *ir.Instruction
	}{
		{
			"dynamic_condition",
			func(b *testBuilder, entry *ir.Block) *ir.Instruction {
				thenBlock := b.newBlock("then")
				elseBlock := b.newBlock("else")
				term := b.branch(entry, b.loadGlobal(entry, "cond"), thenBlock, elseBlock)
				b.ret(thenBlock, nil)
				b.ret(elseBlock, nil)
				return term
			},
		},
		{
			"distinct_targets_unknown_constant",
			func(b *testBuilder, entry *ir.Block) *ir.Instruction {
				thenBlock := b.newBlock("then")
				elseBlock := b.newBlock("else")
				truth := b.truth(entry, b.constRaw(entry, ir.StrType, `'a\n'`))
				term := b.branch(entry, truth.Results[0], thenBlock, elseBlock)
				b.ret(thenBlock, nil)
				b.ret(elseBlock, nil)
				return term
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := newTestModule()
			term := tt.build(b, b.entry)
			if err := ir.Verify(b.program); err != nil {
				t.Fatalf("test program is invalid: %v", err)
			}
			if changes := simplifyBranches(b.fn); changes != 0 {
				t.Fatalf("changes = %d, want 0", changes)
			}
			if term.Op != ir.OpBranch {
				t.Fatalf("terminator op = %s, want BRANCH", term.Op)
			}
		})
	}
}

func TestSimplifyBranchesWithEqualTargets(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	target := b.newBlock("target")
	term := b.branch(b.entry, b.loadGlobal(b.entry, "cond"), target, target)
	b.ret(target, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := simplifyBranches(b.fn); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if term.Op != ir.OpJump || term.Blocks[0] != target {
		t.Fatalf("terminator = %s to %v, want JUMP to b%d", term.Op, term.Blocks, target.ID)
	}
}

func TestThreadJumps(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	trampoline := b.newBlock("trampoline")
	destination := b.newBlock("destination")
	term := b.jump(b.entry, trampoline)
	b.jump(trampoline, destination)
	b.ret(destination, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := threadJumps(b.fn); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if term.Blocks[0] != destination {
		t.Fatalf("target = b%d, want b%d", term.Blocks[0].ID, destination.ID)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("threaded program is invalid: %v", err)
	}
}

func TestThreadJumpsDoesNotEnterHandler(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	handler := b.newBlock("handler")
	destination := b.newBlock("destination")
	b.fn.Regions = []*ir.ExceptionRegion{{ID: 1, Handler: handler}}
	term := b.jump(b.entry, handler)
	b.jump(handler, destination)
	b.ret(destination, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := threadJumps(b.fn); changes != 0 {
		t.Fatalf("changes = %d, want 0", changes)
	}
	if term.Blocks[0] != handler {
		t.Fatalf("target = b%d, want handler b%d", term.Blocks[0].ID, handler.ID)
	}
}

func TestMergeBlocks(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	target := b.newBlock("target")
	value := b.constInt(b.entry, 7)
	b.jump(b.entry, target)
	b.ret(target, value)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := mergeBlocks(b.fn); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if len(b.fn.Blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(b.fn.Blocks))
	}
	if last := b.entry.Instructions[len(b.entry.Instructions)-1]; last.Op != ir.OpReturn {
		t.Fatalf("last instruction = %s, want RETURN", last.Op)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("merged program is invalid: %v", err)
	}
}

func TestMergeBlocksDoesNotFire(t *testing.T) {
	t.Parallel()

	t.Run("multiple_predecessors", func(t *testing.T) {
		t.Parallel()
		b := newTestModule()
		left := b.newBlock("left")
		right := b.newBlock("right")
		merge := b.newBlock("merge")
		b.branch(b.entry, b.loadGlobal(b.entry, "cond"), left, right)
		b.jump(left, merge)
		b.jump(right, merge)
		b.ret(merge, nil)
		if err := ir.Verify(b.program); err != nil {
			t.Fatalf("verify: %v", err)
		}
		changes := mergeBlocks(b.fn)
		if changes != 0 {
			t.Fatalf("changes = %d, want 0", changes)
		}
		if len(b.fn.Blocks) != 4 {
			t.Fatalf("blocks = %d, want 4", len(b.fn.Blocks))
		}
	})

	t.Run("exception_handler", func(t *testing.T) {
		t.Parallel()
		b := newTestModule()
		handler := b.newBlock("handler")
		b.fn.Regions = []*ir.ExceptionRegion{{ID: 1, Handler: handler}}
		b.jump(b.entry, handler)
		b.ret(handler, nil)
		if err := ir.Verify(b.program); err != nil {
			t.Fatalf("verify: %v", err)
		}
		if changes := mergeBlocks(b.fn); changes != 0 {
			t.Fatalf("changes = %d, want 0", changes)
		}
		if len(b.fn.Blocks) != 2 {
			t.Fatalf("blocks = %d, want 2", len(b.fn.Blocks))
		}
	})

	t.Run("different_exception_regions", func(t *testing.T) {
		t.Parallel()
		b := newTestModule()
		target := b.newBlock("target")
		handler := b.newBlock("handler")
		region := &ir.ExceptionRegion{ID: 1, Handler: handler}
		b.fn.Regions = []*ir.ExceptionRegion{region}
		b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
		b.jump(b.entry, target)
		b.ret(target, nil)
		b.ret(handler, nil)
		if err := ir.Verify(b.program); err != nil {
			t.Fatalf("verify: %v", err)
		}
		if changes := mergeBlocks(b.fn); changes != 0 {
			t.Fatalf("changes = %d, want 0", changes)
		}
	})
}

func TestMergeBlocksWithEqualRegions(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	target := b.newBlock("target")
	handler := b.newBlock("handler")
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	b.fn.Regions = []*ir.ExceptionRegion{region}
	b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
	target.ExceptionRegions = []*ir.ExceptionRegion{region}
	b.jump(b.entry, target)
	b.ret(target, nil)
	b.ret(handler, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := mergeBlocks(b.fn); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("merged program is invalid: %v", err)
	}
}
