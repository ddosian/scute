# Scute x86-64 macOS runtime (tagged-value slice).
#
# Tagged value layout (64-bit):
#   tag 1: int, signed payload = value >> 3, 61-bit range
#   tag 2: bool, payload 0 or 1
#   tag 3: None
#   tag 4: string pointer, payload = pointer to NUL-terminated bytes
#   tag 5: float pointer, payload = pointer to an 8-byte cell holding a double
#
# Float cells come from a fixed runtime-owned pool of 65536 cells (512 KiB).
# Allocation is a bump pointer with no free operation; exhausting the pool is
# reported as an explicit MemoryError rather than corrupting memory.
#
# Float arithmetic, promotion, comparison and formatting are emitted as
# target-independent LLVM IR (scute_float_*); the assembly below only
# dispatches by tag and allocates cells.
#
# The runtime uses Darwin syscalls directly (write = 0x2000004, exit = 0x2000001) through
# syscall. No libc functions are called.

.data
.p2align 3
.globl _scute_rt_argc_value
_scute_rt_argc_value:
    .quad 0
.globl _scute_rt_argv_value
_scute_rt_argv_value:
    .quad 0

.text

.globl _start
_start:
    # Darwin's dyld entry convention passes argc in rdi and argv in rsi.
    movq %rdi, _scute_rt_argc_value(%rip)
    movq %rsi, _scute_rt_argv_value(%rip)
    # Darwin enters _start with rsp % 16 == 8. Align before calling generated
    # LLVM code, which expects the SysV rule that rsp % 16 == 8 on function
    # entry (after the call pushes the return address).
    andq $-16, %rsp
    call _main
    movl %eax, %edi
    call _scute_rt_exit

# Check that \value fits the signed 61-bit integer payload range.
.macro CHECK_RANGE value, err
    movabsq $0x0fffffffffffffff, %rcx
    cmpq %rcx, \value
    jg \err
    movabsq $0xf000000000000000, %rcx
    cmpq %rcx, \value
    jl \err
.endm

# Check a signed 61-bit integer in \value and return it tagged as an int.
.macro PACK_INT value, err
    CHECK_RANGE \value, \err
    shlq $3, \value
    orq $1, \value
    movq \value, %rax
.endm

# Multiply \left by \right and detect signed 64-bit overflow. The low 64 bits
# of the product are left in %rax.
.macro MUL_CHECK left, right, err
    movq \left, %rax
    imulq \right
    movq %rax, %rcx
    sarq $63, %rcx
    cmpq %rdx, %rcx
    jne \err
.endm

# Return \value (0 or 1) tagged as a bool.
.macro PACK_BOOL value
    shlq $3, \value
    orq $2, \value
    movq \value, %rax
.endm

# ---------------------------------------------------------------------------
# void _scute_rt_exit(int status)
# ---------------------------------------------------------------------------
.globl _scute_rt_exit
_scute_rt_exit:
    movl $0x2000001, %eax
    syscall
    hlt

# ---------------------------------------------------------------------------
# long _scute_rt_time_us(void)
# Wall-clock microseconds since the Unix epoch through gettimeofday.
# ---------------------------------------------------------------------------
.globl _scute_rt_time_us
_scute_rt_time_us:
    subq $24, %rsp
    movq %rsp, %rdi
    xorl %esi, %esi
    movl $0x2000074, %eax
    syscall
    jc .Ltime_failed
    movq (%rsp), %rax
    movl 8(%rsp), %ecx
    movl $1000000, %edx
    imulq %rdx, %rax
    addq %rcx, %rax
    addq $24, %rsp
    ret
.Ltime_failed:
    addq $24, %rsp
    xorl %eax, %eax
    ret

# ---------------------------------------------------------------------------
# long _scute_rt_time_ns(void)
# Wall-clock nanoseconds since the Unix epoch through gettimeofday.
# Darwin has microsecond resolution through this syscall; the low three
# decimal digits are always zero. scute_rt_monotonic_ns shares the wall clock
# on Darwin (documented divergence).
# ---------------------------------------------------------------------------
.globl _scute_rt_time_ns
_scute_rt_time_ns:
    subq $24, %rsp
    movq %rsp, %rdi
    xorl %esi, %esi
    movl $0x2000074, %eax
    syscall
    jc .Ltime_ns_failed
    movq (%rsp), %rax
    movl 8(%rsp), %ecx
    movq $1000000000, %rdx
    imulq %rdx, %rax
    imulq $1000, %rcx, %rcx
    addq %rcx, %rax
    addq $24, %rsp
    ret
.Ltime_ns_failed:
    addq $24, %rsp
    xorl %eax, %eax
    ret

.globl _scute_rt_monotonic_ns
_scute_rt_monotonic_ns:
    jmp _scute_rt_time_ns

# ---------------------------------------------------------------------------
# void _scute_rt_sleep_ns(long nanos)
# Sleeps through select(0, NULL, NULL, NULL, &timeval).
# ---------------------------------------------------------------------------
.globl _scute_rt_sleep_ns
_scute_rt_sleep_ns:
    cmpq $0, %rdi
    jle .Lsleep_ns_done
    movq %rdi, %rax
    xorl %edx, %edx
    movq $1000000000, %rcx
    divq %rcx
    subq $24, %rsp
    movq %rax, (%rsp)
    movq %rdx, %rax
    xorl %edx, %edx
    movl $1000, %ecx
    divq %rcx
    movq %rax, 8(%rsp)
    xorl %edi, %edi
    xorl %esi, %esi
    xorl %edx, %edx
    xorl %r10d, %r10d
    movq %rsp, %r8
    movl $0x200005d, %eax
    syscall
    addq $24, %rsp
.Lsleep_ns_done:
    ret

# ---------------------------------------------------------------------------
# void* _scute_rt_map(size_t bytes)
# Requests a fresh anonymous read/write mapping through mmap. Returns null on
# failure; the allocator reports that as MemoryError.
# ---------------------------------------------------------------------------
.globl _scute_rt_map
_scute_rt_map:
    movq %rdi, %rsi
    xorl %edi, %edi
    movl $3, %edx
    movl $0x1002, %r10d
    movq $-1, %r8
    xorl %r9d, %r9d
    movl $0x20000C5, %eax
    syscall
    jc .Lmap_failed
    ret
.Lmap_failed:
    xorl %eax, %eax
    ret

# ---------------------------------------------------------------------------
# void _scute_rt_error(const char* message)
# Writes a traceback header, the message (if non-null), and a newline to
# stderr, then exits with status 1. Never returns.
# ---------------------------------------------------------------------------
.globl _scute_rt_error
_scute_rt_error:
    pushq %rbx
    movq %rdi, %rbx

    movl $0x2000004, %eax
    movl $2, %edi
    leaq .Lerr_traceback(%rip), %rsi
    movl $35, %edx
    syscall

    testq %rbx, %rbx
    je .Lerr_newline
    movq %rbx, %rsi
    xorl %ecx, %ecx
.Lerr_length:
    cmpb $0, (%rsi,%rcx)
    je .Lerr_length_done
    incq %rcx
    jmp .Lerr_length
.Lerr_length_done:
    movq %rcx, %rdx
    movl $0x2000004, %eax
    movl $2, %edi
    syscall

.Lerr_newline:
    movl $0x2000004, %eax
    movl $2, %edi
    leaq .Lnewline(%rip), %rsi
    movl $1, %edx
    syscall

    movl $1, %edi
    movl $0x2000001, %eax
    syscall
    hlt

# ---------------------------------------------------------------------------
# void _scute_rt_uncaught(const char* text)
# Writes text (if non-null) and a newline to stderr, then exits with status 1.
# Explicit `raise` reports through this entry; scute_rt_error stays the
# internal diagnostics path and never renders a raised exception value.
# ---------------------------------------------------------------------------
.globl _scute_rt_uncaught
_scute_rt_uncaught:
    pushq %rbx
    movq %rdi, %rbx
    testq %rbx, %rbx
    je .Luncaught_newline
    movq %rbx, %rsi
    xorl %ecx, %ecx
.Luncaught_length:
    cmpb $0, (%rsi,%rcx)
    je .Luncaught_write
    incq %rcx
    jmp .Luncaught_length
.Luncaught_write:
    movq %rcx, %rdx
    movl $0x2000004, %eax
    movl $2, %edi
    syscall

.Luncaught_newline:
    movl $0x2000004, %eax
    movl $2, %edi
    leaq .Lnewline(%rip), %rsi
    movl $1, %edx
    syscall

    movl $1, %edi
    movl $0x2000001, %eax
    syscall
    hlt

# ---------------------------------------------------------------------------
# int _scute_rt_truth(tagged value)
# Returns raw 0 or 1.
# ---------------------------------------------------------------------------
.globl _scute_rt_truth
_scute_rt_truth:
    movq %rdi, %rax
    andq $7, %rax
    cmpq $3, %rax
    je .Ltruth_none
    cmpq $1, %rax
    je .Ltruth_number
    cmpq $2, %rax
    je .Ltruth_number
    cmpq $4, %rax
    je .Ltruth_string
    cmpq $5, %rax
    je .Ltruth_float
    leaq .Lerr_bad_value(%rip), %rdi
    jmp _scute_rt_error

.Ltruth_none:
    xorl %eax, %eax
    ret

.Ltruth_number:
    sarq $3, %rdi
    testq %rdi, %rdi
    setne %al
    movzbl %al, %eax
    ret

# A float is falsy exactly when its bit pattern is +/-0.0; NaN stays truthy.
.Ltruth_float:
    andq $-8, %rdi
    movq (%rdi), %rax
    addq %rax, %rax
    setne %al
    movzbl %al, %eax
    ret

.Ltruth_string:
    shrq $3, %rdi
    shlq $3, %rdi
    cmpb $0, (%rdi)
    setne %al
    movzbl %al, %eax
    ret

# ---------------------------------------------------------------------------
# const char* _scute_rt_str(tagged value)
# Returns a pointer to static storage for bool/None/strings and to a global
# scratch buffer for integers. The scratch buffer is invalidated by the next
# int conversion.
# ---------------------------------------------------------------------------
.globl _scute_rt_str
_scute_rt_str:
    movq %rdi, %rax
    andq $7, %rax
    cmpq $1, %rax
    je .Lstr_integer
    cmpq $2, %rax
    je .Lstr_boolean
    cmpq $3, %rax
    je .Lstr_none
    cmpq $4, %rax
    je .Lstr_pointer
    cmpq $5, %rax
    je .Lstr_float
    leaq .Lerr_bad_value(%rip), %rdi
    jmp _scute_rt_error

.Lstr_pointer:
    shrq $3, %rdi
    shlq $3, %rdi
    movq %rdi, %rax
    ret

# Tail-call the shared IR formatter with the raw IEEE-754 bits.
.Lstr_float:
    andq $-8, %rdi
    movq (%rdi), %rdi
    jmp _scute_float_repr

.Lstr_boolean:
    sarq $3, %rdi
    testq %rdi, %rdi
    je .Lstr_false
    leaq .Lstr_true(%rip), %rax
    ret
.Lstr_false:
    leaq .Lstr_false_text(%rip), %rax
    ret

.Lstr_none:
    leaq .Lstr_none_text(%rip), %rax
    ret

.Lstr_integer:
    sarq $3, %rdi
    leaq .Lscratch(%rip), %rsi
    leaq 31(%rsi), %rcx
    movb $0, (%rcx)
    xorl %r8d, %r8d
    movq %rdi, %rax
    testq %rax, %rax
    jns .Lstr_int_loop
    movl $1, %r8d
    negq %rax
.Lstr_int_loop:
    movl $10, %r9d
    xorl %edx, %edx
    divq %r9
    addl $48, %edx
    decq %rcx
    movb %dl, (%rcx)
    testq %rax, %rax
    jne .Lstr_int_loop
    testl %r8d, %r8d
    je .Lstr_int_done
    decq %rcx
    movb $45, (%rcx)
.Lstr_int_done:
    movq %rcx, %rax
    ret

# ---------------------------------------------------------------------------
# void _scute_rt_print(tagged value)
# Prints the value followed by a newline to stdout.
# ---------------------------------------------------------------------------
.globl _scute_rt_print
_scute_rt_print:
    subq $8, %rsp
    call _scute_rt_str
    addq $8, %rsp
    movq %rax, %rsi
    xorl %ecx, %ecx
.Lprint_length:
    cmpb $0, (%rsi,%rcx)
    je .Lprint_write
    incq %rcx
    jmp .Lprint_length
.Lprint_write:
    movq %rcx, %rdx
    movl $0x2000004, %eax
    movl $1, %edi
    syscall

    movl $0x2000004, %eax
    movl $1, %edi
    leaq .Lnewline(%rip), %rsi
    movl $1, %edx
    syscall
    ret

// ---------------------------------------------------------------------------
// void _scute_rt_write_raw(const char* text)
// Writes a NUL-terminated byte string to stdout with no trailing newline.
// ---------------------------------------------------------------------------
.globl _scute_rt_write_raw
_scute_rt_write_raw:
    movq %rdi, %rsi
    xorl %ecx, %ecx
.Lraw_length:
    cmpb $0, (%rsi,%rcx)
    je .Lraw_write
    incq %rcx
    jmp .Lraw_length
.Lraw_write:
    movq %rcx, %rdx
    movl $0x2000004, %eax
    movl $1, %edi
    syscall
    ret

# ---------------------------------------------------------------------------
# tagged _scute_rt_unary(int op, tagged value)
# ops: 0 invert, 1 not, 2 uadd, 3 usub
# ---------------------------------------------------------------------------
.globl _scute_rt_unary
_scute_rt_unary:
    cmpq $0, %rdi
    je .Lunary_invert
    cmpq $1, %rdi
    je .Lunary_not
    cmpq $2, %rdi
    je .Lunary_uadd
    cmpq $3, %rdi
    je .Lunary_usub
    jmp .Lunary_unknown

.Lunary_invert:
    movq %rsi, %rax
    andq $7, %rax
    cmpq $1, %rax
    je .Lunary_invert_int
    cmpq $2, %rax
    je .Lunary_invert_int
    jmp .Lunary_type_error
.Lunary_invert_int:
    sarq $3, %rsi
    notq %rsi
    PACK_INT %rsi, .Lunary_overflow
    ret

.Lunary_not:
    movq %rsi, %rdi
    subq $8, %rsp
    call _scute_rt_truth
    addq $8, %rsp
    xorl $1, %eax
    PACK_BOOL %rax
    ret

.Lunary_uadd:
    movq %rsi, %rax
    andq $7, %rax
    cmpq $1, %rax
    je .Lunary_uadd_int
    cmpq $2, %rax
    je .Lunary_uadd_bool
    cmpq $5, %rax
    je .Lunary_uadd_float
    jmp .Lunary_type_error
.Lunary_uadd_int:
    movq %rsi, %rax
    ret
.Lunary_uadd_bool:
    sarq $3, %rsi
    PACK_INT %rsi, .Lunary_overflow
    ret
.Lunary_uadd_float:
    movq %rsi, %rax
    ret

.Lunary_usub:
    movq %rsi, %rax
    andq $7, %rax
    cmpq $1, %rax
    je .Lunary_usub_value
    cmpq $2, %rax
    je .Lunary_usub_value
    cmpq $5, %rax
    je .Lunary_usub_float
    jmp .Lunary_type_error
.Lunary_usub_value:
    sarq $3, %rsi
    negq %rsi
    PACK_INT %rsi, .Lunary_overflow
    ret
.Lunary_usub_float:
    andq $-8, %rsi
    movq (%rsi), %rdi
    movabsq $0x8000000000000000, %rax
    xorq %rax, %rdi
    jmp _scute_rt_float_from_bits

.Lunary_type_error:
    leaq .Lerr_unary_type(%rip), %rdi
    jmp _scute_rt_error
.Lunary_unknown:
    leaq .Lerr_unary_unknown(%rip), %rdi
    jmp _scute_rt_error
.Lunary_overflow:
    leaq .Lerr_overflow(%rip), %rdi
    jmp _scute_rt_error

# ---------------------------------------------------------------------------
# tagged _scute_rt_binary(int op, tagged left, tagged right)
# ops: 0 add, 1 sub, 2 mul, 4 div, 5 mod, 6 pow,
#      7 lshift, 8 rshift, 9 or, 10 xor, 11 and, 12 floordiv
# ---------------------------------------------------------------------------
.globl _scute_rt_binary
_scute_rt_binary:
    # Route float operands (and true division, which always promotes to
    # float) to the shared IR implementation before touching the arguments.
    movq %rsi, %rax
    andq $7, %rax
    cmpq $5, %rax
    je .Lbinary_float_check
    movq %rdx, %rax
    andq $7, %rax
    cmpq $5, %rax
    je .Lbinary_float_check
    cmpq $4, %rdi
    je .Lbinary_float_check
    cmpq $6, %rdi
    jne .Lbinary_int_entry
    movq %rdx, %rax
    andq $7, %rax
    subq $1, %rax
    cmpq $1, %rax
    ja .Lbinary_int_entry
    movq %rdx, %rax
    sarq $3, %rax
    testq %rax, %rax
    jns .Lbinary_int_entry
    jmp .Lbinary_float

.Lbinary_float_check:
    cmpq $0, %rdi
    je .Lbinary_float
    cmpq $1, %rdi
    je .Lbinary_float
    cmpq $2, %rdi
    je .Lbinary_float
    cmpq $4, %rdi
    je .Lbinary_float
    cmpq $5, %rdi
    je .Lbinary_float
    cmpq $6, %rdi
    je .Lbinary_float
    cmpq $12, %rdi
    je .Lbinary_float
    jmp .Lbinary_int_entry
.Lbinary_float:
    jmp _scute_float_binary

.Lbinary_int_entry:
    movq %rdi, %r8

    cmpq $3, %r8
    je .Lbinary_matmult

    movq %rsi, %rax
    andq $7, %rax
    subq $1, %rax
    cmpq $1, %rax
    ja .Lbinary_type_error
    movq %rdx, %rax
    andq $7, %rax
    subq $1, %rax
    cmpq $1, %rax
    ja .Lbinary_type_error
    sarq $3, %rsi
    sarq $3, %rdx

    cmpq $0, %r8
    je .Lbinary_add
    cmpq $1, %r8
    je .Lbinary_sub
    cmpq $2, %r8
    je .Lbinary_mul
    cmpq $4, %r8
    je .Lbinary_true_div
    cmpq $5, %r8
    je .Lbinary_mod
    cmpq $6, %r8
    je .Lbinary_pow
    cmpq $7, %r8
    je .Lbinary_lshift
    cmpq $8, %r8
    je .Lbinary_rshift
    cmpq $9, %r8
    je .Lbinary_bitor
    cmpq $10, %r8
    je .Lbinary_bitxor
    cmpq $11, %r8
    je .Lbinary_bitand
    cmpq $12, %r8
    je .Lbinary_floordiv
    jmp .Lbinary_unknown

.Lbinary_add:
    movq %rsi, %rax
    addq %rdx, %rax
    PACK_INT %rax, .Lbinary_overflow
    ret

.Lbinary_sub:
    movq %rsi, %rax
    subq %rdx, %rax
    PACK_INT %rax, .Lbinary_overflow
    ret

.Lbinary_mul:
    MUL_CHECK %rsi, %rdx, .Lbinary_overflow
    PACK_INT %rax, .Lbinary_overflow
    ret

.Lbinary_mod:
    testq %rdx, %rdx
    je .Lbinary_zero
    movq %rdx, %r9
    movq %rsi, %rax
    cqto
    idivq %r9
    movq %rdx, %rax
    testq %rax, %rax
    je .Lbinary_mod_pack
    movq %rax, %rcx
    xorq %r9, %rcx
    jns .Lbinary_mod_pack
    addq %r9, %rax
.Lbinary_mod_pack:
    PACK_INT %rax, .Lbinary_overflow
    ret

.Lbinary_floordiv:
    testq %rdx, %rdx
    je .Lbinary_zero
    movq %rdx, %r9
    movq %rsi, %rax
    cqto
    idivq %r9
    movq %rdx, %rcx
    testq %rcx, %rcx
    je .Lbinary_fdiv_pack
    xorq %r9, %rcx
    jns .Lbinary_fdiv_pack
    decq %rax
.Lbinary_fdiv_pack:
    PACK_INT %rax, .Lbinary_overflow
    ret

.Lbinary_pow:
    testq %rdx, %rdx
    js .Lbinary_negative_power
    movq %rdx, %r9
    movq $1, %r10
.Lbinary_pow_loop:
    testq %r9, %r9
    je .Lbinary_pow_done
    testq $1, %r9
    je .Lbinary_pow_skip
    MUL_CHECK %r10, %rsi, .Lbinary_overflow
    CHECK_RANGE %rax, .Lbinary_overflow
    movq %rax, %r10
.Lbinary_pow_skip:
    shrq $1, %r9
    je .Lbinary_pow_done
    MUL_CHECK %rsi, %rsi, .Lbinary_overflow
    CHECK_RANGE %rax, .Lbinary_overflow
    movq %rax, %rsi
    jmp .Lbinary_pow_loop
.Lbinary_pow_done:
    PACK_INT %r10, .Lbinary_overflow
    ret

.Lbinary_lshift:
    testq %rdx, %rdx
    js .Lbinary_negative_shift
    testq %rsi, %rsi
    je .Lbinary_lshift_zero
    cmpq $63, %rdx
    jge .Lbinary_overflow
    movq $1, %rax
    movq %rdx, %rcx
    shlq %cl, %rax
    imulq %rsi
    movq %rax, %rcx
    sarq $63, %rcx
    cmpq %rdx, %rcx
    jne .Lbinary_overflow
    PACK_INT %rax, .Lbinary_overflow
    ret
.Lbinary_lshift_zero:
    movq $1, %rax
    ret

.Lbinary_rshift:
    testq %rdx, %rdx
    js .Lbinary_negative_shift
    cmpq $63, %rdx
    jge .Lbinary_rshift_large
    movq %rdx, %rcx
    sarq %cl, %rsi
    PACK_INT %rsi, .Lbinary_overflow
    ret
.Lbinary_rshift_large:
    testq %rsi, %rsi
    js .Lbinary_rshift_negative
    movq $1, %rax
    ret
.Lbinary_rshift_negative:
    movq $-7, %rax
    ret

.Lbinary_bitor:
    orq %rdx, %rsi
    PACK_INT %rsi, .Lbinary_overflow
    ret

.Lbinary_bitxor:
    xorq %rdx, %rsi
    PACK_INT %rsi, .Lbinary_overflow
    ret

.Lbinary_bitand:
    andq %rdx, %rsi
    PACK_INT %rsi, .Lbinary_overflow
    ret

.Lbinary_matmult:
    leaq .Lerr_matmult(%rip), %rdi
    jmp _scute_rt_error
.Lbinary_true_div:
    leaq .Lerr_true_div(%rip), %rdi
    jmp _scute_rt_error
.Lbinary_zero:
    leaq .Lerr_zero_div(%rip), %rdi
    jmp _scute_rt_error
.Lbinary_negative_shift:
    leaq .Lerr_negative_shift(%rip), %rdi
    jmp _scute_rt_error
.Lbinary_negative_power:
    leaq .Lerr_negative_power(%rip), %rdi
    jmp _scute_rt_error
.Lbinary_type_error:
    leaq .Lerr_binary_type(%rip), %rdi
    jmp _scute_rt_error
.Lbinary_unknown:
    leaq .Lerr_binary_unknown(%rip), %rdi
    jmp _scute_rt_error
.Lbinary_overflow:
    leaq .Lerr_overflow(%rip), %rdi
    jmp _scute_rt_error

# ---------------------------------------------------------------------------
# tagged _scute_rt_compare(int op, tagged left, tagged right)
# ops: 0 eq, 1 ne, 2 lt, 3 le, 4 gt, 5 ge, 6 is, 7 isnot
# ---------------------------------------------------------------------------
.globl _scute_rt_compare
_scute_rt_compare:
    # Equality and ordering against a float use numeric promotion; identity
    # (is/isnot) and membership keep the object-level paths below.
    movq %rsi, %rax
    andq $7, %rax
    cmpq $5, %rax
    je .Lcompare_float_check
    movq %rdx, %rax
    andq $7, %rax
    cmpq $5, %rax
    je .Lcompare_float_check
    jmp .Lcompare_int_entry
.Lcompare_float_check:
    cmpq $5, %rdi
    ja .Lcompare_int_entry
    jmp _scute_float_compare

.Lcompare_int_entry:
    movq %rdi, %r8
    movq %rsi, %r9
    andq $7, %r9
    movq %rdx, %r10
    andq $7, %r10

    cmpq $8, %r8
    je .Lcompare_membership
    cmpq $9, %r8
    je .Lcompare_membership
    cmpq $0, %r8
    je .Lcompare_eq
    cmpq $1, %r8
    je .Lcompare_eq
    cmpq $6, %r8
    je .Lcompare_is
    cmpq $7, %r8
    je .Lcompare_is
    cmpq $2, %r8
    je .Lcompare_order
    cmpq $3, %r8
    je .Lcompare_order
    cmpq $4, %r8
    je .Lcompare_order
    cmpq $5, %r8
    je .Lcompare_order
    jmp .Lcompare_unknown

.Lcompare_is:
    cmpq %rdx, %rsi
    sete %al
    movzbl %al, %eax
    cmpq $7, %r8
    jne .Lcompare_is_pack
    xorl $1, %eax
.Lcompare_is_pack:
    PACK_BOOL %rax
    ret

.Lcompare_eq:
    cmpq $4, %r9
    jne .Lcompare_eq_not_string
    cmpq $4, %r10
    jne .Lcompare_eq_false
    movq %rsi, %r11
    shrq $3, %r11
    shlq $3, %r11
    movq %rdx, %rdi
    shrq $3, %rdi
    shlq $3, %rdi
.Lcompare_string_eq_loop:
    movzbl (%r11), %eax
    movzbl (%rdi), %ecx
    incq %r11
    incq %rdi
    cmpl %ecx, %eax
    jne .Lcompare_eq_false
    testl %eax, %eax
    jne .Lcompare_string_eq_loop
    movl $1, %eax
    jmp .Lcompare_eq_finish

.Lcompare_eq_not_string:
    cmpq $3, %r9
    je .Lcompare_eq_none
    cmpq $3, %r10
    je .Lcompare_eq_false
    movq %r9, %rax
    subq $1, %rax
    cmpq $1, %rax
    ja .Lcompare_eq_false
    movq %r10, %rax
    subq $1, %rax
    cmpq $1, %rax
    ja .Lcompare_eq_false
    sarq $3, %rsi
    sarq $3, %rdx
    cmpq %rdx, %rsi
    sete %al
    movzbl %al, %eax
    jmp .Lcompare_eq_finish

.Lcompare_eq_none:
    cmpq $3, %r10
    sete %al
    movzbl %al, %eax
    jmp .Lcompare_eq_finish

.Lcompare_eq_false:
    xorl %eax, %eax
.Lcompare_eq_finish:
    cmpq $1, %r8
    jne .Lcompare_eq_pack
    xorl $1, %eax
.Lcompare_eq_pack:
    PACK_BOOL %rax
    ret

.Lcompare_order:
    cmpq $4, %r9
    jne .Lcompare_order_not_string
    cmpq $4, %r10
    jne .Lcompare_order_type_error
    movq %rsi, %r11
    shrq $3, %r11
    shlq $3, %r11
    movq %rdx, %rdi
    shrq $3, %rdi
    shlq $3, %rdi
.Lcompare_string_order_loop:
    movzbl (%r11), %eax
    movzbl (%rdi), %ecx
    incq %r11
    incq %rdi
    cmpl %ecx, %eax
    jb .Lcompare_less
    ja .Lcompare_greater
    testl %eax, %eax
    jne .Lcompare_string_order_loop
    jmp .Lcompare_equal

.Lcompare_order_not_string:
    movq %r9, %rax
    subq $1, %rax
    cmpq $1, %rax
    ja .Lcompare_order_type_error
    movq %r10, %rax
    subq $1, %rax
    cmpq $1, %rax
    ja .Lcompare_order_type_error
    sarq $3, %rsi
    sarq $3, %rdx
    cmpq %rdx, %rsi
    jl .Lcompare_less
    jg .Lcompare_greater
    jmp .Lcompare_equal

.Lcompare_less:
    cmpq $2, %r8
    je .Lcompare_true
    cmpq $3, %r8
    je .Lcompare_true
    jmp .Lcompare_false

.Lcompare_equal:
    cmpq $3, %r8
    je .Lcompare_true
    cmpq $5, %r8
    je .Lcompare_true
    jmp .Lcompare_false

.Lcompare_greater:
    cmpq $4, %r8
    je .Lcompare_true
    cmpq $5, %r8
    je .Lcompare_true
    jmp .Lcompare_false

.Lcompare_true:
    movq $10, %rax
    ret
.Lcompare_false:
    movq $2, %rax
    ret

.Lcompare_membership:
    leaq .Lerr_membership(%rip), %rdi
    jmp _scute_rt_error
.Lcompare_order_type_error:
    leaq .Lerr_unorderable(%rip), %rdi
    jmp _scute_rt_error
.Lcompare_unknown:
    leaq .Lerr_compare_unknown(%rip), %rdi
    jmp _scute_rt_error

# ---------------------------------------------------------------------------
# tagged _scute_rt_float_from_bits(int64 bits)
# Allocates an 8-byte cell from the fixed float pool, stores the IEEE-754 bit
# pattern, and returns a tag-5 value. Failure is explicit and fatal.
# ---------------------------------------------------------------------------
.globl _scute_rt_float_from_bits
_scute_rt_float_from_bits:
    movq Lfloat_pool_next(%rip), %rax
    cmpq $524288, %rax
    jae .Lfloat_pool_full
    leaq 8(%rax), %rcx
    movq %rcx, Lfloat_pool_next(%rip)
    leaq Lfloat_pool(%rip), %rcx
    addq %rax, %rcx
    movq %rdi, (%rcx)
    addq $5, %rcx
    movq %rcx, %rax
    ret
.Lfloat_pool_full:
    leaq .Lerr_float_pool(%rip), %rdi
    jmp _scute_rt_error

# ---------------------------------------------------------------------------
# Read-only data
# ---------------------------------------------------------------------------
.section __TEXT,__cstring,cstring_literals
.p2align 3
.Lnewline:
    .asciz "\n"
.Lstr_true:
    .asciz "True"
.Lstr_false_text:
    .asciz "False"
.Lstr_none_text:
    .asciz "None"
.Lerr_traceback:
    .asciz "Traceback (most recent call last):\n"
.Lerr_bad_value:
    .asciz "TypeError: unsupported value"
.Lerr_overflow:
    .asciz "integer overflow"
.Lerr_unary_type:
    .asciz "TypeError: bad operand type for unary operator"
.Lerr_unary_unknown:
    .asciz "TypeError: unsupported unary operator"
.Lerr_binary_type:
    .asciz "TypeError: unsupported operand type(s) for arithmetic"
.Lerr_matmult:
    .asciz "TypeError: matrix multiplication is not supported"
.Lerr_true_div:
    .asciz "TypeError: true division requires floats, which are not supported"
.Lerr_zero_div:
    .asciz "ZeroDivisionError: division by zero"
.Lerr_negative_shift:
    .asciz "ValueError: negative shift count"
.Lerr_negative_power:
    .asciz "OverflowError: negative exponent requires float support"
.Lerr_binary_unknown:
    .asciz "TypeError: unsupported binary operator"
.Lerr_membership:
    .asciz "TypeError: membership testing is not supported"
.Lerr_unorderable:
    .asciz "TypeError: unorderable types"
.Lerr_compare_unknown:
    .asciz "TypeError: unsupported comparison operator"
.Lerr_float_pool:
    .asciz "MemoryError: float allocation pool exhausted (65536 cells)"

# ---------------------------------------------------------------------------
# Scratch storage for integer-to-decimal conversion.
# ---------------------------------------------------------------------------
.section __DATA,__bss
.p2align 3
.Lscratch:
    .skip 32

# ---------------------------------------------------------------------------
# Fixed float pool: 65536 cells of 8 bytes plus the bump offset.
# ---------------------------------------------------------------------------
.p2align 3
Lfloat_pool:
    .skip 524288
.p2align 3
Lfloat_pool_next:
    .skip 8

