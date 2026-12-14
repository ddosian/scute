package native

import "fmt"

// Set runtime support emitted as target-independent LLVM IR.
//
// A set is a boxed object (tag 0, kind 12) laid out as
//
//	[kind = 12][len][cap][e0][e1]...
//
// Iteration, printing and equality follow insertion order. This is a
// deliberate divergence from CPython, which iterates sets in hash order: the
// native runtime has no hash table or object hash, so insertion order is the
// only stable order it can offer. It must be documented in
// docs/LANGUAGE_SUPPORT.md and docs/COMPATIBILITY.md; tests rely on it.
//
// Membership and equality use scute_equal_value, so 1, 1.0 and True are the
// same element. Binary operators are implemented over this representation
// (union |, intersection &, difference -, symmetric difference ^). Ordering
// comparisons stay explicit TypeErrors.

func (e *emitter) emitSetSupport(m containerMessages) {
	open := e.str("{")
	close := e.str("}")
	comma := e.str(", ")
	emptyRepr := e.str("set()")

	fmt.Fprintf(&e.out, `define internal i64 @scute_set_new(i64 %%cap) {
entry:
  %%words = add i64 %%cap, 3
  %%ptr = call ptr @scute_alloc_words(i64 %%words)
  store i64 %d, ptr %%ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  store i64 0, ptr %%lenp
  %%capp = getelementptr i64, ptr %%ptr, i64 2
  store i64 %%cap, ptr %%capp
  %%addr = ptrtoint ptr %%ptr to i64
  ret i64 %%addr
}

define internal i64 @scute_set_find(i64 %%set, i64 %%value) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%set)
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
  %%offset = add i64 %%i, 3
  %%ep = getelementptr i64, ptr %%ptr, i64 %%offset
  %%stored = load i64, ptr %%ep
  %%same = call i64 @scute_equal_value(i64 %%stored, i64 %%value)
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

; scute_set_put adds one element and returns the live tagged pointer. Adding an
; element that already compares equal is a no-op.
define internal i64 @scute_set_put(i64 %%set, i64 %%value) {
entry:
  call void @scute_check_hashable(i64 %%value)
  %%resolved = call i64 @scute_resolve_boxed(i64 %%set)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%index = call i64 @scute_set_find(i64 %%resolved, i64 %%value)
  %%present = icmp sge i64 %%index, 0
  br i1 %%present, label %%done, label %%append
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
  %%words = add i64 %%newcap, 3
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  %%copycount = add i64 %%len, 3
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
  %%offset = add i64 %%count, 3
  %%ep = getelementptr i64, ptr %%target, i64 %%offset
  store i64 %%value, ptr %%ep
  %%tlenp = getelementptr i64, ptr %%target, i64 1
  %%nextcount = add i64 %%count, 1
  store i64 %%nextcount, ptr %%tlenp
  ret i64 %%result
done:
  ret i64 %%resolved
}

; scute_set_add is the accumulator form used by set comprehensions and the
; set(iterable) builtin; the cell is a stack slot owned by the caller.
define internal void @scute_set_add(ptr %%cell, i64 %%value) {
entry:
  %%current = load i64, ptr %%cell
  %%next = call i64 @scute_set_put(i64 %%current, i64 %%value)
  store i64 %%next, ptr %%cell
  ret void
}

define internal i64 @scute_set_contains(i64 %%set, i64 %%needle) {
entry:
  call void @scute_check_hashable(i64 %%needle)
  %%resolved = call i64 @scute_resolve_boxed(i64 %%set)
  %%index = call i64 @scute_set_find(i64 %%resolved, i64 %%needle)
  %%found = icmp sge i64 %%index, 0
  %%raw = zext i1 %%found to i64
  ret i64 %%raw
}

define internal i64 @scute_set_equal(i64 %%a, i64 %%b, i64 %%depth) {
entry:
  %%deep = icmp sge i64 %%depth, %d
  br i1 %%deep, label %%set_deep, label %%set_body
set_deep:
  call void @scute_rt_error(ptr %s)
  unreachable
set_body:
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
  %%i = phi i64 [ 0, %%set_body ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%alen
  br i1 %%done, label %%true, label %%body
body:
  %%offset = add i64 %%i, 3
  %%ep = getelementptr i64, ptr %%ap, i64 %%offset
  %%elem = load i64, ptr %%ep
  %%j = call i64 @scute_set_find(i64 %%rb, i64 %%elem)
  %%missing = icmp slt i64 %%j, 0
  br i1 %%missing, label %%false, label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
true:
  ret i64 1
false:
  ret i64 0
}

define internal i64 @scute_set_copy(i64 %%set) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%set)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%words = add i64 %%len, 3
  %%newptr = call ptr @scute_alloc_words(i64 %%words)
  call void @scute_copy_words(ptr %%newptr, ptr %%ptr, i64 %%words)
  %%newlenp = getelementptr i64, ptr %%newptr, i64 1
  store i64 %%len, ptr %%newlenp
  %%newcapp = getelementptr i64, ptr %%newptr, i64 2
  store i64 %%len, ptr %%newcapp
  %%newaddr = ptrtoint ptr %%newptr to i64
  ret i64 %%newaddr
}

define internal void @scute_set_add_all(ptr %%cell, i64 %%source) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%source)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%exit, label %%body
body:
  %%offset = add i64 %%i, 3
  %%ep = getelementptr i64, ptr %%ptr, i64 %%offset
  %%elem = load i64, ptr %%ep
  call void @scute_set_add(ptr %%cell, i64 %%elem)
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}

; scute_set_filter adds the elements of source that are (mode 1) or are not
; (mode 0) in other to the accumulator cell.
define internal void @scute_set_filter(ptr %%cell, i64 %%source, i64 %%other, i64 %%mode) {
entry:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%source)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%exit, label %%body
body:
  %%offset = add i64 %%i, 3
  %%ep = getelementptr i64, ptr %%ptr, i64 %%offset
  %%elem = load i64, ptr %%ep
  %%j = call i64 @scute_set_find(i64 %%other, i64 %%elem)
  %%found = icmp sge i64 %%j, 0
  %%missing = xor i1 %%found, true
  %%want_present = icmp eq i64 %%mode, 1
  %%take = select i1 %%want_present, i1 %%found, i1 %%missing
  br i1 %%take, label %%add, label %%next
add:
  call void @scute_set_add(ptr %%cell, i64 %%elem)
  br label %%next
next:
  %%inext = add i64 %%i, 1
  br label %%loop
exit:
  ret void
}

; scute_set_binary maps the IR binary operators onto set algebra: 9 |, 11 &,
; 1 -, 10 ^. The caller has already checked that both operands are sets.
define internal i64 @scute_set_binary(i64 %%op, i64 %%a, i64 %%b) {
entry:
  %%cell = alloca i64
  %%is_union = icmp eq i64 %%op, 9
  br i1 %%is_union, label %%union, label %%check_inter
check_inter:
  %%is_inter = icmp eq i64 %%op, 11
  br i1 %%is_inter, label %%inter, label %%check_diff
check_diff:
  %%is_diff = icmp eq i64 %%op, 1
  br i1 %%is_diff, label %%diff, label %%sym
union:
  %%copy = call i64 @scute_set_copy(i64 %%a)
  store i64 %%copy, ptr %%cell
  call void @scute_set_add_all(ptr %%cell, i64 %%b)
  br label %%finish
inter:
  %%empty_inter = call i64 @scute_set_new(i64 0)
  store i64 %%empty_inter, ptr %%cell
  call void @scute_set_filter(ptr %%cell, i64 %%a, i64 %%b, i64 1)
  br label %%finish
diff:
  %%empty_diff = call i64 @scute_set_new(i64 0)
  store i64 %%empty_diff, ptr %%cell
  call void @scute_set_filter(ptr %%cell, i64 %%a, i64 %%b, i64 0)
  br label %%finish
sym:
  %%empty_sym = call i64 @scute_set_new(i64 0)
  store i64 %%empty_sym, ptr %%cell
  call void @scute_set_filter(ptr %%cell, i64 %%a, i64 %%b, i64 0)
  call void @scute_set_filter(ptr %%cell, i64 %%b, i64 %%a, i64 0)
  br label %%finish
finish:
  %%result = load i64, ptr %%cell
  ret i64 %%result
}

define internal i64 @scute_set_from_iterable(i64 %%iterable) {
entry:
  %%cell = alloca i64
  %%empty = call i64 @scute_set_new(i64 0)
  store i64 %%empty, ptr %%cell
  %%iter = call i64 @scute_get_iter(i64 %%iterable)
  br label %%loop
loop:
  %%pair = call { i64, i64 } @scute_iter_next(i64 %%iter)
  %%elem = extractvalue { i64, i64 } %%pair, 0
  %%done = extractvalue { i64, i64 } %%pair, 1
  %%stop = icmp ne i64 %%done, 0
  br i1 %%stop, label %%finish, label %%body
body:
  call void @scute_set_add(ptr %%cell, i64 %%elem)
  br label %%loop
finish:
  %%result = load i64, ptr %%cell
  ret i64 %%result
}

define internal i64 @scute_repr_set(i64 %%value, ptr %%buf, i64 %%pos, i64 %%depth) {
entry:
  %%deep = icmp sge i64 %%depth, %d
  br i1 %%deep, label %%deep_error, label %%body
body:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%lenp = getelementptr i64, ptr %%ptr, i64 1
  %%len = load i64, ptr %%lenp
  %%empty = icmp eq i64 %%len, 0
  br i1 %%empty, label %%empty_set, label %%nonempty
empty_set:
  %%emptypos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)
  ret i64 %%emptypos
nonempty:
  %%openpos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%pos)
  %%childdepth = add i64 %%depth, 1
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%nonempty ], [ %%inext, %%next ]
  %%p = phi i64 [ %%openpos, %%nonempty ], [ %%pnext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%closing, label %%elem
elem:
  %%need_sep = icmp sgt i64 %%i, 0
  br i1 %%need_sep, label %%sep, label %%write_elem
sep:
  %%seppos = call i64 @scute_repr_cstr(ptr %s, ptr %%buf, i64 %%p)
  br label %%write_elem
write_elem:
  %%elemp = phi i64 [ %%p, %%elem ], [ %%seppos, %%sep ]
  %%offset = add i64 %%i, 3
  %%ep = getelementptr i64, ptr %%ptr, i64 %%offset
  %%value2 = load i64, ptr %%ep
  %%pnext = call i64 @scute_repr_into(i64 %%value2, i64 1, ptr %%buf, i64 %%elemp, i64 %%childdepth)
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

`, containerKindSet,
		containerKindMoved,
		containerDepthLimit, m.orderRecursion,
		containerDepthLimit, emptyRepr, open, comma, close, m.recursion)
}
