# ADR-0001: Initial compilation target: typed IR and a Go bytecode VM

- Status: Superseded
- Date: 2026-12-13
- Decision owners: Architect, Code Generation Engineer
- Supersedes: —
- Superseded by: ADR-0007

## Context

Scute compiles Python 3.12 to executable behaviour. The backend choice fixes
the IR, the artifact format, the runtime ABI, the CLI vocabulary and what
"compiled" may claim for years. It must preserve dynamic typing, descriptors,
monkey patching, closures, exceptions and generators without a CPython C ABI.

Constraints:

- implementation language is Go, default build pure Go (no cgo);
- correctness and iteration speed matter more than peak throughput now;
- the frontend must outlive the first backend;
- the runtime is written in Go, because reimplementing it in C would create two
  runtimes and an ABI boundary per operation;
- no third-party toolchain (clang, LLVM) may be required to build or use Scute.

A detailed evaluation, including weighted scoring, is in
[`docs/research/backend-evaluation.md`](../research/backend-evaluation.md).

## Decision

Adopt a **custom stack-based bytecode VM written in Go**, fed by a **typed,
target-independent IR**. Bytecode is the first *artifact format*, not the
compiler's IR.

1. `internal/ir` defines a typed control-flow graph with SSA temporaries for
   values and explicit frame slots for mutable locals and cells. `Dyn` is a
   first-class type. Every may-raise operation has explicit unwind edges or a
   handler region. Generator suspension is an IR-level protocol.
2. `ir.Verify` checks CFG, dominance, type, slot, exception-region and
   suspension invariants. Every backend may assume verified IR; the optimizer
   must re-verify after each transformation.
3. `internal/codegen` defines the backend seam and contains the first backend:

   ```go
   type Backend interface {
       Name() string
       Check(*ir.Program) error
       Compile(ctx context.Context, *ir.Program, Options) (Artifact, error)
   }
   ```

   `Compile` receives verified IR and options only — no AST, symbols, source
   files or filesystem access. Output is deterministic. The driver owns atomic
   writes and packaging.
4. `internal/bytecode` defines the instruction set and versioned `.scbc` module
   format (magic, format version, runtime ABI, constant pool, code objects,
   exception tables, import manifest, debug line table).
5. `internal/runtime` executes bytecode: heap frames, boxed values, exceptions
   as values, state-machine generators, imports and builtins.
6. `scute run` compiles in-process and executes. `scute compile` writes a
   `.scbc` module. A standalone executable is produced by packaging a module
   with a prebuilt runner; that is a later milestone and documentation must not
   imply it exists before then.
7. VM opcodes, stack layout and `.scbc` details must never leak into the
   frontend. Future backends (C, LLVM, WebAssembly, native) consume the same
   verified IR.

The VM is stack-based because a stack machine is simple to verify, serialize and
debug, and Python evaluation maps onto it naturally. It is explicitly not the
optimization vehicle: optimizations run on IR, and VM performance work is
limited initially to inline-cache slots and a few superinstructions.

## Consequences

### Positive

- Pure-Go build and distribution; no cgo, clang or LLVM toolchain.
- Fast iteration on semantics, which is where the project risk is.
- Easy debugging: deterministic disassembly, bytecode goldens, IR dumps.
- The artifact format is portable and cheap to produce and validate.
- The IR seam keeps better backends viable without frontend rewrites.

### Negative

- Interpreter-class throughput until caches or a JIT exist. Scute will lose to
  CPython on some benchmarks initially, and documentation must say so.
- A VM, verifier, module loader and disassembler are another large subsystem to
  build and test.
- Stack bytecode leaves performance on the table compared with a register VM;
  changing later is a substantial VM rewrite.
- Boxing and dynamic dispatch dominate naive execution cost.

### Follow-ups

- Define and freeze `.scbc` v1 only when the runtime can consume it.
- Build inline-cache slots into the frame layout from the start, even if unused.
- Keep benchmarks from Phase 5 onward so backend decisions remain evidence-based.
- Document what "compiled" means for each backend in user-facing docs.

## Alternatives considered

**LLVM IR (bindings or textual).** Highest ceiling after specialization, but
requires the entire dynamic runtime anyway, plus cgo or an external toolchain,
plus exception and generator lowering. Naive boxed LLVM output often does not
beat a good interpreter because it pays call and boxing overhead without
removing dispatch. Revisit after typed IR, runtime ABI and benchmarks exist.

**Emit C and invoke a system compiler.** Portable and simple in principle, but
adds a C compiler as a runtime dependency and a second language for the runtime
or a per-operation ABI crossing back into Go. Build and debugging ergonomics are
worse than a VM, and correctness is no easier.

**WebAssembly.** Good sandboxing and portability, but requires a wasm runtime
(`wazero`) or embedding, and still needs the same Python runtime compiled to
wasm. Useful as a later backend for browser/edge targets, not as the foundation.

**Direct native machine code from Go.** No assembler library in the standard
library; writing x86-64 and arm64 encoders, relocations and unwinding is a
project of its own and would delay semantics by years.

**Generate Go source.** Disqualified by the project's non-goals: it is a
transpiler, cannot preserve Python's dynamic semantics without a hand-written
runtime interface, and produces unreadable, slow, non-portable code.

## Revisit triggers

1. Benchmarks show dispatch or boxing dominating end-to-end time on
   representative programs, with no cheap cache or superinstruction win left.
2. A stable typed IR and runtime ABI exist, and an AOT spike (C or LLVM) beats
   the interpreter by a margin that justifies the toolchain cost.
3. A browser or untrusted-plugin requirement appears; evaluate WebAssembly.
4. A register-based VM shows a measured, substantial gain worth a rewrite.

## References

- [Backend evaluation](../research/backend-evaluation.md)
- [Runtime design](../research/runtime-design.md)
- [Architecture](../ARCHITECTURE.md)
- [Compiler pipeline](../COMPILER_PIPELINE.md)
