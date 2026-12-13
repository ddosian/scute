package native

import "fmt"

// String built-in methods emitted as target-independent LLVM IR.
//
// A string is tag 4 and points at a NUL-terminated UTF-8 buffer. Indices and
// counts use Unicode code points, like len() and indexing; split, replace and
// search scan bytes but cut only on complete separators, so they agree with the
// code-point helpers for well-formed UTF-8.
//
// upper() and lower() implement ASCII case mapping only. A string containing a
// non-ASCII byte raises an explicit NotImplementedError instead of silently
// leaving the character unchanged. strip() without arguments removes the same
// ASCII whitespace scute_is_space recognises and refuses a chars argument at
// compile time because the method spec allows no arguments.

func (e *emitter) emitStrMethodSupport() {
	e.emitStrMethodPrimitives()
	asciiCase := e.str("NotImplementedError: case mapping is supported only for ASCII strings")
	emptySeparator := e.str("ValueError: empty separator")
	splitType := e.str("TypeError: split() separator must be a string")
	joinType := e.str("TypeError: join() argument must be an iterable of strings")
	edgeType := e.str("TypeError: startswith()/endswith() argument must be a string")
	replaceType := e.str("TypeError: replace() arguments must be strings")
	replaceEmpty := e.str("ValueError: replace() requires a non-empty old string")
	findType := e.str("TypeError: find() argument must be a string")
	countType := e.str("TypeError: count() argument must be a string")

	fmt.Fprintf(&e.out, `define internal i64 @scute_m_str_upper(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  br label %%check
check:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%check_next ]
  %%p = getelementptr i8, ptr %%ptr, i64 %%i
  %%ch = load i8, ptr %%p
  %%end = icmp eq i8 %%ch, 0
  br i1 %%end, label %%scan_done, label %%check_body
check_body:
  %%raw = zext i8 %%ch to i64
  %%ascii = icmp ult i64 %%raw, 128
  br i1 %%ascii, label %%check_next, label %%non_ascii
check_next:
  %%inext = add i64 %%i, 1
  br label %%check
non_ascii:
  call void @scute_rt_error(ptr %s)
  unreachable
scan_done:
  %%bytes = call i64 @scute_cstr_bytes(ptr %%ptr)
  %%bytes1 = add i64 %%bytes, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes1)
  br label %%map
map:
  %%j = phi i64 [ 0, %%scan_done ], [ %%jnext, %%map_body ]
  %%done = icmp sge i64 %%j, %%bytes
  br i1 %%done, label %%finish, label %%map_body
map_body:
  %%mp = getelementptr i8, ptr %%ptr, i64 %%j
  %%mc = load i8, ptr %%mp
  %%mraw = zext i8 %%mc to i64
  %%lower_a = icmp uge i64 %%mraw, 97
  %%lower_z = icmp ule i64 %%mraw, 122
  %%is_lower = and i1 %%lower_a, %%lower_z
  %%sub = sub i64 %%mraw, 32
  %%shorter = select i1 %%is_lower, i64 %%sub, i64 %%mraw
  %%outch = trunc i64 %%shorter to i8
  %%dp = getelementptr i8, ptr %%buf, i64 %%j
  store i8 %%outch, ptr %%dp
  %%jnext = add i64 %%j, 1
  br label %%map
finish:
  %%nulp = getelementptr i8, ptr %%buf, i64 %%bytes
  store i8 0, ptr %%nulp
  %%baddr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%baddr, 4
  ret i64 %%tagged
}

define internal i64 @scute_m_str_lower(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  br label %%check
check:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%check_next ]
  %%p = getelementptr i8, ptr %%ptr, i64 %%i
  %%ch = load i8, ptr %%p
  %%end = icmp eq i8 %%ch, 0
  br i1 %%end, label %%scan_done, label %%check_body
check_body:
  %%raw = zext i8 %%ch to i64
  %%ascii = icmp ult i64 %%raw, 128
  br i1 %%ascii, label %%check_next, label %%non_ascii
check_next:
  %%inext = add i64 %%i, 1
  br label %%check
non_ascii:
  call void @scute_rt_error(ptr %s)
  unreachable
scan_done:
  %%bytes = call i64 @scute_cstr_bytes(ptr %%ptr)
  %%bytes1 = add i64 %%bytes, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes1)
  br label %%map
map:
  %%j = phi i64 [ 0, %%scan_done ], [ %%jnext, %%map_body ]
  %%done = icmp sge i64 %%j, %%bytes
  br i1 %%done, label %%finish, label %%map_body
map_body:
  %%mp = getelementptr i8, ptr %%ptr, i64 %%j
  %%mc = load i8, ptr %%mp
  %%mraw = zext i8 %%mc to i64
  %%upper_a = icmp uge i64 %%mraw, 65
  %%upper_z = icmp ule i64 %%mraw, 90
  %%is_upper = and i1 %%upper_a, %%upper_z
  %%add = add i64 %%mraw, 32
  %%taller = select i1 %%is_upper, i64 %%add, i64 %%mraw
  %%outch = trunc i64 %%taller to i8
  %%dp = getelementptr i8, ptr %%buf, i64 %%j
  store i8 %%outch, ptr %%dp
  %%jnext = add i64 %%j, 1
  br label %%map
finish:
  %%nulp = getelementptr i8, ptr %%buf, i64 %%bytes
  store i8 0, ptr %%nulp
  %%baddr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%baddr, 4
  ret i64 %%tagged
}

define internal i64 @scute_m_str_strip(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = call i64 @scute_cstr_bytes(ptr %%ptr)
  br label %%lead
lead:
  %%s = phi i64 [ 0, %%entry ], [ %%sn, %%lead_body ]
  %%at_end = icmp sge i64 %%s, %%len
  br i1 %%at_end, label %%lead_done, label %%lead_check
lead_check:
  %%sp = getelementptr i8, ptr %%ptr, i64 %%s
  %%sch = load i8, ptr %%sp
  %%isspace = call i64 @scute_is_space(i8 %%sch)
  %%is_space = icmp ne i64 %%isspace, 0
  br i1 %%is_space, label %%lead_body, label %%lead_done
lead_body:
  %%sn = add i64 %%s, 1
  br label %%lead
lead_done:
  br label %%trail
trail:
  %%e = phi i64 [ %%len, %%lead_done ], [ %%en, %%trail_body ]
  %%empty = icmp sle i64 %%e, %%s
  br i1 %%empty, label %%trail_done, label %%trail_check
trail_check:
  %%off = sub i64 %%e, 1
  %%tp = getelementptr i8, ptr %%ptr, i64 %%off
  %%tch = load i8, ptr %%tp
  %%tspace = call i64 @scute_is_space(i8 %%tch)
  %%is_tspace = icmp ne i64 %%tspace, 0
  br i1 %%is_tspace, label %%trail_body, label %%trail_done
trail_body:
  %%en = sub i64 %%e, 1
  br label %%trail
trail_done:
  %%piece = call i64 @scute_str_byte_range(ptr %%ptr, i64 %%s, i64 %%e)
  ret i64 %%piece
}

define internal i64 @scute_m_str_split(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%addr = and i64 %%recv, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%sep_none = icmp eq i64 %%a0, 3
  %%no_argc = icmp eq i64 %%argc, 0
  %%whitespace = or i1 %%no_argc, %%sep_none
  br i1 %%whitespace, label %%ws, label %%sep_path
ws:
  %%wlen = call i64 @scute_cstr_bytes(ptr %%ptr)
  %%wcell = alloca i64
  %%wempty = call i64 @scute_list_new(i64 0)
  store i64 %%wempty, ptr %%wcell
  br label %%ws_skip
ws_skip:
  %%i = phi i64 [ 0, %%ws ], [ %%i_n, %%ws_skip_body ], [ %%i_a, %%ws_emit ]
  %%bounds = icmp sge i64 %%i, %%wlen
  br i1 %%bounds, label %%ws_done, label %%ws_check
ws_check:
  %%cp = getelementptr i8, ptr %%ptr, i64 %%i
  %%ch = load i8, ptr %%cp
  %%isspace = call i64 @scute_is_space(i8 %%ch)
  %%is_space = icmp ne i64 %%isspace, 0
  br i1 %%is_space, label %%ws_skip_body, label %%ws_word
ws_skip_body:
  %%i_n = add i64 %%i, 1
  br label %%ws_skip
ws_word:
  br label %%ws_word_loop
ws_word_loop:
  %%j = phi i64 [ %%i, %%ws_word ], [ %%j_n, %%ws_word_body ]
  %%jbound = icmp sge i64 %%j, %%wlen
  br i1 %%jbound, label %%ws_emit, label %%ws_word_check
ws_word_check:
  %%wp = getelementptr i8, ptr %%ptr, i64 %%j
  %%wch = load i8, ptr %%wp
  %%wspace = call i64 @scute_is_space(i8 %%wch)
  %%is_wspace = icmp ne i64 %%wspace, 0
  br i1 %%is_wspace, label %%ws_emit, label %%ws_word_body
ws_word_body:
  %%j_n = add i64 %%j, 1
  br label %%ws_word_loop
ws_emit:
  %%stop = phi i64 [ %%wlen, %%ws_word_loop ], [ %%j, %%ws_word_check ]
  %%wpiece = call i64 @scute_str_byte_range(ptr %%ptr, i64 %%i, i64 %%stop)
  call void @scute_list_append(ptr %%wcell, i64 %%wpiece)
  %%i_a = add i64 %%stop, 1
  br label %%ws_skip
ws_done:
  %%wresult = load i64, ptr %%wcell
  ret i64 %%wresult
sep_path:
  %%septag = and i64 %%a0, 7
  %%sep_is_str = icmp eq i64 %%septag, 4
  br i1 %%sep_is_str, label %%sep_ok, label %%sep_bad
sep_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
sep_ok:
  %%sepaddr = and i64 %%a0, -8
  %%sepptr = inttoptr i64 %%sepaddr to ptr
  %%seplen = call i64 @scute_cstr_bytes(ptr %%sepptr)
  %%sep_zero = icmp eq i64 %%seplen, 0
  br i1 %%sep_zero, label %%sep_zero_bad, label %%sep_do
sep_zero_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
sep_do:
  %%slen = call i64 @scute_cstr_bytes(ptr %%ptr)
  %%scell = alloca i64
  %%sempty = call i64 @scute_list_new(i64 0)
  store i64 %%sempty, ptr %%scell
  br label %%sep_scan
sep_scan:
  %%start = phi i64 [ 0, %%sep_do ], [ %%start_next, %%sep_next ]
  %%pos = call i64 @scute_str_find_from(ptr %%ptr, ptr %%sepptr, i64 %%start)
  %%nomore = icmp slt i64 %%pos, 0
  br i1 %%nomore, label %%sep_tail, label %%sep_hit
sep_hit:
  %%spiece = call i64 @scute_str_byte_range(ptr %%ptr, i64 %%start, i64 %%pos)
  call void @scute_list_append(ptr %%scell, i64 %%spiece)
  %%start_next = add i64 %%pos, %%seplen
  br label %%sep_next
sep_next:
  br label %%sep_scan
sep_tail:
  %%stail = call i64 @scute_str_byte_range(ptr %%ptr, i64 %%start, i64 %%slen)
  call void @scute_list_append(ptr %%scell, i64 %%stail)
  %%sresult = load i64, ptr %%scell
  ret i64 %%sresult
}

define internal i64 @scute_m_str_join(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%addr = and i64 %%recv, -8
  %%sep = inttoptr i64 %%addr to ptr
  %%items = call i64 @scute_list_from_iterable(i64 %%a0)
  %%iaddr = and i64 %%items, -8
  %%iptr = inttoptr i64 %%iaddr to ptr
  %%len = load i64, ptr %%iptr
  br label %%measure
measure:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%measure_next ]
  %%total = phi i64 [ 0, %%entry ], [ %%total_next, %%measure_next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%sized, label %%measure_body
measure_body:
  %%eoff = add i64 %%i, 2
  %%ep = getelementptr i64, ptr %%iptr, i64 %%eoff
  %%elem = load i64, ptr %%ep
  %%etag = and i64 %%elem, 7
  %%elem_is_str = icmp eq i64 %%etag, 4
  br i1 %%elem_is_str, label %%measure_count, label %%bad_elem
bad_elem:
  call void @scute_rt_error(ptr %s)
  unreachable
measure_count:
  %%eaddr = and i64 %%elem, -8
  %%eptr = inttoptr i64 %%eaddr to ptr
  %%n = call i64 @scute_cstr_bytes(ptr %%eptr)
  %%total_next = add i64 %%total, %%n
  %%inext = add i64 %%i, 1
  br label %%measure_next
measure_next:
  br label %%measure
sized:
  %%seplen = call i64 @scute_cstr_bytes(ptr %%sep)
  %%zero = icmp eq i64 %%len, 0
  br i1 %%zero, label %%make_empty, label %%add_seps
add_seps:
  %%pairs = sub i64 %%len, 1
  %%sepbytes = mul i64 %%pairs, %%seplen
  %%all = add i64 %%total, %%sepbytes
  %%bytes = add i64 %%all, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  br label %%copy
copy:
  %%k = phi i64 [ 0, %%add_seps ], [ %%knext, %%copy_next ]
  %%pos = phi i64 [ 0, %%add_seps ], [ %%posnext, %%copy_next ]
  %%cdone = icmp sge i64 %%k, %%len
  br i1 %%cdone, label %%finish, label %%copy_body
copy_body:
  %%need_sep = icmp sgt i64 %%k, 0
  br i1 %%need_sep, label %%write_sep, label %%write_item
write_sep:
  %%dsp = getelementptr i8, ptr %%buf, i64 %%pos
  call void @scute_copy_bytes(ptr %%dsp, ptr %%sep, i64 %%seplen)
  %%pos_sep = add i64 %%pos, %%seplen
  br label %%write_item
write_item:
  %%itempos = phi i64 [ %%pos, %%copy_body ], [ %%pos_sep, %%write_sep ]
  %%ioff = add i64 %%k, 2
  %%ip = getelementptr i64, ptr %%iptr, i64 %%ioff
  %%item = load i64, ptr %%ip
  %%itemaddr = and i64 %%item, -8
  %%itemptr = inttoptr i64 %%itemaddr to ptr
  %%itemlen = call i64 @scute_cstr_bytes(ptr %%itemptr)
  %%dst = getelementptr i8, ptr %%buf, i64 %%itempos
  call void @scute_copy_bytes(ptr %%dst, ptr %%itemptr, i64 %%itemlen)
  %%posnext = add i64 %%itempos, %%itemlen
  br label %%copy_next
copy_next:
  %%knext = add i64 %%k, 1
  br label %%copy
finish:
  %%endp = getelementptr i8, ptr %%buf, i64 %%all
  store i8 0, ptr %%endp
  %%baddr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%baddr, 4
  ret i64 %%tagged
make_empty:
  %%ebuf = call ptr @scute_alloc(i64 1)
  store i8 0, ptr %%ebuf
  %%ebaddr = ptrtoint ptr %%ebuf to i64
  %%etagged = or i64 %%ebaddr, 4
  ret i64 %%etagged
}

define internal i64 @scute_str_edge(i64 %%recv, i64 %%a0, i64 %%at_end) {
entry:
  %%haddr = and i64 %%recv, -8
  %%hptr = inttoptr i64 %%haddr to ptr
  %%atag = and i64 %%a0, 7
  %%arg_is_str = icmp eq i64 %%atag, 4
  br i1 %%arg_is_str, label %%ok, label %%bad
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%paddr = and i64 %%a0, -8
  %%pptr = inttoptr i64 %%paddr to ptr
  %%hlen = call i64 @scute_cstr_bytes(ptr %%hptr)
  %%plen = call i64 @scute_cstr_bytes(ptr %%pptr)
  %%toolong = icmp sgt i64 %%plen, %%hlen
  br i1 %%toolong, label %%false, label %%bounds
bounds:
  %%diff = sub i64 %%hlen, %%plen
  %%is_end = icmp ne i64 %%at_end, 0
  %%off = select i1 %%is_end, i64 %%diff, i64 0
  %%match = call i64 @scute_str_match_at(ptr %%hptr, ptr %%pptr, i64 %%off)
  %%hit = icmp ne i64 %%match, 0
  %%raw = zext i1 %%hit to i64
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, 2
  ret i64 %%tagged
false:
  ret i64 2
}

define internal i64 @scute_m_str_startswith(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_str_edge(i64 %%recv, i64 %%a0, i64 0)
  ret i64 %%result
}

define internal i64 @scute_m_str_endswith(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%result = call i64 @scute_str_edge(i64 %%recv, i64 %%a0, i64 1)
  ret i64 %%result
}

define internal i64 @scute_m_str_replace(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%otag = and i64 %%a0, 7
  %%ntag = and i64 %%a1, 7
  %%old_str = icmp eq i64 %%otag, 4
  %%new_str = icmp eq i64 %%ntag, 4
  %%both = and i1 %%old_str, %%new_str
  br i1 %%both, label %%ok, label %%bad
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%taddr = and i64 %%recv, -8
  %%txt = inttoptr i64 %%taddr to ptr
  %%oaddr = and i64 %%a0, -8
  %%old = inttoptr i64 %%oaddr to ptr
  %%naddr = and i64 %%a1, -8
  %%new = inttoptr i64 %%naddr to ptr
  %%clen = call i64 @scute_cstr_bytes(ptr %%txt)
  %%olen = call i64 @scute_cstr_bytes(ptr %%old)
  %%nlen = call i64 @scute_cstr_bytes(ptr %%new)
  %%old_empty = icmp eq i64 %%olen, 0
  br i1 %%old_empty, label %%empty_bad, label %%count_start
empty_bad:
  call void @scute_rt_error(ptr %s)
  unreachable
count_start:
  br label %%count
count:
  %%cursor = phi i64 [ 0, %%count_start ], [ %%cursor_next, %%count_next ]
  %%hits = phi i64 [ 0, %%count_start ], [ %%hits_next, %%count_next ]
  %%pos = call i64 @scute_str_find_from(ptr %%txt, ptr %%old, i64 %%cursor)
  %%miss = icmp slt i64 %%pos, 0
  br i1 %%miss, label %%counted, label %%count_hit
count_hit:
  %%hits_next = add i64 %%hits, 1
  %%cursor_next = add i64 %%pos, %%olen
  br label %%count_next
count_next:
  br label %%count
counted:
  %%removed = mul i64 %%hits, %%olen
  %%added = mul i64 %%hits, %%nlen
  %%base = sub i64 %%clen, %%removed
  %%total = add i64 %%base, %%added
  %%bytes = add i64 %%total, 1
  %%buf = call ptr @scute_alloc(i64 %%bytes)
  br label %%build
build:
  %%bcur = phi i64 [ 0, %%counted ], [ %%bcur_next, %%build_next ]
  %%bpos = phi i64 [ 0, %%counted ], [ %%bpos_next, %%build_next ]
  %%found = call i64 @scute_str_find_from(ptr %%txt, ptr %%old, i64 %%bcur)
  %%none = icmp slt i64 %%found, 0
  br i1 %%none, label %%tail, label %%replace_hit
replace_hit:
  %%chunk = sub i64 %%found, %%bcur
  %%dst1 = getelementptr i8, ptr %%buf, i64 %%bpos
  %%src1 = getelementptr i8, ptr %%txt, i64 %%bcur
  call void @scute_copy_bytes(ptr %%dst1, ptr %%src1, i64 %%chunk)
  %%pos1 = add i64 %%bpos, %%chunk
  %%dst2 = getelementptr i8, ptr %%buf, i64 %%pos1
  call void @scute_copy_bytes(ptr %%dst2, ptr %%new, i64 %%nlen)
  %%bpos_next = add i64 %%pos1, %%nlen
  %%bcur_next = add i64 %%found, %%olen
  br label %%build_next
build_next:
  br label %%build
tail:
  %%remain = sub i64 %%clen, %%bcur
  %%dst3 = getelementptr i8, ptr %%buf, i64 %%bpos
  %%src3 = getelementptr i8, ptr %%txt, i64 %%bcur
  call void @scute_copy_bytes(ptr %%dst3, ptr %%src3, i64 %%remain)
  %%final = add i64 %%bpos, %%remain
  %%nulp = getelementptr i8, ptr %%buf, i64 %%final
  store i8 0, ptr %%nulp
  %%baddr = ptrtoint ptr %%buf to i64
  %%tagged = or i64 %%baddr, 4
  ret i64 %%tagged
}

define internal i64 @scute_m_str_find(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%atag = and i64 %%a0, 7
  %%arg_is_str = icmp eq i64 %%atag, 4
  br i1 %%arg_is_str, label %%ok, label %%bad
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%haddr = and i64 %%recv, -8
  %%hptr = inttoptr i64 %%haddr to ptr
  %%paddr = and i64 %%a0, -8
  %%pptr = inttoptr i64 %%paddr to ptr
  %%pos = call i64 @scute_str_find_from(ptr %%hptr, ptr %%pptr, i64 0)
  %%miss = icmp slt i64 %%pos, 0
  br i1 %%miss, label %%not_found, label %%found
not_found:
  %%minus = call i64 @scute_tag_int(i64 -1)
  ret i64 %%minus
found:
  %%count = call i64 @scute_utf8_count(ptr %%hptr, i64 %%pos)
  %%tagged = call i64 @scute_tag_int(i64 %%count)
  ret i64 %%tagged
}

define internal i64 @scute_m_str_count(i64 %%recv, i64 %%a0, i64 %%a1, i64 %%argc) {
entry:
  %%atag = and i64 %%a0, 7
  %%arg_is_str = icmp eq i64 %%atag, 4
  br i1 %%arg_is_str, label %%ok, label %%bad
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
ok:
  %%haddr = and i64 %%recv, -8
  %%hptr = inttoptr i64 %%haddr to ptr
  %%paddr = and i64 %%a0, -8
  %%pptr = inttoptr i64 %%paddr to ptr
  %%plen = call i64 @scute_cstr_bytes(ptr %%pptr)
  %%empty = icmp eq i64 %%plen, 0
  br i1 %%empty, label %%count_empty, label %%count_start
count_empty:
  %%clen = call i64 @scute_utf8_len(ptr %%hptr)
  %%plus = add i64 %%clen, 1
  %%etagged = call i64 @scute_tag_int(i64 %%plus)
  ret i64 %%etagged
count_start:
  br label %%loop
loop:
  %%cursor = phi i64 [ 0, %%count_start ], [ %%cursor_next, %%next ]
  %%hits = phi i64 [ 0, %%count_start ], [ %%hits_next, %%next ]
  %%pos = call i64 @scute_str_find_from(ptr %%hptr, ptr %%pptr, i64 %%cursor)
  %%miss = icmp slt i64 %%pos, 0
  br i1 %%miss, label %%done, label %%hit
hit:
  %%hits_next = add i64 %%hits, 1
  %%cursor_next = add i64 %%pos, %%plen
  br label %%next
next:
  br label %%loop
done:
  %%tagged = call i64 @scute_tag_int(i64 %%hits)
  ret i64 %%tagged
}

`, asciiCase, asciiCase, splitType, emptySeparator, joinType, edgeType, replaceType, replaceEmpty,
		findType, countType)
}
