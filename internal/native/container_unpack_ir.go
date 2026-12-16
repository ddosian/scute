package native

import (
	"fmt"
	"strings"
)

// Sequence unpacking (UNPACK) emitted as target-independent LLVM IR.
//
// Unpacking follows CPython and consumes an iterator, so lists, tuples, ranges
// and strings share one code path and strings contribute one code point per
// value. The star form collects the middle elements into a fresh list.
//
// UNPACK carries its shape as compile-time constants, so every distinct
// (before, after, star) shape gets its own specialised helper returning a
// literal struct. That keeps the value results in SSA form and avoids stack
// allocations inside loops.
//
// Error messages are formatted at runtime because the observed length is only
// known while iterating:
//
//	not enough values to unpack (expected N, got M)
//	too many values to unpack (expected N)
//	not enough values to unpack (expected at least N, got M)

// unpackShape identifies one UNPACK instruction shape.
type unpackShape struct {
	before int
	after  int
	star   int
}

// unpackShapeName registers a shape for emission and returns its helper name.
func (e *emitter) unpackShapeName(before, after, star int) string {
	shape := unpackShape{before: before, after: after, star: star}
	if name, ok := e.unpackNames[shape]; ok {
		return name
	}
	name := fmt.Sprintf("scute_unpack_%d_%d_%d", before, after, star)
	e.unpackNames[shape] = name
	e.unpackList = append(e.unpackList, shape)
	return name
}

// unpackStruct renders the LLVM literal struct type holding n results. An
// empty shape returns raw i64 because callers discard the value.
func unpackStruct(n int) string {
	if n == 0 {
		return "i64"
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = "i64"
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

func (e *emitter) emitUnpackSupport(m containerMessages) {
	e.emitUnpackTypeCheck(m)
	e.emitUnpackError(m)
	for _, shape := range e.unpackList {
		if shape.star == 0 {
			e.emitUnpackExact(shape)
			continue
		}
		e.emitUnpackStar(shape)
	}
}

// emitUnpackTypeCheck rejects non-iterable values with the CPython type name
// before handing the value to the iterator protocol. Iterators themselves are
// accepted: unpacking an iterator is valid Python, and scute_get_iter returns
// the iterator unchanged.
func (e *emitter) emitUnpackTypeCheck(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_unpack_iter(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_list = icmp eq i64 %%tag, 6
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%is_obj = icmp eq i64 %%tag, 0
  %%is_seq = or i1 %%is_list, %%is_tuple
  %%direct = or i1 %%is_seq, %%is_str
  br i1 %%is_obj, label %%check_obj, label %%check_direct
check_direct:
  br i1 %%direct, label %%ok, label %%scalar
scalar:
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%is_none = icmp eq i64 %%tag, 3
  %%is_float = icmp eq i64 %%tag, 5
  %%m0 = select i1 %%is_int, ptr %s, ptr %s
  %%m1 = select i1 %%is_bool, ptr %s, ptr %%m0
  %%m2 = select i1 %%is_none, ptr %s, ptr %%m1
  %%m3 = select i1 %%is_float, ptr %s, ptr %%m2
  call void @scute_raise(ptr %%m3)
  ret i64 3
check_obj:
  %%is_zero = icmp eq i64 %%value, 0
  br i1 %%is_zero, label %%null_obj, label %%object
null_obj:
  call void @scute_raise(ptr %s)
  ret i64 3
object:
  %%oaddr = and i64 %%value, -8
  %%optr = inttoptr i64 %%oaddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_iter = icmp eq i64 %%kind, 8
  %%is_range = icmp eq i64 %%kind, 9
  %%is_bytes = icmp eq i64 %%kind, %d
  %%is_bytearray = icmp eq i64 %%kind, %d
  %%is_buffer = or i1 %%is_bytes, %%is_bytearray
  %%okind = or i1 %%is_iter, %%is_range
  %%okbuf = or i1 %%okind, %%is_buffer
  br i1 %%okbuf, label %%ok, label %%check_slice
check_slice:
  %%is_slice = icmp eq i64 %%kind, 10
  %%omsg = select i1 %%is_slice, ptr %s, ptr %s
  call void @scute_raise(ptr %%omsg)
  ret i64 3
ok:
  %%iter = call i64 @scute_get_iter(i64 %%value)
  ret i64 %%iter
}

`, m.unpackInt, m.unpackOther, m.unpackBool, m.unpackNone, m.unpackFloat,
		m.unpackOther, containerKindBytes, containerKindByteArray, m.unpackSlice, m.unpackOther)
}

// emitUnpackError formats one unpack ValueError into the representation buffer
// and raises it. Integer text comes from the assembly runtime's scratch
// converter, so each number is copied out before the next conversion.
func (e *emitter) emitUnpackError(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal void @scute_unpack_error(i64 %%code, i64 %%expected, i64 %%got) {
entry:
  %%is_too_many = icmp eq i64 %%code, 1
  %%is_at_least = icmp eq i64 %%code, 2
  %%p0 = select i1 %%is_too_many, ptr %s, ptr %s
  %%prefix = select i1 %%is_at_least, ptr %s, ptr %%p0
  %%pos0 = call i64 @scute_repr_cstr(ptr %%prefix, ptr @.scute_repr_buf, i64 0)
  %%expected_tagged = call i64 @scute_tag_int(i64 %%expected)
  %%expected_text = call ptr @scute_rt_str(i64 %%expected_tagged)
  %%pos1 = call i64 @scute_repr_cstr(ptr %%expected_text, ptr @.scute_repr_buf, i64 %%pos0)
  br i1 %%is_too_many, label %%close, label %%with_got
with_got:
  %%pos2 = call i64 @scute_repr_cstr(ptr %s, ptr @.scute_repr_buf, i64 %%pos1)
  %%got_tagged = call i64 @scute_tag_int(i64 %%got)
  %%got_text = call ptr @scute_rt_str(i64 %%got_tagged)
  %%pos3 = call i64 @scute_repr_cstr(ptr %%got_text, ptr @.scute_repr_buf, i64 %%pos2)
  br label %%close
close:
  %%pos4 = phi i64 [ %%pos1, %%entry ], [ %%pos3, %%with_got ]
  %%pos5 = call i64 @scute_repr_cstr(ptr %s, ptr @.scute_repr_buf, i64 %%pos4)
  %%endp = getelementptr i8, ptr @.scute_repr_buf, i64 %%pos5
  store i8 0, ptr %%endp
  %%base = getelementptr [%d x i8], ptr @.scute_repr_buf, i64 0, i64 0
  call void @scute_raise(ptr %%base)
  ret void
}

`, m.tooMany, m.notEnough, m.atLeast, m.gotValues, m.closeParen, containerReprBytes)
}

// emitUnpackExact emits an exact-length unpack. It reads the expected number
// of elements, reports the count consumed when the iterator ends early, and
// then peeks once to detect surplus elements.
func (e *emitter) emitUnpackExact(shape unpackShape) {
	name := e.unpackShapeName(shape.before, shape.after, shape.star)
	count := shape.before + shape.after
	structType := unpackStruct(count)
	fmt.Fprintf(&e.out, "define internal %s @%s(i64 %%value) {\n", structType, name)
	e.line("entry:")
	e.line("  %%iterator = call i64 @scute_unpack_iter(i64 %%value)")
	e.line("  %%unpack_start = load i64, ptr @.scute_pending_exception")
	e.line("  %%unpack_failed = icmp ne i64 %%unpack_start, 0")
	e.line("  br i1 %%unpack_failed, label %%unpack_abort, label %%unpack_ready")
	e.line("unpack_ready:")
	for i := 0; i < count; i++ {
		e.line("  %%pair%d = call { i64, i64 } @scute_iter_next(i64 %%iterator)", i)
		e.line("  %%raisedp%d = load i64, ptr @.scute_pending_exception", i)
		e.line("  %%raised%d = icmp ne i64 %%raisedp%d, 0", i, i)
		e.line("  br i1 %%raised%d, label %%unpack_abort, label %%pair_ok%d", i, i)
		e.line("pair_ok%d:", i)
		e.line("  %%elem%d = extractvalue { i64, i64 } %%pair%d, 0", i, i)
		e.line("  %%done%d = extractvalue { i64, i64 } %%pair%d, 1", i, i)
		e.line("  %%over%d = icmp ne i64 %%done%d, 0", i, i)
		e.line("  br i1 %%over%d, label %%short%d, label %%got%d", i, i, i)
		e.line("short%d:", i)
		e.line("  call void @scute_unpack_error(i64 0, i64 %d, i64 %d)", count, i)
		e.line("  ret %s zeroinitializer", structType)
		e.line("got%d:", i)
	}
	e.line("  %%peek = call { i64, i64 } @scute_iter_next(i64 %%iterator)")
	e.line("  %%peek_pending = load i64, ptr @.scute_pending_exception")
	e.line("  %%peek_raised = icmp ne i64 %%peek_pending, 0")
	e.line("  br i1 %%peek_raised, label %%unpack_abort, label %%peek_ready")
	e.line("peek_ready:")
	e.line("  %%peek_done = extractvalue { i64, i64 } %%peek, 1")
	e.line("  %%has_more = icmp eq i64 %%peek_done, 0")
	e.line("  br i1 %%has_more, label %%too_many, label %%done")
	e.line("too_many:")
	e.line("  call void @scute_unpack_error(i64 1, i64 %d, i64 0)", count)
	e.line("  ret %s zeroinitializer", structType)
	e.line("done:")
	if count == 0 {
		e.line("  ret i64 3")
	} else {
		e.line("  %%s0 = insertvalue %s undef, i64 %%elem0, 0", structType)
		for i := 1; i < count; i++ {
			e.line("  %%s%d = insertvalue %s %%s%d, i64 %%elem%d, %d", i, structType, i-1, i, i)
		}
		e.line("  ret %s %%s%d", structType, count-1)
	}
	e.line("unpack_abort:")
	e.line("  ret %s zeroinitializer", structType)
	e.line("}")
	e.line("")
}

// emitUnpackStar emits a starred unpack. It reads the leading values, gathers
// everything else into a list, then splits that list into the star result and
// the trailing values.
func (e *emitter) emitUnpackStar(shape unpackShape) {
	name := e.unpackShapeName(shape.before, shape.after, shape.star)
	count := shape.before + shape.after + 1
	structType := unpackStruct(count)
	before, after := shape.before, shape.after
	minimum := before + after
	fmt.Fprintf(&e.out, "define internal %s @%s(i64 %%value) {\n", structType, name)
	e.line("entry:")
	e.line("  %%iterator = call i64 @scute_unpack_iter(i64 %%value)")
	e.line("  %%unpack_start = load i64, ptr @.scute_pending_exception")
	e.line("  %%unpack_failed = icmp ne i64 %%unpack_start, 0")
	e.line("  br i1 %%unpack_failed, label %%unpack_abort, label %%unpack_ready")
	e.line("unpack_ready:")
	e.line("  %%cell = alloca i64")
	e.line("  %%empty = call i64 @scute_list_new(i64 0)")
	e.line("  store i64 %%empty, ptr %%cell")
	for i := 0; i < before; i++ {
		e.line("  %%pair%d = call { i64, i64 } @scute_iter_next(i64 %%iterator)", i)
		e.line("  %%raisedp%d = load i64, ptr @.scute_pending_exception", i)
		e.line("  %%raised%d = icmp ne i64 %%raisedp%d, 0", i, i)
		e.line("  br i1 %%raised%d, label %%unpack_abort, label %%pair_ok%d", i, i)
		e.line("pair_ok%d:", i)
		e.line("  %%elem%d = extractvalue { i64, i64 } %%pair%d, 0", i, i)
		e.line("  %%done%d = extractvalue { i64, i64 } %%pair%d, 1", i, i)
		e.line("  %%over%d = icmp ne i64 %%done%d, 0", i, i)
		e.line("  br i1 %%over%d, label %%short%d, label %%got%d", i, i, i)
		e.line("short%d:", i)
		e.line("  call void @scute_unpack_error(i64 2, i64 %d, i64 %d)", minimum, i)
		e.line("  ret %s zeroinitializer", structType)
		e.line("got%d:", i)
	}
	predecessor := "unpack_ready"
	if before > 0 {
		predecessor = fmt.Sprintf("got%d", before-1)
	}
	e.line("  br label %%gather")
	e.line("gather:")
	e.line("  %%rest_count = phi i64 [ 0, %%%s ], [ %%rest_next, %%gather_cont ]", predecessor)
	e.line("  %%rest_pair = call { i64, i64 } @scute_iter_next(i64 %%iterator)")
	e.line("  %%rest_pending = load i64, ptr @.scute_pending_exception")
	e.line("  %%rest_raised = icmp ne i64 %%rest_pending, 0")
	e.line("  br i1 %%rest_raised, label %%unpack_abort, label %%rest_ready")
	e.line("rest_ready:")
	e.line("  %%rest_elem = extractvalue { i64, i64 } %%rest_pair, 0")
	e.line("  %%rest_done = extractvalue { i64, i64 } %%rest_pair, 1")
	e.line("  %%rest_stop = icmp ne i64 %%rest_done, 0")
	e.line("  br i1 %%rest_stop, label %%gather_done, label %%gather_cont")
	e.line("gather_cont:")
	e.line("  call void @scute_list_append(ptr %%cell, i64 %%rest_elem)")
	e.line("  %%rest_next = add i64 %%rest_count, 1")
	e.line("  br label %%gather")
	e.line("gather_done:")
	e.line("  %%short_rest = icmp slt i64 %%rest_count, %d", after)
	e.line("  br i1 %%short_rest, label %%rest_short, label %%rest_ok")
	e.line("rest_short:")
	e.line("  %%got_total = add i64 %%rest_count, %d", before)
	e.line("  call void @scute_unpack_error(i64 2, i64 %d, i64 %%got_total)", minimum)
	e.line("  ret %s zeroinitializer", structType)
	e.line("rest_ok:")
	e.line("  %%keep = sub i64 %%rest_count, %d", after)
	e.line("  %%rest_tagged = load i64, ptr %%cell")
	e.line("  %%rest_live = call i64 @scute_list_resolve(i64 %%rest_tagged)")
	e.line("  %%rest_addr = and i64 %%rest_live, -8")
	e.line("  %%rest_ptr = inttoptr i64 %%rest_addr to ptr")
	e.line("  %%middle_words = add i64 %%keep, 2")
	e.line("  %%middle_ptr = call ptr @scute_alloc_words(i64 %%middle_words)")
	e.line("  store i64 %%keep, ptr %%middle_ptr")
	e.line("  %%middle_cap = getelementptr i64, ptr %%middle_ptr, i64 1")
	e.line("  store i64 %%keep, ptr %%middle_cap")
	e.line("  %%middle_src = getelementptr i64, ptr %%rest_ptr, i64 2")
	e.line("  %%middle_dst = getelementptr i64, ptr %%middle_ptr, i64 2")
	e.line("  call void @scute_copy_words(ptr %%middle_dst, ptr %%middle_src, i64 %%keep)")
	e.line("  %%middle_addr = ptrtoint ptr %%middle_ptr to i64")
	e.line("  %%middle = or i64 %%middle_addr, 6")
	for i := 0; i < after; i++ {
		e.line("  %%tail_index%d = add i64 %%keep, %d", i, i)
		e.line("  %%tail_offset%d = add i64 %%tail_index%d, 2", i, i)
		e.line("  %%tail_ptr%d = getelementptr i64, ptr %%rest_ptr, i64 %%tail_offset%d", i, i)
		e.line("  %%tail%d = load i64, ptr %%tail_ptr%d", i, i)
	}
	e.line("  %%s0 = insertvalue %s undef, i64 %%middle, %d", structType, before)
	previous := "s0"
	for i := 0; i < before; i++ {
		next := fmt.Sprintf("lead%d", i)
		e.line("  %%%s = insertvalue %s %%%s, i64 %%elem%d, %d", next, structType, previous, i, i)
		previous = next
	}
	for i := 0; i < after; i++ {
		next := fmt.Sprintf("trail%d", i)
		e.line("  %%%s = insertvalue %s %%%s, i64 %%tail%d, %d", next, structType, previous, i, before+1+i)
		previous = next
	}
	e.line("  ret %s %%%s", structType, previous)
	e.line("unpack_abort:")
	e.line("  ret %s zeroinitializer", structType)
	e.line("}")
	e.line("")
}
