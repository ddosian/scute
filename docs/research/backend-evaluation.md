# Backend Evaluation: Compilation Targets for Scute

- **Status:** Proposed (ADR input)
- **Date:** 2026-12-13
- **Decision owner:** Scute maintainers
- **Scope:** initial code-generation backend and the seam that keeps later backends viable

## Context

Scute is a Python 3.12+ compiler implemented in Go. The repository is at its foundation stage, so this
decision fixes several downstream choices at once: the IR, the runtime ABI, the artifact format, the
CLI vocabulary, and what "compiled" is allowed to mean in user-facing documentation.

The backend must preserve Python's observable semantics: dynamic typing and late binding, descriptors
and metaclasses, monkey-patching, closures and cells, exceptions and tracebacks, generators, module
namespaces, and deterministic evaluation order. It must do so without a CPython C-API compatibility
layer. The implementation language is Go, and the project strongly prefers a pure-Go build: cgo,
LLVM, and clang are not free dependencies for contributors, CI, or cross-compilation.

"Performance ceiling" means the plausible steady state after two or three years of focused
optimization, not day-one speed. "Development cost" is scored 5 for cheapest. Correctness and
iteration speed dominate the initial decision; the first backend is a vehicle for finding semantic
bugs, not the final performance story. A companion runtime proposal
(`docs/research/runtime-design.md`) assumes heap frames, boxed objects, sticky exceptions, and
state-machine generators; this evaluation is consistent with it.

## Evaluation Criteria

| # | Criterion | Weight | Why it matters now |
|---|-----------|-------:|--------------------|
| C1 | Semantic fidelity / correctness headroom | 20 | Python semantics are the product. |
| C2 | Leverage from the Go runtime | 10 | GC, maps, strings, scheduling, and tooling already exist. |
| C3 | Performance ceiling | 15 | Must be credible, but v0 may be interpreter-class. |
| C4 | Initial development cost (5 = cheapest) | 15 | The front end and runtime are already large. |
| C5 | Debuggability and diagnostics | 10 | Contributors and users must diagnose failures. |
| C6 | Portability and deployment | 10 | macOS, Linux, Windows; predictable artifacts. |
| C7 | Toolchain/dependency burden (5 = lightest) | 10 | Pure Go is a practical project constraint. |
| C8 | Incremental-compilation friendliness | 5 | Per-module compilation and a fast edit/run loop. |
| C9 | Delivery risk | 5 | Probability the backend blocks or is abandoned. |

The weighted score is advisory. Hard constraints (notably "not a transpiler" and "no cgo in the
initial build") are gates, not points to trade away.

## Options

### A. Custom bytecode VM implemented in Go

- **Semantics:** every operation lowers to an opcode implemented by a Go runtime helper; boxed values, MRO lookup, explicit exceptions, and suspended-frame generators. Fidelity depends only on runtime completeness.
- **Runtime support:** full object model, containers, classes/descriptors, imports, builtins, tracebacks, and frames; GC delegated to Go; required by every other option anyway.
- **Performance ceiling:** dispatch-bound; CPython-class (0.5x-2x) and 10x-50x behind native on numeric loops; caches, superinstructions, and a JIT raise it without changing the architecture.
- **Development cost in Go:** lowest; pure Go, no ABI bridge or linker; a few thousand lines over the runtime.
- **Debuggability:** best; disassembly, Scute-owned tracebacks, Go stack traces, `pprof`, and Delve.
- **Portability:** all Go platforms; `.scbc` is architecture-independent; the VM can later run as wasm.
- **Toolchain/dependency burden:** Go only; no cgo, clang, or LLVM.
- **Binary size:** single-digit MB runner; modules in KB.
- **Incremental compilation:** per module, no link step.
- **Risk:** interpreter correctness (stack, exception ranges, generators) and performance perception; mitigated by a verifier, differential tests, and decoder fuzzing.
- **Verdict:** recommended initial backend.

### B. LLVM IR via Go bindings or textual LLVM IR

- **Semantics:** LLVM has no dynamic types; every operation becomes a runtime call or a boxed load/store with a guard, so faithful semantics still need the whole runtime. Exceptions need runtime unwinding or an awkward LLVM personality; generators need state machines.
- **Runtime support:** the same object model, now callable from native code. Keeping the runtime in Go forces a cgo/ABI crossing per operation; rewriting it in C creates two runtimes.
- **Performance ceiling:** highest, but only after specialization, inline caches, guards/deoptimization, and inlining. Naive boxed LLVM output often loses to a good interpreter because it pays call and boxing overhead without removing dispatch.
- **Development cost in Go:** very high; `tinygo-org/go-llvm` is cgo, pins an LLVM version, and builds heavily; textual IR depends on matching `llvm-as`/`clang`/`llc` and exposes IR syntax drift.
- **Debuggability:** poor; optimized code bears little resemblance to source, DWARF mapping is work, and LLVM crashes are hard to reduce.
- **Portability:** per-target triples and per-host LLVM installations; cross-compilation is painful.
- **Toolchain/dependency burden:** heaviest; cgo, LLVM development libraries, clang/llc, and a long version matrix.
- **Binary size:** large with a static runtime; dynamic dependencies leak to users.
- **Incremental compilation:** slow per-module LLVM compiles; object caching is complex.
- **Risk:** highest; the classic schedule sink for a young compiler.
- **Verdict:** possible future optimizing tier, after the IR and runtime mature. Not v0.

### C. Emit C, compile with clang/gcc

- **Semantics:** C preserves semantics if every dynamic operation calls the runtime. The boundary is the hard part: a C runtime duplicates the object model, while calling Go from generated C means cgo callbacks per operation. Exceptions use `setjmp`/`longjmp` or error returns; generators become state machines.
- **Runtime support:** either a second runtime in C or a cgo bridge to Go; the bridge is slow and the C runtime drifts semantically. Neither is acceptable for v0.
- **Performance ceiling:** good; boxed C with inlined fast paths is typically 1.5x-4x faster than an interpreter, but dynamic lookup and boxing still dominate; below specialized LLVM.
- **Development cost in Go:** medium-high; C emitter, runtime, build driver, platform flags, and C undefined-behavior traps.
- **Debuggability:** moderate; `gdb`/`lldb` work and generated C is readable, but Python lines and values are manual to recover.
- **Portability:** any C compiler in principle, but flags, ABI details, Windows/MSVC differences, and cross-compilation weaken the claim.
- **Toolchain/dependency burden:** clang or gcc at build time; cgo if bridging to Go.
- **Binary size:** small; runtime archive plus generated object.
- **Incremental compilation:** per-module C compiles are slower but cacheable; the link step returns.
- **Risk:** high; two-language runtime drift, C UB, build integration, and fragile semantic idioms.
- **Verdict:** most plausible second AOT backend once a stable C ABI exists. Not first.

### D. Emit WebAssembly

- **Semantics:** wasm32 linear memory with a capability-based host interface. Faithful semantics need the same runtime, compiled to wasm or provided as imports; a Go runtime plus VM running in wasm is option A with a packaging layer, not a true wasm backend. A direct emitter must solve object representation, GC, strings, exceptions, and WASI.
- **Runtime support:** full runtime plus WASI or host imports for files, stdout, and environment; the same state-machine and exception-table designs.
- **Performance ceiling:** better than interpretation for compute, but bounds checks, call overhead, lack of threads in the basic model, and wasm32 address-space limits cap it.
- **Development cost in Go:** high; wasm codegen or a wasm-targeted runtime port, WASI integration, and host-call marshalling. wazero plus a Go-compiled VM is cheaper but not a distinct backend.
- **Debuggability:** poor to moderate; wasm tooling, custom source maps, and a stack spanning host and guest.
- **Portability:** excellent once a runtime exists; wazero is pure Go and standalone modules run under WASI; best answer for untrusted plugins later.
- **Toolchain/dependency burden:** light with wazero; no external assembler is needed to emit the binary format, but engineering cost is large.
- **Binary size:** modules are small; embedding wazero adds a few MB.
- **Incremental compilation:** fast module compilation, but runtime features and host imports must be versioned.
- **Risk:** high for v0, strategically important for sandboxing and browser/edge deployment.
- **Verdict:** later sandbox/plugin target. Not the initial backend.

### E. Native machine code emitted directly from Go

- **Semantics:** all dynamic operations still call a runtime. Reusing Go from generated machine code requires the internal ABI, stack maps, GC safepoints, goroutine stack switching, and cgo callback conventions, none stable; owning the runtime means writing a GC, scheduler, and OS layer.
- **Runtime support:** either a fragile Go bridge or an entire new runtime; both are multi-year efforts before Python semantics are credible.
- **Performance ceiling:** highest in theory; a first native backend without a register allocator, instruction selector, or optimizer is slower than the interpreter and far harder to debug.
- **Development cost in Go:** prohibitive; per-architecture encoders, relocations, ELF/Mach-O/PE writers, executable-memory permissions, macOS JIT entitlements, Windows, and arm64.
- **Debuggability:** worst; custom disassemblers, no DWARF initially, crashes across generated code, runtime, and Go.
- **Portability:** per-architecture and per-OS; small binaries are the only clear win.
- **Toolchain/dependency burden:** no external toolchain, but effectively writing one.
- **Binary size:** smallest of all options.
- **Incremental compilation:** codegen is fast; correctness and maintenance are not.
- **Risk:** extreme; a research project disguised as a backend.
- **Verdict:** no. Revisit only as a JIT tier after a stable IR, runtime, and deoptimization story.

### F. Go source generation (transpilation)

- **Semantics:** Go's type system does not map onto Python. Classes, monkey-patching, `__getattr__`, metaclasses, MRO, dynamic imports, `eval`/`exec`, and module mutation become special cases; `panic`/`recover` cannot reproduce unwinding, `finally`, generator `throw`/`close`, or traceback shape; goroutine generators change scheduling and lifetime.
- **Runtime support:** a generated Go runtime library plus the Go runtime, yielding a Python subset with Go-flavored failure modes.
- **Performance ceiling:** decent where types are static, but dynamic call sites still go through interfaces; the gain over a good VM does not justify the semantic loss.
- **Development cost in Go:** medium at first, then unbounded as each Python feature becomes a Go pattern hack; generated packages are large and slow to compile.
- **Debuggability:** poor; Go stack traces and panics do not correspond to Python frames, `//line` helps textually but not semantically, and errors leak Go internals.
- **Portability:** Go targets only, and `go build` is required at artifact-build time unless Scute ships a toolchain.
- **Toolchain/dependency burden:** requires the Go toolchain; binaries are large.
- **Binary size:** large, growing with generated code.
- **Incremental compilation:** poor; every change recompiles Go packages and relinks.
- **Risk:** high semantic distortion and a permanent maintenance tax.
- **Verdict:** disqualified by non-goals. Scute is a Python implementation, not a transpiler to Go. Generating Go makes the host language part of the language contract, leaks Go semantics into Python programs, and makes honest Python 3.12 compatibility unattainable.

## Weighted Comparison

Scores are 1-5, 5 best; weighted total is out of 5.

| Criterion | Weight | A Bytecode | B LLVM | C C | D Wasm | E Native | F Go src |
|-----------|-------:|-----------:|-------:|----:|-------:|---------:|---------:|
| C1 Semantic fidelity | 20 | 5 | 3 | 3 | 3 | 2 | 1 |
| C2 Go runtime leverage | 10 | 5 | 3 | 2 | 2 | 1 | 4 |
| C3 Performance ceiling | 15 | 2 | 5 | 4 | 3 | 5 | 3 |
| C4 Initial cost (5 = cheap) | 15 | 5 | 1 | 2 | 1 | 1 | 3 |
| C5 Debuggability | 10 | 5 | 1 | 3 | 2 | 1 | 1 |
| C6 Portability/deployment | 10 | 5 | 2 | 3 | 5 | 1 | 3 |
| C7 Toolchain burden (5 = light) | 10 | 5 | 1 | 2 | 3 | 2 | 3 |
| C8 Incremental compilation | 5 | 5 | 2 | 3 | 3 | 4 | 1 |
| C9 Delivery risk (5 = low) | 5 | 4 | 1 | 2 | 2 | 1 | 1 |
| **Weighted total** | **100** | **4.50** | **2.35** | **2.75** | **2.65** | **2.05** | **2.30** |

The ranking is not close. LLVM and native score well only on a performance ceiling that cannot be
reached before the runtime and IR exist. C and wasm are credible later backends but add toolchain and
runtime-boundary work that v0 cannot absorb. Go-source generation is categorically disqualified
regardless of its numerical score.

## Decision

**Adopt option A for the initial backend: a custom stack-based bytecode VM written in Go, fed by a
typed, target-independent IR.** Bytecode is the first *artifact format*, not the compiler's IR. The VM
is an execution backend for compiled modules, not a tree-walking interpreter: source is parsed,
analyzed, and lowered to verified IR before any bytecode exists.

1. Build `internal/ir`: a typed control-flow IR with SSA temporaries and explicit frame slots for
   mutable locals and cells. `Dyn` is a first-class type.
2. Build `internal/ir/verify` and run it before every backend; a backend may assume verified input.
3. Build `internal/codegen`, lowering IR to Scute bytecode modules in `internal/bytecode` and
   serializing a versioned `.scbc` module.
4. Build the `internal/runtime` execution loop: explicit frames, boxed values, exception tables,
   generator state machines, imports, and builtins.
5. Ship `scute run` and `scute compile --emit=bc` first. Add `scute build` only when packaging a
   module with a prebuilt runner is real and documented honestly.
6. Keep every other backend behind `codegen.Backend`. VM types, opcodes, and `.scbc` details must not
   leak into the front end.

The initial optimization budget goes to correctness, inline-cache *slots* (not implementations), and a
small set of superinstructions. A JIT or AOT tier is a separate project gated on evidence. If accepted,
this document should be promoted to `docs/decisions/` as the backend ADR; it is research input here.

## Architecture and Interface Seam

```
Python source
  -> parser / AST
  -> resolver + semantic analysis (scopes, names, classes, closures)
  -> typed IR (CFG, SSA temporaries, explicit effects, Dyn)
  -> ir.Verify
  -> codegen.Backend
       -> bytecode backend -> .scbc -> vm
       -> C backend       -> .c -> cc -> native
       -> wasm backend    -> .wasm -> wazero/WASI
       -> LLVM backend    -> .ll -> llc/clang -> object -> link
```

The seam is deliberately narrow:

```go
package codegen

type Backend interface {
    Name() string
    Check(*ir.Program) error
    Compile(ctx context.Context, p *ir.Program, opts Options) (Artifact, error)
}

type Options struct {
    Target    Target // arch/os, or "portable"
    OptLevel  int
    DebugInfo bool
    SourceMap bool
}

type Artifact interface {
    Kind() ArtifactKind // Bytecode, CObject, WasmModule, LLVMObject
    ABI() RuntimeABI    // required runtime version and feature bits
    Manifest() Manifest // imports, exports, entry point, target, hashes
    WriteTo(io.Writer) error
}
```

`Compile` receives only verified IR plus options. It does not receive the AST, checker symbols, or VM
objects, and it does not write to user paths; the driver owns atomic output and packaging. Compilation
is deterministic for a given input and options. `Check` performs target-specific legality checks
without compiling.

**What the IR must guarantee.** These guarantees are what make additional backends possible:

1. **Typed values.** `Dyn`, `None`, `Bool`, `Int`, `Float`, `Str`, `Bytes`, `Tuple`, `Object(C)`, `Cell`, `Unbound`; backends may not assume an unboxed representation.
2. **Explicit effects.** Calls, attribute access, subscription, truthiness, iteration, imports, class/function creation, and mutation are IR operations, not host shortcuts.
3. **Explicit exception edges.** Every may-raise operation has a normal and an unwind successor, or an equivalent handler region; no backend relies on host exceptions.
4. **Explicit frames and scopes.** Locals, cells, globals, and class namespaces are represented; the backend chooses slots, not semantics.
5. **Explicit suspension.** Generator yield/resume is an IR protocol with typed state slots, not a host coroutine convention.
6. **Source mapping.** Every instruction and terminator carries a source span and line entry.
7. **Deterministic order.** Evaluation order and side-effect order are fixed by the IR.
8. **Stable site identities.** Call/attribute/subscript sites carry IDs so inline caches and type feedback can be added without changing the backend interface.
9. **Verifiability.** CFG dominance, stack/type consistency, handler ranges, and frame metadata are checkable before code generation.
10. **Versioning.** The IR and runtime ABI are versioned; artifacts declare what they require.

**Why stack bytecode must not become the long-term IR.** Stack bytecode reifies evaluation order and
stack scheduling, has no def-use chains, and loses type information. GVN, inlining, escape analysis,
and specialization are awkward or impossible on it; exception and generator metadata have to be
bolted on; encoding and constant-pool layout become accidental ABI. It is an excellent *serialization
and execution* format and a poor *optimization* format. Keep the layering: **typed target-independent
IR -> bytecode or machine-code backend**. A later register bytecode, C emitter, wasm emitter, or JIT
consumes the same IR.

**Runtime boundary caveat.** The backend interface keeps the compiler portable; it does not by itself
let C or LLVM reuse the Go runtime. Bytecode runs inside the Go process. An AOT backend needs a stable
runtime boundary: a C-ABI subset with explicit handles, or a separate runtime. That is a later
decision behind the same seam, and it is why the IR must not encode Go calling conventions.

## VM Design

### Values, frames, and calling convention

The runtime proposal (`runtime-design.md` §1, §4) chooses boxed `Object` values (an interface over
pointers, so storing a pointer does not allocate) and heap frames with fast-local slots. This
evaluation assumes that model; the backend never inspects object layout. Small-integer and string
caches, and any later unboxed fast paths, are runtime optimizations hidden behind helpers. The IR
keeps `Dyn` so a future backend can specialize without changing the front end.

```go
type Frame struct {
    code    *Code
    ip      uint32
    stack   []Object // operand stack, preallocated to Code.StackSize
    locals  []Object // fast locals by VarNames slot; Unbound sentinel
    cells   []*Cell  // cellvars, then freevars
    globals *Dict    // module namespace, late-bound
    lasti   uint32
}
```

- A call site evaluates the callee, then positional arguments, then keyword values. `CALL argc,
  kwargc` finds the callee below the arguments, binds parameters, and pushes a frame. `KW_NAMES`
  supplies the keyword-name tuple from the constant pool.
- The compiler precomputes a `BindPlan` (positional-only count, keyword slots, `*args`/`**kwargs`
  slots) so hot binding is a loop with no allocation; errors such as "got multiple values for
  argument 'x'" are raised before the body runs.
- `RETURN_VALUE` pops the result, pops the frame, and pushes the result onto the caller's stack.
  `YIELD_VALUE` saves `ip` and the operand stack in a generator object without destroying the frame.
- Builtins are Go functions with a runtime-defined signature; Python functions use frames. There is no
  hidden `self`: bound methods are ordinary callables, and `LOAD_METHOD` is a later allocation
  optimization.
- Python recursion is bounded by an explicit frame limit and raises `RecursionError`; it does not
  consume Go stack. Builtins that re-enter Python (`sorted(key=)`, `list.sort`) use `vm.Call`, which
  does consume Go stack and therefore needs a depth guard for data-driven recursion.

**Stack machine, not register machine, for v0.** (a) The typed IR already names values, so stack
scheduling is a local, deterministic lowering pass. (b) No register allocator is needed before
correctness. (c) Operand-stack depth is independently required for exception handlers and generators.
(d) Verification is simple. (e) Locals are already direct-indexed slots, capturing most of the
register-machine benefit on the hot path. If profiling later shows dispatch dominates, a register
bytecode can be added as a second bytecode backend over the same IR; it is not an IR change.

### Constants, operands, names, and locals

- A module owns an immutable, deduplicated constant pool: `None`, booleans, ints (including big ints), floats, complex, strings, bytes, and recursively immutable tuples/frozensets.
- Code objects index the module pool. Operands are fixed-width little-endian `u16` with `EXTENDED_ARG` for larger indices; the decoder is versioned. Decode speed wins over compactness; varints can be evaluated later.
- Names for globals and attributes live in a per-module interned table. Inline caches use a separate, non-serialized side table indexed by stable site IDs, so on-disk bytecode stays deterministic and caches start cold.
- Locals are fast slots, not dictionaries. `LOAD_FAST`, `STORE_FAST`, and `DELETE_FAST` use resolver-assigned slots, with `Unbound` producing `UnboundLocalError`. Closures use heap `Cell` objects via `LOAD_DEREF`/`STORE_DEREF`; `MAKE_CELL` runs at entry.
- `LOAD_GLOBAL` consults the module dict then builtins, with a version-guarded cache slot reserved. Class bodies and module top level use mapping opcodes because `__prepare__` can supply arbitrary mappings.
- `locals()` returns a snapshot in v0; writes through it do not update fast locals, a documented non-goal until a sync protocol exists. Python 3.12's inlined comprehensions mean scopes, not frames, own that decision.

### Exceptions, generators, and trace hooks

- Each code object has an exception table of `{start, end, handler, stackDepth, pushLasti}` ranges. A raise finds the innermost covering range, truncates the operand stack, pushes the exception, and jumps; with no covering range the frame is popped and the exception propagates. `finally` and `with` are compiled into explicit handlers.
- Do not use Go `panic`/`recover` for Python exceptions: recover cannot resume at the raise point, tracebacks and `finally` interact badly, and raises would pay host unwinding costs. Use a pending-exception field checked by may-raise instructions; reserve Go panic for internal invariants, recovered at the API boundary.
- Traceback entries snapshot code object, function name, filename, line, and instruction offset as the frame unwinds. This avoids retaining entire frames and gives stable `tb_next` chains.
- Generators reuse the frame as a state machine. Yield saves `ip` and stack; `send` restores them; `throw` injects at the resume point; `close` raises `GeneratorExit`; `yield from` is an explicit delegation loop. No goroutine per generator.
- `sys.settrace` hooks are feasible because frames are explicit and line tables exist. v0 reserves one predictable `traceEnabled` branch per dispatch and calls hooks on frame push/pop, line change, and exception; the API and debugger land later without changing frames.

### How the Go runtime affects the backend choice

- **Boxing.** The runtime proposes an `Object` interface over pointers; storing a pointer does not allocate, but creating each object does. Small-int caches and interning cut the common cases. The backend emits runtime helper calls, so value layout changes stay in the runtime.
- **GC.** Go's collector handles cycles, so no reference counting is needed. This loses refcount semantics: `sys.getrefcount` is approximate, `__del__` is not deterministic, and weakrefs/finalizers are deferred. Python heap objects are non-moving in current Go implementations, but pointer stability is not guaranteed; never expose addresses.
- **Goroutine stack vs Python frames.** Go stacks grow and move; Python frames must be explicit, heap-reachable objects because generators suspend and tracebacks introspect them. One VM runs on one goroutine initially; a Python thread later maps to a goroutine, with no GIL and an explicit shared-state story. `threading` is not in the initial runtime.
- **Exception unwinding.** Explicit pending exceptions and tables keep unwinding deterministic and inspectable, independent of Go stack growth and `recover` semantics.
- **C-extension interop.** Out of scope. CPython's `PyObject` layout and ABI are not reproduced; cgo is not used; no third-party extension can be imported. A future FFI needs explicit handles, pinning rules, and a stable ABI, or a wasm plugin boundary.

## Generated Artifacts and User-Facing Semantics

### `.scbc` module format

A `.scbc` is a deterministic, versioned container: magic `SCBC`, format version, runtime ABI version,
flags, source hash, then `CONST`, `NAMES`, `CODE`, `EXC`, `LINE`, `META`, and `CHECKSUM` sections. All
integers are explicitly little-endian; there are no pointers; lengths are bounded and checked by the
loader. Code objects carry arg counts, local/cell counts, max stack depth, flags (generator,
coroutine), and line/exception tables. Loading runs a verifier and rejects malformed or ABI-mismatched
modules with a clear error. `.scbc` is not compatible with CPython `.pyc` and makes no such claim.

### `print`, exceptions, and module globals

- **`print`** is an ordinary builtin implemented in Go. It resolves `sep`, `end`, `file`, and `flush`,
  calls `__str__` on each argument, writes to the `sys.stdout` object, and handles broken pipes.
  Codegen emits a normal `LOAD_GLOBAL print` plus `CALL`; there is no `PRINT` opcode.
- **Exceptions and tracebacks** are runtime objects: `args`, `__traceback__`, `__cause__`,
  `__context__`, and `__suppress_context__` are populated during unwinding. Formatting lives in the
  runtime and `traceback` module, not generated code. v0 guarantees the structural fields and
  file/line/function entries; exact CPython text, PEP 657 caret ranges, and `sys.excepthook`
  customization are later.
- **Module globals** are a `Module` object with a namespace dict, `__name__`, `__file__`, `__package__`,
  `__spec__`, and `__builtins__`. Top-level code uses `LOAD_NAME`/`STORE_NAME`; functions capture the
  module dict and see later mutations, preserving late binding. Imports go through `sys.modules` and
  execute a module once, with standard partial-module behavior for cycles.

### What "generated executable" honestly means

| Option | Artifact | How it runs | Build-time toolchain | Honest description |
|--------|----------|-------------|----------------------|--------------------|
| A | `.scbc` | `scute run`, or a runner with the module embedded/appended | Go only if building the runner | Bytecode bundled with an interpreter; not native code |
| B | LLVM IR/object | Linked native binary with runtime | LLVM + clang + linker | Native code around a dynamic runtime |
| C | C source | `cc`-built native binary with runtime | clang/gcc | Native code around a dynamic runtime |
| D | `.wasm` | wazero/WASI host | wazero (pure Go) | Sandboxed module, not a native executable |
| E | Raw machine code | Custom loader/linker | None external | Native, experimental, platform-specific |
| F | Go source | `go build` | Go toolchain | Go binary implementing a Python subset |

For A, `scute build` (later) copies or embeds the `.scbc` into a per-platform runner. If Scute ships
prebuilt runners, users do not need Go installed, but the output is still "program plus VM", with
interpreter startup and runner-sized binaries. If it builds the runner locally, Go is required. The CLI
must not call this "native compilation". Cross-platform builds require the matching runner or a Go
cross-build.

CLI vocabulary:

- `scute run file.py [args]` compiles in memory and executes.
- `scute compile --emit=bc -o module.scbc file.py` is the only emit mode promised initially.
- `scute disasm module.scbc` and `scute check file.py` support debugging and CI.
- `scute build` is reserved for packaging an executable artifact; `--standalone`, `--target`, and
  `--emit=c|llvm-ir|wasm` are added only when a backend actually supports them.
- Do not expose `--emit=exe` as an alias for bytecode packaging. If the user asked for native code,
  saying no is better than a misleading artifact.

## Consequences

**Positive.** Scute gets a runnable, portable Python implementation with the least toolchain risk; the
runtime work is reusable by every future backend; the typed IR prevents the bytecode format from
becoming the compiler's permanent ceiling; tracebacks, disassembly, and Go profiling make early bugs
tractable; `.scbc` modules are incremental and architecture-independent.

**Negative.** Initial throughput is interpreter-class, and users may compare it to native compilers.
The runtime must implement a large, subtle slice of Python before results are convincing. Go GC
semantics diverge from CPython refcounting, so `__del__`, weakrefs, and `sys.getrefcount` need explicit
limits. A future native backend still has to solve a runtime ABI that the bytecode backend does not
exercise. Packaging runners per platform is real deployment work.

**Mitigations.** Differential testing against CPython 3.12 on a semantic corpus; a bytecode verifier
and decoder fuzzing; benchmarks tracked from the first week; feature flags for unfinished runtime
areas; a versioned IR/artifact ABI with migration tests; and a written policy that performance claims
are measured, not implied by the word "compiler".

## Alternatives Considered

- **B/C/D/E** were rejected for the initial backend because of runtime-boundary cost, toolchain
  burden, poor debuggability, and schedule risk. C and wasm remain credible second targets; LLVM
  remains a possible optimizing tier.
- **F** is disqualified by non-goals, not merely ranked low.
- **Tree-walking interpreter** (not a compilation target) was considered as an even cheaper v0. It
  produces no reusable artifact, complicates generators and tracebacks, and would be discarded rather
  than evolved.
- **Embedding CPython via cgo** was considered and rejected: it violates the pure-Go constraint, makes
  Scute a wrapper rather than a compiler, and produces no Scute-owned IR or artifacts.

## Non-Goals for the Initial Backend

- No JIT, tracing, or tiered compilation.
- No native, LLVM, C, or wasm code emission; no `.o`/`.exe` output.
- No CPython C-API/ABI compatibility, no third-party C extensions, no cgo.
- No reference-count semantics, deterministic `__del__`, weakref fidelity, or `sys.getrefcount`.
- No exact `.pyc`/`marshal` compatibility; `.scbc` is Scute-specific and versioned.
- No free-threading or GIL emulation; `threading` and shared-state guarantees are deferred.
- No async event loop or full `asyncio` (suspension machinery is shared, scheduling is not).
- No `exec`/`eval` of arbitrary source, and no guarantee that writes through `locals()` affect fast
  locals.
- No frame introspection API (`sys._getframe`), debugger protocol, or Python-level `sys.settrace` in
  v0; hooks and metadata are reserved.
- No whole-program optimization, cross-module inlining, profile-guided optimization, or LTO.
- No DWARF/native debugger integration, crash minidumps, or sandbox/security guarantees.
- No bytecode stability promise across Scute versions; artifacts are gated by ABI version.
- No performance parity claim with CPython or native compilers; benchmarks are published as data.

## Revisit Triggers

Re-open this decision, or add a backend, when any of the following becomes true:

1. The benchmark suite shows dispatch or boxing dominating end-to-end time on representative
   workloads, with no cheap superinstruction/cache win left.
2. A stable typed IR and runtime ABI exist, and an AOT spike (C or LLVM) beats the interpreter by a
   margin that justifies the toolchain cost.
3. Untrusted plugins or browser/edge execution becomes a product requirement; evaluate wasm and
   wazero first.
4. C-extension or native-library interop becomes a requirement; this changes the runtime boundary and
   may force a C-ABI or cgo design.
5. Multi-core Python execution or a `threading` implementation becomes necessary; the GIL/no-GIL and
   shared-object story must be decided before optimizing the VM.
6. Generator, exception, or `settrace` overhead is shown to be pathological in real programs.
7. Packaging prebuilt runners for all supported platforms becomes a distribution burden; consider an
   AOT target or a self-contained bytecode container instead.
8. CPython 3.13/3.14 semantics (or a future Scute language version) invalidate IR assumptions such as
   comprehension scoping or exception groups.
