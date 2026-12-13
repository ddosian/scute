package optimizer

import (
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func TestRemoveUnreachableBlocks(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	dead := b.newBlock("dead")
	b.ret(b.entry, nil)
	b.ret(dead, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := removeUnreachableBlocks(b.fn); changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if len(b.fn.Blocks) != 1 || b.fn.Blocks[0] != b.entry {
		t.Fatalf("blocks = %d, want only the entry block", len(b.fn.Blocks))
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("reduced program is invalid: %v", err)
	}
}

func TestRemoveUnreachablePrunesRegions(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	handler := b.newBlock("handler")
	b.fn.Regions = []*ir.ExceptionRegion{{ID: 1, Handler: handler}}
	b.ret(b.entry, nil)
	b.ret(handler, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := removeUnreachableBlocks(b.fn); changes != 2 {
		t.Fatalf("changes = %d, want 2 (block and region)", changes)
	}
	if len(b.fn.Regions) != 0 {
		t.Fatalf("regions = %d, want 0", len(b.fn.Regions))
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("reduced program is invalid: %v", err)
	}
}

func TestRemoveUnusedConstants(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	b.constInt(b.entry, 1)
	b.nop(b.entry)
	b.ret(b.entry, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := removeUnusedInstructions(b.fn); changes != 2 {
		t.Fatalf("changes = %d, want 2", changes)
	}
	if len(b.entry.Instructions) != 1 || b.entry.Instructions[0].Op != ir.OpReturn {
		t.Fatalf("instructions = %d, want only RETURN", len(b.entry.Instructions))
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("reduced program is invalid: %v", err)
	}
}

func TestRemoveUnusedKeepsUsedConstant(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	value := b.constInt(b.entry, 1)
	b.ret(b.entry, value)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := removeUnusedInstructions(b.fn); changes != 0 {
		t.Fatalf("changes = %d, want 0", changes)
	}
}

func TestRemoveUnusedKeepsRaisingAndEffectingInstructions(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	callee := b.loadGlobal(b.entry, "f")
	b.call(b.entry, callee)
	b.loadGlobal(b.entry, "x")
	b.ret(b.entry, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := removeUnusedInstructions(b.fn); changes != 0 {
		t.Fatalf("changes = %d, want 0", changes)
	}
	if len(b.entry.Instructions) != 4 {
		t.Fatalf("instructions = %d, want 4", len(b.entry.Instructions))
	}
}

func TestRemoveUnusedKeepsPatternOperand(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	success := b.newBlock("success")
	failure := b.newBlock("failure")
	merge := b.newBlock("merge")
	subject := b.loadGlobal(b.entry, "value")
	patternValue := b.constInt(b.entry, 1)
	match := b.emit(b.entry, ir.OpMatchPattern)
	match.Args = []*ir.Value{subject}
	match.Blocks = []*ir.Block{success, failure}
	match.Pattern = &ir.Pattern{Kind: ir.PatternValue, Value: patternValue}
	b.jump(success, merge)
	b.jump(failure, merge)
	b.ret(merge, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if changes := removeUnusedInstructions(b.fn); changes != 0 {
		t.Fatalf("changes = %d, want 0", changes)
	}
}

func TestEliminateDeadCodeCombinesUnreachableAndUnused(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	dead := b.newBlock("dead")
	b.constInt(b.entry, 1)
	b.ret(b.entry, nil)
	b.constInt(dead, 2)
	b.ret(dead, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	changes, err := eliminateDeadCode(b.program)
	if err != nil {
		t.Fatalf("eliminateDeadCode: %v", err)
	}
	if changes != 2 {
		t.Fatalf("changes = %d, want 2", changes)
	}
	if len(b.fn.Blocks) != 1 || len(b.entry.Instructions) != 1 {
		t.Fatalf("program was not fully reduced: %d blocks, %d instructions",
			len(b.fn.Blocks), len(b.entry.Instructions))
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("reduced program is invalid: %v", err)
	}
}
