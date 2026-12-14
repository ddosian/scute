package native

// Decimal formatting for big integers.
//
// The magnitude is converted to decimal by repeated division by 10^9 over the
// base-2^32 limbs. A division step computes remainder*2^32 + limb, which stays
// below 1e9*2^32+2^32 < 2^63, so plain i64 division is exact. Each 9-digit
// chunk is written into a scratch buffer from least to most significant; the
// buffer is then emitted most-significant first, skipping the leading zeros of
// the most significant chunk. No scientific notation, locale or rounding is
// involved, and the output matches CPython's decimal repr for every value.

func (e *emitter) emitBigIntReprSupport(_ containerMessages) {
	text := `define internal i64 @scute_bigint_trim(ptr %limbs, i64 %len) {
entry:
  br label %loop
loop:
  %l = phi i64 [ %len, %entry ], [ %lnext, %strip ]
  %zero = icmp sle i64 %l, 0
  br i1 %zero, label %done, label %check
check:
  %idx = sub i64 %l, 1
  %p = getelementptr i64, ptr %limbs, i64 %idx
  %v = load i64, ptr %p
  %is_zero = icmp eq i64 %v, 0
  br i1 %is_zero, label %strip, label %done
strip:
  %lnext = sub i64 %l, 1
  br label %loop
done:
  ret i64 %l
}

define internal i64 @scute_bigint_repr(i64 %value, ptr %buf, i64 %pos) {
entry:
  %addr = and i64 %value, -8
  %ptr = inttoptr i64 %addr to ptr
  %signp = getelementptr i64, ptr %ptr, i64 1
  %sign = load i64, ptr %signp
  %lenp = getelementptr i64, ptr %ptr, i64 2
  %len = load i64, ptr %lenp
  %is_zero = icmp eq i64 %len, 0
  br i1 %is_zero, label %zero, label %alloc
zero:
  %zeropos = call i64 @scute_repr_putc(ptr %buf, i64 %pos, i8 48)
  ret i64 %zeropos
alloc:
  %scratch = call ptr @scute_alloc_words(i64 %len)
  %limbs = getelementptr i64, ptr %ptr, i64 3
  call void @scute_copy_words(ptr %scratch, ptr %limbs, i64 %len)
  %digits0 = mul i64 %len, 10
  %digitsize = add i64 %digits0, 10
  %digits = call ptr @scute_alloc(i64 %digitsize)
  br label %chunk_loop
chunk_loop:
  %clen = phi i64 [ %len, %alloc ], [ %trimmed, %chunk_next ]
  %dpos = phi i64 [ %digitsize, %alloc ], [ %p, %chunk_next ]
  %more = icmp sgt i64 %clen, 0
  br i1 %more, label %divide, label %emit
divide:
  %high = sub i64 %clen, 1
  br label %div_loop
div_loop:
  %i = phi i64 [ 0, %divide ], [ %inext, %div_next ]
  %rem = phi i64 [ 0, %divide ], [ %r, %div_next ]
  %ddone = icmp sge i64 %i, %clen
  br i1 %ddone, label %div_done, label %div_body
div_body:
  %idx = sub i64 %high, %i
  %lp = getelementptr i64, ptr %scratch, i64 %idx
  %limb = load i64, ptr %lp
  %cur0 = shl i64 %rem, 32
  %cur = add i64 %cur0, %limb
  %q = udiv i64 %cur, 1000000000
  %r = urem i64 %cur, 1000000000
  store i64 %q, ptr %lp
  %inext = add i64 %i, 1
  br label %div_next
div_next:
  br label %div_loop
div_done:
  %trimmed = call i64 @scute_bigint_trim(ptr %scratch, i64 %clen)
  br label %digit_prep
digit_prep:
  %k = phi i64 [ 0, %div_done ], [ %knext, %digit_next ]
  %p = phi i64 [ %dpos, %div_done ], [ %pdec, %digit_next ]
  %chunkval = phi i64 [ %rem, %div_done ], [ %q2, %digit_next ]
  %kdone = icmp sge i64 %k, 9
  br i1 %kdone, label %chunk_next, label %digit_body
digit_body:
  %digit = urem i64 %chunkval, 10
  %char = add i64 %digit, 48
  %pdec = sub i64 %p, 1
  %dp = getelementptr i8, ptr %digits, i64 %pdec
  %narrow = trunc i64 %char to i8
  store i8 %narrow, ptr %dp
  %q2 = udiv i64 %chunkval, 10
  %knext = add i64 %k, 1
  br label %digit_next
digit_next:
  br label %digit_prep
chunk_next:
  br label %chunk_loop
emit:
  %negative = icmp eq i64 %sign, 1
  br i1 %negative, label %emit_sign, label %no_sign
emit_sign:
  %signpos = call i64 @scute_repr_putc(ptr %buf, i64 %pos, i8 45)
  br label %no_sign
no_sign:
  %outpos = phi i64 [ %pos, %emit ], [ %signpos, %emit_sign ]
  br label %lead_loop
lead_loop:
  %li = phi i64 [ %dpos, %no_sign ], [ %linext, %lead_next ]
  %leadmore = icmp ult i64 %li, %digitsize
  br i1 %leadmore, label %lead_body, label %lead_done
lead_body:
  %lic = getelementptr i8, ptr %digits, i64 %li
  %lc = load i8, ptr %lic
  %lzero = icmp eq i8 %lc, 48
  br i1 %lzero, label %lead_next, label %lead_done
lead_next:
  %linext = add i64 %li, 1
  br label %lead_loop
lead_done:
  %first = phi i64 [ %li, %lead_loop ], [ %li, %lead_body ]
  br label %copy_loop
copy_loop:
  %ci = phi i64 [ %first, %lead_done ], [ %cinext, %copy_body ]
  %cp = phi i64 [ %outpos, %lead_done ], [ %cpnext, %copy_body ]
  %cdone = icmp sge i64 %ci, %digitsize
  br i1 %cdone, label %copy_done, label %copy_body
copy_body:
  %cip = getelementptr i8, ptr %digits, i64 %ci
  %cc = load i8, ptr %cip
  %cpnext = call i64 @scute_repr_putc(ptr %buf, i64 %cp, i8 %cc)
  %cinext = add i64 %ci, 1
  br label %copy_loop
copy_done:
  ret i64 %cp
}

`
	e.out.WriteString(text)
}
