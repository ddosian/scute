package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// TestEmitBuiltinHelpersAreDeterministic checks that the iterable and ordering
// helpers are emitted in a fixed order and that every dispatch entry point the
// new builtins rely on is present.
func TestEmitBuiltinHelpersAreDeterministic(t *testing.T) {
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
		t.Fatal("emit is not deterministic with builtin helpers")
	}
	for _, want := range []string{
		"define internal i64 @scute_list_append_value(i64 %list, i64 %value)",
		"define internal i64 @scute_list_from_iterable(i64 %value)",
		"define internal i64 @scute_tuple_from_iterable(i64 %value)",
		"define internal i64 @scute_enumerate_value(i64 %value, i64 %start)",
		"define internal i64 @scute_reversed_value(i64 %value)",
		"define internal i64 @scute_sum_iterable(i64 %value, i64 %start)",
		"define internal i64 @scute_order_pick(i64 %current, i64 %candidate, i64 %want_max)",
		"define internal i64 @scute_extreme_iterable(i64 %value, i64 %want_max, ptr %empty_message)",
		"define internal i64 @scute_sorted_value(i64 %value)",
		"define internal i64 @scute_abs_value(i64 %value)",
		"define internal i64 @scute_all_any(i64 %value, i64 %want_all)",
		"ValueError: min() arg is an empty sequence",
		"ValueError: max() arg is an empty sequence",
		"TypeError: bad operand type for abs()",
		"TypeError: argument to reversed() must be a sequence",
		"TypeError: enumerate() start must be an integer",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

// TestEmitZipHelperShape checks that a zip call registers a specialised helper
// with one parameter per input and a matching tuple width.
func TestEmitZipHelperShape(t *testing.T) {
	t.Parallel()
	program := minimalProgram()
	block := program.Module.Blocks[0]
	first := &ir.Value{ID: 20, Type: ir.IntType}
	second := &ir.Value{ID: 21, Type: ir.IntType}
	callee := &ir.Value{ID: 22, Type: ir.DynType}
	result := &ir.Value{ID: 23, Type: ir.DynType}
	instructions := []*ir.Instruction{
		{Op: ir.OpConst, Results: []*ir.Value{first}, Literal: ir.Literal{Type: ir.IntType, Raw: "1"}},
		{Op: ir.OpConst, Results: []*ir.Value{second}, Literal: ir.Literal{Type: ir.IntType, Raw: "2"}},
		{Op: ir.OpLoadName, Name: "zip", Results: []*ir.Value{callee}},
		{
			Op:      ir.OpCall,
			Args:    []*ir.Value{callee},
			Call:    []ir.CallArg{{Value: first, Kind: ir.PositionalArg}, {Value: second, Kind: ir.PositionalArg}},
			Results: []*ir.Value{result},
		},
	}
	block.Instructions = append(instructions, block.Instructions...)

	text, err := emit(program)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"define internal i64 @scute_zip_2(i64 %a0, i64 %a1)",
		"call i64 @scute_zip_2(i64 %v20, i64 %v21)",
		"call i64 @scute_tuple_new(i64 2)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

// TestNativeBuiltinRecognition lists the statically lowered names so a missing
// registration is caught without running a program.
func TestNativeBuiltinRecognition(t *testing.T) {
	t.Parallel()
	names := []string{
		"print", "len", "range", "dict", "set", "str", "repr", "bool", "int", "float",
		"list", "tuple", "sorted", "sum", "min", "max", "enumerate", "zip", "reversed",
		"abs", "all", "any",
		"isinstance", "issubclass", "getattr", "setattr", "delattr", "vars", "dir",
		"BaseException", "Exception", "ArithmeticError", "LookupError", "ValueError",
		"TypeError", "KeyError", "IndexError", "AttributeError", "NameError",
		"RuntimeError", "ZeroDivisionError", "OverflowError", "MemoryError",
		"AssertionError", "NotImplementedError", "RecursionError", "StopIteration",
		"StopAsyncIteration", "ImportError", "ModuleNotFoundError", "SystemExit",
	}
	for _, name := range names {
		if !nativeBuiltin(name) {
			t.Errorf("nativeBuiltin(%q) = false, want true", name)
		}
	}
	if !nativeBuiltin("open") {
		t.Error("nativeBuiltin(\"open\") = false, want true")
	}
}
