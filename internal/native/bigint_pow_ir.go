package native

// Big-integer power helper: repeated squaring with an explicit size limit.

const bigIntPowIR = `; scute_bigint_pow implements base ** exponent for a non-negative tagged
; exponent by repeated squaring. Results beyond 2048 limbs raise an
; explicit OverflowError instead of exhausting memory.
define internal i64 @scute_bigint_pow(i64 %base, i64 %exp) {
entry:
  %negative = icmp slt i64 %exp, 0
  br i1 %negative, label %pow_negative, label %inspect
inspect:
  %baddr = and i64 %base, -8
  %bptr = inttoptr i64 %baddr to ptr
  %blenp = getelementptr i64, ptr %bptr, i64 2
  %blen = load i64, ptr %blenp
  %bzero = icmp eq i64 %blen, 0
  br i1 %bzero, label %pow_zero_base, label %check_unit
check_unit:
  %isoneword = icmp eq i64 %blen, 1
  br i1 %isoneword, label %check_unit_word, label %check
check_unit_word:
  %blimbs = getelementptr i64, ptr %bptr, i64 3
  %blow = load i64, ptr %blimbs
  %isunit = icmp eq i64 %blow, 1
  br i1 %isunit, label %pow_unit, label %check
pow_zero_base:
  %zexp = icmp eq i64 %exp, 0
  br i1 %zexp, label %pow_one_result, label %pow_zero_result
pow_one_result:
  %one0 = call i64 @scute_bigint_from_raw(i64 1)
  ret i64 %one0
pow_zero_result:
  %zero0 = call i64 @scute_bigint_from_raw(i64 0)
  ret i64 %zero0
pow_unit:
  %oddunit = and i64 %exp, 1
  %isoddunit = icmp ne i64 %oddunit, 0
  br i1 %isoddunit, label %pow_unit_odd, label %pow_unit_even
pow_unit_odd:
  ret i64 %base
pow_unit_even:
  %one1 = call i64 @scute_bigint_from_raw(i64 1)
  ret i64 %one1
check:
  %huge = icmp sgt i64 %exp, 65536
  br i1 %huge, label %pow_too_large, label %setup
setup:
  %one = call i64 @scute_bigint_from_raw(i64 1)
  br label %loop
loop:
  %acc = phi i64 [ %one, %setup ], [ %accnext, %step ]
  %basev = phi i64 [ %base, %setup ], [ %basenext, %step ]
  %remaining = phi i64 [ %exp, %setup ], [ %remnext, %step ]
  %done = icmp eq i64 %remaining, 0
  br i1 %done, label %finish, label %body
body:
  %bit = and i64 %remaining, 1
  %odd = icmp ne i64 %bit, 0
  br i1 %odd, label %multiply, label %square
multiply:
  %product = call i64 @scute_bigint_mul(i64 %acc, i64 %basev)
  call void @scute_bigint_check_size(i64 %product)
  %multiply_pending = load i64, ptr @.scute_pending_exception
  %multiply_raised = icmp ne i64 %multiply_pending, 0
  br i1 %multiply_raised, label %pow_abort, label %square
square:
  %accnext = phi i64 [ %product, %multiply ], [ %acc, %body ]
  %remnext = lshr i64 %remaining, 1
  %more = icmp ne i64 %remnext, 0
  br i1 %more, label %squaring, label %step
squaring:
  %squared = call i64 @scute_bigint_mul(i64 %basev, i64 %basev)
  call void @scute_bigint_check_size(i64 %squared)
  %squaring_pending = load i64, ptr @.scute_pending_exception
  %squaring_raised = icmp ne i64 %squaring_pending, 0
  br i1 %squaring_raised, label %pow_abort, label %step
step:
  %basenext = phi i64 [ %squared, %squaring ], [ %basev, %square ]
  br label %loop
finish:
  ret i64 %acc
pow_abort:
  ret i64 3
pow_negative:
  call void @scute_raise(ptr @@POWNEG@@)
  ret i64 3
pow_too_large:
  call void @scute_raise(ptr @@POWHUGE@@)
  ret i64 3
}

define internal void @scute_bigint_check_size(i64 %value) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %too = icmp sgt i64 %len, 2048
  br i1 %too, label %full, label %ok
ok:
  ret void
full:
  call void @scute_raise(ptr @@POWHUGE@@)
  ret void
}
`
