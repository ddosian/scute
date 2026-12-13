package native

// emitFloatBinary emits float arithmetic with int/bool promotion. Integers are
// converted with sitofp, so int/float comparisons are exact only up to 2^53;
// mixed arithmetic matches Python's double conversion of the integer operand.
func (e *emitter) emitFloatBinary(typeError, zeroError, powError, nonFinite, subnormalDivisor string) {
	e.line("define i64 @scute_float_binary(i64 %%op, i64 %%left, i64 %%right) {")
	e.out.WriteString(`entry:
  %lt = and i64 %left, 7
  %rt = and i64 %right, 7
  %l_int = icmp eq i64 %lt, 1
  %l_bool = icmp eq i64 %lt, 2
  %l_float = icmp eq i64 %lt, 5
  %l_ib = or i1 %l_int, %l_bool
  %l_num = or i1 %l_ib, %l_float
  %r_int = icmp eq i64 %rt, 1
  %r_bool = icmp eq i64 %rt, 2
  %r_float = icmp eq i64 %rt, 5
  %r_ib = or i1 %r_int, %r_bool
  %r_num = or i1 %r_ib, %r_float
  %numeric = and i1 %l_num, %r_num
  br i1 %numeric, label %convert, label %type_error

type_error:
`)
	e.line("  call void @scute_rt_error(ptr %s)", typeError)
	e.out.WriteString(`  unreachable

convert:
  %zero_addr = ptrtoint ptr @.float_zero_double to i64
  %l_ptr = and i64 %left, -8
  %l_addr = select i1 %l_float, i64 %l_ptr, i64 %zero_addr
  %l_cast = inttoptr i64 %l_addr to ptr
  %l_double = load double, ptr %l_cast
  %l_intv = ashr i64 %left, 3
  %l_intd = sitofp i64 %l_intv to double
  %l_val = select i1 %l_float, double %l_double, double %l_intd
  %r_ptr = and i64 %right, -8
  %r_addr = select i1 %r_float, i64 %r_ptr, i64 %zero_addr
  %r_cast = inttoptr i64 %r_addr to ptr
  %r_double = load double, ptr %r_cast
  %r_intv = ashr i64 %right, 3
  %r_intd = sitofp i64 %r_intv to double
  %r_val = select i1 %r_float, double %r_double, double %r_intd
  switch i64 %op, label %type_error [
    i64 0, label %do_add
    i64 1, label %do_sub
    i64 2, label %do_mul
    i64 4, label %do_div
    i64 5, label %do_mod
    i64 6, label %do_pow
    i64 12, label %do_floordiv
  ]

do_add:
  %add = fadd double %l_val, %r_val
  %add_tag = call i64 @scute_float_make(double %add)
  ret i64 %add_tag

do_sub:
  %sub = fsub double %l_val, %r_val
  %sub_tag = call i64 @scute_float_make(double %sub)
  ret i64 %sub_tag

do_mul:
  %mul = fmul double %l_val, %r_val
  %mul_tag = call i64 @scute_float_make(double %mul)
  ret i64 %mul_tag

do_div:
  %div_zero = fcmp oeq double %r_val, 0.0
  br i1 %div_zero, label %zero_error, label %div_ok

div_ok:
  %div = fdiv double %l_val, %r_val
  %div_tag = call i64 @scute_float_make(double %div)
  ret i64 %div_tag

zero_error:
`)
	e.line("  call void @scute_rt_error(ptr %s)", zeroError)
	e.out.WriteString(`  unreachable

do_mod:
  %mod_zero = fcmp oeq double %r_val, 0.0
  br i1 %mod_zero, label %zero_error, label %mod_finite

mod_finite:
  %mod_bad = call i1 @scute_float_nonfinite(double %l_val, double %r_val)
  br i1 %mod_bad, label %nonfinite_error, label %mod_divisor
mod_divisor:
  %mod_rbits = bitcast double %r_val to i64
  %mod_rexp = and i64 %mod_rbits, 9218868437227405312
  %mod_rsub = icmp eq i64 %mod_rexp, 0
  br i1 %mod_rsub, label %subnormal_divisor, label %mod_ok

mod_ok:
  %mod_fm = call double @scute_float_fmod(double %l_val, double %r_val)
  %mod_fmzero = fcmp oeq double %mod_fm, 0.0
  %mod_bbits = bitcast double %r_val to i64
  %mod_fbits = bitcast double %mod_fm to i64
  %mod_bneg = icmp slt i64 %mod_bbits, 0
  %mod_fneg = icmp slt i64 %mod_fbits, 0
  %mod_signs_differ = xor i1 %mod_bneg, %mod_fneg
  %mod_nonzero = xor i1 %mod_fmzero, true
  %mod_adjust = and i1 %mod_signs_differ, %mod_nonzero
  %mod_shifted = fadd double %mod_fm, %r_val
  %mod_adjusted = select i1 %mod_adjust, double %mod_shifted, double %mod_fm
  %mod_bsign = and i64 %mod_bbits, -9223372036854775808
  %mod_signed_zero = bitcast i64 %mod_bsign to double
  %mod_result = select i1 %mod_fmzero, double %mod_signed_zero, double %mod_adjusted
  %mod_tag = call i64 @scute_float_make(double %mod_result)
  ret i64 %mod_tag

do_floordiv:
  %fd_zero = fcmp oeq double %r_val, 0.0
  br i1 %fd_zero, label %zero_error, label %fd_finite

fd_finite:
  %fd_bad = call i1 @scute_float_nonfinite(double %l_val, double %r_val)
  br i1 %fd_bad, label %nonfinite_error, label %fd_divisor
fd_divisor:
  %fd_rbits = bitcast double %r_val to i64
  %fd_rexp = and i64 %fd_rbits, 9218868437227405312
  %fd_rsub = icmp eq i64 %fd_rexp, 0
  br i1 %fd_rsub, label %subnormal_divisor, label %fd_ok

fd_ok:
  %fd_fm = call double @scute_float_fmod(double %l_val, double %r_val)
  %fd_fmzero = fcmp oeq double %fd_fm, 0.0
  %fd_diff = fsub double %l_val, %fd_fm
  %fd_div0 = fdiv double %fd_diff, %r_val
  %fd_bbits = bitcast double %r_val to i64
  %fd_fbits = bitcast double %fd_fm to i64
  %fd_bneg = icmp slt i64 %fd_bbits, 0
  %fd_fneg = icmp slt i64 %fd_fbits, 0
  %fd_signs_differ = xor i1 %fd_bneg, %fd_fneg
  %fd_nonzero = xor i1 %fd_fmzero, true
  %fd_adjust = and i1 %fd_signs_differ, %fd_nonzero
  %fd_div1 = fsub double %fd_div0, 1.0
  %fd_div = select i1 %fd_adjust, double %fd_div1, double %fd_div0
  %fd_divzero = fcmp oeq double %fd_div, 0.0
  %fd_floor = call double @scute_float_floor(double %fd_div)
  %fd_frac = fsub double %fd_div, %fd_floor
  %fd_round = fcmp ogt double %fd_frac, 0.5
  %fd_floor_up = fadd double %fd_floor, 1.0
  %fd_floored = select i1 %fd_round, double %fd_floor_up, double %fd_floor
  %fd_ratio = fdiv double %l_val, %r_val
  %fd_ratio_bits = bitcast double %fd_ratio to i64
  %fd_ratio_sign = and i64 %fd_ratio_bits, -9223372036854775808
  %fd_signed_zero = bitcast i64 %fd_ratio_sign to double
  %fd_result = select i1 %fd_divzero, double %fd_signed_zero, double %fd_floored
  %fd_tag = call i64 @scute_float_make(double %fd_result)
  ret i64 %fd_tag

subnormal_divisor:
`)
	e.line("  call void @scute_rt_error(ptr %s)", subnormalDivisor)
	e.out.WriteString(`  unreachable

nonfinite_error:
`)
	e.line("  call void @scute_rt_error(ptr %s)", nonFinite)
	e.out.WriteString(`  unreachable

; Power uses repeated squaring with an integer exponent. It is not libm pow:
; results may differ from CPython by one ulp, overflow yields infinity instead
; of OverflowError, and non-integral float exponents are rejected explicitly.
do_pow:
  %rexp_float = icmp eq i64 %rt, 5
  %rexp_int = ashr i64 %right, 3
  br i1 %rexp_float, label %pow_float_exp, label %pow_int_exp

pow_float_exp:
  %rexp_trunc = call double @scute_float_trunc(double %r_val)
  %rexp_integral = fcmp oeq double %rexp_trunc, %r_val
  %rexp_low = fcmp oge double %r_val, -9000000000000000000.0
  %rexp_high = fcmp ole double %r_val, 9000000000000000000.0
  %rexp_range = and i1 %rexp_low, %rexp_high
  %rexp_ok = and i1 %rexp_integral, %rexp_range
  br i1 %rexp_ok, label %pow_float_convert, label %pow_error

pow_float_convert:
  %rexp_value = fptosi double %r_val to i64
  br label %pow_dispatch

pow_int_exp:
  br label %pow_dispatch

pow_dispatch:
  %exp = phi i64 [ %rexp_value, %pow_float_convert ], [ %rexp_int, %pow_int_exp ]
  %exp_zero = icmp eq i64 %exp, 0
  br i1 %exp_zero, label %pow_zero, label %pow_nonzero

pow_error:
`)
	e.line("  call void @scute_rt_error(ptr %s)", powError)
	e.out.WriteString(`  unreachable

pow_zero:
  %one = call i64 @scute_float_make(double 1.0)
  ret i64 %one

pow_nonzero:
  %exp_neg = icmp slt i64 %exp, 0
  %exp_abs_neg = sub i64 0, %exp
  %exp_abs = select i1 %exp_neg, i64 %exp_abs_neg, i64 %exp
  %base_zero = fcmp oeq double %l_val, 0.0
  %neg_zero_base = and i1 %exp_neg, %base_zero
  br i1 %neg_zero_base, label %zero_error, label %pow_loop_init

pow_loop_init:
  br label %pow_loop

pow_loop:
  %acc = phi double [ 1.0, %pow_loop_init ], [ %acc_next, %pow_loop ]
  %base = phi double [ %l_val, %pow_loop_init ], [ %base_next, %pow_loop ]
  %remaining = phi i64 [ %exp_abs, %pow_loop_init ], [ %remaining_next, %pow_loop ]
  %bit = and i64 %remaining, 1
  %odd = icmp ne i64 %bit, 0
  %acc_mul = fmul double %acc, %base
  %acc_next = select i1 %odd, double %acc_mul, double %acc
  %base_next = fmul double %base, %base
  %remaining_next = lshr i64 %remaining, 1
  %pow_done = icmp eq i64 %remaining_next, 0
  br i1 %pow_done, label %pow_finish, label %pow_loop

pow_finish:
  %pow_recip = fdiv double 1.0, %acc_next
  %pow_result = select i1 %exp_neg, double %pow_recip, double %acc_next
  %pow_tag = call i64 @scute_float_make(double %pow_result)
  ret i64 %pow_tag
}

; trunc/floor of a finite double, implemented by clearing fractional mantissa
; bits. Doing this in IR keeps x86-64 from emitting libm calls for the
; llvm.floor/llvm.trunc intrinsics.
define internal double @scute_float_trunc(double %value) {
entry:
  %bits = bitcast double %value to i64
  %exponent = lshr i64 %bits, 52
  %exponent_masked = and i64 %exponent, 2047
  %is_special = icmp eq i64 %exponent_masked, 2047
  br i1 %is_special, label %return_value, label %finite
finite:
  %unbiased = sub i64 %exponent_masked, 1023
  %small = icmp slt i64 %unbiased, 0
  br i1 %small, label %small_case, label %not_small
small_case:
  %sign_only = and i64 %bits, -9223372036854775808
  %signed_zero = bitcast i64 %sign_only to double
  ret double %signed_zero
not_small:
  %large = icmp sge i64 %unbiased, 52
  br i1 %large, label %return_value, label %masked
masked:
  %fraction_bits = sub i64 52, %unbiased
  %mask0 = shl i64 1, %fraction_bits
  %mask = sub i64 %mask0, 1
  %inverted = xor i64 %mask, -1
  %cleared = and i64 %bits, %inverted
  %result = bitcast i64 %cleared to double
  ret double %result
return_value:
  ret double %value
}

define internal double @scute_float_floor(double %value) {
entry:
  %truncated = call double @scute_float_trunc(double %value)
  %integral = fcmp oeq double %truncated, %value
  br i1 %integral, label %done, label %round_down
round_down:
  %negative = fcmp olt double %value, 0.0
  %minus_one = fsub double %truncated, 1.0
  %result = select i1 %negative, double %minus_one, double %truncated
  ret double %result
done:
  ret double %truncated
}

; Exact IEEE remainder with truncation (C fmod), implemented by repeated
; subtraction of the divisor scaled to the dividend's binary exponent. Both
; operands must be finite and the divisor normal.
define internal double @scute_float_fmod(double %left, double %right) {
entry:
  %left_bits = bitcast double %left to i64
  %right_bits = bitcast double %right to i64
  %left_mag = and i64 %left_bits, 9223372036854775807
  %right_mag = and i64 %right_bits, 9223372036854775807
  %left_abs = bitcast i64 %left_mag to double
  %right_abs = bitcast i64 %right_mag to double
  %smaller = fcmp olt double %left_abs, %right_abs
  br i1 %smaller, label %early, label %init

early:
  ret double %left

init:
  br label %loop

loop:
  %remaining = phi double [ %left_abs, %init ], [ %next_remaining, %continue ]
  %remaining_bits = bitcast double %remaining to i64
  %remaining_exp = lshr i64 %remaining_bits, 52
  %divisor_mant = and i64 %right_mag, 4503599627370495
  %shift_bits = shl i64 %remaining_exp, 52
  %scaled_bits0 = or i64 %divisor_mant, %shift_bits
  %scaled0 = bitcast i64 %scaled_bits0 to double
  %too_large = fcmp ogt double %scaled0, %remaining
  %one_less = sub i64 %scaled_bits0, 4503599627370496
  %scaled_bits = select i1 %too_large, i64 %one_less, i64 %scaled_bits0
  %scaled = bitcast i64 %scaled_bits to double
  %next_remaining = fsub double %remaining, %scaled
  %again = fcmp oge double %next_remaining, %right_abs
  br i1 %again, label %continue, label %done

continue:
  br label %loop

done:
  %result_mag = bitcast double %next_remaining to i64
  %sign_bit = and i64 %left_bits, -9223372036854775808
  %result_bits = or i64 %result_mag, %sign_bit
  %result = bitcast i64 %result_bits to double
  ret double %result
}

define internal i1 @scute_float_nonfinite(double %left, double %right) {
entry:
  %lb = bitcast double %left to i64
  %rb = bitcast double %right to i64
  %lm = and i64 %lb, 9223372036854775807
  %rm = and i64 %rb, 9223372036854775807
  %linf = icmp uge i64 %lm, 9218868437227405312
  %rinf = icmp uge i64 %rm, 9218868437227405312
  %bad = or i1 %linf, %rinf
  ret i1 %bad
}

`)
}

// emitFloatCompare emits numeric comparisons. NaN never compares equal or
// ordered, and comparing a float with a non-number returns false/true for
// equality and raises for ordering, as Python does.
func (e *emitter) emitFloatCompare(unorderable string) {
	e.line("define i64 @scute_float_compare(i64 %%op, i64 %%left, i64 %%right) {")
	e.out.WriteString(`entry:
  %lt = and i64 %left, 7
  %rt = and i64 %right, 7
  %l_int = icmp eq i64 %lt, 1
  %l_bool = icmp eq i64 %lt, 2
  %l_float = icmp eq i64 %lt, 5
  %l_ib = or i1 %l_int, %l_bool
  %l_num = or i1 %l_ib, %l_float
  %r_int = icmp eq i64 %rt, 1
  %r_bool = icmp eq i64 %rt, 2
  %r_float = icmp eq i64 %rt, 5
  %r_ib = or i1 %r_int, %r_bool
  %r_num = or i1 %r_ib, %r_float
  %numeric = and i1 %l_num, %r_num
  br i1 %numeric, label %convert, label %not_numeric

not_numeric:
  %testing_eq = icmp eq i64 %op, 0
  br i1 %testing_eq, label %unequal_types, label %check_ne
check_ne:
  %testing_ne = icmp eq i64 %op, 1
  br i1 %testing_ne, label %different_types, label %unorderable
unequal_types:
  ret i64 2
different_types:
  ret i64 10

unorderable:
`)
	e.line("  call void @scute_rt_error(ptr %s)", unorderable)
	e.out.WriteString(`  unreachable

convert:
  %zero_addr = ptrtoint ptr @.float_zero_double to i64
  %l_ptr = and i64 %left, -8
  %l_addr = select i1 %l_float, i64 %l_ptr, i64 %zero_addr
  %l_cast = inttoptr i64 %l_addr to ptr
  %l_double = load double, ptr %l_cast
  %l_intv = ashr i64 %left, 3
  %l_intd = sitofp i64 %l_intv to double
  %l_val = select i1 %l_float, double %l_double, double %l_intd
  %r_ptr = and i64 %right, -8
  %r_addr = select i1 %r_float, i64 %r_ptr, i64 %zero_addr
  %r_cast = inttoptr i64 %r_addr to ptr
  %r_double = load double, ptr %r_cast
  %r_intv = ashr i64 %right, 3
  %r_intd = sitofp i64 %r_intv to double
  %r_val = select i1 %r_float, double %r_double, double %r_intd
  switch i64 %op, label %unorderable [
    i64 0, label %do_eq
    i64 1, label %do_ne
    i64 2, label %do_lt
    i64 3, label %do_le
    i64 4, label %do_gt
    i64 5, label %do_ge
  ]

do_eq:
  %eq = fcmp oeq double %l_val, %r_val
  br label %pack

do_ne:
  %ne = fcmp une double %l_val, %r_val
  br label %pack

do_lt:
  %ltc = fcmp olt double %l_val, %r_val
  br label %pack

do_le:
  %lec = fcmp ole double %l_val, %r_val
  br label %pack

do_gt:
  %gtc = fcmp ogt double %l_val, %r_val
  br label %pack

do_ge:
  %gec = fcmp oge double %l_val, %r_val
  br label %pack

pack:
  %cond = phi i1 [ %eq, %do_eq ], [ %ne, %do_ne ], [ %ltc, %do_lt ], [ %lec, %do_le ], [ %gtc, %do_gt ], [ %gec, %do_ge ]
  %raw = zext i1 %cond to i64
  %shifted = shl i64 %raw, 3
  %tagged = or i64 %shifted, 2
  ret i64 %tagged
}

`)
}
