package native

import "fmt"

// String runtime support emitted as target-independent LLVM IR.
//
// A string is tag 4 and points at a NUL-terminated UTF-8 byte buffer. Literals
// live in the module constant pool; every string produced at run time
// (concatenation, repetition, f-strings, str()/repr()/ascii()) is copied into
// the general container allocator and never freed, exactly like every other
// heap object. The allocator raises MemoryError when a mapping fails, so a
// failed allocation can never corrupt memory or return a truncated string.
//
// Byte length and code-point length are distinct: scute_cstr_bytes counts the
// bytes an allocation needs, while scute_utf8_len counts code points, which is
// what len() and indexing use.

func (e *emitter) emitStringSupport(m containerMessages) {
	fmt.Fprintf(&e.out, `define internal i64 @scute_is_space(i8 %%ch) {
entry:
  %%raw = zext i8 %%ch to i64
  %%space = icmp eq i64 %%raw, 32
  %%tab = icmp eq i64 %%raw, 9
  %%lf = icmp eq i64 %%raw, 10
  %%vt = icmp eq i64 %%raw, 11
  %%ff = icmp eq i64 %%raw, 12
  %%cr = icmp eq i64 %%raw, 13
  %%a = or i1 %%space, %%tab
  %%b = or i1 %%lf, %%vt
  %%c = or i1 %%ff, %%cr
  %%d = or i1 %%a, %%b
  %%e = or i1 %%d, %%c
  %%result = zext i1 %%e to i64
  ret i64 %%result
}

define internal i64 @scute_cstr_bytes(ptr %%text) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%next, %%body ]
  %%p = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%p
  %%done = icmp eq i8 %%ch, 0
  br i1 %%done, label %%exit, label %%body
body:
  %%next = add i64 %%i, 1
  br label %%loop
exit:
  ret i64 %%i
}

define internal i64 @scute_str_copy(ptr %%text, i64 %%bytes) {
entry:
  %%total = add i64 %%bytes, 1
  %%buf = call ptr @scute_alloc(i64 %%total)
  call void @scute_copy_bytes(ptr %%buf, ptr %%text, i64 %%bytes)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%bytes
  store i8 0, ptr %%nulp
  %%addr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%addr, 4
  ret i64 %%tagged
}

define internal i64 @scute_str_concat(i64 %%a, i64 %%b) {
entry:
  %%apaddr = and i64 %%a, -8
  %%ap = inttoptr i64 %%apaddr to ptr
  %%bpaddr = and i64 %%b, -8
  %%bp = inttoptr i64 %%bpaddr to ptr
  %%alen = call i64 @scute_cstr_bytes(ptr %%ap)
  %%blen = call i64 @scute_cstr_bytes(ptr %%bp)
  %%total = add i64 %%alen, %%blen
  %%bytes = add i64 %%total, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  call void @scute_copy_bytes(ptr %%buf, ptr %%ap, i64 %%alen)
  %%tail = getelementptr i8, ptr %%buf, i64 %%alen
  call void @scute_copy_bytes(ptr %%tail, ptr %%bp, i64 %%blen)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%total
  store i8 0, ptr %%nulp
  %%addr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%addr, 4
  ret i64 %%tagged
}

define internal void @scute_str_fill(ptr %%dst, ptr %%src, i64 %%len, i64 %%count) {
entry:
  br label %%loop
loop:
  %%k = phi i64 [ 0, %%entry ], [ %%knext, %%body ]
  %%done = icmp sge i64 %%k, %%count
  br i1 %%done, label %%exit, label %%body
body:
  %%offset = mul i64 %%k, %%len
  %%dp = getelementptr i8, ptr %%dst, i64 %%offset
  call void @scute_copy_bytes(ptr %%dp, ptr %%src, i64 %%len)
  %%knext = add i64 %%k, 1
  br label %%loop
exit:
  ret void
}

define internal i64 @scute_str_repeat(i64 %%value, i64 %%count) {
entry:
  %%ctag = and i64 %%count, 7
  %%count_int = icmp eq i64 %%ctag, 1
  %%count_bool = icmp eq i64 %%ctag, 2
  %%count_ok = or i1 %%count_int, %%count_bool
  br i1 %%count_ok, label %%convert, label %%bad_count
convert:
  %%raw = ashr i64 %%count, 3
  %%ptraddr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = call i64 @scute_cstr_bytes(ptr %%ptr)
  %%nonpositive = icmp sle i64 %%raw, 0
  %%empty_len = icmp eq i64 %%len, 0
  %%empty = or i1 %%nonpositive, %%empty_len
  br i1 %%empty, label %%make_empty, label %%check_size
check_size:
  %%too_many = icmp sgt i64 %%raw, 1073741824
  br i1 %%too_many, label %%too_large, label %%multiply
multiply:
  %%total = mul i64 %%len, %%raw
  %%quotient = sdiv i64 %%total, %%raw
  %%bad_mul = icmp ne i64 %%quotient, %%len
  br i1 %%bad_mul, label %%too_large, label %%make
make:
  %%bytes = add i64 %%total, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  call void @scute_str_fill(ptr %%buf, ptr %%ptr, i64 %%len, i64 %%raw)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%total
  store i8 0, ptr %%nulp
  %%addr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%addr, 4
  ret i64 %%tagged
make_empty:
  %%eptr = call ptr @scute_alloc(i64 1)
  store i8 0, ptr %%eptr
  %%eaddr = ptrtoint ptr %%eptr to i64
  %%etagged = or i64 %%eaddr, 4
  ret i64 %%etagged
bad_count:
  call void @scute_rt_error(ptr %s)
  unreachable
too_large:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_str_value(i64 %%value, i64 %%quoted) {
entry:
  %%pos = call i64 @scute_repr_into(i64 %%value, i64 %%quoted, ptr @.scute_repr_buf, i64 0, i64 0)
  %%np = getelementptr [%d x i8], ptr @.scute_repr_buf, i64 0, i64 %%pos
  store i8 0, ptr %%np
  %%base = getelementptr [%d x i8], ptr @.scute_repr_buf, i64 0, i64 0
  %%result = call i64 @scute_str_copy(ptr %%base, i64 %%pos)
  ret i64 %%result
}

define internal i64 @scute_ascii_putc(ptr %%dst, i64 %%pos, i8 %%ch) {
entry:
  %%next = add i64 %%pos, 1
  %%isnull = icmp eq ptr %%dst, null
  br i1 %%isnull, label %%skip, label %%store
store:
  %%p = getelementptr i8, ptr %%dst, i64 %%pos
  store i8 %%ch, ptr %%p
  ret i64 %%next
skip:
  ret i64 %%next
}

define internal i64 @scute_ascii_hex(ptr %%dst, i64 %%pos, i64 %%value, i64 %%digits) {
entry:
  %%last = sub i64 %%digits, 1
  %%shift0 = mul i64 %%last, 4
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%body ]
  %%p = phi i64 [ %%pos, %%entry ], [ %%pnext, %%body ]
  %%s = phi i64 [ %%shift0, %%entry ], [ %%snext, %%body ]
  %%done = icmp eq i64 %%i, %%digits
  br i1 %%done, label %%exit, label %%body
body:
  %%shifted = lshr i64 %%value, %%s
  %%digit = and i64 %%shifted, 15
  %%hp = getelementptr [17 x i8], ptr @.scute_hex, i64 0, i64 %%digit
  %%hc = load i8, ptr %%hp
  %%pnext = call i64 @scute_ascii_putc(ptr %%dst, i64 %%p, i8 %%hc)
  %%inext = add i64 %%i, 1
  %%snext = sub i64 %%s, 4
  br label %%loop
exit:
  ret i64 %%p
}

define internal i64 @scute_ascii_escape(ptr %%src, ptr %%dst, i64 %%pos) {
entry:
  br label %%loop
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%advance ]
  %%p = phi i64 [ %%pos, %%entry ], [ %%pnext, %%advance ]
  %%sp = getelementptr i8, ptr %%src, i64 %%i
  %%ch = load i8, ptr %%sp
  %%end = icmp eq i8 %%ch, 0
  br i1 %%end, label %%exit, label %%body
body:
  %%raw = zext i8 %%ch to i64
  %%ascii = icmp ult i64 %%raw, 128
  br i1 %%ascii, label %%plain, label %%codepoint
plain:
  %%pp = call i64 @scute_ascii_putc(ptr %%dst, i64 %%p, i8 %%ch)
  br label %%advance
codepoint:
  %%width = call i64 @scute_utf8_width(i8 %%ch)
  %%off1 = add i64 %%i, 1
  %%p1 = getelementptr i8, ptr %%src, i64 %%off1
  %%c1 = load i8, ptr %%p1
  %%c1raw = zext i8 %%c1 to i64
  %%c1v = and i64 %%c1raw, 63
  %%is_two = icmp eq i64 %%width, 2
  br i1 %%is_two, label %%decode_two, label %%decode_wide
decode_two:
  %%lead2 = and i64 %%raw, 31
  %%high2 = shl i64 %%lead2, 6
  %%cp2 = or i64 %%high2, %%c1v
  br label %%emit
decode_wide:
  %%off2 = add i64 %%i, 2
  %%p2 = getelementptr i8, ptr %%src, i64 %%off2
  %%c2 = load i8, ptr %%p2
  %%c2raw = zext i8 %%c2 to i64
  %%c2v = and i64 %%c2raw, 63
  %%is_three = icmp eq i64 %%width, 3
  br i1 %%is_three, label %%decode_three, label %%decode_four
decode_three:
  %%lead3 = and i64 %%raw, 15
  %%high3 = shl i64 %%lead3, 12
  %%mid3 = shl i64 %%c1v, 6
  %%low3 = or i64 %%mid3, %%c2v
  %%cp3 = or i64 %%high3, %%low3
  br label %%emit
decode_four:
  %%off3 = add i64 %%i, 3
  %%p3 = getelementptr i8, ptr %%src, i64 %%off3
  %%c3 = load i8, ptr %%p3
  %%c3raw = zext i8 %%c3 to i64
  %%c3v = and i64 %%c3raw, 63
  %%lead4 = and i64 %%raw, 7
  %%high4 = shl i64 %%lead4, 18
  %%mid4a = shl i64 %%c1v, 12
  %%mid4b = shl i64 %%c2v, 6
  %%mid4 = or i64 %%mid4a, %%mid4b
  %%low4 = or i64 %%mid4, %%c3v
  %%cp4 = or i64 %%high4, %%low4
  br label %%emit
emit:
  %%cp = phi i64 [ %%cp2, %%decode_two ], [ %%cp3, %%decode_three ], [ %%cp4, %%decode_four ]
  %%is_byte = icmp ult i64 %%cp, 256
  br i1 %%is_byte, label %%escape_byte, label %%check_word
check_word:
  %%is_word = icmp ult i64 %%cp, 65536
  br i1 %%is_word, label %%escape_word, label %%escape_wide
escape_byte:
  %%b1 = call i64 @scute_ascii_putc(ptr %%dst, i64 %%p, i8 92)
  %%b2 = call i64 @scute_ascii_putc(ptr %%dst, i64 %%b1, i8 120)
  %%bpos = call i64 @scute_ascii_hex(ptr %%dst, i64 %%b2, i64 %%cp, i64 2)
  br label %%advance
escape_word:
  %%w1 = call i64 @scute_ascii_putc(ptr %%dst, i64 %%p, i8 92)
  %%w2 = call i64 @scute_ascii_putc(ptr %%dst, i64 %%w1, i8 117)
  %%wpos = call i64 @scute_ascii_hex(ptr %%dst, i64 %%w2, i64 %%cp, i64 4)
  br label %%advance
escape_wide:
  %%l1 = call i64 @scute_ascii_putc(ptr %%dst, i64 %%p, i8 92)
  %%l2 = call i64 @scute_ascii_putc(ptr %%dst, i64 %%l1, i8 85)
  %%lpos = call i64 @scute_ascii_hex(ptr %%dst, i64 %%l2, i64 %%cp, i64 8)
  br label %%advance
advance:
  %%pnext = phi i64 [ %%pp, %%plain ], [ %%bpos, %%escape_byte ], [ %%wpos, %%escape_word ], [ %%lpos, %%escape_wide ]
  %%step = phi i64 [ 1, %%plain ], [ %%width, %%escape_byte ], [ %%width, %%escape_word ], [ %%width, %%escape_wide ]
  %%inext = add i64 %%i, %%step
  br label %%loop
exit:
  ret i64 %%p
}

define internal i64 @scute_ascii_value(i64 %%value) {
entry:
  %%pos = call i64 @scute_repr_into(i64 %%value, i64 1, ptr @.scute_repr_buf, i64 0, i64 0)
  %%np = getelementptr [%d x i8], ptr @.scute_repr_buf, i64 0, i64 %%pos
  store i8 0, ptr %%np
  %%base = getelementptr [%d x i8], ptr @.scute_repr_buf, i64 0, i64 0
  %%len = call i64 @scute_ascii_escape(ptr %%base, ptr null, i64 0)
  %%bytes = add i64 %%len, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  %%written = call i64 @scute_ascii_escape(ptr %%base, ptr %%buf, i64 0)
  %%nulp = getelementptr i8, ptr %%buf, i64 %%len
  store i8 0, ptr %%nulp
  %%addr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%addr, 4
  ret i64 %%tagged
}

define internal void @scute_format_check(i64 %%spec) {
entry:
  %%tag = and i64 %%spec, 7
  %%is_str = icmp eq i64 %%tag, 4
  br i1 %%is_str, label %%check, label %%bad
check:
  %%addr = and i64 %%spec, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%ch = load i8, ptr %%ptr
  %%empty = icmp eq i8 %%ch, 0
  br i1 %%empty, label %%ok, label %%bad
ok:
  ret void
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, m.repeatCount, m.repeatTooLarge, containerReprBytes, containerReprBytes,
		containerReprBytes, containerReprBytes, m.formatSpec)
}
