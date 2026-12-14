package native

import "fmt"

// Dictionary built-in methods emitted as target-independent LLVM IR.
//
// A dict is a boxed object (tag 0, kind 11) laid out as
//
//	[kind = 11][len][cap][k0][v0]...
//
// keys(), values() and items() return fresh lists in insertion order. This is a
// deliberate divergence from CPython, which returns view objects; iteration,
// len() and indexing work, but repr() prints the materialised list. items()
// builds two-element tuples.
//
// get() and pop() reuse the existing lookup and delete helpers, so a missing
// key raises the same KeyError as item access unless a default was supplied.
// Copy is independent: it allocates a new header and element area.

func (e *emitter) emitDictMethodSupport() {
	updateType := e.str("TypeError: update() argument must be a dict")
	popArgc := e.str("TypeError: pop() takes at least 1 argument")

	fmt.Fprintf(&e.out, `define internal i64 @scute_m_dict_get(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  call void @scute_check_hashable(i64 %%a0)
  %%index = call i64 @scute_dict_find_index(i64 %%recv, i64 %%a0)
  %%found = icmp sge i64 %%index, 0
  br i1 %%found, label %%hit, label %%missing
hit:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%pair = mul i64 %%index, 2
  %%voff = add i64 %%pair, 4
  %%vp = getelementptr i64, ptr %%ptr, i64 %%voff
  %%value = load i64, ptr %%vp
  ret i64 %%value
missing:
  %%has_default = icmp sge i64 %%argc, 2
  %%result = select i1 %%has_default, i64 %%a1, i64 3
  ret i64 %%result
}

define internal i64 @scute_dict_project(i64 %%dict, i64 %%mode) {
entry:
  %%addr = and i64 %%dict, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%list = call i64 @scute_list_new(i64 %%len)
  %%is_items = icmp eq i64 %%mode, 2
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%exit, label %%body
body:
  %%slot = mul i64 %%i, 2
  %%koff = add i64 %%slot, 3
  %%kp = getelementptr i64, ptr %%ptr, i64 %%koff
  %%key = load i64, ptr %%kp
  %%voff = add i64 %%koff, 1
  %%vp = getelementptr i64, ptr %%ptr, i64 %%voff
  %%value = load i64, ptr %%vp
  br i1 %%is_items, label %%make_item, label %%simple
simple:
  %%is_values = icmp eq i64 %%mode, 1
  %%chosen = select i1 %%is_values, i64 %%value, i64 %%key
  call void @scute_list_init(i64 %%list, i64 %%i, i64 %%chosen)
  br label %%next
make_item:
  %%tuple = call i64 @scute_tuple_new(i64 2)
  call void @scute_tuple_init(i64 %%tuple, i64 0, i64 %%key)
  call void @scute_tuple_init(i64 %%tuple, i64 1, i64 %%value)
  call void @scute_list_init(i64 %%list, i64 %%i, i64 %%tuple)
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%list
}

define internal i64 @scute_m_dict_keys(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_dict_project(i64 %%recv, i64 0)
  ret i64 %%result
}

define internal i64 @scute_m_dict_values(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_dict_project(i64 %%recv, i64 1)
  ret i64 %%result
}

define internal i64 @scute_m_dict_items(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_dict_project(i64 %%recv, i64 2)
  ret i64 %%result
}

define internal i64 @scute_m_dict_pop(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%too_few = icmp slt i64 %%argc, 1
  br i1 %%too_few, label %%argc_bad, label %%ok
argc_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  call void @scute_check_hashable(i64 %%a0)
  %%index = call i64 @scute_dict_find_index(i64 %%recv, i64 %%a0)
  %%found = icmp sge i64 %%index, 0
  br i1 %%found, label %%hit, label %%missing
missing:
  %%has_default = icmp sge i64 %%argc, 2
  br i1 %%has_default, label %%default, label %%key_bad
default:
  ret i64 %%a1
key_bad:
  call void @scute_dict_key_error(i64 %%a0)
  ret i64 3
hit:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%pair = mul i64 %%index, 2
  %%voff = add i64 %%pair, 4
  %%vp = getelementptr i64, ptr %%ptr, i64 %%voff
  %%value = load i64, ptr %%vp
  call void @scute_dict_delete(i64 %%recv, i64 %%a0)
  ret i64 %%value
}

define internal i64 @scute_m_dict_clear(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%icclprev = load i64, ptr @.scute_inline_cache_epoch
  %%icclnext = add i64 %%icclprev, 1
  store i64 %%icclnext, ptr @.scute_inline_cache_epoch
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  store i64 0, ptr %%lenp
  ret i64 3
}

define internal i64 @scute_m_dict_copy(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%pairs = mul i64 %%len, 2
  %%words = add i64 %%pairs, 3
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  call void @scute_copy_words(ptr %%newptr, ptr %%ptr, i64 %%words)
  %%capp = getelementptr i64, ptr %%newptr, i64 2
  store i64 %%len, ptr %%capp
  %%newaddr = ptrtoint ptr %%newptr to i64
  ret i64 %%newaddr
}

define internal i64 @scute_m_dict_update(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%atag = and i64 %%a0, 7
  %%is_obj = icmp eq i64 %%atag, 0
  br i1 %%is_obj, label %%check_kind, label %%bad
check_kind:
  %%other = call i64 @scute_resolve_boxed(i64 %%a0)
  %%oaddr = and i64 %%other, -8
  %%optr = inttoptr i64 %%oaddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_dict = icmp eq i64 %%kind, %d
  br i1 %%is_dict, label %%ok, label %%bad
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%saddr = and i64 %%other, -8
  %%sptr = inttoptr i64 %%saddr to ptr
  %%slenp = getelementptr i64, ptr %%sptr, i64 1
  %%slen = load i64, ptr %%slenp
  %%cell = alloca i64
  store i64 %%recv, ptr %%cell
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%ok ], [ %%inext, %%body ]
  %%done = icmp sge i64 %%i, %%slen
  br i1 %%done, label %%finish, label %%body
body:
  %%slot = mul i64 %%i, 2
  %%koff = add i64 %%slot, 3
  %%kp = getelementptr i64, ptr %%sptr, i64 %%koff
  %%key = load i64, ptr %%kp
  %%voff = add i64 %%koff, 1
  %%vp = getelementptr i64, ptr %%sptr, i64 %%voff
  %%value = load i64, ptr %%vp
  %%current = load i64, ptr %%cell
  %%next = call i64 @scute_dict_put(i64 %%current, i64 %%key, i64 %%value)
  store i64 %%next, ptr %%cell
  %%inext = add i64 %%i, 1
  br label %%loop
finish:
  ret i64 3
}

`, popArgc, containerKindDict, updateType)
}
