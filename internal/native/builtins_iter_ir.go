package native

import (
	"fmt"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Iterable-to-container builtins: list(), tuple(), enumerate(), zip() and
// reversed().
//
// These builtins all share one primitive: materialising an arbitrary iterable
// into a fresh list through the existing iterator protocol (GET_ITER /
// ITER_NEXT). Lists, tuples, dictionaries (keys), sets, ranges and strings are
// therefore handled by exactly the same code path.
//
// Deliberate divergence from CPython: enumerate(), zip() and reversed() return
// lists here, not lazy view/iterator objects. Iteration, len() and indexing
// therefore work, but repr() prints the materialised list and the objects are
// eager. See docs/LANGUAGE_SUPPORT.md for the compatibility note.
//
// Each distinct zip() arity gets a specialised helper taking the source values
// directly. That keeps every iterator in SSA form and avoids stack allocations
// inside loops.

// zipShapeName registers a zip arity for emission and returns its helper name.
func (e *emitter) zipShapeName(count int) string {
	if name, ok := e.zipNames[count]; ok {
		return name
	}
	name := fmt.Sprintf("scute_zip_%d", count)
	e.zipNames[count] = name
	e.zipList = append(e.zipList, count)
	return name
}

// emitBuiltinIterSupport emits the list/tuple materialisers and the
// enumerate/zip/reversed helpers.
func (e *emitter) emitBuiltinIterSupport(m containerMessages) {
	text := `define internal i64 @scute_list_append_value(i64 %list, i64 %value) {
entry:
  %cell = alloca i64
  store i64 %list, ptr %cell
  call void @scute_list_append(ptr %cell, i64 %value)
  %result = load i64, ptr %cell
  ret i64 %result
}

define internal i64 @scute_list_from_iterable(i64 %value) {
entry:
  %empty = call i64 @scute_list_new(i64 0)
  %iter = call i64 @scute_get_iter(i64 %value)
  br label %loop
loop:
  %list = phi i64 [ %empty, %entry ], [ %next, %body ]
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %elem = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %exit, label %body
body:
  %next = call i64 @scute_list_append_value(i64 %list, i64 %elem)
  br label %loop
exit:
  ret i64 %list
}

define internal i64 @scute_tuple_from_iterable(i64 %value) {
entry:
  %list = call i64 @scute_list_from_iterable(i64 %value)
  %lpaddr = and i64 %list, -8
  %lptr = inttoptr i64 %lpaddr to ptr
  %len = load i64, ptr %lptr
  %tuple = call i64 @scute_tuple_new(i64 %len)
  %tpaddr = and i64 %tuple, -8
  %tptr = inttoptr i64 %tpaddr to ptr
  call void @scute_seq_copy(ptr %tptr, i64 1, ptr %lptr, i64 2, i64 %len)
  ret i64 %tuple
}

define internal i64 @scute_enumerate_value(i64 %value, i64 %start) {
entry:
  %stag = and i64 %start, 7
  %is_int = icmp eq i64 %stag, 1
  %is_bool = icmp eq i64 %stag, 2
  %start_ok = or i1 %is_int, %is_bool
  br i1 %start_ok, label %go, label %bad_start
bad_start:
  call void @scute_rt_error(ptr @@ENUMERATE_START@@)
  unreachable
go:
  %start_raw = ashr i64 %start, 3
  %empty = call i64 @scute_list_new(i64 0)
  %iter = call i64 @scute_get_iter(i64 %value)
  br label %loop
loop:
  %list = phi i64 [ %empty, %go ], [ %next, %body ]
  %index = phi i64 [ %start_raw, %go ], [ %index_next, %body ]
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %elem = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %exit, label %body
body:
  %tuple = call i64 @scute_tuple_new(i64 2)
  %tagged_index = call i64 @scute_tag_int(i64 %index)
  call void @scute_tuple_init(i64 %tuple, i64 0, i64 %tagged_index)
  call void @scute_tuple_init(i64 %tuple, i64 1, i64 %elem)
  %next = call i64 @scute_list_append_value(i64 %list, i64 %tuple)
  %index_next = add i64 %index, 1
  br label %loop
exit:
  ret i64 %list
}

define internal i64 @scute_reversed_value(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %is_list = icmp eq i64 %tag, 6
  %is_tuple = icmp eq i64 %tag, 7
  %is_str = icmp eq i64 %tag, 4
  %is_obj = icmp eq i64 %tag, 0
  %direct0 = or i1 %is_list, %is_tuple
  %direct = or i1 %direct0, %is_str
  br i1 %direct, label %allowed, label %check_obj
check_obj:
  br i1 %is_obj, label %object, label %bad
object:
  %resolved = call i64 @scute_resolve_boxed(i64 %value)
  %oaddr = and i64 %resolved, -8
  %optr = inttoptr i64 %oaddr to ptr
  %kind = load i64, ptr %optr
  %is_range = icmp eq i64 %kind, 9
  %is_bytes = icmp eq i64 %kind, @@KIND_BYTES@@
  %is_bytearray = icmp eq i64 %kind, @@KIND_BYTEARRAY@@
  %is_buffer = or i1 %is_bytes, %is_bytearray
  %ok = or i1 %is_range, %is_buffer
  br i1 %ok, label %allowed, label %bad
allowed:
  %list = call i64 @scute_list_from_iterable(i64 %value)
  %lpaddr = and i64 %list, -8
  %lptr = inttoptr i64 %lpaddr to ptr
  %len = load i64, ptr %lptr
  %half = ashr i64 %len, 1
  %last = sub i64 %len, 1
  br label %outer
outer:
  %i = phi i64 [ 0, %allowed ], [ %i_next, %next ]
  %done = icmp sge i64 %i, %half
  br i1 %done, label %exit, label %body
body:
  %j = sub i64 %last, %i
  %ioff = add i64 %i, 2
  %joff = add i64 %j, 2
  %ip = getelementptr i64, ptr %lptr, i64 %ioff
  %jp = getelementptr i64, ptr %lptr, i64 %joff
  %iv = load i64, ptr %ip
  %jv = load i64, ptr %jp
  store i64 %jv, ptr %ip
  store i64 %iv, ptr %jp
  br label %next
next:
  %i_next = add i64 %i, 1
  br label %outer
exit:
  ret i64 %list
bad:
  call void @scute_rt_error(ptr @@REVERSED_TYPE@@)
  unreachable
}

`
	text = strings.ReplaceAll(text, "@@ENUMERATE_START@@", m.enumerateStart)
	text = strings.ReplaceAll(text, "@@REVERSED_TYPE@@", m.reversedType)
	text = strings.ReplaceAll(text, "@@KIND_BYTES@@", fmt.Sprintf("%d", containerKindBytes))
	text = strings.ReplaceAll(text, "@@KIND_BYTEARRAY@@", fmt.Sprintf("%d", containerKindByteArray))
	e.out.WriteString(text)
	for _, count := range e.zipList {
		e.emitZipHelper(count)
	}
}

// emitZipHelper emits the specialised zip helper for one arity. It stops as
// soon as any input iterator is exhausted, so the result holds the prefix up to
// the shortest input.
func (e *emitter) emitZipHelper(count int) {
	name := e.zipShapeName(count)
	fmt.Fprintf(&e.out, "define internal i64 @%s(", name)
	for i := 0; i < count; i++ {
		if i > 0 {
			e.out.WriteString(", ")
		}
		fmt.Fprintf(&e.out, "i64 %%a%d", i)
	}
	e.out.WriteString(") {\nentry:\n")
	for i := 0; i < count; i++ {
		fmt.Fprintf(&e.out, "  %%iter%d = call i64 @scute_get_iter(i64 %%a%d)\n", i, i)
	}
	e.out.WriteString("  %empty = call i64 @scute_list_new(i64 0)\n")
	e.out.WriteString("  br label %loop\n")
	e.out.WriteString("loop:\n")
	e.out.WriteString("  %list = phi i64 [ %empty, %entry ], [ %next, %store ]\n")
	fmt.Fprintf(&e.out, "  %%tuple = call i64 @scute_tuple_new(i64 %d)\n", count)
	for i := 0; i < count; i++ {
		fmt.Fprintf(&e.out, "  %%pair%d = call { i64, i64 } @scute_iter_next(i64 %%iter%d)\n", i, i)
		fmt.Fprintf(&e.out, "  %%elem%d = extractvalue { i64, i64 } %%pair%d, 0\n", i, i)
		fmt.Fprintf(&e.out, "  %%done%d = extractvalue { i64, i64 } %%pair%d, 1\n", i, i)
		fmt.Fprintf(&e.out, "  %%fin%d = icmp ne i64 %%done%d, 0\n", i, i)
	}
	// Fold the per-iterator exhaustion flags into one condition.
	previous := "fin0"
	for i := 1; i < count; i++ {
		next := fmt.Sprintf("anydone%d", i)
		fmt.Fprintf(&e.out, "  %%%s = or i1 %%%s, %%fin%d\n", next, previous, i)
		previous = next
	}
	fmt.Fprintf(&e.out, "  br i1 %%%s, label %%exit, label %%store\n", previous)
	e.out.WriteString("store:\n")
	for i := 0; i < count; i++ {
		fmt.Fprintf(&e.out, "  call void @scute_tuple_init(i64 %%tuple, i64 %d, i64 %%elem%d)\n", i, i)
	}
	e.out.WriteString("  %next = call i64 @scute_list_append_value(i64 %list, i64 %tuple)\n")
	e.out.WriteString("  br label %loop\n")
	e.out.WriteString("exit:\n")
	e.out.WriteString("  ret i64 %list\n")
	e.out.WriteString("}\n\n")
}

// emitListBuiltin lowers list(): no argument creates an empty list, one
// positional argument materialises an iterable. Any other form is refused.
func (e *emitter) emitListBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("list", instr); err != nil {
		return err
	}
	switch len(instr.Call) {
	case 0:
		e.assign(instr, "call i64 @scute_list_new(i64 0)")
		return nil
	case 1:
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_list_from_iterable(i64 %s)", value))
		return nil
	default:
		return fmt.Errorf("native: list() with %d arguments is not supported yet", len(instr.Call))
	}
}

// emitTupleBuiltin lowers tuple(): no argument creates an empty tuple, one
// positional argument materialises an iterable.
func (e *emitter) emitTupleBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("tuple", instr); err != nil {
		return err
	}
	switch len(instr.Call) {
	case 0:
		e.assign(instr, "call i64 @scute_tuple_new(i64 0)")
		return nil
	case 1:
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_tuple_from_iterable(i64 %s)", value))
		return nil
	default:
		return fmt.Errorf("native: tuple() with %d arguments is not supported yet", len(instr.Call))
	}
}

// emitEnumerateBuiltin lowers enumerate(iterable[, start]). The start default
// is the tagged integer zero; the helper validates a provided start.
func (e *emitter) emitEnumerateBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("enumerate", instr); err != nil {
		return err
	}
	if len(instr.Call) < 1 || len(instr.Call) > 2 {
		return fmt.Errorf("native: enumerate() with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	start := fmt.Sprintf("%d", tagInt)
	if len(instr.Call) == 2 {
		start, err = e.value(instr.Call[1].Value)
		if err != nil {
			return err
		}
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_enumerate_value(i64 %s, i64 %s)", value, start))
	return nil
}

// emitZipBuiltin lowers zip(a, b, ...): at least one positional argument, and
// the result stops at the shortest input.
func (e *emitter) emitZipBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("zip", instr); err != nil {
		return err
	}
	if len(instr.Call) < 1 {
		return fmt.Errorf("native: zip() with 0 arguments is not supported yet")
	}
	values := make([]string, len(instr.Call))
	for i, arg := range instr.Call {
		value, err := e.value(arg.Value)
		if err != nil {
			return err
		}
		values[i] = value
	}
	name := e.zipShapeName(len(values))
	var args strings.Builder
	for i, value := range values {
		if i > 0 {
			args.WriteString(", ")
		}
		args.WriteString("i64 ")
		args.WriteString(value)
	}
	e.assign(instr, fmt.Sprintf("call i64 @%s(%s)", name, args.String()))
	return nil
}

// emitReversedBuiltin lowers reversed(sequence) to a fresh list in reverse
// order. Only list, tuple, str and range are accepted.
func (e *emitter) emitReversedBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("reversed", instr); err != nil {
		return err
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: reversed() with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_reversed_value(i64 %s)", value))
	return nil
}

// emitNextBuiltin lowers next(iterator) and next(iterator, default). An
// exhausted iterator without a default raises StopIteration; with a default it
// returns the default, matching CPython's non-exception interface.
func (e *emitter) emitNextBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("next", instr); err != nil {
		return err
	}
	if len(instr.Call) < 1 || len(instr.Call) > 2 {
		return fmt.Errorf("native: next() with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	defaultValue := "0"
	hasDefault := "0"
	if len(instr.Call) == 2 {
		defaultValue, err = e.value(instr.Call[1].Value)
		if err != nil {
			return err
		}
		hasDefault = "1"
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_next_value(i64 %s, i64 %s, i64 %s)",
		value, defaultValue, hasDefault))
	return nil
}
