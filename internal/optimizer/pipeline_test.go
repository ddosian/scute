package optimizer

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// chainProgram builds x = 1; y = x + 1; z = y + 1; return z + 1. Reaching the
// final constant requires several fold/propagate rounds.
func chainProgram() *testBuilder {
	b := newTestModule()
	x := b.newSlot("x", ir.LocalSlot, ir.DynType)
	y := b.newSlot("y", ir.LocalSlot, ir.DynType)
	z := b.newSlot("z", ir.LocalSlot, ir.DynType)
	b.storeLocal(b.entry, x, b.constInt(b.entry, 1))
	sumY := b.binary(b.entry, ir.BinaryAdd, b.loadLocal(b.entry, x).Results[0], b.constInt(b.entry, 1))
	b.storeLocal(b.entry, y, sumY.Results[0])
	sumZ := b.binary(b.entry, ir.BinaryAdd, b.loadLocal(b.entry, y).Results[0], b.constInt(b.entry, 1))
	b.storeLocal(b.entry, z, sumZ.Results[0])
	sumDone := b.binary(b.entry, ir.BinaryAdd, b.loadLocal(b.entry, z).Results[0], b.constInt(b.entry, 1))
	b.ret(b.entry, sumDone.Results[0])
	return b
}

func TestOptimizeReachesFixedPointAndVerifies(t *testing.T) {
	t.Parallel()
	b := chainProgram()
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Optimize(b.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("optimised program is invalid: %v", err)
	}
	dump := ir.Sprint(b.program)
	if strings.Contains(dump, "BINARY") {
		t.Errorf("optimised IR still contains arithmetic:\n%s", dump)
	}
	if strings.Contains(dump, "LOAD_LOCAL") {
		t.Errorf("optimised IR still contains local loads:\n%s", dump)
	}
	if !strings.Contains(dump, "CONST Int 4") {
		t.Errorf("optimised IR is missing the fully folded result 4:\n%s", dump)
	}

	first := ir.Sprint(b.program)
	if err := Optimize(b.program); err != nil {
		t.Fatalf("second Optimize: %v", err)
	}
	if second := ir.Sprint(b.program); second != first {
		t.Errorf("optimizer is not idempotent:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

func TestOptimizeIsDeterministic(t *testing.T) {
	t.Parallel()
	first := chainProgram()
	second := chainProgram()
	if err := Optimize(first.program); err != nil {
		t.Fatalf("Optimize first: %v", err)
	}
	if err := Optimize(second.program); err != nil {
		t.Fatalf("Optimize second: %v", err)
	}
	if got, want := ir.Sprint(first.program), ir.Sprint(second.program); got != want {
		t.Errorf("optimisation is not deterministic:\n--- first ---\n%s\n--- second ---\n%s", got, want)
	}
}

func TestOptimizePreservesHandler(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	handler := b.newBlock("handler")
	normal := b.newBlock("normal")
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	b.fn.Regions = []*ir.ExceptionRegion{region}
	b.entry.ExceptionRegions = []*ir.ExceptionRegion{region}
	b.constInt(b.entry, 1)
	b.jump(b.entry, normal)
	b.ret(normal, nil)
	caught := b.loadGlobal(handler, "caught")
	b.ret(handler, caught)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Optimize(b.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("optimised program is invalid: %v", err)
	}
	if len(b.fn.Regions) != 1 || b.fn.Regions[0] != region {
		t.Fatalf("exception region was lost")
	}
	if !containsBlock(b.fn, handler) {
		t.Fatalf("handler block was removed")
	}
}

func TestOptimizePreservesEvaluationOrder(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	firstCallee := b.loadGlobal(b.entry, "first")
	firstCall := b.call(b.entry, firstCallee)
	folded := b.binary(b.entry, ir.BinaryAdd, b.constInt(b.entry, 1), b.constInt(b.entry, 2))
	secondCallee := b.loadGlobal(b.entry, "second")
	secondCall := b.call(b.entry, secondCallee)
	b.ret(b.entry, folded.Results[0])
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Optimize(b.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	first, second := -1, -1
	for i, instr := range b.entry.Instructions {
		switch instr {
		case firstCall:
			first = i
		case secondCall:
			second = i
		}
	}
	if first < 0 || second < 0 {
		t.Fatalf("a side-effecting call was removed: first=%d second=%d", first, second)
	}
	if first >= second {
		t.Fatalf("evaluation order changed: first call at %d, second at %d", first, second)
	}
	if folded.Op != ir.OpConst {
		t.Fatalf("constant expression was not folded: %s", folded.Op)
	}
}

func TestOptimizeRejectsNil(t *testing.T) {
	t.Parallel()
	if err := Optimize(nil); err == nil {
		t.Fatal("Optimize accepted a nil program")
	}
}

func containsBlock(fn *ir.Function, target *ir.Block) bool {
	for _, block := range fn.Blocks {
		if block == target {
			return true
		}
	}
	return false
}
