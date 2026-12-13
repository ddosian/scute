package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// callProgram builds a module that defines f(a, b=1, *args, c=2, d=2, **kw)
// and calls it with one positional argument and an unknown keyword.
func callProgram() *ir.Program {
	module := &ir.Function{ID: 1, Name: "<module>", Qualname: "<module>", Kind: ir.ModuleUnit}
	child := &ir.Function{ID: 2, Name: "f", Qualname: "f", Kind: ir.FunctionUnit, Parent: module}

	slot := func(id int, name string, param ir.ParamKind) *ir.Slot {
		return &ir.Slot{ID: id, Name: name, Kind: ir.LocalSlot, Type: ir.DynType, Param: param}
	}
	a := slot(1, "a", ir.PositionalParam)
	b := slot(2, "b", ir.PositionalParam)
	rest := slot(3, "rest", ir.VarArgParam)
	c := slot(4, "c", ir.KeywordOnlyParam)
	d := slot(5, "d", ir.KeywordOnlyParam)
	kw := slot(6, "kw", ir.KwArgParam)
	child.Slots = []*ir.Slot{a, b, rest, c, d, kw}
	child.Params = []*ir.Slot{a, b, rest, c, d, kw}
	childBlock := &ir.Block{ID: 2, Name: "entry", Function: child, Instructions: []*ir.Instruction{{Op: ir.OpReturn}}}
	child.Entry = childBlock
	child.Blocks = []*ir.Block{childBlock}
	module.Children = []*ir.Function{child}

	one := &ir.Value{ID: 1, Type: ir.IntType}
	two := &ir.Value{ID: 2, Type: ir.IntType}
	function := &ir.Value{ID: 3, Type: ir.DynType}
	result := &ir.Value{ID: 4, Type: ir.DynType}
	moduleBlock := &ir.Block{ID: 1, Name: "entry", Function: module, Instructions: []*ir.Instruction{
		{Op: ir.OpConst, Results: []*ir.Value{one}, Literal: ir.Literal{Type: ir.IntType, Raw: "1"}},
		{Op: ir.OpConst, Results: []*ir.Value{two}, Literal: ir.Literal{Type: ir.IntType, Raw: "2"}},
		{
			Op:         ir.OpMakeFunction,
			Func:       child,
			Defaults:   []*ir.Value{one},
			KwDefaults: []*ir.Value{two, two},
			Results:    []*ir.Value{function},
		},
		{
			Op:   ir.OpCall,
			Args: []*ir.Value{function},
			Call: []ir.CallArg{
				{Value: one, Kind: ir.PositionalArg},
				{Value: two, Kind: ir.KeywordArg, Name: "x"},
			},
			Results: []*ir.Value{result},
		},
		{Op: ir.OpReturn, Args: []*ir.Value{result}},
	}}
	module.Entry = moduleBlock
	module.Blocks = []*ir.Block{moduleBlock}
	return &ir.Program{Module: module, Functions: []*ir.Function{module, child}}
}

func TestEmitCallDefaultsAreDeterministic(t *testing.T) {
	t.Parallel()
	first, err := emit(callProgram())
	if err != nil {
		t.Fatal(err)
	}
	second, err := emit(callProgram())
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("emit is not deterministic with call defaults")
	}
	for _, want := range []string{
		"@.g0 = global i64 3",
		"store i64 %v1, ptr @.g0",
		"store i64 %v2, ptr @.g1",
		"store i64 %v2, ptr @.g2",
		"load i64, ptr @.g0",
		"load i64, ptr @.g1",
		"load i64, ptr @.g2",
		"call i64 @scute_tuple_new",
		"call void @scute_tuple_init",
		"call i64 @scute_dict_new",
		"call i64 @scute_dict_put",
		"call i64 @scute_fn_1(i32 5, ptr %t",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q:\n%s", want, first)
		}
	}
}
