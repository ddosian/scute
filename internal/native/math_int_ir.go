package native

import "strings"

// Extended math helpers that iterate Python values or perform exact integer
// arithmetic. They are emitted only when the program can reach math.

func (e *emitter) emitMathIterableSupport(domainErr, rangeErr, intErr, bigOverflow, zeroDiv string) {
	text := `define internal i64 @scute_math_hypot_values(i32 %argc, ptr %argv) {
entry:
  br label %scan1
scan1:
  %i = phi i32 [ 0, %entry ], [ %inext, %scan1_body ]
  %max = phi double [ 0.0, %entry ], [ %maxnext, %scan1_body ]
  %hasnan = phi i64 [ 0, %entry ], [ %hasnannext, %scan1_body ]
  %done = icmp sge i32 %i, %argc
  br i1 %done, label %after1, label %scan1_body
scan1_body:
  %p = getelementptr i64, ptr %argv, i32 %i
  %v = load i64, ptr %p
  %d = call double @scute_math_double_arg(i64 %v)
  %isnan = fcmp uno double %d, %d
  %hasnannext = select i1 %isnan, i64 1, i64 %hasnan
  %absd = call double @scute_math_abs_double(double %d)
  %greater = fcmp ogt double %absd, %max
  %maxnext = select i1 %greater, double %absd, double %max
  %inext = add i32 %i, 1
  br label %scan1
after1:
  %maxbits = bitcast double %max to i64
  %maxabsbits = and i64 %maxbits, 9223372036854775807
  %maxisinf = icmp eq i64 %maxabsbits, 9218868437227405312
  br i1 %maxisinf, label %ret_inf, label %check_nan
check_nan:
  %hasnanb = icmp ne i64 %hasnan, 0
  br i1 %hasnanb, label %ret_nan, label %check_zero
check_zero:
  %iszero = fcmp oeq double %max, 0.0
  br i1 %iszero, label %ret_zero, label %scan2_setup
scan2_setup:
  br label %scan2
scan2:
  %j = phi i32 [ 0, %scan2_setup ], [ %jnext, %scan2_body ]
  %sum = phi double [ 0.0, %scan2_setup ], [ %sumnext, %scan2_body ]
  %done2 = icmp sge i32 %j, %argc
  br i1 %done2, label %finish, label %scan2_body
scan2_body:
  %p2 = getelementptr i64, ptr %argv, i32 %j
  %v2 = load i64, ptr %p2
  %d2 = call double @scute_math_double_arg(i64 %v2)
  %scaled = fdiv double %d2, %max
  %sq = fmul double %scaled, %scaled
  %sumnext = fadd double %sum, %sq
  %jnext = add i32 %j, 1
  br label %scan2
finish:
  %root = call double @llvm.sqrt.f64(double %sum)
  %result = fmul double %max, %root
  %tagged = call i64 @scute_math_float(double %result)
  ret i64 %tagged
ret_inf:
  %inft = call i64 @scute_math_float(double 0x7FF0000000000000)
  ret i64 %inft
ret_nan:
  %nant = call i64 @scute_math_float(double 0x7FF8000000000000)
  ret i64 %nant
ret_zero:
  %zt = call i64 @scute_math_float(double 0.0)
  ret i64 %zt
}

define internal i64 @scute_math_fsum(i64 %iterable) {
entry:
  %iter = call i64 @scute_get_iter(i64 %iterable)
  %sum_slot = alloca double
  store double 0.0, ptr %sum_slot
  %comp_slot = alloca double
  store double 0.0, ptr %comp_slot
  %pos_slot = alloca i64
  store i64 0, ptr %pos_slot
  %neg_slot = alloca i64
  store i64 0, ptr %neg_slot
  %nan_slot = alloca i64
  store i64 0, ptr %nan_slot
  br label %loop
loop:
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %elem = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %after, label %body
body:
  %x = call double @scute_math_double_arg(i64 %elem)
  %isnan = fcmp uno double %x, %x
  br i1 %isnan, label %mark_nan, label %check_pos
mark_nan:
  store i64 1, ptr %nan_slot
  br label %loop
check_pos:
  %ispos = fcmp oeq double %x, 0x7FF0000000000000
  br i1 %ispos, label %mark_pos, label %check_neg
mark_pos:
  store i64 1, ptr %pos_slot
  br label %loop
check_neg:
  %isneg = fcmp oeq double %x, 0xFFF0000000000000
  br i1 %isneg, label %mark_neg, label %accum
mark_neg:
  store i64 1, ptr %neg_slot
  br label %loop
accum:
  %s = load double, ptr %sum_slot
  %c = load double, ptr %comp_slot
  %t = fadd double %s, %x
  %tbits = bitcast double %t to i64
  %tabs = and i64 %tbits, 9223372036854775807
  %tinf = icmp eq i64 %tabs, 9218868437227405312
  %sord = fcmp ord double %s, %s
  %xord = fcmp ord double %x, %x
  %bothfin = and i1 %sord, %xord
  %overflow = and i1 %tinf, %bothfin
  br i1 %overflow, label %overflow_err, label %no_overflow
no_overflow:
  %as = call double @scute_math_abs_double(double %s)
  %ax = call double @scute_math_abs_double(double %x)
  %ge = fcmp oge double %as, %ax
  br i1 %ge, label %big_s, label %big_x
big_s:
  %smt = fsub double %s, %t
  %corr = fadd double %smt, %x
  %cnew = fadd double %c, %corr
  br label %store
big_x:
  %xmt = fsub double %x, %t
  %corr2 = fadd double %xmt, %s
  %cnew2 = fadd double %c, %corr2
  br label %store
store:
  %cfin = phi double [ %cnew, %big_s ], [ %cnew2, %big_x ]
  store double %t, ptr %sum_slot
  store double %cfin, ptr %comp_slot
  br label %loop
after:
  %nanv = load i64, ptr %nan_slot
  %hasnan = icmp ne i64 %nanv, 0
  br i1 %hasnan, label %ret_nan, label %check_infs
check_infs:
  %posv = load i64, ptr %pos_slot
  %negv = load i64, ptr %neg_slot
  %haspos = icmp ne i64 %posv, 0
  %hasneg = icmp ne i64 %negv, 0
  %both = and i1 %haspos, %hasneg
  br i1 %both, label %bad_inf, label %check_pos_only
check_pos_only:
  br i1 %haspos, label %ret_posinf, label %check_neg_only
check_neg_only:
  br i1 %hasneg, label %ret_neginf, label %normal_finish
normal_finish:
  %sf = load double, ptr %sum_slot
  %cf = load double, ptr %comp_slot
  %res = fadd double %sf, %cf
  %rt = call i64 @scute_math_float(double %res)
  ret i64 %rt
ret_nan:
  %nt = call i64 @scute_math_float(double 0x7FF8000000000000)
  ret i64 %nt
ret_posinf:
  %pt = call i64 @scute_math_float(double 0x7FF0000000000000)
  ret i64 %pt
ret_neginf:
  %nt2 = call i64 @scute_math_float(double 0xFFF0000000000000)
  ret i64 %nt2
bad_inf:
  call void @scute_raise(ptr @@FSUM@@)
  ret i64 3
overflow_err:
  call void @scute_raise(ptr @@FSUMOVER@@)
  ret i64 3
}

define internal i64 @scute_math_prod(i64 %iterable, i64 %start) {
entry:
  %iter = call i64 @scute_get_iter(i64 %iterable)
  br label %loop
loop:
  %acc = phi i64 [ %start, %entry ], [ %next, %body ]
  %pair = call { i64, i64 } @scute_iter_next(i64 %iter)
  %elem = extractvalue { i64, i64 } %pair, 0
  %done = extractvalue { i64, i64 } %pair, 1
  %finished = icmp ne i64 %done, 0
  br i1 %finished, label %exit, label %body
body:
  %next = call i64 @scute_binary_value(i64 2, i64 %acc, i64 %elem)
  br label %loop
exit:
  ret i64 %acc
}

define internal i64 @scute_math_dist(i64 %p, i64 %q) {
entry:
  %pi = call i64 @scute_get_iter(i64 %p)
  %qi = call i64 @scute_get_iter(i64 %q)
  %sum_slot = alloca double
  store double 0.0, ptr %sum_slot
  br label %loop
loop:
  %pp = call { i64, i64 } @scute_iter_next(i64 %pi)
  %pe = extractvalue { i64, i64 } %pp, 0
  %pd = extractvalue { i64, i64 } %pp, 1
  %qp = call { i64, i64 } @scute_iter_next(i64 %qi)
  %qe = extractvalue { i64, i64 } %qp, 0
  %qd = extractvalue { i64, i64 } %qp, 1
  %pfin = icmp ne i64 %pd, 0
  %qfin = icmp ne i64 %qd, 0
  br i1 %pfin, label %p_done, label %p_more
p_done:
  br i1 %qfin, label %finish, label %mismatch
p_more:
  br i1 %qfin, label %mismatch, label %body
body:
  %px = call double @scute_math_double_arg(i64 %pe)
  %qx = call double @scute_math_double_arg(i64 %qe)
  %diff = fsub double %px, %qx
  %sq = fmul double %diff, %diff
  %sum = load double, ptr %sum_slot
  %sumnext = fadd double %sum, %sq
  store double %sumnext, ptr %sum_slot
  br label %loop
finish:
  %final = load double, ptr %sum_slot
  %root = call double @llvm.sqrt.f64(double %final)
  %tagged = call i64 @scute_math_float(double %root)
  ret i64 %tagged
mismatch:
  call void @scute_raise(ptr @@DIM@@)
  ret i64 3
}

define internal i64 @scute_math_isclose(i64 %aval, i64 %bval, i64 %relval, i64 %absval) {
entry:
  %a = call double @scute_math_double_arg(i64 %aval)
  %b = call double @scute_math_double_arg(i64 %bval)
  %rel = call double @scute_math_double_arg(i64 %relval)
  %abs = call double @scute_math_double_arg(i64 %absval)
  %relneg = fcmp olt double %rel, 0.0
  %absneg = fcmp olt double %abs, 0.0
  %tolbad = or i1 %relneg, %absneg
  br i1 %tolbad, label %tolerr, label %check_eq
tolerr:
  call void @scute_raise(ptr @@TOL@@)
  ret i64 3
check_eq:
  %eq = fcmp oeq double %a, %b
  br i1 %eq, label %true, label %check_nan
check_nan:
  %an = fcmp uno double %a, %a
  %bn = fcmp uno double %b, %b
  %anynan = or i1 %an, %bn
  br i1 %anynan, label %false, label %check_inf
check_inf:
  %abits = bitcast double %a to i64
  %aabs = and i64 %abits, 9223372036854775807
  %ainf = icmp eq i64 %aabs, 9218868437227405312
  %bbits = bitcast double %b to i64
  %babs = and i64 %bbits, 9223372036854775807
  %binf = icmp eq i64 %babs, 9218868437227405312
  %anyinf = or i1 %ainf, %binf
  br i1 %anyinf, label %false, label %compute
compute:
  %diff = fsub double %a, %b
  %adiff = call double @scute_math_abs_double(double %diff)
  %aa = call double @scute_math_abs_double(double %a)
  %ab = call double @scute_math_abs_double(double %b)
  %ag = fcmp ogt double %aa, %ab
  %maxabs = select i1 %ag, double %aa, double %ab
  %scaled = fmul double %rel, %maxabs
  %scaled_lt_abs = fcmp olt double %scaled, %abs
  %tol = select i1 %scaled_lt_abs, double %abs, double %scaled
  %within = fcmp ole double %adiff, %tol
  br i1 %within, label %true, label %false
true:
  ret i64 10
false:
  ret i64 2
}

define internal i64 @scute_math_gcd2(i64 %a, i64 %b) {
entry:
  %aa = call i64 @scute_abs_value(i64 %a)
  %bb = call i64 @scute_abs_value(i64 %b)
  br label %loop
loop:
  %x = phi i64 [ %aa, %entry ], [ %y, %body ]
  %y = phi i64 [ %bb, %entry ], [ %r, %body ]
  %truth = call i64 @scute_truth_value(i64 %y)
  %nonzero = icmp ne i64 %truth, 0
  br i1 %nonzero, label %body, label %done
body:
  %r = call i64 @scute_binary_value(i64 5, i64 %x, i64 %y)
  br label %loop
done:
  ret i64 %x
}

define internal i64 @scute_math_gcd_values(i32 %argc, ptr %argv) {
entry:
  br label %loop
loop:
  %i = phi i32 [ 0, %entry ], [ %inext, %body ]
  %acc = phi i64 [ 1, %entry ], [ %next, %body ]
  %done = icmp sge i32 %i, %argc
  br i1 %done, label %exit, label %body
body:
  %p = getelementptr i64, ptr %argv, i32 %i
  %v0 = load i64, ptr %p
  %v = call i64 @scute_math_int_arg(i64 %v0)
  %next = call i64 @scute_math_gcd2(i64 %acc, i64 %v)
  %inext = add i32 %i, 1
  br label %loop
exit:
  ret i64 %acc
}

define internal i64 @scute_math_lcm2(i64 %a, i64 %b) {
entry:
  %aa = call i64 @scute_abs_value(i64 %a)
  %bb = call i64 @scute_abs_value(i64 %b)
  %atruth = call i64 @scute_truth_value(i64 %aa)
  %btruth = call i64 @scute_truth_value(i64 %bb)
  %azero = icmp eq i64 %atruth, 0
  %bzero = icmp eq i64 %btruth, 0
  %anyzero = or i1 %azero, %bzero
  br i1 %anyzero, label %zero, label %compute
zero:
  ret i64 1
compute:
  %g = call i64 @scute_math_gcd2(i64 %aa, i64 %bb)
  %q = call i64 @scute_binary_value(i64 12, i64 %aa, i64 %g)
  %prod = call i64 @scute_binary_value(i64 2, i64 %q, i64 %bb)
  ret i64 %prod
}

define internal i64 @scute_math_lcm_values(i32 %argc, ptr %argv) {
entry:
  br label %loop
loop:
  %i = phi i32 [ 0, %entry ], [ %inext, %body ]
  %acc = phi i64 [ 9, %entry ], [ %next, %body ]
  %done = icmp sge i32 %i, %argc
  br i1 %done, label %exit, label %body
body:
  %p = getelementptr i64, ptr %argv, i32 %i
  %v0 = load i64, ptr %p
  %v = call i64 @scute_math_int_arg(i64 %v0)
  %next = call i64 @scute_math_lcm2(i64 %acc, i64 %v)
  %inext = add i32 %i, 1
  br label %loop
exit:
  ret i64 %acc
}

`
	e.rawText(strings.NewReplacer(
		"@@FSUM@@", e.str("ValueError: -inf + inf in fsum"),
		"@@FSUMOVER@@", e.str("OverflowError: intermediate overflow in fsum"),
		"@@DIM@@", e.str("ValueError: both points must have the same number of dimensions"),
		"@@TOL@@", e.str("ValueError: tolerances must be non-negative"),
	).Replace(text))
}

func (e *emitter) emitMathIntSupport(domainErr, rangeErr, intErr, bigOverflow string) {
	factorialNeg := e.str("ValueError: factorial() not defined for negative values")
	combN := e.str("ValueError: n must be a non-negative integer")
	combK := e.str("ValueError: k must be a non-negative integer")
	permK := e.str("ValueError: k must be a non-negative integer")
	isqrtNeg := e.str("ValueError: isqrt() argument must be nonnegative")
	text := `define internal i64 @scute_math_factorial(i64 %value) {
entry:
  %n = call i64 @scute_math_int_raw_nonneg(i64 %value, ptr @@FACTNEG@@)
  %huge = icmp sgt i64 %n, 100000
  br i1 %huge, label %too_large, label %setup
setup:
  br label %loop
loop:
  %i = phi i64 [ 2, %setup ], [ %inext, %body ]
  %acc = phi i64 [ 9, %setup ], [ %accnext, %body ]
  %done = icmp sgt i64 %i, %n
  br i1 %done, label %exit, label %body
body:
  %itag = call i64 @scute_tag_int(i64 %i)
  %accnext = call i64 @scute_binary_value(i64 2, i64 %acc, i64 %itag)
  %inext = add i64 %i, 1
  br label %loop
exit:
  ret i64 %acc
too_large:
  call void @scute_raise(ptr @@RANGE@@)
  ret i64 3
}

define internal i64 @scute_math_comb(i64 %nval, i64 %kval) {
entry:
  %n = call i64 @scute_math_int_raw_nonneg(i64 %nval, ptr @@COMBN@@)
  %k = call i64 @scute_math_int_raw_nonneg(i64 %kval, ptr @@COMBK@@)
  %kgt = icmp sgt i64 %k, %n
  br i1 %kgt, label %zero_case, label %setup
zero_case:
  ret i64 1
setup:
  %nk = sub i64 %n, %k
  %sym = icmp slt i64 %nk, %k
  %k2 = select i1 %sym, i64 %nk, i64 %k
  %huge = icmp sgt i64 %k2, 1000000
  br i1 %huge, label %too_large, label %loop_setup
loop_setup:
  br label %loop
loop:
  %i = phi i64 [ 1, %loop_setup ], [ %inext, %body ]
  %acc = phi i64 [ 9, %loop_setup ], [ %accnext, %body ]
  %done = icmp sgt i64 %i, %k2
  br i1 %done, label %exit, label %body
body:
  %offset = sub i64 %n, %k2
  %factor = add i64 %offset, %i
  %ftag = call i64 @scute_tag_int(i64 %factor)
  %prod = call i64 @scute_binary_value(i64 2, i64 %acc, i64 %ftag)
  %itag = call i64 @scute_tag_int(i64 %i)
  %accnext = call i64 @scute_binary_value(i64 12, i64 %prod, i64 %itag)
  %inext = add i64 %i, 1
  br label %loop
exit:
  ret i64 %acc
too_large:
  call void @scute_raise(ptr @@RANGE@@)
  ret i64 3
}

define internal i64 @scute_math_perm(i64 %nval, i64 %kval) {
entry:
  %n = call i64 @scute_math_int_raw_nonneg(i64 %nval, ptr @@COMBN@@)
  %isnone = icmp eq i64 %kval, 3
  br i1 %isnone, label %use_n, label %check_k
use_n:
  br label %have_k
check_k:
  %k0 = call i64 @scute_math_int_raw_nonneg(i64 %kval, ptr @@PERMK@@)
  br label %have_k
have_k:
  %k = phi i64 [ %n, %use_n ], [ %k0, %check_k ]
  %kgt = icmp sgt i64 %k, %n
  br i1 %kgt, label %zero_case, label %setup
zero_case:
  ret i64 1
setup:
  %huge = icmp sgt i64 %k, 1000000
  br i1 %huge, label %too_large, label %loop_setup
loop_setup:
  br label %loop
loop:
  %i = phi i64 [ 0, %loop_setup ], [ %inext, %body ]
  %acc = phi i64 [ 9, %loop_setup ], [ %accnext, %body ]
  %done = icmp sge i64 %i, %k
  br i1 %done, label %exit, label %body
body:
  %factor = sub i64 %n, %i
  %ftag = call i64 @scute_tag_int(i64 %factor)
  %accnext = call i64 @scute_binary_value(i64 2, i64 %acc, i64 %ftag)
  %inext = add i64 %i, 1
  br label %loop
exit:
  ret i64 %acc
too_large:
  call void @scute_raise(ptr @@RANGE@@)
  ret i64 3
}

define internal i64 @scute_math_isqrt(i64 %value) {
entry:
  %v = call i64 @scute_math_int_arg(i64 %value)
  %iszero_truth = call i64 @scute_truth_value(i64 %v)
  %iszero = icmp eq i64 %iszero_truth, 0
  br i1 %iszero, label %zero_case, label %check_neg
zero_case:
  ret i64 %v
check_neg:
  %lt = call i64 @scute_compare_value(i64 2, i64 %v, i64 1)
  %isnegraw = call i64 @scute_truth_value(i64 %lt)
  %isneg = icmp ne i64 %isnegraw, 0
  br i1 %isneg, label %neg, label %setup
neg:
  call void @scute_raise(ptr @@ISQRTNEG@@)
  ret i64 3
setup:
  br label %loop
loop:
  %x = phi i64 [ %v, %setup ], [ %y, %iterate ]
  %q = call i64 @scute_binary_value(i64 12, i64 %v, i64 %x)
  %sum = call i64 @scute_binary_value(i64 0, i64 %x, i64 %q)
  %y = call i64 @scute_binary_value(i64 12, i64 %sum, i64 17)
  %cmp = call i64 @scute_compare_value(i64 2, i64 %y, i64 %x)
  %cmptruth = call i64 @scute_truth_value(i64 %cmp)
  %cont = icmp ne i64 %cmptruth, 0
  br i1 %cont, label %iterate, label %done
iterate:
  br label %loop
done:
  ret i64 %x
}
`
	e.rawText(strings.NewReplacer(
		"@@FACTNEG@@", factorialNeg,
		"@@COMBN@@", combN,
		"@@COMBK@@", combK,
		"@@PERMK@@", permK,
		"@@ISQRTNEG@@", isqrtNeg,
		"@@RANGE@@", rangeErr,
	).Replace(text))
	_ = domainErr
	_ = intErr
	_ = bigOverflow
}
