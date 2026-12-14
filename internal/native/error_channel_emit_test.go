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
		ir.OpWithEnter, ir.OpWithExit,
		ir.OpBuildClass, ir.OpImport,
		ir.OpBinary, ir.OpInPlaceBinary, ir.OpUnary, ir.OpCompare,
		ir.OpUnpack, ir.OpGetIter, ir.OpIterNext,
	}
	for _, op := range converted {
		if !checksPending(&ir.Instruction{Op: op}) {
			t.Errorf("%s is not checked after emission", op)
		}
	}
	for _, op := range []ir.Op{ir.OpConst, ir.OpJump, ir.OpReturn, ir.OpRaise, ir.OpReraise, ir.OpCatch, ir.OpTruth, ir.OpBuildList, ir.OpListAppend} {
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

// TestEmitPendingCheckForArithmeticIterationAndUnpack proves that the P7.13b
// families route through the same handler/unwind check as lookups: every
// BINARY, COMPARE, UNARY, GET_ITER, ITER_NEXT and UNPACK in a protected block
// emits a pending load followed by a branch to that block's innermost handler.
func TestEmitPendingCheckForArithmeticIterationAndUnpack(t *testing.T) {
	t.Parallel()

	text, err := emit(pendingArithmeticProgram())
	if err != nil {
		t.Fatalf("emit: %v", err)
	}
	if got := strings.Count(text, ", label %b2, label %pending"); got < 7 {
		t.Errorf("Emitted IR has %d handler checks, want at least 7:\n%s", got, text)
	}
	for _, want := range []string{
		"call i64 @scute_binary_value",
		"call i64 @scute_inplace_binary",
		"call i64 @scute_compare_value",
		"call i64 @scute_unary_value",
		"call i64 @scute_get_iter",
		"call { i64, i64 } @scute_iter_next",
		"@scute_unpack_1_0_0",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("Emitted IR lacks %q:\n%s", want, text)
		}
	}
}

func pendingArithmeticProgram() *ir.Program {
	constInt := func(id int, raw string) *ir.Instruction {
		value := &ir.Value{ID: id, Type: ir.IntType}
		return &ir.Instruction{Op: ir.OpConst, Results: []*ir.Value{value}, Literal: ir.Literal{Type: ir.IntType, Raw: raw}}
	}
	container := &ir.Value{ID: 1, Type: ir.DynType}
	other := &ir.Value{ID: 2, Type: ir.DynType}
	unary := &ir.Value{ID: 5, Type: ir.DynType}
	iterator := &ir.Value{ID: 6, Type: ir.DynType}

	handler := &ir.Block{ID: 2, Name: "handler", Instructions: []*ir.Instruction{{Op: ir.OpReturn}}}
	region := &ir.ExceptionRegion{ID: 1, Handler: handler}
	entry := &ir.Block{
		ID:   1,
		Name: "entry",
		Instructions: []*ir.Instruction{
			constInt(1, "1"),
			constInt(2, "2"),
			{Op: ir.OpBinary, Args: []*ir.Value{container, other}, Results: []*ir.Value{{ID: 3, Type: ir.DynType}}},
			{Op: ir.OpInPlaceBinary, Args: []*ir.Value{container, other}, Results: []*ir.Value{{ID: 10, Type: ir.DynType}}},
			{Op: ir.OpCompare, Int: int(ir.CompareLt), Args: []*ir.Value{container, other}, Results: []*ir.Value{{ID: 4, Type: ir.BoolType}}},
			{Op: ir.OpUnary, Int: int(ir.UnaryUSub), Args: []*ir.Value{container}, Results: []*ir.Value{unary}},
			{Op: ir.OpGetIter, Args: []*ir.Value{container}, Results: []*ir.Value{iterator}},
			{Op: ir.OpIterNext, Args: []*ir.Value{iterator}, Results: []*ir.Value{{ID: 7, Type: ir.DynType}, {ID: 8, Type: ir.BoolType}}},
			{Op: ir.OpUnpack, Args: []*ir.Value{container}, Ints: []int{1, 0, 0}, Results: []*ir.Value{{ID: 9, Type: ir.DynType}}},
			{Op: ir.OpJump, Blocks: []*ir.Block{handler}},
		},
		ExceptionRegions: []*ir.ExceptionRegion{region},
	}
	fn := &ir.Function{
		ID:       1,
		Name:     "<module>",
		Qualname: "<module>",
		Kind:     ir.ModuleUnit,
		Entry:    entry,
		Blocks:   []*ir.Block{entry, handler},
		Regions:  []*ir.ExceptionRegion{region},
	}
	return &ir.Program{Module: fn, Functions: []*ir.Function{fn}}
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
