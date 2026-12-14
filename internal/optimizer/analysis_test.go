package optimizer

import (
	"fmt"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func mapIdentity(m any) string { return fmt.Sprintf("%p", m) }

func TestAnalysisCachesUntilInvalidated(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	b.ret(b.entry, b.constInt(b.entry, 1))
	a := newProgramAnalysis()

	defs := a.definitions(b.fn)
	if got := a.definitions(b.fn); mapIdentity(got) != mapIdentity(defs) {
		t.Fatal("definitions analysis was recomputed without invalidation")
	}
	uses := a.uses(b.fn)
	if got := a.uses(b.fn); mapIdentity(got) != mapIdentity(uses) {
		t.Fatal("uses analysis was recomputed without invalidation")
	}
	handlers := a.handlerBlocks(b.fn)
	if got := a.handlerBlocks(b.fn); mapIdentity(got) != mapIdentity(handlers) {
		t.Fatal("handler analysis was recomputed without invalidation")
	}
	preds := a.predecessors(b.fn)
	if got := a.predecessors(b.fn); mapIdentity(got) != mapIdentity(preds) {
		t.Fatal("predecessor analysis was recomputed without invalidation")
	}
	narrowing := a.narrowingTable(b.fn)
	if got := a.narrowingTable(b.fn); mapIdentity(got) != mapIdentity(narrowing) {
		t.Fatal("narrowing analysis was recomputed without invalidation")
	}

	a.invalidate(b.fn)
	if got := a.definitions(b.fn); mapIdentity(got) == mapIdentity(defs) {
		t.Fatal("invalidate did not discard the cached definitions analysis")
	}

	fresh := a.definitions(b.fn)
	a.invalidateAll()
	if got := a.definitions(b.fn); mapIdentity(got) == mapIdentity(fresh) {
		t.Fatal("invalidateAll did not discard cached analyses")
	}
}

func TestNoChangePassesReuseAnalysis(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	b.ret(b.entry, b.loadGlobal(b.entry, "value"))
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("test program is invalid: %v", err)
	}
	a := newProgramAnalysis()
	defsAddr := mapIdentity(a.definitions(b.fn))
	usesAddr := mapIdentity(a.uses(b.fn))
	handlersAddr := mapIdentity(a.handlerBlocks(b.fn))
	predsAddr := mapIdentity(a.predecessors(b.fn))
	narrowAddr := mapIdentity(a.narrowingTable(b.fn))

	passes := []struct {
		name string
		run  func(*ir.Program, *programAnalysis) (int, error)
	}{
		{"constant-fold", foldConstantsWith},
		{"constant-propagation", propagateConstantsWith},
		{"local-elimination", eliminateLocalsWith},
		{"inline", inlineFunctionsWith},
		{"control-flow-simplify", simplifyControlFlowWith},
		{"dead-code-elimination", eliminateDeadCodeWith},
	}
	for _, pass := range passes {
		changes, err := pass.run(b.program, a)
		if err != nil {
			t.Fatalf("%s: %v", pass.name, err)
		}
		if changes != 0 {
			t.Fatalf("%s reported %d changes, want 0", pass.name, changes)
		}
	}

	if got := mapIdentity(a.definitions(b.fn)); got != defsAddr {
		t.Error("no-change passes rebuilt definitions analysis")
	}
	if got := mapIdentity(a.uses(b.fn)); got != usesAddr {
		t.Error("no-change passes rebuilt uses analysis")
	}
	if got := mapIdentity(a.handlerBlocks(b.fn)); got != handlersAddr {
		t.Error("no-change passes rebuilt handler analysis")
	}
	if got := mapIdentity(a.predecessors(b.fn)); got != predsAddr {
		t.Error("no-change passes rebuilt predecessor analysis")
	}
	if got := mapIdentity(a.narrowingTable(b.fn)); got != narrowAddr {
		t.Error("no-change passes rebuilt narrowing analysis")
	}
}

func TestMutatingFoldPassInvalidatesStaleUses(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	one := b.constInt(b.entry, 1)
	two := b.constInt(b.entry, 2)
	sum := b.binary(b.entry, ir.BinaryAdd, one, two)
	b.ret(b.entry, sum.Results[0])
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("test program is invalid: %v", err)
	}

	a := newProgramAnalysis()
	used := a.uses(b.fn)
	if !used[one] || !used[two] {
		t.Fatal("test setup did not record both operands as used")
	}

	changes, err := foldConstantsWith(b.program, a)
	if err != nil {
		t.Fatalf("foldConstantsWith: %v", err)
	}
	if changes != 1 || sum.Op != ir.OpConst {
		t.Fatalf("fold changes = %d, op = %s; want 1 change to CONST", changes, sum.Op)
	}

	used = a.uses(b.fn)
	if used[one] || used[two] {
		t.Fatal("stale uses analysis was reused after a mutating pass")
	}
	if defs := a.definitions(b.fn); defs[sum.Results[0]] != sum {
		t.Fatal("definitions analysis is stale after folding")
	}
}

func TestMutatingCFGPassInvalidatesStalePredecessors(t *testing.T) {
	t.Parallel()
	b := newTestModule()
	target := b.newBlock("target")
	value := b.constInt(b.entry, 7)
	b.jump(b.entry, target)
	b.ret(target, value)
	if err := ir.Verify(b.program); err != nil {
		t.Fatalf("test program is invalid: %v", err)
	}

	a := newProgramAnalysis()
	before := a.predecessors(b.fn)
	if before[target] != 1 {
		t.Fatalf("predecessors[target] = %d, want 1", before[target])
	}
	if changes := mergeBlocksWith(b.fn, a); changes != 1 {
		t.Fatalf("mergeBlocks changes = %d, want 1", changes)
	}
	after := a.predecessors(b.fn)
	if _, ok := after[target]; ok {
		t.Fatal("stale predecessor analysis was reused after block merge")
	}
}

func TestOptimizeMatchesFreshPerPassPipeline(t *testing.T) {
	t.Parallel()
	shared := chainProgram()
	if err := Optimize(shared.program); err != nil {
		t.Fatalf("Optimize: %v", err)
	}

	fresh := chainProgram()
	pipeline := DefaultPasses()
	limit := fixedPointLimit(fresh.program)
	rounds := 0
	for {
		if rounds > limit {
			t.Fatalf("fresh pipeline did not reach a fixed point after %d rounds", limit)
		}
		changes := 0
		for _, pass := range pipeline {
			n, err := pass.Run(fresh.program)
			if err != nil {
				t.Fatalf("%s: %v", pass.Name, err)
			}
			changes += n
			if err := ir.Verify(fresh.program); err != nil {
				t.Fatalf("%s produced invalid IR: %v", pass.Name, err)
			}
		}
		if changes == 0 {
			break
		}
		rounds++
	}

	if got, want := ir.Sprint(shared.program), ir.Sprint(fresh.program); got != want {
		t.Errorf("shared-analysis Optimize differs from fresh per-pass pipeline:\n--- shared ---\n%s\n--- fresh ---\n%s", got, want)
	}
}
