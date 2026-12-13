package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// TestEmitStringHelpersAreDeterministic checks that the string, f-string and
// conversion helpers are emitted in a fixed order and that every dispatch entry
// point that references them exists.
func TestEmitStringHelpersAreDeterministic(t *testing.T) {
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
		t.Fatal("emit is not deterministic with string helpers")
	}
	for _, want := range []string{
		"define internal i64 @scute_cstr_bytes(ptr %text)",
		"define internal i64 @scute_str_copy(ptr %text, i64 %bytes)",
		"define internal i64 @scute_str_concat(i64 %a, i64 %b)",
		"define internal i64 @scute_str_repeat(i64 %value, i64 %count)",
		"define internal i64 @scute_str_value(i64 %value, i64 %quoted)",
		"define internal i64 @scute_ascii_value(i64 %value)",
		"define internal i64 @scute_ascii_escape(ptr %src, ptr %dst, i64 %pos)",
		"define internal void @scute_format_check(i64 %spec)",
		"define internal i64 @scute_int_from_value(i64 %value)",
		"define internal i64 @scute_int_from_string(i64 %value)",
		"define internal i64 @scute_float_from_value(i64 %value)",
		"define internal i64 @scute_float_from_string(i64 %value)",
		"@.conv_pow10 = internal constant [23 x double]",
		"NotImplementedError: format specifications are not supported yet",
		"call i64 @scute_str_concat(i64 %a, i64 %b)",
		"call i64 @scute_str_repeat(i64 %a, i64 %b)",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

// TestEmitBuildStringAndFormattedValue checks BUILD_STRING becomes a chain of
// concatenations and FORMATTED_VALUE selects the conversion helper, including
// the runtime format-spec check.
func TestEmitBuildStringAndFormattedValue(t *testing.T) {
	t.Parallel()
	program := minimalProgram()
	block := program.Module.Blocks[0]
	block.Instructions = []*ir.Instruction{
		{
			Op:      ir.OpConst,
			Results: []*ir.Value{{ID: 1, Type: ir.StrType}},
			Literal: ir.Literal{Type: ir.StrType, Str: "prefix:"},
		},
		{
			Op:      ir.OpConst,
			Results: []*ir.Value{{ID: 2, Type: ir.IntType}},
			Literal: ir.Literal{Type: ir.IntType, Raw: "5"},
		},
		{
			Op:      ir.OpConst,
			Results: []*ir.Value{{ID: 3, Type: ir.StrType}},
			Literal: ir.Literal{Type: ir.StrType, Str: ""},
		},
		{
			Op:      ir.OpFormattedValue,
			Args:    []*ir.Value{{ID: 2}, {ID: 3}},
			Int:     conversionNone,
			Results: []*ir.Value{{ID: 4, Type: ir.StrType}},
		},
		{
			Op:      ir.OpBuildString,
			Args:    []*ir.Value{{ID: 1}, {ID: 4}},
			Results: []*ir.Value{{ID: 5, Type: ir.StrType}},
		},
		{Op: ir.OpReturn, Args: []*ir.Value{{ID: 5}}},
	}
	text, err := emit(program)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"call void @scute_format_check(i64 %v3)",
		"call i64 @scute_str_value(i64 %v2, i64 0)",
		"call i64 @scute_str_concat(i64 %v1, i64 %v4)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("LLVM IR missing %q:\n%s", want, text)
		}
	}
}

// TestEmitFormattedValueConversions checks each conversion selects its helper.
func TestEmitFormattedValueConversions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		conversion int
		want       string
	}{
		{"none", conversionNone, "call i64 @scute_str_value(i64 %v2, i64 0)"},
		{"str", conversionStr, "call i64 @scute_str_value(i64 %v2, i64 0)"},
		{"repr", conversionRepr, "call i64 @scute_str_value(i64 %v2, i64 1)"},
		{"ascii", conversionAscii, "call i64 @scute_ascii_value(i64 %v2)"},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			program := minimalProgram()
			block := program.Module.Blocks[0]
			block.Instructions = []*ir.Instruction{
				{
					Op:      ir.OpConst,
					Results: []*ir.Value{{ID: 2, Type: ir.IntType}},
					Literal: ir.Literal{Type: ir.IntType, Raw: "5"},
				},
				{
					Op:      ir.OpFormattedValue,
					Args:    []*ir.Value{{ID: 2}},
					Int:     test.conversion,
					Results: []*ir.Value{{ID: 3, Type: ir.StrType}},
				},
				{Op: ir.OpReturn, Args: []*ir.Value{{ID: 3}}},
			}
			text, err := emit(program)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, test.want) {
				t.Errorf("LLVM IR missing %q:\n%s", test.want, text)
			}
		})
	}
}

// TestEmitConversionBuiltins checks that the recognised conversion builtins
// lower to their helpers instead of a dynamic call.
func TestEmitConversionBuiltins(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		want string
	}{
		{"str", "call i64 @scute_str_value(i64 %v2, i64 0)"},
		{"repr", "call i64 @scute_str_value(i64 %v2, i64 1)"},
		{"bool", "call i64 @scute_truth_tagged(i64 %v2)"},
		{"int", "call i64 @scute_int_from_value(i64 %v2)"},
		{"float", "call i64 @scute_float_from_value(i64 %v2)"},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			call := buildConversionCall(test.name)
			text, err := emit(call)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, test.want) {
				t.Errorf("LLVM IR missing %q:\n%s", test.want, text)
			}
		})
	}
}

// buildConversionCall builds a module that calls the named builtin with one
// positional argument.
func buildConversionCall(name string) *ir.Program {
	program := minimalProgram()
	block := program.Module.Blocks[0]
	block.Instructions = []*ir.Instruction{
		{
			Op:      ir.OpLoadName,
			Name:    name,
			Results: []*ir.Value{{ID: 1, Type: ir.DynType}},
		},
		{
			Op:      ir.OpConst,
			Results: []*ir.Value{{ID: 2, Type: ir.IntType}},
			Literal: ir.Literal{Type: ir.IntType, Raw: "5"},
		},
		{
			Op:      ir.OpCall,
			Args:    []*ir.Value{{ID: 1}},
			Call:    []ir.CallArg{{Value: &ir.Value{ID: 2, Type: ir.IntType}, Kind: ir.PositionalArg}},
			Results: []*ir.Value{{ID: 3, Type: ir.DynType}},
		},
		{Op: ir.OpReturn, Args: []*ir.Value{{ID: 3}}},
	}
	return program
}
