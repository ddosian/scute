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

func TestEmitFloatLiteralAndHelpers(t *testing.T) {
	t.Parallel()
	program := minimalProgram()
	value := &ir.Value{ID: 2, Type: ir.FloatType}
	program.Module.Blocks[0].Instructions = append([]*ir.Instruction{{
		Op:      ir.OpConst,
		Results: []*ir.Value{value},
		Literal: ir.Literal{Type: ir.FloatType, Raw: "1.5"},
	}}, program.Module.Blocks[0].Instructions...)
	text, err := emit(program)
	if err != nil {
		t.Fatal(err)
	}
	// math.Float64bits(1.5) == 0x3ff8000000000000 == 4609434218613702656.
	for _, want := range []string{
		"call i64 @scute_rt_float_from_bits(i64 4609434218613702656)",
		"define i64 @scute_float_binary",
		"define i64 @scute_float_compare",
		"define ptr @scute_float_repr",
		"@.float_pow10_int = internal constant [18 x i64]",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

func TestEmitFloatRangeLiteral(t *testing.T) {
	t.Parallel()
	program := minimalProgram()
	value := &ir.Value{ID: 2, Type: ir.FloatType}
	program.Module.Blocks[0].Instructions = append([]*ir.Instruction{{
		Op:      ir.OpConst,
		Results: []*ir.Value{value},
		Literal: ir.Literal{Type: ir.FloatType, Raw: "1e400"},
	}}, program.Module.Blocks[0].Instructions...)
	text, err := emit(program)
	if err != nil {
		t.Fatal(err)
	}
	// +Inf is 0x7ff0000000000000 == 9218868437227405312.
	if !strings.Contains(text, "scute_rt_float_from_bits(i64 9218868437227405312)") {
		t.Error("float literal outside the finite range did not become +inf")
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
