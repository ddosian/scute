package native

// Big-integer conversion helpers: top-bit extraction for float(bigint) and
// decimal digit parsing for int(str).

const bigIntConvertIR = `; scute_bigint_top_bits returns the 64 bits of the magnitude starting at bit
; %shift. Bits beyond the most significant limb read as zero.
define internal i64 @scute_bigint_top_bits(ptr %limbs, i64 %len, i64 %shift) {
entry:
  %w = udiv i64 %shift, 32
  %b = urem i64 %shift, 32
  %w1 = add i64 %w, 1
  %w2 = add i64 %w, 2
  %wp = getelementptr i64, ptr %limbs, i64 %w
  %low = load i64, ptr %wp
  %lows = lshr i64 %low, %b
  %nobits = icmp eq i64 %b, 0
  br i1 %nobits, label %done_low, label %with_high
done_low:
  %has1z = icmp slt i64 %w1, %len
  br i1 %has1z, label %load1z, label %no1z
load1z:
  %p1z = getelementptr i64, ptr %limbs, i64 %w1
  %h1z = load i64, ptr %p1z
  br label %combine1z
no1z:
  br label %combine1z
combine1z:
  %hv1z = phi i64 [ %h1z, %load1z ], [ 0, %no1z ]
  %hshift = shl i64 %hv1z, 32
  %resz = or i64 %lows, %hshift
  ret i64 %resz
with_high:
  %has1 = icmp slt i64 %w1, %len
  br i1 %has1, label %load1, label %no1
load1:
  %p1 = getelementptr i64, ptr %limbs, i64 %w1
  %h1 = load i64, ptr %p1
  br label %combine1
no1:
  br label %combine1
combine1:
  %hv1 = phi i64 [ %h1, %load1 ], [ 0, %no1 ]
  %room = sub i64 32, %b
  %part1 = shl i64 %hv1, %room
  %acc1 = or i64 %lows, %part1
  %has2 = icmp slt i64 %w2, %len
  br i1 %has2, label %load2, label %no2
load2:
  %p2 = getelementptr i64, ptr %limbs, i64 %w2
  %h2 = load i64, ptr %p2
  br label %combine2
no2:
  br label %combine2
combine2:
  %hv2 = phi i64 [ %h2, %load2 ], [ 0, %no2 ]
  %room2 = sub i64 64, %b
  %part2 = shl i64 %hv2, %room2
  %result = or i64 %acc1, %part2
  ret i64 %result
}

; scute_bigint_to_float converts a big integer to the correctly rounded double.
; The top 64 bits are extracted, a sticky bit is folded into the low bit so
; round-half-to-even matches CPython's ties away from a pure 64-bit tie, and the
; result is scaled by 2^shift. Values above the double range become infinity,
; which is what CPython returns for float(1 << 2000).
define internal i64 @scute_bigint_to_float(i64 %value) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %limbs = getelementptr i64, ptr %ptr, i64 3
  %zero = icmp eq i64 %len, 0
  br i1 %zero, label %ret_zero, label %check_small
ret_zero:
  %z = call i64 @scute_float_make(double 0.0)
  ret i64 %z
check_small:
  %small = icmp sle i64 %len, 2
  br i1 %small, label %small_path, label %large_path
small_path:
  %l0 = load i64, ptr %limbs
  %two = icmp eq i64 %len, 2
  br i1 %two, label %load_high, label %have_mag
load_high:
  %hp = getelementptr i64, ptr %limbs, i64 1
  %h = load i64, ptr %hp
  br label %have_mag
have_mag:
  %hi = phi i64 [ 0, %small_path ], [ %h, %load_high ]
  %hishift = shl i64 %hi, 32
  %mag = or i64 %l0, %hishift
  %d0 = uitofp i64 %mag to double
  %negd0 = fneg double %d0
  %isneg = icmp eq i64 %sign, 1
  %d = select i1 %isneg, double %negd0, double %d0
  %tag = call i64 @scute_float_make(double %d)
  ret i64 %tag
large_path:
  %topidx = sub i64 %len, 1
  %tp = getelementptr i64, ptr %limbs, i64 %topidx
  %top = load i64, ptr %tp
  br label %bit_loop
bit_loop:
  %x = phi i64 [ %top, %large_path ], [ %xnext, %bit_body ]
  %bl = phi i64 [ 0, %large_path ], [ %blnext, %bit_body ]
  %bdone = icmp eq i64 %x, 0
  br i1 %bdone, label %have_bits, label %bit_body
bit_body:
  %xnext = lshr i64 %x, 1
  %blnext = add i64 %bl, 1
  br label %bit_loop
have_bits:
  %basebits = mul i64 %topidx, 32
  %totalbits = add i64 %basebits, %bl
  %shift = sub i64 %totalbits, 64
  %topbits = call i64 @scute_bigint_top_bits(ptr %limbs, i64 %len, i64 %shift)
  %sw = udiv i64 %shift, 32
  %sb = urem i64 %shift, 32
  %sticky = call i64 @scute_bigint_low_bits_nonzero(ptr %limbs, i64 %sw, i64 %sb)
  %rounded = or i64 %topbits, %sticky
  %mant = uitofp i64 %rounded to double
  %toohigh = icmp sgt i64 %shift, 1023
  br i1 %toohigh, label %infinite, label %scale
scale:
  %expo = add i64 %shift, 1023
  %bits = shl i64 %expo, 52
  %pow2 = bitcast i64 %bits to double
  %scaled = fmul double %mant, %pow2
  %overflowed = fcmp oeq double %scaled, 0x7FF0000000000000
  br i1 %overflowed, label %infinite, label %apply_sign
apply_sign:
  %negscaled = fneg double %scaled
  %negsign = icmp eq i64 %sign, 1
  %final = select i1 %negsign, double %negscaled, double %scaled
  %finaltag = call i64 @scute_float_make(double %final)
  ret i64 %finaltag
infinite:
  call void @scute_rt_error(ptr @@FLOATTOOBIG@@)
  unreachable
}

; scute_bigint_from_digits parses validated digit characters into a big
; integer by multiply-and-add in base 10. The caller has already checked that
; every character in [first, stop) is an ASCII digit and supplies the sign.
define internal i64 @scute_bigint_from_digits(ptr %text, i64 %first, i64 %stop, i64 %sign) {
entry:
  %ndigits = sub i64 %stop, %first
  %groups = udiv i64 %ndigits, 9
  %cap = add i64 %groups, 3
  %ptr = call ptr @scute_bigint_alloc(i64 %sign, i64 %cap)
  %limbs = getelementptr i64, ptr %ptr, i64 3
  br label %zero_loop
zero_loop:
  %zi = phi i64 [ 0, %entry ], [ %zinext, %zero_body ]
  %zdone = icmp sge i64 %zi, %cap
  br i1 %zdone, label %digits, label %zero_body
zero_body:
  %zp = getelementptr i64, ptr %limbs, i64 %zi
  store i64 0, ptr %zp
  %zinext = add i64 %zi, 1
  br label %zero_loop
digits:
  %i = phi i64 [ %first, %zero_loop ], [ %inext, %digit_next ]
  %len = phi i64 [ 0, %zero_loop ], [ %lenafter, %digit_next ]
  %done = icmp sge i64 %i, %stop
  br i1 %done, label %finish, label %digit_body
digit_body:
  %cp = getelementptr i8, ptr %text, i64 %i
  %ch = load i8, ptr %cp
  %lowb = icmp uge i8 %ch, 48
  %highb = icmp ule i8 %ch, 57
  %isdigit = and i1 %lowb, %highb
  br i1 %isdigit, label %digit_ok, label %invalid
digit_ok:
  %cv = zext i8 %ch to i64
  %digit = sub i64 %cv, 48
  br label %mul_loop
mul_loop:
  %j = phi i64 [ 0, %digit_ok ], [ %jnext, %mul_next ]
  %carry = phi i64 [ %digit, %digit_ok ], [ %cnext, %mul_next ]
  %mdone = icmp sge i64 %j, %len
  br i1 %mdone, label %mul_tail, label %mul_body
mul_body:
  %lp = getelementptr i64, ptr %limbs, i64 %j
  %lv = load i64, ptr %lp
  %scaled = mul i64 %lv, 10
  %sum = add i64 %scaled, %carry
  %word = and i64 %sum, 4294967295
  store i64 %word, ptr %lp
  %cnext = lshr i64 %sum, 32
  %jnext = add i64 %j, 1
  br label %mul_next
mul_next:
  br label %mul_loop
mul_tail:
  %carryset = icmp ne i64 %carry, 0
  br i1 %carryset, label %append_carry, label %no_carry
append_carry:
  %tp = getelementptr i64, ptr %limbs, i64 %len
  store i64 %carry, ptr %tp
  %grown = add i64 %len, 1
  br label %no_carry
no_carry:
  %lenafter = phi i64 [ %len, %mul_tail ], [ %grown, %append_carry ]
  %inext = add i64 %i, 1
  br label %digit_next
digit_next:
  br label %digits
finish:
  %lenp = getelementptr i64, ptr %ptr, i64 2
  store i64 %len, ptr %lenp
  %tagged = call i64 @scute_bigint_normalize(ptr %ptr)
  %demoted = call i64 @scute_bigint_demote(i64 %tagged)
  ret i64 %demoted
invalid:
  call void @scute_rt_error(ptr @@INTLITERAL@@)
  unreachable
}
`
