package native

import "strings"

// Exact numeric semantics shared by the integer and float layers.
//
// The helpers here close the P7.27 gaps without lossy intermediate converts:
//
//   - scute_bigint_cmp_double compares a big integer with a finite, infinite
//     or NaN double exactly, by comparing bit lengths and shifting only the
//     side that needs it. No int -> double or double -> int rounding happens.
//   - scute_bigint_float_cmp orients that comparison when either operand can
//     be the float.
//   - scute_int_true_divide is Python's correctly rounded int/int division.
//     It scales the exact quotient to a 53-bit significand (or the subnormal
//     grid), rounds half to even from the exact remainder and raises
//     OverflowError when CPython does.
//   - scute_int_pow owns every integer ** integer case, including negative
//     exponents (float result via float(base) and float(exponent)), zero and
//     unit bases with arbitrary exponents, and the documented size caps.
//   - scute_float_pow_int is Python's float ** integer power: it raises the
//     exact rational value of the double for |exp| <= 1024 and correctly
//     rounds the result, with repeated squaring only beyond that bound.
//   - scute_float_to_bigint converts an integral double to an exact big
//     integer, so int(1e30) materialises all of its bits instead of failing.
//
// P7.26 caps user-visible results at 2048 limbs (65536 bits). True-division
// scaling uses a larger 4096-limb internal cap, which is sufficient because
// scaling a representable operand adds at most 34 limbs; anything above it
// raises an explicit OverflowError instead of returning a wrong answer.

const exactNumericIR = `; scute_bigint_bit_length returns the bit length of a boxed big integer's
; magnitude; zero has length zero.
define internal i64 @scute_bigint_bit_length(i64 %value) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %zero = icmp eq i64 %len, 0
  br i1 %zero, label %empty, label %top
top:
  %idx = sub i64 %len, 1
  %limbs = getelementptr i64, ptr %ptr, i64 3
  %topp = getelementptr i64, ptr %limbs, i64 %idx
  %topv = load i64, ptr %topp
  br label %count
count:
  %x = phi i64 [ %topv, %top ], [ %xnext, %body ]
  %bits = phi i64 [ 0, %top ], [ %bitsnext, %body ]
  %done = icmp eq i64 %x, 0
  br i1 %done, label %finish, label %body
body:
  %xnext = lshr i64 %x, 1
  %bitsnext = add i64 %bits, 1
  br label %count
finish:
  %base = mul i64 %idx, 32
  %total = add i64 %base, %bits
  ret i64 %total
empty:
  ret i64 0
}

; scute_bigint_cmp_double returns the sign of (big - value) exactly:
; -1, 0, 1, or 2 when value is NaN. big must already be a boxed integer.
define internal i64 @scute_bigint_cmp_double(i64 %big, i64 %value) {
entry:
  %faddr = and i64 %value, -8
  %fptr = inttoptr i64 %faddr to ptr
  %fbits = load i64, ptr %fptr
  %fneg = icmp slt i64 %fbits, 0
  %absbits = and i64 %fbits, 9223372036854775807
  %expfield = lshr i64 %absbits, 52
  %mant = and i64 %fbits, 4503599627370495
  %special = icmp eq i64 %expfield, 2047
  br i1 %special, label %special_case, label %finite
special_case:
  %isnan = icmp ne i64 %mant, 0
  br i1 %isnan, label %nan, label %infinite
nan:
  ret i64 2
infinite:
  br i1 %fneg, label %neg_inf, label %pos_inf
pos_inf:
  ret i64 -1
neg_inf:
  ret i64 1
finite:
  %baddr = and i64 %big, -8
  %bptr = inttoptr i64 %baddr to ptr
  %bsignp = getelementptr i64, ptr %bptr, i64 1
  %bsign = load i64, ptr %bsignp
  %blenp = getelementptr i64, ptr %bptr, i64 2
  %blen = load i64, ptr %blenp
  %bigzero = icmp eq i64 %blen, 0
  %bneg = icmp eq i64 %bsign, 1
  %fzero = icmp eq i64 %absbits, 0
  br i1 %fzero, label %f_zero, label %check_big_zero
f_zero:
  br i1 %bigzero, label %equal, label %big_nonzero
big_nonzero:
  br i1 %bneg, label %less, label %greater
check_big_zero:
  br i1 %bigzero, label %big_zero, label %signs
big_zero:
  br i1 %fneg, label %greater, label %less
signs:
  %samesign = icmp eq i1 %bneg, %fneg
  br i1 %samesign, label %magnitude, label %different
different:
  br i1 %bneg, label %less, label %greater
magnitude:
  %exp64 = add i64 %expfield, 0
  %isnormal = icmp ne i64 %exp64, 0
  %e0 = sub i64 %exp64, 1075
  %e = select i1 %isnormal, i64 %e0, i64 -1074
  %m0 = or i64 %mant, 4503599627370496
  %m = select i1 %isnormal, i64 %m0, i64 %mant
  %absbig = call i64 @scute_bigint_abs(i64 %big)
  %nonneg = icmp sge i64 %e, 0
  br i1 %nonneg, label %shift_float, label %shift_big
shift_float:
  %mbig = call i64 @scute_bigint_from_raw(i64 %m)
  %fbig = call i64 @scute_bigint_shl(i64 %mbig, i64 %e)
  %magcmp = call i64 @scute_bigint_cmp(i64 %absbig, i64 %fbig)
  br label %apply_sign
shift_big:
  %k = sub i64 0, %e
  %bl = call i64 @scute_bigint_bit_length(i64 %absbig)
  %room = add i64 %bl, %k
  %bigger = icmp sgt i64 %room, 53
  br i1 %bigger, label %mag_greater, label %shift_small
mag_greater:
  br label %apply_sign
shift_small:
  %shifted = call i64 @scute_bigint_shl(i64 %absbig, i64 %k)
  %mbig2 = call i64 @scute_bigint_from_raw(i64 %m)
  %magcmp2 = call i64 @scute_bigint_cmp(i64 %shifted, i64 %mbig2)
  br label %apply_sign
apply_sign:
  %mag = phi i64 [ %magcmp, %shift_float ], [ 1, %mag_greater ], [ %magcmp2, %shift_small ]
  %negmag = sub i64 0, %mag
  %result = select i1 %fneg, i64 %negmag, i64 %mag
  ret i64 %result
equal:
  ret i64 0
less:
  ret i64 -1
greater:
  ret i64 1
}

; scute_bigint_float_cmp compares an integer (small or big) with a float and
; returns -1, 0, 1 or 2 for NaN. Exactly one operand must be the float.
define internal i64 @scute_bigint_float_cmp(i64 %a, i64 %b) {
entry:
  %at = and i64 %a, 7
  %a_float = icmp eq i64 %at, 5
  br i1 %a_float, label %a_is_float, label %a_is_integer
a_is_integer:
  %ac = call i64 @scute_bigint_coerce(i64 %a)
  %cmpa = call i64 @scute_bigint_cmp_double(i64 %ac, i64 %b)
  ret i64 %cmpa
a_is_float:
  %bc = call i64 @scute_bigint_coerce(i64 %b)
  %cmpb = call i64 @scute_bigint_cmp_double(i64 %bc, i64 %a)
  %isnan = icmp eq i64 %cmpb, 2
  br i1 %isnan, label %nan_result, label %flip
flip:
  %negated = sub i64 0, %cmpb
  ret i64 %negated
nan_result:
  ret i64 2
}

; scute_bigint_shl_scale is the true-division scaling shift. Operands are at
; most 2048 limbs by construction and scaling adds at most 34 limbs, so a
; 4096-limb cap is always sufficient and avoids the general shift limit.
define internal i64 @scute_bigint_shl_scale(i64 %value, i64 %count) {
entry:
  %negative = icmp slt i64 %count, 0
  br i1 %negative, label %bad_count, label %load
load:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %zero = icmp eq i64 %len, 0
  br i1 %zero, label %return_zero, label %prep
return_zero:
  ret i64 %value
prep:
  %wordshift = udiv i64 %count, 32
  %bitshift = urem i64 %count, 32
  %total = add i64 %len, %wordshift
  %cap = add i64 %total, 1
  %toomany = icmp sgt i64 %cap, 4096
  br i1 %toomany, label %too_large, label %alloc
alloc:
  %res = call ptr @scute_bigint_alloc(i64 %sign, i64 %cap)
  %rlimbs = getelementptr i64, ptr %res, i64 3
  %alimbs = getelementptr i64, ptr %ptr, i64 3
  br label %zero_loop
zero_loop:
  %zi = phi i64 [ 0, %alloc ], [ %zinext, %zero_body ]
  %zdone = icmp sge i64 %zi, %cap
  br i1 %zdone, label %shift_loop, label %zero_body
zero_body:
  %zp = getelementptr i64, ptr %rlimbs, i64 %zi
  store i64 0, ptr %zp
  %zinext = add i64 %zi, 1
  br label %zero_loop
shift_loop:
  %i = phi i64 [ 0, %zero_loop ], [ %inext, %shift_next ]
  %carry = phi i64 [ 0, %zero_loop ], [ %cnext, %shift_next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %tail, label %shift_body
shift_body:
  %lp = getelementptr i64, ptr %alimbs, i64 %i
  %limb = load i64, ptr %lp
  %shifted = shl i64 %limb, %bitshift
  %combined = or i64 %shifted, %carry
  %word = and i64 %combined, 4294967295
  %dstidx = add i64 %i, %wordshift
  %dp = getelementptr i64, ptr %rlimbs, i64 %dstidx
  store i64 %word, ptr %dp
  %cnext = lshr i64 %combined, 32
  %inext = add i64 %i, 1
  br label %shift_next
shift_next:
  br label %shift_loop
tail:
  %tailidx = add i64 %len, %wordshift
  %tp = getelementptr i64, ptr %rlimbs, i64 %tailidx
  store i64 %carry, ptr %tp
  %reslenp = getelementptr i64, ptr %res, i64 2
  store i64 %cap, ptr %reslenp
  %tagged = call i64 @scute_bigint_normalize(ptr %res)
  ret i64 %tagged
bad_count:
  call void @scute_rt_error(ptr @@SHIFTNEG@@)
  unreachable
too_large:
  call void @scute_rt_error(ptr @@SHIFTHUGE@@)
  unreachable
}

; scute_float_pow_int computes base ** exp for an integer exponent. For
; |exp| <= 1024 the exact rational value of the double (odd * 2^f) is raised to
; the power and converted with the correctly rounded integer division below.
; That is the correctly rounded result; a platform whose libm pow is not
; correctly rounded can differ from CPython by one ulp. Larger exponents use
; repeated squaring with the reciprocal base; a finite overflow still raises.
define internal i64 @scute_float_pow_int(double %base, i64 %exp) {
entry:
  %pexpzero = icmp eq i64 %exp, 0
  br i1 %pexpzero, label %p_one, label %p_nonzero
p_one:
  %pone = call i64 @scute_float_make(double 1.0)
  ret i64 %pone
p_nonzero:
  %pexpabsneg = icmp slt i64 %exp, 0
  %pexpabsraw = sub i64 0, %exp
  %pexpabsval = select i1 %pexpabsneg, i64 %pexpabsraw, i64 %exp
  %pparitybig = icmp sge i64 %pexpabsval, 9007199254740992
  %pparitylow = and i64 %exp, 1
  %pparitylowb = icmp ne i64 %pparitylow, 0
  %pparitynotbig = xor i1 %pparitybig, true
  %pexpodd = and i1 %pparitylowb, %pparitynotbig
  %pbits = bitcast double %base to i64
  %psignset = icmp slt i64 %pbits, 0
  %pabsbits = and i64 %pbits, 9223372036854775807
  %pexpfield = lshr i64 %pabsbits, 52
  %pmant = and i64 %pbits, 4503599627370495
  %pspecial = icmp eq i64 %pexpfield, 2047
  br i1 %pspecial, label %p_special, label %p_finite
p_special:
  %pisnan = icmp ne i64 %pmant, 0
  br i1 %pisnan, label %p_nan, label %p_inf
p_nan:
  %pnantag = call i64 @scute_float_make(double 0x7FF8000000000000)
  ret i64 %pnantag
p_inf:
  %pinfneg = icmp slt i64 %exp, 0
  %pinfsign = and i1 %psignset, %pexpodd
  br i1 %pinfneg, label %p_inf_zero, label %p_inf_inf
p_inf_zero:
  %pinfzmask = select i1 %pinfsign, i64 -9223372036854775808, i64 0
  %pinfzd = bitcast i64 %pinfzmask to double
  %pinfzt = call i64 @scute_float_make(double %pinfzd)
  ret i64 %pinfzt
p_inf_inf:
  %pposinf = call i64 @scute_float_make(double 0x7FF0000000000000)
  %pneginf = call i64 @scute_float_make(double 0xFFF0000000000000)
  %pinfres = select i1 %pinfsign, i64 %pneginf, i64 %pposinf
  ret i64 %pinfres
p_finite:
  %pbasezero = icmp eq i64 %pabsbits, 0
  br i1 %pbasezero, label %p_zero_base, label %p_check_unit
p_zero_base:
  %pzeroneg = icmp slt i64 %exp, 0
  br i1 %pzeroneg, label %p_zero_negative, label %p_zero_positive
p_zero_negative:
  call void @scute_rt_error(ptr @@ZEROPOW@@)
  unreachable
p_zero_positive:
  %pzerosign = and i1 %psignset, %pexpodd
  %pzeromask = select i1 %pzerosign, i64 -9223372036854775808, i64 0
  %pzerod = bitcast i64 %pzeromask to double
  %pzerot = call i64 @scute_float_make(double %pzerod)
  ret i64 %pzerot
p_check_unit:
  %ponebits = icmp eq i64 %pabsbits, 4607182418800017408
  br i1 %ponebits, label %p_unit, label %p_choose
p_unit:
  %punitsign = and i1 %psignset, %pexpodd
  %punitneg = fneg double 1.0
  %punitval = select i1 %punitsign, double %punitneg, double 1.0
  %punittag = call i64 @scute_float_make(double %punitval)
  ret i64 %punittag
p_choose:
  %pabsneg = icmp slt i64 %exp, 0
  %pabsraw = sub i64 0, %exp
  %pabsexp = select i1 %pabsneg, i64 %pabsraw, i64 %exp
  %pbigexp = icmp sgt i64 %pabsexp, 1024
  br i1 %pbigexp, label %p_fallback, label %p_exact
p_exact:
  %pisnormal = icmp ne i64 %pexpfield, 0
  %pimplicit = select i1 %pisnormal, i64 4503599627370496, i64 0
  %pm = add i64 %pmant, %pimplicit
  %pe0 = sub i64 %pexpfield, 1075
  %pe = select i1 %pisnormal, i64 %pe0, i64 -1074
  br label %p_tz_loop
p_tz_loop:
  %pshift = phi i64 [ 0, %p_exact ], [ %pshiftnext, %p_tz_more ]
  %pcur = phi i64 [ %pm, %p_exact ], [ %pcurnext, %p_tz_more ]
  %plowbit = and i64 %pcur, 1
  %peven = icmp eq i64 %plowbit, 0
  br i1 %peven, label %p_tz_more, label %p_tz_done
p_tz_more:
  %pcurnext = lshr i64 %pcur, 1
  %pshiftnext = add i64 %pshift, 1
  br label %p_tz_loop
p_tz_done:
  %pf = add i64 %pe, %pshift
  %poddbig = call i64 @scute_bigint_from_raw(i64 %pcur)
  %poddpow = call i64 @scute_bigint_pow(i64 %poddbig, i64 %pabsexp)
  %pe2 = mul i64 %pf, %exp
  %pobits = call i64 @scute_bigint_bit_length(i64 %poddpow)
  %pobminus = sub i64 %pobits, 1
  %pesum = add i64 %pe2, %pobminus
  %pediff = sub i64 %pe2, %pobminus
  %pexpneg = icmp slt i64 %exp, 0
  %prest = select i1 %pexpneg, i64 %pediff, i64 %pesum
  %ptoohigh = icmp sgt i64 %prest, 1100
  br i1 %ptoohigh, label %p_overflow, label %p_check_low
p_check_low:
  %ptoolow = icmp slt i64 %prest, -1200
  br i1 %ptoolow, label %p_underflow, label %p_build
p_underflow:
  %pundersign = and i1 %psignset, %pexpodd
  %pundermask = select i1 %pundersign, i64 -9223372036854775808, i64 0
  %punderd = bitcast i64 %pundermask to double
  %pundert = call i64 @scute_float_make(double %punderd)
  ret i64 %pundert
p_overflow:
  call void @scute_rt_error(ptr @@POWOVER@@)
  unreachable
p_build:
  %ponebig = call i64 @scute_bigint_from_raw(i64 1)
  %pnumBase = select i1 %pexpneg, i64 %ponebig, i64 %poddpow
  %pdenBase = select i1 %pexpneg, i64 %poddpow, i64 %ponebig
  %pe2neg = icmp slt i64 %pe2, 0
  %pnshift0 = select i1 %pe2neg, i64 0, i64 %pe2
  %pdshiftraw = sub i64 0, %pe2
  %pdshift = select i1 %pe2neg, i64 %pdshiftraw, i64 0
  %pnumer = call i64 @scute_bigint_shl_scale(i64 %pnumBase, i64 %pnshift0)
  %pdenom = call i64 @scute_bigint_shl_scale(i64 %pdenBase, i64 %pdshift)
  %pbuildsign = and i1 %psignset, %pexpodd
  br i1 %pbuildsign, label %p_negate, label %p_divide
p_negate:
  %pnegnumer = call i64 @scute_bigint_negate(i64 %pnumer)
  br label %p_divide
p_divide:
  %pfinalnum = phi i64 [ %pnumer, %p_build ], [ %pnegnumer, %p_negate ]
  %pdencmp = call i64 @scute_bigint_cmp(i64 %pdenom, i64 %ponebig)
  %pdenone = icmp eq i64 %pdencmp, 0
  br i1 %pdenone, label %p_div_float, label %p_div_exact
p_div_float:
  %pfloatres = call i64 @scute_bigint_to_float(i64 %pfinalnum)
  ret i64 %pfloatres
p_div_exact:
  %pexactres = call i64 @scute_int_true_divide(i64 %pfinalnum, i64 %pdenom)
  ret i64 %pexactres
p_fallback:
  %pinverse = fdiv double 1.0, %base
  %ploopbase = select i1 %pabsneg, double %pinverse, double %base
  %proundedabs = and i64 %pabsexp, -2
  %ploopexp = select i1 %pparitybig, i64 %proundedabs, i64 %pabsexp
  br label %p_loop
p_loop:
  %pacc = phi double [ 1.0, %p_fallback ], [ %paccnext, %p_loop ]
  %pcurbase = phi double [ %ploopbase, %p_fallback ], [ %pbasenext, %p_loop ]
  %prem = phi i64 [ %ploopexp, %p_fallback ], [ %premnext, %p_loop ]
  %pbit = and i64 %prem, 1
  %poddbit = icmp ne i64 %pbit, 0
  %paccmul = fmul double %pacc, %pcurbase
  %paccnext = select i1 %poddbit, double %paccmul, double %pacc
  %pbasenext = fmul double %pcurbase, %pcurbase
  %premnext = lshr i64 %prem, 1
  %pdone = icmp eq i64 %premnext, 0
  br i1 %pdone, label %p_fb_done, label %p_loop
p_fb_done:
  %pfbresult = phi double [ %paccnext, %p_loop ]
  %pfbbits = bitcast double %pfbresult to i64
  %pfbabs = and i64 %pfbbits, 9223372036854775807
  %pfbinf = icmp eq i64 %pfbabs, 9218868437227405312
  br i1 %pfbinf, label %p_overflow, label %p_fb_return
p_fb_return:
  %pfbtag = call i64 @scute_float_make(double %pfbresult)
  ret i64 %pfbtag
}

; scute_int_true_divide computes Python's correctly rounded float for a / b
; when both operands are integers. The exact quotient is scaled to a 53-bit
; significand (or the 2^-1074 grid for subnormals), rounded half to even from
; the exact remainder, and assembled directly from its IEEE fields.
define internal i64 @scute_int_true_divide(i64 %a, i64 %b) {
entry:
  %ac = call i64 @scute_bigint_coerce(i64 %a)
  %bc = call i64 @scute_bigint_coerce(i64 %b)
  %aaddr = and i64 %ac, -8
  %aptr = inttoptr i64 %aaddr to ptr
  %asignp = getelementptr i64, ptr %aptr, i64 1
  %asign = load i64, ptr %asignp
  %alenp = getelementptr i64, ptr %aptr, i64 2
  %alen = load i64, ptr %alenp
  %baddr = and i64 %bc, -8
  %bptr = inttoptr i64 %baddr to ptr
  %bsignp = getelementptr i64, ptr %bptr, i64 1
  %bsign = load i64, ptr %bsignp
  %blenp = getelementptr i64, ptr %bptr, i64 2
  %blen = load i64, ptr %blenp
  %negative = xor i64 %asign, %bsign
  %isneg = icmp ne i64 %negative, 0
  %bzero = icmp eq i64 %blen, 0
  br i1 %bzero, label %div_zero, label %check_zero
check_zero:
  %azero = icmp eq i64 %alen, 0
  br i1 %azero, label %zero_result, label %magnitudes
magnitudes:
  %absa = call i64 @scute_bigint_abs(i64 %ac)
  %absb = call i64 @scute_bigint_abs(i64 %bc)
  %abitlen = call i64 @scute_bigint_bit_length(i64 %absa)
  %bbitlen = call i64 @scute_bigint_bit_length(i64 %absb)
  %diff = sub i64 %abitlen, %bbitlen
  %overflowpre = icmp sge i64 %diff, 1025
  br i1 %overflowpre, label %overflow, label %check_under
check_under:
  %under = icmp slt i64 %diff, -1075
  br i1 %under, label %zero_result, label %estimate
estimate:
  %diffneg = icmp slt i64 %diff, 0
  br i1 %diffneg, label %estimate_left, label %estimate_right
estimate_right:
  %bscaled = call i64 @scute_bigint_shl_scale(i64 %absb, i64 %diff)
  %cmpr = call i64 @scute_bigint_cmp(i64 %absa, i64 %bscaled)
  %belowr = icmp slt i64 %cmpr, 0
  %eraw = sub i64 %diff, 1
  %e_right = select i1 %belowr, i64 %eraw, i64 %diff
  br label %choose
estimate_left:
  %kdiff = sub i64 0, %diff
  %ascaled = call i64 @scute_bigint_shl_scale(i64 %absa, i64 %kdiff)
  %cmpl = call i64 @scute_bigint_cmp(i64 %ascaled, i64 %absb)
  %belowl = icmp slt i64 %cmpl, 0
  %erawl = sub i64 %diff, 1
  %e_left = select i1 %belowl, i64 %erawl, i64 %diff
  br label %choose
choose:
  %e = phi i64 [ %e_right, %estimate_right ], [ %e_left, %estimate_left ]
  %raws = sub i64 %e, 52
  %clamped = icmp slt i64 %raws, -1074
  %s = select i1 %clamped, i64 -1074, i64 %raws
  %sneg = icmp slt i64 %s, 0
  br i1 %sneg, label %scale_left, label %scale_right
scale_left:
  %lshift = sub i64 0, %s
  %nleft = call i64 @scute_bigint_shl_scale(i64 %absa, i64 %lshift)
  br label %divide
scale_right:
  %dright = call i64 @scute_bigint_shl_scale(i64 %absb, i64 %s)
  br label %divide
divide:
  %num = phi i64 [ %nleft, %scale_left ], [ %absa, %scale_right ]
  %den = phi i64 [ %absb, %scale_left ], [ %dright, %scale_right ]
  %naddr = and i64 %num, -8
  %nptr = inttoptr i64 %naddr to ptr
  %nlenp = getelementptr i64, ptr %nptr, i64 2
  %nlen = load i64, ptr %nlenp
  %daddr = and i64 %den, -8
  %dptr = inttoptr i64 %daddr to ptr
  %dlenp = getelementptr i64, ptr %dptr, i64 2
  %dlen = load i64, ptr %dlenp
  %pair = call { i64, i64 } @scute_bigint_divmod_mag(ptr %nptr, i64 %nlen, ptr %dptr, i64 %dlen)
  %q0 = extractvalue { i64, i64 } %pair, 0
  %rem = extractvalue { i64, i64 } %pair, 1
  %rem2 = call i64 @scute_bigint_shl(i64 %rem, i64 1)
  %twice = call i64 @scute_bigint_cmp(i64 %rem2, i64 %den)
  %roundup = icmp sgt i64 %twice, 0
  br i1 %roundup, label %round_up, label %check_tie
check_tie:
  %tie = icmp eq i64 %twice, 0
  br i1 %tie, label %tie_block, label %rounded
tie_block:
  %qaddr = and i64 %q0, -8
  %qptr = inttoptr i64 %qaddr to ptr
  %qlimbs = getelementptr i64, ptr %qptr, i64 3
  %qlow = load i64, ptr %qlimbs
  %odd = and i64 %qlow, 1
  %isodd = icmp ne i64 %odd, 0
  br i1 %isodd, label %round_up, label %rounded
round_up:
  %one = call i64 @scute_bigint_from_raw(i64 1)
  %qup = call i64 @scute_bigint_add(i64 %q0, i64 %one)
  br label %normalize
rounded:
  br label %normalize
normalize:
  %q = phi i64 [ %qup, %round_up ], [ %q0, %rounded ]
  %two53 = call i64 @scute_bigint_from_raw(i64 9007199254740992)
  %qcmp = call i64 @scute_bigint_cmp(i64 %q, i64 %two53)
  %is2p53 = icmp eq i64 %qcmp, 0
  br i1 %is2p53, label %carry_exponent, label %finalize
carry_exponent:
  %two52 = call i64 @scute_bigint_from_raw(i64 4503599627370496)
  %snext = add i64 %s, 1
  br label %finalize
finalize:
  %qfinal = phi i64 [ %two52, %carry_exponent ], [ %q, %normalize ]
  %sfinal = phi i64 [ %snext, %carry_exponent ], [ %s, %normalize ]
  %qtag = call i64 @scute_bigint_demote(i64 %qfinal)
  %qraw = ashr i64 %qtag, 3
  %atsub = icmp eq i64 %sfinal, -1074
  br i1 %atsub, label %check_sub, label %normal_bits
check_sub:
  %subonly = icmp ult i64 %qraw, 4503599627370496
  br i1 %subonly, label %sub_bits, label %normal_bits
sub_bits:
  br label %apply_sign
normal_bits:
  %efield = add i64 %sfinal, 1075
  %toohigh = icmp sge i64 %efield, 2047
  br i1 %toohigh, label %overflow, label %normal_make
normal_make:
  %mantissa = sub i64 %qraw, 4503599627370496
  %ebits = shl i64 %efield, 52
  %bits = or i64 %ebits, %mantissa
  br label %apply_sign
apply_sign:
  %rawbits = phi i64 [ %qraw, %sub_bits ], [ %bits, %normal_make ]
  %signmask = select i1 %isneg, i64 -9223372036854775808, i64 0
  %signedbits = or i64 %rawbits, %signmask
  %asdouble = bitcast i64 %signedbits to double
  %tagged = call i64 @scute_float_make(double %asdouble)
  ret i64 %tagged
zero_result:
  %zerosign = select i1 %isneg, i64 -9223372036854775808, i64 0
  %zerodouble = bitcast i64 %zerosign to double
  %zerotag = call i64 @scute_float_make(double %zerodouble)
  ret i64 %zerotag
overflow:
  call void @scute_rt_error(ptr @@INTDIVOVER@@)
  unreachable
div_zero:
  call void @scute_raise(ptr @@ZERODIV@@)
  ret i64 3
}

; scute_int_pow owns integer ** integer. Negative exponents convert both
; operands to double (so an unrepresentable base or exponent raises
; OverflowError exactly where CPython does) and return a float. Positive
; exponents stay exact; zero and unit bases short-circuit arbitrary exponents.
define internal i64 @scute_int_pow(i64 %base, i64 %exp) {
entry:
  %bc = call i64 @scute_bigint_coerce(i64 %exp)
  %baddr = and i64 %bc, -8
  %bptr = inttoptr i64 %baddr to ptr
  %bsignp = getelementptr i64, ptr %bptr, i64 1
  %bsign = load i64, ptr %bsignp
  %blenp = getelementptr i64, ptr %bptr, i64 2
  %blen = load i64, ptr %blenp
  %expzero = icmp eq i64 %blen, 0
  br i1 %expzero, label %exp_zero_result, label %exp_nonzero
exp_zero_result:
  %one = call i64 @scute_tag_int(i64 1)
  ret i64 %one
exp_nonzero:
  %expneg = icmp eq i64 %bsign, 1
  br i1 %expneg, label %negative_exp, label %positive_exp
negative_exp:
  %fbase = call i64 @scute_float_from_value(i64 %base)
  %fexp = call i64 @scute_float_from_value(i64 %exp)
  %fbaddr = and i64 %fbase, -8
  %fbptr = inttoptr i64 %fbaddr to ptr
  %fbdouble = load double, ptr %fbptr
  %negexpbigraw = call i64 @scute_is_bigint(i64 %exp)
  %negexpbig = icmp ne i64 %negexpbigraw, 0
  br i1 %negexpbig, label %negative_big_exp, label %negative_small
negative_small:
  %negeraw = ashr i64 %exp, 3
  %negresult = call i64 @scute_float_pow_int(double %fbdouble, i64 %negeraw)
  ret i64 %negresult
negative_big_exp:
  %basezero = fcmp oeq double %fbdouble, 0.0
  br i1 %basezero, label %zero_negative, label %negative_big_kind
negative_big_kind:
  %acn = call i64 @scute_bigint_coerce(i64 %base)
  %oneb = call i64 @scute_bigint_from_raw(i64 1)
  %cmpunit = call i64 @scute_bigint_cmp(i64 %acn, i64 %oneb)
  %isunit = icmp eq i64 %cmpunit, 0
  br i1 %isunit, label %neg_unit_one, label %neg_check_minusone
neg_check_minusone:
  %moneb = call i64 @scute_bigint_from_raw(i64 -1)
  %cmpmone = call i64 @scute_bigint_cmp(i64 %acn, i64 %moneb)
  %ismone = icmp eq i64 %cmpmone, 0
  br i1 %ismone, label %neg_unit_minus, label %negative_zero
neg_unit_one:
  %unitone = call i64 @scute_float_make(double 1.0)
  ret i64 %unitone
neg_unit_minus:
  ; A genuine big exponent is far beyond 2**53, so converting it to double
  ; rounds it to an even integer; CPython therefore returns +1.0 here.
  %umtag = call i64 @scute_float_make(double 1.0)
  ret i64 %umtag
negative_zero:
  ; Same rounding makes the converted exponent even, so the underflowed
  ; result is +0.0 even for a negative base.
  %zerotag = call i64 @scute_float_make(double 0.0)
  ret i64 %zerotag
zero_negative:
  call void @scute_rt_error(ptr @@ZEROPOW@@)
  unreachable
positive_exp:
  %ac = call i64 @scute_bigint_coerce(i64 %base)
  %aaddr = and i64 %ac, -8
  %aptr = inttoptr i64 %aaddr to ptr
  %alenp = getelementptr i64, ptr %aptr, i64 2
  %alen = load i64, ptr %alenp
  %basezero2 = icmp eq i64 %alen, 0
  br i1 %basezero2, label %zero_base, label %check_one
zero_base:
  %zeroresult = call i64 @scute_tag_int(i64 0)
  ret i64 %zeroresult
check_one:
  %onebig = call i64 @scute_bigint_from_raw(i64 1)
  %cmpone = call i64 @scute_bigint_cmp(i64 %ac, i64 %onebig)
  %isone = icmp eq i64 %cmpone, 0
  br i1 %isone, label %one_base, label %check_neg_one
one_base:
  %oneresult = call i64 @scute_tag_int(i64 1)
  ret i64 %oneresult
check_neg_one:
  %negone = call i64 @scute_bigint_from_raw(i64 -1)
  %cmpneg = call i64 @scute_bigint_cmp(i64 %ac, i64 %negone)
  %isnegone = icmp eq i64 %cmpneg, 0
  br i1 %isnegone, label %neg_one_base, label %general
neg_one_base:
  %bcaddr = and i64 %bc, -8
  %bcptr = inttoptr i64 %bcaddr to ptr
  %bclimbs = getelementptr i64, ptr %bcptr, i64 3
  %blow = load i64, ptr %bclimbs
  %odd = and i64 %blow, 1
  %isodd = icmp ne i64 %odd, 0
  %unit = select i1 %isodd, i64 -1, i64 1
  %unittag = call i64 @scute_tag_int(i64 %unit)
  ret i64 %unittag
general:
  %expbigraw = call i64 @scute_is_bigint(i64 %exp)
  %expbig = icmp ne i64 %expbigraw, 0
  br i1 %expbig, label %pow_too_large, label %pow_small
pow_small:
  %eraw = ashr i64 %exp, 3
  %result = call i64 @scute_bigint_pow(i64 %ac, i64 %eraw)
  %demoted = call i64 @scute_bigint_demote(i64 %result)
  ret i64 %demoted
pow_too_large:
  call void @scute_rt_error(ptr @@POWTOOBIG@@)
  unreachable
}

; scute_float_to_bigint materialises the exact integer value of an integral
; double. The caller has already truncated toward zero and rejected NaN/inf.
define internal i64 @scute_float_to_bigint(double %value) {
entry:
  %bits = bitcast double %value to i64
  %signset = icmp slt i64 %bits, 0
  %absbits = and i64 %bits, 9223372036854775807
  %expfield = lshr i64 %absbits, 52
  %mant = and i64 %bits, 4503599627370495
  %isnormal = icmp ne i64 %expfield, 0
  %m0 = or i64 %mant, 4503599627370496
  %m = select i1 %isnormal, i64 %m0, i64 %mant
  %exp64 = add i64 %expfield, 0
  %e0 = sub i64 %exp64, 1075
  %e = select i1 %isnormal, i64 %e0, i64 -1074
  %mbig = call i64 @scute_bigint_from_raw(i64 %m)
  %eneg = icmp slt i64 %e, 0
  br i1 %eneg, label %right, label %left
left:
  %shifted = call i64 @scute_bigint_shl(i64 %mbig, i64 %e)
  br label %sign
right:
  %k = sub i64 0, %e
  %shrunk = call i64 @scute_bigint_shr(i64 %mbig, i64 %k)
  br label %sign
sign:
  %mag = phi i64 [ %shifted, %left ], [ %shrunk, %right ]
  br i1 %signset, label %negate, label %done
negate:
  %flipped = call i64 @scute_bigint_negate(i64 %mag)
  br label %done
done:
  %result = phi i64 [ %mag, %sign ], [ %flipped, %negate ]
  %demoted = call i64 @scute_bigint_demote(i64 %result)
  ret i64 %demoted
}
`

// emitExactNumericSupport appends the P7.27 helpers to the module.
func (e *emitter) emitExactNumericSupport(m containerMessages) {
	text := exactNumericIR
	text = strings.ReplaceAll(text, "@@INTDIVOVER@@", m.intDivOverflow)
	text = strings.ReplaceAll(text, "@@ZERODIV@@", m.floatDivZero)
	text = strings.ReplaceAll(text, "@@ZEROPOW@@", m.zeroToNegativePower)
	text = strings.ReplaceAll(text, "@@POWTOOBIG@@", m.bigPowTooLarge)
	text = strings.ReplaceAll(text, "@@POWOVER@@", m.floatPowOverflow)
	text = strings.ReplaceAll(text, "@@SHIFTNEG@@", m.bigShiftNegative)
	text = strings.ReplaceAll(text, "@@SHIFTHUGE@@", m.bigShiftTooLarge)
	e.out.WriteString(text)
}
