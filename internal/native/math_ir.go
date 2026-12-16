package native

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

// Native math module support (P11.03).
//
// The core sqrt/fabs/floor/ceil/trunc/isnan/isinf/copysign helpers in
// stdlib_ir.go stay libm-free. The extended float helpers below call the C
// math library and are emitted only when the program can reach math, so simple
// programs and SDK-free cross builds keep no libm references. The compiler
// records reachable native modules in ir.Program.NativeModules; emitter tests
// that construct IR directly fall back to scanning import instructions.
//
// New binders use emitStdlibBinder, so argument errors and domain/range
// failures travel the cooperative exception channel and are catchable from
// Python.

func (e *emitter) scanMathUsage() {
	for _, name := range e.program.NativeModules {
		if name == "math" {
			e.usesMath = true
			return
		}
	}
	for _, fn := range e.program.Functions {
		if fn == nil {
			continue
		}
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				if instr.Op != ir.OpImport {
					continue
				}
				for _, spec := range instr.Imports {
					if spec.Module == "math" && e.modules["math"] == nil {
						e.usesMath = true
						return
					}
				}
			}
		}
	}
}

// mathFunctionArity returns the function-object arity metadata for a math
// function value. Variadic functions report zero positional parameters.
func mathFunctionArity(name string) int {
	switch name {
	case "sqrt", "fabs", "floor", "ceil", "trunc", "isnan", "isinf",
		"isfinite", "sin", "cos", "tan", "asin", "acos", "atan",
		"sinh", "cosh", "tanh", "asinh", "acosh", "atanh",
		"exp", "expm1", "exp2", "log1p", "log2", "log10",
		"cbrt", "degrees", "radians", "erf", "erfc", "gamma", "lgamma",
		"fsum", "factorial", "isqrt", "modf", "frexp", "ulp":
		return 1
	case "copysign", "atan2", "log", "pow", "fmod", "remainder",
		"ldexp", "nextafter", "comb", "perm", "prod", "dist":
		return 2
	case "isclose":
		return 4
	case "hypot", "gcd", "lcm":
		return 0
	}
	return 1
}

// llvmDouble formats a Go float as an exact LLVM double literal.
func llvmDouble(value float64) string {
	text := strconv.FormatFloat(value, 'g', -1, 64)
	if !strings.ContainsAny(text, ".eE") {
		text += ".0"
	}
	return text
}

// emitMathUnary emits a one-argument float helper backed by a libm function.
// mode selects the domain/overflow check; "none" has no check.
func (e *emitter) emitMathUnary(name, symbol, mode, domainErr, rangeErr string) {
	var b strings.Builder
	fmt.Fprintf(&b, "define internal i64 @scute_math_%s(i64 %%value) {\nentry:\n", name)
	b.WriteString("  %x = call double @scute_math_double_arg(i64 %value)\n")
	switch mode {
	case "unit":
		b.WriteString("  %ax = call double @scute_math_abs_double(double %x)\n  %bad = fcmp ogt double %ax, 1.0\n  br i1 %bad, label %domain, label %ok\nok:\n")
	case "acosh":
		b.WriteString("  %bad = fcmp olt double %x, 1.0\n  br i1 %bad, label %domain, label %ok\nok:\n")
	case "atanh":
		b.WriteString("  %hi = fcmp oge double %x, 1.0\n  %lo = fcmp ole double %x, -1.0\n  %bad = or i1 %hi, %lo\n  br i1 %bad, label %domain, label %ok\nok:\n")
	case "positive":
		b.WriteString("  %bad = fcmp ole double %x, 0.0\n  br i1 %bad, label %domain, label %ok\nok:\n")
	case "log1p":
		b.WriteString("  %bad = fcmp ole double %x, -1.0\n  br i1 %bad, label %domain, label %ok\nok:\n")
	case "gamma":
		b.WriteString("  %le0 = fcmp ole double %x, 0.0\n  br i1 %le0, label %checkint, label %ok\ncheckint:\n  %tr = call double @scute_float_trunc(double %x)\n  %isint = fcmp oeq double %x, %tr\n  br i1 %isint, label %domain, label %ok\nok:\n")
	}
	switch mode {
	case "overflow":
		fmt.Fprintf(&b, "  %%r0 = call double @%s(double %%x)\n  %%r = call double @scute_math_guard_overflow(double %%x, double %%r0)\n", symbol)
	case "gamma":
		if name == "gamma" {
			b.WriteString("  %r0 = call double @tgamma(double %x)\n")
		} else {
			b.WriteString("  %r0 = call double @lgamma(double %x)\n")
		}
		b.WriteString("  %r = call double @scute_math_guard_overflow(double %x, double %r0)\n")
	default:
		fmt.Fprintf(&b, "  %%r = call double @%s(double %%x)\n", symbol)
	}
	b.WriteString("  %tagged = call i64 @scute_math_float(double %r)\n  ret i64 %tagged\n")
	if mode != "none" && mode != "overflow" {
		fmt.Fprintf(&b, "domain:\n  call void @scute_raise(ptr %s)\n  ret i64 3\n", domainErr)
	}
	b.WriteString("}\n\n")
	e.rawText(b.String())
}

// emitMathExtendedSupport emits libm declarations, extended math helpers and
// their first-class function binders. It is called only when the program can
// reach math.
func (e *emitter) emitMathExtendedSupport() {
	typeErr := e.str("TypeError: must be real number")
	domainErr := e.str("ValueError: math domain error")
	rangeErr := e.str("OverflowError: math range error")
	intErr := e.str("TypeError: integer argument expected")
	bigOverflow := e.str("OverflowError: math integer argument too large")
	zeroDiv := e.str("ZeroDivisionError: division by zero")

	var b strings.Builder
	b.WriteString(`declare double @sin(double)
declare double @cos(double)
declare double @tan(double)
declare double @asin(double)
declare double @acos(double)
declare double @atan(double)
declare double @atan2(double, double)
declare double @sinh(double)
declare double @cosh(double)
declare double @tanh(double)
declare double @asinh(double)
declare double @acosh(double)
declare double @atanh(double)
declare double @exp(double)
declare double @expm1(double)
declare double @exp2(double)
declare double @log(double)
declare double @log1p(double)
declare double @log2(double)
declare double @log10(double)
declare double @pow(double, double)
declare double @cbrt(double)
declare double @fmod(double, double)
declare double @remainder(double, double)
declare double @erf(double)
declare double @erfc(double)
declare double @tgamma(double)
declare double @lgamma(double)
declare double @modf(double, ptr)
declare double @frexp(double, ptr)
declare double @ldexp(double, i32)
declare double @nextafter(double, double)

define internal double @scute_math_abs_double(double %value) {
entry:
  %bits = bitcast double %value to i64
  %masked = and i64 %bits, 9223372036854775807
  %absolute = bitcast i64 %masked to double
  ret double %absolute
}

define internal double @scute_math_double_arg(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %is_int = icmp eq i64 %tag, 1
  %is_bool = icmp eq i64 %tag, 2
  %is_integer = or i1 %is_int, %is_bool
  br i1 %is_integer, label %integer, label %check_float
integer:
  %raw = ashr i64 %value, 3
  %number = sitofp i64 %raw to double
  ret double %number
check_float:
  %is_float = icmp eq i64 %tag, 5
  br i1 %is_float, label %floating, label %check_big
floating:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %number2 = load double, ptr %ptr
  ret double %number2
check_big:
  %is_obj = icmp eq i64 %tag, 0
  br i1 %is_obj, label %big_check, label %bad
big_check:
  %big_raw = call i64 @scute_is_bigint(i64 %value)
  %is_big = icmp ne i64 %big_raw, 0
  br i1 %is_big, label %big, label %bad
big:
  %tagged = call i64 @scute_bigint_to_float(i64 %value)
  %baddr = and i64 %tagged, -8
  %bptr = inttoptr i64 %baddr to ptr
  %bnum = load double, ptr %bptr
  ret double %bnum
bad:
  call void @scute_raise(ptr @@TYPE@@)
  ret double 0.0
}

define internal double @scute_math_guard_overflow(double %input, double %result) {
entry:
  %inord = fcmp ord double %input, %input
  %bits = bitcast double %result to i64
  %absbits = and i64 %bits, 9223372036854775807
  %isinf = icmp eq i64 %absbits, 9218868437227405312
  %bad = and i1 %inord, %isinf
  br i1 %bad, label %over, label %ok
over:
  call void @scute_raise(ptr @@RANGE@@)
  ret double 0.0
ok:
  ret double %result
}

define internal double @scute_math_guard_overflow2(double %a, double %b, double %result) {
entry:
  %aord = fcmp ord double %a, %a
  %bord = fcmp ord double %b, %b
  %both = and i1 %aord, %bord
  %bits = bitcast double %result to i64
  %absbits = and i64 %bits, 9223372036854775807
  %isinf = icmp eq i64 %absbits, 9218868437227405312
  %bad = and i1 %both, %isinf
  br i1 %bad, label %over, label %ok
over:
  call void @scute_raise(ptr @@RANGE@@)
  ret double 0.0
ok:
  ret double %result
}

define internal i64 @scute_math_int_arg(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isint = icmp eq i64 %tag, 1
  br i1 %isint, label %same, label %check_bool
same:
  ret i64 %value
check_bool:
  %isbool = icmp eq i64 %tag, 2
  br i1 %isbool, label %bool, label %check_big
bool:
  %raw = ashr i64 %value, 3
  %tagged = call i64 @scute_tag_int(i64 %raw)
  ret i64 %tagged
check_big:
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %obj, label %bad
obj:
  %bigraw = call i64 @scute_is_bigint(i64 %value)
  %isbig = icmp ne i64 %bigraw, 0
  br i1 %isbig, label %same, label %bad
bad:
  call void @scute_raise(ptr @@INT@@)
  ret i64 1
}

define internal i64 @scute_math_int_raw_nonneg(i64 %value, ptr %negmsg) {
entry:
  %v = call i64 @scute_math_int_arg(i64 %value)
  %tag = and i64 %v, 7
  %isint = icmp eq i64 %tag, 1
  br i1 %isint, label %small, label %big
small:
  %raw = ashr i64 %v, 3
  %neg = icmp slt i64 %raw, 0
  br i1 %neg, label %bad, label %ok
big:
  %addr = and i64 %v, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %isneg = icmp eq i64 %sign, 1
  br i1 %isneg, label %bad, label %toolarge
ok:
  ret i64 %raw
bad:
  call void @scute_raise(ptr %negmsg)
  ret i64 0
toolarge:
  call void @scute_raise(ptr @@BIGOVER@@)
  ret i64 0
}

define internal i64 @scute_math_isfinite(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %isint = icmp eq i64 %tag, 1
  %isbool = icmp eq i64 %tag, 2
  %issmall = or i1 %isint, %isbool
  br i1 %issmall, label %true, label %check_float
check_float:
  %isfloat = icmp eq i64 %tag, 5
  br i1 %isfloat, label %floating, label %check_big
floating:
  %x = call double @scute_math_double_arg(i64 %value)
  %bits = bitcast double %x to i64
  %abs = and i64 %bits, 9223372036854775807
  %isinf = icmp eq i64 %abs, 9218868437227405312
  %ord = fcmp ord double %x, %x
  %notinf = xor i1 %isinf, true
  %finite = and i1 %ord, %notinf
  br i1 %finite, label %true, label %false
check_big:
  %isobj = icmp eq i64 %tag, 0
  br i1 %isobj, label %big, label %bad
big:
  %bigraw = call i64 @scute_is_bigint(i64 %value)
  %isbig = icmp ne i64 %bigraw, 0
  br i1 %isbig, label %true, label %bad
bad:
  call void @scute_raise(ptr @@TYPE@@)
  ret i64 2
true:
  ret i64 10
false:
  ret i64 2
}

define internal i64 @scute_math_degrees(i64 %value) {
entry:
  %x = call double @scute_math_double_arg(i64 %value)
  %r = fmul double %x, @@DEGREES@@
  %tagged = call i64 @scute_math_float(double %r)
  ret i64 %tagged
}

define internal i64 @scute_math_radians(i64 %value) {
entry:
  %x = call double @scute_math_double_arg(i64 %value)
  %r = fmul double %x, @@RADIANS@@
  %tagged = call i64 @scute_math_float(double %r)
  ret i64 %tagged
}

define internal i64 @scute_math_ulp(i64 %value) {
entry:
  %x = call double @scute_math_double_arg(i64 %value)
  %bits = bitcast double %x to i64
  %absbits = and i64 %bits, 9223372036854775807
  %exp = lshr i64 %absbits, 52
  %special = icmp eq i64 %exp, 2047
  br i1 %special, label %special_case, label %finite
special_case:
  %special_d = bitcast i64 %absbits to double
  %special_t = call i64 @scute_math_float(double %special_d)
  ret i64 %special_t
finite:
  %small = icmp ule i64 %exp, 52
  br i1 %small, label %small_case, label %normal
small_case:
  %small_t = call i64 @scute_math_float(double 0x0000000000000001)
  ret i64 %small_t
normal:
  %newexp = sub i64 %exp, 52
  %newbits = shl i64 %newexp, 52
  %result = bitcast i64 %newbits to double
  %tagged = call i64 @scute_math_float(double %result)
  ret i64 %tagged
}

define internal i64 @scute_math_modf(i64 %value) {
entry:
  %x = call double @scute_math_double_arg(i64 %value)
  %wholep = alloca double
  %frac = call double @modf(double %x, ptr %wholep)
  %whole = load double, ptr %wholep
  %ft = call i64 @scute_math_float(double %frac)
  %wt = call i64 @scute_math_float(double %whole)
  %tuple = call i64 @scute_tuple_new(i64 2)
  call void @scute_tuple_init(i64 %tuple, i64 0, i64 %ft)
  call void @scute_tuple_init(i64 %tuple, i64 1, i64 %wt)
  ret i64 %tuple
}

define internal i64 @scute_math_frexp(i64 %value) {
entry:
  %x = call double @scute_math_double_arg(i64 %value)
  %expp = alloca i32
  %mant = call double @frexp(double %x, ptr %expp)
  %exp = load i32, ptr %expp
  %exp64 = sext i32 %exp to i64
  %expt = call i64 @scute_tag_int(i64 %exp64)
  %mt = call i64 @scute_math_float(double %mant)
  %tuple = call i64 @scute_tuple_new(i64 2)
  call void @scute_tuple_init(i64 %tuple, i64 0, i64 %mt)
  call void @scute_tuple_init(i64 %tuple, i64 1, i64 %expt)
  ret i64 %tuple
}

define internal i64 @scute_math_ldexp(i64 %xval, i64 %ival) {
entry:
  %x = call double @scute_math_double_arg(i64 %xval)
  %iv = call i64 @scute_math_int_arg(i64 %ival)
  %tag = and i64 %iv, 7
  %issmall = icmp ne i64 %tag, 0
  br i1 %issmall, label %small, label %big
small:
  %raw = ashr i64 %iv, 3
  %hi = icmp sgt i64 %raw, 2147483647
  %lo = icmp slt i64 %raw, -2147483648
  %toolarge = or i1 %hi, %lo
  br i1 %toolarge, label %huge_exp, label %direct
big:
  %addr = and i64 %iv, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %isneg = icmp eq i64 %sign, 1
  br i1 %isneg, label %huge_neg, label %huge_pos
huge_exp:
  %rawneg = icmp slt i64 %raw, 0
  br i1 %rawneg, label %huge_neg, label %huge_pos
huge_pos:
  %bits = bitcast double %x to i64
  %absbits = and i64 %bits, 9223372036854775807
  %iszero = icmp eq i64 %absbits, 0
  %isinfnan = icmp uge i64 %absbits, 9218868437227405312
  %nonspecial = or i1 %iszero, %isinfnan
  br i1 %nonspecial, label %call_pos_special, label %overflow
huge_neg:
  br label %call_neg_special
call_pos_special:
  %rps = call double @ldexp(double %x, i32 100000)
  %tps = call i64 @scute_math_float(double %rps)
  ret i64 %tps
call_neg_special:
  %rns = call double @ldexp(double %x, i32 -100000)
  %tns = call i64 @scute_math_float(double %rns)
  ret i64 %tns
direct:
  %ei = trunc i64 %raw to i32
  %r = call double @ldexp(double %x, i32 %ei)
  %g = call double @scute_math_guard_overflow(double %x, double %r)
  %t = call i64 @scute_math_float(double %g)
  ret i64 %t
overflow:
  call void @scute_raise(ptr @@RANGE@@)
  ret i64 3
}

define internal i64 @scute_math_atan2(i64 %left, i64 %right) {
entry:
  %y = call double @scute_math_double_arg(i64 %left)
  %x = call double @scute_math_double_arg(i64 %right)
  %r = call double @atan2(double %y, double %x)
  %tagged = call i64 @scute_math_float(double %r)
  ret i64 %tagged
}

define internal i64 @scute_math_fmod(i64 %left, i64 %right) {
entry:
  %x = call double @scute_math_double_arg(i64 %left)
  %y = call double @scute_math_double_arg(i64 %right)
  %yzero = fcmp oeq double %y, 0.0
  %xb = bitcast double %x to i64
  %xa = and i64 %xb, 9223372036854775807
  %xisinf = icmp eq i64 %xa, 9218868437227405312
  %bad = or i1 %yzero, %xisinf
  br i1 %bad, label %domain, label %ok
ok:
  %r = call double @fmod(double %x, double %y)
  %tagged = call i64 @scute_math_float(double %r)
  ret i64 %tagged
domain:
  call void @scute_raise(ptr @@DOMAIN@@)
  ret i64 3
}

define internal i64 @scute_math_remainder(i64 %left, i64 %right) {
entry:
  %x = call double @scute_math_double_arg(i64 %left)
  %y = call double @scute_math_double_arg(i64 %right)
  %yzero = fcmp oeq double %y, 0.0
  %xb = bitcast double %x to i64
  %xa = and i64 %xb, 9223372036854775807
  %xisinf = icmp eq i64 %xa, 9218868437227405312
  %bad = or i1 %yzero, %xisinf
  br i1 %bad, label %domain, label %ok
ok:
  %r = call double @remainder(double %x, double %y)
  %tagged = call i64 @scute_math_float(double %r)
  ret i64 %tagged
domain:
  call void @scute_raise(ptr @@DOMAIN@@)
  ret i64 3
}

define internal i64 @scute_math_pow(i64 %left, i64 %right) {
entry:
  %x = call double @scute_math_double_arg(i64 %left)
  %y = call double @scute_math_double_arg(i64 %right)
  %yb = bitcast double %y to i64
  %yab = and i64 %yb, 9223372036854775807
  %yexp = lshr i64 %yab, 52
  %yfinite = icmp ne i64 %yexp, 2047
  %xzero = fcmp oeq double %x, 0.0
  %yneg = fcmp olt double %y, 0.0
  %bad_zero0 = and i1 %xzero, %yneg
  %bad_zero = and i1 %bad_zero0, %yfinite
  %xneg = fcmp olt double %x, 0.0
  %ytr = call double @scute_float_trunc(double %y)
  %ynonint = fcmp une double %y, %ytr
  %neg_finite = and i1 %xneg, %yfinite
  %bad_neg = and i1 %neg_finite, %ynonint
  %bad = or i1 %bad_zero, %bad_neg
  br i1 %bad, label %domain, label %ok
ok:
  %r0 = call double @pow(double %x, double %y)
  %r = call double @scute_math_guard_overflow2(double %x, double %y, double %r0)
  %tagged = call i64 @scute_math_float(double %r)
  ret i64 %tagged
domain:
  call void @scute_raise(ptr @@DOMAIN@@)
  ret i64 3
}

define internal i64 @scute_math_nextafter(i64 %left, i64 %right) {
entry:
  %x = call double @scute_math_double_arg(i64 %left)
  %y = call double @scute_math_double_arg(i64 %right)
  %r = call double @nextafter(double %x, double %y)
  %tagged = call i64 @scute_math_float(double %r)
  ret i64 %tagged
}

define internal i64 @scute_math_log(i64 %xval, i64 %baseval) {
entry:
  %omitted = icmp eq i64 %baseval, -2
  br i1 %omitted, label %natural, label %withbase
natural:
  %x = call double @scute_math_double_arg(i64 %xval)
  %bad = fcmp ole double %x, 0.0
  br i1 %bad, label %domain, label %natok
natok:
  %r = call double @log(double %x)
  %t = call i64 @scute_math_float(double %r)
  ret i64 %t
withbase:
  %x2 = call double @scute_math_double_arg(i64 %xval)
  %b = call double @scute_math_double_arg(i64 %baseval)
  %xbad = fcmp ole double %x2, 0.0
  %bbad = fcmp ole double %b, 0.0
  %bad2 = or i1 %xbad, %bbad
  br i1 %bad2, label %domain, label %checkone
checkone:
  %bone = fcmp oeq double %b, 1.0
  br i1 %bone, label %zerodiv, label %calc
calc:
  %lx = call double @log(double %x2)
  %lb = call double @log(double %b)
  %r2 = fdiv double %lx, %lb
  %t2 = call i64 @scute_math_float(double %r2)
  ret i64 %t2
domain:
  call void @scute_raise(ptr @@DOMAIN@@)
  ret i64 3
zerodiv:
  call void @scute_raise(ptr @@ZERODIV@@)
  ret i64 3
}

`)
	replacer := strings.NewReplacer(
		"@@TYPE@@", typeErr,
		"@@DOMAIN@@", domainErr,
		"@@RANGE@@", rangeErr,
		"@@INT@@", intErr,
		"@@BIGOVER@@", bigOverflow,
		"@@ZERODIV@@", zeroDiv,
		"@@DEGREES@@", llvmDouble(180.0/math.Pi),
		"@@RADIANS@@", llvmDouble(math.Pi/180.0),
	)
	e.rawText(replacer.Replace(b.String()))

	unary := []struct {
		name, symbol, mode string
	}{
		{"sin", "sin", "none"},
		{"cos", "cos", "none"},
		{"tan", "tan", "none"},
		{"asin", "asin", "unit"},
		{"acos", "acos", "unit"},
		{"atan", "atan", "none"},
		{"sinh", "sinh", "overflow"},
		{"cosh", "cosh", "overflow"},
		{"tanh", "tanh", "none"},
		{"asinh", "asinh", "none"},
		{"acosh", "acosh", "acosh"},
		{"atanh", "atanh", "atanh"},
		{"exp", "exp", "overflow"},
		{"expm1", "expm1", "overflow"},
		{"exp2", "exp2", "overflow"},
		{"log1p", "log1p", "log1p"},
		{"log2", "log2", "positive"},
		{"log10", "log10", "positive"},
		{"cbrt", "cbrt", "none"},
		{"erf", "erf", "none"},
		{"erfc", "erfc", "none"},
		{"gamma", "tgamma", "gamma"},
		{"lgamma", "lgamma", "gamma"},
	}
	for _, spec := range unary {
		e.emitMathUnary(spec.name, spec.symbol, spec.mode, domainErr, rangeErr)
	}

	e.emitMathIterableSupport(domainErr, rangeErr, intErr, bigOverflow, zeroDiv)
	e.emitMathIntSupport(domainErr, rangeErr, intErr, bigOverflow)
	e.emitMathExtraBinders()
}

// emitMathExtraBinders emits the first-class binders for the extended math
// functions. Every entry added to the math module registry has a matching
// binder symbol because the module dictionary materialises function values.
func (e *emitter) emitMathExtraBinders() {
	unary := []string{
		"sin", "cos", "tan", "asin", "acos", "atan",
		"sinh", "cosh", "tanh", "asinh", "acosh", "atanh",
		"exp", "expm1", "exp2", "log1p", "log2", "log10",
		"cbrt", "degrees", "radians", "erf", "erfc", "gamma", "lgamma",
		"isfinite", "fsum", "factorial", "isqrt", "modf", "frexp", "ulp",
	}
	for _, name := range unary {
		helper := fmt.Sprintf("call i64 @scute_math_%s(i64 %%s)", name)
		e.emitStdlibBinder("math", name, []binderParam{{name: "x", required: true}}, func(args []string) string {
			return fmt.Sprintf(helper, args[0])
		})
	}
	binary := []string{
		"atan2", "pow", "fmod", "remainder", "ldexp", "nextafter", "dist",
	}
	for _, name := range binary {
		paramNames := [2]string{"x", "y"}
		switch name {
		case "atan2":
			paramNames = [2]string{"y", "x"}
		case "ldexp":
			paramNames = [2]string{"x", "i"}
		case "dist":
			paramNames = [2]string{"p", "q"}
		}
		helper := fmt.Sprintf("call i64 @scute_math_%s(i64 %%s, i64 %%s)", name)
		e.emitStdlibBinder("math", name, []binderParam{
			{name: paramNames[0], required: true},
			{name: paramNames[1], required: true},
		}, func(args []string) string {
			return fmt.Sprintf(helper, args[0], args[1])
		})
	}
	// log(x) and log(x, base): base defaults to an impossible i64 sentinel so
	// an explicit None is still rejected as a non-number.
	e.emitStdlibBinder("math", "log", []binderParam{
		{name: "x", required: true},
		{name: "base", required: false, def: "-2"},
	}, func(args []string) string {
		return fmt.Sprintf("call i64 @scute_math_log(i64 %s, i64 %s)", args[0], args[1])
	})
	e.emitStdlibBinder("math", "perm", []binderParam{
		{name: "n", required: true},
		{name: "k", required: false, def: "3"},
	}, func(args []string) string {
		return fmt.Sprintf("call i64 @scute_math_perm(i64 %s, i64 %s)", args[0], args[1])
	})
	e.emitStdlibBinder("math", "comb", []binderParam{
		{name: "n", required: true},
		{name: "k", required: true},
	}, func(args []string) string {
		return fmt.Sprintf("call i64 @scute_math_comb(i64 %s, i64 %s)", args[0], args[1])
	})
	e.emitStdlibBinder("math", "prod", []binderParam{
		{name: "iterable", required: true},
		{name: "start", required: false, keywordOnly: true, def: fmt.Sprintf("%d", (1<<3)|tagInt)},
	}, func(args []string) string {
		return fmt.Sprintf("call i64 @scute_math_prod(i64 %s, i64 %s)", args[0], args[1])
	})
	e.emitStdlibBinder("math", "isclose", []binderParam{
		{name: "a", required: true},
		{name: "b", required: true},
		{name: "rel_tol", required: false, keywordOnly: true, defFloat: "1e-09"},
		{name: "abs_tol", required: false, keywordOnly: true, defFloat: "0.0"},
	}, func(args []string) string {
		return fmt.Sprintf("call i64 @scute_math_isclose(i64 %s, i64 %s, i64 %s, i64 %s)", args[0], args[1], args[2], args[3])
	})

	variadic := []string{"hypot", "gcd", "lcm"}
	for _, name := range variadic {
		symbol := "math." + name
		arityMsg := e.str("TypeError: " + symbol + "() called with invalid arguments")
		var b strings.Builder
		fmt.Fprintf(&b, "define internal i64 @scute_bind_math_%s(i32 %%argc, ptr %%argv, i64 %%kwdict, i64 %%closure) {\n", name)
		b.WriteString("entry:\n")
		fmt.Fprintf(&b, "  %%remaining = call i64 @scute_dict_len_raw(i64 %%kwdict)\n")
		fmt.Fprintf(&b, "  %%haskw = icmp sgt i64 %%remaining, 0\n")
		fmt.Fprintf(&b, "  br i1 %%haskw, label %%err, label %%ok\nok:\n")
		if name == "hypot" {
			fmt.Fprintf(&b, "  %%result = call i64 @scute_math_hypot_values(i32 %%argc, ptr %%argv)\n")
		} else {
			fmt.Fprintf(&b, "  %%result = call i64 @scute_math_%s_values(i32 %%argc, ptr %%argv)\n", name)
		}
		b.WriteString("  ret i64 %result\nerr:\n")
		fmt.Fprintf(&b, "  call void @scute_raise(ptr %s)\n", arityMsg)
		b.WriteString("  ret i64 3\n}\n\n")
		e.rawText(b.String())
	}
}
