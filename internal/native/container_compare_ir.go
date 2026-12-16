package native

import "fmt"

// Equality, membership, comparison and binary-operator helpers for containers.
// They recurse through nested containers and only fall back to the assembly
// runtimes for scalar values, where the existing int/bool/float/str rules
// already apply.

func (e *emitter) emitEqualitySupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_seq_equal(i64 %%a, i64 %%b, i64 %%base, i64 %%depth) {
entry:
  %%deep = icmp sge i64 %%depth, %d
  br i1 %%deep, label %%seq_deep, label %%seq_body
seq_deep:
  call void @scute_raise(ptr %s)
  ret i64 0
seq_body:
  %%livea = call i64 @scute_list_resolve(i64 %%a)
  %%liveb = call i64 @scute_list_resolve(i64 %%b)
  %%apaddr = and i64 %%livea, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%liveb, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%alen = load i64, ptr %%ap
  %%blen = load i64, ptr %%bp
  %%different = icmp ne i64 %%alen, %%blen
  br i1 %%different, label %%false, label %%loop
loop:
  %%i = phi i64 [ 0, %%seq_body ], [ %%next, %%next_block ]
  %%done = icmp sge i64 %%i, %%alen
  br i1 %%done, label %%true, label %%body
body:
  %%aoff = add i64 %%i, %%base
  %%ap2 = getelementptr i64, ptr %%ap, i64 %%aoff
  %%aelem = load i64, ptr %%ap2
  %%boff = add i64 %%i, %%base
  %%bp2 = getelementptr i64, ptr %%bp, i64 %%boff
  %%belem = load i64, ptr %%bp2
  %%same = call i64 @scute_equal_value_depth(i64 %%aelem, i64 %%belem, i64 %%depth)
  %%no = icmp eq i64 %%same, 0
  br i1 %%no, label %%false, label %%next_block
next_block:
  %%next = add i64 %%i, 1
  br label %%loop
true:
  ret i64 1
false:
  ret i64 0
}

define internal i64 @scute_range_equal(i64 %%a, i64 %%b) {
entry:
  %%alen = call i64 @scute_range_length(i64 %%a)
  %%blen = call i64 @scute_range_length(i64 %%b)
  %%different = icmp ne i64 %%alen, %%blen
  br i1 %%different, label %%false, label %%check_empty
check_empty:
  %%empty = icmp eq i64 %%alen, 0
  br i1 %%empty, label %%true, label %%compare
compare:
  %%apaddr = and i64 %%a, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%b, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%astartp = getelementptr i64, ptr %%ap, i64 1
  %%astart = load i64, ptr %%astartp
  %%bstartp = getelementptr i64, ptr %%bp, i64 1
  %%bstart = load i64, ptr %%bstartp
  %%same_start = icmp eq i64 %%astart, %%bstart
  %%astepp = getelementptr i64, ptr %%ap, i64 3
  %%astep = load i64, ptr %%astepp
  %%bstepp = getelementptr i64, ptr %%bp, i64 3
  %%bstep = load i64, ptr %%bstepp
  %%same_step = icmp eq i64 %%astep, %%bstep
  %%same = and i1 %%same_start, %%same_step
  %%raw = zext i1 %%same to i64
  ret i64 %%raw
true:
  ret i64 1
false:
  ret i64 0
}

define internal i64 @scute_equal_value(i64 %%a, i64 %%b) {
entry:
  %%result = call i64 @scute_equal_value_depth(i64 %%a, i64 %%b, i64 0)
  ret i64 %%result
}

define internal i64 @scute_equal_value_depth(i64 %%a, i64 %%b, i64 %%depth) {
entry:
  %%deep = icmp sge i64 %%depth, %d
  br i1 %%deep, label %%eq_deep, label %%check_identity
eq_deep:
  call void @scute_raise(ptr %s)
  ret i64 0
check_identity:
  %%identical = icmp eq i64 %%a, %%b
  br i1 %%identical, label %%true, label %%check_instance
check_instance:
  %%a_inst_raw = call i64 @scute_is_instance(i64 %%a)
  %%b_inst_raw = call i64 @scute_is_instance(i64 %%b)
  %%a_inst = icmp ne i64 %%a_inst_raw, 0
  %%b_inst = icmp ne i64 %%b_inst_raw, 0
  %%any_inst = or i1 %%a_inst, %%b_inst
  br i1 %%any_inst, label %%instance_equal, label %%check_types
instance_equal:
  %%inst_raw = call i64 @scute_instance_eq(i64 %%a, i64 %%b)
  ret i64 %%inst_raw
check_types:
  %%at = and i64 %%a, 7
  %%bt = and i64 %%b, 7
  %%a_bigraw = call i64 @scute_is_bigint(i64 %%a)
  %%b_bigraw = call i64 @scute_is_bigint(i64 %%b)
  %%a_isbig = icmp ne i64 %%a_bigraw, 0
  %%b_isbig = icmp ne i64 %%b_bigraw, 0
  %%has_big = or i1 %%a_isbig, %%b_isbig
  br i1 %%has_big, label %%bigint_equal, label %%check_seq
check_seq:
  %%a_list = icmp eq i64 %%at, 6
  %%b_list = icmp eq i64 %%bt, 6
  %%a_tuple = icmp eq i64 %%at, 7
  %%b_tuple = icmp eq i64 %%bt, 7
  %%a_obj = icmp eq i64 %%at, 0
  %%b_obj = icmp eq i64 %%bt, 0
  %%list_pair = and i1 %%a_list, %%b_list
  %%tuple_pair = and i1 %%a_tuple, %%b_tuple
  %%seq_pair = or i1 %%list_pair, %%tuple_pair
  br i1 %%seq_pair, label %%seq, label %%check_obj
check_obj:
  %%obj_pair = and i1 %%a_obj, %%b_obj
  br i1 %%obj_pair, label %%obj, label %%check_any
check_any:
  %%a_cont0 = or i1 %%a_list, %%a_tuple
  %%a_cont = or i1 %%a_cont0, %%a_obj
  %%b_cont0 = or i1 %%b_list, %%b_tuple
  %%b_cont = or i1 %%b_cont0, %%b_obj
  %%any = or i1 %%a_cont, %%b_cont
  br i1 %%any, label %%false, label %%primitive
primitive:
  %%result = call i64 @scute_rt_compare(i64 0, i64 %%a, i64 %%b)
  %%raw = ashr i64 %%result, 3
  ret i64 %%raw
seq:
  %%base = select i1 %%list_pair, i64 2, i64 1
  %%nextdepth = add i64 %%depth, 1
  %%equal = call i64 @scute_seq_equal(i64 %%a, i64 %%b, i64 %%base, i64 %%nextdepth)
  ret i64 %%equal
obj:
  %%ra = call i64 @scute_resolve_boxed(i64 %%a)
  %%rb = call i64 @scute_resolve_boxed(i64 %%b)
  %%apaddr = and i64 %%ra, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%rb, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%akind = load i64, ptr %%ap
  %%bkind = load i64, ptr %%bp
  %%a_range = icmp eq i64 %%akind, 9
  %%b_range = icmp eq i64 %%bkind, 9
  %%both_range = and i1 %%a_range, %%b_range
  br i1 %%both_range, label %%range, label %%check_iter
check_iter:
  %%a_iter = icmp eq i64 %%akind, 8
  %%b_iter = icmp eq i64 %%bkind, 8
  %%both_iter = and i1 %%a_iter, %%b_iter
  br i1 %%both_iter, label %%iter, label %%check_dict
check_dict:
  %%a_dict = icmp eq i64 %%akind, %d
  %%b_dict = icmp eq i64 %%bkind, %d
  %%both_dict = and i1 %%a_dict, %%b_dict
  br i1 %%both_dict, label %%dict, label %%check_set
check_set:
  %%a_set = icmp eq i64 %%akind, %d
  %%b_set = icmp eq i64 %%bkind, %d
  %%both_set = and i1 %%a_set, %%b_set
  br i1 %%both_set, label %%set_equal, label %%check_buffer
check_buffer:
  %%a_buf0 = icmp eq i64 %%akind, %d
  %%a_buf1 = icmp eq i64 %%akind, %d
  %%a_buf = or i1 %%a_buf0, %%a_buf1
  %%b_buf0 = icmp eq i64 %%bkind, %d
  %%b_buf1 = icmp eq i64 %%bkind, %d
  %%b_buf = or i1 %%b_buf0, %%b_buf1
  %%both_buf = and i1 %%a_buf, %%b_buf
  br i1 %%both_buf, label %%buffer_equal, label %%false
buffer_equal:
  %%beq = call i64 @scute_bytes_equal(i64 %%a, i64 %%b)
  ret i64 %%beq
range:
  %%rqual = call i64 @scute_range_equal(i64 %%a, i64 %%b)
  ret i64 %%rqual
dict:
  %%ddepth = add i64 %%depth, 1
  %%dqual = call i64 @scute_dict_equal(i64 %%a, i64 %%b, i64 %%ddepth)
  ret i64 %%dqual
set_equal:
  %%sdepth = add i64 %%depth, 1
  %%squal = call i64 @scute_set_equal(i64 %%a, i64 %%b, i64 %%sdepth)
  ret i64 %%squal
iter:
  %%same_ptr = icmp eq i64 %%a, %%b
  %%iraw = zext i1 %%same_ptr to i64
  ret i64 %%iraw
bigint_equal:
  %%bigcmp = call i64 @scute_bigint_cmp_value(i64 %%a, i64 %%b)
  %%big_incomparable = icmp eq i64 %%bigcmp, 2
  br i1 %%big_incomparable, label %%false, label %%bigint_check_float
bigint_check_float:
  %%big_unsupported = icmp eq i64 %%bigcmp, 3
  br i1 %%big_unsupported, label %%big_float_error, label %%bigint_compare
bigint_compare:
  %%big_same = icmp eq i64 %%bigcmp, 0
  %%big_raw = zext i1 %%big_same to i64
  ret i64 %%big_raw
big_float_error:
  %%bfeqt = call i64 @scute_float_compare(i64 0, i64 %%a, i64 %%b)
  %%bfeqraw = ashr i64 %%bfeqt, 3
  ret i64 %%bfeqraw
true:
  ret i64 1
false:
  ret i64 0
}

`, containerDepthLimit, m.orderRecursion, containerDepthLimit, m.orderRecursion,
		containerKindDict, containerKindDict, containerKindSet, containerKindSet,
		containerKindBytes, containerKindByteArray, containerKindBytes, containerKindByteArray)
}

func (e *emitter) emitContainsSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_str_contains(ptr %%hay, ptr %%needle) {
entry:
  %%first = load i8, ptr %%needle
  %%empty = icmp eq i8 %%first, 0
  br i1 %%empty, label %%found, label %%outer
outer:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%hp = getelementptr i8, ptr %%hay, i64 %%i
  %%hc = load i8, ptr %%hp
  %%hay_end = icmp eq i8 %%hc, 0
  br i1 %%hay_end, label %%not_found, label %%body
body:
  %%j = phi i64 [ 0, %%outer ], [ %%jnext, %%inner_next ]
  %%np = getelementptr i8, ptr %%needle, i64 %%j
  %%nc = load i8, ptr %%np
  %%needle_end = icmp eq i8 %%nc, 0
  br i1 %%needle_end, label %%found, label %%compare
compare:
  %%total = add i64 %%i, %%j
  %%hpp = getelementptr i8, ptr %%hay, i64 %%total
  %%hcc = load i8, ptr %%hpp
  %%same = icmp eq i8 %%hcc, %%nc
  br i1 %%same, label %%inner_next, label %%next
inner_next:
  %%jnext = add i64 %%j, 1
  br label %%body
next:
  %%inext = add i64 %%i, 1
  br label %%outer
found:
  ret i64 1
not_found:
  ret i64 0
}

define internal i64 @scute_contains_value(i64 %%needle, i64 %%hay) {
entry:
  %%tag = and i64 %%hay, 7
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
sequence:
  %%live = call i64 @scute_list_resolve(i64 %%hay)
  %%ptraddr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%base = select i1 %%is_list, i64 2, i64 1
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%sequence ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%not_found, label %%body
body:
  %%off = add i64 %%i, %%base
  %%ep = getelementptr i64, ptr %%ptr, i64 %%off
  %%elem = load i64, ptr %%ep
  %%same = call i64 @scute_equal_value(i64 %%needle, i64 %%elem)
  %%found = icmp ne i64 %%same, 0
  br i1 %%found, label %%found_block, label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
string:
  %%ntag = and i64 %%needle, 7
  %%needle_str = icmp eq i64 %%ntag, 4
  br i1 %%needle_str, label %%string_ok, label %%string_bad
string_ok:
  %%hayptraddr = and i64 %%hay, -8
  %%hayptr = inttoptr i64 %%hayptraddr to ptr
  %%needleptraddr = and i64 %%needle, -8
  %%needleptr = inttoptr i64 %%needleptraddr to ptr
  %%text = call i64 @scute_str_contains(ptr %%hayptr, ptr %%needleptr)
  ret i64 %%text
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%hay)
  %%optraddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%optraddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_range = icmp eq i64 %%kind, 9
  br i1 %%is_range, label %%range, label %%check_dict
check_dict:
  %%is_dict = icmp eq i64 %%kind, %d
  br i1 %%is_dict, label %%dict_member, label %%check_set
check_set:
  %%is_set = icmp eq i64 %%kind, %d
  br i1 %%is_set, label %%set_member, label %%check_buffer
check_buffer:
  %%is_bytes = icmp eq i64 %%kind, %d
  %%is_bytearray = icmp eq i64 %%kind, %d
  %%is_buffer = or i1 %%is_bytes, %%is_bytearray
  br i1 %%is_buffer, label %%buffer_member, label %%check_instance
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance_member, label %%bad
buffer_member:
  %%bfound = call i64 @scute_bytes_contains(i64 %%needle, i64 %%resolved)
  ret i64 %%bfound
dict_member:
  %%infound = call i64 @scute_dict_contains(i64 %%resolved, i64 %%needle)
  ret i64 %%infound
set_member:
  %%sfound = call i64 @scute_set_contains(i64 %%resolved, i64 %%needle)
  ret i64 %%sfound
instance_member:
  %%ifound = call i64 @scute_instance_contains(i64 %%resolved, i64 %%needle)
  ret i64 %%ifound
range:
  %%ntag2 = and i64 %%needle, 7
  %%n_int = icmp eq i64 %%ntag2, 1
  %%n_bool = icmp eq i64 %%ntag2, 2
  %%n_number = or i1 %%n_int, %%n_bool
  br i1 %%n_number, label %%range_loop, label %%not_found
range_loop:
  %%nraw = ashr i64 %%needle, 3
  %%rlen = call i64 @scute_range_length(i64 %%resolved)
  %%rptraddr = and i64 %%resolved, -8
  %%rptr = inttoptr i64 %%rptraddr to ptr
  %%startp = getelementptr i64, ptr %%rptr, i64 1
  %%startt = load i64, ptr %%startp
  %%stepp = getelementptr i64, ptr %%rptr, i64 3
  %%stept = load i64, ptr %%stepp
  %%start = ashr i64 %%startt, 3
  %%step = ashr i64 %%stept, 3
  br label %%range_body
range_body:
  %%ri = phi i64 [ 0, %%range_loop ], [ %%rinext, %%range_next ]
  %%rdone = icmp sge i64 %%ri, %%rlen
  br i1 %%rdone, label %%not_found, label %%range_check
range_check:
  %%delta = mul i64 %%ri, %%step
  %%value = add i64 %%start, %%delta
  %%match = icmp eq i64 %%value, %%nraw
  br i1 %%match, label %%found_block, label %%range_next
range_next:
  %%rinext = add i64 %%ri, 1
  br label %%range_body
found_block:
  ret i64 1
not_found:
  ret i64 0
string_bad:
  call void @scute_raise(ptr %s)
  ret i64 0
bad:
  call void @scute_raise(ptr %s)
  ret i64 0
}

`, containerKindDict, containerKindSet, containerKindBytes, containerKindByteArray,
		containerKindInstance, m.stringMember, m.membership)
}

func (e *emitter) emitCompareSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_order_cmp(i64 %%a, i64 %%b) {
entry:
  %%result = call i64 @scute_order_cmp_depth(i64 %%a, i64 %%b, i64 0)
  ret i64 %%result
}

define internal i64 @scute_order_cmp_depth(i64 %%a, i64 %%b, i64 %%depth) {
entry:
  %%too_deep = icmp sge i64 %%depth, %d
  br i1 %%too_deep, label %%deep_error, label %%order_body
deep_error:
  call void @scute_raise(ptr %s)
  ret i64 0
order_body:
  %%at = and i64 %%a, 7
  %%bt = and i64 %%b, 7
  %%a_bigraw = call i64 @scute_is_bigint(i64 %%a)
  %%b_bigraw = call i64 @scute_is_bigint(i64 %%b)
  %%a_isbig = icmp ne i64 %%a_bigraw, 0
  %%b_isbig = icmp ne i64 %%b_bigraw, 0
  %%has_big = or i1 %%a_isbig, %%b_isbig
  br i1 %%has_big, label %%bigint_order, label %%check_seq
check_seq:
  %%a_list = icmp eq i64 %%at, 6
  %%b_list = icmp eq i64 %%bt, 6
  %%a_tuple = icmp eq i64 %%at, 7
  %%b_tuple = icmp eq i64 %%bt, 7
  %%both_list = and i1 %%a_list, %%b_list
  %%both_tuple = and i1 %%a_tuple, %%b_tuple
  %%both_seq = or i1 %%both_list, %%both_tuple
  br i1 %%both_seq, label %%seq, label %%check_buffer
check_buffer:
  %%ak = call i64 @scute_bytes_kind(i64 %%a)
  %%bk = call i64 @scute_bytes_kind(i64 %%b)
  %%a_buf = icmp ne i64 %%ak, 0
  %%b_buf = icmp ne i64 %%bk, 0
  %%both_buf = and i1 %%a_buf, %%b_buf
  br i1 %%both_buf, label %%buffer_order, label %%scalar
buffer_order:
  %%bcmp = call i64 @scute_bytes_compare(i64 %%a, i64 %%b)
  ret i64 %%bcmp
seq:
  %%livea = call i64 @scute_list_resolve(i64 %%a)
  %%liveb = call i64 @scute_list_resolve(i64 %%b)
  %%apaddr = and i64 %%livea, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%liveb, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%alen = load i64, ptr %%ap
  %%blen = load i64, ptr %%bp
  %%base = select i1 %%both_list, i64 2, i64 1
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%seq ], [ %%next, %%next_block ]
  %%aend = icmp sge i64 %%i, %%alen
  %%bend = icmp sge i64 %%i, %%blen
  %%both_end = and i1 %%aend, %%bend
  br i1 %%both_end, label %%equal, label %%check_end
check_end:
  br i1 %%aend, label %%less, label %%check_bend
check_bend:
  br i1 %%bend, label %%greater, label %%body
body:
  %%aoff = add i64 %%i, %%base
  %%ap2 = getelementptr i64, ptr %%ap, i64 %%aoff
  %%aelem = load i64, ptr %%ap2
  %%boff = add i64 %%i, %%base
  %%bp2 = getelementptr i64, ptr %%bp, i64 %%boff
  %%belem = load i64, ptr %%bp2
  %%nextdepth = add i64 %%depth, 1
  %%cmp = call i64 @scute_order_cmp_depth(i64 %%aelem, i64 %%belem, i64 %%nextdepth)
  %%same = icmp eq i64 %%cmp, 0
  br i1 %%same, label %%next_block, label %%diff
diff:
  ret i64 %%cmp
next_block:
  %%next = add i64 %%i, 1
  br label %%loop
less:
  ret i64 -1
greater:
  ret i64 1
equal:
  ret i64 0
scalar:
  ; Ordering is defined for two numbers (including floats, which the assembly
  ; runtime promotes) and for two strings. Any other scalar pair is unorderable
  ; and raises through the cooperative channel instead of exiting.
  %%scalar_a_int = icmp eq i64 %%at, 1
  %%scalar_a_bool = icmp eq i64 %%at, 2
  %%scalar_a_float = icmp eq i64 %%at, 5
  %%scalar_a_num0 = or i1 %%scalar_a_int, %%scalar_a_bool
  %%scalar_a_num = or i1 %%scalar_a_num0, %%scalar_a_float
  %%scalar_b_int = icmp eq i64 %%bt, 1
  %%scalar_b_bool = icmp eq i64 %%bt, 2
  %%scalar_b_float = icmp eq i64 %%bt, 5
  %%scalar_b_num0 = or i1 %%scalar_b_int, %%scalar_b_bool
  %%scalar_b_num = or i1 %%scalar_b_num0, %%scalar_b_float
  %%scalar_both_num = and i1 %%scalar_a_num, %%scalar_b_num
  %%scalar_a_str = icmp eq i64 %%at, 4
  %%scalar_b_str = icmp eq i64 %%bt, 4
  %%scalar_both_str = and i1 %%scalar_a_str, %%scalar_b_str
  %%scalar_ok = or i1 %%scalar_both_num, %%scalar_both_str
  br i1 %%scalar_ok, label %%scalar_compare, label %%scalar_error
scalar_error:
  call void @scute_raise(ptr %s)
  ret i64 0
scalar_compare:
  %%lt = call i64 @scute_rt_compare(i64 2, i64 %%a, i64 %%b)
  %%ltraw = ashr i64 %%lt, 3
  %%islt = icmp ne i64 %%ltraw, 0
  br i1 %%islt, label %%less, label %%check_eq
check_eq:
  %%eqt = call i64 @scute_rt_compare(i64 0, i64 %%a, i64 %%b)
  %%eqraw = ashr i64 %%eqt, 3
  %%iseq = icmp ne i64 %%eqraw, 0
  br i1 %%iseq, label %%equal, label %%greater
bigint_order:
  %%bigcmp = call i64 @scute_bigint_cmp_value(i64 %%a, i64 %%b)
  %%big_incomparable = icmp eq i64 %%bigcmp, 2
  br i1 %%big_incomparable, label %%big_order_error, label %%bigint_check_float
bigint_check_float:
  %%big_unsupported = icmp eq i64 %%bigcmp, 3
  br i1 %%big_unsupported, label %%big_order_float, label %%bigint_order_result
bigint_order_result:
  ret i64 %%bigcmp
big_order_error:
  call void @scute_raise(ptr %s)
  ret i64 0
big_order_float:
  %%bigfloatcmp = call i64 @scute_bigint_float_cmp(i64 %%a, i64 %%b)
  %%bigfloatnan = icmp eq i64 %%bigfloatcmp, 2
  %%bigfloatres = select i1 %%bigfloatnan, i64 1, i64 %%bigfloatcmp
  ret i64 %%bigfloatres
}

define internal i64 @scute_compare_value(i64 %%op, i64 %%a, i64 %%b) {
entry:
  %%is_in = icmp eq i64 %%op, 8
  %%is_notin = icmp eq i64 %%op, 9
  %%membership = or i1 %%is_in, %%is_notin
  br i1 %%membership, label %%member, label %%check_equality
check_equality:
  %%is_eq = icmp eq i64 %%op, 0
  %%is_ne = icmp eq i64 %%op, 1
  %%equality = or i1 %%is_eq, %%is_ne
  br i1 %%equality, label %%equal, label %%check_identity
check_identity:
  %%is_is = icmp eq i64 %%op, 6
  %%is_isnot = icmp eq i64 %%op, 7
  %%identity = or i1 %%is_is, %%is_isnot
  br i1 %%identity, label %%delegate, label %%check_order
check_order:
  %%at = and i64 %%a, 7
  %%bt = and i64 %%b, 7
  %%a_bigraw = call i64 @scute_is_bigint(i64 %%a)
  %%b_bigraw = call i64 @scute_is_bigint(i64 %%b)
  %%a_isbig = icmp ne i64 %%a_bigraw, 0
  %%b_isbig = icmp ne i64 %%b_bigraw, 0
  %%has_big = or i1 %%a_isbig, %%b_isbig
  br i1 %%has_big, label %%big_order_entry, label %%check_seq_order
big_order_entry:
  %%bo_a_float = icmp eq i64 %%at, 5
  %%bo_b_float = icmp eq i64 %%bt, 5
  %%bo_any_float = or i1 %%bo_a_float, %%bo_b_float
  br i1 %%bo_any_float, label %%big_float_order, label %%order_seq
big_float_order:
  %%bo_cmp = call i64 @scute_bigint_float_cmp(i64 %%a, i64 %%b)
  %%bo_nan = icmp eq i64 %%bo_cmp, 2
  br i1 %%bo_nan, label %%order_nan, label %%big_order_map
big_order_map:
  %%bo_is_lt = icmp eq i64 %%op, 2
  %%bo_is_le = icmp eq i64 %%op, 3
  %%bo_is_gt = icmp eq i64 %%op, 4
  %%bo_is_ge = icmp eq i64 %%op, 5
  %%bo_neg = icmp slt i64 %%bo_cmp, 0
  %%bo_le = icmp sle i64 %%bo_cmp, 0
  %%bo_gt = icmp sgt i64 %%bo_cmp, 0
  %%bo_ge = icmp sge i64 %%bo_cmp, 0
  %%bo_rlt = select i1 %%bo_is_lt, i1 %%bo_neg, i1 false
  %%bo_rle = select i1 %%bo_is_le, i1 %%bo_le, i1 false
  %%bo_rgt = select i1 %%bo_is_gt, i1 %%bo_gt, i1 false
  %%bo_rge = select i1 %%bo_is_ge, i1 %%bo_ge, i1 false
  %%bo_r01 = or i1 %%bo_rlt, %%bo_rle
  %%bo_r23 = or i1 %%bo_rgt, %%bo_rge
  %%bo_res = or i1 %%bo_r01, %%bo_r23
  %%bo_raw = zext i1 %%bo_res to i64
  %%bo_shifted = shl i64 %%bo_raw, 3
  %%bo_tagged = or i64 %%bo_shifted, 2
  ret i64 %%bo_tagged
order_nan:
  ret i64 2
check_seq_order:
  %%a_list = icmp eq i64 %%at, 6
  %%b_list = icmp eq i64 %%bt, 6
  %%a_tuple = icmp eq i64 %%at, 7
  %%b_tuple = icmp eq i64 %%bt, 7
  %%a_obj = icmp eq i64 %%at, 0
  %%b_obj = icmp eq i64 %%bt, 0
  %%both_list = and i1 %%a_list, %%b_list
  %%both_tuple = and i1 %%a_tuple, %%b_tuple
  %%same_seq = or i1 %%both_list, %%both_tuple
  br i1 %%same_seq, label %%order_seq, label %%check_bytes_order
check_bytes_order:
  %%ak = call i64 @scute_bytes_kind(i64 %%a)
  %%bk = call i64 @scute_bytes_kind(i64 %%b)
  %%a_buf = icmp ne i64 %%ak, 0
  %%b_buf = icmp ne i64 %%bk, 0
  %%both_buf = and i1 %%a_buf, %%b_buf
  br i1 %%both_buf, label %%order_seq, label %%check_any
check_any:
  %%ac0 = or i1 %%a_list, %%a_tuple
  %%ac = or i1 %%ac0, %%a_obj
  %%bc0 = or i1 %%b_list, %%b_tuple
  %%bc = or i1 %%bc0, %%b_obj
  %%any = or i1 %%ac, %%bc
  br i1 %%any, label %%unorderable, label %%delegate
order_seq:
  %%cmp = call i64 @scute_order_cmp(i64 %%a, i64 %%b)
  %%is_lt = icmp eq i64 %%op, 2
  %%is_le = icmp eq i64 %%op, 3
  %%is_gt = icmp eq i64 %%op, 4
  %%is_ge = icmp eq i64 %%op, 5
  %%neg = icmp slt i64 %%cmp, 0
  %%le = icmp sle i64 %%cmp, 0
  %%gt = icmp sgt i64 %%cmp, 0
  %%ge = icmp sge i64 %%cmp, 0
  %%rlt = select i1 %%is_lt, i1 %%neg, i1 false
  %%rle = select i1 %%is_le, i1 %%le, i1 false
  %%rgt = select i1 %%is_gt, i1 %%gt, i1 false
  %%rge = select i1 %%is_ge, i1 %%ge, i1 false
  %%r01 = or i1 %%rlt, %%rle
  %%r23 = or i1 %%rgt, %%rge
  %%res = or i1 %%r01, %%r23
  %%oraw = zext i1 %%res to i64
  %%oshifted = shl i64 %%oraw, 3
  %%otagged = or i64 %%oshifted, 2
  ret i64 %%otagged
delegate:
  ; Ordering on scalars is delegated to the assembly runtime only for pairs it
  ; defines: two numbers (float promotion included) or two strings. Everything
  ; else is unorderable and must raise instead of exiting.
  %%delegate_order_low = icmp uge i64 %%op, 2
  %%delegate_order_high = icmp sle i64 %%op, 5
  %%delegate_ordering = and i1 %%delegate_order_low, %%delegate_order_high
  br i1 %%delegate_ordering, label %%delegate_check_order, label %%delegate_call
delegate_check_order:
  %%delegate_at = and i64 %%a, 7
  %%delegate_bt = and i64 %%b, 7
  %%delegate_a_int = icmp eq i64 %%delegate_at, 1
  %%delegate_a_bool = icmp eq i64 %%delegate_at, 2
  %%delegate_a_float = icmp eq i64 %%delegate_at, 5
  %%delegate_a_num0 = or i1 %%delegate_a_int, %%delegate_a_bool
  %%delegate_a_num = or i1 %%delegate_a_num0, %%delegate_a_float
  %%delegate_b_int = icmp eq i64 %%delegate_bt, 1
  %%delegate_b_bool = icmp eq i64 %%delegate_bt, 2
  %%delegate_b_float = icmp eq i64 %%delegate_bt, 5
  %%delegate_b_num0 = or i1 %%delegate_b_int, %%delegate_b_bool
  %%delegate_b_num = or i1 %%delegate_b_num0, %%delegate_b_float
  %%delegate_both_num = and i1 %%delegate_a_num, %%delegate_b_num
  %%delegate_a_str = icmp eq i64 %%delegate_at, 4
  %%delegate_b_str = icmp eq i64 %%delegate_bt, 4
  %%delegate_both_str = and i1 %%delegate_a_str, %%delegate_b_str
  %%delegate_ok = or i1 %%delegate_both_num, %%delegate_both_str
  br i1 %%delegate_ok, label %%delegate_call, label %%unorderable
delegate_call:
  %%result = call i64 @scute_rt_compare(i64 %%op, i64 %%a, i64 %%b)
  ret i64 %%result
member:
  %%found = call i64 @scute_contains_value(i64 %%a, i64 %%b)
  %%inverted = xor i64 %%found, 1
  %%raw = select i1 %%is_notin, i64 %%inverted, i64 %%found
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, 2
  ret i64 %%tagged
equal:
  %%eq_at = and i64 %%a, 7
  %%eq_bt = and i64 %%b, 7
  %%eq_a_float = icmp eq i64 %%eq_at, 5
  %%eq_b_float = icmp eq i64 %%eq_bt, 5
  %%eq_both_float = and i1 %%eq_a_float, %%eq_b_float
  br i1 %%eq_both_float, label %%delegate, label %%equal_impl
equal_impl:
  %%equal_raw = call i64 @scute_equal_value(i64 %%a, i64 %%b)
  %%unequal_raw = xor i64 %%equal_raw, 1
  %%eqvalue = select i1 %%is_ne, i64 %%unequal_raw, i64 %%equal_raw
  %%eqshifted = shl i64 %%eqvalue, 3
  %%eqtagged = or i64 %%eqshifted, 2
  ret i64 %%eqtagged
unorderable:
  call void @scute_raise(ptr %s)
  ret i64 2
}

`, containerDepthLimit, m.orderRecursion, m.unorderable, m.unorderable, m.unorderable)
}
