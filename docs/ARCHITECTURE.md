# Scute Architecture

Status: initial architecture, accepted with the foundation commit.
Decisions are recorded in [`docs/decisions/`](decisions/); research inputs in
[`docs/research/`](research/).

---

## 1. Scope and constraints

Scute compiles Python 3.12 source to a **native executable**. The compiler is
written in Go; the produced program is native machine code with a hand-written
assembly runtime. The frontend and `scute check` stay pure Go. Commands that
produce or run a program require `clang`, which is an accepted dependency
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

`internal/compiler` sequences these stages. Nothing else knows the full
pipeline. `scute build` and `scute compile` run the frontend, lower and verify
IR, emit textual LLVM IR and invoke `clang` to produce a native executable.
`scute run` performs the same build in a temporary location and executes the
result. `scute check` stops after semantic analysis and never
invokes the toolchain. The CLI contract is:

| Command | Pipeline depth | Output |
|---------|----------------|--------|
| `scute check FILE` | source → semantic analysis | diagnostics only; no toolchain needed |
| `scute build FILE` | full pipeline + LLVM IR + link | native executable |
| `scute compile FILE -o OUT` | full pipeline + LLVM IR + link | native executable at `OUT` |
| `scute run FILE` | build + execute | program stdout/stderr, exit status |

The native backend emits textual LLVM IR and links a per-target assembly runtime.
It implements the Phase 7 native subset and the Phase 8 optimiser/inline-cache
pipeline: module code, containers and slicing, comprehensions and lazy generator
expressions, f-strings, string operations, core builtins and container methods,
functions and closures, decorators, classes/instances/metaclasses, descriptors,
C3 MRO/`super()`, introspection, operator overloading, exceptions with chaining/
groups/tracebacks, `with`, `match`, generators and async iteration, local
modules/packages, big integers/exact numerics and the pinned native and
pure-Python standard-library subsets. macOS/arm64, macOS/amd64 (Rosetta),
Linux/arm64/amd64 and Windows/amd64 (PE, in CI) are executed targets; Windows
arm64 execution is not yet validated.
`docs/NATIVE.md` documents the contract; `docs/PHASE7_REPORT.md` and
`docs/PERFORMANCE.md` record the measured surface and performance. Unsupported
constructs fail explicitly.

`scute check` runs the implemented frontend (source, lexer, parser, semantic
analysis) and succeeds on valid programs. A missing toolchain is only an error
for commands that must produce or run a native executable.


---

## 3. Stage contracts

Each stage is a normal Go package with a concrete API and no generic "stage"
interface. The driver calls stages explicitly so the data flow is reviewable in
one file. There is no generic "backend" interface in the bootstrap; the driver
calls `native.Compile` explicitly.

| Stage | Input | Output | Invariants it guarantees | Must not do |
|-------|-------|--------|--------------------------|-------------|
| source | path or bytes | `*source.File` | immutable source bytes, BOM stripped, line index; encoding diagnostics available | parse or interpret |
| lexer | `*source.File` | token slice | every byte consumed, ranges ordered and non-overlapping, INDENT/DEDENT balanced | build AST or resolve names |
| parser | tokens | `ast.Module` | valid node shapes, spans on every node, recovery diagnostics | invent tokens or resolve names |
| semantic | AST | annotated AST + symbol tables | every name bound or diagnosed, scopes and cells known, MRO legal | rewrite control flow or infer types |
| lowering | annotated AST | `ir.Program` | explicit evaluation order, explicit exceptions, no host shortcuts | optimise |
| verifier | IR | IR or error | CFG and type invariants hold | repair IR |
| optimizer | verified IR | verified IR | observable behaviour unchanged | change diagnostics or evaluation order |
| native codegen | verified IR | textual LLVM IR and a native executable | deterministic IR, successful link, explicit unsupported-feature errors | parse Python or decode bytecode |
| toolchain | generated LLVM IR + assembly runtime | native executable | `clang` exits successfully; failures carry captured output | parse Python or silently fall back to a VM |
| runtime | native executable | program behaviour | kernel-syscall runtime for the supported native subset | parse source or load bytecode |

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
  Windows/amd64 and Windows/arm64. The runtime is selected by the requested
  target (`--target OS/ARCH`, defaulting to host `GOOS`/`GOARCH`). Cross-target
  builds use clang's `-target` triple and LLVM lld with embedded minimal
  Windows import libraries and a macOS `libSystem` stub (ADR-0014), so any
  supported target can be compiled from any supported host without a target
  SDK. Execution validation remains per host/runner.
- Generated code operates on 64-bit tagged `i64` values. The tag layout is owned
  by the runtime and documented in [NATIVE.md](NATIVE.md).
- The runtime is hand-written assembly per target under
  `internal/native/runtime/` (`darwin_arm64.s` today). It uses raw syscalls and
  does not call libc. On macOS, `libSystem` is linked only for the dynamic
  loader.
- LLVM IR is emitted as text so it can be inspected, diffed and golden-tested
  without LLVM bindings or cgo.
- Verifier failures and invalid generated LLVM IR are compiler bugs, not user
  errors. `clang` failures are operational errors carrying captured output.
- The implemented subset is the Phase 7 native surface documented in
  `docs/LANGUAGE_SUPPORT.md`; Phase 8 adds deterministic IR optimisation and
  inline caches. Features outside the documented subset fail explicitly.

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
  string, float, list and tuple. Iterators and ranges are boxed objects with a
  kind word. There is no `ScuteValue*`, C struct or C ABI.
- The runtime owns value storage, tags, globals, calls, printing and error
  reporting. Its contract is documented in [NATIVE.md](NATIVE.md).
- The runtime defines the entry point (`_start` on macOS/Linux, `scute_start` on
  Windows), runs the generated module, and exits through the platform exit path.
  `print` accepts positional arguments and uses the platform's write syscall on
  stdout; error messages use the stderr equivalent.
- Python errors use the cooperative channel (ADR-0012): converted helpers
  publish a pending exception, generated code branches to the matching handler
  or the function unwind edge, and built-in exception classes are type objects
  in the C3 MRO model. Explicit `raise`, chaining, groups and uncaught reporting
  work; uncaught reports carry file/line/function frames, cause chains and
  notes. `__traceback__`/frame objects and source-line echo are not emitted;
  `scute_rt_error` remains for internal diagnostics.
- macOS/arm64 is the primary validated target; macOS/amd64 (Rosetta) and Linux
  arm64/amd64 are executed targets. Windows PE linking/execution is exercised by
  the Windows CI test job; release artifacts still require separate
  verification. All six runtime targets are available for cross-compilation.
- The backend runs the documented Phase 7 subset in `LANGUAGE_SUPPORT.md`:
  containers, functions, closures, decorators, classes/inheritance/metaclasses,
  descriptors, operator overloading, introspection, exceptions/groups,
  `with`, `match`, generators and async iteration, imports/packages, big
  integers and the pinned native/pure-Python stdlib modules. Features outside
  that matrix fail explicitly.
- Container storage uses a general chunked bump allocator emitted as
  target-independent LLVM IR; it maps fresh chunks through the runtime as needed
  and never reclaims memory (ADR-0010). Float cells use a separate fixed pool.
  Sets iterate in insertion order rather than CPython hash order.
- No Go runtime, bytecode VM or C runtime is linked into the executable.
- Threads and the GIL: Scute does not implement a GIL. Concurrency is explicitly
  unsupported until documented.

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
  comparison stays byte-oriented.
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
- **New native target or toolchain**: extend target selection, syscall layer and
  toolchain discovery; keep generated code free of host-specific assumptions
  where possible.

---

## 13. Deliberate trade-offs

| Decision | Cost | Benefit | Revisit when |
|----------|------|---------|--------------|
| Textual LLVM IR instead of direct assembly | IR text is version-sensitive; LLVM IR is another interface | Portable instruction selection; inspectable output; runtime stays assembly | IR text becomes unmaintainable |
| Hand-written assembly runtime instead of C | Slower feature development; ABI/syscall details per target | No libc, no C runtime, full control of values and syscalls | Runtime maintenance dominates progress |
| Raw platform syscalls instead of libc | Platform-specific code; `errno` and stdio are unavailable | Minimal dependency; only `libSystem` for the loader on macOS | A second platform requires a syscall layer |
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
  comparison;
- there is no memory reclamation yet (bump allocator, no GC);
- traceback text carries frames/chains/notes but no source-line echo,
  `__traceback__` objects or nested uncaught group tree;
- no GIL and no `threading` until a concurrency model is designed;
- `id()` values are runtime handles, not CPython addresses;
- no CPython C-extension ABI;
- standard library coverage is a compiled subset, not the full CPython library;
- native executables are executed on macOS/arm64, macOS/amd64, Linux/arm64/amd64
  and Windows/amd64; Windows/arm64 execution is not yet validated.

None of these are implemented yet. They are listed so that no future
implementation accidentally claims otherwise.

---

## 16. References

- [ADR-0001: initial backend](decisions/0001-compilation-target.md) (superseded by ADR-0007)
- [ADR-0002: source spans and AST shape](decisions/0002-source-spans-and-ast.md)
- [ADR-0003: runtime object model and memory](decisions/0003-runtime-object-model.md)
- [ADR-0004: package layout and dependency direction](decisions/0004-package-layout.md)
- [ADR-0005: lexer token ranges and CPython tokenize fidelity](decisions/0005-lexer-token-ranges.md)
- [ADR-0007: native code generation](decisions/0007-native-codegen.md)
- [Native ABI](NATIVE.md)
- [Backend evaluation](research/backend-evaluation.md)
- [Frontend strategies](research/go-frontend-strategies.md)
- [Runtime design](research/runtime-design.md)
- [Testing strategy](research/testing-strategy.md)
- [Python language requirements](research/python-language-requirements.md)
