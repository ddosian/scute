package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

func TestEmitContainerHelpersAreDeterministic(t *testing.T) {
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
		t.Fatal("emit is not deterministic with container helpers")
	}
	for _, want := range []string{
		"@.scute_heap_ptr = internal global ptr null, align 8",
		"@.scute_heap_end = internal global ptr null, align 8",
		"define internal ptr @scute_alloc(i64 %bytes)",
		"define internal ptr @scute_alloc_words(i64 %words)",
		"call ptr @scute_rt_map(i64",
		"define internal i64 @scute_repr_into(i64 %value, i64 %quoted, ptr %buf, i64 %pos, i64 %depth)",
		"define internal i64 @scute_truth_value(i64 %value)",
		"define internal i64 @scute_len_value(i64 %value)",
		"define internal i64 @scute_range_length(i64 %value)",
		"define internal i64 @scute_range_new(i64 %start, i64 %stop, i64 %step)",
		"define internal i64 @scute_list_new(i64 %count)",
		"define internal void @scute_list_append(ptr %cell, i64 %value)",
		"define internal i64 @scute_tuple_new(i64 %count)",
		"define internal i64 @scute_item_get(i64 %value, i64 %index)",
		"define internal i64 @scute_slice_new(i64 %lower, i64 %upper, i64 %step)",
		"define internal i64 @scute_slice_bounds(i64 %slice, i64 %length, ptr %out)",
		"define internal i64 @scute_slice_seq(i64 %value, i64 %slice, i64 %base, i64 %tag)",
		"define internal i64 @scute_str_char(i64 %text, i64 %index)",
		"define internal i64 @scute_str_slice(i64 %value, i64 %slice)",
		"define internal i64 @scute_unpack_iter(i64 %value)",
		"define internal void @scute_unpack_error(i64 %code, i64 %expected, i64 %got)",
		"define internal i64 @scute_get_iter(i64 %value)",
		"define internal { i64, i64 } @scute_iter_next(i64 %iterator)",
		"define internal i64 @scute_equal_value(i64 %a, i64 %b)",
		"define internal i64 @scute_order_cmp(i64 %a, i64 %b)",
		"define internal i64 @scute_dict_union(i64 %a, i64 %b)",
		"define internal i64 @scute_materialize_list(i64 %value)",
		"define internal void @scute_list_slice_set(i64 %list, i64 %slice, i64 %value)",
		"define internal i64 @scute_range_slice(i64 %range, i64 %slice)",
		"define internal i64 @scute_iter_expected(i64 %value)",
		"define internal void @scute_iter_check(i64 %expected, i64 %source)",
		"define internal i64 @scute_function_new(i64 %code, i64 %arity, i64 %simple, i64 %cellcount, i64 %required)",
		"define internal i64 @scute_cell_new()",
		"define internal ptr @scute_closure_cells(i64 %closure)",
		"define internal i64 @scute_call_value(i64 %callee, i32 %argc, ptr %argv, i64 %kwdict)",
		"define internal void @scute_bind_pos(i64 %dict, i64 %name, i64 %haspos, ptr %argv, i64 %index, i64 %default, i64 %hasdefault, ptr %out)",
		"define internal void @scute_bind_kwonly(i64 %dict, i64 %name, i64 %default, i64 %hasdefault, ptr %out)",
		"define internal { i64, i64 } @scute_kw_take(i64 %dict, i64 %key)",
		"define internal void @scute_kw_check_dup(i64 %dict, i64 %name)",
		"define internal i64 @scute_list_len_raw(i64 %list)",
		"define internal i64 @scute_list_get_raw(i64 %list, i64 %index)",
		"define internal i64 @scute_dict_len_raw(i64 %dict)",
		"define internal i64 @scute_kwargs_or_empty(i64 %dict)",
		"define internal i64 @scute_bind_0(i32 %argc, ptr %argv, i64 %kwdict, i64 %closure)",
		"define internal i64 @scute_contains_value(i64 %needle, i64 %hay)",
		"define internal i64 @scute_compare_value(i64 %op, i64 %a, i64 %b)",
		"define internal i64 @scute_binary_value(i64 %op, i64 %a, i64 %b)",
		"define internal void @scute_print_value(i64 %value)",
		"declare ptr @scute_rt_str(i64)",
		"declare void @scute_rt_write_raw(ptr)",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

// TestEmitUnpackHelpersAreDeterministic checks that UNPACK specialisation is
// registered in program order and produces stable textual helpers.
func TestEmitUnpackHelpersAreDeterministic(t *testing.T) {
	t.Parallel()
	build := func() *ir.Program {
		program := minimalProgram()
		block := program.Module.Blocks[0]
		source := block.Instructions[0].Results[0]
		exact := &ir.Instruction{
			Op:      ir.OpUnpack,
			Args:    []*ir.Value{source},
			Ints:    []int{2, 0, 0},
			Results: []*ir.Value{{ID: 10, Type: ir.DynType}, {ID: 11, Type: ir.DynType}},
		}
		star := &ir.Instruction{
			Op:      ir.OpUnpack,
			Args:    []*ir.Value{source},
			Ints:    []int{1, 1, 1},
			Results: []*ir.Value{{ID: 12, Type: ir.DynType}, {ID: 13, Type: ir.DynType}, {ID: 14, Type: ir.DynType}},
		}
		block.Instructions = []*ir.Instruction{block.Instructions[0], exact, star, block.Instructions[1]}
		return program
	}
	first, err := emit(build())
	if err != nil {
		t.Fatal(err)
	}
	second, err := emit(build())
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("emit is not deterministic with unpack helpers")
	}
	for _, want := range []string{
		"define internal { i64, i64 } @scute_unpack_2_0_0(i64 %value)",
		"define internal { i64, i64, i64 } @scute_unpack_1_1_1(i64 %value)",
		"call { i64, i64 } @scute_unpack_2_0_0",
		"call { i64, i64, i64 } @scute_unpack_1_1_1",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

// TestEmitDictAndSetHelpersAreDeterministic checks that the dictionary and set
// helpers are emitted in a fixed order and that the dispatch entry points that
// reference them exist.
func TestEmitDictAndSetHelpersAreDeterministic(t *testing.T) {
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
		t.Fatal("emit is not deterministic with dict and set helpers")
	}
	for _, want := range []string{
		"define internal i64 @scute_resolve_boxed(i64 %value)",
		"define internal void @scute_check_hashable(i64 %value)",
		"define internal i64 @scute_dict_new(i64 %cap)",
		"define internal i64 @scute_dict_get(i64 %dict, i64 %key)",
		"define internal i64 @scute_dict_put(i64 %dict, i64 %key, i64 %value)",
		"define internal void @scute_dict_set(ptr %cell, i64 %key, i64 %value)",
		"define internal void @scute_dict_delete(i64 %dict, i64 %key)",
		"define internal i64 @scute_dict_equal(i64 %a, i64 %b, i64 %depth)",
		"define internal i64 @scute_repr_dict(i64 %value, ptr %buf, i64 %pos, i64 %depth)",
		"define internal i64 @scute_set_new(i64 %cap)",
		"define internal i64 @scute_set_put(i64 %set, i64 %value)",
		"define internal void @scute_set_add(ptr %cell, i64 %value)",
		"define internal i64 @scute_set_binary(i64 %op, i64 %a, i64 %b)",
		"define internal i64 @scute_set_from_iterable(i64 %iterable)",
		"define internal i64 @scute_set_equal(i64 %a, i64 %b, i64 %depth)",
		"define internal i64 @scute_repr_set(i64 %value, ptr %buf, i64 %pos, i64 %depth)",
		"define internal void @scute_item_set(i64 %container, i64 %index, i64 %value)",
		"define internal void @scute_item_delete(i64 %container, i64 %index)",
		"define internal void @scute_list_delete(i64 %list, i64 %index)",
		"TypeError: unhashable type: 'list'",
		"KeyError: ",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

// TestEmitRejectsStarredDisplays covers starred lists and tuples as well.
func TestEmitRejectsStarredSetDisplays(t *testing.T) {
	t.Parallel()
	item := &ir.Value{ID: 1, Type: ir.IntType}
	set := &ir.Instruction{
		Op:      ir.OpBuildSet,
		Results: []*ir.Value{{ID: 2, Type: ir.DynType}},
		Items:   []ir.Item{{Value: item, Starred: true}},
	}
	ret := &ir.Instruction{Op: ir.OpReturn, Args: []*ir.Value{{ID: 2}}}
	block := &ir.Block{ID: 1, Name: "entry", Instructions: []*ir.Instruction{set, ret}}
	fn := &ir.Function{ID: 1, Name: "<module>", Qualname: "<module>", Kind: ir.ModuleUnit, Entry: block, Blocks: []*ir.Block{block}}
	_, err := emit(&ir.Program{Module: fn, Functions: []*ir.Function{fn}})
	if err == nil {
		t.Fatal("emit accepted a starred set display")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Errorf("error = %v, want an explicit unsupported diagnostic", err)
	}
}

// TestEmitRejectsDictUnpacking checks the BUILD_MAP unpack marker is refused by
// name rather than dropped.
func TestEmitRejectsDictUnpacking(t *testing.T) {
	t.Parallel()
	mapInstr := &ir.Instruction{
		Op:      ir.OpBuildMap,
		Results: []*ir.Value{{ID: 2, Type: ir.DynType}},
		Map:     []ir.MapItem{{Value: &ir.Value{ID: 1}, Unpack: true}},
	}
	ret := &ir.Instruction{Op: ir.OpReturn, Args: []*ir.Value{{ID: 2}}}
	block := &ir.Block{ID: 1, Name: "entry", Instructions: []*ir.Instruction{mapInstr, ret}}
	fn := &ir.Function{ID: 1, Name: "<module>", Qualname: "<module>", Kind: ir.ModuleUnit, Entry: block, Blocks: []*ir.Block{block}}
	_, err := emit(&ir.Program{Module: fn, Functions: []*ir.Function{fn}})
	if err == nil {
		t.Fatal("emit accepted dict unpacking")
	}
	if !strings.Contains(err.Error(), "dictionary unpacking") {
		t.Errorf("error = %v, want it to name dict unpacking", err)
	}
}

func TestEmitRejectsStarredDisplays(t *testing.T) {
	t.Parallel()
	item := &ir.Value{ID: 1, Type: ir.IntType}
	list := &ir.Instruction{
		Op:      ir.OpBuildList,
		Results: []*ir.Value{{ID: 2, Type: ir.DynType}},
		Items:   []ir.Item{{Value: item, Starred: true}},
	}
	ret := &ir.Instruction{Op: ir.OpReturn, Args: []*ir.Value{{ID: 2}}}
	block := &ir.Block{ID: 1, Name: "entry", Instructions: []*ir.Instruction{list, ret}}
	fn := &ir.Function{ID: 1, Name: "<module>", Qualname: "<module>", Kind: ir.ModuleUnit, Entry: block, Blocks: []*ir.Block{block}}
	_, err := emit(&ir.Program{Module: fn, Functions: []*ir.Function{fn}})
	if err == nil {
		t.Fatal("emit accepted a starred display")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Errorf("error = %v, want an explicit unsupported diagnostic", err)
	}
}
