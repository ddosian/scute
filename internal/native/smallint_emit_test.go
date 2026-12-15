package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// TestEmitSmallIntFastPaths pins the guarded scalar fast paths: small-int add
// and ordering are performed inline, while the generic helper calls remain as
// the slow arm for big integers, floats, strings and user hooks.
func TestEmitSmallIntFastPaths(t *testing.T) {
	t.Parallel()
	program := minimalProgram()
	block := program.Module.Blocks[0]
	left := block.Instructions[0].Results[0]
	right := &ir.Value{ID: 2, Type: ir.IntType}
	add := &ir.Value{ID: 3, Type: ir.IntType}
	compare := &ir.Value{ID: 4, Type: ir.BoolType}
	truth := &ir.Value{ID: 5, Type: ir.BoolType}
	block.Instructions = []*ir.Instruction{
		block.Instructions[0],
		{Op: ir.OpConst, Results: []*ir.Value{right}, Literal: ir.Literal{Type: ir.IntType, Raw: "1"}},
		{Op: ir.OpBinary, Int: int(ir.BinaryAdd), Args: []*ir.Value{left, right}, Results: []*ir.Value{add}},
		{Op: ir.OpCompare, Int: int(ir.CompareLt), Args: []*ir.Value{add, left}, Results: []*ir.Value{compare}},
		{Op: ir.OpTruth, Args: []*ir.Value{compare}, Results: []*ir.Value{truth}},
		{Op: ir.OpReturn},
	}
	text, err := emit(program)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"smallint_slow",
		"smallint_fast",
		"= phi i64",
		"= add i64",
		"= icmp slt i64",
		"= select i1",
		"call i64 @scute_binary_op(i64 0",
		"call i64 @scute_order_op(i64 2",
		"call i64 @scute_truth_tagged",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("emitted IR missing %q", want)
		}
	}
}
