package native

// Exact integer operator dispatch for all integer binary operators.

const bigIntNumericIR = `; scute_numeric_binary is the exact integer layer for every integer binary
; operator. Small operands are evaluated in i128 (or exact i64 rules) and a
; result outside the tagged payload is promoted; big operands use the limb
; helpers above. All results are demoted when they fit again.
define internal i64 @scute_numeric_binary(i64 %op, i64 %a, i64 %b) {
entry:
  %is_pow = icmp eq i64 %op, 6
  br i1 %is_pow, label %pow_dispatch, label %dispatch
pow_dispatch:
  %pow_value = call i64 @scute_int_pow(i64 %a, i64 %b)
  ret i64 %pow_value
dispatch:
  %a_big_raw = call i64 @scute_is_bigint(i64 %a)
  %b_big_raw = call i64 @scute_is_bigint(i64 %b)
  %a_big = icmp ne i64 %a_big_raw, 0
  %b_big = icmp ne i64 %b_big_raw, 0
  %any_big = or i1 %a_big, %b_big
  br i1 %any_big, label %big, label %small
small:
  %araw = ashr i64 %a, 3
  %braw = ashr i64 %b, 3
  switch i64 %op, label %small_unknown [
    i64 0, label %s_add
    i64 1, label %s_sub
    i64 2, label %s_mul
    i64 5, label %s_mod
    i64 6, label %s_pow
    i64 7, label %s_shl
    i64 8, label %s_shr
    i64 9, label %s_or
    i64 10, label %s_xor
    i64 11, label %s_and
    i64 12, label %s_floordiv
  ]
s_add:
  %aw = sext i64 %araw to i128
  %bw = sext i64 %braw to i128
  %vadd = add i128 %aw, %bw
  br label %small_range
s_sub:
  %aw2 = sext i64 %araw to i128
  %bw2 = sext i64 %braw to i128
  %vsub = sub i128 %aw2, %bw2
  br label %small_range
s_mul:
  %aw3 = sext i64 %araw to i128
  %bw3 = sext i64 %braw to i128
  %vmul = mul i128 %aw3, %bw3
  br label %small_range
small_range:
  %val = phi i128 [ %vadd, %s_add ], [ %vsub, %s_sub ], [ %vmul, %s_mul ]
  %hi = icmp sgt i128 %val, 1152921504606846975
  %lo = icmp slt i128 %val, -1152921504606846976
  %bad = or i1 %hi, %lo
  br i1 %bad, label %big, label %small_pack
small_pack:
  %rawv = trunc i128 %val to i64
  %shiftedv = shl i64 %rawv, 3
  %taggedv = or i64 %shiftedv, 1
  ret i64 %taggedv
s_mod:
  %mzero = icmp eq i64 %braw, 0
  br i1 %mzero, label %div_zero, label %m_ok
m_ok:
  %mq = sdiv i64 %araw, %braw
  %mprod = mul i64 %mq, %braw
  %mr = sub i64 %araw, %mprod
  %mrz = icmp eq i64 %mr, 0
  %mrnz = xor i1 %mrz, true
  %mrneg = icmp slt i64 %mr, 0
  %mbneg = icmp slt i64 %braw, 0
  %mdiff = xor i1 %mrneg, %mbneg
  %madjust = and i1 %mrnz, %mdiff
  %madjusted = add i64 %mr, %braw
  %mfinal = select i1 %madjust, i64 %madjusted, i64 %mr
  %mtag = call i64 @scute_tag_int(i64 %mfinal)
  ret i64 %mtag
s_floordiv:
  %fzero = icmp eq i64 %braw, 0
  br i1 %fzero, label %div_zero, label %f_ok
f_ok:
  %fcand = sdiv i64 %araw, %braw
  %fprod = mul i64 %fcand, %braw
  %fr = sub i64 %araw, %fprod
  %frz = icmp eq i64 %fr, 0
  %frnz = xor i1 %frz, true
  %frneg = icmp slt i64 %fr, 0
  %fbneg = icmp slt i64 %braw, 0
  %fdiff = xor i1 %frneg, %fbneg
  %fadjust = and i1 %frnz, %fdiff
  %fcanddown = sub i64 %fcand, 1
  %fq = select i1 %fadjust, i64 %fcanddown, i64 %fcand
  %fhi = icmp sgt i64 %fq, 1152921504606846975
  %flo = icmp slt i64 %fq, -1152921504606846976
  %fbad = or i1 %fhi, %flo
  br i1 %fbad, label %big, label %f_pack
f_pack:
  %fshift = shl i64 %fq, 3
  %ftag = or i64 %fshift, 1
  ret i64 %ftag
s_pow:
  %powneg = icmp slt i64 %braw, 0
  br i1 %powneg, label %small_unknown, label %big
s_shl:
  %shnegc = icmp slt i64 %braw, 0
  br i1 %shnegc, label %shift_negative, label %sh_check
sh_check:
  %shzero = icmp eq i64 %araw, 0
  br i1 %shzero, label %sh_zero, label %sh_bigcheck
sh_bigcheck:
  %shbig = icmp sgt i64 %braw, 61
  br i1 %shbig, label %big, label %sh_compute
sh_compute:
  %shext = sext i64 %araw to i128
  %shamt = zext i64 %braw to i128
  %shval = shl i128 %shext, %shamt
  %shhi = icmp sgt i128 %shval, 1152921504606846975
  %shlo = icmp slt i128 %shval, -1152921504606846976
  %shbad = or i1 %shhi, %shlo
  br i1 %shbad, label %big, label %sh_pack
sh_pack:
  %shraw = trunc i128 %shval to i64
  %shshift = shl i64 %shraw, 3
  %shtag = or i64 %shshift, 1
  ret i64 %shtag
sh_zero:
  ret i64 1
s_shr:
  %shrnegc = icmp slt i64 %braw, 0
  br i1 %shrnegc, label %shift_negative, label %shr_check
shr_check:
  %shrlots = icmp sgt i64 %braw, 62
  br i1 %shrlots, label %shr_large, label %shr_compute
shr_compute:
  %shrval = ashr i64 %araw, %braw
  %shrtag = call i64 @scute_tag_int(i64 %shrval)
  ret i64 %shrtag
shr_large:
  %shrnegv = icmp slt i64 %araw, 0
  %shrres = select i1 %shrnegv, i64 -1, i64 0
  %shrltag = call i64 @scute_tag_int(i64 %shrres)
  ret i64 %shrltag
s_or:
  %orv = or i64 %araw, %braw
  %ortag = call i64 @scute_tag_int(i64 %orv)
  ret i64 %ortag
s_xor:
  %xorv = xor i64 %araw, %braw
  %xortag = call i64 @scute_tag_int(i64 %xorv)
  ret i64 %xortag
s_and:
  %andv = and i64 %araw, %braw
  %andtag = call i64 @scute_tag_int(i64 %andv)
  ret i64 %andtag
small_unknown:
  %delegated = call i64 @scute_rt_binary(i64 %op, i64 %a, i64 %b)
  ret i64 %delegated
big:
  %ac = call i64 @scute_bigint_coerce(i64 %a)
  %ac_pending = load i64, ptr @.scute_pending_exception
  %ac_raised = icmp ne i64 %ac_pending, 0
  br i1 %ac_raised, label %big_abort, label %coerce_b
coerce_b:
  %bc = call i64 @scute_bigint_coerce(i64 %b)
  %bc_pending = load i64, ptr @.scute_pending_exception
  %bc_raised = icmp ne i64 %bc_pending, 0
  br i1 %bc_raised, label %big_abort, label %big_dispatch
big_dispatch:
  switch i64 %op, label %big_unknown [
    i64 0, label %b_add
    i64 1, label %b_sub
    i64 2, label %b_mul
    i64 5, label %b_mod
    i64 6, label %b_pow
    i64 7, label %b_shl
    i64 8, label %b_shr
    i64 9, label %b_or
    i64 10, label %b_xor
    i64 11, label %b_and
    i64 12, label %b_floordiv
  ]
b_add:
  %r_add = call i64 @scute_bigint_add(i64 %ac, i64 %bc)
  br label %big_demote
b_sub:
  %r_sub = call i64 @scute_bigint_sub(i64 %ac, i64 %bc)
  br label %big_demote
b_mul:
  %r_mul = call i64 @scute_bigint_mul(i64 %ac, i64 %bc)
  br label %big_demote
b_mod:
  %pair_m = call { i64, i64 } @scute_bigint_floor_mod(i64 %ac, i64 %bc)
  %r_mod = extractvalue { i64, i64 } %pair_m, 1
  br label %big_demote
b_floordiv:
  %pair_f = call { i64, i64 } @scute_bigint_floor_mod(i64 %ac, i64 %bc)
  %r_div = extractvalue { i64, i64 } %pair_f, 0
  br label %big_demote
b_or:
  %r_or = call i64 @scute_bigint_bitop(i64 9, i64 %ac, i64 %bc)
  br label %big_demote
b_xor:
  %r_xor = call i64 @scute_bigint_bitop(i64 10, i64 %ac, i64 %bc)
  br label %big_demote
b_and:
  %r_and = call i64 @scute_bigint_bitop(i64 11, i64 %ac, i64 %bc)
  br label %big_demote
b_pow:
  %bexp_big_raw = call i64 @scute_is_bigint(i64 %b)
  %bexp_big = icmp ne i64 %bexp_big_raw, 0
  br i1 %bexp_big, label %pow_big_exp, label %pow_small_exp
pow_small_exp:
  %expraw = ashr i64 %b, 3
  %r_pow = call i64 @scute_bigint_pow(i64 %ac, i64 %expraw)
  br label %big_demote
pow_big_exp:
  %bexpaddr = and i64 %b, -8
  %bexpptr = inttoptr i64 %bexpaddr to ptr
  %bexpsignp = getelementptr i64, ptr %bexpptr, i64 1
  %bexpsign = load i64, ptr %bexpsignp
  %bexpneg = icmp eq i64 %bexpsign, 1
  br i1 %bexpneg, label %pow_negative, label %pow_too_large
b_shl:
  %bshift_big_raw = call i64 @scute_is_bigint(i64 %b)
  %bshift_big = icmp ne i64 %bshift_big_raw, 0
  br i1 %bshift_big, label %shift_too_large, label %b_shl_go
b_shl_go:
  %shlcount = ashr i64 %b, 3
  %r_shl = call i64 @scute_bigint_shl(i64 %ac, i64 %shlcount)
  br label %big_demote
b_shr:
  %bshr_big_raw = call i64 @scute_is_bigint(i64 %b)
  %bshr_big = icmp ne i64 %bshr_big_raw, 0
  br i1 %bshr_big, label %shift_too_large, label %b_shr_go
b_shr_go:
  %shrcount = ashr i64 %b, 3
  %r_shr = call i64 @scute_bigint_shr(i64 %ac, i64 %shrcount)
  br label %big_demote
big_demote:
  %bres = phi i64 [ %r_add, %b_add ], [ %r_sub, %b_sub ], [ %r_mul, %b_mul ], [ %r_mod, %b_mod ], [ %r_div, %b_floordiv ], [ %r_or, %b_or ], [ %r_xor, %b_xor ], [ %r_and, %b_and ], [ %r_pow, %pow_small_exp ], [ %r_shl, %b_shl_go ], [ %r_shr, %b_shr_go ]
  %bdemoted = call i64 @scute_bigint_demote(i64 %bres)
  ret i64 %bdemoted
big_abort:
  ret i64 3
big_unknown:
  %bigdelegated = call i64 @scute_rt_binary(i64 %op, i64 %a, i64 %b)
  ret i64 %bigdelegated
div_zero:
  call void @scute_raise(ptr @@DIVZERO@@)
  ret i64 3
shift_negative:
  call void @scute_raise(ptr @@SHIFTNEG@@)
  ret i64 3
shift_too_large:
  call void @scute_raise(ptr @@SHIFTHUGE@@)
  ret i64 3
pow_negative:
  call void @scute_raise(ptr @@POWNEG@@)
  ret i64 3
pow_too_large:
  call void @scute_raise(ptr @@POWHUGE@@)
  ret i64 3
}
`
