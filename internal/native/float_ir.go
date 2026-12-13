package native

import (
	"fmt"
	"strings"
)

// floatHelpers emits the target-independent part of the float runtime.
//
// The assembly runtimes own tag dispatch and allocation; everything that is
// identical across targets (arithmetic, promotion, comparison and shortest
// decimal formatting) lives here as LLVM IR so the six runtimes cannot drift
// apart. The helpers use only integer and double operations; floor, trunc and
// fmod are implemented by hand so no libm call is ever emitted.
func (e *emitter) floatHelpers() {
	typeError := e.str("TypeError: unsupported operand type(s) for arithmetic")
	unorderable := e.str("TypeError: unorderable types")
	zeroError := e.str("ZeroDivisionError: division by zero")
	powError := e.str("TypeError: float power with a non-integral exponent is not supported")
	nonFinite := e.str("TypeError: floor division and modulo with non-finite floats are not supported")
	subnormalDivisor := e.str("ValueError: floor division and modulo with a subnormal divisor are not supported")

	e.emitFloatData()
	e.emitFloatSupport()
	e.emitFloatBinary(typeError, zeroError, powError, nonFinite, subnormalDivisor)
	e.emitFloatCompare(unorderable)
	e.emitFloatRepr()
}

// emitFloatData emits the shared constants and scratch buffers used by the
// float helpers.
func (e *emitter) emitFloatData() {
	e.line(`@.float_zero_double = internal global double 0.0`)
	e.line(`@.float_digits = internal global [24 x i8] zeroinitializer, align 8`)
	e.line(`@.float_out = internal global [64 x i8] zeroinitializer, align 8`)
	e.line(`@.float_big_l = internal global [24 x i64] zeroinitializer, align 8`)
	e.line(`@.float_big_r = internal global [24 x i64] zeroinitializer, align 8`)
	e.line(`@.float_dec_limbs = internal global [96 x i64] zeroinitializer, align 8`)
	e.line(`@.float_dec_digits = internal global [800 x i8] zeroinitializer, align 8`)
	e.line(`@.float_pos_zero = private unnamed_addr constant [4 x i8] c"0.0\00", align 1`)
	e.line(`@.float_neg_zero = private unnamed_addr constant [5 x i8] c"-0.0\00", align 1`)
	e.line(`@.float_inf = private unnamed_addr constant [4 x i8] c"inf\00", align 1`)
	e.line(`@.float_neg_inf = private unnamed_addr constant [5 x i8] c"-inf\00", align 1`)
	e.line(`@.float_nan = private unnamed_addr constant [4 x i8] c"nan\00", align 1`)

	var powers strings.Builder
	powers.WriteString("@.float_pow10_int = internal constant [18 x i64] [i64 1")
	value := int64(1)
	for exponent := 1; exponent <= 17; exponent++ {
		value *= 10
		powers.WriteString(fmt.Sprintf(", i64 %d", value))
	}
	powers.WriteString("]\n")
	e.out.WriteString(powers.String())
	e.line("")
}

func (e *emitter) emitFloatSupport() {
	e.out.WriteString(`declare i64 @scute_rt_float_from_bits(i64)

define internal i64 @scute_float_make(double %value) {
entry:
  %bits = bitcast double %value to i64
  %tagged = call i64 @scute_rt_float_from_bits(i64 %bits)
  ret i64 %tagged
}

define internal i64 @scute_float_putc(ptr %base, i64 %pos, i8 %ch) {
entry:
  %slot = getelementptr i8, ptr %base, i64 %pos
  store i8 %ch, ptr %slot
  %next = add i64 %pos, 1
  ret i64 %next
}

define internal i64 @scute_float_copy_digits(ptr %base, i64 %pos, i64 %start, i64 %count) {
entry:
  %empty = icmp eq i64 %count, 0
  br i1 %empty, label %done, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %loop ]
  %p = phi i64 [ %pos, %entry ], [ %pnext, %loop ]
  %si = add i64 %start, %i
  %sp = getelementptr [24 x i8], ptr @.float_digits, i64 0, i64 %si
  %ch = load i8, ptr %sp
  %dp = getelementptr i8, ptr %base, i64 %p
  store i8 %ch, ptr %dp
  %inext = add i64 %i, 1
  %pnext = add i64 %p, 1
  %more = icmp ult i64 %inext, %count
  br i1 %more, label %loop, label %done
done:
  %result = phi i64 [ %pos, %entry ], [ %pnext, %loop ]
  ret i64 %result
}

define internal i64 @scute_float_zeros(ptr %base, i64 %pos, i64 %count) {
entry:
  %empty = icmp eq i64 %count, 0
  br i1 %empty, label %done, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %loop ]
  %p = phi i64 [ %pos, %entry ], [ %pnext, %loop ]
  %dp = getelementptr i8, ptr %base, i64 %p
  store i8 48, ptr %dp
  %inext = add i64 %i, 1
  %pnext = add i64 %p, 1
  %more = icmp ult i64 %inext, %count
  br i1 %more, label %loop, label %done
done:
  %result = phi i64 [ %pos, %entry ], [ %pnext, %loop ]
  ret i64 %result
}

; Decimal big-integer helpers. The exact binary value of a finite double is
; N * 10^d where N is an integer; N is built in base 10^9 (always below 2560
; bits) and its leading digits directly produce correctly rounded candidates.
define internal void @scute_dec_init(ptr %big, i64 %value) {
entry:
  br label %clear
clear:
  %ci = phi i64 [ 0, %entry ], [ %ci_next, %clear ]
  %cp = getelementptr i64, ptr %big, i64 %ci
  store i64 0, ptr %cp
  %ci_next = add i64 %ci, 1
  %clear_more = icmp ult i64 %ci_next, 96
  br i1 %clear_more, label %clear, label %store
store:
  br label %store_loop
store_loop:
  %value_now = phi i64 [ %value, %store ], [ %value_next, %store_loop ]
  %index = phi i64 [ 0, %store ], [ %index_next, %store_loop ]
  %value_next = udiv i64 %value_now, 1000000000
  %digit = urem i64 %value_now, 1000000000
  %slot = getelementptr i64, ptr %big, i64 %index
  store i64 %digit, ptr %slot
  %index_next = add i64 %index, 1
  %more = icmp ne i64 %value_next, 0
  br i1 %more, label %store_loop, label %done
done:
  ret void
}

define internal void @scute_dec_mul_small(ptr %big, i64 %factor) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %i_next, %loop ]
  %carry = phi i64 [ 0, %entry ], [ %carry_next, %loop ]
  %p = getelementptr i64, ptr %big, i64 %i
  %limb = load i64, ptr %p
  %product = mul i64 %limb, %factor
  %sum = add i64 %product, %carry
  %low = urem i64 %sum, 1000000000
  %carry_next = udiv i64 %sum, 1000000000
  store i64 %low, ptr %p
  %i_next = add i64 %i, 1
  %more = icmp ult i64 %i_next, 96
  br i1 %more, label %loop, label %done
done:
  ret void
}

define internal void @scute_dec_mul_pow2(ptr %big, i64 %bits) {
entry:
  %chunks = udiv i64 %bits, 29
  %remainder = urem i64 %bits, 29
  br label %chunk_loop
chunk_loop:
  %chunk = phi i64 [ 0, %entry ], [ %chunk_next, %chunk_body ]
  %have = icmp ult i64 %chunk, %chunks
  br i1 %have, label %chunk_body, label %tail
chunk_body:
  call void @scute_dec_mul_small(ptr %big, i64 536870912)
  %chunk_next = add i64 %chunk, 1
  br label %chunk_loop
tail:
  %tail_factor = shl i64 1, %remainder
  call void @scute_dec_mul_small(ptr %big, i64 %tail_factor)
  ret void
}

define internal void @scute_dec_mul_pow5(ptr %big, i64 %count) {
entry:
  %chunks = udiv i64 %count, 14
  %remainder = urem i64 %count, 14
  br label %chunk_loop
chunk_loop:
  %chunk = phi i64 [ 0, %entry ], [ %chunk_next, %chunk_body ]
  %have = icmp ult i64 %chunk, %chunks
  br i1 %have, label %chunk_body, label %tail
chunk_body:
  call void @scute_dec_mul_small(ptr %big, i64 6103515625)
  %chunk_next = add i64 %chunk, 1
  br label %chunk_loop
tail:
  br label %tail_loop
tail_loop:
  %tail_i = phi i64 [ 0, %tail ], [ %tail_next, %tail_body ]
  %have_tail = icmp ult i64 %tail_i, %remainder
  br i1 %have_tail, label %tail_body, label %done
tail_body:
  call void @scute_dec_mul_small(ptr %big, i64 5)
  %tail_next = add i64 %tail_i, 1
  br label %tail_loop
done:
  ret void
}

; Writes exactly width digits of limb (most significant first, zero padded),
; returning the next free buffer position.
define internal i64 @scute_dec_write_limb(ptr %out, i64 %pos, i64 %limb, i64 %width) {
entry:
  %empty = icmp eq i64 %width, 0
  br i1 %empty, label %done, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %i_next, %loop ]
  %value = phi i64 [ %limb, %entry ], [ %quotient, %loop ]
  %quotient = udiv i64 %value, 10
  %digit = urem i64 %value, 10
  %digit_ch = add i64 %digit, 48
  %digit_char = trunc i64 %digit_ch to i8
  %end = add i64 %pos, %width
  %back = sub i64 %end, 1
  %slot = sub i64 %back, %i
  %p = getelementptr i8, ptr %out, i64 %slot
  store i8 %digit_char, ptr %p
  %i_next = add i64 %i, 1
  %more = icmp ult i64 %i_next, %width
  br i1 %more, label %loop, label %done
done:
  %result = add i64 %pos, %width
  ret i64 %result
}

; Converts the base-10^9 integer into decimal characters and returns the
; number of significant digits.
define internal i64 @scute_dec_digits() {
entry:
  br label %high_loop
high_loop:
  %h = phi i64 [ 95, %entry ], [ %h_prev, %high_prev ]
  %hp = getelementptr i64, ptr @.float_dec_limbs, i64 %h
  %hv = load i64, ptr %hp
  %hnz = icmp ne i64 %hv, 0
  br i1 %hnz, label %found, label %high_prev
high_prev:
  %h_prev = sub i64 %h, 1
  %hat_zero = icmp eq i64 %h, 0
  br i1 %hat_zero, label %found, label %high_loop
found:
  %top_h = phi i64 [ %h, %high_loop ], [ 0, %high_prev ]
  %top_ptr = getelementptr i64, ptr @.float_dec_limbs, i64 %top_h
  %top = load i64, ptr %top_ptr
  br label %width_loop
width_loop:
  %width_value = phi i64 [ %top, %found ], [ %width_quotient, %width_loop ]
  %width = phi i64 [ 0, %found ], [ %width_next, %width_loop ]
  %width_quotient = udiv i64 %width_value, 10
  %width_next = add i64 %width, 1
  %width_more = icmp ne i64 %width_quotient, 0
  br i1 %width_more, label %width_loop, label %write_top
write_top:
  %digits_base = getelementptr [800 x i8], ptr @.float_dec_digits, i64 0, i64 0
  %pos0 = call i64 @scute_dec_write_limb(ptr %digits_base, i64 0, i64 %top, i64 %width_next)
  %lower_start = sub i64 %top_h, 1
  %has_lower = icmp sge i64 %lower_start, 0
  br i1 %has_lower, label %lower_loop, label %done
lower_loop:
  %li = phi i64 [ %lower_start, %write_top ], [ %li_next, %lower_loop ]
  %lpos = phi i64 [ %pos0, %write_top ], [ %lpos_next, %lower_loop ]
  %lp = getelementptr i64, ptr @.float_dec_limbs, i64 %li
  %lv = load i64, ptr %lp
  %lpos_next = call i64 @scute_dec_write_limb(ptr %digits_base, i64 %lpos, i64 %lv, i64 9)
  %li_next = sub i64 %li, 1
  %ldone = icmp slt i64 %li_next, 0
  br i1 %ldone, label %done, label %lower_loop
done:
  %lower_pos = phi i64 [ %pos0, %write_top ], [ %lpos_next, %lower_loop ]
  %h_times_nine = mul i64 %top_h, 9
  %length = add i64 %h_times_nine, %width_next
  ret i64 %length
}

; Exact big-integer helpers used to decide whether a candidate decimal really
; rounds back to the original double. Each big integer holds 24 little-endian
; 64-bit limbs (1536 bits), comfortably above the ~900 bits any comparison in
; the normal double range needs.
define internal void @scute_big_clear(ptr %big) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %loop ]
  %p = getelementptr i64, ptr %big, i64 %i
  store i64 0, ptr %p
  %inext = add i64 %i, 1
  %more = icmp ult i64 %inext, 24
  br i1 %more, label %loop, label %done
done:
  ret void
}

define internal void @scute_big_mul_small64(ptr %big, i64 %factor) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %i_next, %loop ]
  %carry = phi i64 [ 0, %entry ], [ %carry_next, %loop ]
  %p = getelementptr i64, ptr %big, i64 %i
  %limb = load i64, ptr %p
  %limb128 = zext i64 %limb to i128
  %factor128 = zext i64 %factor to i128
  %carry128 = zext i64 %carry to i128
  %product = mul i128 %limb128, %factor128
  %sum = add i128 %product, %carry128
  %low = trunc i128 %sum to i64
  %high128 = lshr i128 %sum, 64
  %carry_next = trunc i128 %high128 to i64
  store i64 %low, ptr %p
  %i_next = add i64 %i, 1
  %more = icmp ult i64 %i_next, 24
  br i1 %more, label %loop, label %done
done:
  ret void
}

define internal void @scute_big_mul5(ptr %big, i64 %count) {
entry:
  %chunks = udiv i64 %count, 27
  %remainder = urem i64 %count, 27
  br label %chunk_loop
chunk_loop:
  %chunk = phi i64 [ 0, %entry ], [ %chunk_next, %chunk_body ]
  %have_chunk = icmp ult i64 %chunk, %chunks
  br i1 %have_chunk, label %chunk_body, label %tail
chunk_body:
  call void @scute_big_mul_small64(ptr %big, i64 7450580596923828125)
  %chunk_next = add i64 %chunk, 1
  br label %chunk_loop
tail:
  br label %tail_loop
tail_loop:
  %tail_i = phi i64 [ 0, %tail ], [ %tail_next, %tail_body ]
  %have_tail = icmp ult i64 %tail_i, %remainder
  br i1 %have_tail, label %tail_body, label %done
tail_body:
  call void @scute_big_mul_small64(ptr %big, i64 5)
  %tail_next = add i64 %tail_i, 1
  br label %tail_loop
done:
  ret void
}

define internal void @scute_big_shift_left_one(ptr %big, i64 %bits) {
entry:
  %none = icmp eq i64 %bits, 0
  br i1 %none, label %done, label %words
words:
  %word_count = udiv i64 %bits, 64
  %bit_count = urem i64 %bits, 64
  br label %word_loop
word_loop:
  %i = phi i64 [ 23, %words ], [ %i_prev, %word_loop ]
  %has_source = icmp uge i64 %i, %word_count
  %source_index0 = sub i64 %i, %word_count
  %source_index = select i1 %has_source, i64 %source_index0, i64 0
  %source_ptr = getelementptr i64, ptr %big, i64 %source_index
  %source_value = load i64, ptr %source_ptr
  %value = select i1 %has_source, i64 %source_value, i64 0
  %dest_ptr = getelementptr i64, ptr %big, i64 %i
  store i64 %value, ptr %dest_ptr
  %i_prev = sub i64 %i, 1
  %at_zero = icmp eq i64 %i, 0
  br i1 %at_zero, label %bits_phase, label %word_loop
bits_phase:
  %no_bits = icmp eq i64 %bit_count, 0
  br i1 %no_bits, label %done, label %bit_loop
bit_loop:
  %j = phi i64 [ 0, %bits_phase ], [ %j_next, %bit_loop ]
  %carry = phi i64 [ 0, %bits_phase ], [ %carry_next, %bit_loop ]
  %limb_ptr = getelementptr i64, ptr %big, i64 %j
  %limb = load i64, ptr %limb_ptr
  %inverse = sub i64 64, %bit_count
  %carry_next = lshr i64 %limb, %inverse
  %shifted_limb = shl i64 %limb, %bit_count
  %merged = or i64 %shifted_limb, %carry
  store i64 %merged, ptr %limb_ptr
  %j_next = add i64 %j, 1
  %more = icmp ult i64 %j_next, 24
  br i1 %more, label %bit_loop, label %done
done:
  ret void
}

define internal i64 @scute_big_cmp(ptr %left, ptr %right) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 23, %entry ], [ %i_next, %next ]
  %lp = getelementptr i64, ptr %left, i64 %i
  %rp = getelementptr i64, ptr %right, i64 %i
  %lv = load i64, ptr %lp
  %rv = load i64, ptr %rp
  %less = icmp ult i64 %lv, %rv
  %greater = icmp ugt i64 %lv, %rv
  %different = or i1 %less, %greater
  br i1 %different, label %decided, label %next
next:
  %at_zero = icmp eq i64 %i, 0
  %i_next = sub i64 %i, 1
  br i1 %at_zero, label %equal, label %loop
decided:
  %result = select i1 %less, i64 -1, i64 1
  ret i64 %result
equal:
  ret i64 0
}

; Returns the sign of (q * 10^k) - (a * 2^bexp), computed exactly by
; cross-multiplying into big integers.
define internal i64 @scute_float_bound_cmp(i64 %q, i64 %k, i64 %a, i64 %bexp) {
entry:
  %negative_k = icmp slt i64 %k, 0
  %absolute_k = sub i64 0, %k
  %n = select i1 %negative_k, i64 %absolute_k, i64 %k
  call void @scute_big_clear(ptr @.float_big_l)
  store i64 %q, ptr @.float_big_l
  %l_scale = select i1 %negative_k, i64 0, i64 %n
  call void @scute_big_mul5(ptr @.float_big_l, i64 %l_scale)
  %l_exp = select i1 %negative_k, i64 0, i64 %k
  call void @scute_big_clear(ptr @.float_big_r)
  store i64 %a, ptr @.float_big_r
  %r_scale = select i1 %negative_k, i64 %n, i64 0
  call void @scute_big_mul5(ptr @.float_big_r, i64 %r_scale)
  %b_plus_n = add i64 %bexp, %n
  %r_exp = select i1 %negative_k, i64 %b_plus_n, i64 %bexp
  %difference = sub i64 %l_exp, %r_exp
  %shift_left_side = icmp sgt i64 %difference, 0
  br i1 %shift_left_side, label %left_shift, label %check_right

left_shift:
  call void @scute_big_shift_left_one(ptr @.float_big_l, i64 %difference)
  br label %compare

check_right:
  %shift_right_side = icmp slt i64 %difference, 0
  br i1 %shift_right_side, label %right_shift, label %compare

right_shift:
  %right_bits = sub i64 0, %difference
  call void @scute_big_shift_left_one(ptr @.float_big_r, i64 %right_bits)
  br label %compare

compare:
  %sign = call i64 @scute_big_cmp(ptr @.float_big_l, ptr @.float_big_r)
  ret i64 %sign
}

`)
}
