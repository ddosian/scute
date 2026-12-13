# Scute Architecture

Status: initial architecture, accepted with the foundation commit.
Decisions are recorded in [`docs/decisions/`](decisions/); research inputs in
[`docs/research/`](research/).

---

## 1. Scope and constraints

Scute compiles Python 3.12 source to an artifact executed by the Scute runtime.
It is written in Go and must stay buildable with the standard Go toolchain and
no cgo in the default configuration.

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

- interpret source text directly at run time (execution consumes bytecode
  produced by the compiler, never the AST);
- transpile Python to Go;
- pretend unsupported features work;
- depend on CPython's C ABI.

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
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/codegen |  codegen.Backend (bytecode first)
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | .scbc module     |  versioned bytecode + constants + debug info
                 +---------+--------+
                           |
                           v
                 +------------------+
                 | internal/runtime |  object model, VM, imports, builtins
                 +------------------+
```

`internal/compiler` sequences these stages. Nothing else knows the full
pipeline. The CLI maps commands onto driver methods:

| Command | Pipeline depth | Output |
|---------|----------------|--------|
| `scute check FILE` | source → semantic analysis | diagnostics only |
| `scute compile FILE` | full pipeline | `.scbc` artifact (planned) |
| `scute run FILE` | full pipeline + execution | program stdout/stderr, exit status |

The current implementation stops after lexical analysis and reports the parser
as the first missing stage explicitly.

---

## 3. Stage contracts

Each stage is a normal Go package with a concrete API and no generic "stage"
interface. The driver calls stages explicitly so the data flow is reviewable in
one file. The only planned such interface is `codegen.Backend`, once the
backend exists.

| Stage | Input | Output | Invariants it guarantees | Must not do |
|-------|-------|--------|--------------------------|-------------|
| source | path or bytes | `*source.File` | immutable source bytes, BOM stripped, line index; encoding diagnostics available | parse or interpret |
| lexer | `*source.File` | token slice | every byte consumed, ranges ordered and non-overlapping, INDENT/DEDENT balanced | build AST or resolve names |
| parser | tokens | `ast.Module` | valid node shapes, spans on every node, recovery diagnostics | invent tokens or resolve names |
| semantic | AST | annotated AST + symbol tables | every name bound or diagnosed, scopes and cells known, MRO legal | rewrite control flow or infer types |
| lowering | annotated AST | `ir.Program` | explicit evaluation order, explicit exceptions, no host shortcuts | optimise |
| verifier | IR | IR or error | CFG and type invariants hold | repair IR |
| optimizer | verified IR | verified IR | observable behaviour unchanged | change diagnostics or evaluation order |
| codegen | verified IR | artifact | deterministic bytes, valid module format | read the AST or filesystem |
| runtime | artifact | program behaviour | Python semantics for supported features | parse source |

Detailed per-stage contracts, including pre/post conditions and the diagnostics
each stage may emit, are in [COMPILER_PIPELINE.md](COMPILER_PIPELINE.md).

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
  generator/coroutine kind), qualified names, and annotation graphs. These are
  consumed by lowering and codegen, not by the runtime's dynamic decisions.

---

## 7. IR architecture

The IR is target-independent and typed. It is *not* bytecode: bytecode is a
backend artifact and a poor optimization vehicle. See ADR-0001.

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

IR shape details and invariants will be finalized in `docs/IR.md` in Phase 4;
the guarantees above are the boundary the frontend and backends rely on.

---

## 8. Backend architecture

The first backend compiles verified IR to Scute bytecode (`SCBC`) packaged in a
versioned `.scbc` module. The runtime executes that bytecode.

```
Verified IR -> codegen.Backend -> Artifact (Kind, ABI, Manifest) -> writer
```

`codegen.Backend` receives only verified IR and options. It does not see the
AST, symbol tables, source files or the filesystem. The driver owns output
paths and atomic writes. Compilation is deterministic for identical inputs and
options.

The bytecode VM is stack-based. Rationale: a stack machine is easy to verify,
to debug and to implement correctly, and Python's evaluation model maps onto it
naturally. It is explicitly *not* the optimization representation; performance
work happens on the IR and with inline-cache slots and superinstructions.
CPython 3.11+ uses a register-based design for speed; adopting registers is a
possible future backend optimization, gated on measurements (ADR-0001).

Module format v1 (planned) contains a magic value, format version, runtime ABI
requirements, a constant pool, code objects, exception tables, import/export
manifests and a debug line table. The loader validates everything it reads and
reports corruption as a diagnostic, never a panic.

The seam exists so that later backends (C, LLVM, WebAssembly) can consume the
same verified IR. Those backends are not implemented, and the documentation does
not claim they are.

---

## 9. Runtime architecture

The runtime is a separate package that consumes bytecode. It never imports the
parser, AST, semantic analysis or compiler.

- Values are heap-allocated Go objects behind a uniform `Object` interface, with
  concrete pointer types (`*Int`, `*Str`, `*List`, …). Type objects hold slot
  tables for protocols, so descriptors, operator overloading and monkey patching
  work like Python rather than like Go interfaces. See ADR-0003.
- Memory is owned by Go's garbage collector. Scute does not emulate reference
  counting. Consequences — `__del__` timing, `sys.getrefcount`,
  `id()` stability, weak references — are documented divergences, not silent
  differences. The plan is to drain a finalizer queue at VM safepoints so
  `__del__` runs deterministically between bytecodes (ADR-0003).
- Frames are heap-allocated values with locals, cells, an operand stack, a
  pending-exception slot and a generator state. Heap frames make generators and
  tracebacks straightforward and bound Go stack usage; Python's recursion limit
  is enforced explicitly with `RecursionError`.
- Python exceptions are values carried by the VM, not Go panics. VM
  dispatch returns either a value or a pending exception, and unwinding consults
  the code object's exception table. Go panics are reserved for runtime bugs and
  are recovered at the interpreter boundary.
- Generators are resumable frame state machines, not goroutines: deterministic,
  cheap, and compatible with `send`/`throw`/`close` and `yield from`.
- Threads and the GIL: Scute does not implement a GIL. Concurrency semantics
  will be documented when threads are supported; until then, thread support is
  explicitly unsupported.
- Builtins are implemented in Go and exposed through the same object protocol as
  user code. Pure-Python standard library modules are compiled by Scute when
  the import system supports them.

No part of the runtime is implemented yet; this section fixes the contracts the
implementation must satisfy.

---

## 10. Memory management

- Go GC owns all memory. No manual frees, no refcount field.
- Object identity is pointer identity for mutable and immutable objects alike;
  small-integer and string interning must preserve CPython-observable `is`
  behaviour where CPython guarantees it (for example `None`, `True`, `False`,
  small int caching) and must not be relied on where CPython does not guarantee
  it.
- Immutable values (`str`, `bytes`, `tuple`, `frozenset`, big integers) are
  never mutated in place.
- Containers may over-allocate, but capacity is not observable through Python.
- Memory limits, finalizer timing and `__del__` are documented divergences.
- Leaks are bugs; the runtime test suite includes allocation-growth checks for
  long-running loops once the VM exists.

---

## 11. Determinism, reproducibility and incremental compilation

- Compiler output is deterministic: no map iteration order, no timestamps, no
  absolute paths in artifacts. Goldens depend on this.
- Module artifacts carry content hashes so future incremental builds can detect
  stale dependencies. Incremental compilation is a Phase 9 concern, but the
  artifact format must permit it from v1.
- Compilation units are independent below the module level; that keeps future
  parallel compilation possible without redesign.

---

## 12. Extension points

- **New backend**: implement `codegen.Backend` over verified IR. No frontend
  change.
- **New optimisation**: add an IR pass to the optimizer pipeline with
  equivalence tests. No grammar or runtime change.
- **New builtin/type**: add runtime objects and register them in the builtins
  table; add differential fixtures.
- **New syntax version**: extend lexer/parser/AST behind feature gates, update
  `docs/LANGUAGE_SUPPORT.md`, and keep the IR stable where semantics allow.
- **New diagnostic**: allocate a code range in the owning package, document the
  code, test the exact rendering.
- **New module format version**: bump the format version, keep the loader able
  to reject unsupported versions with a clear message.

---

## 13. Deliberate trade-offs

| Decision | Cost | Benefit | Revisit when |
|----------|------|---------|--------------|
| Bytecode VM as first backend | Lower peak performance than native code | Fast iteration on semantics; pure Go; easy debugging | Dispatch/boxing dominates benchmarks (ADR-0001) |
| Go GC instead of refcounting | `__del__`/`id()`/refcount differences | Correct memory safety, far less complexity | CPython-observable lifetime becomes required |
| Stack-based bytecode | More instructions than registers | Simpler verifier, loader and VM | VM profiling shows stack traffic dominating |
| Byte offsets in AST | Need a `File` to render positions | Compact, copyable nodes; no duplicated bookkeeping | Never, unless positions become a hot path |
| Concrete stage APIs, not a stage framework | Driver names stages explicitly | Readable data flow, no premature abstraction | A second pipeline (REPL, LSP) needs the same sequence |
| Diagnostics as values | Callers must check `HasErrors` | Multiple errors, recovery, testability | Never |

---

## 14. Known risks

| Risk | Impact | Mitigation |
|------|--------|------------|
| String semantics (UTF-8 storage, codepoint indexing, surrogates) | Wrong `len`, slicing, hashing | Dedicated differential fuzzing; explicit encoding layer |
| Exception × generator × `finally` interaction | Wrong unwinding, hung generators | IR-level exception regions, targeted fixtures, VM state tests |
| Monkey patching invalidating caches | Silent wrong answers | Conservative caches, invalidation tests, disable caches in debug mode |
| Integer exactness and floor division signs | Plausible wrong numbers | Sign-matrix property tests against CPython from Phase 5 |
| Scope model (class scope, comprehensions, walrus) | Miscompiled closures | Semantic golden dumps plus CPython behaviour fixtures |
| Performance expectations | Perceived failure versus CPython | Publish benchmarks honestly; optimise after correctness |
| Scope creep toward "just enough Python" | Unmaintainable shortcuts | Roadmap gates, compatibility matrix, ADR discipline |

---

## 15. Divergences from CPython

Scute targets CPython-observable behaviour. Where a divergence is deliberate it
is recorded in `docs/COMPATIBILITY.md` (created when the first divergence
lands) and referenced from the affected row of
[LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md). Planned divergences to be resolved
during implementation:

- no GIL and no `threading` until a concurrency model is designed;
- garbage-collection-driven `__del__` timing instead of refcount timing;
- `id()` values are Go pointers, not CPython addresses;
- no CPython C-extension ABI;
- standard library coverage is a compiled subset, not the full CPython library;
- traceback formatting will match structure (file, line, function, source line)
  but not byte-for-byte CPython text until proven.

None of these are implemented yet. They are listed so that no future
implementation accidentally claims otherwise.

---

## 16. References

- [ADR-0001: initial backend](decisions/0001-compilation-target.md)
- [ADR-0002: source spans and AST shape](decisions/0002-source-spans-and-ast.md)
- [ADR-0003: runtime object model and memory](decisions/0003-runtime-object-model.md)
- [ADR-0004: package layout and dependency direction](decisions/0004-package-layout.md)
- [ADR-0005: lexer token ranges and CPython tokenize fidelity](decisions/0005-lexer-token-ranges.md)
- [Backend evaluation](research/backend-evaluation.md)
- [Frontend strategies](research/go-frontend-strategies.md)
- [Runtime design](research/runtime-design.md)
- [Testing strategy](research/testing-strategy.md)
- [Python language requirements](research/python-language-requirements.md)
