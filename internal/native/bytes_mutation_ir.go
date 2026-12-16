package native

import "fmt"

// Mutable bytearray runtime support: the stable header, capacity growth and
// item/slice mutation. The header never moves, so aliases keep observing the
// live length and data pointer.

func (e *emitter) emitBytesMutationSupport() {
	e.bytesIR(`define internal i64 @scute_bytearray_wrap(ptr %data, i64 %len, i64 %cap) {
entry:
  %hdr = call ptr @scute_alloc_words(i64 4)
  store i64 @@KIND_BA@@, ptr %hdr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %len, ptr %lenp
  %capp = getelementptr i64, ptr %hdr, i64 2
  store i64 %cap, ptr %capp
  %datap = getelementptr i64, ptr %hdr, i64 3
  store ptr %data, ptr %datap
  %addr = ptrtoint ptr %hdr to i64
  ret i64 %addr
}

define internal i64 @scute_bytearray_new(ptr %src, i64 %len) {
entry:
  %data = call ptr @scute_alloc(i64 %len)
  %has = icmp sgt i64 %len, 0
  br i1 %has, label %copy, label %done
copy:
  call void @scute_copy_bytes(ptr %data, ptr %src, i64 %len)
  br label %done
done:
  %value = call i64 @scute_bytearray_wrap(ptr %data, i64 %len, i64 %len)
  ret i64 %value
}

define internal void @scute_bytearray_ensure(i64 %value, i64 %need) {
entry:
  %addr = and i64 %value, -8
  %hdr = inttoptr i64 %addr to ptr
  %capp = getelementptr i64, ptr %hdr, i64 2
  %cap = load i64, ptr %capp
  %enough = icmp sge i64 %cap, %need
  br i1 %enough, label %done, label %grow
grow:
  %lenp = getelementptr i64, ptr %hdr, i64 1
  %len = load i64, ptr %lenp
  %doubled = mul i64 %cap, 2
  %small = icmp slt i64 %doubled, 8
  %floor = select i1 %small, i64 8, i64 %doubled
  %use_need = icmp sgt i64 %need, %floor
  %newcap = select i1 %use_need, i64 %need, i64 %floor
  %newdata = call ptr @scute_alloc(i64 %newcap)
  %has = icmp sgt i64 %len, 0
  br i1 %has, label %copy, label %update
copy:
  %olddatap = getelementptr i64, ptr %hdr, i64 3
  %olddata = load ptr, ptr %olddatap
  call void @scute_copy_bytes(ptr %newdata, ptr %olddata, i64 %len)
  br label %update
update:
  %capp2 = getelementptr i64, ptr %hdr, i64 2
  store i64 %newcap, ptr %capp2
  %datap2 = getelementptr i64, ptr %hdr, i64 3
  store ptr %newdata, ptr %datap2
  br label %done
done:
  ret void
}

define internal i64 @scute_bytearray_iadd(i64 %a, i64 %b) {
entry:
  %alen = call i64 @scute_b_len(i64 %a)
  %blen = call i64 @scute_b_len(i64 %b)
  %need = add i64 %alen, %blen
  %overflow = icmp ult i64 %need, %alen
  br i1 %overflow, label %too_large, label %go
go:
  %has = icmp sgt i64 %blen, 0
  br i1 %has, label %extend, label %noext
extend:
  call void @scute_bytearray_ensure(i64 %a, i64 %need)
  %dataa = call ptr @scute_b_data(i64 %a)
  %datab = call ptr @scute_b_data(i64 %b)
  %dst = getelementptr i8, ptr %dataa, i64 %alen
  call void @scute_copy_bytes(ptr %dst, ptr %datab, i64 %blen)
  br label %noext
noext:
  %addr = and i64 %a, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %need, ptr %lenp
  ret i64 %a
too_large:
  call void @scute_raise(ptr @@MSG_REPEAT_TOO_LARGE@@)
  ret i64 3
}

define internal void @scute_bytearray_append_raw(i64 %ba, ptr %src, i64 %n) {
entry:
  %len = call i64 @scute_b_len(i64 %ba)
  %need = add i64 %len, %n
  %overflow = icmp ult i64 %need, %len
  br i1 %overflow, label %too_large, label %go
go:
  call void @scute_bytearray_ensure(i64 %ba, i64 %need)
  %has = icmp sgt i64 %n, 0
  br i1 %has, label %copy, label %done
copy:
  %data = call ptr @scute_b_data(i64 %ba)
  %dst = getelementptr i8, ptr %data, i64 %len
  call void @scute_copy_bytes(ptr %dst, ptr %src, i64 %n)
  br label %done
done:
  %addr = and i64 %ba, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %need, ptr %lenp
  ret void
too_large:
  call void @scute_raise(ptr @@MSG_REPEAT_TOO_LARGE@@)
  ret void
}

define internal i64 @scute_byte_from_int(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %is_int = icmp eq i64 %tag, 1
  %is_bool = icmp eq i64 %tag, 2
  %ok = or i1 %is_int, %is_bool
  br i1 %ok, label %convert, label %type_bad
convert:
  %raw = ashr i64 %value, 3
  %low = icmp slt i64 %raw, 0
  %high = icmp sgt i64 %raw, 255
  %bad = or i1 %low, %high
  br i1 %bad, label %range_bad, label %done
type_bad:
  call void @scute_raise(ptr @@MSG_BYTE_TYPE@@)
  ret i64 -1
range_bad:
  call void @scute_raise(ptr @@MSG_BYTE_RANGE@@)
  ret i64 -1
done:
  ret i64 %raw
}

define internal i64 @scute_bytearray_append_byte(i64 %ba, i64 %raw) {
entry:
  %len = call i64 @scute_b_len(i64 %ba)
  %need = add i64 %len, 1
  call void @scute_bytearray_ensure(i64 %ba, i64 %need)
  %data = call ptr @scute_b_data(i64 %ba)
  %dp = getelementptr i8, ptr %data, i64 %len
  %ch = trunc i64 %raw to i8
  store i8 %ch, ptr %dp
  %addr = and i64 %ba, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %need, ptr %lenp
  ret i64 3
}

define internal void @scute_bytearray_setitem(i64 %value, i64 %index, i64 %item) {
entry:
  %itag = and i64 %index, 7
  %iobj = icmp eq i64 %itag, 0
  %inonzero = icmp ne i64 %index, 0
  %maybe = and i1 %iobj, %inonzero
  br i1 %maybe, label %maybe_slice, label %plain
maybe_slice:
  %iaddr = and i64 %index, -8
  %iptr = inttoptr i64 %iaddr to ptr
  %ikind = load i64, ptr %iptr
  %isslice = icmp eq i64 %ikind, @@KIND_SLICE@@
  br i1 %isslice, label %slice_set, label %plain
plain:
  %raw = call i64 @scute_index_int(i64 %index)
  %p0 = load i64, ptr @.scute_pending_exception
  %r0 = icmp ne i64 %p0, 0
  br i1 %r0, label %done_fail, label %plain_value
plain_value:
  %rawval = call i64 @scute_byte_from_int(i64 %item)
  %p1 = load i64, ptr @.scute_pending_exception
  %r1 = icmp ne i64 %p1, 0
  br i1 %r1, label %done_fail, label %plain_bounds
plain_bounds:
  %len = call i64 @scute_b_len(i64 %value)
  %negative = icmp slt i64 %raw, 0
  %shifted = add i64 %raw, %len
  %use = select i1 %negative, i64 %shifted, i64 %raw
  %low = icmp slt i64 %use, 0
  %high = icmp sge i64 %use, %len
  %out = or i1 %low, %high
  br i1 %out, label %index_bad, label %store
store:
  %data = call ptr @scute_b_data(i64 %value)
  %dp = getelementptr i8, ptr %data, i64 %use
  %ch = trunc i64 %rawval to i8
  store i8 %ch, ptr %dp
  ret void
index_bad:
  call void @scute_raise(ptr @@MSG_BA_INDEX@@)
  ret void
done_fail:
  ret void
slice_set:
  %vkind = call i64 @scute_b_kind(i64 %item)
  %isbuf = icmp ne i64 %vkind, 0
  br i1 %isbuf, label %slice_ok, label %slice_bad
slice_bad:
  call void @scute_raise(ptr @@MSG_SLICE_VALUE_TYPE@@)
  ret void
slice_ok:
  %vlen = call i64 @scute_b_len(i64 %item)
  %vdata = call ptr @scute_b_data(i64 %item)
  %tmp = call ptr @scute_alloc(i64 %vlen)
  %has_snap = icmp sgt i64 %vlen, 0
  br i1 %has_snap, label %snapshot, label %snapshot_done
snapshot:
  call void @scute_copy_bytes(ptr %tmp, ptr %vdata, i64 %vlen)
  br label %snapshot_done
snapshot_done:
  %len2 = call i64 @scute_b_len(i64 %value)
  %bounds = alloca i64, i32 3
  %delcount = call i64 @scute_slice_bounds(i64 %index, i64 %len2, ptr %bounds)
  %startp = getelementptr i64, ptr %bounds, i64 0
  %start = load i64, ptr %startp
  %stepp = getelementptr i64, ptr %bounds, i64 2
  %step = load i64, ptr %stepp
  %remaining = sub i64 %len2, %delcount
  %newlen = add i64 %remaining, %vlen
  %step_one = icmp eq i64 %step, 1
  br i1 %step_one, label %contig, label %extended
extended:
  %mismatch = icmp ne i64 %vlen, %delcount
  br i1 %mismatch, label %ext_len_bad, label %ext_setup
ext_len_bad:
  call void @scute_raise(ptr @@MSG_SLICE_LENGTH@@)
  ret void
ext_setup:
  %xdata = call ptr @scute_b_data(i64 %value)
  br label %ext_loop
ext_loop:
  %ei = phi i64 [ 0, %ext_setup ], [ %einext, %ext_body ]
  %edone = icmp sge i64 %ei, %vlen
  br i1 %edone, label %ext_done, label %ext_body
ext_body:
  %edelta = mul i64 %ei, %step
  %eidx = add i64 %start, %edelta
  %edst = getelementptr i8, ptr %xdata, i64 %eidx
  %esrc = getelementptr i8, ptr %tmp, i64 %ei
  %ech = load i8, ptr %esrc
  store i8 %ech, ptr %edst
  %einext = add i64 %ei, 1
  br label %ext_loop
ext_done:
  ret void
contig:
  %overflow = icmp ult i64 %newlen, %vlen
  br i1 %overflow, label %overflow_fail, label %contig_go
overflow_fail:
  call void @scute_raise(ptr @@MSG_REPEAT_TOO_LARGE@@)
  ret void
contig_go:
  call void @scute_bytearray_ensure(i64 %value, i64 %newlen)
  %data2 = call ptr @scute_b_data(i64 %value)
  %tail = sub i64 %len2, %start
  %tail2 = sub i64 %tail, %delcount
  %shift_right = icmp sge i64 %vlen, %delcount
  br i1 %shift_right, label %move_backward_setup, label %move_forward_setup
move_backward_setup:
  br label %mb_loop
mb_loop:
  %mi = phi i64 [ %tail2, %move_backward_setup ], [ %minext, %mb_body ]
  %mdone = icmp sle i64 %mi, 0
  br i1 %mdone, label %copy_value, label %mb_body
mb_body:
  %midx = sub i64 %mi, 1
  %msrc0 = add i64 %start, %delcount
  %msrc = add i64 %msrc0, %midx
  %mdst0 = add i64 %start, %vlen
  %mdst = add i64 %mdst0, %midx
  %msrcp = getelementptr i8, ptr %data2, i64 %msrc
  %mdstp = getelementptr i8, ptr %data2, i64 %mdst
  %mch = load i8, ptr %msrcp
  store i8 %mch, ptr %mdstp
  %minext = sub i64 %mi, 1
  br label %mb_loop
move_forward_setup:
  br label %mf_loop
mf_loop:
  %fi = phi i64 [ 0, %move_forward_setup ], [ %finext, %mf_body ]
  %fdone = icmp sge i64 %fi, %tail2
  br i1 %fdone, label %copy_value, label %mf_body
mf_body:
  %fsrc0 = add i64 %start, %delcount
  %fsrc = add i64 %fsrc0, %fi
  %fdst0 = add i64 %start, %vlen
  %fdst = add i64 %fdst0, %fi
  %fsrcp = getelementptr i8, ptr %data2, i64 %fsrc
  %fdstp = getelementptr i8, ptr %data2, i64 %fdst
  %fch = load i8, ptr %fsrcp
  store i8 %fch, ptr %fdstp
  %finext = add i64 %fi, 1
  br label %mf_loop
copy_value:
  %hasv = icmp sgt i64 %vlen, 0
  br i1 %hasv, label %do_copy_value, label %update_len
do_copy_value:
  %cdst = getelementptr i8, ptr %data2, i64 %start
  call void @scute_copy_bytes(ptr %cdst, ptr %tmp, i64 %vlen)
  br label %update_len
update_len:
  %hdr3 = and i64 %value, -8
  %hdrp = inttoptr i64 %hdr3 to ptr
  %lenp = getelementptr i64, ptr %hdrp, i64 1
  store i64 %newlen, ptr %lenp
  ret void
}

define internal void @scute_bytearray_delitem(i64 %value, i64 %index) {
entry:
  %itag = and i64 %index, 7
  %iobj = icmp eq i64 %itag, 0
  %inonzero = icmp ne i64 %index, 0
  %maybe = and i1 %iobj, %inonzero
  br i1 %maybe, label %maybe_slice, label %plain
maybe_slice:
  %iaddr = and i64 %index, -8
  %iptr = inttoptr i64 %iaddr to ptr
  %ikind = load i64, ptr %iptr
  %isslice = icmp eq i64 %ikind, @@KIND_SLICE@@
  br i1 %isslice, label %slice_delete, label %plain
plain:
  %raw = call i64 @scute_index_int(i64 %index)
  %p0 = load i64, ptr @.scute_pending_exception
  %r0 = icmp ne i64 %p0, 0
  br i1 %r0, label %done_fail, label %bounds
bounds:
  %len = call i64 @scute_b_len(i64 %value)
  %negative = icmp slt i64 %raw, 0
  %shifted = add i64 %raw, %len
  %use = select i1 %negative, i64 %shifted, i64 %raw
  %low = icmp slt i64 %use, 0
  %high = icmp sge i64 %use, %len
  %out = or i1 %low, %high
  br i1 %out, label %index_bad, label %shift_setup
shift_setup:
  %data = call ptr @scute_b_data(i64 %value)
  %newlen = sub i64 %len, 1
  br label %shift_loop
shift_loop:
  %i = phi i64 [ %use, %shift_setup ], [ %inext, %shift_body ]
  %done = icmp sge i64 %i, %newlen
  br i1 %done, label %finish, label %shift_body
shift_body:
  %srcidx = add i64 %i, 1
  %srcp = getelementptr i8, ptr %data, i64 %srcidx
  %ch = load i8, ptr %srcp
  %dstp = getelementptr i8, ptr %data, i64 %i
  store i8 %ch, ptr %dstp
  %inext = add i64 %i, 1
  br label %shift_loop
finish:
  %addr = and i64 %value, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %newlen, ptr %lenp
  ret void
index_bad:
  call void @scute_raise(ptr @@MSG_BA_INDEX@@)
  ret void
done_fail:
  ret void
slice_delete:
  %len2 = call i64 @scute_b_len(i64 %value)
  %dbounds = alloca i64, i32 3
  %delcount = call i64 @scute_slice_bounds(i64 %index, i64 %len2, ptr %dbounds)
  %startp = getelementptr i64, ptr %dbounds, i64 0
  %start = load i64, ptr %startp
  %stepp = getelementptr i64, ptr %dbounds, i64 2
  %step = load i64, ptr %stepp
  %step_one = icmp eq i64 %step, 1
  br i1 %step_one, label %contig_del, label %ext_del_bad
ext_del_bad:
  call void @scute_raise(ptr @@MSG_EXT_DELETE@@)
  ret void
contig_del:
  %data2 = call ptr @scute_b_data(i64 %value)
  %newlen2 = sub i64 %len2, %delcount
  br label %del_loop
del_loop:
  %di = phi i64 [ %start, %contig_del ], [ %dinext, %del_body ]
  %ddone = icmp sge i64 %di, %newlen2
  br i1 %ddone, label %del_finish, label %del_body
del_body:
  %dsrc0 = add i64 %di, %delcount
  %dsrcp = getelementptr i8, ptr %data2, i64 %dsrc0
  %dch = load i8, ptr %dsrcp
  %ddstp = getelementptr i8, ptr %data2, i64 %di
  store i8 %dch, ptr %ddstp
  %dinext = add i64 %di, 1
  br label %del_loop
del_finish:
  %addr2 = and i64 %value, -8
  %hdr2 = inttoptr i64 %addr2 to ptr
  %lenp2 = getelementptr i64, ptr %hdr2, i64 1
  store i64 %newlen2, ptr %lenp2
  ret void
}
`, "@@KIND_BA@@", fmt.Sprintf("%d", containerKindByteArray),
		"@@KIND_SLICE@@", fmt.Sprintf("%d", containerKindSlice),
		"@@MSG_REPEAT_TOO_LARGE@@", e.str("OverflowError: sequence repetition is too large"),
		"@@MSG_BYTE_TYPE@@", e.str("TypeError: byte must be an integer"),
		"@@MSG_BYTE_RANGE@@", e.str("ValueError: byte must be in range(0, 256)"),
		"@@MSG_BA_INDEX@@", e.str("IndexError: bytearray index out of range"),
		"@@MSG_SLICE_VALUE_TYPE@@", e.str("TypeError: can only assign bytes-like object to bytearray slice"),
		"@@MSG_SLICE_LENGTH@@", e.str("ValueError: attempt to assign bytes of different size to extended slice"),
		"@@MSG_EXT_DELETE@@", e.str("NotImplementedError: extended bytearray slice deletion is not supported yet"),
	)
}
