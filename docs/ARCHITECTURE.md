# Scute Architecture

Status: initial architecture, accepted with the foundation commit.
Decisions are recorded in [`docs/decisions/`](decisions/); research inputs in
[`docs/research/`](research/).

---

## 1. Scope and constraints

Scute compiles Python 3.12 source to a **native executable**. The compiler is
written in Go; the produced program is native machine code with a hand-written
assembly runtime plus target-independent LLVM IR helpers and optional
target-aware host bridges (filesystem/OS, FFI loader, libm) emitted only for
programs that use them. The frontend and `scute check` stay pure Go. Commands
that produce or run a program require `clang`, which is an accepted dependency
(ADR-0007).

The architecture must support, not postpone:

- dynamic typing, late binding and monkey patching;
- reference semantics and object identity;
- descriptors, metaprogramming and multiple inheritance with C3 MRO;
- closures and cells, generators and coroutines;
- exceptions with chaining, `finally`, and exception groups;
- modules and the import system;
- accurate source locations in every diagnostic and traceback;
- additional backends without frontend changes;
- incremental compilation and separate compilation of modules.

It must not:

- interpret source text directly at run time (execution consumes code produced
  by the compiler, never the AST);
- execute bytecode through a VM in the product path;
- transpile Python to Go;
- pretend unsupported features work;
- depend on CPython's C ABI.

The native backend is the only product backend. The previous bytecode packages
and the Go runtime were deleted; bytecode is not part of the compiler and there
is no VM fallback.


---

## 2. Compilation pipeline

```
                 +------------------+
  Python source  |  internal/source |  bytes, encoding validation, line index
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/lexer   |  tokens + trivia, INDENT/DEDENT
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/parser  |  internal/ast (byte ranges, no positions)
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/semantic|  symbols, scopes, bindings, cells, MRO
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/ir      |  typed CFG, SSA temporaries, frame slots
                 |   + verifier     |  invariants checked before the backend
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/optimizer|  deterministic IR pass pipeline
                 |   + literal       |  shared string-literal decoder
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/native  |  textual LLVM IR emitter
                 |  + runtime/      |  per-target hand-written assembly runtime
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | clang            |  compile IR, assemble runtime, link, executable
                 +------------------+
```

`internal/compiler` sequences these stages and builds the import graph between
the frontend and lowering. Nothing else knows the full pipeline. `scute build`
and `scute compile` run the frontend, resolve/compile the import graph, lower
and verify IR, emit textual LLVM IR and invoke `clang` to produce a native
executable. `scute run` performs the same build in a temporary location and
executes the result with forwarded program arguments. `scute check` stops after
semantic analysis and never resolves imports or invokes the toolchain. The CLI
contract is:

| Command | Pipeline depth | Output |
|---------|----------------|--------|
| `scute check FILE` | source → semantic analysis only | diagnostics only; no toolchain, import resolution or library opening |
| `scute build FILE` | full pipeline (import graph + LLVM IR) + link | native executable |
| `scute compile FILE -o OUT` | full pipeline (import graph + LLVM IR) + link | native executable at `OUT` |
| `scute run FILE [ARG...]` | build + execute with forwarded arguments | program stdout/stderr, exit status |

`Options` carries the source/filename plus `SearchPaths` (`-I`/`--import-path`,
`PYTHONPATH`), `LibraryPaths` (`--library-path`, `SCUTE_LIBRARY_PATH`), `Target`,
`ProgramArgs` and `WorkingDir`; `Result.IR` records the effective `SearchPaths`,
`LibraryPaths`, `NativeBindings` (FFI-backed modules) and `NativeModules`
(native modules such as `math` used for libm gating), while module metadata
carries package paths (all namespace portions), `__all__` and exports.

The native backend emits textual LLVM IR and links a per-target assembly runtime.
It implements the Phase 7 native subset, Phases 8–10 optimisation/portability,
and the completed Phase 11 import/ecosystem work: imports with `sys.path`/
`sys.modules`/`__import__`/`importlib`, multi-portion namespace packages,
embedded/installed pure packages, file I/O and bytes/bytearray, `sys` streams
and argv, `os`/`os.path`/environment/stat, `time.sleep`/ns clocks, the expanded
`math` surface with host-libm gating, pure-Python batches 4–6, and the
compiler-declared `_sdl2` SDL2 FFI binding with a Scute-native `pygame` package
(ADR-0015). macOS/arm64, macOS/amd64 (Rosetta), Linux/arm64/amd64 and
Windows/amd64/arm64 (PE, in CI) are executed targets.
`docs/NATIVE.md` documents the ABI, bridges and FFI seam; `docs/PHASE7_REPORT.md`
and `docs/PERFORMANCE.md` record historical measured surfaces/performance.
Unsupported constructs fail explicitly, including cross-target link cases for
bridges that need unavailable host libc/libm/loader metadata.

`scute check` runs the implemented frontend (source, lexer, parser, semantic
analysis) and succeeds on valid programs. A missing toolchain is only an error
for commands that must produce or run a native executable.


---

## 3. Stage contracts

Each stage is a normal Go package with a concrete API and no generic "stage"
interface. The driver calls stages explicitly so the data flow is reviewable in
one file. There is no generic "backend" interface yet; the driver calls
`native.Compile` explicitly.

| Stage | Input | Output | Invariants it guarantees | Must not do |
|-------|-------|--------|--------------------------|-------------|
| source | path or bytes | `*source.File` | immutable source bytes, BOM stripped, line index; encoding diagnostics available | parse or interpret |
| lexer | `*source.File` | token slice | every byte consumed, ranges ordered and non-overlapping, INDENT/DEDENT balanced | build AST or resolve names |
| parser | tokens | `ast.Module` | valid node shapes, spans on every node, recovery diagnostics | invent tokens or resolve names |
| semantic | AST | annotated AST + symbol tables | every name bound or diagnosed, scopes and cells known, MRO legal | rewrite control flow or infer types |
| lowering | annotated AST + resolved module graph | `ir.Program` | explicit evaluation order, explicit exceptions, compile-time import graph with package/all metadata, `SearchPaths`/`LibraryPaths`/`NativeBindings`/`NativeModules`, no host shortcuts | optimise |
| verifier | IR | IR or error | CFG and type invariants hold | repair IR |
| optimizer | verified IR | verified IR | observable behaviour unchanged | change diagnostics or evaluation order |
| native codegen | verified IR | textual LLVM IR and a native executable | target-aware deterministic IR, optional platform/FFI/libm bridges, successful link, explicit unsupported-feature and cross-link errors | parse Python or decode bytecode |
| toolchain | generated LLVM IR + assembly runtime + optional support assets | native executable | `clang` exits successfully; failures carry captured output; conditional libc/libm/loader flags by target and bridge needs | parse Python or silently fall back to a VM |
| runtime | native executable | program behaviour | raw-syscall/kernel32 assembly runtime plus emitted LLVM IR helpers and target-aware host bridges for the supported native subset | parse source or load bytecode |

Detailed per-stage contracts, including pre/post conditions and the diagnostics
each stage may emit, are in [COMPILER_PIPELINE.md](COMPILER_PIPELINE.md). The IR
shape and verifier invariants are specified in [IR.md](IR.md).

---

## 4. Diagnostics architecture

Diagnostics are values, not control flow. Stages accumulate them in
`diagnostics.Bag` and return a result; the driver decides whether to continue or
stop. Details:

- `pkg/diagnostics` owns `Severity`, `Position`, `Span`, `Diagnostic`, `Bag` and
  the renderer. It has no dependencies outside the standard library.
- A diagnostic carries a stable code (`SRC001`, `LEX004`, `SEM012`, …), a
  severity, a message, a span and optional notes. Codes are a compatibility
  surface: tests assert on them and documentation lists them.
- Tokens and AST nodes carry `source.Range` byte offsets, not line/column
  pairs. Positions are resolved against `source.File` when a diagnostic is
  emitted. This keeps nodes small and avoids duplicating line bookkeeping
  (ADR-0002).
- Accumulation is capped (`diagnostics.DefaultLimit`) so pathological input
  cannot exhaust memory or flood the terminal. Truncation is itself reported.
- Output is deterministic and sorted by source position; rendered form is
  tested with exact-string goldens.
- Error recovery belongs to the producing stage: the parser synchronises at
  statement boundaries, the verifier reports the first broken invariant with
  full context. Secondary errors caused by a primary error are suppressed
  rather than cascaded.

Operational failures (unreadable file, cancelled context, internal bug) are Go
errors, not diagnostics. A non-zero exit status means either diagnostics with
error severity or an operational error; the CLI distinguishes them in wording,
not in exit code (see [COMPILER_PIPELINE.md](COMPILER_PIPELINE.md#12-cli-contract)).

---

## 5. AST architecture

- Interface-based hierarchy with an embedded `Base` value carrying
  `source.Range`. Interfaces (`ast.Node`, `ast.Expr`, `ast.Stmt`, …) make
  invalid node shapes unrepresentable and keep node sizes small.
- `async` is folded into boolean fields on `FunctionDef`, `For` and `With`
  instead of duplicating every node type for async variants. This is a
  deliberate internal divergence from CPython's AST and is documented in the
  package.
- Constants carry a value plus an explicit constant kind so that `True` and `1`
  are distinguishable. Integers are arbitrary precision, not strings.
- Traversal is a central pre-order `ast.Walk` with pruning; child order is
  source order for deterministic dumps. There are no per-node `Accept` methods.
- A stable `ast.Print` dump is the golden-test and debugging format. It prints
  field names and hides positions unless requested.
- The AST has no unparser: parentheses, comments and f-string layout are gone.
  Formatting, if ever added, must work from tokens and trivia.
- Node construction is the parser's job. No other package builds AST nodes.

---

## 6. Semantic model

Semantic analysis produces an annotated AST plus explicit symbol tables. It
does not lower code and does not infer types.

- Scopes: module, function, lambda, class, comprehension, and the implicit
  scopes CPython creates (annotation scopes for PEP 695 aliases, `__class__`
  cell). Class scope's unusual visibility rules are modelled explicitly.
- Bindings: every name occurrence resolves to a `Binding` with a kind (local,
  cell, free, global, builtin, imported, parameter, pattern capture) and a
  definition range. Unresolved names produce diagnostics only when Python would
  raise at run time — name resolution errors are runtime errors, not compile
  errors, unless they are statically provable.
- Closures: free variables and cells are computed here and carried into IR, so
  the backend never reasons about Python scoping.
- Classes: bases are evaluated in source order; metaclass selection happens at
  run time in CPython, so the compiler records what it can prove and defers the
  rest to runtime helpers. C3 MRO is computed by the runtime; the compiler uses
  it only for static checks it can justify.
- Validation: definite syntactic rules (duplicate parameters, invalid targets,
  `return` outside a function, `await` outside `async`, `break` outside a loop,
  `nonlocal` without a binding) are compile-time diagnostics.
- Outputs: symbol tables, per-function metadata (parameter layout, cell list,
  generator/coroutine kind), qualified names, class metadata/static C3, and
  annotation graphs. These are consumed by lowering and codegen, not by the
  runtime's dynamic decisions.

---

## 7. IR architecture

The IR is target-independent and typed. It is *not* bytecode and not LLVM IR:
LLVM IR is a backend artifact and a poor optimization vehicle. See ADR-0007.

- Control-flow graph of basic blocks with explicit terminators.
- SSA temporaries for values plus explicit frame slots for mutable locals and
  cells. Python locals are not SSA values when they can be observed or rebound
  across calls, so frame slots are first class.
- `Dyn` is a first-class type. Specialised types (`Int`, `Float`, `Bool`,
  `Str`, `Tuple`, …) may appear only where semantics prove them; the optimizer
  may refine and must not assume.
- Every may-raise operation has an explicit unwind edge or handler region.
  Backends must never rely on Go panics for Python exceptions.
- Generator `yield`/`resume` is an IR-level protocol with typed state slots, not
  a host coroutine convention.
- Every instruction and terminator has a source range; debug line tables are
  derived from IR, so tracebacks can be accurate.
- A verifier runs before every backend and checks CFG well-formedness,
  dominance, terminator rules, slot/type consistency, use-before-definition,
  closure and exception-region validity. Backends may assume verified input.
- Textual IR dumps are deterministic and used as goldens.

IR shape details, opcode fields and verifier invariants are documented in
[docs/IR.md](IR.md); the guarantees above are the boundary the frontend and
backends rely on.

---

## 8. Backend architecture

The product backend compiles verified IR to **textual LLVM IR**, then invokes
`clang` to compile it, assemble the target runtime and link a native executable:

```
Verified IR -> native backend -> LLVM IR (.ll) -> clang + runtime.s -> executable
```

`native.Compile` receives only verified IR and options. It does not see the AST,
symbol tables, source files or the filesystem. The driver owns output paths and
temporary files. The generated LLVM IR is deterministic for identical input and
options.

- The target matrix is macOS/arm64, macOS/amd64, Linux/arm64, Linux/amd64,
  Windows/amd64 and Windows/arm64. The runtime and emitter bridges are selected
  by the requested target (`--target OS/ARCH`, defaulting to host
  `GOOS`/`GOARCH`). Cross-target builds use clang's `-target` triple and LLVM
  lld with embedded minimal Windows import libraries and a macOS `libSystem`
  stub (ADR-0014), so supported simple programs can be compiled from any
  supported host without a target SDK. Optional bridges impose explicit
  cross-link restrictions: non-host POSIX platform-bridge programs, Linux FFI
  cross-builds and math/libm programs for Windows/non-host targets fail before
  `clang` runs (§9). Execution validation remains per host/runner.
- Generated code operates on 64-bit tagged `i64` values. Primitive tags and
  boxed kinds (0–38, including bytes/bytearray/file/stat/`native_pointer`) are
  owned by the runtime/emitter contract and documented in [NATIVE.md](NATIVE.md).
- The runtime is hand-written assembly per target under
  `internal/native/runtime/` (six files). It uses raw syscalls/kernel32 calls
  and does not call libc for simple programs. Target-aware LLVM IR helpers
  provide the Python value model; optional bridges emitted only when used call
  host POSIX/libSystem/libc (file/OS), kernel32 (Windows file/OS/loader),
  `dlopen`/`dlsym` (POSIX FFI loader) and libm (extended math). On macOS,
  `libSystem` is linked for dyld and serves the POSIX bridge when needed;
  Linux host builds add `-lc`/`-ldl`/`-lm` conditionally. Unused bridges are
  compiled as stubs with no external symbols.
- FFI follows ADR-0015: trusted compiler-owned binding declarations
  (`internal/native/ffi_bindings.go`, currently `_sdl2` over SDL2) define
  library candidates, struct layouts and typed C signatures. The emitter
  validates declarations, emits loader/wrapper/binder helpers and marshals
  values through boxed kind-38 pointer handles; Python code cannot choose
  libraries, symbols or signatures. The binding surface is intentionally narrow
  (no variadics, callbacks/function pointers, unions, bitfields, complex/
  long-double/SIMD or nested by-value structs).
- LLVM IR is emitted as text so it can be inspected, diffed and golden-tested
  without LLVM bindings or cgo.
- Verifier failures and invalid generated LLVM IR are compiler bugs, not user
  errors. `clang` failures are operational errors carrying captured output.
  Bridge/link-planning failures (for example math on Windows) are explicit
  unsupported errors before invoking `clang`.
- The implemented subset is the current native surface documented in
  `docs/LANGUAGE_SUPPORT.md` (Phase 7 language, Phase 8 optimisation, Phase 11
  imports/stdlib/file/OS/bytes/FFI/pygame). Features outside the documented
  subset fail explicitly.

The backend is a concrete package (`internal/native`) so future backends
(WebAssembly, another native target) can consume the same verified IR without
changing the frontend. Bytecode is not a backend target.

**Removed packages.** `internal/bytecode`, the bytecode implementation that
previously lived in `internal/codegen`, `internal/vm`, `internal/irvm` and the
Go `internal/runtime` have been deleted. The previous `.scbc` artifact format
has no compatibility promise and is not accepted as input.

---

## 9. Runtime architecture

A native executable contains a hand-written assembly runtime for its target that
provides the bootstrap value model.

- Values are 64-bit tagged words distinguishing integer, boolean, `None`,
  string, float, list and tuple; boxed objects carry kinds 8–38 including
  iterators/ranges/slices, containers, functions/types/instances, methods,
  exceptions, generators/coroutines/async generators, big integers, modules,
  descriptors, bytes (34), bytearray (35), file/stream (36), `os.stat_result`
  (37) and FFI `native_pointer` handles (38). There is no `ScuteValue*`, C
  struct or public C ABI for host callers.
- The runtime owns value storage, tags, globals, calls, printing, clocks,
  argv capture and error reporting. Its contract is documented in
  [NATIVE.md](NATIVE.md).
- The runtime defines the entry point (`_start` on macOS/Linux, `scute_start` on
  Windows), captures `argc`/`argv` (Windows parses `GetCommandLineA` in emitted
  IR), runs the generated module, and exits through the platform exit path.
  `print` supports `sep`/`end`/`file`/`flush` with stdout raw writes or
  file/user-object writes; error messages use stderr.
- Python errors use the cooperative channel (ADR-0012): converted helpers
  publish a pending exception, generated code branches to the matching handler
  or the function unwind edge, and built-in exception classes are type objects
  in the C3 MRO model. Explicit `raise`, chaining, groups and uncaught reporting
  work; uncaught reports carry file/line/function frames, cause chains and
  notes. `__traceback__`/frame objects and source-line echo are not emitted;
  `scute_rt_error` remains for internal diagnostics and a few legacy arity
  paths.
- The runtime plus emitted IR helpers implement the documented Phase 11 subset
  in `LANGUAGE_SUPPORT.md`: containers, functions/closures/decorators,
  classes/inheritance/metaclasses/descriptors/operators/introspection,
  exceptions/groups, `with`, `match`, generators and async iteration, big
  integers/exact numerics, bytes/bytearray, file I/O and streams, `os`/
  `os.stat_result`/`os.environ`/`os.path`, `time` sleep/ns clocks, expanded
  `math` (libm-gated), import system with `sys.path`/`sys.modules`/`__import__`/
  `importlib`, multi-portion namespace packages, embedded/installed pure-Python
  packages, `_sdl2` FFI and the `pygame` package subset. Features outside that
  matrix fail explicitly.
- Target-aware bridges: generated file/OS helpers call a POSIX bridge
  (`libSystem`/host libc) or a Windows kernel32 bridge; FFI modules use the
  platform loader with explicit-root/default root search and eager symbol
  resolution; math helpers emit libm calls only when `math` is reachable. Unused
  bridges are stubs, keeping simple programs free of libc/libm/loader
  references and SDK-free for cross-linking. Cross-target planning rejects
  unsupported bridge requirements with explicit errors before `clang`.
- macOS/arm64 is the primary validated target; macOS/amd64 (Rosetta), Linux
  arm64/amd64 and Windows amd64/arm64 are executed targets in CI. All six
  runtime targets are available for cross-compilation within the bridge limits.
- Container storage uses a general chunked bump allocator emitted as
  target-independent LLVM IR; it maps fresh chunks through the runtime as needed
  and never reclaims memory (ADR-0010). Float cells use a separate fixed pool.
  Bytes are inline immutable payloads; bytearrays keep a stable header around a
  growable buffer; sets iterate in insertion order rather than CPython hash
  order. SDL2 resources/windows are owned by the pygame wrapper and released on
  explicit close/quit or process exit, not by finalizers.
- No Go runtime, bytecode VM or general C runtime is linked into the executable.
  Optional bridge calls to host libraries are confined to emitted LLVM helpers.
- Threads and the GIL: Scute does not implement a GIL. Concurrency, FFI
  callbacks and foreign-thread entry are explicitly unsupported.

`docs/LANGUAGE_SUPPORT.md` tracks the native subset; everything else fails
explicitly. `docs/COMPATIBILITY.md` records every deliberate divergence.

---

## 10. Memory management

- The assembly runtime owns all memory reachable from native code. Go's garbage
  collector plays no part in a native executable.
- Allocation uses a general chunked bump allocator (`mmap`/`VirtualAlloc`) that
  never reclaims memory; a reclaiming memory-management strategy remains an open
  follow-up. Lifetime behaviour and reclamation are not a compatibility claim.
- Object identity is handle identity. Interning for `None`, `True`, `False`,
  small integers and strings is not yet a compatibility claim.
- Strings store UTF-8 bytes; indexing, slicing and `len` use code points while
  comparison stays byte-oriented. Bytes/bytearray store byte strings with only
  UTF-8/ASCII/Latin-1 codecs and the documented method/error-handler subset.
- Objects allocated by the runtime (including bytes/bytearray payloads, file/stat
  records and pointer-handle boxes) are never reclaimed; FFI-owned SDL2
  resources require explicit `close()`/`pygame.quit()` and pointer handles have
  no lifetime tracking.
- Memory limits, finalizer timing and `__del__` are documented divergences.


---

## 11. Determinism, reproducibility and incremental compilation

- Generated LLVM IR is deterministic: no map iteration order, no timestamps, no
  absolute paths, stable symbols. Goldens depend on this.
- The final executable is the output of `clang` and the platform linker. It may
  embed toolchain- and platform-specific metadata, so byte-identical executables
  are not promised. Tests assert program behaviour and LLVM IR contents.
- Native executables are platform- and toolchain-specific. There is no portable
  artifact format to keep compatible.
- Incremental compilation is a future concern: compiled units can be cached by
  source hash, compiler version and options without changing the frontend.
- Compilation units are independent below the module level; that keeps future
  parallel compilation possible without redesign.

---

## 12. Extension points

- **New backend**: add a package that consumes verified IR, with no frontend
  change.
- **New optimisation**: add an IR pass to the optimizer pipeline with
  equivalence tests. No grammar or runtime change.
- **New builtin/type**: add runtime routines and tagged values in the assembly
  runtime, then expose them to generated code; add differential fixtures.
- **New syntax version**: extend lexer/parser/AST behind feature gates, update
  `docs/LANGUAGE_SUPPORT.md`, and keep the IR stable where semantics allow.
- **New diagnostic**: allocate a code range in the owning package, document the
  code, test the exact rendering.
- **New native target or toolchain**: extend target selection, syscall layer,
  runtime entry/argv/clock support and toolchain discovery; add or adapt the
  target-aware platform bridge and link flags; keep simple-program emission
  free of host-specific assumptions where possible.
- **New native binding (ADR-0015)**: add a compiler-owned binding declaration
  (library candidates, struct layouts, typed functions), validate its C-shape
  subset, and rely on the emitted loader/wrapper/binder seam. Python code must
  not gain arbitrary `dlopen`/`dlsym` access; new SDL satellite libraries
  (SDL2_ttf/SDL2_mixer/SDL2_image) need explicit declarations and tests.
- **New platform bridge primitive**: add the signature to the bridge model and
  implement it for POSIX and Windows bridges, keeping the unused-bridge stubs
  and cross-target planning restrictions accurate.

---

## 13. Deliberate trade-offs

| Decision | Cost | Benefit | Revisit when |
|----------|------|---------|--------------|
| Textual LLVM IR instead of direct assembly | IR text is version-sensitive; LLVM IR is another interface | Portable instruction selection; inspectable output; runtime stays assembly | IR text becomes unmaintainable |
| Hand-written assembly runtime instead of C | Slower feature development; ABI/syscall details per target; optional host bridges add C-ABI adapters | No general C runtime, full control of core values/syscalls, simple programs stay dependency-free | Runtime maintenance dominates progress |
| Raw platform syscalls plus narrow host bridges instead of a libc runtime | Platform-specific bridge code per target; bridge calls are conditional and cannot cover arbitrary libc APIs | Minimal simple-program dependency while file/OS, FFI and math use real host primitives only when needed | A target needs a new primitive or host ABI not covered by the bridge |
| Compiler-owned FFI declarations instead of an arbitrary FFI surface | Every binding/library is part of the compiler and needs validation/tests | Capability-granted C-ABI seam (ADR-0015) without exposing raw `dlopen`/symbol lookup to Python | A required native library needs a new declared binding |
| Runtime memory strategy deferred | Finalizer timing and limits undefined | Avoids committing before the value model settles | A long-running or memory-constrained workload is required |
| Byte offsets in AST | Need a `File` to render positions | Compact, copyable nodes; no duplicated bookkeeping | Never, unless positions become a hot path |
| Concrete stage APIs, not a stage framework | Driver names stages explicitly | Readable data flow, no premature abstraction | A second pipeline (REPL, LSP) needs the same sequence |
| Diagnostics as values | Callers must check `HasErrors` | Multiple errors, recovery, testability | Never |

---

## 14. Known risks

| Risk | Impact | Mitigation |
|------|--------|------------|
| `clang` missing, incompatible or version-drifted | Builds fail or IR is rejected | Discovery, version check, captured output, CI matrix on supported toolchains |
| LLVM IR text drift between versions | Generated modules stop compiling | Pin a minimum clang version; golden IR; test on CI platforms |
| Target runtime/link-flag mismatch | Link or runtime crashes | Explicit target selection maps each `GOOS`/`GOARCH` to one embedded runtime, LLVM triple and linker input set; cross-target header tests and CI per host/target |
| Assembly runtime register/syscall bugs | Crashes or wrong values | Assembly runtime tests, ABI-focused tests, end-to-end execution |
| Native subset regression versus the retired VM | Previously working programs stop running | Re-baseline fixtures; publish native conformance counts; no fallback claims |
| String semantics (UTF-8 byte storage, codepoint indexing) | Wrong `len`, slicing, comparison | Dedicated differential fuzzing; explicit encoding layer |
| Exception × generator × `finally` interaction | Wrong unwinding, hung generators | IR-level exception regions, targeted fixtures, native runtime tests |
| Integer exactness and floor division signs | Plausible wrong numbers | Sign-matrix property tests against CPython |
| Scope model (class scope, comprehensions, walrus) | Miscompiled closures | Semantic golden dumps plus CPython behaviour fixtures |
| Performance expectations | Perceived failure versus CPython | Publish benchmarks honestly; optimise after correctness |
| Scope creep toward "just enough Python" | Unmaintainable shortcuts | Roadmap gates, compatibility matrix, ADR discipline |

---

## 15. Divergences from CPython

Scute targets CPython-observable behaviour. Where a divergence is deliberate it
is recorded in `docs/COMPATIBILITY.md` and referenced from the affected row of
[LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md). Planned divergences to be resolved
during implementation:

- unsupported constructs fail with explicit errors rather than falling back to
  another executor (see `LANGUAGE_SUPPORT.md`/`COMPATIBILITY.md`);
- strings store UTF-8 bytes with codepoint indexing but byte-oriented
  comparison; bytes/bytearray support only the documented codecs/methods;
- there is no memory reclamation yet (bump allocator, no GC); SDL2 resources
  require explicit close/quit;
- traceback text carries frames/chains/notes but no source-line echo,
  `__traceback__` objects or nested uncaught group tree;
- no GIL, `threading`, timers or FFI callbacks until a concurrency model is
  designed;
- `id()` values are runtime handles, not CPython addresses;
- no CPython C-extension ABI; expansion happens only through compiler-owned
  Scute-native FFI bindings (`_sdl2`) and the `pygame` subset, not upstream
  CPython wheels;
- standard library coverage is a compiled pinned subset covering the modules
  listed in `STDLIB.md`, not the full CPython library; dynamic imports cannot
  discover files not compiled into the artifact;
- file I/O is unbuffered with no newline translation and restricted path/option
  forms; `os.stat` uses integer-second timestamps (Windows zeros much metadata);
  `os.environ` is a plain dict with limited OS-environment synchronization;
- math uses host libm for extended helpers and is unavailable on Windows or
  non-host cross builds; Linux-target FFI cross-builds and non-host POSIX
  file/OS programs fail explicitly;
- native executables are executed on macOS/arm64, macOS/amd64, Linux/arm64/amd64,
  Windows/amd64 and Windows/arm64; all six host targets are exercised by CI.

These are current deliberate divergences or explicit boundaries, recorded so
no future implementation accidentally claims otherwise. The authoritative
per-feature list is `LANGUAGE_SUPPORT.md` and `COMPATIBILITY.md`.

---

## 16. References

- [ADR-0001: initial backend](decisions/0001-compilation-target.md) (superseded by ADR-0007)
- [ADR-0002: source spans and AST shape](decisions/0002-source-spans-and-ast.md)
- [ADR-0003: runtime object model and memory](decisions/0003-runtime-object-model.md)
- [ADR-0004: package layout and dependency direction](decisions/0004-package-layout.md)
- [ADR-0005: lexer token ranges and CPython tokenize fidelity](decisions/0005-lexer-token-ranges.md)
- [ADR-0007: native code generation](decisions/0007-native-codegen.md)
- [ADR-0014: cross-compilation](decisions/0014-cross-compilation.md)
- [ADR-0015: native extensions and FFI](decisions/0015-native-extensions.md)
- [Native ABI](NATIVE.md)
- [Backend evaluation](research/backend-evaluation.md)
- [Frontend strategies](research/go-frontend-strategies.md)
- [Runtime design](research/runtime-design.md)
- [Testing strategy](research/testing-strategy.md)
- [Python language requirements](research/python-language-requirements.md)
