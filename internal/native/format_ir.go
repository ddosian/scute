package native

import "fmt"

// Fixed-point f-string formatting.
//
// The first format-spec slice supports `.[0-9]f` on numeric values. A value is
// converted to double, scaled by 10^N, rounded with the hand-written
// scute_float_roundeven helper (round half to even, no libm call), split into
// whole and fractional integer parts, and printed with
// zero padding. This is deliberately narrower than Python's format
// mini-language; unsupported specs remain explicit errors.
//
// The helper rounds the binary double, so a value that is exactly halfway in
// decimal but not in binary can differ from CPython in the last digit. That
// divergence is documented in docs/STDLIB.md.

func (e *emitter) emitFormatSupport(m containerMessages) {
	badNumber := e.str("TypeError: format code 'f' requires a number")
	tooLarge := e.str("OverflowError: formatted number is too large")

	var powDouble, powInt string
	powDouble = "@.fixed_pow10 = internal constant [10 x double] [double 1.0"
	powInt = "@.fixed_pow10_int = internal constant [10 x i64] [i64 1"
	value := int64(1)
	for exponent := 1; exponent <= 9; exponent++ {
		value *= 10
		powDouble += fmt.Sprintf(", double %d.0", value)
		powInt += fmt.Sprintf(", i64 %d", value)
	}
	powDouble += "]\n"
	powInt += "]\n"
	e.out.WriteString(powDouble)
	e.out.WriteString(powInt)
	e.line("")

	fmt.Fprintf(&e.out, `define internal i64 @scute_fixed_strlen(ptr %%text) {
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

define internal i64 @scute_format_fixed(i64 %%value, i64 %%decimals) {
entry:
  %%too_many = icmp ugt i64 %%decimals, 9
  br i1 %%too_many, label %%bad, label %%check_type
check_type:
  %%tag = and i64 %%value, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%is_float = icmp eq i64 %%tag, 5
  %%is_num0 = or i1 %%is_int, %%is_bool
  %%is_num = or i1 %%is_num0, %%is_float
  br i1 %%is_num, label %%convert, label %%bad_type
convert:
  %%flt = call i64 @scute_float_from_value(i64 %%value)
  %%addr = and i64 %%flt, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%number = load double, ptr %%ptr
  %%bits = bitcast double %%number to i64
  %%negative = icmp slt i64 %%bits, 0
  %%abs_bits = and i64 %%bits, 9223372036854775807
  %%abs_number = bitcast i64 %%abs_bits to double
  %%scale_ptr = getelementptr [10 x double], ptr @.fixed_pow10, i64 0, i64 %%decimals
  %%scale = load double, ptr %%scale_ptr
  %%scaled = fmul double %%abs_number, %%scale
  %%rounded = call double @scute_float_roundeven(double %%scaled)
  %%too_big = fcmp oge double %%rounded, 9223372036854775808.0
  br i1 %%too_big, label %%bad, label %%split
split:
  %%integer = fptosi double %%rounded to i64
  %%scale_int_ptr = getelementptr [10 x i64], ptr @.fixed_pow10_int, i64 0, i64 %%decimals
  %%scale_int = load i64, ptr %%scale_int_ptr
  %%whole = udiv i64 %%integer, %%scale_int
  %%frac = urem i64 %%integer, %%scale_int
  %%whole_tagged = call i64 @scute_tag_int(i64 %%whole)
  %%whole_ptr = call ptr @scute_rt_str(i64 %%whole_tagged)
  %%whole_len = call i64 @scute_fixed_strlen(ptr %%whole_ptr)
  %%has_frac = icmp ugt i64 %%decimals, 0
  %%frac_extra0 = add i64 %%decimals, 1
  %%frac_extra = select i1 %%has_frac, i64 %%frac_extra0, i64 0
  %%sign_extra = select i1 %%negative, i64 1, i64 0
  %%total0 = add i64 %%whole_len, %%frac_extra
  %%total1 = add i64 %%total0, %%sign_extra
  %%total = add i64 %%total1, 1
  %%out = call ptr @scute_alloc(i64 %%total)
  %%start = select i1 %%negative, i64 1, i64 0
  br i1 %%negative, label %%write_sign, label %%copy_whole
write_sign:
  store i8 45, ptr %%out
  br label %%copy_whole
copy_whole:
  %%wi = phi i64 [ 0, %%write_sign ], [ 0, %%split ], [ %%wnext, %%whole_body ]
  %%wdone = icmp sge i64 %%wi, %%whole_len
  br i1 %%wdone, label %%after_whole, label %%whole_body
whole_body:
  %%srcp = getelementptr i8, ptr %%whole_ptr, i64 %%wi
  %%srcch = load i8, ptr %%srcp
  %%dst_index = add i64 %%start, %%wi
  %%dstp = getelementptr i8, ptr %%out, i64 %%dst_index
  store i8 %%srcch, ptr %%dstp
  %%wnext = add i64 %%wi, 1
  br label %%copy_whole
after_whole:
  %%pos = add i64 %%start, %%whole_len
  br i1 %%has_frac, label %%write_dot, label %%finish
write_dot:
  %%dotp = getelementptr i8, ptr %%out, i64 %%pos
  store i8 46, ptr %%dotp
  %%pos_dot = add i64 %%pos, 1
  %%frac_tagged = call i64 @scute_tag_int(i64 %%frac)
  %%frac_ptr = call ptr @scute_rt_str(i64 %%frac_tagged)
  %%frac_len = call i64 @scute_fixed_strlen(ptr %%frac_ptr)
  %%pad = sub i64 %%decimals, %%frac_len
  br label %%pad_loop
pad_loop:
  %%pi = phi i64 [ 0, %%write_dot ], [ %%pnext, %%pad_body ]
  %%pdone = icmp sge i64 %%pi, %%pad
  br i1 %%pdone, label %%copy_frac, label %%pad_body
pad_body:
  %%pad_index = add i64 %%pos_dot, %%pi
  %%padp = getelementptr i8, ptr %%out, i64 %%pad_index
  store i8 48, ptr %%padp
  %%pnext = add i64 %%pi, 1
  br label %%pad_loop
copy_frac:
  %%fi = phi i64 [ 0, %%pad_loop ], [ %%fnext, %%frac_body ]
  %%fdone = icmp sge i64 %%fi, %%frac_len
  br i1 %%fdone, label %%after_frac, label %%frac_body
frac_body:
  %%fsrcp = getelementptr i8, ptr %%frac_ptr, i64 %%fi
  %%fch = load i8, ptr %%fsrcp
  %%fpos = add i64 %%pos_dot, %%pad
  %%findex = add i64 %%fpos, %%fi
  %%fdstp = getelementptr i8, ptr %%out, i64 %%findex
  store i8 %%fch, ptr %%fdstp
  %%fnext = add i64 %%fi, 1
  br label %%copy_frac
after_frac:
  %%endpos = add i64 %%pos_dot, %%decimals
  br label %%finish
finish:
  %%finalpos = phi i64 [ %%pos, %%after_whole ], [ %%endpos, %%after_frac ]
  %%nullp = getelementptr i8, ptr %%out, i64 %%finalpos
  store i8 0, ptr %%nullp
  %%out_addr = ptrtoint ptr %%out to i64
  %%tagged = or i64 %%out_addr, 4
  ret i64 %%tagged
bad_type:
  call void @scute_rt_error(ptr %s)
  unreachable
bad:
  call void @scute_rt_error(ptr %s)
  unreachable
}
`, badNumber, tooLarge)
}
