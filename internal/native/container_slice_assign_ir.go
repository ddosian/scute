package native

import "fmt"

// List slice assignment emitted as target-independent LLVM IR.
//
// The right-hand side is materialised into a list first, matching CPython's
// requirement that the sequence is read before the target is mutated. A
// contiguous slice (step 1) allocates a replacement list and leaves a
// superseded header at the old address so every alias observes the live list.
// An extended slice (step other than 1) writes the replacement items in place
// and requires the same length as the slice.

func (e *emitter) emitSliceAssignmentSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_materialize_list(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_list = icmp eq i64 %%tag, 6
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%is_direct0 = or i1 %%is_list, %%is_tuple
  %%is_direct = or i1 %%is_direct0, %%is_str
  br i1 %%is_direct, label %%build, label %%check_obj
check_obj:
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%object, label %%bad_source
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%oaddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%oaddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_iter = icmp eq i64 %%kind, 8
  %%is_range = icmp eq i64 %%kind, 9
  %%is_dict = icmp eq i64 %%kind, %d
  %%is_set = icmp eq i64 %%kind, %d
  %%is_bytes = icmp eq i64 %%kind, %d
  %%is_bytearray = icmp eq i64 %%kind, %d
  %%ok0 = or i1 %%is_iter, %%is_range
  %%ok1 = or i1 %%is_dict, %%is_set
  %%ok2 = or i1 %%is_bytes, %%is_bytearray
  %%ok01 = or i1 %%ok0, %%ok1
  %%ok = or i1 %%ok01, %%ok2
  br i1 %%ok, label %%build, label %%bad_source
bad_source:
  call void @scute_rt_error(ptr %s)
  unreachable
build:
  %%iter = call i64 @scute_get_iter(i64 %%value)
  %%acc = call i64 @scute_list_new(i64 0)
  %%cell = alloca i64
  store i64 %%acc, ptr %%cell
  br label %%loop
loop:
  %%packed = call { i64, i64 } @scute_iter_next(i64 %%iter)
  %%item = extractvalue { i64, i64 } %%packed, 0
  %%done = extractvalue { i64, i64 } %%packed, 1
  %%finished = icmp ne i64 %%done, 0
  br i1 %%finished, label %%finish, label %%body
body:
  call void @scute_list_append(ptr %%cell, i64 %%item)
  br label %%loop
finish:
  %%out = load i64, ptr %%cell
  ret i64 %%out
}

define internal i64 @scute_range_slice(i64 %%range, i64 %%slice) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%range)
  %%raddr = and i64 %%resolved, -8
  %%rptr = inttoptr i64 %%raddr to ptr
  %%startp = getelementptr i64, ptr %%rptr, i64 1
  %%startt = load i64, ptr %%startp
  %%origstart = ashr i64 %%startt, 3
  %%stepp = getelementptr i64, ptr %%rptr, i64 3
  %%stept = load i64, ptr %%stepp
  %%origstep = ashr i64 %%stept, 3
  %%len = call i64 @scute_range_length(i64 %%resolved)
  %%bounds = alloca i64, i32 3
  %%count = call i64 @scute_slice_bounds(i64 %%slice, i64 %%len, ptr %%bounds)
  %%bp0 = getelementptr i64, ptr %%bounds, i64 0
  %%sstart = load i64, ptr %%bp0
  %%bp1 = getelementptr i64, ptr %%bounds, i64 1
  %%sstop = load i64, ptr %%bp1
  %%bp2 = getelementptr i64, ptr %%bounds, i64 2
  %%k = load i64, ptr %%bp2
  %%delta1 = mul i64 %%sstart, %%origstep
  %%newstart = add i64 %%origstart, %%delta1
  %%delta2 = mul i64 %%sstop, %%origstep
  %%newstop = add i64 %%origstart, %%delta2
  %%newstep = mul i64 %%origstep, %%k
  %%result = call i64 @scute_range_new(i64 %%newstart, i64 %%newstop, i64 %%newstep)
  ret i64 %%result
}

define internal void @scute_list_slice_set(i64 %%list, i64 %%slice, i64 %%value) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%list)
  %%laddr = and i64 %%live, -8
  %%lptr = inttoptr i64 %%laddr to ptr
  %%len = load i64, ptr %%lptr
  %%bounds = alloca i64, i32 3
  %%delcount = call i64 @scute_slice_bounds(i64 %%slice, i64 %%len, ptr %%bounds)
  %%startp = getelementptr i64, ptr %%bounds, i64 0
  %%start = load i64, ptr %%startp
  %%stepp = getelementptr i64, ptr %%bounds, i64 2
  %%step = load i64, ptr %%stepp
  %%items0 = call i64 @scute_materialize_list(i64 %%value)
  %%items = call i64 @scute_list_resolve(i64 %%items0)
  %%iaddr = and i64 %%items, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%vlen = load i64, ptr %%iptr
  %%step_one = icmp eq i64 %%step, 1
  br i1 %%step_one, label %%simple, label %%extended
simple:
  %%remaining = sub i64 %%len, %%delcount
  %%newlen = add i64 %%remaining, %%vlen
  %%words = add i64 %%newlen, 2
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %%newlen, ptr %%newptr
  %%newcapp = getelementptr i64, ptr %%newptr, i64 1
  store i64 %%newlen, ptr %%newcapp
  call void @scute_seq_copy(ptr %%newptr, i64 2, ptr %%lptr, i64 2, i64 %%start)
  %%vdst = add i64 %%start, 2
  call void @scute_seq_copy(ptr %%newptr, i64 %%vdst, ptr %%iptr, i64 2, i64 %%vlen)
  %%stop = add i64 %%start, %%delcount
  %%tail = sub i64 %%len, %%stop
  %%taildst = add i64 %%vdst, %%vlen
  %%tailsrc = add i64 %%stop, 2
  call void @scute_seq_copy(ptr %%newptr, i64 %%taildst, ptr %%lptr, i64 %%tailsrc, i64 %%tail)
  %%newaddr = ptrtoint ptr %%newptr to i64
  %%newtag = or i64 %%newaddr, 6
  store i64 -1, ptr %%lptr
  %%linkp = getelementptr i64, ptr %%lptr, i64 1
  store i64 %%newtag, ptr %%linkp
  %%rootaddr = and i64 %%list, -8
  %%rootptr = inttoptr i64 %%rootaddr to ptr
  %%same_root = icmp eq ptr %%rootptr, %%lptr
  br i1 %%same_root, label %%simple_done, label %%patch_root
patch_root:
  %%rootlink = getelementptr i64, ptr %%rootptr, i64 1
  store i64 %%newtag, ptr %%rootlink
  br label %%simple_done
simple_done:
  ret void
extended:
  %%mismatch = icmp ne i64 %%vlen, %%delcount
  br i1 %%mismatch, label %%length_error, label %%ext_loop
length_error:
  call void @scute_rt_error(ptr %s)
  unreachable
ext_loop:
  %%i = phi i64 [ 0, %%extended ], [ %%inext, %%ext_next ]
  %%done = icmp sge i64 %%i, %%delcount
  br i1 %%done, label %%ext_done, label %%ext_body
ext_body:
  %%delta = mul i64 %%i, %%step
  %%index = add i64 %%start, %%delta
  %%soff = add i64 %%i, 2
  %%sp = getelementptr i64, ptr %%iptr, i64 %%soff
  %%item = load i64, ptr %%sp
  %%doff = add i64 %%index, 2
  %%dp = getelementptr i64, ptr %%lptr, i64 %%doff
  store i64 %%item, ptr %%dp
  br label %%ext_next
ext_next:
  %%inext = add i64 %%i, 1
  br label %%ext_loop
ext_done:
  ret void
}

`, containerKindDict, containerKindSet, containerKindBytes, containerKindByteArray,
		m.sliceSource, m.sliceLength)
}
