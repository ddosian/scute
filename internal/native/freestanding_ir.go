package native

// Freestanding libc memory helpers emitted into every native module.
//
// The backend invokes clang with optimisation enabled so internal helper
// dispatch collapses and generated scalar fast paths are not penalised by
// unoptimised calls. Optimisation and instruction selection can turn struct
// zeroing, aggregate copies and string scans into calls to the standard
// memset/memcpy/memmove/strlen symbols even though the programs are linked
// with -nostdlib and no libc. These small freestanding definitions satisfy
// those references on every target without adding a libc dependency.
//
// Volatile byte accesses keep the optimiser from recognising the loops as
// memcpy/memset and re-emitting recursive calls to the same symbols.
func (e *emitter) emitFreestandingRuntime() {
	e.out.WriteString(`define ptr @memset(ptr %dst, i32 %value, i64 %count) noinline optnone {
entry:
  %empty = icmp sle i64 %count, 0
  br i1 %empty, label %done, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %loop ]
  %byte = trunc i32 %value to i8
  %at = getelementptr i8, ptr %dst, i64 %i
  store volatile i8 %byte, ptr %at, align 1
  %next = add i64 %i, 1
  %more = icmp slt i64 %next, %count
  br i1 %more, label %loop, label %done
done:
  ret ptr %dst
}

define void @bzero(ptr %dst, i64 %count) noinline optnone {
entry:
  %empty = icmp sle i64 %count, 0
  br i1 %empty, label %done, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %loop ]
  %at = getelementptr i8, ptr %dst, i64 %i
  store volatile i8 0, ptr %at, align 1
  %next = add i64 %i, 1
  %more = icmp slt i64 %next, %count
  br i1 %more, label %loop, label %done
done:
  ret void
}

define void @__bzero(ptr %dst, i64 %count) noinline optnone {
entry:
  %empty = icmp sle i64 %count, 0
  br i1 %empty, label %done, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %loop ]
  %at = getelementptr i8, ptr %dst, i64 %i
  store volatile i8 0, ptr %at, align 1
  %next = add i64 %i, 1
  %more = icmp slt i64 %next, %count
  br i1 %more, label %loop, label %done
done:
  ret void
}

define ptr @memcpy(ptr %dst, ptr %src, i64 %count) noinline optnone {
entry:
  %empty = icmp sle i64 %count, 0
  br i1 %empty, label %done, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %loop ]
  %sp = getelementptr i8, ptr %src, i64 %i
  %byte = load volatile i8, ptr %sp, align 1
  %dp = getelementptr i8, ptr %dst, i64 %i
  store volatile i8 %byte, ptr %dp, align 1
  %next = add i64 %i, 1
  %more = icmp slt i64 %next, %count
  br i1 %more, label %loop, label %done
done:
  ret ptr %dst
}

define ptr @memmove(ptr %dst, ptr %src, i64 %count) noinline optnone {
entry:
  %empty = icmp sle i64 %count, 0
  br i1 %empty, label %done, label %choose
choose:
  %same = icmp eq ptr %dst, %src
  %forward = icmp ult ptr %dst, %src
  %ascending = or i1 %same, %forward
  br i1 %ascending, label %f_pre, label %b_pre
f_pre:
  br label %f_loop
f_loop:
  %fi = phi i64 [ 0, %f_pre ], [ %fnext, %f_loop ]
  %fsp = getelementptr i8, ptr %src, i64 %fi
  %fbyte = load volatile i8, ptr %fsp, align 1
  %fdp = getelementptr i8, ptr %dst, i64 %fi
  store volatile i8 %fbyte, ptr %fdp, align 1
  %fnext = add i64 %fi, 1
  %fmore = icmp slt i64 %fnext, %count
  br i1 %fmore, label %f_loop, label %done
b_pre:
  %last = sub i64 %count, 1
  br label %b_loop
b_loop:
  %bi = phi i64 [ %last, %b_pre ], [ %bprev, %b_loop ]
  %bsp = getelementptr i8, ptr %src, i64 %bi
  %bbyte = load volatile i8, ptr %bsp, align 1
  %bdp = getelementptr i8, ptr %dst, i64 %bi
  store volatile i8 %bbyte, ptr %bdp, align 1
  %more_b = icmp sgt i64 %bi, 0
  %bprev = sub i64 %bi, 1
  br i1 %more_b, label %b_loop, label %done
done:
  ret ptr %dst
}

define i32 @memcmp(ptr %left, ptr %right, i64 %count) noinline optnone {
entry:
  %empty = icmp sle i64 %count, 0
  br i1 %empty, label %equal, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %same_byte ]
  %lp = getelementptr i8, ptr %left, i64 %i
  %lv = load volatile i8, ptr %lp, align 1
  %rp = getelementptr i8, ptr %right, i64 %i
  %rv = load volatile i8, ptr %rp, align 1
  %diff = icmp ne i8 %lv, %rv
  br i1 %diff, label %different, label %same_byte
same_byte:
  %next = add i64 %i, 1
  %more = icmp slt i64 %next, %count
  br i1 %more, label %loop, label %equal
different:
  %negative = icmp ult i8 %lv, %rv
  %result = select i1 %negative, i32 -1, i32 1
  ret i32 %result
equal:
  ret i32 0
}

define i32 @bcmp(ptr %left, ptr %right, i64 %count) noinline optnone {
entry:
  %empty = icmp sle i64 %count, 0
  br i1 %empty, label %equal, label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %same_byte ]
  %lp = getelementptr i8, ptr %left, i64 %i
  %lv = load volatile i8, ptr %lp, align 1
  %rp = getelementptr i8, ptr %right, i64 %i
  %rv = load volatile i8, ptr %rp, align 1
  %diff = icmp ne i8 %lv, %rv
  br i1 %diff, label %different, label %same_byte
same_byte:
  %next = add i64 %i, 1
  %more = icmp slt i64 %next, %count
  br i1 %more, label %loop, label %equal
different:
  %negative = icmp ult i8 %lv, %rv
  %result = select i1 %negative, i32 -1, i32 1
  ret i32 %result
equal:
  ret i32 0
}

define i64 @strlen(ptr %text) noinline optnone {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %loop ]
  %at = getelementptr i8, ptr %text, i64 %i
  %byte = load volatile i8, ptr %at, align 1
  %nul = icmp eq i8 %byte, 0
  %next = add i64 %i, 1
  br i1 %nul, label %done, label %loop
done:
  ret i64 %i
}

`)
}
