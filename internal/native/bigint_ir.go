package native

import "strings"

// Big-integer runtime support emitted as target-independent LLVM IR.
//
// A big integer is a boxed object (tag 0, kind 20) laid out as
//
//	[kind = 20][sign][len][limb0][limb1]...[limb len-1]
//
// - kind is the container-kind word, 20 for this lane;
// - sign is 0 for a non-negative value and 1 for a negative value;
// - len is the number of magnitude limbs;
// - limbs are little-endian base 2^32 digits, each stored in one i64 word and
//   always in [0, 2^32).
//
// The representation is canonical: no limb above len is meaningful, the top
// limb is non-zero (len is 0 for zero), and zero always has sign 0. Every
// arithmetic helper allocates a fresh object and leaves its operands untouched,
// so aliased big integers behave like immutable Python ints. Results that fit
// the 61-bit tagged payload are demoted back to a tagged int; literal values
// outside that payload are the only values constructed directly in boxed form.
//
// The helpers below are the only place that knows this layout. The equality,
// ordering, binary, truthiness and repr helpers dispatch here by kind. Big
// integers are accepted as dict keys and set elements: this runtime has no hash
// table, so lookup and membership compare with scute_equal_value, which routes
// equal big integers here.
//
// Deliberately unsupported in this package (P7.26/P7.27 own them): bitwise
// operators and shifts, power, floor division and modulo, int(str)/formatting,
// range arguments and lengths, and exact mixed int/float arithmetic. Those paths
// raise an explicit runtime error instead of returning a wrong answer.

func (e *emitter) emitBigIntSupport(m containerMessages) {
	text := `define internal i64 @scute_is_bigint(i64 %value) {
entry:
  %is_null = icmp eq i64 %value, 0
  br i1 %is_null, label %no, label %check_tag
check_tag:
  %tag = and i64 %value, 7
  %is_obj = icmp eq i64 %tag, 0
  br i1 %is_obj, label %check_kind, label %no
check_kind:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %kind = load i64, ptr %ptr
  %big = icmp eq i64 %kind, 20
  %raw = zext i1 %big to i64
  ret i64 %raw
no:
  ret i64 0
}

define internal ptr @scute_bigint_alloc(i64 %sign, i64 %cap) {
entry:
  %too_big = icmp sgt i64 %cap, 144115188075855872
  br i1 %too_big, label %full, label %ok
ok:
  %words = add i64 %cap, 3
  %ptr = call ptr @scute_alloc_words(i64 %words)
  store i64 20, ptr %ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  store i64 %sign, ptr %signp
  %lenp = getelementptr i64, ptr %ptr, i64 2
  store i64 %cap, ptr %lenp
  ret ptr %ptr
full:
  call void @scute_rt_error(ptr @@ARENA@@)
  unreachable
}

; scute_bigint_normalize trims leading zero limbs, canonicalises the sign of
; zero and returns the tagged value. It works in place on a freshly allocated
; object.
define internal i64 @scute_bigint_normalize(ptr %ptr) {
entry:
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %limbs = getelementptr i64, ptr %ptr, i64 3
  br label %scan
scan:
  %l = phi i64 [ %len, %entry ], [ %lnext, %strip ]
  %zero = icmp sle i64 %l, 0
  br i1 %zero, label %empty, label %check
check:
  %idx = sub i64 %l, 1
  %lp = getelementptr i64, ptr %limbs, i64 %idx
  %limb = load i64, ptr %lp
  %is_zero = icmp eq i64 %limb, 0
  br i1 %is_zero, label %strip, label %store
strip:
  %lnext = sub i64 %l, 1
  br label %scan
store:
  store i64 %l, ptr %lenp
  %addr = ptrtoint ptr %ptr to i64
  ret i64 %addr
empty:
  store i64 0, ptr %lenp
  %signp = getelementptr i64, ptr %ptr, i64 1
  store i64 0, ptr %signp
  %emptyaddr = ptrtoint ptr %ptr to i64
  ret i64 %emptyaddr
}

define internal i64 @scute_bigint_from_const(ptr %limbs, i64 %len, i64 %sign) {
entry:
  %ptr = call ptr @scute_bigint_alloc(i64 %sign, i64 %len)
  %base = getelementptr i64, ptr %ptr, i64 3
  call void @scute_copy_words(ptr %base, ptr %limbs, i64 %len)
  %tagged = call i64 @scute_bigint_normalize(ptr %ptr)
  ret i64 %tagged
}

define internal i64 @scute_bigint_from_raw(i64 %raw) {
entry:
  %negative = icmp slt i64 %raw, 0
  %flipped = sub i64 0, %raw
  %magnitude = select i1 %negative, i64 %flipped, i64 %raw
  %sign = zext i1 %negative to i64
  %ptr = call ptr @scute_bigint_alloc(i64 %sign, i64 2)
  %limbs = getelementptr i64, ptr %ptr, i64 3
  %low = and i64 %magnitude, 4294967295
  store i64 %low, ptr %limbs
  %high = lshr i64 %magnitude, 32
  %highmasked = and i64 %high, 4294967295
  %highp = getelementptr i64, ptr %limbs, i64 1
  store i64 %highmasked, ptr %highp
  %tagged = call i64 @scute_bigint_normalize(ptr %ptr)
  ret i64 %tagged
}

; scute_bigint_coerce promotes a tagged int/bool to a big integer. Big
; integers are returned unchanged; any other value is an explicit type error.
define internal i64 @scute_bigint_coerce(i64 %value) {
entry:
  %tag = and i64 %value, 7
  %is_int = icmp eq i64 %tag, 1
  %is_bool = icmp eq i64 %tag, 2
  %small = or i1 %is_int, %is_bool
  br i1 %small, label %promote, label %check_big
check_big:
  %is_obj = icmp eq i64 %tag, 0
  br i1 %is_obj, label %big, label %bad
big:
  ret i64 %value
promote:
  %raw = ashr i64 %value, 3
  %promoted = call i64 @scute_bigint_from_raw(i64 %raw)
  ret i64 %promoted
bad:
  call void @scute_rt_error(ptr @@OPERAND@@)
  unreachable
}

define internal i64 @scute_bigint_cmp_mag(ptr %a, i64 %alen, ptr %b, i64 %blen) {
entry:
  %lt = icmp slt i64 %alen, %blen
  br i1 %lt, label %less, label %check_gt
check_gt:
  %gt = icmp sgt i64 %alen, %blen
  br i1 %gt, label %greater, label %scan_prep
scan_prep:
  %start = sub i64 %alen, 1
  %alimbs = getelementptr i64, ptr %a, i64 3
  %blimbs = getelementptr i64, ptr %b, i64 3
  br label %scan
scan:
  %i = phi i64 [ %start, %scan_prep ], [ %inext, %scan_next ]
  %below = icmp slt i64 %i, 0
  br i1 %below, label %equal, label %scan_body
scan_body:
  %ap = getelementptr i64, ptr %alimbs, i64 %i
  %av = load i64, ptr %ap
  %bp = getelementptr i64, ptr %blimbs, i64 %i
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

define internal i64 @scute_bigint_cmp(i64 %a, i64 %b) {
entry:
  %apaddr = and i64 %a, -8
  %ap = inttoptr i64 %apaddr to ptr
  %bpaddr = and i64 %b, -8
  %bp = inttoptr i64 %bpaddr to ptr
  %asignp = getelementptr i64, ptr %ap, i64 1
  %asign = load i64, ptr %asignp
  %bsignp = getelementptr i64, ptr %bp, i64 1
  %bsign = load i64, ptr %bsignp
  %samesign = icmp eq i64 %asign, %bsign
  br i1 %samesign, label %same_sign, label %diff_sign
diff_sign:
  %aneg = icmp eq i64 %asign, 1
  br i1 %aneg, label %less, label %greater
same_sign:
  %alenp = getelementptr i64, ptr %ap, i64 2
  %alen = load i64, ptr %alenp
  %blenp = getelementptr i64, ptr %bp, i64 2
  %blen = load i64, ptr %blenp
  %magcmp = call i64 @scute_bigint_cmp_mag(ptr %ap, i64 %alen, ptr %bp, i64 %blen)
  %is_neg = icmp eq i64 %asign, 1
  br i1 %is_neg, label %flip, label %done
flip:
  %flipped = sub i64 0, %magcmp
  ret i64 %flipped
done:
  ret i64 %magcmp
less:
  ret i64 -1
greater:
  ret i64 1
}

; scute_bigint_cmp_value compares a big integer with an int, a bool or another
; big integer. It returns -1/0/1, 2 when either operand is not an exact integer
; type, and 3 when a big integer is compared with a float (mixed int/float
; exactness is P7.27, so it must fail explicitly instead of guessing).
define internal i64 @scute_bigint_cmp_value(i64 %a, i64 %b) {
entry:
  %a_big_raw = call i64 @scute_is_bigint(i64 %a)
  %b_big_raw = call i64 @scute_is_bigint(i64 %b)
  %a_big = icmp ne i64 %a_big_raw, 0
  %b_big = icmp ne i64 %b_big_raw, 0
  %has_big = or i1 %a_big, %b_big
  %at = and i64 %a, 7
  %bt = and i64 %b, 7
  %a_float = icmp eq i64 %at, 5
  %b_float = icmp eq i64 %bt, 5
  %either_float = or i1 %a_float, %b_float
  %float_mix = and i1 %has_big, %either_float
  br i1 %float_mix, label %mixed_float, label %check_numeric
mixed_float:
  ret i64 3
check_numeric:
  %a_int = icmp eq i64 %at, 1
  %a_bool = icmp eq i64 %at, 2
  %a_small = or i1 %a_int, %a_bool
  %a_num = or i1 %a_big, %a_small
  %b_int = icmp eq i64 %bt, 1
  %b_bool = icmp eq i64 %bt, 2
  %b_small = or i1 %b_int, %b_bool
  %b_num = or i1 %b_big, %b_small
  %both = and i1 %a_num, %b_num
  br i1 %both, label %convert, label %incomparable
convert:
  %ac = call i64 @scute_bigint_coerce(i64 %a)
  %bc = call i64 @scute_bigint_coerce(i64 %b)
  %cmp = call i64 @scute_bigint_cmp(i64 %ac, i64 %bc)
  ret i64 %cmp
incomparable:
  ret i64 2
}

define internal i64 @scute_bigint_mag_add(ptr %a, i64 %alen, ptr %b, i64 %blen, i64 %sign) {
entry:
  %altb = icmp slt i64 %alen, %blen
  %maxlen = select i1 %altb, i64 %blen, i64 %alen
  %cap = add i64 %maxlen, 1
  %res = call ptr @scute_bigint_alloc(i64 %sign, i64 %cap)
  %rlimbs = getelementptr i64, ptr %res, i64 3
  %alimbs = getelementptr i64, ptr %a, i64 3
  %blimbs = getelementptr i64, ptr %b, i64 3
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %body_next ]
  %carry = phi i64 [ 0, %entry ], [ %carrynext, %body_next ]
  %done = icmp sge i64 %i, %maxlen
  br i1 %done, label %tail, label %body
body:
  %a_has = icmp slt i64 %i, %alen
  br i1 %a_has, label %load_a, label %no_a
load_a:
  %ap = getelementptr i64, ptr %alimbs, i64 %i
  %av = load i64, ptr %ap
  br label %load_b
no_a:
  br label %load_b
load_b:
  %a_val = phi i64 [ %av, %load_a ], [ 0, %no_a ]
  %b_has = icmp slt i64 %i, %blen
  br i1 %b_has, label %load_b2, label %no_b
load_b2:
  %bp = getelementptr i64, ptr %blimbs, i64 %i
  %bv = load i64, ptr %bp
  br label %sum
no_b:
  br label %sum
sum:
  %b_val = phi i64 [ %bv, %load_b2 ], [ 0, %no_b ]
  %s0 = add i64 %a_val, %b_val
  %s1 = add i64 %s0, %carry
  %limb = and i64 %s1, 4294967295
  %rp = getelementptr i64, ptr %rlimbs, i64 %i
  store i64 %limb, ptr %rp
  %carrynext = lshr i64 %s1, 32
  %inext = add i64 %i, 1
  br label %body_next
body_next:
  br label %loop
tail:
  %carryp = getelementptr i64, ptr %rlimbs, i64 %maxlen
  store i64 %carry, ptr %carryp
  %totallen = add i64 %maxlen, %carry
  %lenp = getelementptr i64, ptr %res, i64 2
  store i64 %totallen, ptr %lenp
  %tagged = call i64 @scute_bigint_normalize(ptr %res)
  ret i64 %tagged
}

define internal i64 @scute_bigint_mag_sub(ptr %a, i64 %alen, ptr %b, i64 %blen, i64 %sign) {
entry:
  %res = call ptr @scute_bigint_alloc(i64 %sign, i64 %alen)
  %rlimbs = getelementptr i64, ptr %res, i64 3
  %alimbs = getelementptr i64, ptr %a, i64 3
  %blimbs = getelementptr i64, ptr %b, i64 3
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %body_next ]
  %borrow = phi i64 [ 0, %entry ], [ %borrownext, %body_next ]
  %done = icmp sge i64 %i, %alen
  br i1 %done, label %tail, label %body
body:
  %ap = getelementptr i64, ptr %alimbs, i64 %i
  %av = load i64, ptr %ap
  %b_has = icmp slt i64 %i, %blen
  br i1 %b_has, label %load_b, label %no_b
load_b:
  %bp = getelementptr i64, ptr %blimbs, i64 %i
  %bv = load i64, ptr %bp
  br label %diff
no_b:
  br label %diff
diff:
  %b_val = phi i64 [ %bv, %load_b ], [ 0, %no_b ]
  %d0 = sub i64 %av, %b_val
  %d1 = sub i64 %d0, %borrow
  %negative = icmp slt i64 %d1, 0
  %adjusted = add i64 %d1, 4294967296
  %d = select i1 %negative, i64 %adjusted, i64 %d1
  %rp = getelementptr i64, ptr %rlimbs, i64 %i
  store i64 %d, ptr %rp
  %borrownext = zext i1 %negative to i64
  %inext = add i64 %i, 1
  br label %body_next
body_next:
  br label %loop
tail:
  %lenp = getelementptr i64, ptr %res, i64 2
  store i64 %alen, ptr %lenp
  %tagged = call i64 @scute_bigint_normalize(ptr %res)
  ret i64 %tagged
}

define internal i64 @scute_bigint_add(i64 %a, i64 %b) {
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
  %samesign = icmp eq i64 %asign, %bsign
  br i1 %samesign, label %same_sign, label %diff_sign
same_sign:
  %added = call i64 @scute_bigint_mag_add(ptr %ap, i64 %alen, ptr %bp, i64 %blen, i64 %asign)
  ret i64 %added
diff_sign:
  %cmp = call i64 @scute_bigint_cmp_mag(ptr %ap, i64 %alen, ptr %bp, i64 %blen)
  %ge = icmp sge i64 %cmp, 0
  br i1 %ge, label %a_larger, label %b_larger
a_larger:
  %first = call i64 @scute_bigint_mag_sub(ptr %ap, i64 %alen, ptr %bp, i64 %blen, i64 %asign)
  ret i64 %first
b_larger:
  %second = call i64 @scute_bigint_mag_sub(ptr %bp, i64 %blen, ptr %ap, i64 %alen, i64 %bsign)
  ret i64 %second
}

define internal i64 @scute_bigint_sub(i64 %a, i64 %b) {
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
  %samesign = icmp eq i64 %asign, %bsign
  br i1 %samesign, label %same_sign, label %diff_sign
diff_sign:
  %added = call i64 @scute_bigint_mag_add(ptr %ap, i64 %alen, ptr %bp, i64 %blen, i64 %asign)
  ret i64 %added
same_sign:
  %cmp = call i64 @scute_bigint_cmp_mag(ptr %ap, i64 %alen, ptr %bp, i64 %blen)
  %ge = icmp sge i64 %cmp, 0
  br i1 %ge, label %a_larger, label %b_larger
a_larger:
  %first = call i64 @scute_bigint_mag_sub(ptr %ap, i64 %alen, ptr %bp, i64 %blen, i64 %asign)
  ret i64 %first
b_larger:
  %flipped = sub i64 1, %asign
  %second = call i64 @scute_bigint_mag_sub(ptr %bp, i64 %blen, ptr %ap, i64 %alen, i64 %flipped)
  ret i64 %second
}

define internal i64 @scute_bigint_mul(i64 %a, i64 %b) {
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
  %sign = xor i64 %asign, %bsign
  %cap = add i64 %alen, %blen
  %res = call ptr @scute_bigint_alloc(i64 %sign, i64 %cap)
  %rlimbs = getelementptr i64, ptr %res, i64 3
  %alimbs = getelementptr i64, ptr %ap, i64 3
  %blimbs = getelementptr i64, ptr %bp, i64 3
  br label %init
init:
  %z = phi i64 [ 0, %entry ], [ %znext, %init_body ]
  %zdone = icmp sge i64 %z, %cap
  br i1 %zdone, label %zero_check, label %init_body
init_body:
  %zp = getelementptr i64, ptr %rlimbs, i64 %z
  store i64 0, ptr %zp
  %znext = add i64 %z, 1
  br label %init
zero_check:
  %a_zero = icmp eq i64 %alen, 0
  %b_zero = icmp eq i64 %blen, 0
  %empty = or i1 %a_zero, %b_zero
  br i1 %empty, label %done, label %outer
outer:
  %i = phi i64 [ 0, %zero_check ], [ %inext, %outer_next ]
  %odone = icmp sge i64 %i, %alen
  br i1 %odone, label %done, label %outer_body
outer_body:
  %aip = getelementptr i64, ptr %alimbs, i64 %i
  %ai = load i64, ptr %aip
  %ai_zero = icmp eq i64 %ai, 0
  br i1 %ai_zero, label %outer_next, label %inner_prep
inner_prep:
  br label %inner
inner:
  %j = phi i64 [ 0, %inner_prep ], [ %jnext, %inner_body ]
  %carry = phi i64 [ 0, %inner_prep ], [ %carrynext, %inner_body ]
  %jdone = icmp sge i64 %j, %blen
  br i1 %jdone, label %inner_tail, label %inner_body
inner_body:
  %bjp = getelementptr i64, ptr %blimbs, i64 %j
  %bj = load i64, ptr %bjp
  %prod = mul i64 %ai, %bj
  %idx = add i64 %i, %j
  %rp = getelementptr i64, ptr %rlimbs, i64 %idx
  %cur = load i64, ptr %rp
  %s0 = add i64 %prod, %cur
  %s1 = add i64 %s0, %carry
  %limb = and i64 %s1, 4294967295
  store i64 %limb, ptr %rp
  %carrynext = lshr i64 %s1, 32
  %jnext = add i64 %j, 1
  br label %inner
inner_tail:
  %tailidx = add i64 %i, %blen
  %tailp = getelementptr i64, ptr %rlimbs, i64 %tailidx
  store i64 %carry, ptr %tailp
  br label %outer_next
outer_next:
  %inext = add i64 %i, 1
  br label %outer
done:
  %tagged = call i64 @scute_bigint_normalize(ptr %res)
  ret i64 %tagged
}

; scute_bigint_demote returns a tagged int when the value fits the 61-bit
; payload and the tagged big integer otherwise.
define internal i64 @scute_bigint_demote(i64 %big) {
entry:
  %addr = and i64 %big, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %too_many = icmp sgt i64 %len, 2
  br i1 %too_many, label %keep, label %check_zero
check_zero:
  %is_zero = icmp eq i64 %len, 0
  br i1 %is_zero, label %zero, label %load_low
zero:
  ret i64 1
load_low:
  %limbs = getelementptr i64, ptr %ptr, i64 3
  %low = load i64, ptr %limbs
  %two = icmp eq i64 %len, 2
  br i1 %two, label %load_high, label %magnitude
load_high:
  %highp = getelementptr i64, ptr %limbs, i64 1
  %high = load i64, ptr %highp
  br label %magnitude
magnitude:
  %highval = phi i64 [ 0, %load_low ], [ %high, %load_high ]
  %shifted_high = shl i64 %highval, 32
  %mag = add i64 %low, %shifted_high
  %is_neg = icmp eq i64 %sign, 1
  %maxneg = select i1 %is_neg, i64 1152921504606846976, i64 1152921504606846975
  %fit = icmp ule i64 %mag, %maxneg
  br i1 %fit, label %to_int, label %keep
to_int:
  %negmag = sub i64 0, %mag
  %raw = select i1 %is_neg, i64 %negmag, i64 %mag
  %shifted = shl i64 %raw, 3
  %tagged = or i64 %shifted, 1
  ret i64 %tagged
keep:
  ret i64 %big
}

define internal i64 @scute_bigint_negate(i64 %value) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %is_zero = icmp eq i64 %len, 0
  br i1 %is_zero, label %return_zero, label %copy
return_zero:
  ret i64 %value
copy:
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %flipped = xor i64 %sign, 1
  %res = call ptr @scute_bigint_alloc(i64 %flipped, i64 %len)
  %rlimbs = getelementptr i64, ptr %res, i64 3
  %limbs = getelementptr i64, ptr %ptr, i64 3
  call void @scute_copy_words(ptr %rlimbs, ptr %limbs, i64 %len)
  %tagged = ptrtoint ptr %res to i64
  ret i64 %tagged
}

define internal i64 @scute_unary_value(i64 %op, i64 %value) {
entry:
  %is_big_raw = call i64 @scute_is_bigint(i64 %value)
  %is_big = icmp ne i64 %is_big_raw, 0
  br i1 %is_big, label %big_path, label %delegate
big_path:
  %is_neg = icmp eq i64 %op, 3
  br i1 %is_neg, label %negate, label %check_positive
check_positive:
  %is_pos = icmp eq i64 %op, 2
  br i1 %is_pos, label %same, label %unsupported
same:
  ret i64 %value
negate:
  %negated = call i64 @scute_bigint_negate(i64 %value)
  %demoted = call i64 @scute_bigint_demote(i64 %negated)
  ret i64 %demoted
unsupported:
  call void @scute_rt_error(ptr @@BITWISE@@)
  unreachable
delegate:
  %is_usub = icmp eq i64 %op, 3
  br i1 %is_usub, label %check_usub, label %runtime
check_usub:
  %tag = and i64 %value, 7
  %is_int = icmp eq i64 %tag, 1
  %is_bool = icmp eq i64 %tag, 2
  %is_small = or i1 %is_int, %is_bool
  br i1 %is_small, label %negate_small, label %runtime
negate_small:
  %smallneg = call i64 @scute_numeric_binary(i64 1, i64 1, i64 %value)
  ret i64 %smallneg
runtime:
  %result = call i64 @scute_rt_unary(i64 %op, i64 %value)
  ret i64 %result
}

; scute_numeric_binary implements +, - and * for int/bool/big-integer pairs.
; Small operands are evaluated in i128 so the result is exact before it is
; range-checked; a result outside the tagged payload is promoted to a big
; integer. Big-integer operands use the limb arithmetic above, and every result
; is demoted when it fits again.
define internal i64 @scute_numeric_binary(i64 %op, i64 %a, i64 %b) {
entry:
  %a_big_raw = call i64 @scute_is_bigint(i64 %a)
  %b_big_raw = call i64 @scute_is_bigint(i64 %b)
  %a_big = icmp ne i64 %a_big_raw, 0
  %b_big = icmp ne i64 %b_big_raw, 0
  %any_big = or i1 %a_big, %b_big
  br i1 %any_big, label %big, label %small
small:
  %ar = ashr i64 %a, 3
  %br = ashr i64 %b, 3
  %aw = sext i64 %ar to i128
  %bw = sext i64 %br to i128
  %is_add = icmp eq i64 %op, 0
  br i1 %is_add, label %s_add, label %s_check_sub
s_add:
  %vadd = add i128 %aw, %bw
  br label %range
s_check_sub:
  %is_sub = icmp eq i64 %op, 1
  br i1 %is_sub, label %s_sub, label %s_mul
s_sub:
  %vsub = sub i128 %aw, %bw
  br label %range
s_mul:
  %vmul = mul i128 %aw, %bw
  br label %range
range:
  %val = phi i128 [ %vadd, %s_add ], [ %vsub, %s_sub ], [ %vmul, %s_mul ]
  %hi = icmp sgt i128 %val, 1152921504606846975
  %lo = icmp slt i128 %val, -1152921504606846976
  %bad = or i1 %hi, %lo
  br i1 %bad, label %big, label %fits
fits:
  %raw = trunc i128 %val to i64
  %shifted = shl i64 %raw, 3
  %tagged = or i64 %shifted, 1
  ret i64 %tagged
big:
  %ac = call i64 @scute_bigint_coerce(i64 %a)
  %bc = call i64 @scute_bigint_coerce(i64 %b)
  %is_add2 = icmp eq i64 %op, 0
  br i1 %is_add2, label %b_add, label %b_check_sub
b_add:
  %bres_add = call i64 @scute_bigint_add(i64 %ac, i64 %bc)
  br label %demote
b_check_sub:
  %is_sub2 = icmp eq i64 %op, 1
  br i1 %is_sub2, label %b_sub, label %b_mul
b_sub:
  %bres_sub = call i64 @scute_bigint_sub(i64 %ac, i64 %bc)
  br label %demote
b_mul:
  %bres_mul = call i64 @scute_bigint_mul(i64 %ac, i64 %bc)
  br label %demote
demote:
  %bres = phi i64 [ %bres_add, %b_add ], [ %bres_sub, %b_sub ], [ %bres_mul, %b_mul ]
  %result = call i64 @scute_bigint_demote(i64 %bres)
  ret i64 %result
}

`
	text = strings.ReplaceAll(text, "@@ARENA@@", m.arena)
	text = strings.ReplaceAll(text, "@@OPERAND@@", m.bigOperand)
	text = strings.ReplaceAll(text, "@@BITWISE@@", m.bigBitwise)
	e.out.WriteString(text)
}
