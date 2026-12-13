package native

import "fmt"

// Equality, membership, comparison and binary-operator helpers for containers.
// They recurse through nested containers and only fall back to the assembly
// runtimes for scalar values, where the existing int/bool/float/str rules
// already apply.

func (e *emitter) emitEqualitySupport() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_seq_equal(i64 %%a, i64 %%b, i64 %%base) {
entry:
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
