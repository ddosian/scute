package native

import "fmt"

// Equality, membership, comparison and binary-operator helpers for containers.
// They recurse through nested containers and only fall back to the assembly
// runtimes for scalar values, where the existing int/bool/float/str rules
// already apply.

func (e *emitter) emitEqualitySupport() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_seq_equal(i64 %%a, i64 %%b, i64 %%base) {
entry:
  %%apaddr = and i64 %%a, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%b, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%alen = load i64, ptr %%ap
  %%blen = load i64, ptr %%bp
  %%different = icmp ne i64 %%alen, %%blen
  br i1 %%different, label %%false, label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%next_block ]
  %%done = icmp sge i64 %%i, %%alen
  br i1 %%done, label %%true, label %%body
body:
  %%aoff = add i64 %%i, %%base
  %%ap2 = getelementptr i64, ptr %%ap, i64 %%aoff
  %%aelem = load i64, ptr %%ap2
  %%boff = add i64 %%i, %%base
  %%bp2 = getelementptr i64, ptr %%bp, i64 %%boff
  %%belem = load i64, ptr %%bp2
  %%same = call i64 @scute_equal_value(i64 %%aelem, i64 %%belem)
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
  %%at = and i64 %%a, 7
  %%bt = and i64 %%b, 7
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
  %%equal = call i64 @scute_seq_equal(i64 %%a, i64 %%b, i64 %%base)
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
  br i1 %%both_set, label %%set_equal, label %%false
range:
  %%rqual = call i64 @scute_range_equal(i64 %%a, i64 %%b)
  ret i64 %%rqual
dict:
  %%dqual = call i64 @scute_dict_equal(i64 %%a, i64 %%b)
  ret i64 %%dqual
set_equal:
  %%squal = call i64 @scute_set_equal(i64 %%a, i64 %%b)
  ret i64 %%squal
iter:
  %%same_ptr = icmp eq i64 %%a, %%b
  %%iraw = zext i1 %%same_ptr to i64
  ret i64 %%iraw
false:
  ret i64 0
}

`, containerKindDict, containerKindDict, containerKindSet, containerKindSet)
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
  %%ptraddr = and i64 %%hay, -8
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
  br i1 %%is_set, label %%set_member, label %%bad
dict_member:
  %%infound = call i64 @scute_dict_contains(i64 %%resolved, i64 %%needle)
  ret i64 %%infound
set_member:
  %%sfound = call i64 @scute_set_contains(i64 %%resolved, i64 %%needle)
  ret i64 %%sfound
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
  call void @scute_rt_error(ptr %s)
  unreachable
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, containerKindDict, containerKindSet, m.stringMember, m.membership)
}

func (e *emitter) emitCompareSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_compare_value(i64 %%op, i64 %%a, i64 %%b) {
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
  %%a_list = icmp eq i64 %%at, 6
  %%b_list = icmp eq i64 %%bt, 6
  %%a_tuple = icmp eq i64 %%at, 7
  %%b_tuple = icmp eq i64 %%bt, 7
  %%a_obj = icmp eq i64 %%at, 0
  %%b_obj = icmp eq i64 %%bt, 0
  %%ac0 = or i1 %%a_list, %%a_tuple
  %%ac = or i1 %%ac0, %%a_obj
  %%bc0 = or i1 %%b_list, %%b_tuple
  %%bc = or i1 %%bc0, %%b_obj
  %%any = or i1 %%ac, %%bc
  br i1 %%any, label %%unorderable, label %%delegate
delegate:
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
  %%equal_raw = call i64 @scute_equal_value(i64 %%a, i64 %%b)
  %%unequal_raw = xor i64 %%equal_raw, 1
  %%eqvalue = select i1 %%is_ne, i64 %%unequal_raw, i64 %%equal_raw
  %%eqshifted = shl i64 %%eqvalue, 3
  %%eqtagged = or i64 %%eqshifted, 2
  ret i64 %%eqtagged
unorderable:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, m.unorderable)
}

func (e *emitter) emitBinarySupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal void @scute_seq_copy(ptr %%dst, i64 %%dstbase, ptr %%src, i64 %%srcbase, i64 %%count) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%soff = add i64 %%i, %%srcbase
  %%sp = getelementptr i64, ptr %%src, i64 %%soff
  %%value = load i64, ptr %%sp
  %%doff = add i64 %%i, %%dstbase
  %%dp = getelementptr i64, ptr %%dst, i64 %%doff
  store i64 %%value, ptr %%dp
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}

define internal i64 @scute_seq_concat(i64 %%a, i64 %%b, i64 %%base, i64 %%tag) {
entry:
  %%apaddr = and i64 %%a, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%b, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%alen = load i64, ptr %%ap
  %%blen = load i64, ptr %%bp
  %%total = add i64 %%alen, %%blen
  %%words = add i64 %%total, %%base
  %%ptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %%total, ptr %%ptr
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%list_cap, label %%copy
list_cap:
  %%capp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%total, ptr %%capp
  br label %%copy
copy:
  call void @scute_seq_copy(ptr %%ptr, i64 %%base, ptr %%ap, i64 %%base, i64 %%alen)
  %%second_base = add i64 %%base, %%alen
  call void @scute_seq_copy(ptr %%ptr, i64 %%second_base, ptr %%bp, i64 %%base, i64 %%blen)
  %%addr = ptrtoint ptr %%ptr to i64
  %%tagged = or i64 %%addr, %%tag
  ret i64 %%tagged
}

define internal void @scute_seq_repeat_copy(ptr %%dst, i64 %%base, ptr %%src, i64 %%len, i64 %%count) {
entry:
  br label %%loop
loop:
  %%k = phi i64 [ 0, %%entry ], [ %%knext, %%body ]
  %%done = icmp sge i64 %%k, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%offset = mul i64 %%k, %%len
  %%dstbase = add i64 %%base, %%offset
  call void @scute_seq_copy(ptr %%dst, i64 %%dstbase, ptr %%src, i64 %%base, i64 %%len)
  %%knext = add i64 %%k, 1
  br label %%loop
exit:
  ret void
}

define internal i64 @scute_seq_repeat(i64 %%value, i64 %%count, i64 %%base, i64 %%tag) {
entry:
  %%ctag = and i64 %%count, 7
  %%count_int = icmp eq i64 %%ctag, 1
  %%count_bool = icmp eq i64 %%ctag, 2
  %%count_ok = or i1 %%count_int, %%count_bool
  br i1 %%count_ok, label %%convert, label %%bad_count
convert:
  %%raw = ashr i64 %%count, 3
  %%ptraddr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%nonpositive = icmp sle i64 %%raw, 0
  %%empty_len = icmp eq i64 %%len, 0
  %%empty = or i1 %%nonpositive, %%empty_len
  br i1 %%empty, label %%make_empty, label %%check_size
check_size:
  %%too_many = icmp sgt i64 %%raw, 1073741824
  br i1 %%too_many, label %%too_large, label %%multiply
multiply:
  %%total = mul i64 %%len, %%raw
  %%quotient = sdiv i64 %%total, %%raw
  %%bad_mul = icmp ne i64 %%quotient, %%len
  br i1 %%bad_mul, label %%too_large, label %%make
make:
  %%words = add i64 %%total, %%base
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %%total, ptr %%newptr
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%make_cap, label %%make_copy
make_cap:
  %%capp = getelementptr i64, ptr %%newptr, i64 1
  store i64 %%total, ptr %%capp
  br label %%make_copy
make_copy:
  call void @scute_seq_repeat_copy(ptr %%newptr, i64 %%base, ptr %%ptr, i64 %%len, i64 %%raw)
  %%addr = ptrtoint ptr %%newptr to i64
  %%tagged = or i64 %%addr, %%tag
  ret i64 %%tagged
make_empty:
  %%eptr = call ptr @scute_alloc_words(i64 %%base)
  store i64 0, ptr %%eptr
  %%elist = icmp eq i64 %%tag, 6
  br i1 %%elist, label %%empty_cap, label %%empty_done
empty_cap:
  %%ecapp = getelementptr i64, ptr %%eptr, i64 1
  store i64 0, ptr %%ecapp
  br label %%empty_done
empty_done:
  %%eaddr = ptrtoint ptr %%eptr to i64
  %%etagged = or i64 %%eaddr, %%tag
  ret i64 %%etagged
bad_count:
  call void @scute_rt_error(ptr %s)
  unreachable
too_large:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_binary_value(i64 %%op, i64 %%a, i64 %%b) {
entry:
  %%at = and i64 %%a, 7
  %%bt = and i64 %%b, 7
  %%a_list = icmp eq i64 %%at, 6
  %%b_list = icmp eq i64 %%bt, 6
  %%a_tuple = icmp eq i64 %%at, 7
  %%b_tuple = icmp eq i64 %%bt, 7
  %%op_add = icmp eq i64 %%op, 0
  %%list_pair = and i1 %%a_list, %%b_list
  %%tuple_pair = and i1 %%a_tuple, %%b_tuple
  %%same_seq = or i1 %%list_pair, %%tuple_pair
  %%add_seq = and i1 %%op_add, %%same_seq
  br i1 %%add_seq, label %%concat, label %%check_set_ops
check_set_ops:
  %%a_obj = icmp eq i64 %%at, 0
  %%b_obj = icmp eq i64 %%bt, 0
  %%both_obj = and i1 %%a_obj, %%b_obj
  br i1 %%both_obj, label %%check_set_kinds, label %%check_repeat
check_set_kinds:
  %%ra = call i64 @scute_resolve_boxed(i64 %%a)
  %%rb = call i64 @scute_resolve_boxed(i64 %%b)
  %%aaddr = and i64 %%ra, -8
  %%aptr = inttoptr i64 %%aaddr to ptr
  %%baddr = and i64 %%rb, -8
  %%bptr = inttoptr i64 %%baddr to ptr
  %%akind = load i64, ptr %%aptr
  %%bkind = load i64, ptr %%bptr
  %%a_set = icmp eq i64 %%akind, %d
  %%b_set = icmp eq i64 %%bkind, %d
  %%both_set = and i1 %%a_set, %%b_set
  br i1 %%both_set, label %%check_set_op, label %%check_dict_op
check_dict_op:
  %%a_dict = icmp eq i64 %%akind, %d
  %%b_dict = icmp eq i64 %%bkind, %d
  %%both_dict = and i1 %%a_dict, %%b_dict
  br i1 %%both_dict, label %%check_dict_union, label %%check_repeat
check_dict_union:
  %%dict_union = icmp eq i64 %%op, 9
  br i1 %%dict_union, label %%dict_union_bad, label %%delegate
dict_union_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
check_set_op:
  %%op_union = icmp eq i64 %%op, 9
  %%op_inter = icmp eq i64 %%op, 11
  %%op_diff = icmp eq i64 %%op, 1
  %%op_sym = icmp eq i64 %%op, 10
  %%known0 = or i1 %%op_union, %%op_inter
  %%known1 = or i1 %%op_diff, %%op_sym
  %%known = or i1 %%known0, %%known1
  br i1 %%known, label %%set_ops, label %%delegate
set_ops:
  %%setresult = call i64 @scute_set_binary(i64 %%op, i64 %%a, i64 %%b)
  ret i64 %%setresult
check_repeat:
  %%op_mul = icmp eq i64 %%op, 2
  %%a_int0 = icmp eq i64 %%at, 1
  %%a_bool = icmp eq i64 %%at, 2
  %%a_int = or i1 %%a_int0, %%a_bool
  %%b_int0 = icmp eq i64 %%bt, 1
  %%b_bool = icmp eq i64 %%bt, 2
  %%b_int = or i1 %%b_int0, %%b_bool
  %%a_seq = or i1 %%a_list, %%a_tuple
  %%b_seq = or i1 %%b_list, %%b_tuple
  %%repeat_left = and i1 %%a_seq, %%b_int
  %%repeat_right = and i1 %%a_int, %%b_seq
  %%repeat_any = or i1 %%repeat_left, %%repeat_right
  %%do_repeat = and i1 %%op_mul, %%repeat_any
  br i1 %%do_repeat, label %%repeat_dispatch, label %%delegate
concat:
  %%base = select i1 %%list_pair, i64 2, i64 1
  %%tag = select i1 %%list_pair, i64 6, i64 7
  %%joined = call i64 @scute_seq_concat(i64 %%a, i64 %%b, i64 %%base, i64 %%tag)
  ret i64 %%joined
repeat_dispatch:
  br i1 %%repeat_left, label %%repeat_a, label %%repeat_b
repeat_a:
  %%tag_a = select i1 %%a_list, i64 6, i64 7
  %%base_a = select i1 %%a_list, i64 2, i64 1
  %%repeated_a = call i64 @scute_seq_repeat(i64 %%a, i64 %%b, i64 %%base_a, i64 %%tag_a)
  ret i64 %%repeated_a
repeat_b:
  %%tag_b = select i1 %%b_list, i64 6, i64 7
  %%base_b = select i1 %%b_list, i64 2, i64 1
  %%repeated_b = call i64 @scute_seq_repeat(i64 %%b, i64 %%a, i64 %%base_b, i64 %%tag_b)
  ret i64 %%repeated_b
delegate:
  %%result = call i64 @scute_rt_binary(i64 %%op, i64 %%a, i64 %%b)
  ret i64 %%result
}

`, m.repeatCount, m.repeatTooLarge, containerKindSet, containerKindSet,
		containerKindDict, containerKindDict, m.dictUnion)
}
