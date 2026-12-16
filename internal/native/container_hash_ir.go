package native

import "fmt"

// Shared dictionary/set helpers: superseded-object resolution and the
// hashability check.
//
// Growth of a dict or set allocates a replacement object and leaves a
// kind-13 "superseded" record at the old address. scute_resolve_boxed follows
// such records until it reaches the live object, so aliases that still hold an
// old tagged pointer keep observing the current contents. The record is two
// words: [kind = 13][new boxed value]; the replacement's kind tells callers
// whether it is a dict or a set.
//
// Only int, bool, None, float, str and tuples of hashable values are suggested
// as keys or set elements by the native subset's design. Ranges and iterators
// are also accepted because this runtime gives them stable equality (value
// equality for ranges, identity for iterators), matching CPython. Lists and the
// dict/set/slice objects, and tuples containing any of those, raise an explicit
// TypeError naming the offending value's type.

func (e *emitter) emitHashSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_resolve_boxed(i64 %%value) {
entry:
  %%is_null = icmp eq i64 %%value, 0
  br i1 %%is_null, label %%null, label %%check_tag
check_tag:
  %%tag = and i64 %%value, 7
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%loop, label %%done
loop:
  %%current = phi i64 [ %%value, %%check_tag ], [ %%next, %%forward ]
  %%addr = and i64 %%current, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%moved = icmp eq i64 %%kind, %d
  br i1 %%moved, label %%forward, label %%done
forward:
  %%nextp = getelementptr i64, ptr %%ptr, i64 1
  %%next = load i64, ptr %%nextp
  br label %%loop
done:
  %%result = phi i64 [ %%value, %%check_tag ], [ %%current, %%loop ]
  ret i64 %%result
null:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal void @scute_check_hashable(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%object, label %%check_list
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%raddr = and i64 %%resolved, -8
  %%rptr = inttoptr i64 %%raddr to ptr
  %%kind = load i64, ptr %%rptr
  %%is_slice = icmp eq i64 %%kind, %d
  br i1 %%is_slice, label %%slice_bad, label %%check_dict
check_dict:
  %%is_dict = icmp eq i64 %%kind, %d
  br i1 %%is_dict, label %%dict_bad, label %%check_set
check_set:
  %%is_set = icmp eq i64 %%kind, %d
  br i1 %%is_set, label %%set_bad, label %%check_bytearray
check_bytearray:
  %%is_bytearray = icmp eq i64 %%kind, %d
  br i1 %%is_bytearray, label %%bytearray_bad, label %%check_instance
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance, label %%done
instance:
  call void @scute_check_instance_hashable(i64 %%value)
  ret void
check_list:
  %%is_list = icmp eq i64 %%tag, 6
  br i1 %%is_list, label %%list_bad, label %%check_tuple
check_tuple:
  %%is_tuple = icmp eq i64 %%tag, 7
  br i1 %%is_tuple, label %%tuple, label %%done
tuple:
  %%taddr = and i64 %%value, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%tlen = load i64, ptr %%tptr
  br label %%tuple_loop
tuple_loop:
  %%i = phi i64 [ 0, %%tuple ], [ %%inext, %%tuple_next ]
  %%end = icmp sge i64 %%i, %%tlen
  br i1 %%end, label %%done, label %%tuple_body
tuple_body:
  %%offset = add i64 %%i, 1
  %%ep = getelementptr i64, ptr %%tptr, i64 %%offset
  %%elem = load i64, ptr %%ep
  call void @scute_check_hashable(i64 %%elem)
  br label %%tuple_next
tuple_next:
  %%inext = add i64 %%i, 1
  br label %%tuple_loop
done:
  ret void
list_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
dict_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
set_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
slice_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
bytearray_bad:
  call void @scute_raise(ptr %s)
  ret void
}

`, containerKindMoved, m.notObject, containerKindSlice, containerKindDict, containerKindSet,
		containerKindByteArray, containerKindInstance,
		m.unhashableList, m.unhashableDict, m.unhashableSet, m.unhashableSlice,
		e.str("TypeError: unhashable type: 'bytearray'"))
}
