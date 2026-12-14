package native

// emitFloatRepr emits Python-compatible repr. The exact binary value is
// expanded to an integer times a power of ten, then precisions 1..17 are tried
// with a candidate accepted only when its decimal value lies inside the exact
// rounding interval of the original double. This gives shortest-round-trip
// output without libc, printf or a cached power table.
func (e *emitter) emitFloatRepr() {
	e.line("define ptr @scute_float_repr(i64 %%bits) {")
	e.out.WriteString(`entry:
  %negative = icmp slt i64 %bits, 0
  %magnitude = and i64 %bits, 9223372036854775807
  %is_zero = icmp eq i64 %magnitude, 0
  br i1 %is_zero, label %zero_case, label %nonzero

zero_case:
  %zero_ptr = select i1 %negative, ptr @.float_neg_zero, ptr @.float_pos_zero
  ret ptr %zero_ptr

nonzero:
  %exponent_bits = lshr i64 %magnitude, 52
  %mantissa = and i64 %magnitude, 4503599627370495
  %is_special = icmp eq i64 %exponent_bits, 2047
  br i1 %is_special, label %special_case, label %normal_case

special_case:
  %is_nan = icmp ne i64 %mantissa, 0
  br i1 %is_nan, label %nan_case, label %inf_case

nan_case:
  ret ptr @.float_nan

inf_case:
  %inf_ptr = select i1 %negative, ptr @.float_neg_inf, ptr @.float_inf
  ret ptr %inf_ptr

normal_case:
  %subnormal = icmp eq i64 %exponent_bits, 0
  %normal_e = sub i64 %exponent_bits, 1075
  %binary_e = select i1 %subnormal, i64 -1074, i64 %normal_e
  %implicit_bit = select i1 %subnormal, i64 0, i64 4503599627370496
  %mantissa_is_zero = icmp eq i64 %mantissa, 0
  %above_min_normal = icmp ugt i64 %exponent_bits, 1
  %power_of_two = and i1 %mantissa_is_zero, %above_min_normal
  %significand = add i64 %mantissa, %implicit_bit
  call void @scute_dec_init(ptr @.float_dec_limbs, i64 %significand)
  %negative_e = icmp slt i64 %binary_e, 0
  br i1 %negative_e, label %scale_five, label %scale_two

scale_five:
  %five_count = sub i64 0, %binary_e
  call void @scute_dec_mul_pow5(ptr @.float_dec_limbs, i64 %five_count)
  br label %build_digits

scale_two:
  call void @scute_dec_mul_pow2(ptr @.float_dec_limbs, i64 %binary_e)
  br label %build_digits

build_digits:
  %length = call i64 @scute_dec_digits()
  %decimal_shift = select i1 %negative_e, i64 %binary_e, i64 0
  %length_minus_one = sub i64 %length, 1
  %base_exp = add i64 %length_minus_one, %decimal_shift
  br label %p_loop

p_loop:
  %precision = phi i64 [ 1, %build_digits ], [ %precision_next, %next_precision ]
  br label %extract_digits

extract_digits:
  %ext_i = phi i64 [ 0, %p_loop ], [ %ext_i_next, %extract_digits ]
  %ext_q = phi i64 [ 0, %p_loop ], [ %ext_q_next, %extract_digits ]
  %ext_real = icmp ult i64 %ext_i, %length
  %ext_index = select i1 %ext_real, i64 %ext_i, i64 0
  %ext_ptr = getelementptr [800 x i8], ptr @.float_dec_digits, i64 0, i64 %ext_index
  %ext_char = load i8, ptr %ext_ptr
  %ext_value = zext i8 %ext_char to i64
  %ext_digit = sub i64 %ext_value, 48
  %ext_safe = select i1 %ext_real, i64 %ext_digit, i64 0
  %ext_times_ten = mul i64 %ext_q, 10
  %ext_q_next = add i64 %ext_times_ten, %ext_safe
  %ext_i_next = add i64 %ext_i, 1
  %ext_more = icmp ult i64 %ext_i_next, %precision
  br i1 %ext_more, label %extract_digits, label %round_digit

round_digit:
  %round_real = icmp ult i64 %precision, %length
  %round_index = select i1 %round_real, i64 %precision, i64 0
  %round_ptr = getelementptr [800 x i8], ptr @.float_dec_digits, i64 0, i64 %round_index
  %round_char = load i8, ptr %round_ptr
  %round_value = zext i8 %round_char to i64
  %round_digit_value = sub i64 %round_value, 48
  %round_safe = select i1 %round_real, i64 %round_digit_value, i64 0
  %round_gt5 = icmp sgt i64 %round_safe, 5
  %round_eq5 = icmp eq i64 %round_safe, 5
  br i1 %round_eq5, label %tail_scan_init, label %round_decide
tail_scan_init:
  %tail_start = add i64 %round_index, 1
  br label %tail_scan
tail_scan:
  %tail_i = phi i64 [ %tail_start, %tail_scan_init ], [ %tail_next, %tail_scan_body ]
  %tail_nonzero = phi i1 [ false, %tail_scan_init ], [ %tail_seen, %tail_scan_body ]
  %tail_done = icmp sge i64 %tail_i, %length
  br i1 %tail_done, label %round_decide_half, label %tail_scan_body
tail_scan_body:
  %tail_ptr = getelementptr [800 x i8], ptr @.float_dec_digits, i64 0, i64 %tail_i
  %tail_char = load i8, ptr %tail_ptr
  %tail_iszero = icmp eq i8 %tail_char, 48
  %tail_nz = xor i1 %tail_iszero, true
  %tail_seen = or i1 %tail_nonzero, %tail_nz
  %tail_next = add i64 %tail_i, 1
  br label %tail_scan
round_decide_half:
  %q_odd = and i64 %ext_q_next, 1
  %q_isodd = icmp ne i64 %q_odd, 0
  %tie_up = or i1 %tail_nonzero, %q_isodd
  br label %round_decide
round_decide:
  %round_up = phi i1 [ %round_gt5, %round_digit ], [ %tie_up, %round_decide_half ]
  %q_bumped = add i64 %ext_q_next, 1
  %q_rounded = select i1 %round_up, i64 %q_bumped, i64 %ext_q_next
  %limit_ptr = getelementptr [18 x i64], ptr @.float_pow10_int, i64 0, i64 %precision
  %limit = load i64, ptr %limit_ptr
  %low_precision = sub i64 %precision, 1
  %low_ptr = getelementptr [18 x i64], ptr @.float_pow10_int, i64 0, i64 %low_precision
  %low_limit = load i64, ptr %low_ptr
  %q_overflow = icmp sge i64 %q_rounded, %limit
  %candidate_q = select i1 %q_overflow, i64 %low_limit, i64 %q_rounded
  %candidate_exp_up = add i64 %base_exp, 1
  %candidate_exp = select i1 %q_overflow, i64 %candidate_exp_up, i64 %base_exp
  br label %reconstruct

reconstruct:
  %recon_exp0 = sub i64 %candidate_exp, %precision
  %recon_exp = add i64 %recon_exp0, 1
  %two_m = shl i64 %significand, 1
  %four_m = shl i64 %significand, 2
  %bound_lower = sub i64 %two_m, 1
  %bound_lower_pow2 = sub i64 %four_m, 1
  %bound_a_low = select i1 %power_of_two, i64 %bound_lower_pow2, i64 %bound_lower
  %e_minus_one = sub i64 %binary_e, 1
  %e_minus_two = sub i64 %binary_e, 2
  %bound_b_low = select i1 %power_of_two, i64 %e_minus_two, i64 %e_minus_one
  %bound_a_high = add i64 %two_m, 1
  %bound_b_high = sub i64 %binary_e, 1
  %cmp_low = call i64 @scute_float_bound_cmp(i64 %candidate_q, i64 %recon_exp, i64 %bound_a_low, i64 %bound_b_low)
  %cmp_high = call i64 @scute_float_bound_cmp(i64 %candidate_q, i64 %recon_exp, i64 %bound_a_high, i64 %bound_b_high)
  %mantissa_odd = and i64 %mantissa, 1
  %mantissa_even = icmp eq i64 %mantissa_odd, 0
  %above_low = icmp sgt i64 %cmp_low, 0
  %on_low = icmp eq i64 %cmp_low, 0
  %tie_low = and i1 %on_low, %mantissa_even
  %low_ok = or i1 %above_low, %tie_low
  %below_high = icmp slt i64 %cmp_high, 0
  %on_high = icmp eq i64 %cmp_high, 0
  %tie_high = and i1 %on_high, %mantissa_even
  %high_ok = or i1 %below_high, %tie_high
  %matches = and i1 %low_ok, %high_ok
  br i1 %matches, label %found, label %not_found

not_found:
  %at_max = icmp sge i64 %precision, 17
  %precision_next = add i64 %precision, 1
  br i1 %at_max, label %found, label %next_precision

next_precision:
  br label %p_loop

found:
  %digit_base = getelementptr [24 x i8], ptr @.float_digits, i64 0, i64 0
  br label %digit_loop

digit_loop:
  %digit_i = phi i64 [ %precision, %found ], [ %digit_prev, %digit_loop ]
  %digit_q = phi i64 [ %candidate_q, %found ], [ %digit_qnext, %digit_loop ]
  %digit_index = sub i64 %digit_i, 1
  %digit_qnext = udiv i64 %digit_q, 10
  %digit_rem = urem i64 %digit_q, 10
  %digit_add = add i64 %digit_rem, 48
  %digit_char = trunc i64 %digit_add to i8
  %digit_ptr = getelementptr i8, ptr %digit_base, i64 %digit_index
  store i8 %digit_char, ptr %digit_ptr
  %digit_prev = sub i64 %digit_i, 1
  %digit_done = icmp eq i64 %digit_index, 0
  br i1 %digit_done, label %format, label %digit_loop

format:
  %out_base = getelementptr [64 x i8], ptr @.float_out, i64 0, i64 0
  br i1 %negative, label %write_sign, label %after_sign

write_sign:
  %sign_ptr = getelementptr i8, ptr %out_base, i64 0
  store i8 45, ptr %sign_ptr
  br label %after_sign

after_sign:
  %pos0 = select i1 %negative, i64 1, i64 0
  %sci_low = icmp slt i64 %candidate_exp, -4
  %sci_high = icmp sge i64 %candidate_exp, 16
  %scientific = or i1 %sci_low, %sci_high
  br i1 %scientific, label %format_sci, label %format_fixed

format_fixed:
  %exp_negative = icmp slt i64 %candidate_exp, 0
  br i1 %exp_negative, label %fixed_negative, label %fixed_positive

fixed_positive:
  %int_digits = add i64 %candidate_exp, 1
  %needs_point = icmp sgt i64 %precision, %int_digits
  br i1 %needs_point, label %fixed_decimal, label %fixed_integer

fixed_integer:
  %pos_a = call i64 @scute_float_copy_digits(ptr %out_base, i64 %pos0, i64 0, i64 %precision)
  %zero_count = sub i64 %int_digits, %precision
  %pos_b = call i64 @scute_float_zeros(ptr %out_base, i64 %pos_a, i64 %zero_count)
  %pos_c = call i64 @scute_float_putc(ptr %out_base, i64 %pos_b, i8 46)
  %pos_d = call i64 @scute_float_putc(ptr %out_base, i64 %pos_c, i8 48)
  br label %terminate

fixed_decimal:
  %pos_e = call i64 @scute_float_copy_digits(ptr %out_base, i64 %pos0, i64 0, i64 %int_digits)
  %pos_f = call i64 @scute_float_putc(ptr %out_base, i64 %pos_e, i8 46)
  %frac_digits = sub i64 %precision, %int_digits
  %pos_g = call i64 @scute_float_copy_digits(ptr %out_base, i64 %pos_f, i64 %int_digits, i64 %frac_digits)
  br label %terminate

fixed_negative:
  %pos_h = call i64 @scute_float_putc(ptr %out_base, i64 %pos0, i8 48)
  %pos_i = call i64 @scute_float_putc(ptr %out_base, i64 %pos_h, i8 46)
  %neg_lead0 = sub i64 0, %candidate_exp
  %neg_lead = sub i64 %neg_lead0, 1
  %pos_j = call i64 @scute_float_zeros(ptr %out_base, i64 %pos_i, i64 %neg_lead)
  %pos_k = call i64 @scute_float_copy_digits(ptr %out_base, i64 %pos_j, i64 0, i64 %precision)
  br label %terminate

format_sci:
  %first_ptr = getelementptr [24 x i8], ptr @.float_digits, i64 0, i64 0
  %first_digit = load i8, ptr %first_ptr
  %pos_l = call i64 @scute_float_putc(ptr %out_base, i64 %pos0, i8 %first_digit)
  %has_fraction = icmp sgt i64 %precision, 1
  br i1 %has_fraction, label %sci_fraction, label %sci_exponent

sci_fraction:
  %pos_m = call i64 @scute_float_putc(ptr %out_base, i64 %pos_l, i8 46)
  %rest_digits = sub i64 %precision, 1
  %pos_n = call i64 @scute_float_copy_digits(ptr %out_base, i64 %pos_m, i64 1, i64 %rest_digits)
  br label %sci_exponent

sci_exponent:
  %pos_o = phi i64 [ %pos_l, %format_sci ], [ %pos_n, %sci_fraction ]
  %pos_p = call i64 @scute_float_putc(ptr %out_base, i64 %pos_o, i8 101)
  %exp_nonnegative = icmp sge i64 %candidate_exp, 0
  br i1 %exp_nonnegative, label %exp_plus, label %exp_minus

exp_plus:
  %pos_q = call i64 @scute_float_putc(ptr %out_base, i64 %pos_p, i8 43)
  br label %exp_digits

exp_minus:
  %pos_r = call i64 @scute_float_putc(ptr %out_base, i64 %pos_p, i8 45)
  %exp_abs0 = sub i64 0, %candidate_exp
  br label %exp_digits

exp_digits:
  %pos_s = phi i64 [ %pos_q, %exp_plus ], [ %pos_r, %exp_minus ]
  %exp_abs = phi i64 [ %candidate_exp, %exp_plus ], [ %exp_abs0, %exp_minus ]
  %exp_big = icmp sge i64 %exp_abs, 100
  br i1 %exp_big, label %exp_three, label %exp_two

exp_three:
  %hundreds = udiv i64 %exp_abs, 100
  %rest = urem i64 %exp_abs, 100
  %tens3 = udiv i64 %rest, 10
  %ones3 = urem i64 %rest, 10
  %hundreds_ch = add i64 %hundreds, 48
  %tens3_ch = add i64 %tens3, 48
  %ones3_ch = add i64 %ones3, 48
  %hundreds8 = trunc i64 %hundreds_ch to i8
  %tens3_8 = trunc i64 %tens3_ch to i8
  %ones3_8 = trunc i64 %ones3_ch to i8
  %pos_t = call i64 @scute_float_putc(ptr %out_base, i64 %pos_s, i8 %hundreds8)
  %pos_u = call i64 @scute_float_putc(ptr %out_base, i64 %pos_t, i8 %tens3_8)
  %pos_v = call i64 @scute_float_putc(ptr %out_base, i64 %pos_u, i8 %ones3_8)
  br label %terminate

exp_two:
  %single_digit_exp = icmp slt i64 %exp_abs, 10
  br i1 %single_digit_exp, label %exp_one, label %exp_pair

exp_one:
  %ones1 = urem i64 %exp_abs, 10
  %ones1_ch = add i64 %ones1, 48
  %ones1_8 = trunc i64 %ones1_ch to i8
  %pos_w1 = call i64 @scute_float_putc(ptr %out_base, i64 %pos_s, i8 48)
  %pos_x1 = call i64 @scute_float_putc(ptr %out_base, i64 %pos_w1, i8 %ones1_8)
  br label %terminate

exp_pair:
  %tens = udiv i64 %exp_abs, 10
  %ones = urem i64 %exp_abs, 10
  %tens_ch = add i64 %tens, 48
  %ones_ch = add i64 %ones, 48
  %tens8 = trunc i64 %tens_ch to i8
  %ones8 = trunc i64 %ones_ch to i8
  %pos_w = call i64 @scute_float_putc(ptr %out_base, i64 %pos_s, i8 %tens8)
  %pos_x = call i64 @scute_float_putc(ptr %out_base, i64 %pos_w, i8 %ones8)
  br label %terminate

terminate:
  %final_pos = phi i64 [ %pos_d, %fixed_integer ], [ %pos_g, %fixed_decimal ], [ %pos_k, %fixed_negative ], [ %pos_v, %exp_three ], [ %pos_x1, %exp_one ], [ %pos_x, %exp_pair ]
  %nul_ptr = getelementptr i8, ptr %out_base, i64 %final_pos
  store i8 0, ptr %nul_ptr
  ret ptr %out_base
}

`)
}
