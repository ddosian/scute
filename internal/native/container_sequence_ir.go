package native

import "fmt"

// This file emits the sequence, range and iteration helpers as
// target-independent LLVM IR: length, range construction and length, list and
// tuple allocation, list mutation, item access and iterator protocol.

func (e *emitter) emitLength(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_len_value(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%is_list = icmp eq i64 %%tag, 6
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_obj = icmp eq i64 %%tag, 0
  %%is_seq = or i1 %%is_list, %%is_tuple
  br i1 %%is_str, label %%string, label %%check_seq
check_seq:
  br i1 %%is_seq, label %%sequence, label %%check_obj
check_obj:
  br i1 %%is_obj, label %%object, label %%bad
string:
  %%sptraddr = and i64 %%value, -8
  %%sptr = inttoptr i64 %%sptraddr to ptr
  %%count = call i64 @scute_utf8_len(ptr %%sptr)
  %%stagged = call i64 @scute_tag_int(i64 %%count)
  ret i64 %%stagged
sequence:
  %%live = call i64 @scute_list_resolve(i64 %%value)
  %%ptraddr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%tagged = call i64 @scute_tag_int(i64 %%len)
  ret i64 %%tagged
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%optraddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%optraddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_range = icmp eq i64 %%kind, 9
  %%is_dict = icmp eq i64 %%kind, %d
  %%is_set = icmp eq i64 %%kind, %d
  %%is_mapping = or i1 %%is_dict, %%is_set
  br i1 %%is_range, label %%range, label %%check_mapping
check_mapping:
  br i1 %%is_mapping, label %%mapping, label %%check_bigint
check_bigint:
  %%is_bigint = icmp eq i64 %%kind, %d
  br i1 %%is_bigint, label %%bigint, label %%check_buffer
check_buffer:
  %%is_bytes = icmp eq i64 %%kind, %d
  %%is_bytearray = icmp eq i64 %%kind, %d
  %%is_buffer = or i1 %%is_bytes, %%is_bytearray
  br i1 %%is_buffer, label %%buffer, label %%check_instance
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance, label %%check_stat_len
check_stat_len:
  ; containerKindStat = 37 is a ten-field tuple-like record
  %%is_stat_len = icmp eq i64 %%kind, 37
  br i1 %%is_stat_len, label %%stat_len, label %%iterator
stat_len:
  ret i64 81
instance:
  %%ilen = call i64 @scute_instance_len(i64 %%resolved)
  ret i64 %%ilen
buffer:
  %%blenp = getelementptr i64, ptr %%optr, i64 1
  %%blen = load i64, ptr %%blenp
  %%btagged = call i64 @scute_tag_int(i64 %%blen)
  ret i64 %%btagged
range:
  %%rlen = call i64 @scute_range_length(i64 %%resolved)
  %%rtoo = icmp sgt i64 %%rlen, 1152921504606846975
  br i1 %%rtoo, label %%range_too_long, label %%range_ok
range_ok:
  %%rtagged = call i64 @scute_tag_int(i64 %%rlen)
  ret i64 %%rtagged
range_too_long:
  call void @scute_rt_error(ptr %s)
  unreachable
mapping:
  %%mlenp = getelementptr i64, ptr %%optr, i64 1
  %%mlen = load i64, ptr %%mlenp
  %%mtagged = call i64 @scute_tag_int(i64 %%mlen)
  ret i64 %%mtagged
bigint:
  call void @scute_rt_error(ptr %s)
  unreachable
iterator:
  call void @scute_rt_error(ptr %s)
  unreachable
bad:
  %%is_none = icmp eq i64 %%tag, 3
  %%is_float = icmp eq i64 %%tag, 5
  %%is_bool = icmp eq i64 %%tag, 2
  %%msg0 = select i1 %%is_bool, ptr %s, ptr %s
  %%msg1 = select i1 %%is_float, ptr %s, ptr %%msg0
  %%msg2 = select i1 %%is_none, ptr %s, ptr %%msg1
  call void @scute_rt_error(ptr %%msg2)
  unreachable
}

`, containerKindDict, containerKindSet, containerKindBigInt,
		containerKindBytes, containerKindByteArray, containerKindInstance,
		m.rangeTooLong, m.lenInt, m.lenIterator, m.lenBool, m.lenInt, m.lenFloat, m.lenNone)
}

func (e *emitter) emitRangeSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_range_int(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%ok = or i1 %%is_int, %%is_bool
  br i1 %%ok, label %%convert, label %%check_big
check_big:
  %%big_raw = call i64 @scute_is_bigint(i64 %%value)
  %%big = icmp ne i64 %%big_raw, 0
  br i1 %%big, label %%too_big, label %%bad
convert:
  %%raw = ashr i64 %%value, 3
  ret i64 %%raw
too_big:
  call void @scute_rt_error(ptr %s)
  unreachable
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_range_length(i64 %%value) {
entry:
  %%ptraddr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%startp = getelementptr i64, ptr %%ptr, i64 1
  %%startt = load i64, ptr %%startp
  %%stopp = getelementptr i64, ptr %%ptr, i64 2
  %%stopt = load i64, ptr %%stopp
  %%stepp = getelementptr i64, ptr %%ptr, i64 3
  %%stept = load i64, ptr %%stepp
  %%start = ashr i64 %%startt, 3
  %%stop = ashr i64 %%stopt, 3
  %%step = ashr i64 %%stept, 3
  %%positive = icmp sgt i64 %%step, 0
  br i1 %%positive, label %%positive_step, label %%negative_step
positive_step:
  %%p_empty = icmp sge i64 %%start, %%stop
  br i1 %%p_empty, label %%zero, label %%p_count
p_count:
  %%p_span = sub i64 %%stop, %%start
  %%p_top = add i64 %%p_span, %%step
  %%p_top1 = sub i64 %%p_top, 1
  %%p_result = sdiv i64 %%p_top1, %%step
  ret i64 %%p_result
negative_step:
  %%n_empty = icmp sle i64 %%start, %%stop
  br i1 %%n_empty, label %%zero, label %%n_count
n_count:
  %%n_span = sub i64 %%start, %%stop
  %%n_step = sub i64 0, %%step
  %%n_top = add i64 %%n_span, %%n_step
  %%n_top1 = sub i64 %%n_top, 1
  %%n_result = sdiv i64 %%n_top1, %%n_step
  ret i64 %%n_result
zero:
  ret i64 0
}

define internal i64 @scute_range_new(i64 %%start, i64 %%stop, i64 %%step) {
entry:
  %%zero_step = icmp eq i64 %%step, 0
  br i1 %%zero_step, label %%bad, label %%ok
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%ptr = call ptr @scute_alloc_words(i64 4)
  store i64 9, ptr %%ptr
  %%tagged_start = call i64 @scute_tag_int(i64 %%start)
  %%startp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%tagged_start, ptr %%startp
  %%tagged_stop = call i64 @scute_tag_int(i64 %%stop)
  %%stopp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%tagged_stop, ptr %%stopp
  %%tagged_step = call i64 @scute_tag_int(i64 %%step)
  %%stepp = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%tagged_step, ptr %%stepp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

`, m.rangeArgBig, m.rangeArgs, m.rangeZeroStep)
}

func (e *emitter) emitListSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_list_new(i64 %%count) {
entry:
  %%words = add i64 %%count, 2
  %%ptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %%count, ptr %%ptr
  %%capp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%count, ptr %%capp
  %%addr = ptrtoint ptr %%ptr to i64
  %%tagged = or i64 %%addr, 6
  ret i64 %%tagged
}

define internal void @scute_list_init(i64 %%list, i64 %%index, i64 %%value) {
entry:
  %%ptraddr = and i64 %%list, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%offset = add i64 %%index, 2
  %%p = getelementptr i64, ptr %%ptr, i64 %%offset
  store i64 %%value, ptr %%p
  ret void
}

; LIST_APPEND mutates the list header in place unless it must grow. Growth
; allocates a larger object, copies the elements, and leaves a superseded header
; at the old address so every alias keeps observing the live list. The tagged
; pointer is written back through the stack cell the emitter owns for the
; accumulator.
define internal void @scute_list_append(ptr %%cell, i64 %%value) {
entry:
  %%loaded = load i64, ptr %%cell
  %%current = call i64 @scute_list_resolve(i64 %%loaded)
  store i64 %%current, ptr %%cell
  %%tag = and i64 %%current, 7
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%ok, label %%bad
ok:
  %%ptraddr = and i64 %%current, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 0
  %%len = load i64, ptr %%lenp
  %%capp = getelementptr i64, ptr %%ptr, i64 1
  %%cap = load i64, ptr %%capp
  %%full = icmp sge i64 %%len, %%cap
  br i1 %%full, label %%grow, label %%store
grow:
  %%cap_zero = icmp eq i64 %%cap, 0
  %%cap_double = mul i64 %%cap, 2
  %%newcap = select i1 %%cap_zero, i64 4, i64 %%cap_double
  %%words = add i64 %%newcap, 2
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  %%copycount = add i64 %%len, 2
  call void @scute_copy_words(ptr %%newptr, ptr %%ptr, i64 %%copycount)
  %%newcapp = getelementptr i64, ptr %%newptr, i64 1
  store i64 %%newcap, ptr %%newcapp
  %%newaddr = ptrtoint ptr %%newptr to i64
  %%newtagged = or i64 %%newaddr, 6
  store i64 -1, ptr %%lenp
  store i64 %%newtagged, ptr %%capp
  store i64 %%newtagged, ptr %%cell
  br label %%store
store:
  %%target = phi ptr [ %%ptr, %%ok ], [ %%newptr, %%grow ]
  %%count = phi i64 [ %%len, %%ok ], [ %%len, %%grow ]
  %%offset = add i64 %%count, 2
  %%ep = getelementptr i64, ptr %%target, i64 %%offset
  store i64 %%value, ptr %%ep
  %%nextcount = add i64 %%count, 1
  %%lenp2 = getelementptr i64, ptr %%target, i64 0
  store i64 %%nextcount, ptr %%lenp2
  ret void
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_list_set(i64 %%list, i64 %%index, i64 %%value) {
entry:
  %%tag = and i64 %%list, 7
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%ok, label %%bad_target
bad_target:
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%msg0 = select i1 %%is_str, ptr %s, ptr %s
  %%msg = select i1 %%is_tuple, ptr %s, ptr %%msg0
  call void @scute_raise(ptr %%msg)
  ret void
ok:
  %%live = call i64 @scute_list_resolve(i64 %%list)
  %%itag = and i64 %%index, 7
  %%index_obj = icmp eq i64 %%itag, 0
  %%index_zero = icmp eq i64 %%index, 0
  %%maybe = xor i1 %%index_zero, true
  %%check = and i1 %%index_obj, %%maybe
  br i1 %%check, label %%maybe_slice, label %%set
maybe_slice:
  %%iaddr = and i64 %%index, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%ikind = load i64, ptr %%iptr
  %%is_slice = icmp eq i64 %%ikind, 10
  br i1 %%is_slice, label %%slice_set, label %%set
slice_set:
  call void @scute_list_slice_set(i64 %%list, i64 %%index, i64 %%value)
  ret void
set:
  %%raw = call i64 @scute_index_int(i64 %%index)
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%unwind_out, label %%checked
unwind_out:
  ret void
checked:
  %%ptraddr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%negative = icmp slt i64 %%raw, 0
  %%shifted = add i64 %%raw, %%len
  %%use = select i1 %%negative, i64 %%shifted, i64 %%raw
  %%below = icmp slt i64 %%use, 0
  %%above = icmp sge i64 %%use, %%len
  %%out = or i1 %%below, %%above
  br i1 %%out, label %%range_bad, label %%store
store:
  %%offset = add i64 %%use, 2
  %%p = getelementptr i64, ptr %%ptr, i64 %%offset
  store i64 %%value, ptr %%p
  ret void
range_bad:
  call void @scute_raise(ptr %s)
  ret void
}

`, m.appendTarget, m.strAssign, m.assignGeneric, m.tupleAssign, m.listIndex)
}

func (e *emitter) emitTupleSupport() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_tuple_new(i64 %%count) {
entry:
  %%words = add i64 %%count, 1
  %%ptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %%count, ptr %%ptr
  %%addr = ptrtoint ptr %%ptr to i64
  %%tagged = or i64 %%addr, 7
  ret i64 %%tagged
}

define internal void @scute_tuple_init(i64 %%tuple, i64 %%index, i64 %%value) {
entry:
  %%ptraddr = and i64 %%tuple, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%offset = add i64 %%index, 1
  %%p = getelementptr i64, ptr %%ptr, i64 %%offset
  store i64 %%value, ptr %%p
  ret void
}

`)
}

func (e *emitter) emitItemSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_item_get(i64 %%value, i64 %%index) {
entry:
  %%itag = and i64 %%index, 7
  %%index_obj = icmp eq i64 %%itag, 0
  %%index_zero = icmp eq i64 %%index, 0
  %%maybe_slice = xor i1 %%index_zero, true
  %%check = and i1 %%index_obj, %%maybe_slice
  br i1 %%check, label %%check_slice, label %%plain
check_slice:
  %%iaddr = and i64 %%index, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%ikind = load i64, ptr %%iptr
  %%is_slice = icmp eq i64 %%ikind, 10
  br i1 %%is_slice, label %%slice, label %%plain
slice:
  %%vtag = and i64 %%value, 7
  %%sl_list = icmp eq i64 %%vtag, 6
  %%sl_tuple = icmp eq i64 %%vtag, 7
  %%sl_str = icmp eq i64 %%vtag, 4
  %%sl_seq = or i1 %%sl_list, %%sl_tuple
  br i1 %%sl_seq, label %%seq_slice, label %%slice_str_check
slice_str_check:
  br i1 %%sl_str, label %%str_slice, label %%slice_object
seq_slice:
  %%slice_base = select i1 %%sl_list, i64 2, i64 1
  %%slice_tag = select i1 %%sl_list, i64 6, i64 7
  %%sliced = call i64 @scute_slice_seq(i64 %%value, i64 %%index, i64 %%slice_base, i64 %%slice_tag)
  ret i64 %%sliced
str_slice:
  %%cut = call i64 @scute_str_slice(i64 %%value, i64 %%index)
  ret i64 %%cut
slice_object:
  %%svresolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%svaddr = and i64 %%svresolved, -8
  %%svptr = inttoptr i64 %%svaddr to ptr
  %%svkind = load i64, ptr %%svptr
  %%slice_range = icmp eq i64 %%svkind, 9
  br i1 %%slice_range, label %%range_slice_ok, label %%slice_check_dict
slice_check_dict:
  %%slice_dict = icmp eq i64 %%svkind, %d
  br i1 %%slice_dict, label %%dict_slice, label %%slice_check_set
slice_check_set:
  %%slice_set = icmp eq i64 %%svkind, %d
  br i1 %%slice_set, label %%set_slice_bad, label %%slice_check_bytes
slice_check_bytes:
  %%slice_bytes = icmp eq i64 %%svkind, %d
  %%slice_bytearray = icmp eq i64 %%svkind, %d
  %%slice_buffer = or i1 %%slice_bytes, %%slice_bytearray
  br i1 %%slice_buffer, label %%bytes_slice, label %%slice_check_instance
bytes_slice:
  %%bytes_sliced = call i64 @scute_bytes_slice(i64 %%svresolved, i64 %%index)
  ret i64 %%bytes_sliced
slice_check_instance:
  %%slice_instance = icmp eq i64 %%svkind, %d
  br i1 %%slice_instance, label %%slice_instance_get, label %%slice_not_sub
slice_instance_get:
  %%slice_hooked = call i64 @scute_instance_getitem(i64 %%svresolved, i64 %%index)
  ret i64 %%slice_hooked
dict_slice:
  %%slicedict = call i64 @scute_dict_get(i64 %%svresolved, i64 %%index)
  ret i64 %%slicedict
set_slice_bad:
  call void @scute_raise(ptr %s)
  ret i64 3
range_slice_ok:
  %%rsliced = call i64 @scute_range_slice(i64 %%svresolved, i64 %%index)
  ret i64 %%rsliced
slice_not_sub:
  call void @scute_raise(ptr %s)
  ret i64 3
plain:
  %%tag = and i64 %%value, 7
  %%is_list = icmp eq i64 %%tag, 6
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%is_obj = icmp eq i64 %%tag, 0
  %%is_seq = or i1 %%is_list, %%is_tuple
  br i1 %%is_seq, label %%seq, label %%check_str
check_str:
  br i1 %%is_str, label %%string, label %%check_obj
check_obj:
  br i1 %%is_obj, label %%object, label %%not_sub
seq:
  %%raw = call i64 @scute_index_int(i64 %%index)
  %%rawp = load i64, ptr @.scute_pending_exception
  %%rawraised = icmp ne i64 %%rawp, 0
  br i1 %%rawraised, label %%seq_index_bad, label %%seq_index_ok
seq_index_bad:
  ret i64 3
seq_index_ok:
  %%live = call i64 @scute_list_resolve(i64 %%value)
  %%ptraddr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%negative = icmp slt i64 %%raw, 0
  %%shifted = add i64 %%raw, %%len
  %%use = select i1 %%negative, i64 %%shifted, i64 %%raw
  %%below = icmp slt i64 %%use, 0
  %%above = icmp sge i64 %%use, %%len
  %%out = or i1 %%below, %%above
  br i1 %%out, label %%seq_bad, label %%seq_ok
seq_ok:
  %%base = select i1 %%is_list, i64 2, i64 1
  %%offset = add i64 %%use, %%base
  %%p = getelementptr i64, ptr %%ptr, i64 %%offset
  %%elem = load i64, ptr %%p
  ret i64 %%elem
seq_bad:
  %%msg = select i1 %%is_list, ptr %s, ptr %s
  call void @scute_raise(ptr %%msg)
  ret i64 3
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%optraddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%optraddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_range = icmp eq i64 %%kind, 9
  br i1 %%is_range, label %%range, label %%check_dict
check_dict:
  %%is_dict = icmp eq i64 %%kind, %d
  br i1 %%is_dict, label %%dict, label %%check_set
check_set:
  %%is_set = icmp eq i64 %%kind, %d
  br i1 %%is_set, label %%set_bad, label %%check_bytes
check_bytes:
  %%is_bytes = icmp eq i64 %%kind, %d
  %%is_bytearray = icmp eq i64 %%kind, %d
  %%is_buffer = or i1 %%is_bytes, %%is_bytearray
  br i1 %%is_buffer, label %%buffer_get, label %%check_instance
buffer_get:
  %%buffer_value = call i64 @scute_bytes_item(i64 %%resolved, i64 %%index)
  ret i64 %%buffer_value
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance_get, label %%check_stat
check_stat:
  ; containerKindStat = 37
  %%is_stat = icmp eq i64 %%kind, 37
  br i1 %%is_stat, label %%stat_get, label %%check_type
stat_get:
  %%stat_item = call i64 @scute_stat_item(i64 %%resolved, i64 %%index)
  ret i64 %%stat_item
instance_get:
  %%hooked = call i64 @scute_instance_getitem(i64 %%resolved, i64 %%index)
  ret i64 %%hooked
check_type:
  %%is_type = icmp eq i64 %%kind, %d
  br i1 %%is_type, label %%type_sub, label %%not_sub
type_sub:
  %%cgip = ptrtoint ptr %s to i64
  %%cgikey = or i64 %%cgip, %d
  %%cgipair = call { i64, i64 } @scute_type_lookup_optional(i64 %%resolved, i64 %%cgikey)
  %%cgifound = extractvalue { i64, i64 } %%cgipair, 0
  %%has_cgi = icmp ne i64 %%cgifound, 0
  br i1 %%has_cgi, label %%type_sub_call, label %%not_sub
type_sub_call:
  %%cgivalue = extractvalue { i64, i64 } %%cgipair, 1
  %%cgifn = call i64 @scute_descriptor_get(i64 %%cgivalue, i64 %%resolved, i64 %%resolved)
  %%cgiargv = alloca i64, i64 1
  store i64 %%index, ptr %%cgiargv
  %%cgiresult = call i64 @scute_call_value(i64 %%cgifn, i32 1, ptr %%cgiargv, i64 0)
  ret i64 %%cgiresult
dict:
  %%dvalue = call i64 @scute_dict_get(i64 %%resolved, i64 %%index)
  ret i64 %%dvalue
set_bad:
  call void @scute_raise(ptr %s)
  ret i64 3
range:
  %%rraw = call i64 @scute_index_int(i64 %%index)
  %%rrawp = load i64, ptr @.scute_pending_exception
  %%rrawraised = icmp ne i64 %%rrawp, 0
  br i1 %%rrawraised, label %%range_index_bad, label %%range_index_ok
range_index_bad:
  ret i64 3
range_index_ok:
  %%rlen = call i64 @scute_range_length(i64 %%resolved)
  %%rnegative = icmp slt i64 %%rraw, 0
  %%rshifted = add i64 %%rraw, %%rlen
  %%ruse = select i1 %%rnegative, i64 %%rshifted, i64 %%rraw
  %%rbelow = icmp slt i64 %%ruse, 0
  %%rabove = icmp sge i64 %%ruse, %%rlen
  %%rout = or i1 %%rbelow, %%rabove
  br i1 %%rout, label %%range_bad, label %%range_ok
range_ok:
  %%startp = getelementptr i64, ptr %%optr, i64 1
  %%startt = load i64, ptr %%startp
  %%stepp = getelementptr i64, ptr %%optr, i64 3
  %%stept = load i64, ptr %%stepp
  %%start = ashr i64 %%startt, 3
  %%step = ashr i64 %%stept, 3
  %%delta = mul i64 %%ruse, %%step
  %%result = add i64 %%start, %%delta
  %%tagged = call i64 @scute_tag_int(i64 %%result)
  ret i64 %%tagged
range_bad:
  call void @scute_raise(ptr %s)
  ret i64 3
string:
  %%sraw = call i64 @scute_str_index(i64 %%index)
  %%srawp = load i64, ptr @.scute_pending_exception
  %%srawraised = icmp ne i64 %%srawp, 0
  br i1 %%srawraised, label %%str_index_bad, label %%str_index_ok
str_index_bad:
  ret i64 3
str_index_ok:
  %%sptraddr = and i64 %%value, -8
  %%sptr = inttoptr i64 %%sptraddr to ptr
  %%slen = call i64 @scute_utf8_len(ptr %%sptr)
  %%snegative = icmp slt i64 %%sraw, 0
  %%sshifted = add i64 %%sraw, %%slen
  %%suse = select i1 %%snegative, i64 %%sshifted, i64 %%sraw
  %%sbelow = icmp slt i64 %%suse, 0
  %%sabove = icmp sge i64 %%suse, %%slen
  %%sout = or i1 %%sbelow, %%sabove
  br i1 %%sout, label %%str_bad, label %%str_ok
str_ok:
  %%char = call i64 @scute_str_char(i64 %%value, i64 %%suse)
  ret i64 %%char
str_bad:
  call void @scute_raise(ptr %s)
  ret i64 3
not_sub:
  call void @scute_raise(ptr %s)
  ret i64 3
}

`, containerKindDict, containerKindSet, containerKindBytes, containerKindByteArray, containerKindInstance,
		m.setSubscript, m.notSubscript,
		m.listIndex, m.tupleIndex, containerKindDict, containerKindSet, containerKindBytes,
		containerKindByteArray, containerKindInstance,
		containerKindType, e.str("__class_getitem__"), tagStr, m.setSubscript,
		m.rangeIndex, m.strIndex, m.notSubscript)
}

func (e *emitter) emitIterationSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_iter_expected(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%object, label %%none
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%oaddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%oaddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_dict = icmp eq i64 %%kind, %d
  %%is_set = icmp eq i64 %%kind, %d
  %%mapping = or i1 %%is_dict, %%is_set
  br i1 %%mapping, label %%sized, label %%none
sized:
  %%lenp = getelementptr i64, ptr %%optr, i64 1
  %%size = load i64, ptr %%lenp
  ret i64 %%size
none:
  ret i64 -1
}

define internal i64 @scute_iter_check(i64 %%expected, i64 %%source) {
entry:
  %%tag = and i64 %%source, 7
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%check_obj, label %%ok
check_obj:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%source)
  %%oaddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%oaddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_dict = icmp eq i64 %%kind, %d
  br i1 %%is_dict, label %%dict, label %%check_set
dict:
  %%dlenp = getelementptr i64, ptr %%optr, i64 1
  %%dlen = load i64, ptr %%dlenp
  br label %%compare
check_set:
  %%is_set = icmp eq i64 %%kind, %d
  br i1 %%is_set, label %%set, label %%ok
set:
  %%slenp = getelementptr i64, ptr %%optr, i64 1
  %%slen = load i64, ptr %%slenp
  br label %%compare
compare:
  %%current = phi i64 [ %%dlen, %%dict ], [ %%slen, %%set ]
  %%msg = phi ptr [ %s, %%dict ], [ %s, %%set ]
  %%changed = icmp ne i64 %%current, %%expected
  br i1 %%changed, label %%fail, label %%ok
fail:
  call void @scute_raise(ptr %%msg)
  ret i64 1
ok:
  ret i64 0
}

define internal i64 @scute_get_iter(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_list = icmp eq i64 %%tag, 6
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%is_obj = icmp eq i64 %%tag, 0
  %%is_seq = or i1 %%is_list, %%is_tuple
  %%is_direct = or i1 %%is_seq, %%is_str
  %%known = or i1 %%is_direct, %%is_obj
  br i1 %%known, label %%check_obj, label %%bad
check_obj:
  br i1 %%is_obj, label %%object, label %%make
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%optraddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%optraddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_iter = icmp eq i64 %%kind, 8
  br i1 %%is_iter, label %%identity, label %%check_range
check_range:
  %%is_range = icmp eq i64 %%kind, 9
  %%is_gen = icmp eq i64 %%kind, %d
  %%is_dict = icmp eq i64 %%kind, %d
  %%is_set = icmp eq i64 %%kind, %d
  %%is_mapping = or i1 %%is_dict, %%is_set
  br i1 %%is_gen, label %%identity, label %%check_range2
check_range2:
  br i1 %%is_range, label %%make, label %%check_mapping
check_mapping:
  br i1 %%is_mapping, label %%make, label %%check_buffer
check_buffer:
  %%is_bytes = icmp eq i64 %%kind, %d
  %%is_bytearray = icmp eq i64 %%kind, %d
  %%is_buffer = or i1 %%is_bytes, %%is_bytearray
  br i1 %%is_buffer, label %%make, label %%check_instance
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance, label %%check_file
check_file:
  ; containerKindFile = 36 is its own iterator, as in CPython
  %%is_file = icmp eq i64 %%kind, 36
  br i1 %%is_file, label %%identity, label %%bad
instance:
  %%iterated = call i64 @scute_instance_iter(i64 %%resolved)
  ret i64 %%iterated
identity:
  ret i64 %%value
make:
  %%ptr = call ptr @scute_alloc_words(i64 4)
  store i64 8, ptr %%ptr
  %%indexp = getelementptr i64, ptr %%ptr, i64 1
  store i64 0, ptr %%indexp
  %%sourcep = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%value, ptr %%sourcep
  %%expected = call i64 @scute_iter_expected(i64 %%value)
  %%expectedp = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%expected, ptr %%expectedp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
bad:
  call void @scute_raise(ptr %s)
  ret i64 3
}

define internal { i64, i64 } @scute_iter_next(i64 %%iterator) {
entry:
  %%tag = and i64 %%iterator, 7
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%check_kind, label %%bad
check_kind:
  %%ptraddr = and i64 %%iterator, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%kind = load i64, ptr %%ptr
  %%is_iter = icmp eq i64 %%kind, 8
  br i1 %%is_iter, label %%cont, label %%check_generator
check_generator:
  %%is_gen = icmp eq i64 %%kind, %d
  br i1 %%is_gen, label %%gen_resume, label %%check_file_iter
check_file_iter:
  ; containerKindFile = 36 yields lines through scute_file_iter_next
  %%is_file_iter = icmp eq i64 %%kind, 36
  br i1 %%is_file_iter, label %%file_resume, label %%bad
file_resume:
  %%file_pair = call { i64, i64 } @scute_file_iter_next(i64 %%iterator)
  ret { i64, i64 } %%file_pair
gen_resume:
  ; next() sends None; send() writes its operand into the same word.
  %%gen_inputp = getelementptr i64, ptr %%ptr, i64 %d
  store i64 3, ptr %%gen_inputp
  %%gen_codep = getelementptr i64, ptr %%ptr, i64 3
  %%gen_code = load i64, ptr %%gen_codep
  %%gen_fn = inttoptr i64 %%gen_code to ptr
  %%gen_result = call { i64, i64 } %%gen_fn(i64 %%iterator)
  ret { i64, i64 } %%gen_result
cont:
  %%indexp = getelementptr i64, ptr %%ptr, i64 1
  %%index = load i64, ptr %%indexp
  %%sourcep = getelementptr i64, ptr %%ptr, i64 2
  %%source = load i64, ptr %%sourcep
  %%expectedp = getelementptr i64, ptr %%ptr, i64 3
  %%expected = load i64, ptr %%expectedp
  %%verify = icmp sge i64 %%expected, 0
  br i1 %%verify, label %%verify_block, label %%iter_body
verify_block:
  %%iter_changed = call i64 @scute_iter_check(i64 %%expected, i64 %%source)
  %%iter_abort = icmp ne i64 %%iter_changed, 0
  br i1 %%iter_abort, label %%iteration_error, label %%iter_body
iteration_error:
  %%err0 = insertvalue { i64, i64 } undef, i64 3, 0
  %%err1 = insertvalue { i64, i64 } %%err0, i64 1, 1
  ret { i64, i64 } %%err1
iter_body:
  %%stag = and i64 %%source, 7
  %%src_list = icmp eq i64 %%stag, 6
  %%src_tuple = icmp eq i64 %%stag, 7
  %%src_str = icmp eq i64 %%stag, 4
  %%src_obj = icmp eq i64 %%stag, 0
  %%src_seq = or i1 %%src_list, %%src_tuple
  br i1 %%src_seq, label %%sequence, label %%check_str
check_str:
  br i1 %%src_str, label %%string, label %%check_obj
check_obj:
  br i1 %%src_obj, label %%range_check, label %%bad
range_check:
  %%src_resolved = call i64 @scute_resolve_boxed(i64 %%source)
  %%srcptraddr = and i64 %%src_resolved, -8
  %%srcptr = inttoptr i64 %%srcptraddr to ptr
  %%src_kind = load i64, ptr %%srcptr
  %%is_range = icmp eq i64 %%src_kind, 9
  br i1 %%is_range, label %%range, label %%check_mapping
check_mapping:
  %%is_dict = icmp eq i64 %%src_kind, %d
  br i1 %%is_dict, label %%dict_elem_check, label %%check_set
check_set:
  %%is_set = icmp eq i64 %%src_kind, %d
  br i1 %%is_set, label %%set_elem_check, label %%check_buffer
check_buffer:
  %%is_bytes = icmp eq i64 %%src_kind, %d
  %%is_bytearray = icmp eq i64 %%src_kind, %d
  %%is_buffer = or i1 %%is_bytes, %%is_bytearray
  br i1 %%is_buffer, label %%buffer_elem_check, label %%bad
buffer_elem_check:
  %%blenp = getelementptr i64, ptr %%srcptr, i64 1
  %%blen = load i64, ptr %%blenp
  %%bdone = icmp sge i64 %%index, %%blen
  br i1 %%bdone, label %%exhausted, label %%buffer_elem
buffer_elem:
  %%bdata = call ptr @scute_b_data(i64 %%src_resolved)
  %%bp = getelementptr i8, ptr %%bdata, i64 %%index
  %%bch = load i8, ptr %%bp
  %%braw = zext i8 %%bch to i64
  %%btagged = call i64 @scute_tag_int(i64 %%braw)
  %%bnext = add i64 %%index, 1
  store i64 %%bnext, ptr %%indexp
  %%bp0 = insertvalue { i64, i64 } undef, i64 %%btagged, 0
  %%bp1 = insertvalue { i64, i64 } %%bp0, i64 0, 1
  ret { i64, i64 } %%bp1
dict_elem_check:
  %%dlenp = getelementptr i64, ptr %%srcptr, i64 1
  %%dlen = load i64, ptr %%dlenp
  %%ddone = icmp sge i64 %%index, %%dlen
  br i1 %%ddone, label %%exhausted, label %%dict_elem
dict_elem:
  %%pair = mul i64 %%index, 2
  %%koff = add i64 %%pair, 3
  %%kp = getelementptr i64, ptr %%srcptr, i64 %%koff
  %%key = load i64, ptr %%kp
  %%dnext = add i64 %%index, 1
  store i64 %%dnext, ptr %%indexp
  %%dp0 = insertvalue { i64, i64 } undef, i64 %%key, 0
  %%dp1 = insertvalue { i64, i64 } %%dp0, i64 0, 1
  ret { i64, i64 } %%dp1
set_elem_check:
  %%slenp = getelementptr i64, ptr %%srcptr, i64 1
  %%setlen = load i64, ptr %%slenp
  %%setdone = icmp sge i64 %%index, %%setlen
  br i1 %%setdone, label %%exhausted, label %%set_elem
set_elem:
  %%setoff = add i64 %%index, 3
  %%setep = getelementptr i64, ptr %%srcptr, i64 %%setoff
  %%setelem = load i64, ptr %%setep
  %%setnext = add i64 %%index, 1
  store i64 %%setnext, ptr %%indexp
  %%setp0 = insertvalue { i64, i64 } undef, i64 %%setelem, 0
  %%setp1 = insertvalue { i64, i64 } %%setp0, i64 0, 1
  ret { i64, i64 } %%setp1
sequence:
  %%live_source = call i64 @scute_list_resolve(i64 %%source)
  %%sptraddr = and i64 %%live_source, -8
  %%sptr = inttoptr i64 %%sptraddr to ptr
  %%slen = load i64, ptr %%sptr
  %%sdone = icmp sge i64 %%index, %%slen
  br i1 %%sdone, label %%exhausted, label %%seq_elem
seq_elem:
  %%base = select i1 %%src_list, i64 2, i64 1
  %%offset = add i64 %%index, %%base
  %%ep = getelementptr i64, ptr %%sptr, i64 %%offset
  %%elem = load i64, ptr %%ep
  %%snext = add i64 %%index, 1
  store i64 %%snext, ptr %%indexp
  %%p0 = insertvalue { i64, i64 } undef, i64 %%elem, 0
  %%p1 = insertvalue { i64, i64 } %%p0, i64 0, 1
  ret { i64, i64 } %%p1
string:
  %%strptraddr = and i64 %%source, -8
  %%strptr = inttoptr i64 %%strptraddr to ptr
  %%cp = getelementptr i8, ptr %%strptr, i64 %%index
  %%ch = load i8, ptr %%cp
  %%end = icmp eq i8 %%ch, 0
  br i1 %%end, label %%exhausted, label %%str_elem
str_elem:
  %%width = call i64 @scute_utf8_width(i8 %%ch)
  %%bytes = add i64 %%width, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  call void @scute_copy_bytes(ptr %%buf, ptr %%cp, i64 %%width)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%width
  store i8 0, ptr %%nulp
  %%saddr = ptrtoint ptr %%buf to i64
  %%stagged = or i64 %%saddr, 4
  %%strnext = add i64 %%index, %%width
  store i64 %%strnext, ptr %%indexp
  %%sp0 = insertvalue { i64, i64 } undef, i64 %%stagged, 0
  %%sp1 = insertvalue { i64, i64 } %%sp0, i64 0, 1
  ret { i64, i64 } %%sp1
range:
  %%rlen = call i64 @scute_range_length(i64 %%source)
  %%rdone = icmp sge i64 %%index, %%rlen
  br i1 %%rdone, label %%exhausted, label %%range_elem
range_elem:
  %%rptraddr = and i64 %%source, -8
  %%rptr = inttoptr i64 %%rptraddr to ptr
  %%startp2 = getelementptr i64, ptr %%rptr, i64 1
  %%startt2 = load i64, ptr %%startp2
  %%stepp2 = getelementptr i64, ptr %%rptr, i64 3
  %%stept2 = load i64, ptr %%stepp2
  %%start2 = ashr i64 %%startt2, 3
  %%step2 = ashr i64 %%stept2, 3
  %%delta = mul i64 %%index, %%step2
  %%number = add i64 %%start2, %%delta
  %%number_tagged = call i64 @scute_tag_int(i64 %%number)
  %%rnext = add i64 %%index, 1
  store i64 %%rnext, ptr %%indexp
  %%rp0 = insertvalue { i64, i64 } undef, i64 %%number_tagged, 0
  %%rp1 = insertvalue { i64, i64 } %%rp0, i64 0, 1
  ret { i64, i64 } %%rp1
exhausted:
  %%none0 = insertvalue { i64, i64 } undef, i64 3, 0
  %%none1 = insertvalue { i64, i64 } %%none0, i64 1, 1
  ret { i64, i64 } %%none1
bad:
  ; A caller that already raised (for example get_iter said the value is not
  ; iterable) must keep its exception: report the pair as exhausted and leave
  ; the pending slot untouched.
  %%bad_pending = load i64, ptr @.scute_pending_exception
  %%bad_raised = icmp ne i64 %%bad_pending, 0
  br i1 %%bad_raised, label %%bad_done, label %%bad_raise
bad_raise:
  call void @scute_raise(ptr %s)
  br label %%bad_done
bad_done:
  %%bad0 = insertvalue { i64, i64 } undef, i64 3, 0
  %%bad1 = insertvalue { i64, i64 } %%bad0, i64 1, 1
  ret { i64, i64 } %%bad1
}

`, containerKindDict, containerKindSet, containerKindDict, containerKindSet,
		m.dictChanged, m.setChanged,
		containerKindGenerator, containerKindDict, containerKindSet,
		containerKindBytes, containerKindByteArray, containerKindInstance, m.notIterable,
		containerKindGenerator, generatorInputWord, containerKindDict, containerKindSet,
		containerKindBytes, containerKindByteArray, m.notIterator)
}
