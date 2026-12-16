package native

import "fmt"

// Codec support for bytes/bytearray construction, str.encode and
// bytes.decode. Supported codecs are UTF-8 (the default), ASCII and Latin-1,
// with the strict, ignore and replace error handlers. Encoding names are
// matched case-insensitively while ignoring '-' and '_', matching CPython's
// spelling normalization for the supported aliases. Every failure raises an
// explicit catchable LookupError, TypeError or UnicodeError.

func (e *emitter) emitBytesCodecSupport() {
	e.line(`@.codec_utf8 = private unnamed_addr constant [5 x i8] c"utf8\00", align 1`)
	e.line(`@.codec_u8 = private unnamed_addr constant [3 x i8] c"u8\00", align 1`)
	e.line(`@.codec_ascii = private unnamed_addr constant [6 x i8] c"ascii\00", align 1`)
	e.line(`@.codec_usascii = private unnamed_addr constant [8 x i8] c"usascii\00", align 1`)
	e.line(`@.codec_latin1 = private unnamed_addr constant [7 x i8] c"latin1\00", align 1`)
	e.line(`@.codec_iso = private unnamed_addr constant [9 x i8] c"iso88591\00", align 1`)
	e.line(`@.codec_l1 = private unnamed_addr constant [3 x i8] c"l1\00", align 1`)
	e.line(`@.codec_strict = private unnamed_addr constant [7 x i8] c"strict\00", align 1`)
	e.line(`@.codec_ignore = private unnamed_addr constant [7 x i8] c"ignore\00", align 1`)
	e.line(`@.codec_replace = private unnamed_addr constant [8 x i8] c"replace\00", align 1`)
	e.line("")

	e.bytesIR(`define internal i64 @scute_cstr_eq(ptr %a, ptr %b) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %next ]
  %ap = getelementptr i8, ptr %a, i64 %i
  %ac = load i8, ptr %ap
  %bp = getelementptr i8, ptr %b, i64 %i
  %bc = load i8, ptr %bp
  %end_a = icmp eq i8 %ac, 0
  %end_b = icmp eq i8 %bc, 0
  %both_end = and i1 %end_a, %end_b
  br i1 %both_end, label %eq, label %check_end
check_end:
  %any_end = or i1 %end_a, %end_b
  br i1 %any_end, label %neq, label %cmp
cmp:
  %same = icmp eq i8 %ac, %bc
  br i1 %same, label %next, label %neq
next:
  %inext = add i64 %i, 1
  br label %loop
eq:
  ret i64 1
neq:
  ret i64 0
}

define internal i64 @scute_codec_normalize(i64 %name, ptr %buf) {
entry:
  %tag = and i64 %name, 7
  %isstr = icmp eq i64 %tag, 4
  br i1 %isstr, label %go, label %nonstr
go:
  %addr = and i64 %name, -8
  %text = inttoptr i64 %addr to ptr
  %len = call i64 @scute_cstr_bytes(ptr %text)
  %too_long = icmp ugt i64 %len, 31
  br i1 %too_long, label %toolong, label %loop
loop:
  %i = phi i64 [ 0, %go ], [ %inext, %next ]
  %j = phi i64 [ 0, %go ], [ %jnext, %next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %finish, label %body
body:
  %cp = getelementptr i8, ptr %text, i64 %i
  %ch = load i8, ptr %cp
  %is_dash = icmp eq i8 %ch, 45
  %is_under = icmp eq i8 %ch, 95
  %skip = or i1 %is_dash, %is_under
  br i1 %skip, label %next, label %keep
keep:
  %is_upper_a = icmp uge i8 %ch, 65
  %is_upper_z = icmp ule i8 %ch, 90
  %is_upper = and i1 %is_upper_a, %is_upper_z
  %lowered = add i8 %ch, 32
  %outch = select i1 %is_upper, i8 %lowered, i8 %ch
  %dp = getelementptr i8, ptr %buf, i64 %j
  store i8 %outch, ptr %dp
  %jadded = add i64 %j, 1
  br label %next
next:
  %jnext = phi i64 [ %j, %body ], [ %jadded, %keep ]
  %inext = add i64 %i, 1
  br label %loop
finish:
  %nulp = getelementptr i8, ptr %buf, i64 %j
  store i8 0, ptr %nulp
  ret i64 %j
nonstr:
  ret i64 -2
toolong:
  ret i64 -1
}

define internal i64 @scute_codec_code(i64 %name) {
entry:
  %buf = alloca [32 x i8]
  %normlen = call i64 @scute_codec_normalize(i64 %name, ptr %buf)
  %neg = icmp slt i64 %normlen, 0
  br i1 %neg, label %special_bad, label %compare
special_bad:
  %is_nonstr = icmp eq i64 %normlen, -2
  %special = select i1 %is_nonstr, i64 -2, i64 -1
  ret i64 %special
compare:
  %u1 = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_utf8)
  %u2 = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_u8)
  %uor = or i64 %u1, %u2
  %is_utf = icmp ne i64 %uor, 0
  br i1 %is_utf, label %ret_utf8, label %try_ascii
try_ascii:
  %a1 = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_ascii)
  %a2 = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_usascii)
  %aor = or i64 %a1, %a2
  %is_ascii = icmp ne i64 %aor, 0
  br i1 %is_ascii, label %ret_ascii, label %try_latin
try_latin:
  %l1 = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_latin1)
  %l2 = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_iso)
  %l3 = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_l1)
  %lor = or i64 %l1, %l2
  %lor2 = or i64 %lor, %l3
  %is_latin = icmp ne i64 %lor2, 0
  br i1 %is_latin, label %ret_latin, label %unknown
ret_utf8:
  ret i64 1
ret_ascii:
  ret i64 2
ret_latin:
  ret i64 3
unknown:
  ret i64 -1
}

define internal i64 @scute_error_code(i64 %name) {
entry:
  %buf = alloca [32 x i8]
  %normlen = call i64 @scute_codec_normalize(i64 %name, ptr %buf)
  %neg = icmp slt i64 %normlen, 0
  br i1 %neg, label %special_bad, label %compare
special_bad:
  %is_nonstr = icmp eq i64 %normlen, -2
  %special = select i1 %is_nonstr, i64 -2, i64 -1
  ret i64 %special
compare:
  %s = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_strict)
  %is_strict = icmp ne i64 %s, 0
  br i1 %is_strict, label %ret_strict, label %try_ignore
try_ignore:
  %g = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_ignore)
  %is_ignore = icmp ne i64 %g, 0
  br i1 %is_ignore, label %ret_ignore, label %try_replace
try_replace:
  %r = call i64 @scute_cstr_eq(ptr %buf, ptr @.codec_replace)
  %is_replace = icmp ne i64 %r, 0
  br i1 %is_replace, label %ret_replace, label %unknown
ret_strict:
  ret i64 0
ret_ignore:
  ret i64 1
ret_replace:
  ret i64 2
unknown:
  ret i64 -1
}

define internal i64 @scute_utf8_valid_width(ptr %data, i64 %len, i64 %i) {
entry:
  %p0 = getelementptr i8, ptr %data, i64 %i
  %b0 = load i8, ptr %p0
  %r0 = zext i8 %b0 to i64
  %ascii = icmp ult i64 %r0, 128
  br i1 %ascii, label %one, label %check2
check2:
  %two_low = icmp uge i64 %r0, 194
  %two_high = icmp ule i64 %r0, 223
  %two_lead = and i1 %two_low, %two_high
  br i1 %two_lead, label %try2, label %check3
try2:
  %i1 = add i64 %i, 1
  %in2 = icmp slt i64 %i1, %len
  br i1 %in2, label %v2, label %bad
v2:
  %p1 = getelementptr i8, ptr %data, i64 %i1
  %b1 = load i8, ptr %p1
  %r1 = zext i8 %b1 to i64
  %m1 = and i64 %r1, 192
  %c1 = icmp eq i64 %m1, 128
  br i1 %c1, label %width2, label %bad
width2:
  ret i64 2
check3:
  %three_low = icmp uge i64 %r0, 224
  %three_high = icmp ule i64 %r0, 239
  %three_lead = and i1 %three_low, %three_high
  br i1 %three_lead, label %try3, label %check4
try3:
  %i2 = add i64 %i, 2
  %in3 = icmp slt i64 %i2, %len
  br i1 %in3, label %v3, label %bad
v3:
  %p1_3 = getelementptr i8, ptr %data, i64 %i
  %b0_3 = load i8, ptr %p1_3
  %r0_3 = zext i8 %b0_3 to i64
  %pa = add i64 %i, 1
  %p2 = getelementptr i8, ptr %data, i64 %pa
  %b1_3 = load i8, ptr %p2
  %r1_3 = zext i8 %b1_3 to i64
  %p3 = getelementptr i8, ptr %data, i64 %i2
  %b2_3 = load i8, ptr %p3
  %r2_3 = zext i8 %b2_3 to i64
  %ma = and i64 %r1_3, 192
  %ca = icmp eq i64 %ma, 128
  %mb = and i64 %r2_3, 192
  %cb = icmp eq i64 %mb, 128
  %cont = and i1 %ca, %cb
  br i1 %cont, label %v3_cp, label %bad
v3_cp:
  %lead = and i64 %r0_3, 15
  %lead_sh = shl i64 %lead, 12
  %mid = and i64 %r1_3, 63
  %mid_sh = shl i64 %mid, 6
  %low = and i64 %r2_3, 63
  %cp0 = or i64 %lead_sh, %mid_sh
  %cp = or i64 %cp0, %low
  %overlong = icmp ult i64 %cp, 2048
  %sur_lo = icmp uge i64 %cp, 55296
  %sur_hi = icmp ule i64 %cp, 57343
  %surrogate = and i1 %sur_lo, %sur_hi
  %bad3 = or i1 %overlong, %surrogate
  br i1 %bad3, label %bad, label %width3
width3:
  ret i64 3
check4:
  %four_low = icmp uge i64 %r0, 240
  %four_high = icmp ule i64 %r0, 244
  %four_lead = and i1 %four_low, %four_high
  br i1 %four_lead, label %try4, label %bad
try4:
  %i4 = add i64 %i, 3
  %in4 = icmp slt i64 %i4, %len
  br i1 %in4, label %v4, label %bad
v4:
  %q0p = getelementptr i8, ptr %data, i64 %i
  %q0 = load i8, ptr %q0p
  %q0r = zext i8 %q0 to i64
  %q1i = add i64 %i, 1
  %q1p = getelementptr i8, ptr %data, i64 %q1i
  %q1 = load i8, ptr %q1p
  %q1r = zext i8 %q1 to i64
  %q2i = add i64 %i, 2
  %q2p = getelementptr i8, ptr %data, i64 %q2i
  %q2 = load i8, ptr %q2p
  %q2r = zext i8 %q2 to i64
  %q3p = getelementptr i8, ptr %data, i64 %i4
  %q3 = load i8, ptr %q3p
  %q3r = zext i8 %q3 to i64
  %qm1 = and i64 %q1r, 192
  %qc1 = icmp eq i64 %qm1, 128
  %qm2 = and i64 %q2r, 192
  %qc2 = icmp eq i64 %qm2, 128
  %qm3 = and i64 %q3r, 192
  %qc3 = icmp eq i64 %qm3, 128
  %qcont = and i1 %qc1, %qc2
  %qcont2 = and i1 %qcont, %qc3
  br i1 %qcont2, label %v4_cp, label %bad
v4_cp:
  %lead4 = and i64 %q0r, 7
  %lead4s = shl i64 %lead4, 18
  %c1m = and i64 %q1r, 63
  %c1s = shl i64 %c1m, 12
  %c2m = and i64 %q2r, 63
  %c2s = shl i64 %c2m, 6
  %c3m = and i64 %q3r, 63
  %cp4a = or i64 %lead4s, %c1s
  %cp4b = or i64 %c2s, %c3m
  %cp4 = or i64 %cp4a, %cp4b
  %too_small = icmp ult i64 %cp4, 65536
  %too_big = icmp ugt i64 %cp4, 1114111
  %bad4 = or i1 %too_small, %too_big
  br i1 %bad4, label %bad, label %width4
width4:
  ret i64 4
one:
  ret i64 1
bad:
  ret i64 0
}

define internal { i64, i64 } @scute_utf8_decode_cp(ptr %src, i64 %off) {
entry:
  %p0 = getelementptr i8, ptr %src, i64 %off
  %b0 = load i8, ptr %p0
  %r0 = zext i8 %b0 to i64
  %ascii = icmp ult i64 %r0, 128
  br i1 %ascii, label %one, label %multi
one:
  %a0 = insertvalue { i64, i64 } undef, i64 %r0, 0
  %a1 = insertvalue { i64, i64 } %a0, i64 1, 1
  ret { i64, i64 } %a1
multi:
  %wide2 = icmp ult i64 %r0, 224
  br i1 %wide2, label %two, label %check3
two:
  %o1 = add i64 %off, 1
  %p1 = getelementptr i8, ptr %src, i64 %o1
  %b1 = load i8, ptr %p1
  %r1 = zext i8 %b1 to i64
  %l1 = and i64 %r0, 31
  %l1s = shl i64 %l1, 6
  %c1 = and i64 %r1, 63
  %cp2 = or i64 %l1s, %c1
  %t0 = insertvalue { i64, i64 } undef, i64 %cp2, 0
  %t1 = insertvalue { i64, i64 } %t0, i64 2, 1
  ret { i64, i64 } %t1
check3:
  %is3 = icmp ult i64 %r0, 240
  br i1 %is3, label %three, label %four
three:
  %o2 = add i64 %off, 1
  %p2 = getelementptr i8, ptr %src, i64 %o2
  %b2 = load i8, ptr %p2
  %r2 = zext i8 %b2 to i64
  %o3 = add i64 %off, 2
  %p3 = getelementptr i8, ptr %src, i64 %o3
  %b3 = load i8, ptr %p3
  %r3 = zext i8 %b3 to i64
  %l3 = and i64 %r0, 15
  %l3s = shl i64 %l3, 12
  %c2 = and i64 %r2, 63
  %c2s = shl i64 %c2, 6
  %c3 = and i64 %r3, 63
  %mid3 = or i64 %l3s, %c2s
  %cp3 = or i64 %mid3, %c3
  %h0 = insertvalue { i64, i64 } undef, i64 %cp3, 0
  %h1 = insertvalue { i64, i64 } %h0, i64 3, 1
  ret { i64, i64 } %h1
four:
  %o4 = add i64 %off, 1
  %p4 = getelementptr i8, ptr %src, i64 %o4
  %b4 = load i8, ptr %p4
  %r4 = zext i8 %b4 to i64
  %o5 = add i64 %off, 2
  %p5 = getelementptr i8, ptr %src, i64 %o5
  %b5 = load i8, ptr %p5
  %r5 = zext i8 %b5 to i64
  %o6 = add i64 %off, 3
  %p6 = getelementptr i8, ptr %src, i64 %o6
  %b6 = load i8, ptr %p6
  %r6 = zext i8 %b6 to i64
  %l4 = and i64 %r0, 7
  %l4s = shl i64 %l4, 18
  %c4 = and i64 %r4, 63
  %c4s = shl i64 %c4, 12
  %c5 = and i64 %r5, 63
  %c5s = shl i64 %c5, 6
  %c6 = and i64 %r6, 63
  %x1 = or i64 %l4s, %c4s
  %x2 = or i64 %c5s, %c6
  %cp4 = or i64 %x1, %x2
  %f0 = insertvalue { i64, i64 } undef, i64 %cp4, 0
  %f1 = insertvalue { i64, i64 } %f0, i64 4, 1
  ret { i64, i64 } %f1
}
`, "@@KIND_BYTES@@", fmt.Sprintf("%d", containerKindBytes),
		"@@KIND_BA@@", fmt.Sprintf("%d", containerKindByteArray))

	e.emitStringEncodeSupport()
	e.emitBytesDecodeSupport()
	e.emitBuiltinBytesSupport()
}

func (e *emitter) emitStringEncodeSupport() {
	e.bytesIR(`define internal i64 @scute_string_encode(i64 %text, i64 %encoding, i64 %errors, i64 %argc) {
entry:
  %has_enc = icmp sge i64 %argc, 1
  br i1 %has_enc, label %enc_arg, label %enc_default
enc_arg:
  %enc_code = call i64 @scute_codec_code(i64 %encoding)
  %enc_nonstr = icmp eq i64 %enc_code, -2
  br i1 %enc_nonstr, label %enc_type_bad, label %enc_check_unknown
enc_type_bad:
  call void @scute_raise(ptr @@MSG_ENC_STR@@)
  ret i64 3
enc_check_unknown:
  %enc_unknown = icmp eq i64 %enc_code, -1
  br i1 %enc_unknown, label %enc_lookup_bad, label %errors_check
enc_lookup_bad:
  call void @scute_raise(ptr @@MSG_UNKNOWN_ENC@@)
  ret i64 3
enc_default:
  br label %errors_check
errors_check:
  %enc_final = phi i64 [ %enc_code, %enc_check_unknown ], [ 1, %enc_default ]
  %has_err = icmp sge i64 %argc, 2
  br i1 %has_err, label %err_arg, label %err_default
err_arg:
  %err_code = call i64 @scute_error_code(i64 %errors)
  %err_nonstr = icmp eq i64 %err_code, -2
  br i1 %err_nonstr, label %err_type_bad, label %err_check_unknown
err_type_bad:
  call void @scute_raise(ptr @@MSG_ERR_STR@@)
  ret i64 3
err_check_unknown:
  %err_unknown = icmp eq i64 %err_code, -1
  br i1 %err_unknown, label %err_lookup_bad, label %err_ready
err_lookup_bad:
  call void @scute_raise(ptr @@MSG_UNKNOWN_ERR@@)
  ret i64 3
err_ready:
  br label %have_codes
err_default:
  br label %have_codes
have_codes:
  %err_final = phi i64 [ %err_code, %err_ready ], [ 0, %err_default ]
  %ttag = and i64 %text, 7
  %is_str = icmp eq i64 %ttag, 4
  br i1 %is_str, label %encode_start, label %text_bad
text_bad:
  call void @scute_raise(ptr @@MSG_TEXT_STR@@)
  ret i64 3
encode_start:
  %addr = and i64 %text, -8
  %p = inttoptr i64 %addr to ptr
  %lenbytes = call i64 @scute_cstr_bytes(ptr %p)
  %out = call ptr @scute_alloc(i64 %lenbytes)
  %is_utf8 = icmp eq i64 %enc_final, 1
  br i1 %is_utf8, label %enc_utf8, label %check_ascii
check_ascii:
  %is_ascii = icmp eq i64 %enc_final, 2
  br i1 %is_ascii, label %ascii_setup, label %latin_setup
enc_utf8:
  %has_u = icmp sgt i64 %lenbytes, 0
  br i1 %has_u, label %utf8_copy, label %utf8_done
utf8_copy:
  call void @scute_copy_bytes(ptr %out, ptr %p, i64 %lenbytes)
  br label %utf8_done
utf8_done:
  br label %make_result
ascii_setup:
  br label %ascii_loop
ascii_loop:
  %ai = phi i64 [ 0, %ascii_setup ], [ %ainext, %ascii_next ]
  %apos = phi i64 [ 0, %ascii_setup ], [ %aposnext, %ascii_next ]
  %adone = icmp sge i64 %ai, %lenbytes
  br i1 %adone, label %ascii_done, label %ascii_body
ascii_body:
  %asrc = getelementptr i8, ptr %p, i64 %ai
  %ab = load i8, ptr %asrc
  %araw = zext i8 %ab to i64
  %a_is_ascii = icmp ult i64 %araw, 128
  br i1 %a_is_ascii, label %ascii_put, label %ascii_nonascii
ascii_put:
  %adst = getelementptr i8, ptr %out, i64 %apos
  store i8 %ab, ptr %adst
  %apos1 = add i64 %apos, 1
  %ai1 = add i64 %ai, 1
  br label %ascii_next
ascii_nonascii:
  %a_ignore = icmp eq i64 %err_final, 1
  br i1 %a_ignore, label %ascii_ignore, label %ascii_try_replace
ascii_try_replace:
  %a_replace = icmp eq i64 %err_final, 2
  br i1 %a_replace, label %ascii_replace, label %ascii_strict_bad
ascii_strict_bad:
  call void @scute_raise(ptr @@MSG_ASCII_ENC@@)
  ret i64 3
ascii_ignore:
  %a_w_i = call i64 @scute_utf8_width(i8 %ab)
  %ai_skip = add i64 %ai, %a_w_i
  br label %ascii_next
ascii_replace:
  %adst2 = getelementptr i8, ptr %out, i64 %apos
  store i8 63, ptr %adst2
  %apos2 = add i64 %apos, 1
  %a_w_r = call i64 @scute_utf8_width(i8 %ab)
  %ai_skip2 = add i64 %ai, %a_w_r
  br label %ascii_next
ascii_next:
  %ainext = phi i64 [ %ai1, %ascii_put ], [ %ai_skip, %ascii_ignore ], [ %ai_skip2, %ascii_replace ]
  %aposnext = phi i64 [ %apos1, %ascii_put ], [ %apos, %ascii_ignore ], [ %apos2, %ascii_replace ]
  br label %ascii_loop
ascii_done:
  br label %make_result
latin_setup:
  br label %latin_loop
latin_loop:
  %li = phi i64 [ 0, %latin_setup ], [ %linext, %latin_next ]
  %lpos = phi i64 [ 0, %latin_setup ], [ %lposnext, %latin_next ]
  %ldone = icmp sge i64 %li, %lenbytes
  br i1 %ldone, label %latin_done, label %latin_body
latin_body:
  %lsrc = getelementptr i8, ptr %p, i64 %li
  %lb = load i8, ptr %lsrc
  %lraw = zext i8 %lb to i64
  %l_ascii = icmp ult i64 %lraw, 128
  br i1 %l_ascii, label %latin_ascii, label %latin_decode
latin_ascii:
  %ldst_a = getelementptr i8, ptr %out, i64 %lpos
  store i8 %lb, ptr %ldst_a
  %lpos_a = add i64 %lpos, 1
  %li_a = add i64 %li, 1
  br label %latin_next
latin_decode:
  %lpair = call { i64, i64 } @scute_utf8_decode_cp(ptr %p, i64 %li)
  %lcp = extractvalue { i64, i64 } %lpair, 0
  %lwidth = extractvalue { i64, i64 } %lpair, 1
  %lfit = icmp ule i64 %lcp, 255
  br i1 %lfit, label %latin_put, label %latin_nonascii
latin_put:
  %lch = trunc i64 %lcp to i8
  %ldst = getelementptr i8, ptr %out, i64 %lpos
  store i8 %lch, ptr %ldst
  %lpos1 = add i64 %lpos, 1
  %li1 = add i64 %li, %lwidth
  br label %latin_next
latin_nonascii:
  %l_ignore = icmp eq i64 %err_final, 1
  br i1 %l_ignore, label %latin_ignore, label %latin_try_replace
latin_try_replace:
  %l_replace = icmp eq i64 %err_final, 2
  br i1 %l_replace, label %latin_replace, label %latin_strict_bad
latin_strict_bad:
  call void @scute_raise(ptr @@MSG_LATIN_ENC@@)
  ret i64 3
latin_ignore:
  %li_skip = add i64 %li, %lwidth
  br label %latin_next
latin_replace:
  %ldst2 = getelementptr i8, ptr %out, i64 %lpos
  store i8 63, ptr %ldst2
  %lpos2 = add i64 %lpos, 1
  %li_skip2 = add i64 %li, %lwidth
  br label %latin_next
latin_next:
  %linext = phi i64 [ %li_a, %latin_ascii ], [ %li1, %latin_put ], [ %li_skip, %latin_ignore ], [ %li_skip2, %latin_replace ]
  %lposnext = phi i64 [ %lpos_a, %latin_ascii ], [ %lpos1, %latin_put ], [ %lpos, %latin_ignore ], [ %lpos2, %latin_replace ]
  br label %latin_loop
latin_done:
  br label %make_result
make_result:
  %outpos = phi i64 [ %lenbytes, %utf8_done ], [ %apos, %ascii_done ], [ %lpos, %latin_done ]
  %result = call i64 @scute_bytes_new(ptr %out, i64 %outpos)
  ret i64 %result
}
`, "@@MSG_ENC_STR@@", e.str("TypeError: encoding must be str"),
		"@@MSG_UNKNOWN_ENC@@", e.str("LookupError: unknown encoding"),
		"@@MSG_ERR_STR@@", e.str("TypeError: errors must be str"),
		"@@MSG_UNKNOWN_ERR@@", e.str("LookupError: unknown error handler name"),
		"@@MSG_TEXT_STR@@", e.str("TypeError: encode() argument must be str"),
		"@@MSG_ASCII_ENC@@", e.str("UnicodeEncodeError: 'ascii' codec can't encode character"),
		"@@MSG_LATIN_ENC@@", e.str("UnicodeEncodeError: 'latin-1' codec can't encode character"))
}

func (e *emitter) emitBytesDecodeSupport() {
	e.bytesIR(`define internal i64 @scute_bytes_decode(i64 %value, i64 %encoding, i64 %errors, i64 %argc) {
entry:
  %vkind = call i64 @scute_b_kind(i64 %value)
  %is_buf = icmp ne i64 %vkind, 0
  br i1 %is_buf, label %args, label %bad_value
bad_value:
  call void @scute_raise(ptr @@MSG_DECODE_TYPE@@)
  ret i64 3
args:
  %has_enc = icmp sge i64 %argc, 1
  br i1 %has_enc, label %enc_arg, label %enc_default
enc_arg:
  %enc_code = call i64 @scute_codec_code(i64 %encoding)
  %enc_nonstr = icmp eq i64 %enc_code, -2
  br i1 %enc_nonstr, label %enc_type_bad, label %enc_check_unknown
enc_type_bad:
  call void @scute_raise(ptr @@MSG_ENC_STR@@)
  ret i64 3
enc_check_unknown:
  %enc_unknown = icmp eq i64 %enc_code, -1
  br i1 %enc_unknown, label %enc_lookup_bad, label %errors_check
enc_lookup_bad:
  call void @scute_raise(ptr @@MSG_UNKNOWN_ENC@@)
  ret i64 3
enc_default:
  br label %errors_check
errors_check:
  %enc_final = phi i64 [ %enc_code, %enc_check_unknown ], [ 1, %enc_default ]
  %has_err = icmp sge i64 %argc, 2
  br i1 %has_err, label %err_arg, label %err_default
err_arg:
  %err_code = call i64 @scute_error_code(i64 %errors)
  %err_nonstr = icmp eq i64 %err_code, -2
  br i1 %err_nonstr, label %err_type_bad, label %err_check_unknown
err_type_bad:
  call void @scute_raise(ptr @@MSG_ERR_STR@@)
  ret i64 3
err_check_unknown:
  %err_unknown = icmp eq i64 %err_code, -1
  br i1 %err_unknown, label %err_lookup_bad, label %err_ready
err_lookup_bad:
  call void @scute_raise(ptr @@MSG_UNKNOWN_ERR@@)
  ret i64 3
err_ready:
  br label %have_codes
err_default:
  br label %have_codes
have_codes:
  %err_final = phi i64 [ %err_code, %err_ready ], [ 0, %err_default ]
  %data = call ptr @scute_b_data(i64 %value)
  %len = call i64 @scute_b_len(i64 %value)
  %cap0 = mul i64 %len, 3
  %cap1 = add i64 %cap0, 1
  %out = call ptr @scute_alloc(i64 %cap1)
  %is_utf8 = icmp eq i64 %enc_final, 1
  br i1 %is_utf8, label %utf8_setup, label %check_ascii
check_ascii:
  %is_ascii = icmp eq i64 %enc_final, 2
  br i1 %is_ascii, label %ascii_setup, label %latin_setup
utf8_setup:
  br label %utf8_loop
utf8_loop:
  %ui = phi i64 [ 0, %utf8_setup ], [ %uinext, %utf8_next ]
  %upos = phi i64 [ 0, %utf8_setup ], [ %uposnext, %utf8_next ]
  %udone = icmp sge i64 %ui, %len
  br i1 %udone, label %utf8_done, label %utf8_body
utf8_body:
  %up = getelementptr i8, ptr %data, i64 %ui
  %u0 = load i8, ptr %up
  %ur = zext i8 %u0 to i64
  %u_ascii = icmp ult i64 %ur, 128
  br i1 %u_ascii, label %utf8_ascii, label %utf8_check
utf8_ascii:
  %udst = getelementptr i8, ptr %out, i64 %upos
  store i8 %u0, ptr %udst
  %upos_a = add i64 %upos, 1
  %ui_a = add i64 %ui, 1
  br label %utf8_next
utf8_check:
  %uwidth = call i64 @scute_utf8_valid_width(ptr %data, i64 %len, i64 %ui)
  %uwidth_zero = icmp eq i64 %uwidth, 0
  br i1 %uwidth_zero, label %utf8_invalid, label %utf8_valid
utf8_valid:
  %udst_v = getelementptr i8, ptr %out, i64 %upos
  %usrc = getelementptr i8, ptr %data, i64 %ui
  call void @scute_copy_bytes(ptr %udst_v, ptr %usrc, i64 %uwidth)
  %upos_v = add i64 %upos, %uwidth
  %ui_v = add i64 %ui, %uwidth
  br label %utf8_next
utf8_invalid:
  %u_ignore = icmp eq i64 %err_final, 1
  br i1 %u_ignore, label %utf8_ignore, label %utf8_try_replace
utf8_try_replace:
  %u_replace = icmp eq i64 %err_final, 2
  br i1 %u_replace, label %utf8_replace, label %utf8_strict_bad
utf8_strict_bad:
  call void @scute_raise(ptr @@MSG_UTF8_DEC@@)
  ret i64 3
utf8_ignore:
  %ui_skip = add i64 %ui, 1
  br label %utf8_next
utf8_replace:
  %urp0 = getelementptr i8, ptr %out, i64 %upos
  store i8 -17, ptr %urp0
  %urp1 = getelementptr i8, ptr %urp0, i64 1
  store i8 -65, ptr %urp1
  %urp2 = getelementptr i8, ptr %urp0, i64 2
  store i8 -67, ptr %urp2
  %upos_r = add i64 %upos, 3
  %ui_skip_r = add i64 %ui, 1
  br label %utf8_next
utf8_next:
  %uinext = phi i64 [ %ui_a, %utf8_ascii ], [ %ui_v, %utf8_valid ], [ %ui_skip, %utf8_ignore ], [ %ui_skip_r, %utf8_replace ]
  %uposnext = phi i64 [ %upos_a, %utf8_ascii ], [ %upos_v, %utf8_valid ], [ %upos, %utf8_ignore ], [ %upos_r, %utf8_replace ]
  br label %utf8_loop
utf8_done:
  br label %decode_finish
ascii_setup:
  br label %ascii_loop
ascii_loop:
  %ai = phi i64 [ 0, %ascii_setup ], [ %ainext, %ascii_next ]
  %apos = phi i64 [ 0, %ascii_setup ], [ %aposnext, %ascii_next ]
  %adone = icmp sge i64 %ai, %len
  br i1 %adone, label %ascii_done, label %ascii_body
ascii_body:
  %ap = getelementptr i8, ptr %data, i64 %ai
  %ab = load i8, ptr %ap
  %ar = zext i8 %ab to i64
  %a_ascii = icmp ult i64 %ar, 128
  br i1 %a_ascii, label %ascii_put, label %ascii_invalid
ascii_put:
  %adst = getelementptr i8, ptr %out, i64 %apos
  store i8 %ab, ptr %adst
  %apos_a = add i64 %apos, 1
  %ai_a = add i64 %ai, 1
  br label %ascii_next
ascii_invalid:
  %a_ignore = icmp eq i64 %err_final, 1
  br i1 %a_ignore, label %ascii_ignore, label %ascii_try_replace
ascii_try_replace:
  %a_replace = icmp eq i64 %err_final, 2
  br i1 %a_replace, label %ascii_replace, label %ascii_strict_bad
ascii_strict_bad:
  call void @scute_raise(ptr @@MSG_ASCII_DEC@@)
  ret i64 3
ascii_ignore:
  %ai_skip = add i64 %ai, 1
  br label %ascii_next
ascii_replace:
  %adst_r = getelementptr i8, ptr %out, i64 %apos
  store i8 -17, ptr %adst_r
  %adst_r1 = getelementptr i8, ptr %adst_r, i64 1
  store i8 -65, ptr %adst_r1
  %adst_r2 = getelementptr i8, ptr %adst_r, i64 2
  store i8 -67, ptr %adst_r2
  %apos_r = add i64 %apos, 3
  %ai_skip_r = add i64 %ai, 1
  br label %ascii_next
ascii_next:
  %ainext = phi i64 [ %ai_a, %ascii_put ], [ %ai_skip, %ascii_ignore ], [ %ai_skip_r, %ascii_replace ]
  %aposnext = phi i64 [ %apos_a, %ascii_put ], [ %apos, %ascii_ignore ], [ %apos_r, %ascii_replace ]
  br label %ascii_loop
ascii_done:
  br label %decode_finish
latin_setup:
  br label %latin_loop
latin_loop:
  %li = phi i64 [ 0, %latin_setup ], [ %linext, %latin_next ]
  %lpos = phi i64 [ 0, %latin_setup ], [ %lposnext, %latin_next ]
  %ldone = icmp sge i64 %li, %len
  br i1 %ldone, label %latin_done, label %latin_body
latin_body:
  %lp = getelementptr i8, ptr %data, i64 %li
  %lb = load i8, ptr %lp
  %lr = zext i8 %lb to i64
  %l_ascii = icmp ult i64 %lr, 128
  br i1 %l_ascii, label %latin_ascii, label %latin_wide
latin_ascii:
  %ldst = getelementptr i8, ptr %out, i64 %lpos
  store i8 %lb, ptr %ldst
  %lpos_a = add i64 %lpos, 1
  %li_a = add i64 %li, 1
  br label %latin_next
latin_wide:
  %lhi = lshr i64 %lr, 6
  %lhi_or = or i64 %lhi, 192
  %lhich = trunc i64 %lhi_or to i8
  %llo = and i64 %lr, 63
  %llo_or = or i64 %llo, 128
  %lloch = trunc i64 %llo_or to i8
  %ldst0 = getelementptr i8, ptr %out, i64 %lpos
  store i8 %lhich, ptr %ldst0
  %ldst1 = getelementptr i8, ptr %ldst0, i64 1
  store i8 %lloch, ptr %ldst1
  %lpos_w = add i64 %lpos, 2
  %li_w = add i64 %li, 1
  br label %latin_next
latin_next:
  %linext = phi i64 [ %li_a, %latin_ascii ], [ %li_w, %latin_wide ]
  %lposnext = phi i64 [ %lpos_a, %latin_ascii ], [ %lpos_w, %latin_wide ]
  br label %latin_loop
latin_done:
  br label %decode_finish
decode_finish:
  %finalpos = phi i64 [ %upos, %utf8_done ], [ %apos, %ascii_done ], [ %lpos, %latin_done ]
  %result = call i64 @scute_str_copy(ptr %out, i64 %finalpos)
  ret i64 %result
}
`, "@@MSG_DECODE_TYPE@@", e.str("TypeError: decode() argument must be bytes or bytearray"),
		"@@MSG_ENC_STR@@", e.str("TypeError: encoding must be str"),
		"@@MSG_UNKNOWN_ENC@@", e.str("LookupError: unknown encoding"),
		"@@MSG_ERR_STR@@", e.str("TypeError: errors must be str"),
		"@@MSG_UNKNOWN_ERR@@", e.str("LookupError: unknown error handler name"),
		"@@MSG_UTF8_DEC@@", e.str("UnicodeDecodeError: 'utf-8' codec can't decode byte"),
		"@@MSG_ASCII_DEC@@", e.str("UnicodeDecodeError: 'ascii' codec can't decode byte"))
}

func (e *emitter) emitBuiltinBytesSupport() {
	e.bytesIR(`define internal i64 @scute_builtin_bytes(i64 %value, i64 %encoding, i64 %errors, i64 %argc, i64 %want) {
entry:
  %want_ba = icmp ne i64 %want, 0
  %kind = select i1 %want_ba, i64 @@KIND_BA@@, i64 @@KIND_BYTES@@
  %noargs = icmp eq i64 %argc, 0
  br i1 %noargs, label %empty, label %dispatch
empty:
  %eresult = call i64 @scute_bytes_empty_kind(i64 %kind)
  ret i64 %eresult
dispatch:
  %tag = and i64 %value, 7
  %is_int = icmp eq i64 %tag, 1
  %is_bool = icmp eq i64 %tag, 2
  %is_num = or i1 %is_int, %is_bool
  br i1 %is_num, label %from_int, label %check_str
check_str:
  %is_str = icmp eq i64 %tag, 4
  br i1 %is_str, label %from_str, label %check_buf
check_buf:
  %vkind = call i64 @scute_b_kind(i64 %value)
  %is_buf = icmp ne i64 %vkind, 0
  br i1 %is_buf, label %from_buf, label %from_iter
from_int:
  %int_many = icmp sgt i64 %argc, 1
  br i1 %int_many, label %enc_without_str, label %int_go
int_go:
  %raw = ashr i64 %value, 3
  %negative = icmp slt i64 %raw, 0
  br i1 %negative, label %neg_count, label %int_large
neg_count:
  call void @scute_raise(ptr @@MSG_NEG_COUNT@@)
  ret i64 3
int_large:
  %huge = icmp sgt i64 %raw, 1073741824
  br i1 %huge, label %count_large, label %zero_setup
count_large:
  call void @scute_raise(ptr @@MSG_COUNT_LARGE@@)
  ret i64 3
zero_setup:
  %tmp = call ptr @scute_alloc(i64 %raw)
  br label %zero_loop
zero_loop:
  %zi = phi i64 [ 0, %zero_setup ], [ %zinext, %zero_body ]
  %zdone = icmp sge i64 %zi, %raw
  br i1 %zdone, label %zero_finish, label %zero_body
zero_body:
  %zp = getelementptr i8, ptr %tmp, i64 %zi
  store i8 0, ptr %zp
  %zinext = add i64 %zi, 1
  br label %zero_loop
zero_finish:
  %iresult = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp, i64 %raw)
  ret i64 %iresult
enc_without_str:
  call void @scute_raise(ptr @@MSG_ENC_NO_STR@@)
  ret i64 3
from_str:
  %str_has_enc = icmp sge i64 %argc, 2
  br i1 %str_has_enc, label %str_encode, label %str_no_encoding
str_no_encoding:
  call void @scute_raise(ptr @@MSG_STR_NO_ENC@@)
  ret i64 3
str_encode:
  %enc_argc = sub i64 %argc, 1
  %encoded = call i64 @scute_string_encode(i64 %value, i64 %encoding, i64 %errors, i64 %enc_argc)
  %epending = load i64, ptr @.scute_pending_exception
  %eraised = icmp ne i64 %epending, 0
  br i1 %eraised, label %propagate_fail, label %str_convert
str_convert:
  %want_bytes = icmp eq i64 %kind, @@KIND_BYTES@@
  br i1 %want_bytes, label %str_bytes, label %str_bytearray
str_bytes:
  ret i64 %encoded
str_bytearray:
  %elen = call i64 @scute_b_len(i64 %encoded)
  %edata = call ptr @scute_b_data(i64 %encoded)
  %baresult = call i64 @scute_bytearray_new(ptr %edata, i64 %elen)
  ret i64 %baresult
from_buf:
  %buf_many = icmp sgt i64 %argc, 1
  br i1 %buf_many, label %enc_without_str, label %buf_go
buf_go:
  %blen = call i64 @scute_b_len(i64 %value)
  %bdata = call ptr @scute_b_data(i64 %value)
  %bresult = call i64 @scute_b_alloc_result(i64 %kind, ptr %bdata, i64 %blen)
  ret i64 %bresult
from_iter:
  %iter_many = icmp sgt i64 %argc, 1
  br i1 %iter_many, label %enc_without_str, label %iter_go
iter_go:
  %list = call i64 @scute_list_from_iterable(i64 %value)
  %lpending = load i64, ptr @.scute_pending_exception
  %lraised = icmp ne i64 %lpending, 0
  br i1 %lraised, label %propagate_fail, label %iter_list
iter_list:
  %laddr = and i64 %list, -8
  %lptr = inttoptr i64 %laddr to ptr
  %llen = load i64, ptr %lptr
  %tmp2 = call ptr @scute_alloc(i64 %llen)
  br label %iter_loop
iter_loop:
  %ii = phi i64 [ 0, %iter_list ], [ %iinext, %iter_next ]
  %idone = icmp sge i64 %ii, %llen
  br i1 %idone, label %iter_finish, label %iter_body
iter_body:
  %eoff = add i64 %ii, 2
  %ep = getelementptr i64, ptr %lptr, i64 %eoff
  %elem = load i64, ptr %ep
  %eraw = call i64 @scute_byte_from_int(i64 %elem)
  %ppending = load i64, ptr @.scute_pending_exception
  %praised = icmp ne i64 %ppending, 0
  br i1 %praised, label %propagate_fail, label %iter_store
iter_store:
  %tch = trunc i64 %eraw to i8
  %tp = getelementptr i8, ptr %tmp2, i64 %ii
  store i8 %tch, ptr %tp
  br label %iter_next
iter_next:
  %iinext = add i64 %ii, 1
  br label %iter_loop
iter_finish:
  %lresult = call i64 @scute_b_alloc_result(i64 %kind, ptr %tmp2, i64 %llen)
  ret i64 %lresult
propagate_fail:
  ret i64 3
}
`, "@@KIND_BYTES@@", fmt.Sprintf("%d", containerKindBytes),
		"@@KIND_BA@@", fmt.Sprintf("%d", containerKindByteArray),
		"@@MSG_NEG_COUNT@@", e.str("ValueError: negative count"),
		"@@MSG_COUNT_LARGE@@", e.str("OverflowError: bytes length is too large"),
		"@@MSG_ENC_NO_STR@@", e.str("TypeError: encoding without a string argument"),
		"@@MSG_STR_NO_ENC@@", e.str("TypeError: string argument without an encoding"))
}
