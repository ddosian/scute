package optimizer

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// buildWhileLoop constructs a conventional top-tested while loop:
//
//	entry -> cond -> body -> cond
//	              \-> exit -> after
func buildWhileLoop(b *testBuilder) (*ir.Block, *ir.Block, *ir.Block) {
	i := b.newSlot("i", ir.LocalSlot, ir.DynType)
	cond := b.newBlock("while.cond")
	body := b.newBlock("while.body")
	exit := b.newBlock("while.else")
	after := b.newBlock("while.after")

	b.storeLocal(b.entry, i, b.constInt(b.entry, 0))
	b.jump(b.entry, cond)
	load := b.loadLocal(cond, i)
	cmp := b.compare(cond, ir.CompareLt, load.Results[0], b.constInt(cond, 4))
	truth := b.truth(cond, cmp.Results[0])
	b.branch(cond, truth.Results[0], body, exit)
	loadBody := b.loadLocal(body, i)
	sum := b.binary(body, ir.BinaryAdd, loadBody.Results[0], b.constInt(body, 1))
	b.storeLocal(body, i, sum.Results[0])
	b.jump(body, cond)
	b.jump(exit, after)
	b.ret(after, nil)
	return cond, body, exit
}

func TestRotateWhileLoop(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	cond, body, exit := buildWhileLoop(b)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	beforeCondition := cond.Terminator().Args[0]

	changes, err := rotateLoops(b.program)
	if err != nil {
		t.Fatalf("rotateLoops: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("rotated program is invalid: %v", err)
	}

	// The preheader (entry) now carries the cloned first-iteration guard.
	entryTerm := b.entry.Terminator()
	if entryTerm == nil || entryTerm.Op != ir.OpBranch {
		t.Fatalf("entry terminator = %v, want BRANCH", entryTerm)
	}
	if entryTerm.Blocks[0] != body || entryTerm.Blocks[1] != exit {
		t.Fatalf("guard targets = %v, want [body exit]", entryTerm.Blocks)
	}
	if entryTerm.Args[0] == beforeCondition {
		t.Fatal("guard reused the original condition value instead of cloning it")
	}
	if entryTerm.Args[0].Def == beforeCondition.Def {
		t.Fatal("guard branch shares the original condition instruction")
	}

	// The original header remains as the bottom test, targeted by the body.
	condTerm := cond.Terminator()
	if condTerm == nil || condTerm.Op != ir.OpBranch || condTerm.Args[0] != beforeCondition {
		t.Fatal("original header was not preserved as the bottom test")
	}
	if condTerm.Blocks[0] != body || condTerm.Blocks[1] != exit {
		t.Fatalf("bottom test targets = %v, want [body exit]", condTerm.Blocks)
	}
	bodyTerm := body.Terminator()
	if bodyTerm == nil || bodyTerm.Op != ir.OpJump || bodyTerm.Blocks[0] != cond {
		t.Fatal("body back edge no longer targets the condition header")
	}

	// Rotation is idempotent on the resulting loop.
	if again, err := rotateLoops(b.program); err != nil || again != 0 {
		t.Fatalf("second rotateLoops = %d, %v; want 0, nil", again, err)
	}
}

func TestRotateForLoopCarriesHeaderValue(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	iterator := b.loadGlobal(b.entry, "iterator")
	header := b.newBlock("for.loop")
	body := b.newBlock("for.body")
	exit := b.newBlock("for.else")
	after := b.newBlock("for.after")
	b.jump(b.entry, header)

	next := b.emit(header, ir.OpIterNext)
	next.Args = []*ir.Value{iterator}
	value := b.value(ir.DynType, next)
	done := b.value(ir.BoolType, next)
	b.branch(header, done, exit, body)

	b.storeLocal(body, x, value)
	b.jump(body, header)
	b.jump(exit, after)
	b.ret(after, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := rotateLoops(b.program)
	if err != nil {
		t.Fatalf("rotateLoops: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("rotated program is invalid: %v", err)
	}
	if len(b.fn.Slots) != 2 {
		t.Fatalf("slots = %d, want 2 (original + loop carrier)", len(b.fn.Slots))
	}

	// The body starts with a load from the carrier slot instead of using the
	// header's SSA value directly.
	stored := body.Instructions[1]
	if stored.Op != ir.OpStoreLocal || stored.Slot != x {
		t.Fatalf("body first store = %s, want STORE_LOCAL x", stored.Op)
	}
	load := body.Instructions[0]
	if load.Op != ir.OpLoadLocal || load.Slot != b.fn.Slots[1] {
		t.Fatalf("body entry instruction = %s slot %v, want carrier LOAD_LOCAL", load.Op, load.Slot)
	}
	if stored.Args[0] != load.Results[0] {
		t.Fatal("body use of the iteration value was not routed through the carrier load")
	}

	// Both the guard and the bottom test store into the carrier slot.
	entryTerm := b.entry.Terminator()
	if entryTerm.Op != ir.OpBranch {
		t.Fatalf("entry terminator = %s, want BRANCH", entryTerm.Op)
	}
	if countStores(b.entry, b.fn.Slots[1]) != 1 || countStores(header, b.fn.Slots[1]) != 1 {
		t.Fatal("expected one carrier store in the guard and one in the bottom test")
	}
	if entryTerm.Blocks[0] != exit || entryTerm.Blocks[1] != body {
		t.Fatalf("for guard targets = %v, want [exit body]", entryTerm.Blocks)
	}
	if again, err := rotateLoops(b.program); err != nil || again != 0 {
		t.Fatalf("second rotateLoops = %d, %v; want 0, nil", again, err)
	}
}

func countStores(block *ir.Block, slot *ir.Slot) int {
	count := 0
	for _, instr := range block.Instructions {
		if instr.Op == ir.OpStoreLocal && instr.Slot == slot {
			count++
		}
	}
	return count
}

func TestRotateLoopPreservesSideEffectingCondition(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	header := b.newBlock("while.cond")
	body := b.newBlock("while.body")
	exit := b.newBlock("while.else")
	after := b.newBlock("while.after")
	b.jump(b.entry, header)

	callee := b.loadGlobal(header, "step")
	call := b.call(header, callee)
	b.branch(header, call.Results[0], body, exit)
	b.jump(body, header)
	b.jump(exit, after)
	b.ret(after, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := rotateLoops(b.program)
	if err != nil {
		t.Fatalf("rotateLoops: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("rotated program is invalid: %v", err)
	}
	// Both the guard and the bottom test evaluate the call exactly once in
	// their respective block; each loop check executes one copy, never both.
	if countBlockOp(b.entry, ir.OpCall) != 1 || countBlockOp(header, ir.OpCall) != 1 {
		t.Fatalf("calls = guard %d, bottom %d; want 1 each", countBlockOp(b.entry, ir.OpCall), countBlockOp(header, ir.OpCall))
	}
}

func countBlockOp(block *ir.Block, op ir.Op) int {
	count := 0
	for _, instr := range block.Instructions {
		if instr.Op == op {
			count++
		}
	}
	return count
}

func TestRotateLoopPreservesExceptionRegions(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	handler := b.newBlock("handler")
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	b.fn.Regions = []*ir.ExceptionRegion{region}

	cond := b.newBlock("while.cond")
	body := b.newBlock("while.body")
	exit := b.newBlock("while.else")
	after := b.newBlock("while.after")
	b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
	cond.ExceptionRegions = []*ir.ExceptionRegion{region}
	body.ExceptionRegions = []*ir.ExceptionRegion{region}
	exit.ExceptionRegions = []*ir.ExceptionRegion{region}

	b.jump(b.entry, cond)
	load := b.loadLocal(cond, b.newSlot("cond", ir.LocalSlot, ir.DynType))
	truth := b.truth(cond, load.Results[0])
	b.branch(cond, truth.Results[0], body, exit)
	b.jump(body, cond)
	b.jump(exit, after)
	b.ret(after, nil)
	b.ret(handler, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := rotateLoops(b.program)
	if err != nil {
		t.Fatalf("rotateLoops: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("rotated program is invalid: %v", err)
	}
	if len(b.fn.Regions) != 1 || b.fn.Regions[0] != region {
		t.Fatal("exception region changed during rotation")
	}
	if !sameRegions(b.entry.ExceptionRegions, []*ir.ExceptionRegion{region}) {
		t.Fatal("merged guard lost the original region")
	}
}

func TestRotateLoopKeepsHeaderRegionsInSeparateGuard(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	handler := b.newBlock("handler")
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	b.fn.Regions = []*ir.ExceptionRegion{region}

	cond := b.newBlock("while.cond")
	body := b.newBlock("while.body")
	exit := b.newBlock("while.else")
	after := b.newBlock("while.after")
	// The condition header is protected, but the preheader is not. The guard
	// must therefore live in its own block carrying the header's region.
	cond.ExceptionRegions = []*ir.ExceptionRegion{region}
	body.ExceptionRegions = []*ir.ExceptionRegion{region}
	b.jump(b.entry, cond)
	load := b.loadLocal(cond, b.newSlot("cond", ir.LocalSlot, ir.DynType))
	truth := b.truth(cond, load.Results[0])
	b.branch(cond, truth.Results[0], body, exit)
	b.jump(body, cond)
	b.jump(exit, after)
	b.ret(after, nil)
	b.ret(handler, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := rotateLoops(b.program)
	if err != nil {
		t.Fatalf("rotateLoops: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("rotated program is invalid: %v", err)
	}
	if len(b.entry.ExceptionRegions) != 0 {
		t.Fatal("preheader region was changed")
	}
	target := b.entry.Terminator().Blocks[0]
	if target == body || target == cond {
		t.Fatal("preheader did not target a separate guard block")
	}
	if !sameRegions(target.ExceptionRegions, []*ir.ExceptionRegion{region}) {
		t.Fatal("guard block does not carry the header's exact exception region")
	}
}

func TestRotateLoopPreservesContinueTarget(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	cond := b.newBlock("while.cond")
	body := b.newBlock("while.body")
	continueBlock := b.newBlock("while.continue")
	exit := b.newBlock("while.else")
	after := b.newBlock("while.after")
	b.jump(b.entry, cond)
	truth := b.truth(cond, b.loadGlobal(cond, "cond"))
	b.branch(cond, truth.Results[0], body, exit)
	skip := b.loadGlobal(body, "skip")
	b.branch(body, skip, continueBlock, continueBlock)
	b.jump(continueBlock, cond)
	b.jump(exit, after)
	b.ret(after, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}

	changes, err := rotateLoops(b.program)
	if err != nil {
		t.Fatalf("rotateLoops: %v", err)
	}
	if changes != 1 {
		t.Fatalf("changes = %d, want 1", changes)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("rotated program is invalid: %v", err)
	}
	if body.Terminator().Blocks[0] != continueBlock || continueBlock.Terminator().Blocks[0] != cond {
		t.Fatal("continue/back edge targets changed during rotation")
	}
}

func TestRotateLoopDoesNotFire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(*testBuilder) *testBuilder
	}{
		{
			"multi_entry",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				exit := b.newBlock("while.else")
				after := b.newBlock("while.after")
				first := b.newBlock("pre.a")
				second := b.newBlock("pre.b")
				b.branch(b.entry, b.loadGlobal(b.entry, "pick"), first, second)
				b.jump(first, cond)
				b.jump(second, cond)
				truth := b.truth(cond, b.loadGlobal(cond, "cond"))
				b.branch(cond, truth.Results[0], body, exit)
				b.jump(body, cond)
				b.jump(exit, after)
				b.ret(after, nil)
				return b
			},
		},
		{
			"irreducible_extra_entry",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				side := b.newBlock("side")
				exit := b.newBlock("while.else")
				b.branch(b.entry, b.loadGlobal(b.entry, "pick"), cond, side)
				truth := b.truth(cond, b.loadGlobal(cond, "cond"))
				b.branch(cond, truth.Results[0], body, exit)
				b.jump(body, cond)
				b.jump(side, body)
				b.ret(exit, nil)
				return b
			},
		},
		{
			"continue_edge_from_outside_loop",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				outside := b.newBlock("outside")
				exit := b.newBlock("while.else")
				b.branch(b.entry, b.loadGlobal(b.entry, "pick"), cond, outside)
				truth := b.truth(cond, b.loadGlobal(cond, "cond"))
				b.branch(cond, truth.Results[0], body, exit)
				b.jump(body, cond)
				b.jump(outside, cond)
				b.ret(exit, nil)
				return b
			},
		},
		{
			"header_is_exception_handler",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				exit := b.newBlock("while.else")
				region := &ir.ExceptionRegion{ID: 1, Handler: cond}
				b.fn.Regions = []*ir.ExceptionRegion{region}
				b.jump(b.entry, cond)
				truth := b.truth(cond, b.loadGlobal(cond, "cond"))
				b.branch(cond, truth.Results[0], body, exit)
				body.ExceptionRegions = []*ir.ExceptionRegion{region}
				b.jump(body, cond)
				b.ret(exit, nil)
				return b
			},
		},
		{
			"handler_edge_enters_loop",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				exit := b.newBlock("while.else")
				protected := b.newBlock("protected")
				region := &ir.ExceptionRegion{ID: 1, Handler: body}
				b.fn.Regions = []*ir.ExceptionRegion{region}
				b.jump(b.entry, cond)
				truth := b.truth(cond, b.loadGlobal(cond, "cond"))
				b.branch(cond, truth.Results[0], body, exit)
				b.jump(body, cond)
				protected.ExceptionRegions = []*ir.ExceptionRegion{region}
				b.jump(protected, cond)
				b.ret(exit, nil)
				return b
			},
		},
		{
			"shared_loop_exit",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				pre := b.newBlock("pre")
				other := b.newBlock("other")
				exit := b.newBlock("while.else")
				b.branch(b.entry, b.loadGlobal(b.entry, "pick"), pre, other)
				b.jump(pre, cond)
				truth := b.truth(cond, b.loadGlobal(cond, "cond"))
				b.branch(cond, truth.Results[0], body, exit)
				b.jump(body, cond)
				b.jump(other, exit)
				b.ret(exit, nil)
				return b
			},
		},
		{
			"side_effecting_condition_value_escapes_loop",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				exit := b.newBlock("while.else")
				b.jump(b.entry, cond)
				callee := b.loadGlobal(cond, "step")
				call := b.call(cond, callee)
				b.branch(cond, call.Results[0], body, exit)
				b.jump(body, cond)
				b.ret(exit, call.Results[0])
				return b
			},
		},
		{
			"multi_block_condition",
			func(b *testBuilder) *testBuilder {
				cond := b.newBlock("while.cond")
				eval := b.newBlock("bool.eval")
				short := b.newBlock("bool.short")
				merge := b.newBlock("bool.merge")
				body := b.newBlock("while.body")
				exit := b.newBlock("while.else")
				temp := b.newSlot("temp", ir.LocalSlot, ir.DynType)
				b.jump(b.entry, cond)
				first := b.truth(cond, b.loadGlobal(cond, "a"))
				b.branch(cond, first.Results[0], eval, short)
				b.storeLocal(short, temp, b.constBool(short, false))
				b.jump(short, merge)
				second := b.truth(eval, b.loadGlobal(eval, "b"))
				b.storeLocal(eval, temp, second.Results[0])
				b.jump(eval, merge)
				merged := b.loadLocal(merge, temp)
				b.branch(merge, merged.Results[0], body, exit)
				b.jump(body, cond)
				b.ret(exit, nil)
				return b
			},
		},
		{
			"yield_in_condition",
			func(b *testBuilder) *testBuilder {
				b.fn.IsGenerator = true
				cond := b.newBlock("while.cond")
				body := b.newBlock("while.body")
				exit := b.newBlock("while.else")
				b.jump(b.entry, cond)
				value := b.loadGlobal(cond, "value")
				yield := b.emit(cond, ir.OpYield)
				yield.Args = []*ir.Value{value}
				sent := b.value(ir.DynType, yield)
				truth := b.truth(cond, sent)
				b.branch(cond, truth.Results[0], body, exit)
				b.jump(body, cond)
				b.ret(exit, nil)
				return b
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := tt.build(newTestModule())
			if err := ir.Verify(b.program); err != nil {
				t.Fatalf("test program is invalid: %v", err)
			}
			before := ir.Sprint(b.program)
			changes, err := rotateLoops(b.program)
			if err != nil {
				t.Fatalf("rotateLoops: %v", err)
			}
			if changes != 0 {
				t.Fatalf("changes = %d, want 0", changes)
			}
			if after := ir.Sprint(b.program); after != before {
				t.Errorf("pass modified an ineligible loop:\n--- before ---\n%s\n--- after ---\n%s", before, after)
			}
			if err := ir.Verify(b.program); err != nil {
				t.Fatalf("program became invalid: %v", err)
			}
		})
	}
}

func TestRotateLoopRejectsNilProgram(t *testing.T) {
	t.Parallel()
	if _, err := rotateLoops(nil); err == nil {
		t.Fatal("rotateLoops accepted a nil program")
	}
}

func TestLoopRotationPassIsInDefaultPipeline(t *testing.T) {
	t.Parallel()
	found := false
	for _, pass := range DefaultPasses() {
		if pass.Name == "loop-rotation" {
			found = true
		}
	}
	if !found {
		t.Fatal("loop-rotation is missing from DefaultPasses")
	}

	b := newTestModule()
	cond := b.newBlock("while.cond")
	body := b.newBlock("while.body")
	exit := b.newBlock("while.else")
	b.jump(b.entry, cond)
	truth := b.truth(cond, b.loadGlobal(cond, "cond"))
	b.branch(cond, truth.Results[0], body, exit)
	b.jump(body, cond)
	b.ret(exit, nil)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Optimize(b.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("optimised program is invalid: %v", err)
	}
	// The full pipeline keeps the rotated shape: the preheader guards entry
	// into the body and the body ends in a bottom-tested self loop. Control-flow
	// simplification may merge the old bottom-test header into the body.
	if b.entry.Terminator().Op != ir.OpBranch || body.Terminator().Op != ir.OpBranch {
		t.Fatalf("pipeline lost the rotated loop shape:\n%s", ir.Sprint(b.program))
	}
	bottom := body.Terminator()
	if bottom.Blocks[0] != body && bottom.Blocks[1] != body {
		t.Fatalf("bottom test does not branch back to the body:\n%s", ir.Sprint(b.program))
	}
	if strings.Count(ir.Sprint(b.program), "BRANCH") < 2 {
		t.Fatalf("expected guard and bottom branches:\n%s", ir.Sprint(b.program))
	}
}
