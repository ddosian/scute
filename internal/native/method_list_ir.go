package native

import "fmt"

// List built-in methods emitted as target-independent LLVM IR.
//
// Every helper has the uniform method signature (receiver, a0, a1, argc) used
// by the dispatchers in method_ir.go. The dispatcher has already established
// that the receiver is a list, so helpers resolve the tagged pointer and then
// operate on the live header. Growth goes through scute_list_append_value or
// scute_list_append, which leave a superseded marker behind, so aliases and
// lists nested inside other containers see the new elements.

func (e *emitter) emitListMethodSupport() {
	popArgc := e.str("TypeError: pop() takes at most 1 argument")
	popEmpty := e.str("IndexError: pop from empty list")
	popRange := e.str("IndexError: pop index out of range")
	removeMissing := e.str("ValueError: list.remove(x): x not in list")
	indexMissing := e.str("ValueError: list.index(x): x not in list")

	fmt.Fprintf(&e.out, `define internal i64 @scute_m_list_append(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%ignored = call i64 @scute_list_append_value(i64 %%recv, i64 %%a0)
  ret i64 3
}

define internal i64 @scute_m_list_extend(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%source = call i64 @scute_list_from_iterable(i64 %%a0)
  %%saddr = and i64 %%source, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%len = load i64, ptr %%sptr
  %%cell = alloca i64
  store i64 %%recv, ptr %%cell
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%finish, label %%body
body:
  %%off = add i64 %%i, 2
  %%ep = getelementptr i64, ptr %%sptr, i64 %%off
  %%elem = load i64, ptr %%ep
  call void @scute_list_append(ptr %%cell, i64 %%elem)
  %%inext = add i64 %%i, 1
  br label %%loop
finish:
  ret i64 3
}

define internal i64 @scute_m_list_insert(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%raw = call i64 @scute_index_int(i64 %%a0)
  %%ip = load i64, ptr @.scute_pending_exception
  %%ir = icmp ne i64 %%ip, 0
  br i1 %%ir, label %%insert_bad, label %%insert_ok
insert_bad:
  ret i64 3
insert_ok:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  %%negative = icmp slt i64 %%raw, 0
  %%shifted = add i64 %%raw, %%len
  %%use0 = select i1 %%negative, i64 %%shifted, i64 %%raw
  %%below = icmp slt i64 %%use0, 0
  %%use1 = select i1 %%below, i64 0, i64 %%use0
  %%above = icmp sgt i64 %%use1, %%len
  %%use = select i1 %%above, i64 %%len, i64 %%use1
  %%grown = call i64 @scute_list_append_value(i64 %%live, i64 3)
  %%nlive = call i64 @scute_list_resolve(i64 %%grown)
  %%naddr = and i64 %%nlive, -8
  %%nptr = inttoptr i64 %%naddr to ptr
  br label %%shift
shift:
  %%i = phi i64 [ %%len, %%insert_ok ], [ %%iprev, %%shift_body ]
  %%cond = icmp sgt i64 %%i, %%use
  br i1 %%cond, label %%shift_body, label %%place
shift_body:
  %%srcoff = add i64 %%i, 1
  %%sp = getelementptr i64, ptr %%nptr, i64 %%srcoff
  %%elem = load i64, ptr %%sp
  %%dstoff = add i64 %%i, 2
  %%dp = getelementptr i64, ptr %%nptr, i64 %%dstoff
  store i64 %%elem, ptr %%dp
  %%iprev = sub i64 %%i, 1
  br label %%shift
place:
  %%poff = add i64 %%use, 2
  %%pp = getelementptr i64, ptr %%nptr, i64 %%poff
  store i64 %%a1, ptr %%pp
  ret i64 3
}

define internal i64 @scute_m_list_pop(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%too_many = icmp sgt i64 %%argc, 1
  br i1 %%too_many, label %%argc_bad, label %%ok
argc_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  %%has_arg = icmp sge i64 %%argc, 1
  br i1 %%has_arg, label %%with_arg, label %%no_arg
no_arg:
  %%last = sub i64 %%len, 1
  br label %%have_index
with_arg:
  %%raw = call i64 @scute_index_int(i64 %%a0)
  %%pp = load i64, ptr @.scute_pending_exception
  %%pr = icmp ne i64 %%pp, 0
  br i1 %%pr, label %%pop_bad, label %%pop_ok
pop_bad:
  ret i64 3
pop_ok:
  %%negative = icmp slt i64 %%raw, 0
  %%shifted = add i64 %%raw, %%len
  %%use0 = select i1 %%negative, i64 %%shifted, i64 %%raw
  br label %%have_index
have_index:
  %%use = phi i64 [ %%last, %%no_arg ], [ %%use0, %%pop_ok ]
  %%empty = icmp eq i64 %%len, 0
  br i1 %%empty, label %%empty_bad, label %%check_range
check_range:
  %%below = icmp slt i64 %%use, 0
  %%above = icmp sge i64 %%use, %%len
  %%out = or i1 %%below, %%above
  br i1 %%out, label %%range_bad, label %%take
take:
  %%off = add i64 %%use, 2
  %%vp = getelementptr i64, ptr %%ptr, i64 %%off
  %%value = load i64, ptr %%vp
  br label %%shift
shift:
  %%i = phi i64 [ %%use, %%take ], [ %%inext, %%shift_body ]
  %%last_index = sub i64 %%len, 1
  %%done = icmp sge i64 %%i, %%last_index
  br i1 %%done, label %%finish, label %%shift_body
shift_body:
  %%srcoff = add i64 %%i, 3
  %%sp = getelementptr i64, ptr %%ptr, i64 %%srcoff
  %%moved = load i64, ptr %%sp
  %%dstoff = add i64 %%i, 2
  %%dp = getelementptr i64, ptr %%ptr, i64 %%dstoff
  store i64 %%moved, ptr %%dp
  %%inext = add i64 %%i, 1
  br label %%shift
finish:
  %%newlen = sub i64 %%len, 1
  store i64 %%newlen, ptr %%ptr
  ret i64 %%value
empty_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
range_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_m_list_remove(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%missing, label %%body
body:
  %%off = add i64 %%i, 2
  %%ep = getelementptr i64, ptr %%ptr, i64 %%off
  %%elem = load i64, ptr %%ep
  %%same = call i64 @scute_equal_value(i64 %%elem, i64 %%a0)
  %%hit = icmp ne i64 %%same, 0
  br i1 %%hit, label %%found, label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
found:
  br label %%shift
shift:
  %%j = phi i64 [ %%i, %%found ], [ %%jnext, %%shift_body ]
  %%last_index = sub i64 %%len, 1
  %%done2 = icmp sge i64 %%j, %%last_index
  br i1 %%done2, label %%finish, label %%shift_body
shift_body:
  %%srcoff = add i64 %%j, 3
  %%sp = getelementptr i64, ptr %%ptr, i64 %%srcoff
  %%moved = load i64, ptr %%sp
  %%dstoff = add i64 %%j, 2
  %%dp = getelementptr i64, ptr %%ptr, i64 %%dstoff
  store i64 %%moved, ptr %%dp
  %%jnext = add i64 %%j, 1
  br label %%shift
finish:
  %%newlen = sub i64 %%len, 1
  store i64 %%newlen, ptr %%ptr
  ret i64 3
missing:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_m_list_index(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%missing, label %%body
body:
  %%off = add i64 %%i, 2
  %%ep = getelementptr i64, ptr %%ptr, i64 %%off
  %%elem = load i64, ptr %%ep
  %%same = call i64 @scute_equal_value(i64 %%elem, i64 %%a0)
  %%hit = icmp ne i64 %%same, 0
  br i1 %%hit, label %%found, label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
found:
  %%tagged = call i64 @scute_tag_int(i64 %%i)
  ret i64 %%tagged
missing:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_m_list_count(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%count = phi i64 [ 0, %%entry ], [ %%count_next, %%body ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%finish, label %%body
body:
  %%off = add i64 %%i, 2
  %%ep = getelementptr i64, ptr %%ptr, i64 %%off
  %%elem = load i64, ptr %%ep
  %%same = call i64 @scute_equal_value(i64 %%elem, i64 %%a0)
  %%hit = icmp ne i64 %%same, 0
  %%inc = select i1 %%hit, i64 1, i64 0
  %%count_next = add i64 %%count, %%inc
  %%inext = add i64 %%i, 1
  br label %%loop
finish:
  %%tagged = call i64 @scute_tag_int(i64 %%count)
  ret i64 %%tagged
}

define internal i64 @scute_m_list_reverse(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  %%last = sub i64 %%len, 1
  %%half = ashr i64 %%len, 1
  br label %%outer
outer:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%half
  br i1 %%done, label %%finish, label %%body
body:
  %%j = sub i64 %%last, %%i
  %%ioff = add i64 %%i, 2
  %%joff = add i64 %%j, 2
  %%ip = getelementptr i64, ptr %%ptr, i64 %%ioff
  %%jp = getelementptr i64, ptr %%ptr, i64 %%joff
  %%iv = load i64, ptr %%ip
  %%jv = load i64, ptr %%jp
  store i64 %%jv, ptr %%ip
  store i64 %%iv, ptr %%jp
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%outer
finish:
  ret i64 3
}

define internal i64 @scute_m_list_sort(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%sorted = call i64 @scute_sorted_value(i64 %%live)
  %%saddr = and i64 %%sorted, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%laddr = and i64 %%live, -8
  %%lptr = inttoptr i64 %%laddr to ptr
  %%len = load i64, ptr %%sptr
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%finish, label %%body
body:
  %%soff = add i64 %%i, 2
  %%sp = getelementptr i64, ptr %%sptr, i64 %%soff
  %%value = load i64, ptr %%sp
  %%doff = add i64 %%i, 2
  %%dp = getelementptr i64, ptr %%lptr, i64 %%doff
  store i64 %%value, ptr %%dp
  %%inext = add i64 %%i, 1
  br label %%loop
finish:
  ret i64 3
}

define internal i64 @scute_m_list_clear(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  store i64 0, ptr %%ptr
  ret i64 3
}

define internal i64 @scute_m_list_copy(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%recv)
  %%addr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  %%words = add i64 %%len, 2
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  call void @scute_copy_words(ptr %%newptr, ptr %%ptr, i64 %%words)
  %%capp = getelementptr i64, ptr %%newptr, i64 1
  store i64 %%len, ptr %%capp
  %%newaddr = ptrtoint ptr %%newptr to i64
  %%tagged = or i64 %%newaddr, 6
  ret i64 %%tagged
}

`, popArgc, popEmpty, popRange, removeMissing, indexMissing)
}
