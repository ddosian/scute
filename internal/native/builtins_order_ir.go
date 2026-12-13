package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Ordering builtins: sorted(), sum(), min() and max().
//
// sorted() materialises its iterable into a fresh list and stable-sorts it in
// place with an insertion sort. Ordering uses the shared comparison helper, so
// scalars compare exactly as the rest of the backend does and incomparable
// (container) values raise the existing unorderable TypeError. Insertion sort
// shifts an element only when the key is strictly less than its predecessor,
// which keeps equal elements in their original order.
//
// sum() folds the iterable through the shared binary-add helper, starting at
// the provided start value or integer zero.
//
// min()/max() with one argument reduce over an iterable and reject an empty
// input; with two or more arguments they chain the shared order-pick helper.

func (e *emitter) emitBuiltinOrderSupport() {
	e.out.WriteString(`define internal i64 @scute_sum_iterable(i64 %value, i64 %start) {
entry:
  %iter = call i64 @scute_get_iter(i64 %value)
  br label %loop
loop:
  %acc = phi i64 [ %start, %entry ], [ %next, %body ]
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %elem = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %exit, label %body
body:
  %next = call i64 @scute_binary_value(i64 0, i64 %acc, i64 %elem)
  br label %loop
exit:
  ret i64 %acc
}

define internal i64 @scute_order_pick(i64 %current, i64 %candidate, i64 %want_max) {
entry:
  %ismax = icmp ne i64 %want_max, 0
  %op = select i1 %ismax, i64 4, i64 2
  %better = call i64 @scute_compare_value(i64 %op, i64 %candidate, i64 %current)
  %truth = call i64 @scute_truth_value(i64 %better)
  %replace = icmp ne i64 %truth, 0
  %result = select i1 %replace, i64 %candidate, i64 %current
  ret i64 %result
}

define internal i64 @scute_extreme_iterable(i64 %value, i64 %want_max, ptr %empty_message) {
entry:
  %iter = call i64 @scute_get_iter(i64 %value)
  %first = call { i64, i64 } @scute_iter_next(i64 %iter)
  %first_value = extractvalue { i64, i64 } %first, 0
  %first_done = extractvalue { i64, i64 } %first, 1
  %empty = icmp ne i64 %first_done, 0
  br i1 %empty, label %bad, label %loop
loop:
  %current = phi i64 [ %first_value, %entry ], [ %updated, %body ]
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %elem = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %exit, label %body
body:
  %updated = call i64 @scute_order_pick(i64 %current, i64 %elem, i64 %want_max)
  br label %loop
exit:
  ret i64 %current
bad:
  call void @scute_rt_error(ptr %empty_message)
  unreachable
}

define internal i64 @scute_sorted_value(i64 %value) {
entry:
  %list = call i64 @scute_list_from_iterable(i64 %value)
  %lpaddr = and i64 %list, -8
  %lptr = inttoptr i64 %lpaddr to ptr
  %len = load i64, ptr %lptr
  br label %outer
outer:
  %i = phi i64 [ 1, %entry ], [ %i_next, %next_outer ]
  %outer_done = icmp sge i64 %i, %len
  br i1 %outer_done, label %exit, label %inner_entry
inner_entry:
  %key_off = add i64 %i, 2
  %key_ptr = getelementptr i64, ptr %lptr, i64 %key_off
  %key = load i64, ptr %key_ptr
  %j_start = sub i64 %i, 1
  br label %inner
inner:
  %j = phi i64 [ %j_start, %inner_entry ], [ %j_prev, %shift ]
  %below = icmp slt i64 %j, 0
  br i1 %below, label %place, label %compare
compare:
  %j_off = add i64 %j, 2
  %j_ptr = getelementptr i64, ptr %lptr, i64 %j_off
  %prev = load i64, ptr %j_ptr
  %less = call i64 @scute_compare_value(i64 2, i64 %key, i64 %prev)
  %truth = call i64 @scute_truth_value(i64 %less)
  %must_shift = icmp ne i64 %truth, 0
  br i1 %must_shift, label %shift, label %place
shift:
  %dst = add i64 %j, 3
  %dst_ptr = getelementptr i64, ptr %lptr, i64 %dst
  store i64 %prev, ptr %dst_ptr
  %j_prev = sub i64 %j, 1
  br label %inner
place:
  %place_j = phi i64 [ %j, %inner ], [ %j, %compare ]
  %slot = add i64 %place_j, 1
  %slot_off = add i64 %slot, 2
  %slot_ptr = getelementptr i64, ptr %lptr, i64 %slot_off
  store i64 %key, ptr %slot_ptr
  br label %next_outer
next_outer:
  %i_next = add i64 %i, 1
  br label %outer
exit:
  ret i64 %list
}

`)
}

// emitSortedBuiltin lowers sorted(iterable) to a fresh ascending list.
func (e *emitter) emitSortedBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("sorted", instr); err != nil {
		return err
	}
	if len(instr.Call) != 1 {
		return fmt.Errorf("native: sorted() with %d arguments is not supported yet", len(instr.Call))
	}
	value, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_sorted_value(i64 %s)", value))
	return nil
}

// emitSumBuiltin lowers sum(iterable[, start]).
func (e *emitter) emitSumBuiltin(instr *ir.Instruction) error {
	if err := e.checkPositional("sum", instr); err != nil {
		return err
	}
	if len(instr.Call) < 1 || len(instr.Call) > 2 {
		return fmt.Errorf("native: sum() with %d arguments is not supported yet", len(instr.Call))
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
	e.assign(instr, fmt.Sprintf("call i64 @scute_sum_iterable(i64 %s, i64 %s)", value, start))
	return nil
}

// emitMinMaxBuiltin lowers min() and max(). wantMax selects the direction; the
// empty-sequence message is chosen by the caller.
func (e *emitter) emitMinMaxBuiltin(instr *ir.Instruction, name string, wantMax int, empty string) error {
	if err := e.checkPositional(name, instr); err != nil {
		return err
	}
	if len(instr.Call) == 0 {
		return fmt.Errorf("native: %s() with 0 arguments is not supported yet", name)
	}
	if len(instr.Call) == 1 {
		value, err := e.value(instr.Call[0].Value)
		if err != nil {
			return err
		}
		e.assign(instr, fmt.Sprintf("call i64 @scute_extreme_iterable(i64 %s, i64 %d, ptr %s)", value, wantMax, empty))
		return nil
	}
	current, err := e.value(instr.Call[0].Value)
	if err != nil {
		return err
	}
	for i := 1; i < len(instr.Call); i++ {
		next, err := e.value(instr.Call[i].Value)
		if err != nil {
			return err
		}
		picked := e.temp()
		e.line("  %s = call i64 @scute_order_pick(i64 %s, i64 %s, i64 %d)", picked, current, next, wantMax)
		current = picked
	}
	e.assign(instr, "i64 "+current)
	return nil
}
