package native

import "fmt"

// Shared string-method primitives emitted as target-independent LLVM IR.
//
// These are byte-level building blocks used by split, join, replace, find,
// count, startswith and endswith. They never inspect the tagged value, only the
// NUL-terminated buffers the callers extract, so index and count semantics stay
// in the method helpers where Unicode code points are relevant.

func (e *emitter) emitStrMethodPrimitives() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_str_byte_range(ptr %%text, i64 %%start, i64 %%stop) {
entry:
  %%n = sub i64 %%stop, %%start
  %%bytes = add i64 %%n, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  %%src = getelementptr i8, ptr %%text, i64 %%start
  call void @scute_copy_bytes(ptr %%buf, ptr %%src, i64 %%n)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%n
  store i8 0, ptr %%nulp
  %%addr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%addr, 4
  ret i64 %%tagged
}

define internal i64 @scute_utf8_count(ptr %%text, i64 %%bytes) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%count = phi i64 [ 0, %%entry ], [ %%count_next, %%body ]
  %%done = icmp sge i64 %%i, %%bytes
  br i1 %%done, label %%exit, label %%body
body:
  %%p = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%p
  %%raw = zext i8 %%ch to i64
  %%masked = and i64 %%raw, 192
  %%continuation = icmp eq i64 %%masked, 128
  %%inc = select i1 %%continuation, i64 0, i64 1
  %%count_next = add i64 %%count, %%inc
  %%inext = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%count
}

define internal i64 @scute_str_find_from(ptr %%hay, ptr %%needle, i64 %%from) {
entry:
  %%hlen = call i64 @scute_cstr_bytes(ptr %%hay)
  %%nlen = call i64 @scute_cstr_bytes(ptr %%needle)
  %%nempty = icmp eq i64 %%nlen, 0
  br i1 %%nempty, label %%hit_from, label %%outer
hit_from:
  ret i64 %%from
outer:
  %%i = phi i64 [ %%from, %%entry ], [ %%inext, %%next ]
  %%limit = sub i64 %%hlen, %%nlen
  %%toofar = icmp sgt i64 %%i, %%limit
  br i1 %%toofar, label %%miss, label %%try
try:
  %%j = phi i64 [ 0, %%outer ], [ %%jnext, %%matched ]
  %%jdone = icmp eq i64 %%j, %%nlen
  br i1 %%jdone, label %%hit, label %%compare
compare:
  %%total = add i64 %%i, %%j
  %%hp = getelementptr i8, ptr %%hay, i64 %%total
  %%hc = load i8, ptr %%hp
  %%np = getelementptr i8, ptr %%needle, i64 %%j
  %%nc = load i8, ptr %%np
  %%same = icmp eq i8 %%hc, %%nc
  br i1 %%same, label %%matched, label %%next
matched:
  %%jnext = add i64 %%j, 1
  br label %%try
next:
  %%inext = add i64 %%i, 1
  br label %%outer
hit:
  ret i64 %%i
miss:
  ret i64 -1
}

define internal i64 @scute_str_match_at(ptr %%hay, ptr %%needle, i64 %%off) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%np = getelementptr i8, ptr %%needle, i64 %%i
  %%nc = load i8, ptr %%np
  %%end = icmp eq i8 %%nc, 0
  br i1 %%end, label %%yes, label %%body
body:
  %%total = add i64 %%off, %%i
  %%hp = getelementptr i8, ptr %%hay, i64 %%total
  %%hc = load i8, ptr %%hp
  %%same = icmp eq i8 %%hc, %%nc
  br i1 %%same, label %%next, label %%no
next:
  %%inext = add i64 %%i, 1
  br label %%loop
yes:
  ret i64 1
no:
  ret i64 0
}

`)
}
