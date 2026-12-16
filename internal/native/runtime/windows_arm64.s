// Scute ARM64 Windows runtime (tagged-value slice).
//
// Tagged value layout (64-bit):
//   tag 1: int, signed payload = value >> 3, 61-bit range
//   tag 2: bool, payload 0 or 1
//   tag 3: None
//   tag 4: string pointer, payload = pointer to NUL-terminated bytes
//   tag 5: float pointer, payload = pointer to an 8-byte cell holding a double
//
// A string pointer must be 8-byte aligned, because the tag occupies its low
// three bits; the emitter declares string data with `align 8`.
//
// Float cells come from a fixed runtime-owned pool of 65536 cells (512 KiB).
// Exhaustion is reported as an explicit MemoryError. Float arithmetic,
// promotion, comparison and formatting are emitted as target-independent LLVM
// IR (scute_float_*); the assembly below only dispatches by tag and allocates.
//
// The runtime calls the Windows kernel32 API directly (GetStdHandle, WriteFile,
// ExitProcess). It does not call the C runtime, printf, malloc or strlen.
//
// Windows ARM64 ABI reminders:
//   - integer arguments arrive in x0-x7; results return in x0
//   - sp is always 16-byte aligned; there is no red zone
//   - x19-x28, x29 (fp) and x30 (lr) are nonvolatile; x18 is reserved
//
// Static storage is addressed with `adrp` plus a `:lo12:` page offset, the
// PE/COFF form (not the Mach-O @PAGE/@PAGEOFF form). Only x9-x17 are used as
// scratch, so no linker veneer can clobber state the runtime relies on.
//
// Symbol names are undecorated (COFF, no leading underscore). kernel32.lib is
// passed on the driver's link line, so the imports are plain external symbols
// and no .drectve section is needed.

.text

.extern main
.extern GetStdHandle
.extern WriteFile
.extern ExitProcess
.extern VirtualAlloc
.extern GetSystemTimeAsFileTime
.extern GetCommandLineA
.extern GetTickCount64
.extern Sleep

// Check that \value fits the signed 61-bit integer payload range.
.macro CHECK_RANGE value, err
    mov x13, #1
    lsl x13, x13, #60
    sub x14, x13, #1
    neg x15, x13
    cmp \value, x15
    b.lt \err
    cmp \value, x14
    b.gt \err
.endm

// Check a signed 61-bit integer in \value and return it tagged as an int.
.macro PACK_INT value, err
    CHECK_RANGE \value, \err
    lsl x0, \value, #3
    orr x0, x0, #1
.endm

// Multiply \left by \right into \out and detect signed 64-bit overflow.
// Clobbers x4 and x5.
.macro MUL_CHECK left, right, out, err
    mul \out, \left, \right
    smulh x4, \left, \right
    asr x5, \out, #63
    cmp x4, x5
    b.ne \err
.endm

// Return \value (0 or 1) tagged as a bool.
.macro PACK_BOOL value
    lsl x0, \value, #3
    orr x0, x0, #2
.endm

// ---------------------------------------------------------------------------
// long scute_rt_time_us(void)
// Wall-clock microseconds since the Unix epoch through GetSystemTimeAsFileTime.
// ---------------------------------------------------------------------------
.globl scute_rt_time_us
.p2align 2
scute_rt_time_us:
    sub sp, sp, #16
    mov x0, sp
    bl GetSystemTimeAsFileTime
    ldr x0, [sp]
    movz x1, #0x8000
    movk x1, #0xD53E, lsl #16
    movk x1, #0xB1DE, lsl #32
    movk x1, #0x019D, lsl #48
    sub x0, x0, x1
    mov x2, #10
    udiv x0, x0, x2
    add sp, sp, #16
    ret

// ---------------------------------------------------------------------------
// long scute_rt_time_ns(void)
// Wall-clock nanoseconds since the Unix epoch through GetSystemTimeAsFileTime.
// ---------------------------------------------------------------------------
.globl scute_rt_time_ns
.p2align 2
scute_rt_time_ns:
    stp x29, x30, [sp, #-32]!
    mov x29, sp
    sub sp, sp, #16
    mov x0, sp
    bl GetSystemTimeAsFileTime
    ldr x0, [sp]
    movz x1, #0x8000
    movk x1, #0xD53E, lsl #16
    movk x1, #0xB1DE, lsl #32
    movk x1, #0x019D, lsl #48
    sub x0, x0, x1
    mov x2, #100
    mul x0, x0, x2
    add sp, sp, #16
    ldp x29, x30, [sp], #32
    ret

// ---------------------------------------------------------------------------
// long scute_rt_monotonic_ns(void)
// Monotonic milliseconds from GetTickCount64 scaled to nanoseconds.
// ---------------------------------------------------------------------------
.globl scute_rt_monotonic_ns
.p2align 2
scute_rt_monotonic_ns:
    stp x29, x30, [sp, #-16]!
    mov x29, sp
    bl GetTickCount64
    movz x1, #0x4240
    movk x1, #0x000F, lsl #16
    mul x0, x0, x1
    ldp x29, x30, [sp], #16
    ret

// ---------------------------------------------------------------------------
// void scute_rt_sleep_ns(long nanos)
// Sleeps by rounding nanoseconds up to milliseconds and calling Sleep.
// ---------------------------------------------------------------------------
.globl scute_rt_sleep_ns
.p2align 2
scute_rt_sleep_ns:
    cmp x0, #0
    b.le Lsleep_ns_done
    stp x29, x30, [sp, #-16]!
    mov x29, sp
    movz x3, #0x423F
    movk x3, #0x000F, lsl #16
    add x1, x0, x3
    movz x2, #0x4240
    movk x2, #0x000F, lsl #16
    udiv x0, x1, x2
    bl Sleep
    ldp x29, x30, [sp], #16
Lsleep_ns_done:
    ret

// ---------------------------------------------------------------------------
// const char* scute_rt_command_line(void)
// ---------------------------------------------------------------------------
.globl scute_rt_command_line
.p2align 2
scute_rt_command_line:
    stp x29, x30, [sp, #-16]!
    mov x29, sp
    bl GetCommandLineA
    ldp x29, x30, [sp], #16
    ret

// ---------------------------------------------------------------------------
// Internal: rt_write_string
// x0 = handle, x1 = NUL-terminated text. Writes synchronously through
// WriteFile; the byte count lands in a static scratch DWORD.
// ---------------------------------------------------------------------------
rt_write_string:
    stp x29, x30, [sp, #-32]!
    mov x29, sp
    str x19, [sp, #16]
    mov x19, x0                       // handle
    mov x9, x1                        // text
    mov x2, #0
.Lws_length:
    ldrb w3, [x9, x2]
    cbz w3, .Lws_write
    add x2, x2, #1
    b .Lws_length
.Lws_write:
    mov x0, x19                       // hFile
    mov x1, x9                        // lpBuffer
    adrp x3, Lbytes_written
    add x3, x3, :lo12:Lbytes_written  // lpNumberOfBytesWritten
    mov x4, #0                        // lpOverlapped = NULL
    bl WriteFile
    ldr x19, [sp, #16]
    ldp x29, x30, [sp], #32
    ret

// ---------------------------------------------------------------------------
// Entry point: scute_start
// Call the LLVM generated main and pass its status to scute_rt_exit, which
// never returns. main takes no parameters in the emitted module; the argument
// registers are zeroed so inspection in a debugger is deterministic.
// ---------------------------------------------------------------------------
.globl scute_start
.def scute_start
.scl 2
.type 32
.endef
.p2align 2
scute_start:
    stp x29, x30, [sp, #-16]!
    mov x29, sp
    mov x0, #0                        // argc = 0
    mov x1, #0                        // argv = NULL
    mov x2, #0                        // envp = NULL
    bl main
    bl scute_rt_exit                  // x0 already holds main's status
    brk #0

// ---------------------------------------------------------------------------
// Stack probe used by MSVC-style code generation for large or dynamic stack
// allocations. x15 holds the frame size in 16-byte units; the caller subtracts
// the same size from sp after this returns. Touch each page and clobber only
// x16/x17.
// ---------------------------------------------------------------------------
.globl __chkstk
.def __chkstk
.scl 2
.type 32
.endef
.p2align 2
__chkstk:
    lsl x16, x15, #4
    mov x17, sp
.Lchkstk_loop:
    sub x17, x17, #4096
    subs x16, x16, #4096
    ldr xzr, [x17]
    b.gt .Lchkstk_loop
    ret

// ---------------------------------------------------------------------------
// void scute_rt_exit(int status)
// status in w0. Never returns.
// ---------------------------------------------------------------------------
.globl scute_rt_exit
.def scute_rt_exit
.scl 2
.type 32
.endef
.p2align 2
scute_rt_exit:
    bl ExitProcess
    brk #0

// ---------------------------------------------------------------------------
// void* scute_rt_map(size_t bytes)
// Commits a fresh read/write region through VirtualAlloc. Returns null on
// failure; the allocator reports that as MemoryError.
// ---------------------------------------------------------------------------
.globl scute_rt_map
.def scute_rt_map
.scl 2
.type 32
.endef
.p2align 2
scute_rt_map:
    stp x29, x30, [sp, #-32]!
    mov x29, sp
    mov x1, x0                        // dwSize
    mov x0, #0                        // lpAddress = NULL
    mov x2, #0x3000                   // MEM_COMMIT | MEM_RESERVE
    mov x3, #4                        // PAGE_READWRITE
    bl VirtualAlloc
    ldp x29, x30, [sp], #32
    ret

// ---------------------------------------------------------------------------
// void scute_rt_error(const char* message)
// Writes a traceback header, the message (if non-null) and a newline to
// stderr, then exits with status 1. Never returns.
// ---------------------------------------------------------------------------
.globl scute_rt_error
.def scute_rt_error
.scl 2
.type 32
.endef
.p2align 2
scute_rt_error:
    stp x29, x30, [sp, #-32]!
    mov x29, sp
    stp x19, x20, [sp, #16]
    mov x19, x0                       // message

    mov x0, #-12                      // STD_ERROR_HANDLE
    bl GetStdHandle
    mov x20, x0                       // stderr handle

    mov x0, x20
    adrp x1, Lerr_traceback
    add x1, x1, :lo12:Lerr_traceback
    bl rt_write_string

    cbz x19, .Lerr_newline
    mov x0, x20
    mov x1, x19
    bl rt_write_string

.Lerr_newline:
    mov x0, x20
    adrp x1, Lnewline
    add x1, x1, :lo12:Lnewline
    bl rt_write_string

    mov x0, #1
    bl ExitProcess
    brk #0

// ---------------------------------------------------------------------------
// void scute_rt_uncaught(const char* text)
// Writes text (if non-null) and a newline to stderr, then exits with status 1.
// Explicit `raise` reports through this entry; scute_rt_error stays the
// internal diagnostics path and never renders a raised exception value.
// ---------------------------------------------------------------------------
.globl scute_rt_uncaught
.def scute_rt_uncaught
.scl 2
.type 32
.endef
.p2align 2
scute_rt_uncaught:
    stp x29, x30, [sp, #-32]!
    mov x29, sp
    stp x19, x20, [sp, #16]
    mov x19, x0                       // text

    mov x0, #-12                      // STD_ERROR_HANDLE
    bl GetStdHandle
    mov x20, x0                       // stderr handle

    cbz x19, .Luncaught_newline
    mov x0, x20
    mov x1, x19
    bl rt_write_string

.Luncaught_newline:
    mov x0, x20
    adrp x1, Lnewline
    add x1, x1, :lo12:Lnewline
    bl rt_write_string

    mov x0, #1
    bl ExitProcess
    brk #0

// ---------------------------------------------------------------------------
// int scute_rt_truth(tagged value)
// Returns raw 0 or 1.
// ---------------------------------------------------------------------------
.globl scute_rt_truth
.def scute_rt_truth
.scl 2
.type 32
.endef
.p2align 2
scute_rt_truth:
    and x1, x0, #7
    cmp x1, #3
    b.eq Ltruth_none
    cmp x1, #1
    b.eq Ltruth_number
    cmp x1, #2
    b.eq Ltruth_number
    cmp x1, #4
    b.eq Ltruth_string
    cmp x1, #5
    b.eq Ltruth_float
    adrp x0, Lerr_bad_value
    add x0, x0, :lo12:Lerr_bad_value
    b scute_rt_error

Ltruth_none:
    mov x0, #0
    ret

Ltruth_number:
    asr x2, x0, #3
    cmp x2, #0
    cset w0, ne
    ret

// A float is falsy exactly when its bit pattern is +/-0.0; NaN stays truthy.
Ltruth_float:
    lsr x2, x0, #3
    lsl x2, x2, #3
    ldr x2, [x2]
    lsl x2, x2, #1
    cmp x2, #0
    cset w0, ne
    ret

Ltruth_string:
    lsr x2, x0, #3
    lsl x2, x2, #3
    ldrb w3, [x2]
    cmp w3, #0
    cset w0, ne
    ret

// ---------------------------------------------------------------------------
// const char* scute_rt_str(tagged value)
// Returns a pointer to static storage for bool/None/strings and to a global
// scratch buffer for integers. The scratch buffer is invalidated by the next
// int conversion.
// ---------------------------------------------------------------------------
.globl scute_rt_str
.def scute_rt_str
.scl 2
.type 32
.endef
.p2align 2
scute_rt_str:
    and x1, x0, #7
    cmp x1, #1
    b.eq Lstr_integer
    cmp x1, #2
    b.eq Lstr_boolean
    cmp x1, #3
    b.eq Lstr_none
    cmp x1, #4
    b.eq Lstr_pointer
    cmp x1, #5
    b.eq Lstr_float
    adrp x0, Lerr_bad_value
    add x0, x0, :lo12:Lerr_bad_value
    b scute_rt_error

Lstr_pointer:
    lsr x0, x0, #3
    lsl x0, x0, #3
    ret

// Tail-call the shared IR formatter with the raw IEEE-754 bits.
Lstr_float:
    lsr x0, x0, #3
    lsl x0, x0, #3
    ldr x0, [x0]
    b scute_float_repr

Lstr_boolean:
    asr x1, x0, #3
    cbz x1, Lstr_false
    adrp x0, Lstr_true_text
    add x0, x0, :lo12:Lstr_true_text
    ret
Lstr_false:
    adrp x0, Lstr_false_text
    add x0, x0, :lo12:Lstr_false_text
    ret

Lstr_none:
    adrp x0, Lstr_none_text
    add x0, x0, :lo12:Lstr_none_text
    ret

Lstr_integer:
    asr x0, x0, #3
    adrp x1, Lscratch
    add x1, x1, :lo12:Lscratch
    add x2, x1, #31
    strb wzr, [x2]
    mov x3, #10
    mov x4, x0
    mov x8, #0
    cmp x4, #0
    b.ge Lstr_int_loop
    mov x8, #1
    neg x4, x4
Lstr_int_loop:
    udiv x5, x4, x3
    msub x6, x5, x3, x4
    add w6, w6, #'0'
    sub x2, x2, #1
    strb w6, [x2]
    mov x4, x5
    cbnz x4, Lstr_int_loop
    cbz x8, Lstr_int_done
    sub x2, x2, #1
    mov w6, #'-'
    strb w6, [x2]
Lstr_int_done:
    mov x0, x2
    ret

// ---------------------------------------------------------------------------
// void scute_rt_print(tagged value)
// Prints the value followed by a newline to stdout.
// ---------------------------------------------------------------------------
.globl scute_rt_print
.def scute_rt_print
.scl 2
.type 32
.endef
.p2align 2
scute_rt_print:
    stp x29, x30, [sp, #-32]!
    mov x29, sp
    stp x19, x20, [sp, #16]
    bl scute_rt_str
    mov x19, x0                       // rendered text

    mov x0, #-11                      // STD_OUTPUT_HANDLE
    bl GetStdHandle
    mov x20, x0                       // stdout handle

    mov x0, x20
    mov x1, x19
    bl rt_write_string

    mov x0, x20
    adrp x1, Lnewline
    add x1, x1, :lo12:Lnewline
    bl rt_write_string

    ldp x19, x20, [sp, #16]
    ldp x29, x30, [sp], #32
    ret

// ---------------------------------------------------------------------------
// void scute_rt_write_raw(const char* text)
// Writes a NUL-terminated byte string to stdout with no trailing newline.
// ---------------------------------------------------------------------------
.globl scute_rt_write_raw
.def scute_rt_write_raw
.scl 2
.type 32
.endef
.p2align 2
scute_rt_write_raw:
    stp x29, x30, [sp, #-32]!
    mov x29, sp
    str x19, [sp, #16]
    mov x19, x0
    mov x0, #-11                      // STD_OUTPUT_HANDLE
    bl GetStdHandle
    mov x1, x19
    bl rt_write_string
    ldr x19, [sp, #16]
    ldp x29, x30, [sp], #32
    ret

// ---------------------------------------------------------------------------
// tagged scute_rt_unary(int op, tagged value)
// ops: 0 invert, 1 not, 2 uadd, 3 usub
// ---------------------------------------------------------------------------
.globl scute_rt_unary
.def scute_rt_unary
.scl 2
.type 32
.endef
.p2align 2
scute_rt_unary:
    cmp x0, #0
    b.eq Lunary_invert
    cmp x0, #1
    b.eq Lunary_not
    cmp x0, #2
    b.eq Lunary_uadd
    cmp x0, #3
    b.eq Lunary_usub
    b Lunary_unknown

Lunary_invert:
    and x2, x1, #7
    cmp x2, #1
    b.eq Lunary_invert_int
    cmp x2, #2
    b.eq Lunary_invert_int
    b Lunary_type_error
Lunary_invert_int:
    asr x2, x1, #3
    mvn x2, x2
    PACK_INT x2, Lunary_overflow
    ret

Lunary_not:
    stp x29, x30, [sp, #-16]!
    mov x0, x1
    bl scute_rt_truth
    eor w0, w0, #1
    PACK_BOOL x0
    ldp x29, x30, [sp], #16
    ret

Lunary_uadd:
    and x2, x1, #7
    cmp x2, #1
    b.eq Lunary_uadd_int
    cmp x2, #2
    b.eq Lunary_uadd_bool
    cmp x2, #5
    b.eq Lunary_uadd_float
    b Lunary_type_error
Lunary_uadd_int:
    mov x0, x1
    ret
Lunary_uadd_bool:
    asr x2, x1, #3
    PACK_INT x2, Lunary_overflow
    ret
Lunary_uadd_float:
    mov x0, x1
    ret

Lunary_usub:
    and x2, x1, #7
    cmp x2, #1
    b.eq Lunary_usub_value
    cmp x2, #2
    b.eq Lunary_usub_value
    cmp x2, #5
    b.eq Lunary_usub_float
    b Lunary_type_error
Lunary_usub_value:
    asr x2, x1, #3
    neg x2, x2
    PACK_INT x2, Lunary_overflow
    ret
Lunary_usub_float:
    lsr x2, x1, #3
    lsl x2, x2, #3
    ldr x0, [x2]
    mov x3, #1
    lsl x3, x3, #63
    eor x0, x0, x3
    b scute_rt_float_from_bits

Lunary_type_error:
    adrp x0, Lerr_unary_type
    add x0, x0, :lo12:Lerr_unary_type
    b scute_rt_error
Lunary_unknown:
    adrp x0, Lerr_unary_unknown
    add x0, x0, :lo12:Lerr_unary_unknown
    b scute_rt_error
Lunary_overflow:
    adrp x0, Lerr_overflow
    add x0, x0, :lo12:Lerr_overflow
    b scute_rt_error

// ---------------------------------------------------------------------------
// tagged scute_rt_binary(int op, tagged left, tagged right)
// ops: 0 add, 1 sub, 2 mul, 4 div, 5 mod, 6 pow,
//      7 lshift, 8 rshift, 9 or, 10 xor, 11 and, 12 floordiv
// ---------------------------------------------------------------------------
.globl scute_rt_binary
.def scute_rt_binary
.scl 2
.type 32
.endef
.p2align 2
scute_rt_binary:
    // Route float operands (and true division, which always promotes to
    // float) to the shared IR implementation before the frame is created.
    and x3, x1, #7
    and x4, x2, #7
    cmp x3, #5
    b.eq Lbinary_float_check
    cmp x4, #5
    b.eq Lbinary_float_check
    cmp x0, #4
    b.eq Lbinary_float_check
    cmp x0, #6
    b.ne Lbinary_int_entry
    and x3, x2, #7
    sub x3, x3, #1
    cmp x3, #1
    b.hi Lbinary_int_entry
    asr x3, x2, #3
    cmp x3, #0
    b.ge Lbinary_int_entry
    b Lbinary_float

Lbinary_float_check:
    cmp x0, #0
    b.eq Lbinary_float
    cmp x0, #1
    b.eq Lbinary_float
    cmp x0, #2
    b.eq Lbinary_float
    cmp x0, #4
    b.eq Lbinary_float
    cmp x0, #5
    b.eq Lbinary_float
    cmp x0, #6
    b.eq Lbinary_float
    cmp x0, #12
    b.eq Lbinary_float
    b Lbinary_int_entry
Lbinary_float:
    b scute_float_binary

Lbinary_int_entry:
    stp x29, x30, [sp, #-16]!
    mov x9, x0

    cmp x9, #3
    b.eq Lbinary_matmult

    and x3, x1, #7
    and x4, x2, #7
    sub x5, x3, #1
    cmp x5, #1
    b.hi Lbinary_type_error
    sub x5, x4, #1
    cmp x5, #1
    b.hi Lbinary_type_error
    asr x1, x1, #3
    asr x2, x2, #3

    cmp x9, #0
    b.eq Lbinary_add
    cmp x9, #1
    b.eq Lbinary_sub
    cmp x9, #2
    b.eq Lbinary_mul
    cmp x9, #4
    b.eq Lbinary_true_div
    cmp x9, #5
    b.eq Lbinary_mod
    cmp x9, #6
    b.eq Lbinary_pow
    cmp x9, #7
    b.eq Lbinary_lshift
    cmp x9, #8
    b.eq Lbinary_rshift
    cmp x9, #9
    b.eq Lbinary_bitor
    cmp x9, #10
    b.eq Lbinary_bitxor
    cmp x9, #11
    b.eq Lbinary_bitand
    cmp x9, #12
    b.eq Lbinary_floordiv
    b Lbinary_unknown

Lbinary_add:
    add x3, x1, x2
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return

Lbinary_sub:
    sub x3, x1, x2
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return

Lbinary_mul:
    MUL_CHECK x1, x2, x3, Lbinary_overflow
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return

Lbinary_mod:
    cbz x2, Lbinary_zero
    mov x4, #1
    lsl x4, x4, #60
    neg x4, x4
    cmp x1, x4
    b.ne Lbinary_mod_normal
    cmp x2, #-1
    b.eq Lbinary_mod_zero
Lbinary_mod_normal:
    sdiv x3, x1, x2
    msub x4, x3, x2, x1
    cbz x4, Lbinary_mod_pack
    eor x5, x4, x2
    tbnz x5, #63, Lbinary_mod_adjust
Lbinary_mod_pack:
    PACK_INT x4, Lbinary_overflow
    b Lbinary_return
Lbinary_mod_adjust:
    add x4, x4, x2
    b Lbinary_mod_pack
Lbinary_mod_zero:
    mov x4, #0
    b Lbinary_mod_pack

Lbinary_floordiv:
    cbz x2, Lbinary_zero
    mov x4, #1
    lsl x4, x4, #60
    neg x4, x4
    cmp x1, x4
    b.ne Lbinary_fdiv_normal
    cmp x2, #-1
    b.eq Lbinary_overflow
Lbinary_fdiv_normal:
    sdiv x3, x1, x2
    msub x4, x3, x2, x1
    cbz x4, Lbinary_fdiv_pack
    eor x5, x4, x2
    tbnz x5, #63, Lbinary_fdiv_adjust
    b Lbinary_fdiv_pack
Lbinary_fdiv_adjust:
    sub x3, x3, #1
Lbinary_fdiv_pack:
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return

Lbinary_pow:
    cmp x2, #0
    b.lt Lbinary_negative_power
    mov x10, #1
    mov x11, x1
    mov x12, x2
Lbinary_pow_loop:
    cbz x12, Lbinary_pow_done
    tst x12, #1
    b.eq Lbinary_pow_skip
    MUL_CHECK x10, x11, x3, Lbinary_overflow
    CHECK_RANGE x3, Lbinary_overflow
    mov x10, x3
Lbinary_pow_skip:
    lsr x12, x12, #1
    cbz x12, Lbinary_pow_done
    MUL_CHECK x11, x11, x3, Lbinary_overflow
    CHECK_RANGE x3, Lbinary_overflow
    mov x11, x3
    b Lbinary_pow_loop
Lbinary_pow_done:
    PACK_INT x10, Lbinary_overflow
    b Lbinary_return

Lbinary_lshift:
    cmp x2, #0
    b.lt Lbinary_negative_shift
    cbz x1, Lbinary_lshift_zero
    cmp x2, #63
    b.ge Lbinary_overflow
    mov x4, #1
    lsl x4, x4, x2
    MUL_CHECK x1, x4, x3, Lbinary_overflow
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return
Lbinary_lshift_zero:
    mov x0, #1
    b Lbinary_return

Lbinary_rshift:
    cmp x2, #0
    b.lt Lbinary_negative_shift
    cmp x2, #63
    b.ge Lbinary_rshift_large
    asr x3, x1, x2
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return
Lbinary_rshift_large:
    cmp x1, #0
    b.lt Lbinary_rshift_negative
    mov x0, #1
    b Lbinary_return
Lbinary_rshift_negative:
    mov x0, #-7
    b Lbinary_return

Lbinary_bitor:
    orr x3, x1, x2
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return

Lbinary_bitxor:
    eor x3, x1, x2
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return

Lbinary_bitand:
    and x3, x1, x2
    PACK_INT x3, Lbinary_overflow
    b Lbinary_return

Lbinary_return:
    ldp x29, x30, [sp], #16
    ret

Lbinary_matmult:
    adrp x0, Lerr_matmult
    add x0, x0, :lo12:Lerr_matmult
    b scute_rt_error
Lbinary_true_div:
    adrp x0, Lerr_true_div
    add x0, x0, :lo12:Lerr_true_div
    b scute_rt_error
Lbinary_zero:
    adrp x0, Lerr_zero_div
    add x0, x0, :lo12:Lerr_zero_div
    b scute_rt_error
Lbinary_negative_shift:
    adrp x0, Lerr_negative_shift
    add x0, x0, :lo12:Lerr_negative_shift
    b scute_rt_error
Lbinary_negative_power:
    adrp x0, Lerr_negative_power
    add x0, x0, :lo12:Lerr_negative_power
    b scute_rt_error
Lbinary_type_error:
    adrp x0, Lerr_binary_type
    add x0, x0, :lo12:Lerr_binary_type
    b scute_rt_error
Lbinary_unknown:
    adrp x0, Lerr_binary_unknown
    add x0, x0, :lo12:Lerr_binary_unknown
    b scute_rt_error
Lbinary_overflow:
    adrp x0, Lerr_overflow
    add x0, x0, :lo12:Lerr_overflow
    b scute_rt_error

// ---------------------------------------------------------------------------
// tagged scute_rt_compare(int op, tagged left, tagged right)
// ops: 0 eq, 1 ne, 2 lt, 3 le, 4 gt, 5 ge, 6 is, 7 isnot
// ---------------------------------------------------------------------------
.globl scute_rt_compare
.def scute_rt_compare
.scl 2
.type 32
.endef
.p2align 2
scute_rt_compare:
    // Equality and ordering against a float use numeric promotion; identity
    // (is/isnot) and membership keep the object-level paths below.
    and x3, x1, #7
    and x4, x2, #7
    cmp x3, #5
    b.eq Lcompare_float_check
    cmp x4, #5
    b.eq Lcompare_float_check
    b Lcompare_int_entry
Lcompare_float_check:
    cmp x0, #5
    b.hi Lcompare_int_entry
    b scute_float_compare

Lcompare_int_entry:
    mov x9, x0
    and x3, x1, #7
    and x4, x2, #7

    cmp x9, #8
    b.eq Lcompare_membership
    cmp x9, #9
    b.eq Lcompare_membership
    cmp x9, #0
    b.eq Lcompare_eq
    cmp x9, #1
    b.eq Lcompare_eq
    cmp x9, #6
    b.eq Lcompare_is
    cmp x9, #7
    b.eq Lcompare_is
    cmp x9, #2
    b.eq Lcompare_order
    cmp x9, #3
    b.eq Lcompare_order
    cmp x9, #4
    b.eq Lcompare_order
    cmp x9, #5
    b.eq Lcompare_order
    b Lcompare_unknown

Lcompare_is:
    cmp x1, x2
    cset w5, eq
    cmp x9, #7
    b.ne Lcompare_is_pack
    eor w5, w5, #1
Lcompare_is_pack:
    PACK_BOOL x5
    ret

Lcompare_eq:
    cmp x3, #4
    b.ne Lcompare_eq_not_string
    cmp x4, #4
    b.ne Lcompare_eq_false
    lsr x6, x1, #3
    lsl x6, x6, #3
    lsr x7, x2, #3
    lsl x7, x7, #3
Lcompare_string_eq_loop:
    ldrb w10, [x6], #1
    ldrb w11, [x7], #1
    cmp w10, w11
    b.ne Lcompare_eq_false
    cbnz w10, Lcompare_string_eq_loop
    mov w5, #1
    b Lcompare_eq_finish

Lcompare_eq_not_string:
    cmp x3, #3
    b.eq Lcompare_eq_none
    cmp x4, #3
    b.eq Lcompare_eq_false
    sub x6, x3, #1
    cmp x6, #1
    b.hi Lcompare_eq_false
    sub x6, x4, #1
    cmp x6, #1
    b.hi Lcompare_eq_false
    asr x6, x1, #3
    asr x7, x2, #3
    cmp x6, x7
    cset w5, eq
    b Lcompare_eq_finish

Lcompare_eq_none:
    cmp x4, #3
    cset w5, eq
    b Lcompare_eq_finish

Lcompare_eq_false:
    mov w5, #0
Lcompare_eq_finish:
    cmp x9, #1
    b.ne Lcompare_eq_pack
    eor w5, w5, #1
Lcompare_eq_pack:
    PACK_BOOL x5
    ret

Lcompare_order:
    cmp x3, #4
    b.ne Lcompare_order_not_string
    cmp x4, #4
    b.ne Lcompare_order_type_error
    lsr x6, x1, #3
    lsl x6, x6, #3
    lsr x7, x2, #3
    lsl x7, x7, #3
Lcompare_string_order_loop:
    ldrb w10, [x6], #1
    ldrb w11, [x7], #1
    cmp w10, w11
    b.lo Lcompare_less
    b.hi Lcompare_greater
    cbnz w10, Lcompare_string_order_loop
    b Lcompare_equal

Lcompare_order_not_string:
    sub x6, x3, #1
    cmp x6, #1
    b.hi Lcompare_order_type_error
    sub x6, x4, #1
    cmp x6, #1
    b.hi Lcompare_order_type_error
    asr x6, x1, #3
    asr x7, x2, #3
    cmp x6, x7
    b.lt Lcompare_less
    b.gt Lcompare_greater
    b Lcompare_equal

Lcompare_less:
    cmp x9, #2
    b.eq Lcompare_true
    cmp x9, #3
    b.eq Lcompare_true
    b Lcompare_false

Lcompare_equal:
    cmp x9, #3
    b.eq Lcompare_true
    cmp x9, #5
    b.eq Lcompare_true
    b Lcompare_false

Lcompare_greater:
    cmp x9, #4
    b.eq Lcompare_true
    cmp x9, #5
    b.eq Lcompare_true
    b Lcompare_false

Lcompare_true:
    mov x0, #10
    ret
Lcompare_false:
    mov x0, #2
    ret

Lcompare_membership:
    adrp x0, Lerr_membership
    add x0, x0, :lo12:Lerr_membership
    b scute_rt_error
Lcompare_order_type_error:
    adrp x0, Lerr_unorderable
    add x0, x0, :lo12:Lerr_unorderable
    b scute_rt_error
Lcompare_unknown:
    adrp x0, Lerr_compare_unknown
    add x0, x0, :lo12:Lerr_compare_unknown
    b scute_rt_error

// ---------------------------------------------------------------------------
// tagged scute_rt_float_from_bits(int64 bits)
// Allocates an 8-byte cell from the fixed float pool, stores the IEEE-754 bit
// pattern, and returns a tag-5 value. Failure is explicit and fatal.
// ---------------------------------------------------------------------------
.globl scute_rt_float_from_bits
.def scute_rt_float_from_bits
.scl 2
.type 32
.endef
.p2align 2
scute_rt_float_from_bits:
    adrp x1, Lfloat_pool_next
    add x1, x1, :lo12:Lfloat_pool_next
    ldr x2, [x1]
    mov x3, #65536
    lsl x3, x3, #3
    cmp x2, x3
    b.hs Lfloat_pool_full
    add x3, x2, #8
    str x3, [x1]
    adrp x1, Lfloat_pool
    add x1, x1, :lo12:Lfloat_pool
    add x1, x1, x2
    str x0, [x1]
    add x0, x1, #5
    ret
Lfloat_pool_full:
    adrp x0, Lerr_float_pool
    add x0, x0, :lo12:Lerr_float_pool
    b scute_rt_error

// ---------------------------------------------------------------------------
// Read-only data
// ---------------------------------------------------------------------------
.section .rdata,"dr"
.p2align 3
Lnewline:
    .asciz "\n"
Lstr_true_text:
    .asciz "True"
Lstr_false_text:
    .asciz "False"
Lstr_none_text:
    .asciz "None"
Lerr_traceback:
    .asciz "Traceback (most recent call last):\n"
Lerr_bad_value:
    .asciz "TypeError: unsupported value"
Lerr_overflow:
    .asciz "integer overflow"
Lerr_unary_type:
    .asciz "TypeError: bad operand type for unary operator"
Lerr_unary_unknown:
    .asciz "TypeError: unsupported unary operator"
Lerr_binary_type:
    .asciz "TypeError: unsupported operand type(s) for arithmetic"
Lerr_matmult:
    .asciz "TypeError: matrix multiplication is not supported"
Lerr_true_div:
    .asciz "TypeError: true division requires floats, which are not supported"
Lerr_zero_div:
    .asciz "ZeroDivisionError: division by zero"
Lerr_negative_shift:
    .asciz "ValueError: negative shift count"
Lerr_negative_power:
    .asciz "OverflowError: negative exponent requires float support"
Lerr_binary_unknown:
    .asciz "TypeError: unsupported binary operator"
Lerr_membership:
    .asciz "TypeError: membership testing is not supported"
Lerr_unorderable:
    .asciz "TypeError: unorderable types"
Lerr_compare_unknown:
    .asciz "TypeError: unsupported comparison operator"
Lerr_float_pool:
    .asciz "MemoryError: float allocation pool exhausted (65536 cells)"

// ---------------------------------------------------------------------------
// Writable data: integer conversion scratch, the float pool and the WriteFile
// byte count.
// ---------------------------------------------------------------------------
.section .data,"dw"
.p2align 3
Lscratch:
    .space 32
Lbytes_written:
    .long 0
// MSVC-flavoured code generation references _fltused whenever the module uses
// floating point. Define it here because the runtime links without a CRT.
.globl _fltused
_fltused:
    .long 0

// ---------------------------------------------------------------------------
// Fixed float pool: 65536 cells of 8 bytes plus the bump offset.
// ---------------------------------------------------------------------------
.section .bss,"bw"
.p2align 3
Lfloat_pool:
    .space 524288
.p2align 3
Lfloat_pool_next:
    .space 8
