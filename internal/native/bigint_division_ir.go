package native

// Big-integer division helpers: unsigned binary long division and Python's
// floor-division/modulo sign rules.

const bigIntDivisionIR = `define internal i64 @scute_bigint_trim_words(ptr %words, i64 %n) {
entry:
  br label %loop
loop:
  %l = phi i64 [ %n, %entry ], [ %lnext, %strip ]
  %zero = icmp sle i64 %l, 0
  br i1 %zero, label %done, label %check
check:
  %idx = sub i64 %l, 1
  %p = getelementptr i64, ptr %words, i64 %idx
  %v = load i64, ptr %p
  %is_zero = icmp eq i64 %v, 0
  br i1 %is_zero, label %strip, label %done
strip:
  %lnext = sub i64 %l, 1
  br label %loop
done:
  ret i64 %l
}

; scute_bigint_cmp_words compares two little-endian word arrays without a
; header. Words above the reported lengths must already be trimmed.
define internal i64 @scute_bigint_cmp_words(ptr %a, i64 %alen, ptr %b, i64 %blen) {
entry:
  %lt = icmp slt i64 %alen, %blen
  br i1 %lt, label %less, label %check_gt
check_gt:
  %gt = icmp sgt i64 %alen, %blen
  br i1 %gt, label %greater, label %scan_prep
scan_prep:
  %start = sub i64 %alen, 1
  br label %scan
scan:
  %i = phi i64 [ %start, %scan_prep ], [ %inext, %scan_next ]
  %below = icmp slt i64 %i, 0
  br i1 %below, label %equal, label %scan_body
scan_body:
  %ap = getelementptr i64, ptr %a, i64 %i
  %av = load i64, ptr %ap
  %bp = getelementptr i64, ptr %b, i64 %i
  %bv = load i64, ptr %bp
  %av_lt = icmp ult i64 %av, %bv
  br i1 %av_lt, label %less, label %check_big
check_big:
  %av_gt = icmp ugt i64 %av, %bv
  br i1 %av_gt, label %greater, label %scan_next
scan_next:
  %inext = sub i64 %i, 1
  br label %scan
less:
  ret i64 -1
greater:
  ret i64 1
equal:
  ret i64 0
}

; scute_bigint_sub_words subtracts the %blen-word value b from the wider
; %awidth-word value a in place, propagating the borrow through the higher
; words. The caller guarantees a >= b.
define internal void @scute_bigint_sub_words(ptr %a, ptr %b, i64 %blen, i64 %awidth) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %next ]
  %borrow = phi i64 [ 0, %entry ], [ %bnext2, %next ]
  %done = icmp sge i64 %i, %awidth
  br i1 %done, label %exit, label %body
body:
  %ap = getelementptr i64, ptr %a, i64 %i
  %av = load i64, ptr %ap
  %has = icmp slt i64 %i, %blen
  br i1 %has, label %load_b, label %no_b
load_b:
  %bp = getelementptr i64, ptr %b, i64 %i
  %bv0 = load i64, ptr %bp
  br label %subtract
no_b:
  br label %subtract
subtract:
  %bv = phi i64 [ %bv0, %load_b ], [ 0, %no_b ]
  %d0 = sub i64 %av, %bv
  %d1 = sub i64 %d0, %borrow
  %negative = icmp slt i64 %d1, 0
  %adjusted = add i64 %d1, 4294967296
  %d = select i1 %negative, i64 %adjusted, i64 %d1
  store i64 %d, ptr %ap
  %bnext2 = zext i1 %negative to i64
  %inext = add i64 %i, 1
  br label %next
next:
  br label %loop
exit:
  ret void
}

; scute_bigint_divmod_mag performs unsigned binary long division. It returns
; the non-negative quotient and remainder as canonical boxed big integers.
define internal { i64, i64 } @scute_bigint_divmod_mag(ptr %ap, i64 %alen, ptr %bp, i64 %blen) {
entry:
  %q = call ptr @scute_bigint_alloc(i64 0, i64 %alen)
  %ql = getelementptr i64, ptr %q, i64 3
  %rwidth = add i64 %blen, 1
  %r = call ptr @scute_bigint_alloc(i64 0, i64 %rwidth)
  %rl = getelementptr i64, ptr %r, i64 3
  %alimbs = getelementptr i64, ptr %ap, i64 3
  %blimbs = getelementptr i64, ptr %bp, i64 3
  br label %qzero
qzero:
  %qi = phi i64 [ 0, %entry ], [ %qinext, %qbody ]
  %qdone = icmp sge i64 %qi, %alen
  br i1 %qdone, label %rzero, label %qbody
qbody:
  %qp = getelementptr i64, ptr %ql, i64 %qi
  store i64 0, ptr %qp
  %qinext = add i64 %qi, 1
  br label %qzero
rzero:
  %ri = phi i64 [ 0, %qzero ], [ %rinext, %rbody ]
  %rdone = icmp sge i64 %ri, %rwidth
  br i1 %rdone, label %init, label %rbody
rbody:
  %rp = getelementptr i64, ptr %rl, i64 %ri
  store i64 0, ptr %rp
  %rinext = add i64 %ri, 1
  br label %rzero
init:
  %topbit = mul i64 %alen, 32
  %startbit = sub i64 %topbit, 1
  br label %bit_loop
bit_loop:
  %bit = phi i64 [ %startbit, %init ], [ %bitnext, %bit_next ]
  %out = icmp slt i64 %bit, 0
  br i1 %out, label %finish, label %shift
shift:
  br label %sh_loop
sh_loop:
  %si = phi i64 [ 0, %shift ], [ %sinext, %sh_next ]
  %scarry = phi i64 [ 0, %shift ], [ %scnext, %sh_next ]
  %sdone = icmp sge i64 %si, %rwidth
  br i1 %sdone, label %insert_bit, label %sh_body
sh_body:
  %sp = getelementptr i64, ptr %rl, i64 %si
  %sv = load i64, ptr %sp
  %sv2 = shl i64 %sv, 1
  %sv3 = or i64 %sv2, %scarry
  %svw = and i64 %sv3, 4294967295
  store i64 %svw, ptr %sp
  %scnext = lshr i64 %sv3, 32
  %sinext = add i64 %si, 1
  br label %sh_next
sh_next:
  br label %sh_loop
insert_bit:
  %wordidx = udiv i64 %bit, 32
  %bitoff = urem i64 %bit, 32
  %awp = getelementptr i64, ptr %alimbs, i64 %wordidx
  %aw = load i64, ptr %awp
  %abit0 = lshr i64 %aw, %bitoff
  %abit = and i64 %abit0, 1
  %r0 = load i64, ptr %rl
  %r0new = or i64 %r0, %abit
  store i64 %r0new, ptr %rl
  %rlen = call i64 @scute_bigint_trim_words(ptr %rl, i64 %rwidth)
  %rlt = icmp slt i64 %rlen, %blen
  br i1 %rlt, label %bit_next, label %check_gt
check_gt:
  %rgt = icmp sgt i64 %rlen, %blen
  br i1 %rgt, label %subtract, label %compare
compare:
  %cmprem = call i64 @scute_bigint_cmp_words(ptr %rl, i64 %rlen, ptr %blimbs, i64 %blen)
  %below = icmp slt i64 %cmprem, 0
  br i1 %below, label %bit_next, label %subtract
subtract:
  call void @scute_bigint_sub_words(ptr %rl, ptr %blimbs, i64 %blen, i64 %rwidth)
  %qwp = getelementptr i64, ptr %ql, i64 %wordidx
  %qw = load i64, ptr %qwp
  %qmask0 = shl i64 1, %bitoff
  %qnew = or i64 %qw, %qmask0
  store i64 %qnew, ptr %qwp
  br label %bit_next
bit_next:
  %bitnext = sub i64 %bit, 1
  br label %bit_loop
finish:
  %qlenp = getelementptr i64, ptr %q, i64 2
  store i64 %alen, ptr %qlenp
  %rlenp = getelementptr i64, ptr %r, i64 2
  %rfinallen = call i64 @scute_bigint_trim_words(ptr %rl, i64 %rwidth)
  store i64 %rfinallen, ptr %rlenp
  %qt = call i64 @scute_bigint_normalize(ptr %q)
  %rt = call i64 @scute_bigint_normalize(ptr %r)
  %p0 = insertvalue { i64, i64 } undef, i64 %qt, 0
  %p1 = insertvalue { i64, i64 } %p0, i64 %rt, 1
  ret { i64, i64 } %p1
}

; scute_bigint_floor_mod returns Python's floor quotient and modulo. The
; remainder always carries the divisor's sign and satisfies a == q*b + r.
define internal { i64, i64 } @scute_bigint_floor_mod(i64 %a, i64 %b) {
entry:
  %apaddr = and i64 %a, -8
  %ap = inttoptr i64 %apaddr to ptr
  %bpaddr = and i64 %b, -8
  %bp = inttoptr i64 %bpaddr to ptr
  %asignp = getelementptr i64, ptr %ap, i64 1
  %asign = load i64, ptr %asignp
  %bsignp = getelementptr i64, ptr %bp, i64 1
  %bsign = load i64, ptr %bsignp
  %alenp = getelementptr i64, ptr %ap, i64 2
  %alen = load i64, ptr %alenp
  %blenp = getelementptr i64, ptr %bp, i64 2
  %blen = load i64, ptr %blenp
  %zero = icmp eq i64 %blen, 0
  br i1 %zero, label %div_zero, label %divide
divide:
  %pair = call { i64, i64 } @scute_bigint_divmod_mag(ptr %ap, i64 %alen, ptr %bp, i64 %blen)
  %q = extractvalue { i64, i64 } %pair, 0
  %r = extractvalue { i64, i64 } %pair, 1
  %raddr = and i64 %r, -8
  %rptr = inttoptr i64 %raddr to ptr
  %rlenp = getelementptr i64, ptr %rptr, i64 2
  %rlen = load i64, ptr %rlenp
  %exact = icmp eq i64 %rlen, 0
  %samesign = icmp eq i64 %asign, %bsign
  br i1 %exact, label %exact_case, label %inexact_case
exact_case:
  br i1 %samesign, label %exact_same, label %exact_diff
exact_same:
  br label %result
exact_diff:
  %negq = call i64 @scute_bigint_negate(i64 %q)
  br label %result
inexact_case:
  br i1 %samesign, label %inexact_same, label %inexact_diff
inexact_same:
  %bneg = icmp eq i64 %bsign, 1
  br i1 %bneg, label %neg_remainder, label %result
neg_remainder:
  %negr = call i64 @scute_bigint_negate(i64 %r)
  br label %result
inexact_diff:
  %one = call i64 @scute_bigint_from_raw(i64 1)
  %qplus = call i64 @scute_bigint_add(i64 %q, i64 %one)
  %negqplus = call i64 @scute_bigint_negate(i64 %qplus)
  %bmag = call i64 @scute_bigint_abs(i64 %b)
  %diff = call i64 @scute_bigint_sub(i64 %bmag, i64 %r)
  %bnegsign = icmp eq i64 %bsign, 1
  br i1 %bnegsign, label %diff_neg, label %result
diff_neg:
  %negdiff = call i64 @scute_bigint_negate(i64 %diff)
  br label %result
result:
  %qres = phi i64 [ %q, %exact_same ], [ %negq, %exact_diff ], [ %q, %inexact_same ], [ %q, %neg_remainder ], [ %negqplus, %inexact_diff ], [ %negqplus, %diff_neg ]
  %rres = phi i64 [ %r, %exact_same ], [ %r, %exact_diff ], [ %r, %inexact_same ], [ %negr, %neg_remainder ], [ %diff, %inexact_diff ], [ %negdiff, %diff_neg ]
  %p0 = insertvalue { i64, i64 } undef, i64 %qres, 0
  %p1 = insertvalue { i64, i64 } %p0, i64 %rres, 1
  ret { i64, i64 } %p1
div_zero:
  call void @scute_raise(ptr @@DIVZERO@@)
  ret { i64, i64 } { i64 3, i64 3 }
}

; scute_bigint_abs returns |value| as a boxed big integer.
define internal i64 @scute_bigint_abs(i64 %value) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %neg = icmp eq i64 %sign, 1
  br i1 %neg, label %negate, label %same
negate:
  %flipped = call i64 @scute_bigint_negate(i64 %value)
  ret i64 %flipped
same:
  ret i64 %value
}
`
