# ADR-0007: Native code generation via textual LLVM IR and assembly runtimes

- Status: Accepted
- Date: 2026-12-13
- Decision owners: Architect, Code Generation Engineer
- Supersedes: ADR-0001, ADR-0003, ADR-0004, ADR-0006
- Superseded by: —

## Context

ADR-0001 chose a pure-Go stack bytecode VM as the first compilation target. It
optimised for a toolchain-free build, fast iteration on semantics and easy
debugging, and explicitly rejected a native backend for the first milestone.

The project direction has changed. Scute must produce **true native machine
code**: a standalone executable that runs on the host without a Scute
interpreter, a bytecode file or a VM. Bytecode is not part of the compiler and
not part of the product. The previous bytecode implementation has been removed
from the tree.

The existing frontend (source, lexer, parser, semantic analysis), the typed IR
and the verifier are unaffected by the backend change. The retired bytecode
packages and the Go runtime were deleted; they are not transitional code and
must not be reintroduced as an execution path.

The runtime must also be self-contained. A C runtime or `libc`-based helper
layer is rejected: it introduces a second implementation language, a C ABI and
toolchain-specific runtime semantics. The native runtime is hand-written assembly
per target and talks to the kernel through raw platform syscalls.

Constraints that still apply:

- the frontend and verified IR are the contract between stages;
- unsupported language features must fail with explicit errors;
- the compiler is written in Go, but the produced program is not a Go program;
- `scute check` must keep working without a native toolchain.

The decision accepts an external compiler/linker dependency: `clang` is required
for `scute build`, `scute compile` and `scute run`.

## Decision

1. **Native machine code is the only product target.** Scute emits a native
   executable. There is no `.scbc` artifact, no bytecode format and no bytecode
   VM anywhere in the compiler or the product.
2. **The backend emits textual LLVM IR.** Verified Scute IR is lowered to LLVM
   IR text (`.ll`) using 64-bit tagged `i64` values. The backend does not emit
   assembly itself and does not use LLVM bindings or cgo.
3. **`clang` compiles and links the executable.** The driver invokes the system
   `clang` with `-nostdlib` and an entry point of `_start` (macOS/Linux) or
   `scute_start` (Windows), then links a hand-written assembly runtime. Link
   flags are per platform:
   - macOS: `-nostdlib -Wl,-e,_start ... -lSystem`;
   - Linux: `-nostdlib -Wl,-e,_start`;
   - Windows: `-nostdlib -Wl,/entry:scute_start /subsystem:console ... kernel32.lib`.
   On macOS, `libSystem` is used only so the dynamic loader can start the
   process; generated code and the runtime do not call libc functions.
4. **The runtime is hand-written assembly, one file per target.** The current
   runtime is `internal/native/runtime/darwin_arm64.s`. Linux and Windows
   runtimes (`linux_arm64.s`, `linux_amd64.s`, `windows_amd64.s`,
   `windows_arm64.s`) are being added. The backend selects the runtime by host
   `GOOS`/`GOARCH`. The runtime uses raw syscalls (`write`, `exit`, and later
   `mmap`/`munmap`); there is no C runtime, no libc dependency, no `errno` and
   no C ABI.
5. **Values are 64-bit tagged handles.** The bootstrap runtime represents int,
   bool, None and string as tagged 64-bit words. There is no boxed C struct and
   no `ScuteValue*`. The tag layout is owned by the runtime.
6. **The bytecode path is removed.** `internal/bytecode`, the bytecode
   implementation that previously lived in `internal/codegen`, `internal/vm`,
   `internal/irvm` and the Go `internal/runtime` have been deleted. The native
   backend lives in `internal/native`.
7. **No fallback executor.** When the backend cannot lower a construct or the
   runtime cannot implement a value, the build or program fails with an explicit
   error. There is no bytecode interpreter to fall back to and none is planned.
8. **`scute check` stays toolchain-free.** It runs source loading, lexing,
   parsing and semantic analysis only. A missing `clang` is never an error for
   `check`; it is an operational error for commands that must produce an
   executable.
9. **The initial native subset is deliberately small.** Supported constructs
   compile; everything else produces a backend error. There is no claim of
   compatibility beyond the measured native subset.
10. **Only macOS/arm64 is validated.** The target matrix is macOS/arm64,
    Linux/arm64, Linux/amd64, Windows/amd64 and Windows/arm64, but the
    Linux/Windows runtimes are cross-platform work in progress and must not be
    described as tested until CI proves them.
11. **The IR and verifier remain the backend contract.** Optimisation stays on
    IR. Additional backends may consume the same verified IR, but the native
    backend is the product backend.

The bootstrap backend and runtime described here are implemented for a small
subset (module code, integers, booleans, `None`, strings, single-argument
`print`, arithmetic/comparisons, assignment, `if`/`while`, positional functions,
`return` and recursion) on macOS/arm64. Everything else remains follow-up work.

## Consequences

### Positive

- Scute produces a real native executable with no interpreter, bytecode artifact
  or C runtime.
- The runtime is fully under project control: no libc semantics, no C ABI and no
  third implementation language.
- Textual LLVM IR is inspectable and can be golden-tested without LLVM bindings.
- The frontend, IR and verifier are reused; the backend change does not rewrite
  the language pipeline.
- Dependencies on the produced program are minimal: the platform kernel ABI plus
  the loader (and `kernel32.lib` on Windows).

### Negative

- The native subset is much smaller than the retired bytecode VM. Existing
  fixtures and examples are not evidence for the native backend.
- Writing and maintaining a runtime in assembly is slower and more error-prone
  than C. Calling convention, stack alignment, syscall conventions and string
  handling must be tested per target.
- Only macOS/arm64 is currently validated. Linux and Windows runtimes and link
  flags are in progress and not evidence until CI runs them.
- Generated executables are platform-specific. There is no portable artifact and
  no bytecode artifact compatibility.
- `clang` is required for every command that produces or runs a program.
- Debugging moves from bytecode disassembly to LLVM IR, assembly and native
  debuggers.
- Final executable bytes are not guaranteed to be reproducible.
- Bootstrap semantics are limited: 64-bit integers, byte-oriented strings, no
  exceptions, no tracebacks and no memory reclamation yet.

### Follow-ups

- Add the Linux and Windows assembly runtimes and link flags, then validate them
  in CI before documenting them as supported.
- Complete the initial native subset with floats, lists and tuples.
- Add per-operation error detection and a consistent stderr/exit-status path.
- Add classes, closures, exceptions, generators, comprehensions, `for`, `with`,
  `match`, imports and the standard library.
- Define the runtime's allocation and memory-reclamation strategy using raw
  syscalls (`mmap`/`munmap`), without libc.
- Add toolchain discovery, target checks and clear diagnostics when `clang` is
  missing or targets the wrong architecture.
- Preserve Python source locations through LLVM IR and the runtime so runtime
  errors can name a line.
- Re-baseline the differential conformance corpus against native executables and
  publish measured counts.
- Keep the historical bytecode documentation clearly marked as superseded; do
  not reintroduce bytecode packages.

## Alternatives considered

**Keep the bytecode VM as the product.** Rejected by the project direction: it
does not produce native machine code and keeps a VM in the product path.

**Emit assembly directly from Go.** Rejected for the bootstrap: instruction
selection, register allocation, relocations and per-platform object layout are a
project of their own. Textual LLVM IR plus `clang` keeps the compiler pure Go
while leaving the runtime in assembly.

**Emit LLVM IR and use a C runtime.** Rejected: a C runtime introduces a second
implementation language, a C ABI and libc semantics. The runtime stays
hand-written assembly; only the generated code goes through LLVM IR.

**Emit C and invoke a C compiler.** Rejected for the same reason: generated C
plus a C runtime hides the ABI, depends on libc and makes exact value semantics
harder to control.

**Use LLVM bindings through cgo.** Rejected: it requires LLVM development
libraries, cgo and a matching LLVM version. Textual IR plus `clang` keeps the
compiler itself pure Go.

**JIT instead of ahead-of-time compilation.** Out of scope: the product goal is
a standalone native executable, not an interpreter with runtime code generation.

## Revisit triggers

1. `clang` cannot be assumed on a required platform, or toolchain discovery and
   target checks make builds unreliable.
2. Textual LLVM IR or the per-target assembly runtime proves unmaintainable for
   the supported feature set.
3. The native runtime cannot reach parity with the required compatibility
   milestones.
4. A supported platform cannot be served by the host `clang`/entry/link scheme.
5. Measured code size, compile time or execution performance fails an agreed
   threshold.

## References

- [ADR-0001: initial compilation target](0001-compilation-target.md) (superseded)
- [ADR-0006: bytecode v1 contract](0006-bytecode-v1.md) (superseded)
- [Native ABI](../NATIVE.md)
- [Architecture](../ARCHITECTURE.md)
- [Compiler pipeline](../COMPILER_PIPELINE.md)
