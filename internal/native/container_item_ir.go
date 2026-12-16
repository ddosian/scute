package native

import "fmt"

// Item mutation (STORE_ITEM/DELETE_ITEM) emitted as target-independent LLVM IR.
//
// Lists support index assignment and index deletion; dicts support key
// assignment and key deletion. Dict growth returns a replacement pointer, but
// the old object is superseded in place, so ignoring the return value is safe
// for every alias. Slice assignment and deletion remain explicit TypeErrors.

func (e *emitter) emitItemMutationSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal void @scute_list_delete(i64 %%list, i64 %%index) {
entry:
  %%live = call i64 @scute_list_resolve(i64 %%list)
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
  br i1 %%out, label %%range_bad, label %%loop
loop:
  %%i = phi i64 [ %%use, %%checked ], [ %%inext, %%next ]
  %%last = sub i64 %%len, 1
  %%done = icmp sge i64 %%i, %%last
  br i1 %%done, label %%finish, label %%body
body:
  %%srcoff = add i64 %%i, 3
  %%sp = getelementptr i64, ptr %%ptr, i64 %%srcoff
  %%value = load i64, ptr %%sp
  %%dstoff = add i64 %%i, 2
  %%dp = getelementptr i64, ptr %%ptr, i64 %%dstoff
  store i64 %%value, ptr %%dp
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
finish:
  %%newlen = sub i64 %%len, 1
  store i64 %%newlen, ptr %%ptr
  ret void
range_bad:
  call void @scute_raise(ptr %s)
  ret void
}

; scute_item_set and scute_item_delete dispatch STORE_ITEM/DELETE_ITEM over
; lists and dicts. Dict growth returns a new pointer, but the old object is
; superseded in place, so ignoring the return value is safe for every alias.
define internal void @scute_item_set(i64 %%container, i64 %%index, i64 %%value) {
entry:
  %%tag = and i64 %%container, 7
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%list, label %%check_obj
check_obj:
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%object, label %%scalar
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%container)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%is_dict = icmp eq i64 %%kind, %d
  br i1 %%is_dict, label %%dict, label %%check_bytearray
check_bytearray:
  %%is_bytearray = icmp eq i64 %%kind, %d
  br i1 %%is_bytearray, label %%bytearray_set, label %%object_bad
bytearray_set:
  call void @scute_bytearray_setitem(i64 %%resolved, i64 %%index, i64 %%value)
  ret void
dict:
  %%ignored = call i64 @scute_dict_put(i64 %%resolved, i64 %%index, i64 %%value)
  ret void
object_bad:
  %%is_set = icmp eq i64 %%kind, %d
  br i1 %%is_set, label %%object_fail, label %%check_bytes
check_bytes:
  %%is_bytes = icmp eq i64 %%kind, %d
  br i1 %%is_bytes, label %%bytes_assign_bad, label %%check_instance
bytes_assign_bad:
  call void @scute_raise(ptr %s)
  ret void
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance_set, label %%object_fail
instance_set:
  call void @scute_instance_setitem(i64 %%resolved, i64 %%index, i64 %%value)
  ret void
object_fail:
  %%omsg = select i1 %%is_set, ptr %s, ptr %s
  call void @scute_raise(ptr %%omsg)
  ret void
list:
  call void @scute_list_set(i64 %%container, i64 %%index, i64 %%value)
  ret void
scalar:
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%msg0 = select i1 %%is_str, ptr %s, ptr %s
  %%msg = select i1 %%is_tuple, ptr %s, ptr %%msg0
  call void @scute_raise(ptr %%msg)
  ret void
}

define internal void @scute_item_delete(i64 %%container, i64 %%index) {
entry:
  %%tag = and i64 %%container, 7
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%list, label %%check_obj
check_obj:
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%object, label %%scalar
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%container)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%is_dict = icmp eq i64 %%kind, %d
  br i1 %%is_dict, label %%dict, label %%check_bytearray
check_bytearray:
  %%is_bytearray = icmp eq i64 %%kind, %d
  br i1 %%is_bytearray, label %%bytearray_delete, label %%object_bad
bytearray_delete:
  call void @scute_bytearray_delitem(i64 %%resolved, i64 %%index)
  ret void
dict:
  call void @scute_dict_delete(i64 %%resolved, i64 %%index)
  ret void
object_bad:
  %%is_set = icmp eq i64 %%kind, %d
  br i1 %%is_set, label %%object_fail, label %%check_bytes
check_bytes:
  %%is_bytes = icmp eq i64 %%kind, %d
  br i1 %%is_bytes, label %%bytes_delete_bad, label %%check_instance
bytes_delete_bad:
  call void @scute_raise(ptr %s)
  ret void
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance_delete, label %%object_fail
instance_delete:
  call void @scute_instance_delitem(i64 %%resolved, i64 %%index)
  ret void
object_fail:
  %%omsg = select i1 %%is_set, ptr %s, ptr %s
  call void @scute_raise(ptr %%omsg)
  ret void
list:
  %%itag = and i64 %%index, 7
  %%index_obj = icmp eq i64 %%itag, 0
  %%index_zero = icmp eq i64 %%index, 0
  %%maybe = xor i1 %%index_zero, true
  %%check = and i1 %%index_obj, %%maybe
  br i1 %%check, label %%maybe_slice, label %%plain
maybe_slice:
  %%iaddr = and i64 %%index, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%ikind = load i64, ptr %%iptr
  %%is_slice = icmp eq i64 %%ikind, %d
  br i1 %%is_slice, label %%slice_bad, label %%plain
slice_bad:
  call void @scute_raise(ptr %s)
  ret void
plain:
  call void @scute_list_delete(i64 %%container, i64 %%index)
  ret void
scalar:
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_str = icmp eq i64 %%tag, 4
  %%msg0 = select i1 %%is_str, ptr %s, ptr %s
  %%msg = select i1 %%is_tuple, ptr %s, ptr %%msg0
  call void @scute_raise(ptr %%msg)
  ret void
}

`, m.listDelete, containerKindDict, containerKindByteArray, containerKindSet, containerKindBytes,
		e.str("TypeError: 'bytes' object does not support item assignment"),
		containerKindInstance, m.setAssign, m.assignGeneric,
		m.strAssign, m.assignGeneric, m.tupleAssign,
		containerKindDict, containerKindByteArray, containerKindSet, containerKindBytes,
		e.str("TypeError: 'bytes' object doesn't support item deletion"),
		containerKindInstance, m.setDelete, m.deleteGeneric,
		containerKindSlice, m.sliceDelete,
		m.strDelete, m.deleteGeneric, m.tupleDelete)
}
