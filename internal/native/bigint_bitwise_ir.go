package native

// Big-integer bitwise helpers: two's-complement conversion, pack/unpack and
// operators for Python's infinite-sign-extension semantics.

const bigIntBitwiseIR = `; scute_bigint_to_twos writes the n-word two's-complement form of a
; sign/magnitude object into %dst. Words above the magnitude are the sign
; extension (all ones for negative values), and negative values get the +1
; that two's complement requires.
define internal void @scute_bigint_to_twos(ptr %dst, ptr %src, i64 %len, i64 %sign, i64 %n) {
entry:
  %limbs = getelementptr i64, ptr %src, i64 3
  %neg = icmp eq i64 %sign, 1
  br label %fill
fill:
  %i = phi i64 [ 0, %entry ], [ %inext, %fill_next ]
  %filled = icmp sge i64 %i, %n
  br i1 %filled, label %check_neg, label %fill_body
fill_body:
  %in = icmp slt i64 %i, %len
  br i1 %in, label %load, label %extend
load:
  %lp = getelementptr i64, ptr %limbs, i64 %i
  %limb = load i64, ptr %lp
  br label %store
extend:
  br label %store
store:
  %raw = phi i64 [ %limb, %load ], [ 0, %extend ]
  %flipped = xor i64 %raw, 4294967295
  %word0 = select i1 %neg, i64 %flipped, i64 %raw
  %word = and i64 %word0, 4294967295
  %dp = getelementptr i64, ptr %dst, i64 %i
  store i64 %word, ptr %dp
  %inext = add i64 %i, 1
  br label %fill_next
fill_next:
  br label %fill
check_neg:
  br i1 %neg, label %add_one, label %done
add_one:
  br label %carry_loop
carry_loop:
  %j = phi i64 [ 0, %add_one ], [ %jnext, %carry_next ]
  %carry = phi i64 [ 1, %add_one ], [ %cnext, %carry_next ]
  %jdone = icmp sge i64 %j, %n
  br i1 %jdone, label %done, label %carry_body
carry_body:
  %cp = getelementptr i64, ptr %dst, i64 %j
  %cw = load i64, ptr %cp
  %sum = add i64 %cw, %carry
  %masked = and i64 %sum, 4294967295
  store i64 %masked, ptr %cp
  %cnext = lshr i64 %sum, 32
  %jnext = add i64 %j, 1
  br label %carry_next
carry_next:
  %cmored = icmp ne i64 %cnext, 0
  br i1 %cmored, label %carry_loop, label %done
done:
  ret void
}

; scute_bigint_pack_words interprets an n-word two's-complement array and
; returns the canonical tagged value (boxed; callers demote when needed).
define internal i64 @scute_bigint_pack_words(ptr %words, i64 %n, i64 %negative) {
entry:
  %cap = add i64 %n, 1
  %res = call ptr @scute_bigint_alloc(i64 %negative, i64 %cap)
  %isneg = icmp eq i64 %negative, 1
  %startcarry = zext i1 %isneg to i64
  %rlimbs = getelementptr i64, ptr %res, i64 3
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %body_next ]
  %carry = phi i64 [ %startcarry, %entry ], [ %cnext, %body_next ]
  %done = icmp sge i64 %i, %n
  br i1 %done, label %tail, label %body
body:
  %sp = getelementptr i64, ptr %words, i64 %i
  %word = load i64, ptr %sp
  %inv = xor i64 %word, 4294967295
  %mag0 = select i1 %isneg, i64 %inv, i64 %word
  %sum = add i64 %mag0, %carry
  %limb = and i64 %sum, 4294967295
  %dp = getelementptr i64, ptr %rlimbs, i64 %i
  store i64 %limb, ptr %dp
  %cnext = lshr i64 %sum, 32
  %inext = add i64 %i, 1
  br label %body_next
body_next:
  br label %loop
tail:
  %carryp = getelementptr i64, ptr %rlimbs, i64 %n
  store i64 %carry, ptr %carryp
  %totallen = add i64 %n, %carry
  %lenp = getelementptr i64, ptr %res, i64 2
  store i64 %totallen, ptr %lenp
  %tagged = call i64 @scute_bigint_normalize(ptr %res)
  ret i64 %tagged
}

; scute_bigint_bitop implements &, | and ^ on canonical big integers.
; Operands are widened to a common two's-complement width, the operation is
; applied word-wise, and the sign of the result decides whether the magnitude
; is the words themselves or their two's-complement negation.
define internal i64 @scute_bigint_bitop(i64 %op, i64 %a, i64 %b) {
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
  %alonger = icmp sgt i64 %alen, %blen
  %maxlen = select i1 %alonger, i64 %alen, i64 %blen
  %n = add i64 %maxlen, 1
  %ta = call ptr @scute_alloc_words(i64 %n)
  %tb = call ptr @scute_alloc_words(i64 %n)
  call void @scute_bigint_to_twos(ptr %ta, ptr %ap, i64 %alen, i64 %asign, i64 %n)
  call void @scute_bigint_to_twos(ptr %tb, ptr %bp, i64 %blen, i64 %bsign, i64 %n)
  %tr = call ptr @scute_alloc_words(i64 %n)
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %word_next ]
  %done = icmp sge i64 %i, %n
  br i1 %done, label %sign, label %body
body:
  %ap2 = getelementptr i64, ptr %ta, i64 %i
  %va = load i64, ptr %ap2
  %bp2 = getelementptr i64, ptr %tb, i64 %i
  %vb = load i64, ptr %bp2
  switch i64 %op, label %bad_op [
    i64 9, label %do_or
    i64 10, label %do_xor
    i64 11, label %do_and
  ]
do_or:
  %vor = or i64 %va, %vb
  br label %store_word
do_xor:
  %vxor = xor i64 %va, %vb
  br label %store_word
do_and:
  %vand = and i64 %va, %vb
  br label %store_word
store_word:
  %word = phi i64 [ %vor, %do_or ], [ %vxor, %do_xor ], [ %vand, %do_and ]
  %tp = getelementptr i64, ptr %tr, i64 %i
  store i64 %word, ptr %tp
  %inext = add i64 %i, 1
  br label %word_next
word_next:
  br label %loop
sign:
  %topidx = sub i64 %n, 1
  %topp = getelementptr i64, ptr %tr, i64 %topidx
  %top = load i64, ptr %topp
  %signbit = and i64 %top, 2147483648
  %negative = icmp ne i64 %signbit, 0
  %negraw = zext i1 %negative to i64
  %packed = call i64 @scute_bigint_pack_words(ptr %tr, i64 %n, i64 %negraw)
  ret i64 %packed
bad_op:
  call void @scute_rt_error(ptr @@OPERAND@@)
  unreachable
}

; scute_bigint_invert computes ~x, which is exactly -x-1 for Python integers.
define internal i64 @scute_bigint_invert(i64 %value) {
entry:
  %one = call i64 @scute_bigint_from_raw(i64 1)
  %sum = call i64 @scute_bigint_add(i64 %value, i64 %one)
  %negated = call i64 @scute_bigint_negate(i64 %sum)
  ret i64 %negated
}
`
