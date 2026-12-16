package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// bytes()/bytearray() construction and the bytes/bytearray built-in method
// helpers. Every method helper uses the uniform (recv, a0, a1, argc) method
// signature from method_ir.go and is reached only after the dispatcher has
// checked the receiver kind.

func (e *emitter) emitBytesBuiltin(instr *ir.Instruction, wantByteArray bool) error {
	name := "bytes"
	if wantByteArray {
		name = "bytearray"
	}
	if err := e.checkPositional(name, instr); err != nil {
		return err
	}
	if len(instr.Call) > 3 {
		return fmt.Errorf("native: %s() with %d arguments is not supported yet", name, len(instr.Call))
	}
	args := [3]string{fmt.Sprintf("%d", tagNone), fmt.Sprintf("%d", tagNone), fmt.Sprintf("%d", tagNone)}
	for i, arg := range instr.Call {
		value, err := e.value(arg.Value)
		if err != nil {
			return err
		}
		args[i] = value
	}
	want := 0
	if wantByteArray {
		want = 1
	}
	e.assign(instr, fmt.Sprintf("call i64 @scute_builtin_bytes(i64 %s, i64 %s, i64 %s, i64 %d, i64 %d)",
		args[0], args[1], args[2], len(instr.Call), want))
	return nil
}

func (e *emitter) emitBytesMethodSupport() {
	e.bytesIR(`define internal i64 @scute_m_str_encode(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %result = call i64 @scute_string_encode(i64 %recv, i64 %a0, i64 %a1, i64 %argc)
  ret i64 %result
}

define internal i64 @scute_m_bytes_decode(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %result = call i64 @scute_bytes_decode(i64 %recv, i64 %a0, i64 %a1, i64 %argc)
  ret i64 %result
}

define internal i64 @scute_m_bytes_hex(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %len = call i64 @scute_b_len(i64 %recv)
  %data = call ptr @scute_b_data(i64 %recv)
  %slots = mul i64 %len, 2
  %tmp = call ptr @scute_alloc(i64 %slots)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %finish, label %body
body:
  %sp = getelementptr i8, ptr %data, i64 %i
  %ch = load i8, ptr %sp
  %raw = zext i8 %ch to i64
  %hi = lshr i64 %raw, 4
  %hip = getelementptr [17 x i8], ptr @.scute_hex, i64 0, i64 %hi
  %hic = load i8, ptr %hip
  %lo = and i64 %raw, 15
  %lop = getelementptr [17 x i8], ptr @.scute_hex, i64 0, i64 %lo
  %loc = load i8, ptr %lop
  %outoff = shl i64 %i, 1
  %dp0 = getelementptr i8, ptr %tmp, i64 %outoff
  store i8 %hic, ptr %dp0
  %dp1 = getelementptr i8, ptr %dp0, i64 1
  store i8 %loc, ptr %dp1
  %inext = add i64 %i, 1
  br label %loop
finish:
  %result = call i64 @scute_str_copy(ptr %tmp, i64 %slots)
  ret i64 %result
}

define internal i64 @scute_m_bytes_upper(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %kind = call i64 @scute_b_kind(i64 %recv)
  %len = call i64 @scute_b_len(i64 %recv)
  %data = call ptr @scute_b_data(i64 %recv)
  %tmp = call ptr @scute_alloc(i64 %len)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %finish, label %body
body:
  %sp = getelementptr i8, ptr %data, i64 %i
  %ch = load i8, ptr %sp
  %raw = zext i8 %ch to i64
  %low = icmp uge i64 %raw, 97
  %high = icmp ule i64 %raw, 122
  %islow = and i1 %low, %high
  %subbed = sub i64 %raw, 32
  %out = select i1 %islow, i64 %subbed, i64 %raw
  %outch = trunc i64 %out to i8
  %dp = getelementptr i8, ptr %tmp, i64 %i
  store i8 %outch, ptr %dp
  %inext = add i64 %i, 1
  br label %loop
finish:
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %len)
  ret i64 %result
}

define internal i64 @scute_m_bytes_lower(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %kind = call i64 @scute_b_kind(i64 %recv)
  %len = call i64 @scute_b_len(i64 %recv)
  %data = call ptr @scute_b_data(i64 %recv)
  %tmp = call ptr @scute_alloc(i64 %len)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %finish, label %body
body:
  %sp = getelementptr i8, ptr %data, i64 %i
  %ch = load i8, ptr %sp
  %raw = zext i8 %ch to i64
  %low = icmp uge i64 %raw, 65
  %high = icmp ule i64 %raw, 90
  %isupper = and i1 %low, %high
  %added = add i64 %raw, 32
  %out = select i1 %isupper, i64 %added, i64 %raw
  %outch = trunc i64 %out to i8
  %dp = getelementptr i8, ptr %tmp, i64 %i
  store i8 %outch, ptr %dp
  %inext = add i64 %i, 1
  br label %loop
finish:
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %len)
  ret i64 %result
}

define internal i64 @scute_m_bytes_strip(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %kind = call i64 @scute_b_kind(i64 %recv)
  %len = call i64 @scute_b_len(i64 %recv)
  %data = call ptr @scute_b_data(i64 %recv)
  br label %lead
lead:
  %s = phi i64 [ 0, %entry ], [ %sn, %lead_body ]
  %at_end = icmp sge i64 %s, %len
  br i1 %at_end, label %lead_done, label %lead_check
lead_check:
  %sp = getelementptr i8, ptr %data, i64 %s
  %sch = load i8, ptr %sp
  %isspace = call i64 @scute_is_space(i8 %sch)
  %nz = icmp ne i64 %isspace, 0
  br i1 %nz, label %lead_body, label %lead_done
lead_body:
  %sn = add i64 %s, 1
  br label %lead
lead_done:
  br label %trail
trail:
  %e = phi i64 [ %len, %lead_done ], [ %en, %trail_body ]
  %empty = icmp sle i64 %e, %s
  br i1 %empty, label %trail_done, label %trail_check
trail_check:
  %off = sub i64 %e, 1
  %tp = getelementptr i8, ptr %data, i64 %off
  %tch = load i8, ptr %tp
  %tspace = call i64 @scute_is_space(i8 %tch)
  %tnz = icmp ne i64 %tspace, 0
  br i1 %tnz, label %trail_body, label %trail_done
trail_body:
  %en = sub i64 %e, 1
  br label %trail
trail_done:
  %count = sub i64 %e, %s
  %src = getelementptr i8, ptr %data, i64 %s
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %src, i64 %count)
  ret i64 %result
}

define internal i64 @scute_bytes_edge(i64 %recv, i64 %arg, i64 %at_end) {
entry:
  %ak = call i64 @scute_b_kind(i64 %arg)
  %is_buf = icmp ne i64 %ak, 0
  br i1 %is_buf, label %ok, label %bad
bad:
  call void @scute_raise(ptr @@MSG_PREFIX_TYPE@@)
  ret i64 2
ok:
  %hlen = call i64 @scute_b_len(i64 %recv)
  %hdata = call ptr @scute_b_data(i64 %recv)
  %plen = call i64 @scute_b_len(i64 %arg)
  %pdata = call ptr @scute_b_data(i64 %arg)
  %toolong = icmp sgt i64 %plen, %hlen
  br i1 %toolong, label %false, label %bounds
bounds:
  %diff = sub i64 %hlen, %plen
  %is_end = icmp ne i64 %at_end, 0
  %start = select i1 %is_end, i64 %diff, i64 0
  br label %loop
loop:
  %i = phi i64 [ 0, %bounds ], [ %inext, %check_next ]
  %done = icmp sge i64 %i, %plen
  br i1 %done, label %true, label %body
body:
  %hoff = add i64 %start, %i
  %hp = getelementptr i8, ptr %hdata, i64 %hoff
  %hc = load i8, ptr %hp
  %pp = getelementptr i8, ptr %pdata, i64 %i
  %pc = load i8, ptr %pp
  %same = icmp eq i8 %hc, %pc
  br i1 %same, label %check_next, label %false
check_next:
  %inext = add i64 %i, 1
  br label %loop
true:
  ret i64 10
false:
  ret i64 2
}

define internal i64 @scute_m_bytes_startswith(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %result = call i64 @scute_bytes_edge(i64 %recv, i64 %a0, i64 0)
  ret i64 %result
}

define internal i64 @scute_m_bytes_endswith(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %result = call i64 @scute_bytes_edge(i64 %recv, i64 %a0, i64 1)
  ret i64 %result
}

define internal i64 @scute_m_bytes_find(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %ak = call i64 @scute_b_kind(i64 %a0)
  %is_buf = icmp ne i64 %ak, 0
  br i1 %is_buf, label %ok, label %bad
bad:
  call void @scute_raise(ptr @@MSG_SUB_TYPE@@)
  ret i64 3
ok:
  %hlen = call i64 @scute_b_len(i64 %recv)
  %hdata = call ptr @scute_b_data(i64 %recv)
  %nlen = call i64 @scute_b_len(i64 %a0)
  %ndata = call ptr @scute_b_data(i64 %a0)
  %pos = call i64 @scute_bytes_find(ptr %hdata, i64 %hlen, ptr %ndata, i64 %nlen, i64 0)
  %tagged = call i64 @scute_tag_int(i64 %pos)
  ret i64 %tagged
}

define internal i64 @scute_m_bytes_count(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %atag = and i64 %a0, 7
  %is_int = icmp eq i64 %atag, 1
  %is_bool = icmp eq i64 %atag, 2
  %is_num = or i1 %is_int, %is_bool
  br i1 %is_num, label %int_count, label %check_buf
int_count:
  %raw = call i64 @scute_byte_from_int(i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %int_setup
int_setup:
  %ihlen = call i64 @scute_b_len(i64 %recv)
  %ihdata = call ptr @scute_b_data(i64 %recv)
  br label %int_loop
int_loop:
  %ii = phi i64 [ 0, %int_setup ], [ %iinext, %int_body ]
  %ihits = phi i64 [ 0, %int_setup ], [ %ihitsnext, %int_body ]
  %idone = icmp sge i64 %ii, %ihlen
  br i1 %idone, label %int_done, label %int_body
int_body:
  %ip = getelementptr i8, ptr %ihdata, i64 %ii
  %ib = load i8, ptr %ip
  %ibraw = zext i8 %ib to i64
  %imatch = icmp eq i64 %ibraw, %raw
  %inc = zext i1 %imatch to i64
  %ihitsnext = add i64 %ihits, %inc
  %iinext = add i64 %ii, 1
  br label %int_loop
int_done:
  %itagged = call i64 @scute_tag_int(i64 %ihits)
  ret i64 %itagged
check_buf:
  %ak = call i64 @scute_b_kind(i64 %a0)
  %is_buf = icmp ne i64 %ak, 0
  br i1 %is_buf, label %buf_setup, label %bad
bad:
  call void @scute_raise(ptr @@MSG_SUB_TYPE@@)
  ret i64 3
buf_setup:
  %hlen = call i64 @scute_b_len(i64 %recv)
  %hdata = call ptr @scute_b_data(i64 %recv)
  %nlen = call i64 @scute_b_len(i64 %a0)
  %ndata = call ptr @scute_b_data(i64 %a0)
  %nempty = icmp eq i64 %nlen, 0
  br i1 %nempty, label %empty_needle, label %loop_setup
empty_needle:
  %plus = add i64 %hlen, 1
  %etagged = call i64 @scute_tag_int(i64 %plus)
  ret i64 %etagged
loop_setup:
  br label %loop
loop:
  %cursor = phi i64 [ 0, %loop_setup ], [ %cursor_next, %loop_back ]
  %hits = phi i64 [ 0, %loop_setup ], [ %hits_next, %loop_back ]
  %pos = call i64 @scute_bytes_find(ptr %hdata, i64 %hlen, ptr %ndata, i64 %nlen, i64 %cursor)
  %miss = icmp slt i64 %pos, 0
  br i1 %miss, label %done, label %hit
hit:
  %hits_next = add i64 %hits, 1
  %cursor_next = add i64 %pos, %nlen
  br label %loop_back
loop_back:
  br label %loop
done:
  %tagged = call i64 @scute_tag_int(i64 %hits)
  ret i64 %tagged
fail:
  ret i64 3
}

define internal i64 @scute_m_bytes_index(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %atag = and i64 %a0, 7
  %is_int = icmp eq i64 %atag, 1
  %is_bool = icmp eq i64 %atag, 2
  %is_num = or i1 %is_int, %is_bool
  br i1 %is_num, label %int_path, label %check_buf
int_path:
  %raw = call i64 @scute_byte_from_int(i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %int_setup
int_setup:
  %ilen = call i64 @scute_b_len(i64 %recv)
  %idata = call ptr @scute_b_data(i64 %recv)
  br label %int_loop
int_loop:
  %ii = phi i64 [ 0, %int_setup ], [ %iinext, %int_next ]
  %idone = icmp sge i64 %ii, %ilen
  br i1 %idone, label %missing, label %int_body
int_body:
  %ip = getelementptr i8, ptr %idata, i64 %ii
  %ib = load i8, ptr %ip
  %ibraw = zext i8 %ib to i64
  %imatch = icmp eq i64 %ibraw, %raw
  br i1 %imatch, label %int_found, label %int_next
int_next:
  %iinext = add i64 %ii, 1
  br label %int_loop
int_found:
  %ifound = call i64 @scute_tag_int(i64 %ii)
  ret i64 %ifound
check_buf:
  %ak = call i64 @scute_b_kind(i64 %a0)
  %is_buf = icmp ne i64 %ak, 0
  br i1 %is_buf, label %buf_path, label %bad
bad:
  call void @scute_raise(ptr @@MSG_SUB_TYPE@@)
  ret i64 3
buf_path:
  %hlen = call i64 @scute_b_len(i64 %recv)
  %hdata = call ptr @scute_b_data(i64 %recv)
  %nlen = call i64 @scute_b_len(i64 %a0)
  %ndata = call ptr @scute_b_data(i64 %a0)
  %pos = call i64 @scute_bytes_find(ptr %hdata, i64 %hlen, ptr %ndata, i64 %nlen, i64 0)
  %miss = icmp slt i64 %pos, 0
  br i1 %miss, label %missing, label %found
found:
  %ftagged = call i64 @scute_tag_int(i64 %pos)
  ret i64 %ftagged
missing:
  call void @scute_raise(ptr @@MSG_FIND_MISSING@@)
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_bytes_replace(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %ok0 = call i64 @scute_b_kind(i64 %a0)
  %ok1 = call i64 @scute_b_kind(i64 %a1)
  %buf0 = icmp ne i64 %ok0, 0
  %buf1 = icmp ne i64 %ok1, 0
  %both = and i1 %buf0, %buf1
  br i1 %both, label %good, label %bad
bad:
  call void @scute_raise(ptr @@MSG_REPLACE_TYPE@@)
  ret i64 3
good:
  %kind = call i64 @scute_b_kind(i64 %recv)
  %hlen = call i64 @scute_b_len(i64 %recv)
  %hdata = call ptr @scute_b_data(i64 %recv)
  %olen = call i64 @scute_b_len(i64 %a0)
  %odata = call ptr @scute_b_data(i64 %a0)
  %nlen = call i64 @scute_b_len(i64 %a1)
  %ndata = call ptr @scute_b_data(i64 %a1)
  %old_empty = icmp eq i64 %olen, 0
  br i1 %old_empty, label %empty_old, label %count_setup
empty_old:
  %gaps = add i64 %hlen, 1
  %added_bytes = mul i64 %gaps, %nlen
  %etotal = add i64 %hlen, %added_bytes
  %etmp = call ptr @scute_alloc(i64 %etotal)
  br label %empty_loop
empty_loop:
  %ei = phi i64 [ 0, %empty_old ], [ %einext, %empty_next ]
  %epos = phi i64 [ 0, %empty_old ], [ %eposnext, %empty_next ]
  %e_done = icmp sgt i64 %ei, %hlen
  br i1 %e_done, label %empty_finish, label %empty_body
empty_body:
  %new_positive = icmp sgt i64 %nlen, 0
  br i1 %new_positive, label %empty_copy_new, label %empty_after_new
empty_copy_new:
  %edst_new = getelementptr i8, ptr %etmp, i64 %epos
  call void @scute_copy_bytes(ptr %edst_new, ptr %ndata, i64 %nlen)
  br label %empty_after_new
empty_after_new:
  %epos1 = add i64 %epos, %nlen
  %has_hay = icmp slt i64 %ei, %hlen
  br i1 %has_hay, label %empty_copy_hay, label %empty_no_hay
empty_copy_hay:
  %esrc = getelementptr i8, ptr %hdata, i64 %ei
  %ehay = load i8, ptr %esrc
  %edst_hay = getelementptr i8, ptr %etmp, i64 %epos1
  store i8 %ehay, ptr %edst_hay
  %epos_hay = add i64 %epos1, 1
  br label %empty_next
empty_no_hay:
  br label %empty_next
empty_next:
  %eposnext = phi i64 [ %epos_hay, %empty_copy_hay ], [ %epos1, %empty_no_hay ]
  %einext = add i64 %ei, 1
  br label %empty_loop
empty_finish:
  %eresult = call i64 @scute_b_alloc_result(i64 %kind, ptr %etmp, i64 %etotal)
  ret i64 %eresult
count_setup:
  br label %count_loop
count_loop:
  %ccursor = phi i64 [ 0, %count_setup ], [ %ccursor_next, %count_back ]
  %hits = phi i64 [ 0, %count_setup ], [ %hits_next, %count_back ]
  %cpos = call i64 @scute_bytes_find(ptr %hdata, i64 %hlen, ptr %odata, i64 %olen, i64 %ccursor)
  %cmiss = icmp slt i64 %cpos, 0
  br i1 %cmiss, label %counted, label %count_hit
count_hit:
  %hits_next = add i64 %hits, 1
  %ccursor_next = add i64 %cpos, %olen
  br label %count_back
count_back:
  br label %count_loop
counted:
  %removed = mul i64 %hits, %olen
  %added = mul i64 %hits, %nlen
  %base = sub i64 %hlen, %removed
  %total = add i64 %base, %added
  %tmp = call ptr @scute_alloc(i64 %total)
  br label %build
build:
  %bcur = phi i64 [ 0, %counted ], [ %bcur_hit, %build_hit ]
  %bpos = phi i64 [ 0, %counted ], [ %bpos_hit, %build_hit ]
  %found = call i64 @scute_bytes_find(ptr %hdata, i64 %hlen, ptr %odata, i64 %olen, i64 %bcur)
  %none = icmp slt i64 %found, 0
  br i1 %none, label %tail, label %build_hit
build_hit:
  %chunk = sub i64 %found, %bcur
  %dst1 = getelementptr i8, ptr %tmp, i64 %bpos
  %src1 = getelementptr i8, ptr %hdata, i64 %bcur
  call void @scute_copy_bytes(ptr %dst1, ptr %src1, i64 %chunk)
  %pos1 = add i64 %bpos, %chunk
  %dst2 = getelementptr i8, ptr %tmp, i64 %pos1
  call void @scute_copy_bytes(ptr %dst2, ptr %ndata, i64 %nlen)
  %bpos_hit = add i64 %pos1, %nlen
  %bcur_hit = add i64 %found, %olen
  br label %build
tail:
  %remain = sub i64 %hlen, %bcur
  %dst3 = getelementptr i8, ptr %tmp, i64 %bpos
  %src3 = getelementptr i8, ptr %hdata, i64 %bcur
  call void @scute_copy_bytes(ptr %dst3, ptr %src3, i64 %remain)
  %finalpos = add i64 %bpos, %remain
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %finalpos)
  ret i64 %result
}

define internal i64 @scute_m_bytes_split(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %sep_none = icmp eq i64 %a0, 3
  %no_argc = icmp eq i64 %argc, 0
  %whitespace = or i1 %sep_none, %no_argc
  %kind = call i64 @scute_b_kind(i64 %recv)
  br i1 %whitespace, label %ws_path, label %sep_path
ws_path:
  %wlen = call i64 @scute_b_len(i64 %recv)
  %wdata = call ptr @scute_b_data(i64 %recv)
  %wcell = alloca i64
  %wempty = call i64 @scute_list_new(i64 0)
  store i64 %wempty, ptr %wcell
  br label %ws_skip
ws_skip:
  %i = phi i64 [ 0, %ws_path ], [ %i_n, %ws_skip_body ], [ %i_a, %ws_emit ]
  %bounds = icmp sge i64 %i, %wlen
  br i1 %bounds, label %ws_done, label %ws_check
ws_check:
  %cp = getelementptr i8, ptr %wdata, i64 %i
  %ch = load i8, ptr %cp
  %isspace = call i64 @scute_is_space(i8 %ch)
  %is_space = icmp ne i64 %isspace, 0
  br i1 %is_space, label %ws_skip_body, label %ws_word
ws_skip_body:
  %i_n = add i64 %i, 1
  br label %ws_skip
ws_word:
  br label %ws_word_loop
ws_word_loop:
  %j = phi i64 [ %i, %ws_word ], [ %j_n, %ws_word_body ]
  %jbound = icmp sge i64 %j, %wlen
  br i1 %jbound, label %ws_emit, label %ws_word_check
ws_word_check:
  %wp = getelementptr i8, ptr %wdata, i64 %j
  %wch = load i8, ptr %wp
  %wspace = call i64 @scute_is_space(i8 %wch)
  %is_wspace = icmp ne i64 %wspace, 0
  br i1 %is_wspace, label %ws_emit, label %ws_word_body
ws_word_body:
  %j_n = add i64 %j, 1
  br label %ws_word_loop
ws_emit:
  %stop = phi i64 [ %wlen, %ws_word_loop ], [ %j, %ws_word_check ]
  %count = sub i64 %stop, %i
  %src = getelementptr i8, ptr %wdata, i64 %i
  %piece = call i64 @scute_b_alloc_result(i64 %kind, ptr %src, i64 %count)
  call void @scute_list_append(ptr %wcell, i64 %piece)
  %i_a = add i64 %stop, 1
  br label %ws_skip
ws_done:
  %wresult = load i64, ptr %wcell
  ret i64 %wresult
sep_path:
  %skind = call i64 @scute_b_kind(i64 %a0)
  %is_buf = icmp ne i64 %skind, 0
  br i1 %is_buf, label %sep_ok, label %sep_bad
sep_bad:
  call void @scute_raise(ptr @@MSG_SPLIT_SEP_TYPE@@)
  ret i64 3
sep_ok:
  %seplen = call i64 @scute_b_len(i64 %a0)
  %sep_zero = icmp eq i64 %seplen, 0
  br i1 %sep_zero, label %sep_zero_bad, label %sep_do
sep_zero_bad:
  call void @scute_raise(ptr @@MSG_EMPTY_SEP@@)
  ret i64 3
sep_do:
  %sdata = call ptr @scute_b_data(i64 %a0)
  %slen = call i64 @scute_b_len(i64 %recv)
  %hdata = call ptr @scute_b_data(i64 %recv)
  %scell = alloca i64
  %sempty = call i64 @scute_list_new(i64 0)
  store i64 %sempty, ptr %scell
  br label %sep_scan
sep_scan:
  %start = phi i64 [ 0, %sep_do ], [ %start_next, %sep_next ]
  %pos = call i64 @scute_bytes_find(ptr %hdata, i64 %slen, ptr %sdata, i64 %seplen, i64 %start)
  %nomore = icmp slt i64 %pos, 0
  br i1 %nomore, label %sep_tail, label %sep_hit
sep_hit:
  %scount = sub i64 %pos, %start
  %ssrc = getelementptr i8, ptr %hdata, i64 %start
  %spiece = call i64 @scute_b_alloc_result(i64 %kind, ptr %ssrc, i64 %scount)
  call void @scute_list_append(ptr %scell, i64 %spiece)
  %start_next = add i64 %pos, %seplen
  br label %sep_next
sep_next:
  br label %sep_scan
sep_tail:
  %tcount = sub i64 %slen, %start
  %tsrc = getelementptr i8, ptr %hdata, i64 %start
  %tail = call i64 @scute_b_alloc_result(i64 %kind, ptr %tsrc, i64 %tcount)
  call void @scute_list_append(ptr %scell, i64 %tail)
  %sresult = load i64, ptr %scell
  ret i64 %sresult
}

define internal i64 @scute_m_bytes_join(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %kind = call i64 @scute_b_kind(i64 %recv)
  %seplen = call i64 @scute_b_len(i64 %recv)
  %sepdata = call ptr @scute_b_data(i64 %recv)
  %items = call i64 @scute_list_from_iterable(i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %list_ok
fail:
  ret i64 3
list_ok:
  %iaddr = and i64 %items, -8
  %iptr = inttoptr i64 %iaddr to ptr
  %len = load i64, ptr %iptr
  br label %measure
measure:
  %mi = phi i64 [ 0, %list_ok ], [ %minext, %measure_back ]
  %total = phi i64 [ 0, %list_ok ], [ %total_next, %measure_back ]
  %mdone = icmp sge i64 %mi, %len
  br i1 %mdone, label %sized, label %measure_body
measure_body:
  %eoff = add i64 %mi, 2
  %ep = getelementptr i64, ptr %iptr, i64 %eoff
  %elem = load i64, ptr %ep
  %ekind = call i64 @scute_b_kind(i64 %elem)
  %is_buf = icmp ne i64 %ekind, 0
  br i1 %is_buf, label %measure_count, label %bad_elem
bad_elem:
  call void @scute_raise(ptr @@MSG_JOIN_TYPE@@)
  ret i64 3
measure_count:
  %n = call i64 @scute_b_len(i64 %elem)
  %total_next = add i64 %total, %n
  %minext = add i64 %mi, 1
  br label %measure_back
measure_back:
  br label %measure
sized:
  %zero = icmp eq i64 %len, 0
  br i1 %zero, label %make_empty, label %add_seps
make_empty:
  %eres = call i64 @scute_bytes_empty_kind(i64 %kind)
  ret i64 %eres
add_seps:
  %pairs = sub i64 %len, 1
  %sepbytes = mul i64 %pairs, %seplen
  %all = add i64 %total, %sepbytes
  %tmp = call ptr @scute_alloc(i64 %all)
  br label %copy_outer
copy_outer:
  %k = phi i64 [ 0, %add_seps ], [ %k_next, %write_item ]
  %pos = phi i64 [ 0, %add_seps ], [ %pos_item, %write_item ]
  %kdone = icmp sge i64 %k, %len
  br i1 %kdone, label %copy_finish, label %copy_body
copy_body:
  %need_sep = icmp sgt i64 %k, 0
  br i1 %need_sep, label %write_sep, label %write_item
write_sep:
  %dst_sep = getelementptr i8, ptr %tmp, i64 %pos
  call void @scute_copy_bytes(ptr %dst_sep, ptr %sepdata, i64 %seplen)
  %pos_sep = add i64 %pos, %seplen
  br label %write_item
write_item:
  %itempos = phi i64 [ %pos, %copy_body ], [ %pos_sep, %write_sep ]
  %ioff = add i64 %k, 2
  %ip = getelementptr i64, ptr %iptr, i64 %ioff
  %item = load i64, ptr %ip
  %itemdata = call ptr @scute_b_data(i64 %item)
  %itemlen = call i64 @scute_b_len(i64 %item)
  %dst_item = getelementptr i8, ptr %tmp, i64 %itempos
  call void @scute_copy_bytes(ptr %dst_item, ptr %itemdata, i64 %itemlen)
  %pos_item = add i64 %itempos, %itemlen
  %k_next = add i64 %k, 1
  br label %copy_outer
copy_finish:
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %all)
  ret i64 %result
}

define internal i64 @scute_m_bytes_append(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %raw = call i64 @scute_byte_from_int(i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %ok
fail:
  ret i64 3
ok:
  %ignored = call i64 @scute_bytearray_append_byte(i64 %recv, i64 %raw)
  ret i64 3
}

define internal i64 @scute_m_bytes_extend(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %ak = call i64 @scute_b_kind(i64 %a0)
  %is_buf = icmp ne i64 %ak, 0
  br i1 %is_buf, label %from_buf, label %from_iter
from_buf:
  %ignored = call i64 @scute_bytearray_iadd(i64 %recv, i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %buf_ok
buf_ok:
  ret i64 3
from_iter:
  %list = call i64 @scute_list_from_iterable(i64 %a0)
  %lpending = load i64, ptr @.scute_pending_exception
  %lraised = icmp ne i64 %lpending, 0
  br i1 %lraised, label %fail, label %list_ok
list_ok:
  %iaddr = and i64 %list, -8
  %iptr = inttoptr i64 %iaddr to ptr
  %len = load i64, ptr %iptr
  %tmp = call ptr @scute_alloc(i64 %len)
  br label %loop
loop:
  %i = phi i64 [ 0, %list_ok ], [ %inext, %next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %append_all, label %body
body:
  %eoff = add i64 %i, 2
  %ep = getelementptr i64, ptr %iptr, i64 %eoff
  %elem = load i64, ptr %ep
  %raw = call i64 @scute_byte_from_int(i64 %elem)
  %pending2 = load i64, ptr @.scute_pending_exception
  %raised2 = icmp ne i64 %pending2, 0
  br i1 %raised2, label %fail, label %good_elem
good_elem:
  %ch = trunc i64 %raw to i8
  %dp = getelementptr i8, ptr %tmp, i64 %i
  store i8 %ch, ptr %dp
  br label %next
next:
  %inext = add i64 %i, 1
  br label %loop
append_all:
  call void @scute_bytearray_append_raw(i64 %recv, ptr %tmp, i64 %len)
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_bytes_insert(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %rawidx = call i64 @scute_index_int(i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %value
value:
  %val = call i64 @scute_byte_from_int(i64 %a1)
  %pending2 = load i64, ptr @.scute_pending_exception
  %raised2 = icmp ne i64 %pending2, 0
  br i1 %raised2, label %fail, label %ok
ok:
  %len = call i64 @scute_b_len(i64 %recv)
  %negative = icmp slt i64 %rawidx, 0
  %shifted = add i64 %rawidx, %len
  %use0 = select i1 %negative, i64 %shifted, i64 %rawidx
  %below = icmp slt i64 %use0, 0
  %use1 = select i1 %below, i64 0, i64 %use0
  %above = icmp sgt i64 %use1, %len
  %use = select i1 %above, i64 %len, i64 %use1
  %need = add i64 %len, 1
  call void @scute_bytearray_ensure(i64 %recv, i64 %need)
  %data = call ptr @scute_b_data(i64 %recv)
  br label %shift
shift:
  %i = phi i64 [ %len, %ok ], [ %iprev, %shift_body ]
  %cond = icmp sgt i64 %i, %use
  br i1 %cond, label %shift_body, label %place
shift_body:
  %srcidx = sub i64 %i, 1
  %sp = getelementptr i8, ptr %data, i64 %srcidx
  %ch = load i8, ptr %sp
  %dp = getelementptr i8, ptr %data, i64 %i
  store i8 %ch, ptr %dp
  %iprev = sub i64 %i, 1
  br label %shift
place:
  %chp = trunc i64 %val to i8
  %pp = getelementptr i8, ptr %data, i64 %use
  store i8 %chp, ptr %pp
  %addr = and i64 %recv, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %need, ptr %lenp
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_bytes_pop(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %many = icmp sgt i64 %argc, 1
  br i1 %many, label %argc_bad, label %ok
argc_bad:
  call void @scute_raise(ptr @@MSG_POP_ARGC@@)
  ret i64 3
ok:
  %len = call i64 @scute_b_len(i64 %recv)
  %empty = icmp eq i64 %len, 0
  br i1 %empty, label %empty_bad, label %choose
empty_bad:
  call void @scute_raise(ptr @@MSG_POP_EMPTY@@)
  ret i64 3
choose:
  %has_arg = icmp sge i64 %argc, 1
  br i1 %has_arg, label %with_arg, label %no_arg
no_arg:
  %last = sub i64 %len, 1
  br label %have_index
with_arg:
  %raw = call i64 @scute_index_int(i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %with_bounds
with_bounds:
  %negative = icmp slt i64 %raw, 0
  %shifted = add i64 %raw, %len
  %use = select i1 %negative, i64 %shifted, i64 %raw
  %low = icmp slt i64 %use, 0
  %high = icmp sge i64 %use, %len
  %out = or i1 %low, %high
  br i1 %out, label %index_bad, label %have_index
have_index:
  %idx = phi i64 [ %last, %no_arg ], [ %use, %with_bounds ]
  %data = call ptr @scute_b_data(i64 %recv)
  %dp = getelementptr i8, ptr %data, i64 %idx
  %ch = load i8, ptr %dp
  %rawb = zext i8 %ch to i64
  %newlen = sub i64 %len, 1
  br label %shift
shift:
  %i = phi i64 [ %idx, %have_index ], [ %inext, %next ]
  %done = icmp sge i64 %i, %newlen
  br i1 %done, label %finish, label %body
body:
  %srcidx = add i64 %i, 1
  %sp = getelementptr i8, ptr %data, i64 %srcidx
  %sc = load i8, ptr %sp
  %dp2 = getelementptr i8, ptr %data, i64 %i
  store i8 %sc, ptr %dp2
  br label %next
next:
  %inext = add i64 %i, 1
  br label %shift
finish:
  %addr = and i64 %recv, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %newlen, ptr %lenp
  %tagged = call i64 @scute_tag_int(i64 %rawb)
  ret i64 %tagged
index_bad:
  call void @scute_raise(ptr @@MSG_BA_INDEX@@)
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_bytes_remove(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %val = call i64 @scute_byte_from_int(i64 %a0)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %ok
ok:
  %len = call i64 @scute_b_len(i64 %recv)
  %data = call ptr @scute_b_data(i64 %recv)
  br label %loop
loop:
  %i = phi i64 [ 0, %ok ], [ %inext, %next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %missing, label %body
body:
  %sp = getelementptr i8, ptr %data, i64 %i
  %ch = load i8, ptr %sp
  %raw = zext i8 %ch to i64
  %same = icmp eq i64 %raw, %val
  br i1 %same, label %found, label %next
next:
  %inext = add i64 %i, 1
  br label %loop
found:
  %newlen = sub i64 %len, 1
  br label %shift
shift:
  %si = phi i64 [ %i, %found ], [ %sinext, %shift_next ]
  %sdone = icmp sge i64 %si, %newlen
  br i1 %sdone, label %finish, label %sbody
sbody:
  %srcidx = add i64 %si, 1
  %srcp = getelementptr i8, ptr %data, i64 %srcidx
  %sc = load i8, ptr %srcp
  %dstp = getelementptr i8, ptr %data, i64 %si
  store i8 %sc, ptr %dstp
  %sinext = add i64 %si, 1
  br label %shift_next
shift_next:
  br label %shift
finish:
  %addr = and i64 %recv, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 %newlen, ptr %lenp
  ret i64 3
missing:
  call void @scute_raise(ptr @@MSG_REMOVE@@)
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_m_bytes_reverse(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %len = call i64 @scute_b_len(i64 %recv)
  %data = call ptr @scute_b_data(i64 %recv)
  %half = lshr i64 %len, 1
  %last = sub i64 %len, 1
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %next ]
  %done = icmp sge i64 %i, %half
  br i1 %done, label %finish, label %body
body:
  %j = sub i64 %last, %i
  %ip = getelementptr i8, ptr %data, i64 %i
  %jp = getelementptr i8, ptr %data, i64 %j
  %a = load i8, ptr %ip
  %b = load i8, ptr %jp
  store i8 %b, ptr %ip
  store i8 %a, ptr %jp
  br label %next
next:
  %inext = add i64 %i, 1
  br label %loop
finish:
  ret i64 3
}

define internal i64 @scute_m_bytes_clear(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %addr = and i64 %recv, -8
  %hdr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %hdr, i64 1
  store i64 0, ptr %lenp
  ret i64 3
}

define internal i64 @scute_m_bytes_copy(i64 %recv, i64 %a0, i64 %a1, i64 %argc) {
entry:
  %len = call i64 @scute_b_len(i64 %recv)
  %data = call ptr @scute_b_data(i64 %recv)
  %result = call i64 @scute_bytearray_new(ptr %data, i64 %len)
  ret i64 %result
}
`, "@@MSG_PREFIX_TYPE@@", e.str("TypeError: startswith()/endswith() argument must be bytes-like"),
		"@@MSG_SUB_TYPE@@", e.str("TypeError: argument must be bytes-like or an integer"),
		"@@MSG_FIND_MISSING@@", e.str("ValueError: subsection not found"),
		"@@MSG_REPLACE_TYPE@@", e.str("TypeError: replace() arguments must be bytes-like"),
		"@@MSG_SPLIT_SEP_TYPE@@", e.str("TypeError: split() separator must be bytes-like"),
		"@@MSG_EMPTY_SEP@@", e.str("ValueError: empty separator"),
		"@@MSG_JOIN_TYPE@@", e.str("TypeError: join() argument must be an iterable of bytes-like objects"),
		"@@MSG_POP_ARGC@@", e.str("TypeError: pop() takes at most 1 argument"),
		"@@MSG_POP_EMPTY@@", e.str("IndexError: pop from empty bytearray"),
		"@@MSG_BA_INDEX@@", e.str("IndexError: bytearray index out of range"),
		"@@MSG_REMOVE@@", e.str("ValueError: bytearray.remove(x): x not found"))
}
