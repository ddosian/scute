package native

// Big-integer shift helpers: left shift, arithmetic right shift and the
// magnitude increment used by rounding.

const bigIntShiftIR = `; scute_bigint_shl shifts a big-integer magnitude left. The sign is preserved
; and the result is limited to 2048 limbs (65536 bits).
define internal i64 @scute_bigint_shl(i64 %value, i64 %count) {
entry:
  %negative = icmp slt i64 %count, 0
  br i1 %negative, label %bad_count, label %check_count
check_count:
  %huge = icmp sgt i64 %count, 65536
  br i1 %huge, label %too_large, label %load
load:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %zero = icmp eq i64 %len, 0
  br i1 %zero, label %return_zero, label %prep
return_zero:
  ret i64 %value
prep:
  %wordshift = udiv i64 %count, 32
  %bitshift = urem i64 %count, 32
  %total = add i64 %len, %wordshift
  %cap = add i64 %total, 1
  %toomany = icmp sgt i64 %cap, 2048
  br i1 %toomany, label %too_large, label %alloc
alloc:
  %res = call ptr @scute_bigint_alloc(i64 %sign, i64 %cap)
  %rlimbs = getelementptr i64, ptr %res, i64 3
  %alimbs = getelementptr i64, ptr %ptr, i64 3
  br label %zero_loop
zero_loop:
  %zi = phi i64 [ 0, %alloc ], [ %zinext, %zero_body ]
  %zdone = icmp sge i64 %zi, %cap
  br i1 %zdone, label %shift_loop, label %zero_body
zero_body:
  %zp = getelementptr i64, ptr %rlimbs, i64 %zi
  store i64 0, ptr %zp
  %zinext = add i64 %zi, 1
  br label %zero_loop
shift_loop:
  %i = phi i64 [ 0, %zero_loop ], [ %inext, %shift_next ]
  %carry = phi i64 [ 0, %zero_loop ], [ %cnext, %shift_next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %tail, label %shift_body
shift_body:
  %lp = getelementptr i64, ptr %alimbs, i64 %i
  %limb = load i64, ptr %lp
  %shifted = shl i64 %limb, %bitshift
  %combined = or i64 %shifted, %carry
  %word = and i64 %combined, 4294967295
  %dstidx = add i64 %i, %wordshift
  %dp = getelementptr i64, ptr %rlimbs, i64 %dstidx
  store i64 %word, ptr %dp
  %cnext = lshr i64 %combined, 32
  %inext = add i64 %i, 1
  br label %shift_next
shift_next:
  br label %shift_loop
tail:
  %tailidx = add i64 %len, %wordshift
  %tp = getelementptr i64, ptr %rlimbs, i64 %tailidx
  store i64 %carry, ptr %tp
  %reslenp = getelementptr i64, ptr %res, i64 2
  store i64 %cap, ptr %reslenp
  %tagged = call i64 @scute_bigint_normalize(ptr %res)
  ret i64 %tagged
bad_count:
  call void @scute_rt_error(ptr @@SHIFTNEG@@)
  unreachable
too_large:
  call void @scute_rt_error(ptr @@SHIFTHUGE@@)
  unreachable
}

; scute_bigint_low_bits_nonzero reports whether any bit below bit
; wordshift*32+bitshift of the magnitude is set.
define internal i64 @scute_bigint_low_bits_nonzero(ptr %limbs, i64 %wordshift, i64 %bitshift) {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %next ]
  %done = icmp sge i64 %i, %wordshift
  br i1 %done, label %partial, label %body
body:
  %p = getelementptr i64, ptr %limbs, i64 %i
  %v = load i64, ptr %p
  %nz = icmp ne i64 %v, 0
  br i1 %nz, label %found, label %next
next:
  %inext = add i64 %i, 1
  br label %loop
partial:
  %nobits = icmp eq i64 %bitshift, 0
  br i1 %nobits, label %none, label %check
check:
  %p2 = getelementptr i64, ptr %limbs, i64 %wordshift
  %v2 = load i64, ptr %p2
  %mask0 = shl i64 1, %bitshift
  %mask = sub i64 %mask0, 1
  %bits = and i64 %v2, %mask
  %nz2 = icmp ne i64 %bits, 0
  br i1 %nz2, label %found, label %none
found:
  ret i64 1
none:
  ret i64 0
}

; scute_bigint_add_one_mag increments the magnitude of a freshly allocated
; object in place. The object must have one spare limb beyond its length.
define internal void @scute_bigint_add_one_mag(ptr %ptr) {
entry:
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %limbs = getelementptr i64, ptr %ptr, i64 3
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %inext, %next ]
  %carry = phi i64 [ 1, %entry ], [ %cnext, %next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %append, label %body
body:
  %p = getelementptr i64, ptr %limbs, i64 %i
  %v = load i64, ptr %p
  %sum = add i64 %v, %carry
  %word = and i64 %sum, 4294967295
  store i64 %word, ptr %p
  %cnext = lshr i64 %sum, 32
  %inext = add i64 %i, 1
  br label %next
next:
  br label %loop
append:
  %carrydone = icmp eq i64 %carry, 0
  br i1 %carrydone, label %finish, label %grow
grow:
  %gp = getelementptr i64, ptr %limbs, i64 %len
  store i64 %carry, ptr %gp
  %grown = add i64 %len, 1
  store i64 %grown, ptr %lenp
  br label %finish
finish:
  ret void
}

; scute_bigint_shr is Python's arithmetic right shift: non-negative values
; truncate and negative values round toward minus infinity.
define internal i64 @scute_bigint_shr(i64 %value, i64 %count) {
entry:
  %negative = icmp slt i64 %count, 0
  br i1 %negative, label %bad_count, label %load
load:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %zero = icmp eq i64 %len, 0
  br i1 %zero, label %return_zero, label %prep
return_zero:
  ret i64 %value
prep:
  %wordshift = udiv i64 %count, 32
  %bitshift = urem i64 %count, 32
  %allgone = icmp sge i64 %wordshift, %len
  br i1 %allgone, label %saturate, label %alloc
saturate:
  %isneg = icmp eq i64 %sign, 1
  %satone = select i1 %isneg, i64 -7, i64 1
  ret i64 %satone
alloc:
  %cap = add i64 %len, 1
  %res = call ptr @scute_bigint_alloc(i64 %sign, i64 %cap)
  %rlimbs = getelementptr i64, ptr %res, i64 3
  %alimbs = getelementptr i64, ptr %ptr, i64 3
  br label %zero_loop
zero_loop:
  %zi = phi i64 [ 0, %alloc ], [ %zinext, %zero_body ]
  %zdone = icmp sge i64 %zi, %cap
  br i1 %zdone, label %shift_loop, label %zero_body
zero_body:
  %zp = getelementptr i64, ptr %rlimbs, i64 %zi
  store i64 0, ptr %zp
  %zinext = add i64 %zi, 1
  br label %zero_loop
shift_loop:
  %i = phi i64 [ 0, %zero_loop ], [ %nexti, %shift_next ]
  %done = icmp sge i64 %i, %len
  br i1 %done, label %rounding, label %shift_body
shift_body:
  %srcidx = add i64 %i, %wordshift
  %inrange = icmp slt i64 %srcidx, %len
  br i1 %inrange, label %load_low, label %zero_word
load_low:
  %lp = getelementptr i64, ptr %alimbs, i64 %srcidx
  %low = load i64, ptr %lp
  %hasbits = icmp ne i64 %bitshift, 0
  %nextidx = add i64 %srcidx, 1
  %hasnext = icmp slt i64 %nextidx, %len
  %usehigh = and i1 %hasbits, %hasnext
  br i1 %usehigh, label %with_high, label %no_high
zero_word:
  %zw = getelementptr i64, ptr %rlimbs, i64 %i
  store i64 0, ptr %zw
  %zwi = add i64 %i, 1
  br label %shift_next
with_high:
  %hp = getelementptr i64, ptr %alimbs, i64 %nextidx
  %highlimb = load i64, ptr %hp
  %room = sub i64 32, %bitshift
  %highshifted = shl i64 %highlimb, %room
  br label %combine
no_high:
  br label %combine
combine:
  %highpart = phi i64 [ %highshifted, %with_high ], [ 0, %no_high ]
  %lows = lshr i64 %low, %bitshift
  %combined = or i64 %lows, %highpart
  %word = and i64 %combined, 4294967295
  %dp = getelementptr i64, ptr %rlimbs, i64 %i
  store i64 %word, ptr %dp
  %inext = add i64 %i, 1
  br label %shift_next
shift_next:
  %nexti = phi i64 [ %inext, %combine ], [ %zwi, %zero_word ]
  br label %shift_loop
rounding:
  %reslenp = getelementptr i64, ptr %res, i64 2
  store i64 %len, ptr %reslenp
  %isneg2 = icmp eq i64 %sign, 1
  br i1 %isneg2, label %round_check, label %finish
round_check:
  %discarded = call i64 @scute_bigint_low_bits_nonzero(ptr %alimbs, i64 %wordshift, i64 %bitshift)
  %needs = icmp ne i64 %discarded, 0
  br i1 %needs, label %round_up, label %finish
round_up:
  call void @scute_bigint_add_one_mag(ptr %res)
  br label %finish
finish:
  %tagged = call i64 @scute_bigint_normalize(ptr %res)
  ret i64 %tagged
bad_count:
  call void @scute_rt_error(ptr @@SHIFTNEG@@)
  unreachable
}
`
