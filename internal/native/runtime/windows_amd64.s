// Scute x86_64 Windows runtime (tagged-value slice).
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
.intel_syntax noprefix

// Windows x64 ABI reminders:
//   - integer arguments arrive in rcx, rdx, r8, r9; results return in rax
//   - the caller allocates 32 bytes of shadow space for the callee
//   - rsp must be 16-byte aligned at every call instruction
//   - rbx, rbp, rdi, rsi, r12-r15 are nonvolatile
//
// At function entry rsp % 16 == 8 (the call pushed a return address), so a
// 8 + 32 + locals byte frame leaves rsp 16-byte aligned and yields shadow
// space. The frames below are 40 (shadow + pad) or 56 (shadow + two locals);
// both keep the invariant. No nonvolatile register is used, so none is saved.
//
// Symbol names are undecorated (COFF, no leading underscore). kernel32.lib is
// passed on the driver's link line, so the imports are plain external symbols
// and no .drectve section is needed.

// Intel syntax is the Windows x86 convention; the directive keeps the file
// acceptable to GNU as as well as to clang's integrated assembler.
.intel_syntax noprefix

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

// CHECK61 reg, scratch, err
// Branch to `err` when `reg` is outside the signed 61-bit int payload range
// [-2^60, 2^60-1]. Clobbers `scratch`; `scratch` must differ from `reg`.
.macro CHECK61 reg, scratch, err
    mov \scratch, 1
    shl \scratch, 60
    cmp \reg, \scratch
    jge \err
    neg \scratch
    cmp \reg, \scratch
    jl \err
.endm

// PACK_INT reg, scratch, err
// Range-check `reg` and return it tagged as an int in rax.
.macro PACK_INT reg, scratch, err
    CHECK61 \reg, \scratch, \err
    lea rax, [\reg*8 + 1]
.endm

// PACK_BOOL reg
// Tag the raw 0/1 in `reg` as a bool in rax.
.macro PACK_BOOL reg
    lea rax, [\reg*8 + 2]
.endm

// ---------------------------------------------------------------------------
// Internal: rt_strlen
// rcx = NUL-terminated string, returns its length in rax. Leaf, volatile
// registers only.
// ---------------------------------------------------------------------------
rt_strlen:
    xor eax, eax
.Lstrlen_loop:
    cmp byte ptr [rcx + rax], 0
    je .Lstrlen_done
    inc rax
    jmp .Lstrlen_loop
.Lstrlen_done:
    ret

// ---------------------------------------------------------------------------
// Internal: rt_write
// rcx = handle, rdx = buffer, r8 = length. Writes synchronously through
// WriteFile; the byte count lands in a static scratch DWORD. Leaf apart from
// the kernel32 call; volatile registers only.
// ---------------------------------------------------------------------------
rt_write:
    sub rsp, 40                       // shadow space + 5th argument slot
    lea r9, [rip + Lbytes_written]    // lpNumberOfBytesWritten
    mov qword ptr [rsp + 32], 0       // lpOverlapped = NULL
    call WriteFile
    add rsp, 40
    ret

// ---------------------------------------------------------------------------
// Entry point: scute_start
// The PE loader calls the entry point with rsp % 16 == 8. Call the LLVM
// generated main and pass its status to scute_rt_exit, which never returns.
// main takes no parameters in the emitted module; the argument registers are
// zeroed so inspection in a debugger is deterministic.
// ---------------------------------------------------------------------------
.globl scute_start
.def scute_start
.scl 2
.type 32
.endef
.p2align 4
scute_start:
    sub rsp, 40
    xor ecx, ecx                      // argc = 0
    xor edx, edx                      // argv = NULL
    xor r8d, r8d                      // envp = NULL
    call main
    mov ecx, eax                      // exit status = main's return value
    call scute_rt_exit
    int3

// ---------------------------------------------------------------------------
// Stack probe used by MSVC-style code generation for large or dynamic stack
// allocations. The caller passes the frame size in rax, calls __chkstk, then
// subtracts rax from rsp. Probe each page below the current stack pointer,
// preserve rax and rcx, and leave rsp unchanged.
// ---------------------------------------------------------------------------
.globl __chkstk
.def __chkstk
.scl 2
.type 32
.endef
.p2align 4
__chkstk:
    push rcx
    push rax
    cmp rax, 4096
    lea rcx, [rsp + 24]
    jb .Lchkstk_last
.Lchkstk_loop:
    sub rcx, 4096
    test qword ptr [rcx], rcx
    sub rax, 4096
    cmp rax, 4096
    ja .Lchkstk_loop
.Lchkstk_last:
    sub rcx, rax
    test qword ptr [rcx], rcx
    pop rax
    pop rcx
    ret

// ---------------------------------------------------------------------------
// void scute_rt_exit(int status)
// status in ecx. Never returns.
// ---------------------------------------------------------------------------
.globl scute_rt_exit
.def scute_rt_exit
.scl 2
.type 32
.endef
.p2align 4
scute_rt_exit:
    sub rsp, 40
    call ExitProcess
    int3

// ---------------------------------------------------------------------------
// long scute_rt_time_us(void)
// Wall-clock microseconds since the Unix epoch through GetSystemTimeAsFileTime.
// ---------------------------------------------------------------------------
.globl scute_rt_time_us
.def scute_rt_time_us
.scl 2
.type 32
.endef
.p2align 4
scute_rt_time_us:
    sub rsp, 40
    lea rcx, [rsp+32]
    call GetSystemTimeAsFileTime
    mov rax, [rsp+32]
    mov rcx, 116444736000000000
    sub rax, rcx
    mov rcx, 10
    xor edx, edx
    div rcx
    add rsp, 40
    ret

// ---------------------------------------------------------------------------
// long scute_rt_time_ns(void)
// Wall-clock nanoseconds since the Unix epoch through GetSystemTimeAsFileTime.
// ---------------------------------------------------------------------------
.globl scute_rt_time_ns
.def scute_rt_time_ns
.scl 2
.type 32
.endef
.p2align 4
scute_rt_time_ns:
    sub rsp, 40
    lea rcx, [rsp+32]
    call GetSystemTimeAsFileTime
    mov rax, [rsp+32]
    mov rcx, 116444736000000000
    sub rax, rcx
    mov rcx, 100
    imul rax, rcx
    add rsp, 40
    ret

// ---------------------------------------------------------------------------
// long scute_rt_monotonic_ns(void)
// Monotonic milliseconds from GetTickCount64 scaled to nanoseconds.
// ---------------------------------------------------------------------------
.globl scute_rt_monotonic_ns
.def scute_rt_monotonic_ns
.scl 2
.type 32
.endef
.p2align 4
scute_rt_monotonic_ns:
    sub rsp, 40
    call GetTickCount64
    mov rcx, 1000000
    imul rax, rcx
    add rsp, 40
    ret

// ---------------------------------------------------------------------------
// void scute_rt_sleep_ns(long nanos)
// Sleeps by rounding nanoseconds up to milliseconds and calling Sleep.
// ---------------------------------------------------------------------------
.globl scute_rt_sleep_ns
.def scute_rt_sleep_ns
.scl 2
.type 32
.endef
.p2align 4
scute_rt_sleep_ns:
    test rcx, rcx
    jle .Ltime_sleep_done
    mov rax, rcx
    add rax, 999999
    xor edx, edx
    mov rcx, 1000000
    div rcx
    sub rsp, 40
    mov ecx, eax
    call Sleep
    add rsp, 40
.Ltime_sleep_done:
    ret

// ---------------------------------------------------------------------------
// const char* scute_rt_command_line(void)
// Forwards GetCommandLineA so the emitted argv parser can split the command
// line. The returned pointer is owned by the process and must not be freed.
// ---------------------------------------------------------------------------
.globl scute_rt_command_line
.def scute_rt_command_line
.scl 2
.type 32
.endef
.p2align 4
scute_rt_command_line:
    sub rsp, 40
    call GetCommandLineA
    add rsp, 40
    ret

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
.p2align 4
scute_rt_map:
    sub rsp, 40
    mov rdx, rcx                      // dwSize
    xor ecx, ecx                      // lpAddress = NULL
    mov r8d, 0x3000                   // MEM_COMMIT | MEM_RESERVE
    mov r9d, 4                        // PAGE_READWRITE
    call VirtualAlloc
    add rsp, 40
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
.p2align 4
scute_rt_error:
    sub rsp, 56
    mov qword ptr [rsp + 40], rcx     // message
    mov ecx, -12                      // STD_ERROR_HANDLE
    call GetStdHandle
    mov qword ptr [rsp + 48], rax     // stderr handle

    lea rcx, [rip + Lerr_traceback]
    call rt_strlen
    mov r8, rax
    lea rdx, [rip + Lerr_traceback]
    mov rcx, [rsp + 48]
    call rt_write

    mov rcx, [rsp + 40]
    test rcx, rcx
    jz .Lerr_newline
    call rt_strlen
    mov r8, rax
    mov rdx, [rsp + 40]
    mov rcx, [rsp + 48]
    call rt_write

.Lerr_newline:
    mov rcx, [rsp + 48]
    lea rdx, [rip + Lnewline]
    mov r8d, 1
    call rt_write

    mov ecx, 1
    call ExitProcess
    int3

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
.p2align 4
scute_rt_uncaught:
    sub rsp, 56
    mov qword ptr [rsp + 40], rcx     // text
    mov ecx, -12                      // STD_ERROR_HANDLE
    call GetStdHandle
    mov qword ptr [rsp + 48], rax     // stderr handle

    mov rcx, [rsp + 40]
    test rcx, rcx
    jz .Luncaught_newline
    call rt_strlen
    mov r8, rax
    mov rdx, [rsp + 40]
    mov rcx, [rsp + 48]
    call rt_write

.Luncaught_newline:
    mov rcx, [rsp + 48]
    lea rdx, [rip + Lnewline]
    mov r8d, 1
    call rt_write

    mov ecx, 1
    call ExitProcess
    int3

// ---------------------------------------------------------------------------
// int scute_rt_truth(tagged value)
// value in rcx. Returns raw 0 or 1 in eax.
// ---------------------------------------------------------------------------
.globl scute_rt_truth
.def scute_rt_truth
.scl 2
.type 32
.endef
.p2align 4
scute_rt_truth:
    mov eax, ecx
    and eax, 7
    cmp eax, 3
    je .Ltruth_none
    cmp eax, 1
    je .Ltruth_number
    cmp eax, 2
    je .Ltruth_number
    cmp eax, 4
    je .Ltruth_string
    cmp eax, 5
    je .Ltruth_float
    lea rcx, [rip + Lerr_bad_value]
    jmp scute_rt_error

.Ltruth_none:
    xor eax, eax
    ret
.Ltruth_number:
    sar rcx, 3
    xor eax, eax
    test rcx, rcx
    setne al
    ret
// A float is falsy exactly when its bit pattern is +/-0.0; NaN stays truthy.
.Ltruth_float:
    and rcx, -8
    mov rax, [rcx]
    add rax, rax
    setne al
    movzx eax, al
    ret
.Ltruth_string:
    and rcx, -8
    xor eax, eax
    cmp byte ptr [rcx], 0
    setne al
    ret

// ---------------------------------------------------------------------------
// const char* scute_rt_str(tagged value)
// value in rcx. Returns a pointer to static storage for bool/None/strings and
// to a global scratch buffer for integers. The scratch buffer is invalidated
// by the next int conversion.
// ---------------------------------------------------------------------------
.globl scute_rt_str
.def scute_rt_str
.scl 2
.type 32
.endef
.p2align 4
scute_rt_str:
    mov eax, ecx
    and eax, 7
    cmp eax, 1
    je .Lstr_int
    cmp eax, 2
    je .Lstr_bool
    cmp eax, 3
    je .Lstr_none
    cmp eax, 4
    je .Lstr_pointer
    cmp eax, 5
    je .Lstr_float
    lea rcx, [rip + Lerr_bad_value]
    jmp scute_rt_error

.Lstr_pointer:
    mov rax, rcx
    and rax, -8
    ret
// Tail-call the shared IR formatter with the raw IEEE-754 bits.
.Lstr_float:
    and rcx, -8
    mov rcx, [rcx]
    jmp scute_float_repr

.Lstr_bool:
    mov rax, rcx
    sar rax, 3
    test rax, rax
    jz .Lstr_bool_false
    lea rax, [rip + Lstr_true]
    ret
.Lstr_bool_false:
    lea rax, [rip + Lstr_false]
    ret

.Lstr_none:
    lea rax, [rip + Lstr_none]
    ret

.Lstr_int:
    sar rcx, 3                        // signed payload
    lea r8, [rip + Lscratch]          // buffer base
    lea r9, [r8 + 31]                 // write cursor, starts at the NUL slot
    mov byte ptr [r9], 0
    xor r10d, r10d                    // negative flag
    mov rax, rcx
    test rax, rax
    jns .Lstr_int_loop
    mov r10d, 1
    neg rax                           // |value| fits: payload >= -2^60
.Lstr_int_loop:
    xor edx, edx
    mov r11, 10
    div r11                           // rax = quotient, rdx = remainder
    add dl, 48
    dec r9
    mov [r9], dl
    test rax, rax
    jnz .Lstr_int_loop
    test r10d, r10d
    jz .Lstr_int_done
    dec r9
    mov byte ptr [r9], 45             // '-'
.Lstr_int_done:
    mov rax, r9
    ret

// ---------------------------------------------------------------------------
// void scute_rt_print(tagged value)
// value in rcx. Prints the value followed by a newline to stdout.
// ---------------------------------------------------------------------------
.globl scute_rt_print
.def scute_rt_print
.scl 2
.type 32
.endef
.p2align 4
scute_rt_print:
    sub rsp, 56
    call scute_rt_str                 // rcx already holds the tagged value
    mov qword ptr [rsp + 40], rax     // rendered string
    mov ecx, -11                      // STD_OUTPUT_HANDLE
    call GetStdHandle
    mov qword ptr [rsp + 48], rax     // stdout handle

    mov rcx, [rsp + 40]
    call rt_strlen
    mov r8, rax
    mov rdx, [rsp + 40]
    mov rcx, [rsp + 48]
    call rt_write

    mov rcx, [rsp + 48]
    lea rdx, [rip + Lnewline]
    mov r8d, 1
    call rt_write

    add rsp, 56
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
.p2align 4
scute_rt_write_raw:
    sub rsp, 56
    mov qword ptr [rsp + 40], rcx     // text
    mov ecx, -11                      // STD_OUTPUT_HANDLE
    call GetStdHandle
    mov qword ptr [rsp + 48], rax     // stdout handle
    mov rcx, [rsp + 40]
    call rt_strlen
    mov r8, rax
    mov rdx, [rsp + 40]
    mov rcx, [rsp + 48]
    call rt_write
    add rsp, 56
    ret

// ---------------------------------------------------------------------------
// tagged scute_rt_unary(int op, tagged value)
// op in ecx, value in rdx.
// ops: 0 invert, 1 not, 2 uadd, 3 usub
// ---------------------------------------------------------------------------
.globl scute_rt_unary
.def scute_rt_unary
.scl 2
.type 32
.endef
.p2align 4
scute_rt_unary:
    cmp ecx, 0
    je .Lunary_invert
    cmp ecx, 1
    je .Lunary_not
    cmp ecx, 2
    je .Lunary_uadd
    cmp ecx, 3
    je .Lunary_usub
    jmp .Lunary_unknown

.Lunary_invert:
    mov eax, edx
    and eax, 7
    cmp eax, 1
    je .Lunary_invert_value
    cmp eax, 2
    je .Lunary_invert_value
    jmp .Lunary_type_error
.Lunary_invert_value:
    mov rax, rdx
    sar rax, 3
    not rax
    PACK_INT rax, r10, .Lunary_overflow
    ret

.Lunary_not:
    sub rsp, 40
    mov rcx, rdx
    call scute_rt_truth
    add rsp, 40
    xor eax, 1
    PACK_BOOL rax
    ret

.Lunary_uadd:
    mov eax, edx
    and eax, 7
    cmp eax, 1
    je .Lunary_uadd_int
    cmp eax, 2
    je .Lunary_uadd_bool
    cmp eax, 5
    je .Lunary_uadd_float
    jmp .Lunary_type_error
.Lunary_uadd_int:
    mov rax, rdx
    ret
.Lunary_uadd_bool:
    mov rax, rdx
    sar rax, 3
    PACK_INT rax, r10, .Lunary_overflow
    ret
.Lunary_uadd_float:
    mov rax, rdx
    ret

.Lunary_usub:
    mov eax, edx
    and eax, 7
    cmp eax, 1
    je .Lunary_usub_value
    cmp eax, 2
    je .Lunary_usub_value
    cmp eax, 5
    je .Lunary_usub_float
    jmp .Lunary_type_error
.Lunary_usub_value:
    mov rax, rdx
    sar rax, 3
    neg rax
    PACK_INT rax, r10, .Lunary_overflow
    ret
.Lunary_usub_float:
    and rdx, -8
    mov rcx, [rdx]
    movabs rax, 0x8000000000000000
    xor rcx, rax
    jmp scute_rt_float_from_bits

.Lunary_type_error:
    lea rcx, [rip + Lerr_unary_type]
    jmp scute_rt_error
.Lunary_unknown:
    lea rcx, [rip + Lerr_unary_unknown]
    jmp scute_rt_error
.Lunary_overflow:
    lea rcx, [rip + Lerr_overflow]
    jmp scute_rt_error

// ---------------------------------------------------------------------------
// tagged scute_rt_binary(int op, tagged left, tagged right)
// op in ecx, left in rdx, right in r8.
// ops: 0 add, 1 sub, 2 mul, 4 div, 5 mod, 6 pow,
//      7 lshift, 8 rshift, 9 or, 10 xor, 11 and, 12 floordiv
//
// left/right payloads live in rdx/r8 after validation; the op lives in r9.
// rax is the result, r10/r11 are scratch. The function is a leaf: every error
// path tail-jumps to scute_rt_error at entry stack alignment.
// ---------------------------------------------------------------------------
.globl scute_rt_binary
.def scute_rt_binary
.scl 2
.type 32
.endef
.p2align 4
scute_rt_binary:
    // Route float operands (and true division, which always promotes to
    // float) to the shared IR implementation before touching the arguments.
    mov rax, rdx
    and eax, 7
    cmp eax, 5
    je .Lbin_float_check
    mov rax, r8
    and eax, 7
    cmp eax, 5
    je .Lbin_float_check
    cmp ecx, 4
    je .Lbin_float_check
    cmp ecx, 6
    jne .Lbin_int_entry
    mov rax, r8
    and eax, 7
    sub eax, 1
    cmp eax, 1
    ja .Lbin_int_entry
    mov rax, r8
    sar rax, 3
    test rax, rax
    jns .Lbin_int_entry
    jmp .Lbin_float

.Lbin_float_check:
    cmp ecx, 0
    je .Lbin_float
    cmp ecx, 1
    je .Lbin_float
    cmp ecx, 2
    je .Lbin_float
    cmp ecx, 4
    je .Lbin_float
    cmp ecx, 5
    je .Lbin_float
    cmp ecx, 6
    je .Lbin_float
    cmp ecx, 12
    je .Lbin_float
    jmp .Lbin_int_entry
.Lbin_float:
    jmp scute_float_binary

.Lbin_int_entry:
    mov r9d, ecx
    cmp r9d, 3
    je .Lbin_matmult

    mov eax, edx
    and eax, 7
    sub eax, 1
    cmp eax, 1
    ja .Lbin_type_error
    mov eax, r8d
    and eax, 7
    sub eax, 1
    cmp eax, 1
    ja .Lbin_type_error
    sar rdx, 3
    sar r8, 3

    cmp r9d, 0
    je .Lbin_add
    cmp r9d, 1
    je .Lbin_sub
    cmp r9d, 2
    je .Lbin_mul
    cmp r9d, 4
    je .Lbin_true_div
    cmp r9d, 5
    je .Lbin_mod
    cmp r9d, 6
    je .Lbin_pow
    cmp r9d, 7
    je .Lbin_lshift
    cmp r9d, 8
    je .Lbin_rshift
    cmp r9d, 9
    je .Lbin_bitor
    cmp r9d, 10
    je .Lbin_bitxor
    cmp r9d, 11
    je .Lbin_bitand
    cmp r9d, 12
    je .Lbin_floordiv
    jmp .Lbin_unknown

.Lbin_add:
    mov rax, rdx
    add rax, r8
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_sub:
    mov rax, rdx
    sub rax, r8
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_mul:
    mov rax, rdx
    imul rax, r8
    jo .Lbin_overflow
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_mod:
    test r8, r8
    jz .Lbin_zero
    mov r10, 1
    shl r10, 60
    neg r10                           // r10 = -2^60
    cmp rdx, r10
    jne .Lbin_mod_normal
    cmp r8, -1
    je .Lbin_zero_int                 // -2^60 % -1 == 0, and idiv would trap
.Lbin_mod_normal:
    mov rax, rdx
    cqo
    idiv r8                           // rax = quotient, rdx = remainder
    test rdx, rdx
    jz .Lbin_mod_pack
    mov r10, rdx
    xor r10, r8
    jns .Lbin_mod_pack                // same sign: remainder already correct
    add rdx, r8                       // Python floors towards -infinity
.Lbin_mod_pack:
    mov rax, rdx
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_floordiv:
    test r8, r8
    jz .Lbin_zero
    mov r10, 1
    shl r10, 60
    neg r10
    cmp rdx, r10
    jne .Lbin_fdiv_normal
    cmp r8, -1
    je .Lbin_overflow                 // -2^60 // -1 == 2^60, out of payload
.Lbin_fdiv_normal:
    mov rax, rdx
    cqo
    idiv r8
    test rdx, rdx
    jz .Lbin_fdiv_pack
    mov r10, rdx
    xor r10, r8
    jns .Lbin_fdiv_pack
    dec rax
.Lbin_fdiv_pack:
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_pow:
    cmp r8, 0
    jl .Lbin_negative_power
    mov rax, 1                        // accumulator
    mov r10, rdx                      // base
    mov r11, r8                       // exponent
.Lbin_pow_loop:
    test r11, r11
    jz .Lbin_pow_done
    test r11, 1
    jz .Lbin_pow_skip
    imul rax, r10
    jo .Lbin_overflow
    CHECK61 rax, rdx, .Lbin_overflow
.Lbin_pow_skip:
    shr r11, 1
    jz .Lbin_pow_done
    imul r10, r10
    jo .Lbin_overflow
    CHECK61 r10, rdx, .Lbin_overflow
    jmp .Lbin_pow_loop
.Lbin_pow_done:
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_lshift:
    cmp r8, 0
    jl .Lbin_negative_shift
    test rdx, rdx
    jz .Lbin_zero_int                 // 0 << n == 0 for any n >= 0
    cmp r8, 63
    jge .Lbin_overflow
    mov r10, 1
    mov rcx, r8
    shl r10, cl
    mov rax, rdx
    imul rax, r10
    jo .Lbin_overflow
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_rshift:
    cmp r8, 0
    jl .Lbin_negative_shift
    cmp r8, 63
    jge .Lbin_rshift_large
    mov rax, rdx
    mov rcx, r8
    sar rax, cl
    PACK_INT rax, r10, .Lbin_overflow
    ret
.Lbin_rshift_large:
    test rdx, rdx
    jns .Lbin_zero_int
    mov rax, -7                       // (-1 << 3) | tag 1
    ret

.Lbin_bitor:
    mov rax, rdx
    or rax, r8
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_bitxor:
    mov rax, rdx
    xor rax, r8
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_bitand:
    mov rax, rdx
    and rax, r8
    PACK_INT rax, r10, .Lbin_overflow
    ret

.Lbin_zero_int:
    mov eax, 1                        // int 0, tagged
    ret

.Lbin_matmult:
    lea rcx, [rip + Lerr_matmult]
    jmp scute_rt_error
.Lbin_true_div:
    lea rcx, [rip + Lerr_true_div]
    jmp scute_rt_error
.Lbin_zero:
    lea rcx, [rip + Lerr_zero_div]
    jmp scute_rt_error
.Lbin_negative_shift:
    lea rcx, [rip + Lerr_negative_shift]
    jmp scute_rt_error
.Lbin_negative_power:
    lea rcx, [rip + Lerr_negative_power]
    jmp scute_rt_error
.Lbin_type_error:
    lea rcx, [rip + Lerr_binary_type]
    jmp scute_rt_error
.Lbin_unknown:
    lea rcx, [rip + Lerr_binary_unknown]
    jmp scute_rt_error
.Lbin_overflow:
    lea rcx, [rip + Lerr_overflow]
    jmp scute_rt_error

// ---------------------------------------------------------------------------
// tagged scute_rt_compare(int op, tagged left, tagged right)
// op in ecx, left in rdx, right in r8.
// ops: 0 eq, 1 ne, 2 lt, 3 le, 4 gt, 5 ge, 6 is, 7 isnot, 8/9 unsupported
// Returns a tagged bool. Leaf: error paths tail-jump at entry alignment.
// ---------------------------------------------------------------------------
.globl scute_rt_compare
.def scute_rt_compare
.scl 2
.type 32
.endef
.p2align 4
scute_rt_compare:
    // Equality and ordering against a float use numeric promotion; identity
    // (is/isnot) and membership keep the object-level paths below.
    mov rax, rdx
    and eax, 7
    cmp eax, 5
    je .Lcmp_float_check
    mov rax, r8
    and eax, 7
    cmp eax, 5
    je .Lcmp_float_check
    jmp .Lcmp_int_entry
.Lcmp_float_check:
    cmp ecx, 5
    ja .Lcmp_int_entry
    jmp scute_float_compare

.Lcmp_int_entry:
    mov r9d, ecx
    cmp r9d, 8
    je .Lcmp_membership
    cmp r9d, 9
    je .Lcmp_membership
    cmp r9d, 6
    je .Lcmp_is
    cmp r9d, 7
    je .Lcmp_is
    cmp r9d, 0
    je .Lcmp_eq
    cmp r9d, 1
    je .Lcmp_eq
    cmp r9d, 2
    je .Lcmp_order
    cmp r9d, 3
    je .Lcmp_order
    cmp r9d, 4
    je .Lcmp_order
    cmp r9d, 5
    je .Lcmp_order
    jmp .Lcmp_unknown

// Identity compares the tagged word itself (not the payload).
.Lcmp_is:
    xor eax, eax
    cmp rdx, r8
    sete al
    cmp r9d, 7
    jne .Lcmp_is_pack
    xor eax, 1
.Lcmp_is_pack:
    PACK_BOOL rax
    ret

.Lcmp_eq:
    mov r10, rdx
    and r10d, 7
    cmp r10d, 4
    je .Lcmp_eq_string
    cmp r10d, 3
    je .Lcmp_eq_none
    sub r10d, 1
    cmp r10d, 1
    ja .Lcmp_eq_false
    mov r11, r8
    and r11d, 7
    sub r11d, 1
    cmp r11d, 1
    ja .Lcmp_eq_false
    sar rdx, 3
    sar r8, 3
    xor eax, eax
    cmp rdx, r8
    sete al
    jmp .Lcmp_eq_finish
.Lcmp_eq_none:
    mov r11, r8
    and r11d, 7
    xor eax, eax
    cmp r11d, 3
    sete al
    jmp .Lcmp_eq_finish
.Lcmp_eq_string:
    mov r11, r8
    and r11d, 7
    cmp r11d, 4
    jne .Lcmp_eq_false
    and rdx, -8
    and r8, -8
.Lcmp_str_eq_loop:
    mov al, [rdx]
    cmp al, [r8]
    jne .Lcmp_eq_false
    test al, al
    jz .Lcmp_eq_string_equal
    inc rdx
    inc r8
    jmp .Lcmp_str_eq_loop
.Lcmp_eq_string_equal:
    mov eax, 1
    jmp .Lcmp_eq_finish
.Lcmp_eq_false:
    xor eax, eax
.Lcmp_eq_finish:
    cmp r9d, 1                        // "ne" inverts the equality result
    jne .Lcmp_eq_pack
    xor eax, 1
.Lcmp_eq_pack:
    PACK_BOOL rax
    ret

.Lcmp_order:
    mov r10, rdx
    and r10d, 7
    cmp r10d, 4
    je .Lcmp_order_string
    sub r10d, 1
    cmp r10d, 1
    ja .Lcmp_unorderable
    mov r11, r8
    and r11d, 7
    sub r11d, 1
    cmp r11d, 1
    ja .Lcmp_unorderable
    sar rdx, 3
    sar r8, 3
    cmp rdx, r8
    jl .Lcmp_less
    jg .Lcmp_greater
    jmp .Lcmp_equal
.Lcmp_order_string:
    mov r11, r8
    and r11d, 7
    cmp r11d, 4
    jne .Lcmp_unorderable
    and rdx, -8
    and r8, -8
.Lcmp_str_order_loop:
    mov al, [rdx]
    mov r10b, [r8]
    cmp al, r10b
    jb .Lcmp_less
    ja .Lcmp_greater
    test al, al
    jz .Lcmp_equal
    inc rdx
    inc r8
    jmp .Lcmp_str_order_loop

.Lcmp_less:
    xor eax, eax
    cmp r9d, 2
    je .Lcmp_true
    cmp r9d, 3
    je .Lcmp_true
    jmp .Lcmp_pack
.Lcmp_equal:
    xor eax, eax
    cmp r9d, 3
    je .Lcmp_true
    cmp r9d, 5
    je .Lcmp_true
    jmp .Lcmp_pack
.Lcmp_greater:
    xor eax, eax
    cmp r9d, 4
    je .Lcmp_true
    cmp r9d, 5
    je .Lcmp_true
    jmp .Lcmp_pack
.Lcmp_true:
    mov eax, 1
.Lcmp_pack:
    PACK_BOOL rax
    ret

.Lcmp_membership:
    lea rcx, [rip + Lerr_membership]
    jmp scute_rt_error
.Lcmp_unorderable:
    lea rcx, [rip + Lerr_unorderable]
    jmp scute_rt_error
.Lcmp_unknown:
    lea rcx, [rip + Lerr_compare_unknown]
    jmp scute_rt_error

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
.p2align 4
scute_rt_float_from_bits:
    mov rax, qword ptr [rip + Lfloat_pool_next]
    cmp rax, 524288
    jae .Lfloat_pool_full
    lea r10, [rax + 8]
    mov qword ptr [rip + Lfloat_pool_next], r10
    lea r10, [rip + Lfloat_pool]
    add r10, rax
    mov [r10], rcx
    lea rax, [r10 + 5]
    ret
.Lfloat_pool_full:
    lea rcx, [rip + Lerr_float_pool]
    jmp scute_rt_error

// ---------------------------------------------------------------------------
// Read-only data
// ---------------------------------------------------------------------------
.section .rdata,"dr"
.p2align 3
Lnewline:
    .asciz "\n"
Lstr_true:
    .asciz "True"
Lstr_false:
    .asciz "False"
Lstr_none:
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
