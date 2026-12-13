package native

import "fmt"

// Slice objects and sequence slicing, emitted as target-independent LLVM IR.
//
// A slice is a boxed object (tag 0, kind 10) laid out as
// [kind = 10][lower][upper][step]; omitted bounds are stored as None (tag 3).
// BUILD_SLICE boxes it, LOAD_ITEM interprets it for lists, tuples and strings,
// and STORE_ITEM rejects it explicitly because slice assignment is not
// implemented.
//
// Bounds are normalised with the same rules as CPython's
// PySlice_AdjustIndices: defaults depend on the step sign, negative bounds are
// translated by the sequence length, and out-of-range bounds are clamped.
// Strings are sliced by Unicode code point, matching iteration and len.

func (e *emitter) emitSliceSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_slice_new(i64 %%lower, i64 %%upper, i64 %%step) {
entry:
  %%ptr = call ptr @scute_alloc_words(i64 4)
  store i64 10, ptr %%ptr
  %%lowerp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%lower, ptr %%lowerp
  %%upperp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%upper, ptr %%upperp
  %%stepp = getelementptr i64, ptr %%ptr, i64 3
  store i64 %%step, ptr %%stepp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal i64 @scute_slice_value(i64 %%slot) {
entry:
  %%tag = and i64 %%slot, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%ok = or i1 %%is_int, %%is_bool
  br i1 %%ok, label %%raw, label %%bad
raw:
  %%value = ashr i64 %%slot, 3
  ret i64 %%value
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_slice_bound(i64 %%value, i64 %%length, i64 %%step) {
entry:
  %%negative = icmp slt i64 %%value, 0
  br i1 %%negative, label %%neg, label %%nonneg
neg:
  %%shifted = add i64 %%value, %%length
  %%below = icmp slt i64 %%shifted, 0
  br i1 %%below, label %%floor, label %%keep_shifted
floor:
  %%positive = icmp sgt i64 %%step, 0
  %%clamped = select i1 %%positive, i64 0, i64 -1
  ret i64 %%clamped
keep_shifted:
  ret i64 %%shifted
nonneg:
  %%above = icmp sge i64 %%value, %%length
  br i1 %%above, label %%cap, label %%keep
cap:
  %%positive2 = icmp sgt i64 %%step, 0
  %%last = sub i64 %%length, 1
  %%limit = select i1 %%positive2, i64 %%length, i64 %%last
  ret i64 %%limit
keep:
  ret i64 %%value
}

define internal i64 @scute_slice_bounds(i64 %%slice, i64 %%length, ptr %%out) {
entry:
  %%saddr = and i64 %%slice, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%lowerp = getelementptr i64, ptr %%sptr, i64 1
  %%lower = load i64, ptr %%lowerp
  %%upperp = getelementptr i64, ptr %%sptr, i64 2
  %%upper = load i64, ptr %%upperp
  %%stepp = getelementptr i64, ptr %%sptr, i64 3
  %%stept = load i64, ptr %%stepp
  %%step_none = icmp eq i64 %%stept, 3
  br i1 %%step_none, label %%step_default, label %%step_convert
step_default:
  br label %%step_done
step_convert:
  %%step_raw = call i64 @scute_slice_value(i64 %%stept)
  br label %%step_done
step_done:
  %%step = phi i64 [ 1, %%step_default ], [ %%step_raw, %%step_convert ]
  %%zero = icmp eq i64 %%step, 0
  br i1 %%zero, label %%bad_step, label %%ok
bad_step:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%positive = icmp sgt i64 %%step, 0
  %%last = sub i64 %%length, 1
  %%lower_none = icmp eq i64 %%lower, 3
  br i1 %%lower_none, label %%start_default, label %%start_convert
start_default:
  %%default_start = select i1 %%positive, i64 0, i64 %%last
  br label %%start_done
start_convert:
  %%start0 = call i64 @scute_slice_value(i64 %%lower)
  %%start_adj = call i64 @scute_slice_bound(i64 %%start0, i64 %%length, i64 %%step)
  br label %%start_done
start_done:
  %%start = phi i64 [ %%default_start, %%start_default ], [ %%start_adj, %%start_convert ]
  %%upper_none = icmp eq i64 %%upper, 3
  br i1 %%upper_none, label %%stop_default, label %%stop_convert
stop_default:
  %%default_stop = select i1 %%positive, i64 %%length, i64 -1
  br label %%stop_done
stop_convert:
  %%stop0 = call i64 @scute_slice_value(i64 %%upper)
  %%stop_adj = call i64 @scute_slice_bound(i64 %%stop0, i64 %%length, i64 %%step)
  br label %%stop_done
stop_done:
  %%stop = phi i64 [ %%default_stop, %%stop_default ], [ %%stop_adj, %%stop_convert ]
  store i64 %%start, ptr %%out
  %%stopp = getelementptr i64, ptr %%out, i64 1
  store i64 %%stop, ptr %%stopp
  %%stepoutp = getelementptr i64, ptr %%out, i64 2
  store i64 %%step, ptr %%stepoutp
  br i1 %%positive, label %%pos, label %%neg
pos:
  %%p_empty = icmp sge i64 %%start, %%stop
  br i1 %%p_empty, label %%pos_zero, label %%p_count
pos_zero:
  br label %%done
p_count:
  %%p_span = sub i64 %%stop, %%start
  %%p_top = add i64 %%p_span, %%step
  %%p_top1 = sub i64 %%p_top, 1
  %%p_result = sdiv i64 %%p_top1, %%step
  br label %%done
neg:
  %%n_abs = sub i64 0, %%step
  %%n_empty = icmp sle i64 %%start, %%stop
  br i1 %%n_empty, label %%neg_zero, label %%n_count
neg_zero:
  br label %%done
n_count:
  %%n_span = sub i64 %%start, %%stop
  %%n_top = add i64 %%n_span, %%n_abs
  %%n_top1 = sub i64 %%n_top, 1
  %%n_result = sdiv i64 %%n_top1, %%n_abs
  br label %%done
done:
  %%count = phi i64 [ 0, %%pos_zero ], [ %%p_result, %%p_count ], [ 0, %%neg_zero ], [ %%n_result, %%n_count ]
  ret i64 %%count
}

define internal i64 @scute_slice_seq(i64 %%value, i64 %%slice, i64 %%base, i64 %%tag) {
entry:
  %%bounds = alloca i64, i32 3
  %%live = call i64 @scute_list_resolve(i64 %%value)
  %%ptraddr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%count = call i64 @scute_slice_bounds(i64 %%slice, i64 %%len, ptr %%bounds)
  %%startp = getelementptr i64, ptr %%bounds, i64 0
  %%start = load i64, ptr %%startp
  %%stepp = getelementptr i64, ptr %%bounds, i64 2
  %%step = load i64, ptr %%stepp
  %%words = add i64 %%count, %%base
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %%count, ptr %%newptr
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%list_cap, label %%loop
list_cap:
  %%capp = getelementptr i64, ptr %%newptr, i64 1
  store i64 %%count, ptr %%capp
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ 0, %%list_cap ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%count
  br i1 %%done, label %%finish, label %%body
body:
  %%delta = mul i64 %%i, %%step
  %%index = add i64 %%start, %%delta
  %%srcoff = add i64 %%index, %%base
  %%sp = getelementptr i64, ptr %%ptr, i64 %%srcoff
  %%elem = load i64, ptr %%sp
  %%dstoff = add i64 %%i, %%base
  %%dp = getelementptr i64, ptr %%newptr, i64 %%dstoff
  store i64 %%elem, ptr %%dp
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
finish:
  %%addr = ptrtoint ptr %%newptr to i64
  %%tagged = or i64 %%addr, %%tag
  ret i64 %%tagged
}

define internal i64 @scute_str_char(i64 %%text, i64 %%index) {
entry:
  %%ptraddr = and i64 %%text, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  br label %%scan
scan:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%advance ]
  %%byte = phi i64 [ 0, %%entry ], [ %%bytenext, %%advance ]
  %%reached = icmp sge i64 %%i, %%index
  br i1 %%reached, label %%make, label %%body
body:
  %%skip = getelementptr i8, ptr %%ptr, i64 %%byte
  %%skipch = load i8, ptr %%skip
  %%skipwidth = call i64 @scute_utf8_width(i8 %%skipch)
  %%bytenext = add i64 %%byte, %%skipwidth
  br label %%advance
advance:
  %%inext = add i64 %%i, 1
  br label %%scan
make:
  %%cp = getelementptr i8, ptr %%ptr, i64 %%byte
  %%ch = load i8, ptr %%cp
  %%width = call i64 @scute_utf8_width(i8 %%ch)
  %%bytes = add i64 %%width, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  call void @scute_copy_bytes(ptr %%buf, ptr %%cp, i64 %%width)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%width
  store i8 0, ptr %%nulp
  %%addr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%addr, 4
  ret i64 %%tagged
}

define internal i64 @scute_str_byte_offset(ptr %%text, i64 %%count) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%advance ]
  %%j = phi i64 [ 0, %%entry ], [ %%jnext, %%advance ]
  %%done = icmp sge i64 %%j, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%p = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%p
  %%end = icmp eq i8 %%ch, 0
  br i1 %%end, label %%exit, label %%advance
advance:
  %%width = call i64 @scute_utf8_width(i8 %%ch)
  %%inext = add i64 %%i, %%width
  %%jnext = add i64 %%j, 1
  br label %%loop
exit:
  ret i64 %%i
}

define internal i64 @scute_str_slice(i64 %%value, i64 %%slice) {
entry:
  %%bounds = alloca i64, i32 3
  %%ptraddr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = call i64 @scute_utf8_len(ptr %%ptr)
  %%count = call i64 @scute_slice_bounds(i64 %%slice, i64 %%len, ptr %%bounds)
  %%startp = getelementptr i64, ptr %%bounds, i64 0
  %%start = load i64, ptr %%startp
  %%stopp = getelementptr i64, ptr %%bounds, i64 1
  %%stop = load i64, ptr %%stopp
  %%stepp = getelementptr i64, ptr %%bounds, i64 2
  %%step = load i64, ptr %%stepp
  %%empty = icmp eq i64 %%count, 0
  br i1 %%empty, label %%make_empty, label %%check_step
make_empty:
  %%ebuf = call ptr @scute_alloc(i64 1)
  store i8 0, ptr %%ebuf
  br label %%tag_empty
check_step:
  %%one = icmp eq i64 %%step, 1
  br i1 %%one, label %%contiguous, label %%generic
contiguous:
  %%startbyte = call i64 @scute_str_byte_offset(ptr %%ptr, i64 %%start)
  %%stopbyte = call i64 @scute_str_byte_offset(ptr %%ptr, i64 %%stop)
  %%nbytes = sub i64 %%stopbyte, %%startbyte
  %%bytes = add i64 %%nbytes, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  %%src = getelementptr i8, ptr %%ptr, i64 %%startbyte
  call void @scute_copy_bytes(ptr %%buf, ptr %%src, i64 %%nbytes)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%nbytes
  store i8 0, ptr %%nulp
  br label %%tag_buf
tag_buf:
  %%baddr = ptrtoint ptr %%buf to i64
  %%btagged = or i64 %%baddr, 4
  ret i64 %%btagged
tag_empty:
  %%eaddr = ptrtoint ptr %%ebuf to i64
  %%etagged = or i64 %%eaddr, 4
  ret i64 %%etagged
generic:
  %%pairs = mul i64 %%count, 2
  %%offsets = call ptr @scute_alloc_words(i64 %%pairs)
  %%start_plus_one = add i64 %%start, 1
  %%positive = icmp sgt i64 %%step, 0
  %%limit = select i1 %%positive, i64 %%stop, i64 %%start_plus_one
  br label %%walk
walk:
  %%j = phi i64 [ 0, %%generic ], [ %%jnext, %%walk_next ]
  %%byte = phi i64 [ 0, %%generic ], [ %%bytenext, %%walk_next ]
  %%at_limit = icmp sge i64 %%j, %%limit
  br i1 %%at_limit, label %%walk_done, label %%walk_load
walk_load:
  %%cp = getelementptr i8, ptr %%ptr, i64 %%byte
  %%ch = load i8, ptr %%cp
  %%end = icmp eq i8 %%ch, 0
  br i1 %%end, label %%walk_done, label %%walk_body
walk_body:
  %%width = call i64 @scute_utf8_width(i8 %%ch)
  %%diff = sub i64 %%j, %%start
  %%rem = srem i64 %%diff, %%step
  %%div = sdiv i64 %%diff, %%step
  %%rem_zero = icmp eq i64 %%rem, 0
  %%div_low = icmp sge i64 %%div, 0
  %%div_high = icmp slt i64 %%div, %%count
  %%match0 = and i1 %%rem_zero, %%div_low
  %%match = and i1 %%match0, %%div_high
  br i1 %%match, label %%store_pair, label %%walk_next
store_pair:
  %%pair = mul i64 %%div, 2
  %%op = getelementptr i64, ptr %%offsets, i64 %%pair
  store i64 %%byte, ptr %%op
  %%op1 = getelementptr i64, ptr %%op, i64 1
  store i64 %%width, ptr %%op1
  br label %%walk_next
walk_next:
  %%bytenext = add i64 %%byte, %%width
  %%jnext = add i64 %%j, 1
  br label %%walk
walk_done:
  br label %%total_loop
total_loop:
  %%ti = phi i64 [ 0, %%walk_done ], [ %%tinext, %%total_next ]
  %%total = phi i64 [ 0, %%walk_done ], [ %%tnew, %%total_next ]
  %%tdone = icmp sge i64 %%ti, %%count
  br i1 %%tdone, label %%alloc_out, label %%total_body
total_body:
  %%tpair = mul i64 %%ti, 2
  %%twp = getelementptr i64, ptr %%offsets, i64 %%tpair
  %%twp1 = getelementptr i64, ptr %%twp, i64 1
  %%tw = load i64, ptr %%twp1
  %%tnew = add i64 %%total, %%tw
  br label %%total_next
total_next:
  %%tinext = add i64 %%ti, 1
  br label %%total_loop
alloc_out:
  %%total_bytes = add i64 %%total, 1
  %%outbuf = call ptr @scute_alloc(i64 %%total_bytes)
  br label %%copy_loop
copy_loop:
  %%k = phi i64 [ 0, %%alloc_out ], [ %%knext, %%copy_next ]
  %%pos = phi i64 [ 0, %%alloc_out ], [ %%pnext, %%copy_next ]
  %%kdone = icmp sge i64 %%k, %%count
  br i1 %%kdone, label %%copy_done, label %%copy_body
copy_body:
  %%use2 = mul i64 %%k, 2
  %%up = getelementptr i64, ptr %%offsets, i64 %%use2
  %%off = load i64, ptr %%up
  %%up1 = getelementptr i64, ptr %%up, i64 1
  %%w = load i64, ptr %%up1
  %%src2 = getelementptr i8, ptr %%ptr, i64 %%off
  %%dst = getelementptr i8, ptr %%outbuf, i64 %%pos
  call void @scute_copy_bytes(ptr %%dst, ptr %%src2, i64 %%w)
  %%pnext = add i64 %%pos, %%w
  br label %%copy_next
copy_next:
  %%knext = add i64 %%k, 1
  br label %%copy_loop
copy_done:
  %%finalnul = getelementptr i8, ptr %%outbuf, i64 %%total
  store i8 0, ptr %%finalnul
  %%oaddr = ptrtoint ptr %%outbuf to i64
  %%otagged = or i64 %%oaddr, 4
  ret i64 %%otagged
}

define internal i64 @scute_str_index(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%ok = or i1 %%is_int, %%is_bool
  br i1 %%ok, label %%convert, label %%bad
convert:
  %%raw = ashr i64 %%value, 3
  ret i64 %%raw
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, m.sliceIndexType, m.sliceStepZero, m.strIndexType)
}
