package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// TestChecksPendingCoversConvertedFamilies pins the emitter rule from
// ADR-0012: every instruction whose helper can raise through the cooperative
// channel must be followed by a pending-slot check. Adding a converted
// instruction without listing it here would let an exception escape a handler.
func TestChecksPendingCoversConvertedFamilies(t *testing.T) {
	t.Parallel()

	converted := []ir.Op{
		ir.OpCall,
		ir.OpLoadItem, ir.OpStoreItem, ir.OpDeleteItem,
		ir.OpLoadAttr, ir.OpStoreAttr, ir.OpDeleteAttr,
	}
	for _, op := range converted {
		if !checksPending(&ir.Instruction{Op: op}) {
			t.Errorf("%s is not checked after emission", op)
		}
	}
	for _, op := range []ir.Op{ir.OpConst, ir.OpJump, ir.OpReturn, ir.OpRaise, ir.OpReraise, ir.OpCatch} {
		if checksPending(&ir.Instruction{Op: op}) {
			t.Errorf("%s must not emit a pending check", op)
		}
	}
}

// TestEmitPendingCheckTargetsHandlerOrUnwind proves the routing rule: a
// protected block's check branches to the innermost ExceptionRegion.Handler,
// while an unprotected block's check branches to the function unwind edge.
func TestEmitPendingCheckTargetsHandlerOrUnwind(t *testing.T) {
	t.Parallel()

	program := pendingCheckProgram()
	text, err := emit(program)
	if err != nil {
		t.Fatalf("emit: %v", err)
	}
	if want := ", label %b2, label %pending"; !strings.Contains(text, want) {
		t.Errorf("emitted IR lacks the handler branch %q:\n%s", want, text)
	}
	if want := ", label %unwind"; !strings.Contains(text, want) {
		t.Errorf("emitted IR lacks the unwind branch %q:\n%s", want, text)
	}
	if strings.Count(text, "load i64, ptr @.scute_pending_exception") < 2 {
		t.Errorf("emitted IR lacks one pending load per converted instruction:\n%s", text)
	}
}

func pendingCheckProgram() *ir.Program {
	constInt := func(id int, raw string) *ir.Instruction {
		value := &ir.Value{ID: id, Type: ir.IntType}
		return &ir.Instruction{Op: ir.OpConst, Results: []*ir.Value{value}, Literal: ir.Literal{Type: ir.IntType, Raw: raw}}
	}
	container := &ir.Value{ID: 1, Type: ir.DynType}
	index := &ir.Value{ID: 2, Type: ir.IntType}
	item := &ir.Value{ID: 3, Type: ir.DynType}
	containerDef := constInt(1, "1")
	containerDef.Results = []*ir.Value{container}
	indexDef := constInt(2, "0")
	indexDef.Results = []*ir.Value{index}

	handler := &ir.Block{ID: 2, Name: "handler", Instructions: []*ir.Instruction{{Op: ir.OpReturn}}}
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	entry := &ir.Block{
		ID:   1,
		Name: "entry",
		Instructions: []*ir.Instruction{
			containerDef,
			indexDef,
			{Op: ir.OpLoadItem, Args: []*ir.Value{container, index}, Results: []*ir.Value{item}},
			{Op: ir.OpJump, Blocks: []*ir.Block{handler}},
		},
		ExceptionRegions: []*ir.ExceptionRegion{region},
	}
	unprotected := &ir.Block{
		ID:   3,
		Name: "unprotected",
		Instructions: []*ir.Instruction{
			{Op: ir.OpCall, Args: []*ir.Value{container}, Results: []*ir.Value{{ID: 4, Type: ir.DynType}}},
			{Op: ir.OpReturn},
		},
	}
	fn := &ir.Function{
		ID:       1,
		Name:     "<module>",
		Qualname: "<module>",
		Kind:     ir.ModuleUnit,
		Entry:    entry,
		Blocks:   []*ir.Block{entry, handler, unprotected},
		Regions:  []*ir.ExceptionRegion{region},
	}
	return &ir.Program{Module: fn, Functions: []*ir.Function{fn}}
}
