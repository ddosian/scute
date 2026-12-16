package native

import "fmt"

// Binary-operator dispatch for containers and strings.
//
// Sequence concatenation and repetition were container-only; strings now take
// part in the same dispatch. A string is tag 4 and its payload is a
// NUL-terminated UTF-8 buffer, so concatenation and repetition copy bytes and
// allocate the result from the general container allocator. Every failure mode
// is explicit:
// a non-integer repeat count raises TypeError, and a repeat that cannot be
// represented raises OverflowError or MemoryError before anything is written.
//
// Everything that is not a container or string operation falls through to the
// assembly runtime's scalar binary operator, which keeps the existing
// typing/overflow rules for ints, bools and floats.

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
  %%livea = call i64 @scute_list_resolve(i64 %%a)
  %%liveb = call i64 @scute_list_resolve(i64 %%b)
  %%apaddr = and i64 %%livea, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%liveb, -8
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
  %%live = call i64 @scute_list_resolve(i64 %%value)
  %%ptraddr = and i64 %%live, -8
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
  call void @scute_raise(ptr %s)
  ret i64 3
too_large:
  call void @scute_raise(ptr %s)
  ret i64 3
}

define internal i64 @scute_binary_value(i64 %%op, i64 %%a, i64 %%b) {
entry:
  %%at = and i64 %%a, 7
  %%bt = and i64 %%b, 7
  %%a_bigraw = call i64 @scute_is_bigint(i64 %%a)
  %%b_bigraw = call i64 @scute_is_bigint(i64 %%b)
  %%a_big = icmp ne i64 %%a_bigraw, 0
  %%b_big = icmp ne i64 %%b_bigraw, 0
  %%a_int0 = icmp eq i64 %%at, 1
  %%a_bool = icmp eq i64 %%at, 2
  %%a_small = or i1 %%a_int0, %%a_bool
  %%b_int0 = icmp eq i64 %%bt, 1
  %%b_bool = icmp eq i64 %%bt, 2
  %%b_small = or i1 %%b_int0, %%b_bool
  %%a_num = or i1 %%a_small, %%a_big
  %%b_num = or i1 %%b_small, %%b_big
  %%both_num = and i1 %%a_num, %%b_num
  %%a_float = icmp eq i64 %%at, 5
  %%b_float = icmp eq i64 %%bt, 5
  %%any_big = or i1 %%a_big, %%b_big
  %%any_float = or i1 %%a_float, %%b_float
  %%big_float = and i1 %%any_big, %%any_float
  br i1 %%big_float, label %%big_float_mix, label %%check_int_div
check_int_div:
  %%op_truediv0 = icmp eq i64 %%op, 4
  %%int_truediv = and i1 %%op_truediv0, %%both_num
  br i1 %%int_truediv, label %%exact_int_div, label %%dispatch
dispatch:
  %%op_add = icmp eq i64 %%op, 0
  %%op_sub = icmp eq i64 %%op, 1
  %%op_mul = icmp eq i64 %%op, 2
  %%op_matmul = icmp eq i64 %%op, 3
  %%op_truediv = icmp eq i64 %%op, 4
  %%not_matmul = xor i1 %%op_matmul, true
  %%not_truediv = xor i1 %%op_truediv, true
  %%int_op = and i1 %%not_matmul, %%not_truediv
  %%numeric = and i1 %%both_num, %%int_op
  br i1 %%numeric, label %%numeric_op, label %%check_str
big_float_mix:
  %%mixfa = call i64 @scute_float_from_value(i64 %%a)
  %%mixfb = call i64 @scute_float_from_value(i64 %%b)
  %%mixresult = call i64 @scute_float_binary(i64 %%op, i64 %%mixfa, i64 %%mixfb)
  ret i64 %%mixresult
exact_int_div:
  %%divresult = call i64 @scute_int_true_divide(i64 %%a, i64 %%b)
  ret i64 %%divresult
numeric_op:
  %%numresult = call i64 @scute_numeric_binary(i64 %%op, i64 %%a, i64 %%b)
  ret i64 %%numresult
check_str:
  %%a_str = icmp eq i64 %%at, 4
  %%b_str = icmp eq i64 %%bt, 4
  %%both_str = and i1 %%a_str, %%b_str
  %%str_add = and i1 %%op_add, %%both_str
  br i1 %%str_add, label %%str_concat, label %%check_percent
check_percent:
  %%op_mod0 = icmp eq i64 %%op, 5
  %%str_mod = and i1 %%a_str, %%op_mod0
  br i1 %%str_mod, label %%percent_format, label %%check_bytes
percent_format:
  ; A percent sign on a str is Python's percent-formatting operator, not
  ; modulo. The formatting implementation is a feature gap, so say so instead
  ; of raising the generic arithmetic TypeError.
  call void @scute_raise(ptr %s)
  ret i64 3
check_bytes:
  %%ak = call i64 @scute_bytes_kind(i64 %%a)
  %%bk = call i64 @scute_bytes_kind(i64 %%b)
  %%ak_nonzero = icmp ne i64 %%ak, 0
  %%bk_nonzero = icmp ne i64 %%bk, 0
  %%any_bytes = or i1 %%ak_nonzero, %%bk_nonzero
  br i1 %%any_bytes, label %%bytes_op, label %%check_seq
bytes_op:
  br i1 %%op_add, label %%bytes_add, label %%bytes_check_mul
bytes_add:
  %%both_bytes = and i1 %%ak_nonzero, %%bk_nonzero
  br i1 %%both_bytes, label %%bytes_add_ok, label %%delegate
bytes_add_ok:
  %%bjoined = call i64 @scute_bytes_concat(i64 %%a, i64 %%b, i64 %%ak)
  ret i64 %%bjoined
bytes_check_mul:
  br i1 %%op_mul, label %%bytes_mul, label %%delegate
bytes_mul:
  %%bytes_right_int = and i1 %%ak_nonzero, %%b_small
  br i1 %%bytes_right_int, label %%bytes_mul_left, label %%bytes_mul_right_check
bytes_mul_left:
  %%brep_a = call i64 @scute_bytes_repeat(i64 %%a, i64 %%b)
  ret i64 %%brep_a
bytes_mul_right_check:
  %%bytes_left_int = and i1 %%bk_nonzero, %%a_small
  br i1 %%bytes_left_int, label %%bytes_mul_right, label %%delegate
bytes_mul_right:
  %%brep_b = call i64 @scute_bytes_repeat(i64 %%b, i64 %%a)
  ret i64 %%brep_b
check_seq:
  %%a_list = icmp eq i64 %%at, 6
  %%b_list = icmp eq i64 %%bt, 6
  %%a_tuple = icmp eq i64 %%at, 7
  %%b_tuple = icmp eq i64 %%bt, 7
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
  br i1 %%dict_union, label %%dict_union_ok, label %%delegate
dict_union_ok:
  %%united = call i64 @scute_dict_union(i64 %%a, i64 %%b)
  ret i64 %%united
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
  %%a_int1 = icmp eq i64 %%at, 1
  %%a_bool1 = icmp eq i64 %%at, 2
  %%a_int = or i1 %%a_int1, %%a_bool1
  %%b_int1 = icmp eq i64 %%bt, 1
  %%b_bool1 = icmp eq i64 %%bt, 2
  %%b_int = or i1 %%b_int1, %%b_bool1
  %%a_seq0 = or i1 %%a_list, %%a_tuple
  %%b_seq0 = or i1 %%b_list, %%b_tuple
  %%a_seq = or i1 %%a_seq0, %%a_str
  %%b_seq = or i1 %%b_seq0, %%b_str
  %%repeat_left = and i1 %%a_seq, %%b_int
  %%repeat_right = and i1 %%a_int, %%b_seq
  %%repeat_any = or i1 %%repeat_left, %%repeat_right
  %%do_repeat = and i1 %%op_mul, %%repeat_any
  br i1 %%do_repeat, label %%repeat_dispatch, label %%delegate
str_concat:
  %%strjoined = call i64 @scute_str_concat(i64 %%a, i64 %%b)
  ret i64 %%strjoined
concat:
  %%base = select i1 %%list_pair, i64 2, i64 1
  %%tag = select i1 %%list_pair, i64 6, i64 7
  %%joined = call i64 @scute_seq_concat(i64 %%a, i64 %%b, i64 %%base, i64 %%tag)
  ret i64 %%joined
repeat_dispatch:
  br i1 %%repeat_left, label %%repeat_a, label %%repeat_b
repeat_a:
  br i1 %%a_str, label %%repeat_str_a, label %%repeat_seq_a
repeat_seq_a:
  %%tag_a = select i1 %%a_list, i64 6, i64 7
  %%base_a = select i1 %%a_list, i64 2, i64 1
  %%repeated_a = call i64 @scute_seq_repeat(i64 %%a, i64 %%b, i64 %%base_a, i64 %%tag_a)
  ret i64 %%repeated_a
repeat_str_a:
  %%str_repeated_a = call i64 @scute_str_repeat(i64 %%a, i64 %%b)
  ret i64 %%str_repeated_a
repeat_b:
  br i1 %%b_str, label %%repeat_str_b, label %%repeat_seq_b
repeat_seq_b:
  %%tag_b = select i1 %%b_list, i64 6, i64 7
  %%base_b = select i1 %%b_list, i64 2, i64 1
  %%repeated_b = call i64 @scute_seq_repeat(i64 %%b, i64 %%a, i64 %%base_b, i64 %%tag_b)
  ret i64 %%repeated_b
repeat_str_b:
  %%str_repeated_b = call i64 @scute_str_repeat(i64 %%b, i64 %%a)
  ret i64 %%str_repeated_b
delegate:
  %%delegate_float_a = icmp eq i64 %%at, 5
  %%delegate_float_b = icmp eq i64 %%bt, 5
  %%delegate_either_float = or i1 %%delegate_float_a, %%delegate_float_b
  %%delegate_float_add = icmp eq i64 %%op, 0
  %%delegate_float_sub = icmp eq i64 %%op, 1
  %%delegate_float_mul = icmp eq i64 %%op, 2
  %%delegate_float_mod = icmp eq i64 %%op, 5
  %%delegate_float_pow = icmp eq i64 %%op, 6
  %%delegate_float_floor = icmp eq i64 %%op, 12
  %%delegate_float_op0 = or i1 %%delegate_float_add, %%delegate_float_sub
  %%delegate_float_op1 = or i1 %%delegate_float_mul, %%delegate_float_mod
  %%delegate_float_op2 = or i1 %%delegate_float_pow, %%delegate_float_floor
  %%delegate_float_op3 = or i1 %%delegate_float_op0, %%delegate_float_op1
  %%delegate_float_op = or i1 %%delegate_float_op3, %%delegate_float_op2
  %%delegate_route_float = and i1 %%delegate_either_float, %%delegate_float_op
  %%delegate_truediv = icmp eq i64 %%op, 4
  %%delegate_matmul = icmp eq i64 %%op, 3
  %%delegate_feature = or i1 %%delegate_truediv, %%delegate_matmul
  %%delegate_runtime = or i1 %%delegate_route_float, %%delegate_feature
  br i1 %%delegate_runtime, label %%delegate_call, label %%delegate_type_error
delegate_type_error:
  ; No built-in rule applies and the assembly runtime cannot promote the
  ; operands either, so the operand types are unsupported. The message is the
  ; assembly runtime's historical text, now raised through the cooperative
  ; channel.
  call void @scute_raise(ptr %s)
  ret i64 3
delegate_call:
  %%result = call i64 @scute_rt_binary(i64 %%op, i64 %%a, i64 %%b)
  ret i64 %%result
}

`, m.repeatCount, m.repeatTooLarge, m.percentFormat, containerKindSet, containerKindSet,
		containerKindDict, containerKindDict, m.binaryType)
}
