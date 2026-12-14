package native

import "fmt"

// Dictionary runtime support emitted as target-independent LLVM IR.
//
// A dict is a boxed object (tag 0, kind 11) laid out as
//
//	[kind = 11][len][cap][k0][v0][k1][v1]...
//
// Entries are kept in insertion order, matching CPython. Lookup is linear and
// uses scute_equal_value, so 1, 1.0 and True find the same entry, as in Python.
// Insertion reuses the existing slot when the key is already present, so a
// duplicate assignment keeps both the original position and the original key
// object while replacing the value.
//
// The small helpers here are the only place that knows the dict layout. The
// generic item, length, truth, iteration, repr, membership, equality and
// binary helpers dispatch to them.

func (e *emitter) emitMapSupport(m containerMessages) {
	open := e.str("{")
	close := e.str("}")
	colon := e.str(": ")
	comma := e.str(", ")

	fmt.Fprintf(&e.out, `define internal i64 @scute_dict_new(i64 %%cap) {
entry:
  %%pairs = mul i64 %%cap, 2
  %%words = add i64 %%pairs, 3
  %%ptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %d, ptr %%ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  store i64 0, ptr %%lenp
  %%capp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%cap, ptr %%capp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal i64 @scute_dict_find_index(i64 %%dict, i64 %%key) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%missing, label %%body
body:
  %%pair = mul i64 %%i, 2
  %%koff = add i64 %%pair, 3
  %%kp = getelementptr i64, ptr %%ptr, i64 %%koff
  %%stored = load i64, ptr %%kp
  %%same = call i64 @scute_equal_value(i64 %%stored, i64 %%key)
  %%hit = icmp ne i64 %%same, 0
  br i1 %%hit, label %%found, label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
found:
  ret i64 %%i
missing:
  ret i64 -1
}

define internal void @scute_dict_key_error(i64 %%key) {
entry:
  %%namep = ptrtoint ptr %s to i64
  %%name = or i64 %%namep, %d
  %%args = call i64 @scute_tuple_new(i64 1)
  call void @scute_tuple_init(i64 %%args, i64 0, i64 %%key)
  %%exc = call i64 @scute_exception_new_named(i64 %%name, i64 %%args, i64 3)
  call void @scute_frame_capture(i64 %%exc)
  store i64 %%exc, ptr @.scute_pending_exception
  ret void
}

define internal i64 @scute_dict_get(i64 %%dict, i64 %%key) {
entry:
  call void @scute_check_hashable(i64 %%key)
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%index = call i64 @scute_dict_find_index(i64 %%resolved, i64 %%key)
  %%missing = icmp slt i64 %%index, 0
  br i1 %%missing, label %%absent, label %%found
absent:
  call void @scute_dict_key_error(i64 %%key)
  ret i64 3
found:
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%pair = mul i64 %%index, 2
  %%voff = add i64 %%pair, 4
  %%vp = getelementptr i64, ptr %%ptr, i64 %%voff
  %%value = load i64, ptr %%vp
  ret i64 %%value
}

; scute_dict_put inserts or updates one entry and returns the live tagged
; pointer. Growth marks the previous object as superseded and links it to the
; replacement, so callers may keep either pointer.
define internal i64 @scute_dict_put(i64 %%dict, i64 %%key, i64 %%value) {
entry:
  %%iciprev = load i64, ptr @.scute_inline_cache_epoch
  %%icinext = add i64 %%iciprev, 1
  store i64 %%icinext, ptr @.scute_inline_cache_epoch
  call void @scute_check_hashable(i64 %%key)
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%index = call i64 @scute_dict_find_index(i64 %%resolved, i64 %%key)
  %%missing = icmp slt i64 %%index, 0
  br i1 %%missing, label %%append, label %%update
update:
  %%pair = mul i64 %%index, 2
  %%voff = add i64 %%pair, 4
  %%vp = getelementptr i64, ptr %%ptr, i64 %%voff
  store i64 %%value, ptr %%vp
  ret i64 %%resolved
append:
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%capp = getelementptr i64, ptr %%ptr, i64 2
  %%cap = load i64, ptr %%capp
  %%full = icmp sge i64 %%len, %%cap
  br i1 %%full, label %%grow, label %%store
grow:
  %%cap_zero = icmp eq i64 %%cap, 0
  %%cap_double = mul i64 %%cap, 2
  %%newcap = select i1 %%cap_zero, i64 4, i64 %%cap_double
  %%newpairs = mul i64 %%newcap, 2
  %%words = add i64 %%newpairs, 3
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  %%oldpairs = mul i64 %%len, 2
  %%copycount = add i64 %%oldpairs, 3
  call void @scute_copy_words(ptr %%newptr, ptr %%ptr, i64 %%copycount)
  %%newcapp = getelementptr i64, ptr %%newptr, i64 2
  store i64 %%newcap, ptr %%newcapp
  %%newaddr = ptrtoint ptr %%newptr to i64
  store i64 %d, ptr %%ptr
  %%linkp = getelementptr i64, ptr %%ptr, i64 1
  store i64 %%newaddr, ptr %%linkp
  br label %%store
store:
  %%target = phi ptr [ %%ptr, %%append ], [ %%newptr, %%grow ]
  %%result = phi i64 [ %%resolved, %%append ], [ %%newaddr, %%grow ]
  %%count = phi i64 [ %%len, %%append ], [ %%len, %%grow ]
  %%slot = mul i64 %%count, 2
  %%koff = add i64 %%slot, 3
  %%kp = getelementptr i64, ptr %%target, i64 %%koff
  store i64 %%key, ptr %%kp
  %%voff2 = add i64 %%koff, 1
  %%vp2 = getelementptr i64, ptr %%target, i64 %%voff2
  store i64 %%value, ptr %%vp2
  %%tlenp = getelementptr i64, ptr %%target, i64 1
  %%nextcount = add i64 %%count, 1
  store i64 %%nextcount, ptr %%tlenp
  ret i64 %%result
}

; scute_dict_set is the accumulator form used by dict comprehensions. The cell
; is a stack slot owned by the emitter, mirroring LIST_APPEND, so a grow is
; written back where the accumulator is read from.
define internal void @scute_dict_set(ptr %%cell, i64 %%key, i64 %%value) {
entry:
  %%current = load i64, ptr %%cell
  %%next = call i64 @scute_dict_put(i64 %%current, i64 %%key, i64 %%value)
  store i64 %%next, ptr %%cell
  ret void
}

define internal void @scute_dict_delete(i64 %%dict, i64 %%key) {
entry:
  %%icidprev = load i64, ptr @.scute_inline_cache_epoch
  %%icidnext = add i64 %%icidprev, 1
  store i64 %%icidnext, ptr @.scute_inline_cache_epoch
  call void @scute_check_hashable(i64 %%key)
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%index = call i64 @scute_dict_find_index(i64 %%resolved, i64 %%key)
  %%missing = icmp slt i64 %%index, 0
  br i1 %%missing, label %%absent, label %%shift
absent:
  call void @scute_dict_key_error(i64 %%key)
  ret void
shift:
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%last = sub i64 %%len, 1
  br label %%loop
loop:
  %%i = phi i64 [ %%index, %%shift ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%last
  br i1 %%done, label %%finish, label %%body
body:
  %%slot = mul i64 %%i, 2
  %%srcoff = add i64 %%slot, 5
  %%srcp = getelementptr i64, ptr %%ptr, i64 %%srcoff
  %%srcvalue = load i64, ptr %%srcp
  %%dstoff = add i64 %%slot, 3
  %%dstp = getelementptr i64, ptr %%ptr, i64 %%dstoff
  store i64 %%srcvalue, ptr %%dstp
  %%srcvoff = add i64 %%srcoff, 1
  %%srcvp = getelementptr i64, ptr %%ptr, i64 %%srcvoff
  %%v = load i64, ptr %%srcvp
  %%dstvoff = add i64 %%dstoff, 1
  %%dstvp = getelementptr i64, ptr %%ptr, i64 %%dstvoff
  store i64 %%v, ptr %%dstvp
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
finish:
  store i64 %%last, ptr %%lenp
  ret void
}

; scute_dict_key_at and scute_dict_value_at expose one entry by insertion index.
; They are used by BUILD_CLASS helpers (__set_name__ discovery) and resolve a
; superseded dictionary alias first, like every other dict helper.
define internal i64 @scute_dict_key_at(i64 %%dict, i64 %%index) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%pair = mul i64 %%index, 2
  %%off = add i64 %%pair, 3
  %%p = getelementptr i64, ptr %%ptr, i64 %%off
  %%key = load i64, ptr %%p
  ret i64 %%key
}

define internal i64 @scute_dict_value_at(i64 %%dict, i64 %%index) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%pair = mul i64 %%index, 2
  %%off = add i64 %%pair, 4
  %%p = getelementptr i64, ptr %%ptr, i64 %%off
  %%value = load i64, ptr %%p
  ret i64 %%value
}

define internal i64 @scute_dict_contains(i64 %%dict, i64 %%needle) {
entry:
  call void @scute_check_hashable(i64 %%needle)
  %%resolved = call i64 @scute_resolve_boxed(i64 %%dict)
  %%index = call i64 @scute_dict_find_index(i64 %%resolved, i64 %%needle)
  %%found = icmp sge i64 %%index, 0
  %%raw = zext i1 %%found to i64
  ret i64 %%raw
}

define internal i64 @scute_dict_equal(i64 %%a, i64 %%b, i64 %%depth) {
entry:
  %%deep = icmp sge i64 %%depth, %d
  br i1 %%deep, label %%dict_deep, label %%dict_body
dict_deep:
  call void @scute_rt_error(ptr %s)
  unreachable
dict_body:
  %%ra = call i64 @scute_resolve_boxed(i64 %%a)
  %%rb = call i64 @scute_resolve_boxed(i64 %%b)
  %%apaddr = and i64 %%ra, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%rb, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%alenp = getelementptr i64, ptr %%ap, i64 1
  %%alen = load i64, ptr %%alenp
  %%blenp = getelementptr i64, ptr %%bp, i64 1
  %%blen = load i64, ptr %%blenp
  %%different = icmp ne i64 %%alen, %%blen
  br i1 %%different, label %%false, label %%loop
loop:
  %%i = phi i64 [ 0, %%dict_body ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%alen
  br i1 %%done, label %%true, label %%body
body:
  %%slot = mul i64 %%i, 2
  %%koff = add i64 %%slot, 3
  %%kp = getelementptr i64, ptr %%ap, i64 %%koff
  %%key = load i64, ptr %%kp
  %%j = call i64 @scute_dict_find_index(i64 %%rb, i64 %%key)
  %%missing = icmp slt i64 %%j, 0
  br i1 %%missing, label %%false, label %%compare
compare:
  %%avoff = add i64 %%slot, 4
  %%avp = getelementptr i64, ptr %%ap, i64 %%avoff
  %%av = load i64, ptr %%avp
  %%bslot = mul i64 %%j, 2
  %%bvoff = add i64 %%bslot, 4
  %%bvp = getelementptr i64, ptr %%bp, i64 %%bvoff
  %%bv = load i64, ptr %%bvp
  %%same = call i64 @scute_equal_value_depth(i64 %%av, i64 %%bv, i64 %%depth)
  %%equal = icmp ne i64 %%same, 0
  br i1 %%equal, label %%next, label %%false
next:
  %%inext = add i64 %%i, 1
  br label %%loop
true:
  ret i64 1
false:
  ret i64 0
}

define internal i64 @scute_dict_union(i64 %%a, i64 %%b) {
entry:
  %%ra = call i64 @scute_resolve_boxed(i64 %%a)
  %%rb = call i64 @scute_resolve_boxed(i64 %%b)
  %%apaddr = and i64 %%ra, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%rb, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%alenp = getelementptr i64, ptr %%ap, i64 1
  %%alen = load i64, ptr %%alenp
  %%blenp = getelementptr i64, ptr %%bp, i64 1
  %%blen = load i64, ptr %%blenp
  %%total = add i64 %%alen, %%blen
  %%out0 = call i64 @scute_dict_new(i64 %%total)
  br label %%a_loop
a_loop:
  %%ai = phi i64 [ 0, %%entry ], [ %%ainext, %%a_next ]
  %%da = phi i64 [ %%out0, %%entry ], [ %%dan, %%a_next ]
  %%adone = icmp sge i64 %%ai, %%alen
  br i1 %%adone, label %%b_start, label %%a_body
a_body:
  %%aslot = mul i64 %%ai, 2
  %%akoff = add i64 %%aslot, 3
  %%akp = getelementptr i64, ptr %%ap, i64 %%akoff
  %%ak = load i64, ptr %%akp
  %%avoff = add i64 %%aslot, 4
  %%avp = getelementptr i64, ptr %%ap, i64 %%avoff
  %%av = load i64, ptr %%avp
  %%dan = call i64 @scute_dict_put(i64 %%da, i64 %%ak, i64 %%av)
  br label %%a_next
a_next:
  %%ainext = add i64 %%ai, 1
  br label %%a_loop
b_start:
  br label %%b_loop
b_loop:
  %%bi = phi i64 [ 0, %%b_start ], [ %%binext, %%b_next ]
  %%db = phi i64 [ %%da, %%b_start ], [ %%dbn, %%b_next ]
  %%bdone = icmp sge i64 %%bi, %%blen
  br i1 %%bdone, label %%done, label %%b_body
b_body:
  %%bslot = mul i64 %%bi, 2
  %%bkoff = add i64 %%bslot, 3
  %%bkp = getelementptr i64, ptr %%bp, i64 %%bkoff
  %%bk = load i64, ptr %%bkp
  %%bvoff = add i64 %%bslot, 4
  %%bvp = getelementptr i64, ptr %%bp, i64 %%bvoff
  %%bv = load i64, ptr %%bvp
  %%dbn = call i64 @scute_dict_put(i64 %%db, i64 %%bk, i64 %%bv)
  br label %%b_next
b_next:
  %%binext = add i64 %%bi, 1
  br label %%b_loop
done:
  ret i64 %%db
}

define internal i64 @scute_repr_dict(i64 %%value, ptr %%buf, i64 %%pos, i64 %%depth) {
entry:
  %%deep = icmp sge i64 %%depth, %d
  br i1 %%deep, label %%deep_error, label %%body
body:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%openpos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)
  %%childdepth = add i64 %%depth, 1
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%body ], [ %%inext, %%next ]
  %%p = phi i64 [ %%openpos, %%body ], [ %%pnext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%closing, label %%elem
elem:
  %%need_sep = icmp sgt i64 %%i, 0
  br i1 %%need_sep, label %%sep, label %%key
sep:
  %%seppos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%p)
  br label %%key
key:
  %%kp = phi i64 [ %%p, %%elem ], [ %%seppos, %%sep ]
  %%slot = mul i64 %%i, 2
  %%koff = add i64 %%slot, 3
  %%keyp = getelementptr i64, ptr %%ptr, i64 %%koff
  %%keyvalue = load i64, ptr %%keyp
  %%keypos = call i64 @scute_repr_into(i64 %%keyvalue, i64 1, ptr %%buf, i64 %%kp, i64 %%childdepth)
  %%colonpos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%keypos)
  %%voff = add i64 %%koff, 1
  %%valuep = getelementptr i64, ptr %%ptr, i64 %%voff
  %%value2 = load i64, ptr %%valuep
  %%pnext = call i64 @scute_repr_into(i64 %%value2, i64 1, ptr %%buf, i64 %%colonpos, i64 %%childdepth)
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
closing:
  %%closepos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%p)
  ret i64 %%closepos
deep_error:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, containerKindDict,
		e.str("KeyError"), tagStr,
		containerKindMoved,
		containerDepthLimit, m.orderRecursion,
		containerDepthLimit, open, comma, colon, close, m.recursion)
}
