package native

import "fmt"

// Set built-in methods emitted as target-independent LLVM IR.
//
// A set is a boxed object (tag 0, kind 12) laid out as
//
//	[kind = 12][len][cap][e0][e1]...
//
// add() reuses scute_set_put, which leaves the existing kind-13 superseded
// record when it grows, so aliases keep seeing the live set. discard() and
// remove() shift the remaining elements left in insertion order; remove()
// raises the same KeyError as dict item deletion when the element is absent.
// clear() mutates the live object in place and copy() allocates an independent
// header and element area.

func (e *emitter) emitSetMethodSupport() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_set_discard_internal(i64 %%set, i64 %%value, i64 %%raise_missing) {
entry:
  call void @scute_check_hashable(i64 %%value)
  %%addr = and i64 %%set, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%index = call i64 @scute_set_find(i64 %%set, i64 %%value)
  %%found = icmp sge i64 %%index, 0
  br i1 %%found, label %%shift, label %%missing
missing:
  %%should_raise = icmp ne i64 %%raise_missing, 0
  br i1 %%should_raise, label %%key_bad, label %%done
key_bad:
  call void @scute_dict_key_error(i64 %%value)
  unreachable
shift:
  %%i = phi i64 [ %%index, %%entry ], [ %%inext, %%shift_body ]
  %%last = sub i64 %%len, 1
  %%finished = icmp sge i64 %%i, %%last
  br i1 %%finished, label %%finish, label %%shift_body
shift_body:
  %%srcoff = add i64 %%i, 4
  %%sp = getelementptr i64, ptr %%ptr, i64 %%srcoff
  %%moved = load i64, ptr %%sp
  %%dstoff = add i64 %%i, 3
  %%dp = getelementptr i64, ptr %%ptr, i64 %%dstoff
  store i64 %%moved, ptr %%dp
  %%inext = add i64 %%i, 1
  br label %%shift
finish:
  %%newlen = sub i64 %%len, 1
  store i64 %%newlen, ptr %%lenp
  br label %%done
done:
  ret i64 3
}

define internal i64 @scute_m_set_add(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%ignored = call i64 @scute_set_put(i64 %%recv, i64 %%a0)
  ret i64 3
}

define internal i64 @scute_m_set_discard(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_set_discard_internal(i64 %%recv, i64 %%a0, i64 0)
  ret i64 %%result
}

define internal i64 @scute_m_set_remove(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_set_discard_internal(i64 %%recv, i64 %%a0, i64 1)
  ret i64 %%result
}

define internal i64 @scute_m_set_clear(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  store i64 0, ptr %%lenp
  ret i64 3
}

define internal i64 @scute_m_set_copy(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_set_copy(i64 %%recv)
  ret i64 %%result
}

`)
}
