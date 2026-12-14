package native

import (
	"fmt"
	"strings"
)

// Conversion runtime support: int(), float(), str(), repr(), bool() and f-string
// formatting, emitted as target-independent LLVM IR.
//
// int(x) truncates floats toward zero and parses decimal strings; float(x)
// promotes numbers and parses decimal strings. Everything is range-checked
// first: an integer that does not fit the 61-bit tagged payload becomes a boxed
// big integer, and out-of-range float to int conversions never reach fptosi
// (which would be undefined).
//
// String parsing accepts only what this helper can convert exactly or promote.
// int() accepts optional surrounding ASCII whitespace, an optional sign and
// decimal digits, and promotes to a big integer when the value does not fit.
// float() additionally accepts a decimal point, a base-ten exponent, and the
// special values inf, infinity and nan (case-insensitive), but refuses more
// than 15 significant digits or an exponent outside [-22, 22], because scaling
// such a mantissa would round twice and could silently produce a different
// value from CPython. Refusals are explicit ValueError diagnostics, never a
// wrong number.

func (e *emitter) emitConversionSupport(m containerMessages) {
	var powers strings.Builder
	powers.WriteString("@.conv_pow10 = internal constant [23 x double] [double 1.0e+00")
	for exponent := 1; exponent <= 22; exponent++ {
		powers.WriteString(fmt.Sprintf(", double 1.0e+%02d", exponent))
	}
	powers.WriteString("]\n")
	e.out.WriteString(powers.String())
	e.line(`@.conv_inf = private unnamed_addr constant [4 x i8] c"inf\00", align 1`)
	e.line(`@.conv_infinity = private unnamed_addr constant [9 x i8] c"infinity\00", align 1`)
	e.line(`@.conv_nan = private unnamed_addr constant [4 x i8] c"nan\00", align 1`)
	e.line("")

	fmt.Fprintf(&e.out, `define internal i64 @scute_match_ci(ptr %%text, i64 %%at, i64 %%stop, ptr %%word, i64 %%len) {
entry:
  %%span = sub i64 %%stop, %%at
  %%same_len = icmp eq i64 %%span, %%len
  br i1 %%same_len, label %%loop, label %%no
loop:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%next ]
  %%done = icmp sge i64 %%i, %%len
  br i1 %%done, label %%yes, label %%body
body:
  %%pos = add i64 %%at, %%i
  %%cp = getelementptr i8, ptr %%text, i64 %%pos
  %%ch = load i8, ptr %%cp
  %%low0 = icmp uge i8 %%ch, 65
  %%low1 = icmp ule i8 %%ch, 90
  %%upper = and i1 %%low0, %%low1
  %%lowered = add i8 %%ch, 32
  %%lowch = select i1 %%upper, i8 %%lowered, i8 %%ch
  %%wp = getelementptr i8, ptr %%word, i64 %%i
  %%want = load i8, ptr %%wp
  %%match = icmp eq i8 %%lowch, %%want
  br i1 %%match, label %%next, label %%no
next:
  %%inext = add i64 %%i, 1
  br label %%loop
yes:
  ret i64 1
no:
  ret i64 0
}

define internal { i64, i64 } @scute_trim(ptr %%text) {
entry:
  br label %%leading
leading:
  %%i = phi i64 [ 0, %%entry ], [ %%inext, %%lead_body ]
  %%p = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%p
  %%at_end = icmp eq i8 %%ch, 0
  br i1 %%at_end, label %%empty, label %%lead_check
lead_check:
  %%space = call i64 @scute_is_space(i8 %%ch)
  %%isspace = icmp ne i64 %%space, 0
  br i1 %%isspace, label %%lead_body, label %%scan_end
lead_body:
  %%inext = add i64 %%i, 1
  br label %%leading
scan_end:
  br label %%trailing
trailing:
  %%j = phi i64 [ %%i, %%scan_end ], [ %%jnext, %%trail_body ]
  %%q = getelementptr i8, ptr %%text, i64 %%j
  %%tch = load i8, ptr %%q
  %%tend = icmp eq i8 %%tch, 0
  br i1 %%tend, label %%shrink, label %%trail_body
trail_body:
  %%jnext = add i64 %%j, 1
  br label %%trailing
shrink:
  %%end = phi i64 [ %%j, %%trailing ], [ %%endnext, %%shrink_body ]
  %%more = icmp ugt i64 %%end, %%i
  br i1 %%more, label %%shrink_check, label %%done
shrink_check:
  %%prev = sub i64 %%end, 1
  %%rp = getelementptr i8, ptr %%text, i64 %%prev
  %%rch = load i8, ptr %%rp
  %%rspace = call i64 @scute_is_space(i8 %%rch)
  %%risspace = icmp ne i64 %%rspace, 0
  br i1 %%risspace, label %%shrink_body, label %%done
shrink_body:
  %%endnext = sub i64 %%end, 1
  br label %%shrink
empty:
  %%none0 = insertvalue { i64, i64 } undef, i64 0, 0
  %%none1 = insertvalue { i64, i64 } %%none0, i64 0, 1
  ret { i64, i64 } %%none1
done:
  %%first0 = insertvalue { i64, i64 } undef, i64 %%i, 0
  %%first1 = insertvalue { i64, i64 } %%first0, i64 %%end, 1
  ret { i64, i64 } %%first1
}

define internal i64 @scute_int_from_string(i64 %%value) {
entry:
  %%addr = and i64 %%value, -8
  %%text = inttoptr i64 %%addr to ptr
  %%bounds = call { i64, i64 } @scute_trim(ptr %%text)
  %%start = extractvalue { i64, i64 } %%bounds, 0
  %%stop = extractvalue { i64, i64 } %%bounds, 1
  %%empty = icmp eq i64 %%start, %%stop
  br i1 %%empty, label %%invalid, label %%sign
sign:
  %%sp = getelementptr i8, ptr %%text, i64 %%start
  %%sc = load i8, ptr %%sp
  %%neg = icmp eq i8 %%sc, 45
  %%pos = icmp eq i8 %%sc, 43
  %%hassign = or i1 %%neg, %%pos
  %%advanced = add i64 %%start, 1
  %%first = select i1 %%hassign, i64 %%advanced, i64 %%start
  br label %%digits
digits:
  %%i = phi i64 [ %%first, %%sign ], [ %%inext, %%next ]
  %%acc = phi i64 [ 0, %%sign ], [ %%accnext, %%next ]
  %%count = phi i64 [ 0, %%sign ], [ %%countnext, %%next ]
  %%done = icmp sge i64 %%i, %%stop
  br i1 %%done, label %%finish, label %%body
body:
  %%dp = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%dp
  %%low = icmp uge i8 %%ch, 48
  %%high = icmp ule i8 %%ch, 57
  %%isdigit = and i1 %%low, %%high
  br i1 %%isdigit, label %%digit, label %%invalid
digit:
  %%toolarge = icmp ugt i64 %%acc, 115292150460684697
  br i1 %%toolarge, label %%overflow, label %%accumulate
accumulate:
  %%dv = zext i8 %%ch to i64
  %%d = sub i64 %%dv, 48
  %%scaled = mul i64 %%acc, 10
  %%accnext = add i64 %%scaled, %%d
  %%exceed = icmp ugt i64 %%accnext, 1152921504606846975
  br i1 %%exceed, label %%overflow, label %%next
next:
  %%countnext = add i64 %%count, 1
  %%inext = add i64 %%i, 1
  br label %%digits
finish:
  %%nodigits = icmp eq i64 %%count, 0
  br i1 %%nodigits, label %%invalid, label %%apply
apply:
  %%negative = sub i64 0, %%acc
  %%raw = select i1 %%neg, i64 %%negative, i64 %%acc
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, 1
  ret i64 %%tagged
invalid:
  call void @scute_rt_error(ptr %s)
  unreachable
overflow:
  ; The magnitude does not fit the tagged payload, so reparse the digits into
  ; limbs. The big-integer parser validates every character itself, so an
  ; invalid trailing digit still raises ValueError.
  %%sign64 = zext i1 %%neg to i64
  %%bigparsed = call i64 @scute_bigint_from_digits(ptr %%text, i64 %%first, i64 %%stop, i64 %%sign64)
  ret i64 %%bigparsed
}

define internal i64 @scute_float_from_string(i64 %%value) {
entry:
  %%addr = and i64 %%value, -8
  %%text = inttoptr i64 %%addr to ptr
  %%bounds = call { i64, i64 } @scute_trim(ptr %%text)
  %%start = extractvalue { i64, i64 } %%bounds, 0
  %%stop = extractvalue { i64, i64 } %%bounds, 1
  %%empty = icmp eq i64 %%start, %%stop
  br i1 %%empty, label %%invalid, label %%sign
sign:
  %%sp = getelementptr i8, ptr %%text, i64 %%start
  %%sc = load i8, ptr %%sp
  %%neg = icmp eq i8 %%sc, 45
  %%pos = icmp eq i8 %%sc, 43
  %%hassign = or i1 %%neg, %%pos
  %%advanced = add i64 %%start, 1
  %%first = select i1 %%hassign, i64 %%advanced, i64 %%start
  br label %%special
special:
  %%isfull = call i64 @scute_match_ci(ptr %%text, i64 %%first, i64 %%stop, ptr @.conv_infinity, i64 8)
  %%isfullb = icmp ne i64 %%isfull, 0
  br i1 %%isfullb, label %%special_inf, label %%try_short
try_short:
  %%isshort = call i64 @scute_match_ci(ptr %%text, i64 %%first, i64 %%stop, ptr @.conv_inf, i64 3)
  %%isshortb = icmp ne i64 %%isshort, 0
  br i1 %%isshortb, label %%special_inf, label %%try_nan
try_nan:
  %%isnan = call i64 @scute_match_ci(ptr %%text, i64 %%first, i64 %%stop, ptr @.conv_nan, i64 3)
  %%isnanb = icmp ne i64 %%isnan, 0
  br i1 %%isnanb, label %%special_nan, label %%mantissa
special_inf:
  %%posinf = call i64 @scute_float_make(double 0x7FF0000000000000)
  %%neginf = call i64 @scute_float_make(double 0xFFF0000000000000)
  %%infres = select i1 %%neg, i64 %%neginf, i64 %%posinf
  ret i64 %%infres
special_nan:
  %%nanres = call i64 @scute_float_make(double 0x7FF8000000000000)
  ret i64 %%nanres
mantissa:
  %%i = phi i64 [ %%first, %%try_nan ], [ %%inext, %%m_accumulate ], [ %%idot, %%m_dot ]
  %%acc = phi i64 [ 0, %%try_nan ], [ %%accnext, %%m_accumulate ], [ %%acc, %%m_dot ]
  %%exp = phi i64 [ 0, %%try_nan ], [ %%expnext, %%m_accumulate ], [ %%exp, %%m_dot ]
  %%sig = phi i64 [ 0, %%try_nan ], [ %%signext, %%m_accumulate ], [ %%sig, %%m_dot ]
  %%digits = phi i64 [ 0, %%try_nan ], [ %%digitsnext, %%m_accumulate ], [ %%digits, %%m_dot ]
  %%frac = phi i1 [ false, %%try_nan ], [ %%frac, %%m_accumulate ], [ true, %%m_dot ]
  %%done = icmp sge i64 %%i, %%stop
  br i1 %%done, label %%exponent, label %%m_char
m_char:
  %%cp = getelementptr i8, ptr %%text, i64 %%i
  %%ch = load i8, ptr %%cp
  %%low = icmp uge i8 %%ch, 48
  %%high = icmp ule i8 %%ch, 57
  %%isdigit = and i1 %%low, %%high
  br i1 %%isdigit, label %%m_body, label %%m_non_digit
m_non_digit:
  %%isdot = icmp eq i8 %%ch, 46
  %%notfrac = xor i1 %%frac, true
  %%dot_ok = and i1 %%isdot, %%notfrac
  br i1 %%dot_ok, label %%m_dot, label %%exponent
m_dot:
  %%idot = add i64 %%i, 1
  br label %%mantissa
m_body:
  %%dv = zext i8 %%ch to i64
  %%d = sub i64 %%dv, 48
  %%started = icmp ne i64 %%acc, 0
  %%nonzero = icmp ne i64 %%d, 0
  %%significant = or i1 %%started, %%nonzero
  %%sigadd = zext i1 %%significant to i64
  %%signext = add i64 %%sig, %%sigadd
  %%toomany = icmp ugt i64 %%signext, 15
  br i1 %%toomany, label %%limited, label %%m_accumulate
m_accumulate:
  %%scaled = mul i64 %%acc, 10
  %%accnext = add i64 %%scaled, %%d
  %%digitsnext = add i64 %%digits, 1
  %%step = select i1 %%frac, i64 -1, i64 0
  %%expnext = add i64 %%exp, %%step
  %%inext = add i64 %%i, 1
  br label %%mantissa
exponent:
  %%nodigits = icmp eq i64 %%digits, 0
  br i1 %%nodigits, label %%invalid, label %%check_e
check_e:
  %%at_end = icmp sge i64 %%i, %%stop
  br i1 %%at_end, label %%build, label %%e_char
e_char:
  %%ep = getelementptr i8, ptr %%text, i64 %%i
  %%ech = load i8, ptr %%ep
  %%islower = icmp eq i8 %%ech, 101
  %%isupper = icmp eq i8 %%ech, 69
  %%hase = or i1 %%islower, %%isupper
  br i1 %%hase, label %%exp_sign, label %%invalid
exp_sign:
  %%after = add i64 %%i, 1
  %%inrange = icmp slt i64 %%after, %%stop
  br i1 %%inrange, label %%exp_read_sign, label %%invalid
exp_read_sign:
  %%ssp = getelementptr i8, ptr %%text, i64 %%after
  %%ssch = load i8, ptr %%ssp
  %%eneg = icmp eq i8 %%ssch, 45
  %%epos = icmp eq i8 %%ssch, 43
  %%hasexpsign = or i1 %%eneg, %%epos
  %%after2 = add i64 %%after, 1
  %%expfirst = select i1 %%hasexpsign, i64 %%after2, i64 %%after
  br label %%exp_loop
exp_loop:
  %%xi = phi i64 [ %%expfirst, %%exp_read_sign ], [ %%xinext, %%exp_body ]
  %%xval = phi i64 [ 0, %%exp_read_sign ], [ %%xnext, %%exp_body ]
  %%xcount = phi i64 [ 0, %%exp_read_sign ], [ %%xcountnext, %%exp_body ]
  %%xdone = icmp sge i64 %%xi, %%stop
  br i1 %%xdone, label %%exp_done, label %%exp_char
exp_char:
  %%xp = getelementptr i8, ptr %%text, i64 %%xi
  %%xch = load i8, ptr %%xp
  %%xlow = icmp uge i8 %%xch, 48
  %%xhigh = icmp ule i8 %%xch, 57
  %%xdigit = and i1 %%xlow, %%xhigh
  br i1 %%xdigit, label %%exp_body, label %%invalid
exp_body:
  %%xdv = zext i8 %%xch to i64
  %%xd = sub i64 %%xdv, 48
  %%xscaled = mul i64 %%xval, 10
  %%xnext = add i64 %%xscaled, %%xd
  %%xcountnext = add i64 %%xcount, 1
  %%xinext = add i64 %%xi, 1
  %%xbig = icmp ugt i64 %%xval, 1000
  br i1 %%xbig, label %%limited, label %%exp_loop
exp_done:
  %%noxdigits = icmp eq i64 %%xcount, 0
  br i1 %%noxdigits, label %%invalid, label %%apply_sign
apply_sign:
  %%negated = sub i64 0, %%xval
  %%xdelta = select i1 %%eneg, i64 %%negated, i64 %%xval
  br label %%build
build:
  %%delta = phi i64 [ 0, %%check_e ], [ %%xdelta, %%apply_sign ]
  %%totalexp = add i64 %%exp, %%delta
  %%tooneg = icmp slt i64 %%totalexp, -22
  %%toopos = icmp sgt i64 %%totalexp, 22
  %%outofrange = or i1 %%tooneg, %%toopos
  br i1 %%outofrange, label %%limited, label %%scale
scale:
  %%mant = sitofp i64 %%acc to double
  %%zerop = icmp eq i64 %%totalexp, 0
  br i1 %%zerop, label %%sign_result, label %%check_scale
check_scale:
  %%positive = icmp sgt i64 %%totalexp, 0
  br i1 %%positive, label %%multiply, label %%divide
multiply:
  %%mp = getelementptr [23 x double], ptr @.conv_pow10, i64 0, i64 %%totalexp
  %%mpow = load double, ptr %%mp
  %%mres = fmul double %%mant, %%mpow
  br label %%sign_result
divide:
  %%negexp = sub i64 0, %%totalexp
  %%dp = getelementptr [23 x double], ptr @.conv_pow10, i64 0, i64 %%negexp
  %%dpow = load double, ptr %%dp
  %%dres = fdiv double %%mant, %%dpow
  br label %%sign_result
sign_result:
  %%mag = phi double [ %%mant, %%scale ], [ %%mres, %%multiply ], [ %%dres, %%divide ]
  %%flipped = fneg double %%mag
  %%final = select i1 %%neg, double %%flipped, double %%mag
  %%tagged = call i64 @scute_float_make(double %%final)
  ret i64 %%tagged
invalid:
  call void @scute_rt_error(ptr %s)
  unreachable
limited:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_int_from_value(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%number = or i1 %%is_int, %%is_bool
  br i1 %%number, label %%integer, label %%check_big
integer:
  %%raw = ashr i64 %%value, 3
  %%shifted_int = shl i64 %%raw, 3
  %%retagged_int = or i64 %%shifted_int, 1
  ret i64 %%retagged_int
check_big:
  %%big_raw = call i64 @scute_is_bigint(i64 %%value)
  %%big = icmp ne i64 %%big_raw, 0
  br i1 %%big, label %%bigint_same, label %%check_float
bigint_same:
  ret i64 %%value
check_float:
  %%is_float = icmp eq i64 %%tag, 5
  br i1 %%is_float, label %%floating, label %%check_string
check_string:
  %%is_str = icmp eq i64 %%tag, 4
  br i1 %%is_str, label %%string, label %%check_instance
check_instance:
  %%inst_raw = call i64 @scute_is_instance(i64 %%value)
  %%is_inst = icmp ne i64 %%inst_raw, 0
  br i1 %%is_inst, label %%instance, label %%bad_type
instance:
  %%hooked = call i64 @scute_instance_int(i64 %%value)
  ret i64 %%hooked
floating:
  %%addr = and i64 %%value, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%number64 = load double, ptr %%ptr
  %%truncated = call double @scute_float_trunc(double %%number64)
  %%isnan = fcmp uno double %%truncated, %%truncated
  br i1 %%isnan, label %%nan_error, label %%check_infinite
check_infinite:
  %%posinf = fcmp oeq double %%truncated, 0x7FF0000000000000
  %%neginf = fcmp oeq double %%truncated, 0xFFF0000000000000
  %%infinite = or i1 %%posinf, %%neginf
  br i1 %%infinite, label %%inf_error, label %%check_bounds
check_bounds:
  %%toohigh = fcmp oge double %%truncated, 0x43B0000000000000
  %%toolow = fcmp olt double %%truncated, 0xC3B0000000000000
  %%outofrange = or i1 %%toohigh, %%toolow
  br i1 %%outofrange, label %%convert_big, label %%convert
convert_big:
  %%bigvalue = call i64 @scute_float_to_bigint(double %%truncated)
  ret i64 %%bigvalue
convert:
  %%truncated_int = fptosi double %%truncated to i64
  %%shifted_float = shl i64 %%truncated_int, 3
  %%retagged_float = or i64 %%shifted_float, 1
  ret i64 %%retagged_float
string:
  %%parsed = call i64 @scute_int_from_string(i64 %%value)
  ret i64 %%parsed
bad_type:
  call void @scute_rt_error(ptr %s)
  unreachable
nan_error:
  call void @scute_rt_error(ptr %s)
  unreachable
inf_error:
  call void @scute_rt_error(ptr %s)
  unreachable
}

define internal i64 @scute_float_from_value(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_int = icmp eq i64 %%tag, 1
  %%is_bool = icmp eq i64 %%tag, 2
  %%number = or i1 %%is_int, %%is_bool
  br i1 %%number, label %%integer, label %%check_big
integer:
  %%raw = ashr i64 %%value, 3
  %%as_double = sitofp i64 %%raw to double
  %%tagged = call i64 @scute_float_make(double %%as_double)
  ret i64 %%tagged
check_big:
  %%big_raw = call i64 @scute_is_bigint(i64 %%value)
  %%big = icmp ne i64 %%big_raw, 0
  br i1 %%big, label %%bigint_float, label %%check_float
bigint_float:
  %%bigconverted = call i64 @scute_bigint_to_float(i64 %%value)
  ret i64 %%bigconverted
check_float:
  %%is_float = icmp eq i64 %%tag, 5
  br i1 %%is_float, label %%same, label %%check_string
same:
  ret i64 %%value
check_string:
  %%is_str = icmp eq i64 %%tag, 4
  br i1 %%is_str, label %%string, label %%check_instance
check_instance:
  %%inst_raw = call i64 @scute_is_instance(i64 %%value)
  %%is_inst = icmp ne i64 %%inst_raw, 0
  br i1 %%is_inst, label %%instance, label %%bad_type
instance:
  %%hooked = call i64 @scute_instance_float(i64 %%value)
  ret i64 %%hooked
string:
  %%parsed = call i64 @scute_float_from_string(i64 %%value)
  ret i64 %%parsed
bad_type:
  call void @scute_rt_error(ptr %s)
  unreachable
}

`, m.intLiteral, m.floatLiteral, m.floatLimited,
		m.intArgument, m.intNaN, m.intInfinity, m.floatArgument)
}
