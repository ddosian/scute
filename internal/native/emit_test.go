package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func minimalProgram() *ir.Program {
	value := &ir.Value{ID: 1, Type: ir.IntType}
	instruction := &ir.Instruction{Op: ir.OpConst, Results: []*ir.Value{value}, Literal: ir.Literal{Type: ir.IntType, Raw: "42"}}
	block := &ir.Block{ID: 1, Name: "entry", Instructions: []*ir.Instruction{instruction, &ir.Instruction{Op: ir.OpReturn}}}
	fn := &ir.Function{ID: 1, Name: "<module>", Qualname: "<module>", Kind: ir.ModuleUnit, Entry: block, Blocks: []*ir.Block{block}}
	return &ir.Program{Module: fn, Functions: []*ir.Function{fn}}
}

func TestEmitIsDeterministic(t *testing.T) {
	t.Parallel()
	first, err := emit(minimalProgram())
	if err != nil {
		t.Fatal(err)
	}
	second, err := emit(minimalProgram())
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("emit is not deterministic")
	}
	for _, want := range []string{"define i64 @scute_fn_0", "declare i64 @scute_rt_binary", "add i64 0, 337"} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q:\n%s", want, first)
		}
	}
}

func TestEmitRejectsUnsupportedOp(t *testing.T) {
	t.Parallel()
	program := minimalProgram()
	program.Module.Blocks[0].Instructions = []*ir.Instruction{{Op: ir.OpRaise, Args: []*ir.Value{{ID: 1}}}}
	_, err := emit(program)
	if err == nil {
		t.Fatal("emit accepted an unsupported op")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Errorf("error = %v", err)
	}
}
