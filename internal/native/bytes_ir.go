package native

import (
	"fmt"
	"strings"
)

// Native bytes and bytearray runtime support.
//
// A bytes value is a boxed object (physical tag 0, kind 34) laid out as
//
//	[header word 0: kind = 34][word 1: byte length][data bytes starting at +16]
//
// The data is inline and immutable; allocations are eight-byte aligned by the
// general allocator, so the inline payload is padded automatically. A
// bytearray is a boxed object (tag 0, kind 35) with a stable header:
//
//	[word 0: kind = 35][word 1: length][word 2: capacity][word 3: data ptr]
//
// The header never moves, so aliases observe in-place growth and mutation
// directly; only the separately allocated data buffer is replaced when the
// capacity must grow. Every byte-oriented helper uses the stored length and
// never treats the payload as a NUL-terminated C string, because bytes literals
// and slices may contain NUL bytes.

// bytesConst interns one bytes literal payload and returns the module constant
// symbol that holds its bytes.
func (e *emitter) bytesConst(data []byte) string {
	key := string(data)
	if index, ok := e.bytesConsts[key]; ok {
		return fmt.Sprintf("@.bytes%d", index)
	}
	index := len(e.bytesList)
	e.bytesConsts[key] = index
	e.bytesList = append(e.bytesList, append([]byte(nil), data...))
	return fmt.Sprintf("@.bytes%d", index)
}

// bytesIR writes one target-independent IR template, replacing placeholders in
// order. Using placeholders instead of fmt verbs keeps the LLVM percent
// register names readable and impossible to mis-escape.
func (e *emitter) bytesIR(template string, repl ...string) {
	if len(repl) == 0 {
		e.out.WriteString(template)
		return
	}
	e.out.WriteString(strings.NewReplacer(repl...).Replace(template))
}

func (e *emitter) emitBytesSupport(m containerMessages) {
	e.emitBytesCore()
	e.emitBytesMutationSupport()
	e.emitBytesCodecSupport()
}

func (e *emitter) emitBytesCore() {
	e.bytesIR(`define internal i64 @scute_bytes_new(ptr %src, i64 %len) {
entry:
  %total = add i64 %len, 16
  %ptr = call ptr @scute_alloc(i64 %total)
  store i64 @@KIND_BYTES@@, ptr %ptr
  %lenp = getelementptr i64, ptr %ptr, i64 1
  store i64 %len, ptr %lenp
  %has = icmp sgt i64 %len, 0
  br i1 %has, label %copy, label %done
copy:
  %data = getelementptr i8, ptr %ptr, i64 16
  call void @scute_copy_bytes(ptr %data, ptr %src, i64 %len)
  br label %done
done:
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
}

define internal i64 @scute_b_kind(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %check, label %no
check:
  %nonzero = icmp ne i64 %value, 0
  br i1 %nonzero, label %load, label %no
load:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %isbytes = icmp eq i64 %kind, @@KIND_BYTES@@
  %isba = icmp eq i64 %kind, @@KIND_BA@@
  %any = or i1 %isbytes, %isba
  %result = select i1 %any, i64 %kind, i64 0
  ret i64 %result
no:
  ret i64 0
}

define internal i64 @scute_bytes_kind(i64 %value) {
entry:
  %result = call i64 @scute_b_kind(i64 %value)
  ret i64 %result
}

define internal i64 @scute_is_bytearray(i64 %value) {
entry:
  %kind = call i64 @scute_b_kind(i64 %value)
  %isba = icmp eq i64 %kind, @@KIND_BA@@
  %raw = zext i1 %isba to i64
  ret i64 %raw
}

define internal i64 @scute_b_len(i64 %value) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %ptr, i64 1
  %len = load i64, ptr %lenp
  ret i64 %len
}

define internal ptr @scute_b_data(i64 %value) {
entry:
  %kind = call i64 @scute_b_kind(i64 %value)
  %isbytes = icmp eq i64 %kind, @@KIND_BYTES@@
  br i1 %isbytes, label %bytes_data, label %array_data
bytes_data:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %data = getelementptr i8, ptr %ptr, i64 16
  ret ptr %data
array_data:
  %addr2 = and i64 %value, -8
  %ptr2 = inttoptr i64 %addr2 to ptr
  %datap = getelementptr i64, ptr %ptr2, i64 3
  %data2 = load ptr, ptr %datap
  ret ptr %data2
}

define internal i64 @scute_b_alloc_result(i64 %kind, ptr %src, i64 %len) {
entry:
  %isba = icmp eq i64 %kind, @@KIND_BA@@
  br i1 %isba, label %make_ba, label %make_bytes
make_ba:
  %ba = call i64 @scute_bytearray_new(ptr %src, i64 %len)
  ret i64 %ba
make_bytes:
  %bytes = call i64 @scute_bytes_new(ptr %src, i64 %len)
  ret i64 %bytes
}

define internal i64 @scute_bytes_empty_kind(i64 %kind) {
entry:
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr null, i64 0)
  ret i64 %result
}

define internal i64 @scute_bytes_equal(i64 %a, i64 %b) {
entry:
  %alen = call i64 @scute_b_len(i64 %a)
  %blen = call i64 @scute_b_len(i64 %b)
  %different = icmp ne i64 %alen, %blen
  br i1 %different, label %false, label %setup
setup:
  %ap = call ptr @scute_b_data(i64 %a)
  %bp = call ptr @scute_b_data(i64 %b)
  br label %loop
loop:
  %i = phi i64 [ 0, %setup ], [ %inext, %next ]
  %done = icmp sge i64 %i, %alen
  br i1 %done, label %true, label %body
body:
  %app = getelementptr i8, ptr %ap, i64 %i
  %ac = load i8, ptr %app
  %bpp = getelementptr i8, ptr %bp, i64 %i
  %bc = load i8, ptr %bpp
  %same = icmp eq i8 %ac, %bc
  br i1 %same, label %next, label %false
next:
  %inext = add i64 %i, 1
  br label %loop
true:
  ret i64 1
false:
  ret i64 0
}

define internal i64 @scute_bytes_compare(i64 %a, i64 %b) {
entry:
  %alen = call i64 @scute_b_len(i64 %a)
  %blen = call i64 @scute_b_len(i64 %b)
  %a_shorter = icmp slt i64 %alen, %blen
  %minlen = select i1 %a_shorter, i64 %alen, i64 %blen
  %ap = call ptr @scute_b_data(i64 %a)
  %bp = call ptr @scute_b_data(i64 %b)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %next ]
  %done = icmp sge i64 %i, %minlen
  br i1 %done, label %lengths, label %body
body:
  %app = getelementptr i8, ptr %ap, i64 %i
  %ac = load i8, ptr %app
  %bpp = getelementptr i8, ptr %bp, i64 %i
  %bc = load i8, ptr %bpp
  %same = icmp eq i8 %ac, %bc
  br i1 %same, label %next, label %diff
diff:
  %less_byte = icmp ult i8 %ac, %bc
  br i1 %less_byte, label %less, label %greater
next:
  %inext = add i64 %i, 1
  br label %loop
lengths:
  %len_less = icmp slt i64 %alen, %blen
  br i1 %len_less, label %less, label %check_greater
check_greater:
  %len_greater = icmp sgt i64 %alen, %blen
  br i1 %len_greater, label %greater, label %equal
less:
  ret i64 -1
greater:
  ret i64 1
equal:
  ret i64 0
}

define internal i64 @scute_bytes_find(ptr %hay, i64 %hlen, ptr %needle, i64 %nlen, i64 %from) {
entry:
  %empty_needle = icmp eq i64 %nlen, 0
  br i1 %empty_needle, label %empty_case, label %nonempty
empty_case:
  %from_small = icmp sle i64 %from, %hlen
  %from_nonneg = icmp sge i64 %from, 0
  %empty_ok = and i1 %from_small, %from_nonneg
  br i1 %empty_ok, label %ret_from, label %miss
ret_from:
  ret i64 %from
nonempty:
  %neg_from = icmp slt i64 %from, 0
  %start = select i1 %neg_from, i64 0, i64 %from
  %limit = sub i64 %hlen, %nlen
  br label %outer
outer:
  %i = phi i64 [ %start, %nonempty ], [ %inext, %next ]
  %too_far = icmp sgt i64 %i, %limit
  br i1 %too_far, label %miss, label %try
try:
  %j = phi i64 [ 0, %outer ], [ %jnext, %matched ]
  %jdone = icmp eq i64 %j, %nlen
  br i1 %jdone, label %hit, label %compare
compare:
  %total = add i64 %i, %j
  %hp = getelementptr i8, ptr %hay, i64 %total
  %hc = load i8, ptr %hp
  %np = getelementptr i8, ptr %needle, i64 %j
  %nc = load i8, ptr %np
  %same = icmp eq i8 %hc, %nc
  br i1 %same, label %matched, label %next
matched:
  %jnext = add i64 %j, 1
  br label %try
next:
  %inext = add i64 %i, 1
  br label %outer
hit:
  ret i64 %i
miss:
  ret i64 -1
}

define internal i64 @scute_bytes_contains(i64 %needle, i64 %hay) {
entry:
  %ntag = and i64 %needle, 7
  %is_int = icmp eq i64 %ntag, 1
  %is_bool = icmp eq i64 %ntag, 2
  %is_num = or i1 %is_int, %is_bool
  br i1 %is_num, label %int_path, label %check_bytes
int_path:
  %raw = ashr i64 %needle, 3
  %low = icmp slt i64 %raw, 0
  %high = icmp sgt i64 %raw, 255
  %bad_num = or i1 %low, %high
  br i1 %bad_num, label %int_bad, label %int_scan_setup
int_bad:
  call void @scute_raise(ptr @@MSG_BYTE_RANGE@@)
  ret i64 0
int_scan_setup:
  %hlen = call i64 @scute_b_len(i64 %hay)
  %hdata = call ptr @scute_b_data(i64 %hay)
  br label %int_loop
int_loop:
  %ii = phi i64 [ 0, %int_scan_setup ], [ %iinext, %int_next ]
  %idone = icmp sge i64 %ii, %hlen
  br i1 %idone, label %not_found, label %int_body
int_body:
  %ip = getelementptr i8, ptr %hdata, i64 %ii
  %ib = load i8, ptr %ip
  %ibraw = zext i8 %ib to i64
  %imatch = icmp eq i64 %ibraw, %raw
  br i1 %imatch, label %found, label %int_next
int_next:
  %iinext = add i64 %ii, 1
  br label %int_loop
check_bytes:
  %nk = call i64 @scute_b_kind(i64 %needle)
  %is_buf = icmp ne i64 %nk, 0
  br i1 %is_buf, label %bytes_path, label %type_bad
bytes_path:
  %haylen = call i64 @scute_b_len(i64 %hay)
  %haydata = call ptr @scute_b_data(i64 %hay)
  %nlen = call i64 @scute_b_len(i64 %needle)
  %ndata = call ptr @scute_b_data(i64 %needle)
  %pos = call i64 @scute_bytes_find(ptr %haydata, i64 %haylen, ptr %ndata, i64 %nlen, i64 0)
  %hit = icmp sge i64 %pos, 0
  br i1 %hit, label %found, label %not_found
type_bad:
  call void @scute_raise(ptr @@MSG_CONTAINS@@)
  ret i64 0
found:
  ret i64 1
not_found:
  ret i64 0
}

define internal i8 @scute_bytes_choose_quote(ptr %data, i64 %len) {
entry:
  br label %scan
scan:
  %i = phi i64 [ 0, %entry ], [ %inext, %body ]
  %has_single = phi i64 [ 0, %entry ], [ %hs, %body ]
  %has_double = phi i64 [ 0, %entry ], [ %hd, %body ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %decide, label %body
body:
  %p = getelementptr i8, ptr %data, i64 %i
  %ch = load i8, ptr %p
  %is_single = icmp eq i8 %ch, 39
  %is_double = icmp eq i8 %ch, 34
  %s0 = zext i1 %is_single to i64
  %d0 = zext i1 %is_double to i64
  %hs = or i64 %has_single, %s0
  %hd = or i64 %has_double, %d0
  %inext = add i64 %i, 1
  br label %scan
decide:
  %single_nz = icmp ne i64 %has_single, 0
  %double_nz = icmp ne i64 %has_double, 0
  %prefer_double = and i1 %single_nz, %double_nz
  %use_double = xor i1 %prefer_double, true
  %both = and i1 %single_nz, %use_double
  %quote = select i1 %both, i8 34, i8 39
  ret i8 %quote
}

define internal i64 @scute_bytes_repr_body(ptr %data, i64 %len, ptr %buf, i64 %pos, i8 %quote) {
entry:
  %q64 = zext i8 %quote to i64
  %open = call i64 @scute_repr_putc(ptr %buf, i64 %pos, i8 %quote)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %next ]
  %p = phi i64 [ %open, %entry ], [ %pnext, %next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %close, label %body
body:
  %bp = getelementptr i8, ptr %data, i64 %i
  %ch = load i8, ptr %bp
  %raw = zext i8 %ch to i64
  %is_quote = icmp eq i64 %raw, %q64
  %is_backslash = icmp eq i64 %raw, 92
  %is_newline = icmp eq i64 %raw, 10
  %is_cr = icmp eq i64 %raw, 13
  %is_tab = icmp eq i64 %raw, 9
  %print_low = icmp uge i64 %raw, 32
  %print_high = icmp ule i64 %raw, 126
  %is_print = and i1 %print_low, %print_high
  %special0 = or i1 %is_quote, %is_backslash
  %special1 = or i1 %is_newline, %is_cr
  %special2 = or i1 %special1, %is_tab
  %special = or i1 %special0, %special2
  br i1 %special, label %simple, label %check_print
check_print:
  br i1 %is_print, label %plain, label %hex
plain:
  %pp = call i64 @scute_repr_putc(ptr %buf, i64 %p, i8 %ch)
  br label %next
simple:
  %bs = call i64 @scute_repr_putc(ptr %buf, i64 %p, i8 92)
  %esc0 = select i1 %is_quote, i64 %raw, i64 92
  %esc1 = select i1 %is_newline, i64 110, i64 %esc0
  %esc2 = select i1 %is_cr, i64 114, i64 %esc1
  %esc3 = select i1 %is_tab, i64 116, i64 %esc2
  %esc8 = trunc i64 %esc3 to i8
  %sp = call i64 @scute_repr_putc(ptr %buf, i64 %bs, i8 %esc8)
  br label %next
hex:
  %hbs = call i64 @scute_repr_putc(ptr %buf, i64 %p, i8 92)
  %xp = call i64 @scute_repr_putc(ptr %buf, i64 %hbs, i8 120)
  %hi = lshr i64 %raw, 4
  %hip = getelementptr [17 x i8], ptr @.scute_hex, i64 0, i64 %hi
  %hic = load i8, ptr %hip
  %hp = call i64 @scute_repr_putc(ptr %buf, i64 %xp, i8 %hic)
  %lo = and i64 %raw, 15
  %lop = getelementptr [17 x i8], ptr @.scute_hex, i64 0, i64 %lo
  %loc = load i8, ptr %lop
  %lp = call i64 @scute_repr_putc(ptr %buf, i64 %hp, i8 %loc)
  br label %next
next:
  %pnext = phi i64 [ %pp, %plain ], [ %sp, %simple ], [ %lp, %hex ]
  %inext = add i64 %i, 1
  br label %loop
close:
  %closep = call i64 @scute_repr_putc(ptr %buf, i64 %p, i8 %quote)
  ret i64 %closep
}

define internal i64 @scute_bytes_repr_into(i64 %value, ptr %buf, i64 %pos) {
entry:
  %kind = call i64 @scute_b_kind(i64 %value)
  %isba = icmp eq i64 %kind, @@KIND_BA@@
  %data = call ptr @scute_b_data(i64 %value)
  %len = call i64 @scute_b_len(i64 %value)
  %quote = call i8 @scute_bytes_choose_quote(ptr %data, i64 %len)
  br i1 %isba, label %ba_pre, label %write_b
ba_pre:
  %pre = call i64 @scute_repr_cstr(ptr @@BA_OPEN@@, ptr %buf, i64 %pos)
  br label %write_b
write_b:
  %startpos = phi i64 [ %pos, %entry ], [ %pre, %ba_pre ]
  %bpos = call i64 @scute_repr_putc(ptr %buf, i64 %startpos, i8 98)
  %bodypos = call i64 @scute_bytes_repr_body(ptr %data, i64 %len, ptr %buf, i64 %bpos, i8 %quote)
  br i1 %isba, label %ba_post, label %done
ba_post:
  %post = call i64 @scute_repr_putc(ptr %buf, i64 %bodypos, i8 41)
  br label %done
done:
  %final = phi i64 [ %bodypos, %write_b ], [ %post, %ba_post ]
  ret i64 %final
}

define internal i64 @scute_bytes_index_int(i64 %index) {
entry:
  %tag = and i64 %index, 7
  %is_int = icmp eq i64 %tag, 1
  %is_bool = icmp eq i64 %tag, 2
  %ok = or i1 %is_int, %is_bool
  br i1 %ok, label %convert, label %bad
convert:
  %raw = ashr i64 %index, 3
  ret i64 %raw
bad:
  call void @scute_raise(ptr @@MSG_INDEX_TYPE@@)
  ret i64 0
}

define internal i64 @scute_bytes_item(i64 %value, i64 %index) {
entry:
  %raw = call i64 @scute_bytes_index_int(i64 %index)
  %pending = load i64, ptr @.scute_pending_exception
  %raised = icmp ne i64 %pending, 0
  br i1 %raised, label %fail, label %bounds
bounds:
  %len = call i64 @scute_b_len(i64 %value)
  %negative = icmp slt i64 %raw, 0
  %shifted = add i64 %raw, %len
  %use = select i1 %negative, i64 %shifted, i64 %raw
  %below = icmp slt i64 %use, 0
  %above = icmp sge i64 %use, %len
  %out = or i1 %below, %above
  br i1 %out, label %bad, label %ok
ok:
  %data = call ptr @scute_b_data(i64 %value)
  %dp = getelementptr i8, ptr %data, i64 %use
  %ch = load i8, ptr %dp
  %rawbyte = zext i8 %ch to i64
  %tagged = call i64 @scute_tag_int(i64 %rawbyte)
  ret i64 %tagged
bad:
  %kind = call i64 @scute_b_kind(i64 %value)
  %isba = icmp eq i64 %kind, @@KIND_BA@@
  %msg = select i1 %isba, ptr @@MSG_BA_INDEX@@, ptr @@MSG_BYTES_INDEX@@
  call void @scute_raise(ptr %msg)
  ret i64 3
fail:
  ret i64 3
}

define internal i64 @scute_bytes_slice(i64 %value, i64 %slice) {
entry:
  %kind = call i64 @scute_b_kind(i64 %value)
  %len = call i64 @scute_b_len(i64 %value)
  %data = call ptr @scute_b_data(i64 %value)
  %bounds = alloca i64, i32 3
  %count = call i64 @scute_slice_bounds(i64 %slice, i64 %len, ptr %bounds)
  %startp = getelementptr i64, ptr %bounds, i64 0
  %start = load i64, ptr %startp
  %stepp = getelementptr i64, ptr %bounds, i64 2
  %step = load i64, ptr %stepp
  %tmp = call ptr @scute_alloc(i64 %count)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %body ]
  %done = icmp sge i64 %i, %count
  br i1 %done, label %finish, label %body
body:
  %delta = mul i64 %i, %step
  %idx = add i64 %start, %delta
  %sp = getelementptr i8, ptr %data, i64 %idx
  %ch = load i8, ptr %sp
  %dp = getelementptr i8, ptr %tmp, i64 %i
  store i8 %ch, ptr %dp
  %inext = add i64 %i, 1
  br label %loop
finish:
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %count)
  ret i64 %result
}

define internal i64 @scute_bytes_concat(i64 %a, i64 %b, i64 %kind) {
entry:
  %alen = call i64 @scute_b_len(i64 %a)
  %blen = call i64 @scute_b_len(i64 %b)
  %total = add i64 %alen, %blen
  %overflow = icmp ult i64 %total, %alen
  br i1 %overflow, label %too_large, label %setup
setup:
  %adata = call ptr @scute_b_data(i64 %a)
  %bdata = call ptr @scute_b_data(i64 %b)
  %tmp = call ptr @scute_alloc(i64 %total)
  %has_a = icmp sgt i64 %alen, 0
  br i1 %has_a, label %copy_a, label %copy_b_setup
copy_a:
  call void @scute_copy_bytes(ptr %tmp, ptr %adata, i64 %alen)
  br label %copy_b_setup
copy_b_setup:
  %bstart = getelementptr i8, ptr %tmp, i64 %alen
  %has_b = icmp sgt i64 %blen, 0
  br i1 %has_b, label %copy_b, label %finish
copy_b:
  call void @scute_copy_bytes(ptr %bstart, ptr %bdata, i64 %blen)
  br label %finish
finish:
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %total)
  ret i64 %result
too_large:
  call void @scute_raise(ptr @@MSG_REPEAT_TOO_LARGE@@)
  ret i64 3
}

define internal i64 @scute_bytes_repeat(i64 %value, i64 %count) {
entry:
  %raw = ashr i64 %count, 3
  %len = call i64 @scute_b_len(i64 %value)
  %nonpositive = icmp sle i64 %raw, 0
  %empty_len = icmp eq i64 %len, 0
  %empty = or i1 %nonpositive, %empty_len
  br i1 %empty, label %make_empty, label %check_size
check_size:
  %too_many = icmp sgt i64 %raw, 1073741824
  br i1 %too_many, label %too_large, label %multiply
multiply:
  %total = mul i64 %len, %raw
  %quotient = sdiv i64 %total, %raw
  %bad_mul = icmp ne i64 %quotient, %len
  br i1 %bad_mul, label %too_large, label %setup
setup:
  %data = call ptr @scute_b_data(i64 %value)
  %kind = call i64 @scute_b_kind(i64 %value)
  %tmp = call ptr @scute_alloc(i64 %total)
  br label %outer
outer:
  %k = phi i64 [ 0, %setup ], [ %knext, %copy_done ]
  %kdone = icmp sge i64 %k, %raw
  br i1 %kdone, label %finish, label %inner_setup
inner_setup:
  %koff = mul i64 %k, %len
  %dst0 = getelementptr i8, ptr %tmp, i64 %koff
  br label %inner
inner:
  %j = phi i64 [ 0, %inner_setup ], [ %jnext, %inner_copy ]
  %jdone = icmp sge i64 %j, %len
  br i1 %jdone, label %copy_done, label %inner_copy
inner_copy:
  %sp = getelementptr i8, ptr %data, i64 %j
  %ch = load i8, ptr %sp
  %dp = getelementptr i8, ptr %dst0, i64 %j
  store i8 %ch, ptr %dp
  %jnext = add i64 %j, 1
  br label %inner
copy_done:
  %knext = add i64 %k, 1
  br label %outer
finish:
  %result = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %total)
  ret i64 %result
make_empty:
  %kind0 = call i64 @scute_b_kind(i64 %value)
  %eresult = call i64 @scute_bytes_empty_kind(i64 %kind0)
  ret i64 %eresult
too_large:
  call void @scute_raise(ptr @@MSG_REPEAT_TOO_LARGE@@)
  ret i64 3
}

define internal { i64, i64 } @scute_inplace_override(i64 %op, i64 %a, i64 %b) {
entry:
  %is_add = icmp eq i64 %op, 0
  br i1 %is_add, label %check, label %no
check:
  %akind = call i64 @scute_b_kind(i64 %a)
  %isba = icmp eq i64 %akind, @@KIND_BA@@
  br i1 %isba, label %check_b, label %no
check_b:
  %bkind = call i64 @scute_b_kind(i64 %b)
  %bok = icmp ne i64 %bkind, 0
  br i1 %bok, label %yes, label %no
yes:
  %result = call i64 @scute_bytearray_iadd(i64 %a, i64 %b)
  %p0 = insertvalue { i64, i64 } undef, i64 1, 0
  %p1 = insertvalue { i64, i64 } %p0, i64 %result, 1
  ret { i64, i64 } %p1
no:
  %z0 = insertvalue { i64, i64 } undef, i64 0, 0
  %z1 = insertvalue { i64, i64 } %z0, i64 3, 1
  ret { i64, i64 } %z1
}
`, "@@KIND_BYTES@@", fmt.Sprintf("%d", containerKindBytes),
		"@@KIND_BA@@", fmt.Sprintf("%d", containerKindByteArray),
		"@@BA_OPEN@@", e.str("bytearray("),
		"@@MSG_BYTE_RANGE@@", e.str("ValueError: byte must be in range(0, 256)"),
		"@@MSG_CONTAINS@@", e.str("TypeError: 'in <bytes>' requires int or bytes-like object"),
		"@@MSG_INDEX_TYPE@@", e.str("TypeError: byte indices must be integers"),
		"@@MSG_BA_INDEX@@", e.str("IndexError: bytearray index out of range"),
		"@@MSG_BYTES_INDEX@@", e.str("IndexError: bytes index out of range"),
		"@@MSG_REPEAT_TOO_LARGE@@", e.str("OverflowError: sequence repetition is too large"),
	)
}
