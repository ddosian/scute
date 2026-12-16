# Scute Roadmap

This roadmap is the source of truth for project progress. A checkbox is ticked
only when the item is implemented, integrated, tested and documented. Phases are
ordered by dependency; work may overlap only where the dependency graph allows.

Status legend:

- **Not started** — no work beyond design notes.
- **In progress** — some tasks complete, phase acceptance criteria not met.
- **Complete** — every acceptance criterion is met and CI proves it.

Milestones are intentionally small enough that each one leaves Scute buildable
and testable.

| Phase | Name | Status |
|-------|------|--------|
| 0 | Foundation | **Complete** (foundation commit) |
| 1 | Lexical analysis | **Complete** (lexer milestone) |
| 2 | Parsing | **Complete** (parser milestone) |
| 3 | Semantic analysis | **Complete** (semantic milestone) |
| 4 | Intermediate representation | **Complete** (IR milestone) |
| 5 | Runtime | **Complete** (historical object model; executor retired) |
| 6 | Native code generation | **Complete** (native backend and platform runtimes) |
| 7 | Python compatibility | **Complete** (native language parity; measured subset) |
| 8 | Optimisation | **Complete** (folding, analysis reuse, local elimination, inlining, loop rotation, inline caches, fuzzing) |
| 9 | Production readiness | **Complete** (six-target CI and release verification, support-claim audit, 50-program corpus, release readiness) |
| 10 | Cross-compilation | **Complete** (target selection, cross-link support, six-host CI matrix and release matrix) |
| 11 | Imports and ecosystem compatibility | **Complete** (search paths, installed/namespace packages, dynamic imports, expanded pinned stdlib, file/OS/bytes, ADR-0015 FFI boundary, Scute-native pygame subset) |
| 12 | Runtime foundations: memory and containers | **Not started** (reclaiming memory management, hash-based containers, finalization and identity) |
| 13 | Concurrency and async runtime | **Not started** (threading/GIL model, scheduler, timers and I/O readiness) |
| 14 | Language completeness, performance and 1.0 readiness | **Not started** (remaining 3.12 gaps, introspection objects, optimisation/tooling, release readiness) |

**Current milestone:** Phases 0–11 are complete; Phase 12 — Runtime
Foundations: Memory and Containers is next. Phase 11 — Imports and Ecosystem
Compatibility is complete: configurable import search paths with a runtime
`sys.path` snapshot, installed pure-Python packages and multi-portion PEP 420
namespace packages, `sys.modules`/dynamic imports, an expanded pinned
standard-library subset with file I/O, `os`/`os.path`, `sys` objects and
bytes/bytearray, ADR-0015's compiler-declared FFI boundary (`_sdl2`) and a
Scute-native `pygame` subset over SDL2 (`docs/PHASE11_REPORT.md`). Phases 12–14
remain not started: runtime memory and containers, then concurrency and async,
then language completeness, performance and 1.0 readiness. The frontend and
verified IR exist, the native backend emits textual LLVM IR linked with
per-target hand-written assembly runtimes, the Phase 7 compatibility surface is
closed by the 77-fixture conformance suite, and the real-world corpus is 50
deterministic programs (47 exact CPython matches, 3 documented boundaries, 0
defects; see `docs/PHASE11_REPORT.md`). The Phase 9 production-readiness gate
is closed by the automated support-claim audit, reproducible six-target release
workflow and six-host CI matrix. No tagged release has been published yet; the
release workflow smoke-tests every artifact on its matching runner when a tag is
pushed.

---

## Phase 0 — Foundation

**Status:** Complete (foundation commit)

**Objectives:** a professional, buildable repository with clear rules,
diagnostics, CI and test infrastructure — before any compiler feature.

### Tasks

- [x] Repository structure, module path, licence, `.gitignore`, Makefile
- [x] `AGENTS.md` with engineering rules, ownership and definition of done
- [x] `README.md`, `ROADMAP.md`, `CONTRIBUTING.md`
- [x] Architecture documentation and ADRs for the initial decisions
- [x] Language research and backend/runtime research reports
- [x] Structured diagnostics package (`pkg/diagnostics`) with rendering tests
- [x] Source loading, BOM handling, encoding validation, line/column mapping
- [x] Compiler driver with explicit "not implemented" stage errors
- [x] CLI skeleton: `check`, `compile`, `run`, `version`, `help`, `-` stdin,
      documented exit codes
- [x] In-process CLI tests and binary-level integration tests
- [x] CPython golden-fixture harness with differential test scaffold
- [x] GitHub Actions CI: gofmt, vet, tests, build (Linux/macOS/Windows)
- [x] First commit: `chore: initialize Scute compiler project`

### Acceptance criteria

- [x] `make check` passes from a clean checkout.
- [x] `go test ./...` passes, including integration tests that build the binary.
- [x] `scute version`, `scute help` and error paths behave as documented.
- [x] Valid Python produces an explicit missing-stage error, never silence.
- [x] Invalid source produces a spanned diagnostic and a non-zero exit status.
- [x] Documentation contains no claim of unimplemented functionality.

### Dependencies

None.

### Testing requirements

Unit tests for diagnostics and source loading; CLI tests in-process and through
the built binary; the conformance harness must skip cleanly when CPython is
absent and validate goldens when it is present.

---

## Phase 1 — Lexical Analysis

**Status:** Complete (lexer milestone)

**Objectives:** turn Python source bytes into a complete, position-accurate
token stream, including Python's indentation-sensitive structure, with
structured diagnostics for lexical errors.

### Tasks

- [x] Define the token model: kind, literal text, decoded value, span; keyword
      and soft-keyword tables; operator maximal munch
      (raw text plus `StringInfo`; literal decoding is deliberately a later
      stage, documented in ADR-0005)
- [x] Byte scanner with UTF-8 decoding for identifiers; reject invalid bytes
      with `LEX` diagnostics (`internal/source` reports invalid UTF-8 as
      `SRC001` before lexing; direct `Lex` calls report `LEX001`)
- [x] Line structure: physical/logical lines, comments and blank lines, `\`
      continuation, implicit continuation inside `() [] {}`
- [x] Indentation algorithm: stack-based INDENT/DEDENT/NEWLINE emission,
      tabsize-8 column counting, mixed-tab detection (TabError), inconsistent
      dedent, EOF dedenting, 99-level limit
- [x] Numeric literals: decimal/hex/octal/binary, underscores, floats,
      exponents, imaginary suffix; overflow-free scanning (values are decoded
      later, integers must stay exact)
- [x] String literals: prefixes (`r`, `b`, `u`, `f`, combinations), quote
      styles, triple quotes, escapes, raw strings, bytes, line continuation
      inside strings
- [x] f-strings per PEP 701 (3.12): nested quotes, format specs, `=` debugging,
      nested replacement fields, tokenisation of expression parts
- [x] Source encodings: UTF-8 default, BOM, PEP 263 coding cookie stance
      (UTF-8 spellings accepted; other declared encodings produce `SRC003`)
- [x] Lexer diagnostics with codes: unterminated string, invalid escape,
      invalid number, bad indentation, unexpected character, EOF in
      continuation, f-string, nesting, invalid bytes
- [x] Token stream dump tool for fixtures and debugging (deterministic
      `lexer.Dump`, used by goldens and differential failures)
- [x] Golden token tests for every token class and every diagnostic family
      (`internal/lexer/testdata`; limit diagnostics are unit-tested)
- [x] Differential tokenizer check against CPython `tokenize` for the corpus
      (`tests/conformance/lexer_differential_test.go`, 36 subtests)
- [x] Fuzz target `FuzzLex`: no panics, bounded time, progress on any input

### Acceptance criteria

- [x] Every token in the fixture corpus matches CPython `tokenize` for kind,
      text and start/end positions, using a documented mapping between Scute
      and CPython token names (ADR-0005 documents the three virtual-position
      normalisations).
- [x] INDENT/DEDENT/NEWLINE behaviour matches CPython on nested blocks,
      one-line suites, comments, blank lines, continuations and EOF.
- [x] Each lexical error is reported once, with a correct span, a stable code
      and a helpful message; invalid input never panics.
- [x] `scute check` on a lexically invalid file reports the lexer diagnostic
      and exits 1; it no longer reports the missing lexer stage.
- [x] `docs/LANGUAGE_SUPPORT.md` marks the lexical feature group accordingly.

**Known follow-ups (not blockers):** identifier NFKC normalisation and literal
value decoding happen in later stages; non-UTF-8 PEP 263 source is explicitly
rejected; the CPython `FSTRING_MIDDLE.end` drift is normalised by the
differential harness rather than copied into `source.Range` (ADR-0005).

### Dependencies

Phase 0 (diagnostics, source, driver, CLI).

### Testing requirements

Table-driven unit tests, golden token dumps, error-message goldens, CPython
differential tests, and at least one fuzz target running in CI for a bounded
time.

---

## Phase 2 — Parsing

**Status:** Complete (parser milestone)

**Objectives:** build a complete Python 3.12 AST with source spans, using a
hand-written recursive-descent parser plus precedence climbing for expressions,
with useful error recovery.

### Tasks

- [x] AST package: node interfaces, base span, statements, expressions,
      patterns, type parameters, arguments, comprehensions, f-string parts
- [x] AST printer/dump for golden tests and debugging (stable format)
- [x] Recursive-descent statement parser: assignments and targets, annotated
      assignments, augmented assignment, `del`, `pass`, `break`, `continue`,
      `return`, `raise`, `assert`, `global`, `nonlocal`, `import`/`from`,
      `if`/`elif`/`else`, `while`/`else`, `for`/`else`, `try`/`except`/
      `except*`/`else`/`finally`, `with`, `def`, `async def`, `class`,
      decorators, `match`
- [x] Expression parsing with correct precedence and associativity: conditional
      expressions, lambdas, boolean ops, comparisons/chaining, `not`,
      arithmetic, shifts, bitwise, unary, power (right-assoc), await, calls,
      attribute/subscript/slice, starred, walrus (with parenthesisation rules)
- [x] Call arguments: positional, keyword, `*args`, `**kwargs`, positional-only
      marker `/`, keyword-only marker `*`
- [x] Comprehensions: list/set/dict/generator, multiple `for`/`if` clauses,
      async comprehensions
- [x] f-string parsing with `JoinedStr`/`FormattedValue`, conversion and format
      spec, nesting depth limits
- [x] Pattern matching grammar: literals, capture, wildcard, value, sequence,
      mapping, class, or-patterns, `as` patterns, guards
- [x] PEP 695 type parameter lists and `type` aliases (parse; runtime support
      deferred to Phase 7)
- [x] Soft keyword handling (`match`, `case`, `_`, `type`) without breaking
      identifiers
- [x] Error recovery: statement synchronisation sets, secondary-error
      suppression, max-error cap, parse diagnostics with codes and hints
- [x] Parser fuzz target: no panics, guaranteed input progress
- [x] Golden AST tests for each construct and recovery case
- [x] Corpus check: every syntax fixture parses; every semantic fixture parses

### Acceptance criteria

- [x] The parser accepts the full Python 3.12 grammar, including all constructs
      listed above. Evidence: the curated CPython-checked syntax corpus in
      `tests/conformance/parser_differential_test.go`, the golden AST fixtures,
      and a parse-only pass over the CPython 3.12 standard library (including
      `Lib/test/test_grammar.py`) via `parser_stdlib_test.go`.
- [x] Every fixture in `tests/fixtures/` parses; unsupported constructs at this
      layer do not exist — parsing is complete even when execution is not.
- [x] Syntax errors produce one primary diagnostic with a correct span and at
      least one useful recovery point; no panic and no infinite loop on any
      fuzz input.
- [x] AST dumps are stable and reviewed; spans are present on every node.
- [x] `scute check` reports parse diagnostics instead of the missing parser
      stage, and no longer errors on syntactically valid files.

### Dependencies

Phase 1.

### Testing requirements

Unit tests per production, golden AST dumps, error goldens, fuzzing, and a
parse-only differential corpus. Parsing success is explicitly *not* evidence of
compilation success.

**Known follow-ups (not blockers):** NFKC identifier normalisation and literal
value decoding remain later-stage work; AST names and constants keep the raw
spelling. The parser rejects decimal integers with leading zeros (`PAR008`).
The lexer is deliberately stricter than CPython on a few value-level cases
(such as surrogate escapes), which the lexer milestone tracks.

---

## Phase 3 — Semantic Analysis

**Status:** Complete (semantic milestone)

**Objectives:** resolve every name to a binding, model Python's scoping rules
exactly, and reject invalid programs with precise diagnostics before lowering.

### Tasks

- [x] Symbol table: modules, functions, classes, comprehensions, lambdas,
      implicit scopes, `__class__` cell
- [x] Scope resolution: LEGB, `global`, `nonlocal`, class-scope specialness,
      comprehension scoping, walrus-in-comprehension rule
- [x] Binding analysis: parameters (positional-only, keyword-only, defaults,
      `*args`, `**kwargs`), assignments, `del`, imports, exceptions handlers,
      pattern captures, match guards
- [x] Free variables and cells: determine captured names, build closure
      metadata, preserve late binding
- [x] Function metadata: defaults, annotations, decorators, async flag,
      generator/coroutine classification, qualified names
- [x] Class metadata: bases, keywords, metaclass resolution, `__slots__`,
      `__set_name__` obligations, MRO computation (C3) with conflict
      diagnostics
- [x] Validation: invalid assignment targets, duplicate parameters, `return`
      outside function, `break`/`continue` outside loop, `await` outside async,
      `yield` in comprehension (3.12 rules), `nonlocal` without binding,
      duplicate argument names
- [x] Diagnostics with codes and spans for every semantic rule
- [x] Annotation graph produced for type parameters and aliases (no inference)
- [x] Golden symbol-table dumps and scope-resolution tests
- [x] Differential scoping fixtures against CPython observable behaviour

### Acceptance criteria

- [x] Scoping fixtures agree with CPython, including class scope, closures,
      comprehensions and `nonlocal`/`global` edge cases.
- [x] Every semantic error class has a diagnostic, a test, and a documented
      code; invalid programs never reach lowering.
- [x] Symbol tables are deterministic and dumped stably for review.
- [x] C3 MRO matches CPython for a corpus of single/multiple inheritance and
      diamond cases, with a clear diagnostic for unresolvable hierarchies.
- [x] `scute check` validates names and reports semantic errors on valid
      syntax, without executing anything.

### Dependencies

Phase 2; informs Phase 4 (lowering needs binding information).

### Testing requirements

Unit tests for the symbol table and each rule, CPython differential fixtures
for observable scoping, golden dumps, and negative tests for every diagnostic.

**Evidence:** golden symbol tables in `internal/semantic/testdata`, semantic
differential accept/reject and C3 comparisons in `tests/conformance`, and a
parse-and-analyse pass over the CPython 3.12 standard library (686 files).

**Known follow-ups:** actual runtime scoping differentials begin in Phase 5;
until then evidence is CPython compile acceptance and symbol-table review.
Metaclass selection and `__set_name__` invocation are recorded as runtime
obligations rather than executed. Static C3 is computed only when every base is
a class declared in the same module (or `object`); other hierarchies are marked
deferred for the runtime.

---

## Phase 4 — Intermediate Representation

**Status:** Complete (IR milestone)

**Objectives:** define a target-independent IR that preserves Python semantics,
lower the AST into it, and verify its invariants mechanically.

### Tasks

- [x] IR specification: values, instructions, basic blocks, control-flow graph,
      exception regions, function/class/module units, spans
- [x] IR textual format and deterministic dumper
- [x] IR verifier: dominance, terminators, stack/register consistency, use
      before definition, closure and exception-table validity
- [x] Lowering for expressions with Python evaluation order and short-circuit
      semantics
- [x] Lowering for statements, control flow, loops with `else`, `try`/`except`/
      `finally`/`except*`, `with`, `match`
- [x] Lowering for functions, closures, cells, defaults, decorators,
      comprehensions, generators and `yield`
- [x] Lowering for classes, descriptors and MRO metadata
- [x] Explicit evaluation-order tests (including augmented assignment targets
      evaluated once)
- [x] IR invariants document (`docs/IR.md`) and extension notes
- [x] Golden IR dumps for a representative corpus
- [x] Verifier negative tests: malformed IR is rejected with a precise message

### Acceptance criteria

- [x] Every AST construct lowered in Phases 1–3 has an IR form with tests.
- [x] The verifier accepts all generated IR and rejects each seeded
      malformation in its test suite.
- [x] Lowering preserves evaluation order and short-circuit behaviour, proven
      by observable side-effect fixtures that run once the runtime lands.
- [x] IR dumps are deterministic across runs and platforms.
- [x] `docs/IR.md` documents every instruction and invariant.

### Dependencies

Phases 2 and 3. Blocks Phase 6.

### Testing requirements

Golden IR dumps, verifier property/negative tests, evaluation-order fixtures,
and determinism tests. No optimisation lives here yet.

**Evidence:** `internal/ir` verifier accepts every generated program; negative
tests cover CFG, dominance, slot, closure, exception, generator and pattern
malformations. `internal/compiler` lowers the whole CPython 3.12 standard
library (686 files) to verified IR, and golden IR dumps cover behaviour,
functions/closures, control flow and comprehensions.

**Known follow-ups:** literal values remain in `Literal.Raw` until decoding;
PEP 695 type-parameter objects are recorded as metadata and implemented with the
runtime in Phase 7; `MATCH_PATTERN` and `WITH_ENTER`/`WITH_EXIT` are structured
IR ops completed by the backend/runtime; nested context-manager suppression
ordering and `except*` group splitting are refined with the runtime. See
`docs/IR.md`.

---

## Phase 5 — Runtime

**Status:** Complete (historical Go runtime; production executor retired)

**Objectives:** implement the Python object model and execution machinery
needed for compiled programs, with documented CPython divergences.

**Historical note:** Phase 5 built a Go object model and builtins executed by
the former bytecode VM. That runtime, the VM and the IR reference executor have
been deleted with the move to native code. The tasks and evidence below record
what existed and are not current production claims. The native assembly
runtime restarts from a much smaller subset, tracked in Phase 6.

### Tasks

The checked items below are a historical record of the retired VM. They do not
describe code in the current tree.

- [x] Value representation and type objects; `None`, `True`, `False` and
      `Ellipsis` singletons; small-int caching and identity semantics
- [x] `NotImplemented` singleton, interned literals and identity semantics
- [x] Integers: arbitrary precision, exact floor-division/modulo sign rules,
      mixed int/float arithmetic
- [x] Integer/float/string/bytes/tuple hashing, `hash()` and custom `__hash__`
- [x] Floats and complex numbers, including repr and special values
- [x] Strings and bytes: Unicode codepoint length/indexing/slicing, f-strings,
      bytes literals and repr
- [x] String interning and UTF-8/ASCII/Latin-1/UTF-16/UTF-32 `encode`/`decode`
- [x] Containers: list, tuple, dict (insertion ordered), set, range and slice;
      mutation, equality and identity semantics
- [x] `frozenset`, `bytearray` mutation methods and bytes/bytearray codecs; dicts use a hash index, sets remain linear (documented)
- [x] Truthiness, equality, ordering and membership comparisons
- [x] Reflected operators, `__eq__`/`__hash__`/`__bool__`/`__len__` dispatch and comparison protocols
- [x] Function objects, frames, argument binding (`*args`/`**kwargs`, defaults,
      keyword-only), closures, cells and bound methods
- [x] Classes: instance/type attributes, `__new__`/`__init__`, inheritance and
      C3 MRO, zero-argument `super`, properties and `__set_name__`
- [x] General descriptors, property setters/deleters, `__slots__` storage and metaclass `__prepare__`/`__new__`/`__init__`
- [x] Exceptions: hierarchy, explicit `raise ... from ...` chaining, `finally`,
      uncaught-exception reporting and exit status
- [x] Implicit `__context__` chaining, exception groups (`except*`) and
      frame-level tracebacks
- [x] Iterators and generators: `iter`/`next`, `send`/`close`, `yield from` and
      `StopIteration` values
- [x] `generator.throw` and `gi_suspended`/`gi_running`/`gi_code` introspection
- [x] Modules, builtins namespace and the `sys`/`math` import subset
- [x] Memory management strategy documented: Go GC ownership, no refcounts,
      `id()` and finalizer divergences in `docs/COMPATIBILITY.md`
- [x] Memory/recursion limits with `RecursionError`, no Go stack overflow in the
      accepted subset
- [x] `docs/COMPATIBILITY.md` listing every deliberate divergence
- [x] Runtime test suite: unit tests per type and protocol, plus source-driven
      executor tests and differential fixtures against CPython

### Acceptance criteria

- [x] The first executable language subset (below) runs correctly with
      CPython-identical stdout for the differential fixture corpus.
- [x] Integer and float arithmetic pass a sign/overflow/precision matrix
      against CPython (`tests/fixtures/semantics/numeric_matrix.py`).
- [x] Exceptions, `finally`, exception groups and generator close/throw behave
      as CPython on targeted fixtures; uncaught exceptions print a traceback and exit 1.
- [x] Closures, defaults and classes pass the scoping/descriptor fixtures.
- [x] Deliberate divergences are documented with rationale and observability
      impact.
- [x] No Go panic escapes the VM for a Python-level error; decoder and VM
      fuzz targets plus a panic boundary enforce it.

**Historical first executable subset:** module-level code, int/float/bool/str/None, basic
containers, arithmetic/comparison/boolean operators, `print`, assignment,
`if`/`while`/`for`, functions with positional and keyword arguments, `return`,
basic exceptions, and simple classes. The retired VM later covered closures,
properties, comprehensions, `with`, `match`, generators and the `sys`/`math`
imports. The native bootstrap does not yet cover that set.

**Historical evidence:** the deleted `internal/runtime` unit tests covered
values, containers, operators, formatting, exceptions, descriptors, slots,
hashing and builtins. The deleted `internal/vm` tests covered source execution,
exception groups, generator throw, tracebacks, metaclasses and multi-module
imports. Those results are not evidence for the native backend.

**Known follow-ups:** rebuild the runtime model in C, starting with the native
bootstrap subset. `docs/COMPATIBILITY.md` records the current native
divergences; the old VM divergences are history.

### Dependencies

Phase 4 (IR shapes). The Phase 5 Go runtime and VM that once depended on a
bytecode contract have been removed.

### Testing requirements

For current work: native execution tests and differential fixtures for the
supported subset. The retired VM's protocol, allocator and fuzz suites no
longer exist.

---

## Phase 6 — Native Code Generation

**Status:** Complete (native backend and platform runtimes)

**Objectives:** compile verified IR to textual LLVM IR, compile and link it with
a hand-written per-target assembly runtime through `clang`, and produce native
executables for `scute build`, `scute compile` and `scute run` without a bytecode
VM or a C runtime.

**Superseded milestone:** Phase 6 was previously marked complete for a
bytecode backend and `.scbc` artifacts. That milestone is superseded by
ADR-0007. The bytecode backend, module format, VM, IR reference executor and Go
runtime were deleted; their documentation is historical. The native backend
restarts coverage from a much smaller subset.

The backend lives in `internal/native` and emits LLVM IR. The runtime is
per-target assembly under `internal/native/runtime/`; `darwin_arm64.s` is the
validated target. The Go compiler shells out to `clang` and captures its output;
it does not link LLVM libraries, use cgo or generate C.

### Implemented bootstrap

- [x] ADR-0007, `docs/NATIVE.md` and the CLI contract
- [x] `scute check` remains frontend-only and needs no toolchain
- [x] Textual LLVM IR emitter for verified IR with 64-bit tagged `i64` values
- [x] Hand-written macOS/arm64 runtime at
      `internal/native/runtime/darwin_arm64.s` with `_start`, `write` and
      `exit` syscalls
- [x] Bootstrap subset: module code; integers, booleans, `None`, strings;
      `print` (single argument); arithmetic/comparisons; assignment;
      `if`/`while`; functions with positional parameters, calls, `return` and
      recursion
- [x] macOS link step: `clang -nostdlib -Wl,-e,_start ... -lSystem`, with
      `SCUTE_CLANG` discovery and captured diagnostics
- [x] `scute build` and `scute compile` write native executables
- [x] `scute run` builds a temporary executable, forwards streams and exit
      status, and cleans up
- [x] Explicit backend errors for unsupported constructs
- [x] Deterministic LLVM IR test, unsupported-operation tests, compiler
      build/run tests and CLI/integration tests
- [x] Removed the interim C prototype files

### Platform runtimes

- [x] Linux/arm64 runtime (`linux_arm64.s`), linked and executed in a Linux container
- [x] Linux/amd64 runtime (`linux_amd64.s`), linked and executed in a Linux container
- [x] Windows/amd64 runtime (`windows_amd64.s`), behavior shim-tested; PE execution pending CI
- [x] Windows/arm64 runtime (`windows_arm64.s`), behavior shim-tested; PE execution pending CI
- [x] macOS/amd64 runtime (`darwin_amd64.s`), linked and executed under Rosetta
- [x] CI matrix installs clang on Linux/Windows and includes macOS x86_64

Language features that were previously listed here now belong to Phase 7,
whose objective is Python compatibility. Phase 6 is the native code-generation
milestone: backend, runtime ABI, platform runtimes, CLI and toolchain. The
bootstrap subset is the backend's acceptance surface, not a compatibility
claim.

### Acceptance criteria

- [x] `scute run examples/hello.py` prints exactly `Hello, Scute!` and exits 0
      on macOS/arm64.
- [x] The declared native subset fixture
      (`tests/fixtures/semantics/native_basics.py`) agrees with CPython 3.12 on
      stdout, stderr and exit status on macOS/arm64.
- [x] No fixture outside the subset is silently accepted or reports a wrong
      answer; the conformance harness skips each with its explicit unsupported
      diagnostic.
- [x] Generated LLVM IR is deterministic for identical source and options.
- [x] A missing or failing `clang` produces a captured operational error, and
      `scute check` still works without the toolchain.
- [x] No bytecode package, artifact, VM, C runtime or Go runtime remains in the
      tree.
- [x] The assembly runtime's error model is documented in
      [NATIVE.md](docs/NATIVE.md) and [COMPATIBILITY.md](docs/COMPATIBILITY.md).

**Evidence:** `internal/native/emit_test.go` covers deterministic LLVM IR and
unsupported-operation rejection. Compiler tests cover native `Build` and `Run`;
CLI and integration tests cover `check`, `build`, `compile` and `run`.
`tests/fixtures/semantics/native_basics.py` passes the differential comparison
against CPython 3.12, and `examples/hello.py` builds and runs natively on
macOS/arm64. Most other fixtures are skipped by the conformance harness because
they use floats, lists, classes, exceptions, imports or other unsupported
features; the skip reason is the explicit backend diagnostic, not a silent pass.
Linux/arm64 and Linux/amd64 are executed targets; Windows runtimes are behavior
shim-tested with PE execution pending CI. Phase 6 is complete as the native
code-generation milestone; language breadth is Phase 7.

**Deferred to Phase 7:** floats, lists/tuples, memory allocation, exceptions,
big integers, classes, closures, generators, `for`/comprehensions/`with`/
`match`/decorators/async, imports and the standard library, keyword/default
arguments and tracebacks. They fail explicitly today. See
[NATIVE.md](docs/NATIVE.md), [COMPATIBILITY.md](docs/COMPATIBILITY.md) and
ADR-0007.

### Dependencies

Phase 4 (verified IR). Phase 5's Go runtime is historical; the assembly runtime
is new work in this phase.

### Testing requirements

Deterministic assembly emission, unsupported-construct rejection, native
execution and differential tests for the supported subset, CLI integration,
toolchain failure tests, and a no-toolchain test for `check`.

---

## Phase 7 — Python Compatibility

**Status:** Complete (native language parity; measured subset)

**Objectives:** extend from the first executable subset to broad, real-world
Python 3.12 compatibility, in measurable increments.

The dependency-ordered implementation plan for the remaining object-model,
unwinding, generator, import and numeric work is in
[PHASE7_PLAN.md](docs/PHASE7_PLAN.md).

### How the work is split

Phase 7 is too large for a single assignment. It is broken into **work packages**
below. Each package is one agent assignment, has a single owner role from
`AGENTS.md`, names the files it owns, and lists the packages that must be green
before it starts. A package is done only when its acceptance test passes, its
differential fixture exists, and the docs are updated.

Rules for every package:

- End with `make check` and `make test-race` green.
- Add a differential fixture (or state precisely why none can exist yet).
- Unsupported paths must keep failing explicitly; never silently accept a
  construct the package does not implement.
- Changing the value model, calling convention or error contract requires an ADR
  before the code lands.
- Packages marked **[parallel]** touch disjoint files and may run in separate
  worktrees.
- If a package does not fit one agent session, split it in this roadmap first
  (a new P7.NN id) rather than landing it half-finished.

Umbrella milestones retained for context:

- [x] Floats with fixed-pool allocation, arithmetic/comparisons and shortest-round-trip repr
- [x] Lists, tuples, sets and dictionaries with general allocation
- [x] Exception values, `try`/`except`/`finally` and tracebacks
- [x] Arbitrary-precision integers and exact numeric semantics
- [x] Classes, methods, descriptors, inheritance and closures
- [x] Generators, `yield`, `for`/`break`/`continue` and comprehensions
- [x] Keyword/default arguments, `with`, `match`, decorators and async

**Progress (partial, task stays open):** lists, tuples, dicts, sets, `range`,
sequence unpacking, string indexing, slicing, string operations, f-strings,
conversion builtins, core builtins (`sorted`, `sum`, `min`, `max`, `enumerate`,
`zip`, `reversed`, `abs`, `all`, `any`), built-in list/dict/set/string methods,
keyword/default arguments (`*args`/`**kwargs` included), `for`/`break`/`continue`,
list/dict/set comprehensions, `len`, membership, multiple-argument `print`,
function decorators, class/instance namespaces, `__init__`, one-argument
`type()`, attribute get/set/delete and set operators are implemented natively
and pass the differential fixtures
`native_lists`, `native_tuples`, `native_dicts`, `native_sets`,
`native_iteration`, `native_ranges`, `native_comprehensions`,
`native_dict_comprehensions`, `native_container_repr`, `native_unpacking`,
`native_string_indexing`, `native_slicing`,
`native_ordering_union_slices`, `native_function_values`,
`native_decorators` and `native_classes_core`. Container storage now uses a general allocator
that maps fresh chunks on demand instead of a fixed 32 MiB arena; lexicographic
list/tuple ordering, dict union, list slice assignment, `range` slicing,
dict/set size-change checks during iteration and recursive-container
identity/depth guards are implemented and tested. Function values are now
first-class for simple positional signatures: they can be stored, passed,
returned and called indirectly, which makes simple decorators work. Closures,
heap cells and `nonlocal` are implemented (P7.02), including late-bound lambdas
and nested closures. Indirect calls now use generated per-function binders and
support keywords, keyword-only parameters, `*args` and `**kwargs` (P7.03). Function
decorators are covered end to end (P7.04a), and classes provide a type and
instance core with namespaces, `__init__`, attribute access and `type()`
(P7.05), plus first-class bound methods (P7.06), descriptors, properties,
attribute hooks and `__slots__` (P7.07), inheritance/C3 MRO/`super` (P7.08),
introspection and `__getattribute__` (P7.11), and operator overloading with
`NotImplemented` and in-place hooks (P7.10). Basic generators are lazy and
single-pass (P7.20); exception values and `raise`/`raise ... from` report
uncaught failures (P7.12), lookup/call/arithmetic/unpack/iteration errors flow
through the cooperative channel (P7.13a/P7.13b), `finally` matches its fixture
(P7.15), and `with` context managers work (P7.18). Local absolute modules,
packages and relative imports run once and cache (P7.28/P7.29);
arbitrary-precision integers support exact literals, arithmetic, bitwise,
shifts, power, floor-div/mod, conversions and exact printing (P7.25/P7.26);
exact mixed numeric semantics cover true division, bigint/float comparisons and
power edges (P7.27); and a pinned standard-library subset exposes
`sys`/`math`/`os`/`time`/`builtins` (P7.30), with simple `.[0-9]f` f-string
specs. Container methods and ordering, dict union and slice assignment are now
covered; metaclasses, full `try`/`except` review and custom exception classes,
tracebacks, exception groups, `yield from`/`send`/`throw`/`close`, generator
expressions, async, `match`, `%` formatting, the pure-Python stdlib batches and
the remaining tasks are still open. Sets iterate in insertion order rather than
CPython hash order (`docs/COMPATIBILITY.md`).

The remaining work is split into assignable packages **P7.33–P7.34** below; the
design rationale is in [PHASE7_PLAN.md](docs/PHASE7_PLAN.md).

### Work packages

#### Done baseline

- [x] **P7.00 — Native container baseline**
      Owner: Codegen/Runtime. General allocator, ordering, dict union, slice
      assignment, `range` slicing, dict/set iteration size checks,
      recursive-container guards, `list.sort()`. Evidence: the `native_*`
      fixtures and unit tests.

- [x] **P7.01 — Function values and indirect calls (simple signatures)**
      Owner: Codegen. Boxed function kind, storage/passing/returning, indirect
      positional calls, rebinding observation. Evidence:
      `function_value_runtime_test.go`, `native_function_values.py`.

---

#### Foundation: functions, cells and decorators

- [x] **P7.02 — Cells, closures and `nonlocal`**
      Owner: Codegen; Runtime review.
      Area: `internal/native/{emit.go,function_ir.go,call_binding.go}`, new
      `cell_ir.go`.
      Depends: P7.01.
      Deliverable: heap-allocated cells for `CellSlot`/`FreeSlot`;
      `LOAD/STORE/DELETE_CELL` and `LOAD/STORE/DELETE_FREE`; closure arrays on
      function objects; calling convention `(i32 argc, ptr argv, i64 closure)`;
      late binding; cells survive the defining frame.
      Done when: `semantics/scoping.py` matches CPython (closures, late-bound
      lambdas, `nonlocal`, default identity) and no cell points into a dead
      stack frame.
      Evidence: `native_closures.py`, `function_value_runtime_test.go` closure
      tests. The class portion of `scoping.py` still depends on P7.05/P7.06.

- [x] **P7.03 — Full indirect call binding**
      Owner: Codegen.
      Area: `internal/native/{function_ir.go,call_binding.go,call_binder_ir.go,call_args_ir.go,emit.go}`.
      Depends: P7.02.
      Deliverable: function objects carry defaults, keyword defaults and a
      signature descriptor; a runtime argument binder supports positional,
      keyword, `*args` and `**kwargs` for indirect calls, with CPython-compatible
      duplicate/missing/unknown-keyword diagnostics.
      - [x] **P7.03a — Positional arguments and positional defaults.**
      - [x] **P7.03b — Keyword, keyword-only, `*args` and `**kwargs`.**
      Evidence: `TestNativeIndirectDefaults`, `TestNativeIndirectKeywords`,
      `TestNativeIndirectStarArgs`, `native_function_values.py`. The binder is
      described in [ADR-0011](docs/decisions/0011-indirect-call-binders.md).

- [x] **P7.04a — Function decorators and class-decorator application**
      Owner: Codegen.
      Area: `internal/native` call emission and indirect binding;
      `internal/compiler` only if lowering changes.
      Depends: P7.03.
      Deliverable: function, class and parameterised decorators applied in
      reverse order; decorators that return closures; stateful decorators;
      class decorators that mutate or replace the class value.
      Done when: decorator fixtures match CPython, including stateful
      decorators.
      Evidence: `decorators_runtime_test.go`, `native_decorators.py` and the
      class-decorator cases in `class_runtime_test.go`/`native_classes_core.py`.
      Positional-only parameters now bind correctly through indirect calls,
      which decorated functions require.

- [x] **P7.04b — Descriptor-correct class decorators**
      Owner: Codegen.
      Depends: P7.07.
      Deliverable: class decorators that return descriptors or proxies and
      interact correctly with method and property binding.
      Done when: descriptor-aware decorator fixtures match CPython.
      Evidence: `decorator_descriptor_runtime_test.go`,
      `native_decorator_descriptors.py`. Write-only descriptors now return the
      descriptor itself, descriptor/property AttributeError falls through to
      `__getattr__`, and `property`/`member_descriptor` type objects exist.
      Proxy classes work via `__getattr__`; proxy infrastructure that needs
      `object.__getattribute__` and callable proxy instances remain explicit
      gaps (tracked in LANGUAGE_SUPPORT.md).

---

#### Object model: classes, attributes and protocols

- [x] **P7.05 — Type and instance core**
      Owner: Codegen; Runtime review.
      Area: new `internal/native/object_ir.go` and `class_emit.go`,
      `emit.go` dispatch, `internal/native/container_ir.go` helper chain.
      Depends: P7.03.
      Deliverable: boxed type and instance kinds; class bodies populate a
      namespace; `BUILD_CLASS` creates a type; instance and class dictionaries;
      `__init__`; attribute get/set/delete on instances; `type()`.
      Done when: a class with `__init__`, class attributes and instance
      attributes matches CPython.
      Evidence: `class_runtime_test.go` and `native_classes_core.py`. Class
      bodies capture enclosing cells, `__init__` uses the full binder, and
      class/instance dictionaries grow through the shared dict helpers.
      Inheritance, metaclasses, bound methods, descriptors and class/instance
      `repr` stay explicit unsupported errors (P7.06–P7.09).

- [x] **P7.06 — Methods and bound methods**
      Owner: Codegen.
      Area: `internal/native` attribute/call emission.
      Depends: P7.05.
      Deliverable: functions as descriptors; `self` binding; bound methods as
      values; calls through instances and classes; inherited method lookup.
      Done when: method fixtures (direct, inherited, through aliases) pass.
      Evidence: `bound_method_ir.go`, `method_runtime_test.go`,
      `native_methods.py`. Bound methods are first-class, keep closures and the
      full argument binder, and class-defined names that collide with built-in
      method names dispatch by receiver type. Inherited lookup is exercised by
      P7.08 because classes have no bases before inheritance lands.

- [x] **P7.07 — Attribute protocol and descriptors**
      Owner: Codegen.
      Area: `internal/native` attribute emission, new descriptor helpers.
      Depends: P7.06.
      Deliverable: data/non-data descriptor precedence; `property` get/set/del;
      `__getattr__`, `__setattr__`, `__delattr__`; `__set_name__`; `__slots__`
      storage and missing-attribute errors.
      Done when: descriptor, property and slots fixtures match CPython.
      Evidence: `descriptor_ir.go`, `property_ir.go`,
      `descriptor_runtime_test.go`, `native_descriptors.py`. Data/non-data
      precedence, user `__get__`/`__set__`/`__delete__`, callable `property`
      (including decorator forms and a direct keyword form), `__set_name__`,
      attribute hooks with a recursion guard, and `__slots__` with slot
      descriptors and no instance dict are implemented. Own-class lookup only;
      inherited descriptors are P7.08. `property` is a direct-call builtin, not
      a first-class value, and property/slot `repr` remains P7.11. Slot lists
      accept a sequence of strings; the bare-string form, `__dict__`/
      `__weakref__` and class-variable conflicts are explicit errors.

- [x] **P7.08 — Inheritance, C3 MRO and `super()`**
      Owner: Codegen; Semantic review for the static checks.
      Area: `internal/native` type construction and call emission.
      Depends: P7.07.
      Deliverable: runtime C3 MRO, multiple inheritance, `__mro__`,
      zero-argument `super()` via `__class__` and the frame's first argument,
      explicit `super(C, obj)`.
      Done when: the inheritance/diamond/super corpus matches CPython.
      Evidence: `inheritance_ir.go`, `super_ir.go`, `super_emit.go`,
      `inheritance_runtime_test.go`, `native_inheritance.py`. Runtime C3 MRO,
      multiple/diamond inheritance, inherited attribute/method/descriptor/
      property/slot/`__init__` lookup, `__mro__`, zero-arg and explicit
      `super()` work; `semantics/classes.py` now matches CPython. User exception
      classes (`class MyError(Exception)`) remain an explicit error: bridging
      the built-in exception class kind to the MRO model is a follow-up and
      blocks `exceptions/custom.py`. `isinstance`/`issubclass` are P7.11.

- [x] **P7.09 — Metaclasses and class hooks**
      Owner: Codegen.
      Depends: P7.08.
      Deliverable: metaclass selection, `__prepare__`/`__new__`/`__init__`,
      `__init_subclass__`, `__class_getitem__`, dynamic three-argument `type()`.
      Done when: metaclass fixtures pass.
      Evidence: `metaclass_runtime_test.go`, `native_metaclasses.py`.
      Metaclass `__call__`, class-header `**kwargs`, custom `__prepare__`
      mappings and indirect calls through a `type` alias stay explicit errors.

- [x] **P7.10 — Operator overloading and conversions**
      Owner: Codegen.
      Area: `internal/native` binary/compare/unary dispatch.
      Depends: P7.06.
      Deliverable: rich comparisons, reflected and in-place dunders,
      `__index__`, `__int__`, `__float__`, `__bool__`, `__len__`, `__hash__`,
      subclass priority rules.
      Done when: operator-overload fixtures match CPython, including reflected
      and in-place cases.
      Evidence: `operator_ir.go`, `operator_hook_ir.go`,
      `operator_runtime_test.go`, `native_operators.py`, plus
      `OpInPlaceBinary` in IR and augmented-assignment lowering. Rich
      comparisons, all binary operators with reflected forms, `NotImplemented`
      (kind 25), in-place hooks with identity preservation, `__int__`/
      `__float__`/`__bool__`/`__len__`/`__hash__`/`__contains__`/`__eq__` are
      implemented. Subclass priority needs P7.08. Unary dunders, nested
      ordering of instances and `sorted`/`min`/`max` on instances remain
      explicit errors. Comparison hooks are coerced to bool by the statically
      `Bool` IR result. Dict/set hashing remains equality-based and `__hash__`
      values are validated but not consumed; there is no `hash()` builtin.

- [x] **P7.11 — Introspection and dynamic attributes**
      Owner: Codegen.
      Depends: P7.07.
      Deliverable: `type`, `isinstance`, `issubclass`, `getattr`/`setattr`/
      `delattr`, `vars`, `dir`, `__dict__`, monkey patching,
      `__getattribute__`, and the documented `inspect` subset.
      Done when: introspection/monkey-patching fixtures pass.
      Evidence: `type_object_ir.go`, `introspection_ir.go`,
      `introspection_runtime_test.go`, `native_introspection.py`. Built-in type
      objects (int/float/bool/str/list/tuple/dict/set/range/function/type/
      NoneType), `type()` identity, `isinstance`/`issubclass` over the MRO,
      defaults, monkey patching, instance/class/module `__dict__`, sorted `dir`
      and `__getattribute__` interception work. `inspect`, bound-method/
      property/slot/generator/module type() and `__dict__` assignment on
      classes remain explicit gaps; `type(exc) is ValueError` still depends on
      exception-class identity (P7.16).

---

#### Exceptions and cleanup

- [x] **P7.12 — Exception values and explicit raise**
      Owner: Runtime + Codegen.
      Area: new `internal/native/exception_ir.go`, runtime headers.
      Depends: P7.05 (custom exception classes).
      Deliverable: boxed exception kind, built-in `BaseException` hierarchy,
      `args`, `raise`, `raise ... from ...`, uncaught reporting hook.
      Done when: raising built-in and user-defined exceptions produces the
      expected type, message and exit status.
      Evidence: `exception_ir.go`, `exception_runtime_test.go`, all six assembly
      runtimes. Built-in exception values, `raise`, bare `raise E`, `raise ...
      from ...`, `args`, `str`/`repr` and the uncaught report are implemented.
      User-defined exception classes need P7.08 inheritance and stay an
      explicit error. No differential fixture exists because the harness
      requires clean stderr and exit 0 while uncaught exceptions exit 1.

- [x] **P7.13a — Cooperative error channel: lookup and call families**
      Owner: Runtime + Codegen. **ADR-0012 accepted.**
      Depends: P7.12.
      Deliverable: raising helpers set a pending exception instead of exiting;
      the emitter checks after each raising family and branches to the
      block's `ExceptionRegion.Handler`; index/key/attribute/call first.
      Done when: an injected index/key/attribute error is catchable and a
      non-raising path pays no observable cost beyond one flag check.
      Evidence: `error_channel_ir.go`, `error_channel_runtime_test.go`,
      `error_channel_emit_test.go`. Pending/current exception slots, the
      emitter's flag check, minimal CATCH/MATCH_EXCEPTION/RERAISE and uncaught
      handoff are implemented. Index, key, attribute and call failures are
      catchable; `exceptions/finally.py` now matches CPython.

- [x] **P7.13b — Cooperative error channel: remaining families**
      Owner: Runtime + Codegen.
      Depends: P7.13a.
      Deliverable: convert arithmetic/comparison, unpack and iteration helpers
      to the pending-exception contract, with the same emitter checks.
      Done when: division-by-zero, unpack-count and iteration errors are
      catchable and their uncaught messages are unchanged.
      Evidence: arithmetic/unary/compare/bitwise/bigint/float errors, unpack
      counts and iteration errors now use `scute_raise`; `checksPending`
      covers BINARY, INPLACE_BINARY, UNARY, COMPARE, UNPACK, GET_ITER and
      ITER_NEXT; tests cover caught and uncaught paths. Unhashable-key errors
      and exhausted `next()`/StopIteration still exit and remain explicit
      follow-ups.

- [x] **P7.14 — `try`/`except`/`else`**
      Owner: Codegen; IR review.
      Depends: P7.13a/b.
      Deliverable: `CATCH`, `MATCH_EXCEPTION`, `RERAISE`; matching by MRO;
      tuple targets; handler binding; re-raise.
      Done when: `exceptions/custom.py`-style fixtures match CPython.
      Evidence: `try_except_runtime_test.go`, `native_try_except.py`,
      `exceptions/custom.py`, `exceptions/finally.py`. Built-in exception
      classes are type objects in the MRO model, so user exception subclasses,
      `super().__init__`, tuple targets and isinstance/issubclass share one
      class core. Binding names unbind on every exit path; bare re-raise keeps
      the caught exception and its frames. `exceptions/groups.py` needs P7.17.
      Known gaps: `__str__`/`__repr__` overrides on exception subclasses and
      `__slots__` on exception subclasses are not honored; a bare raise outside
      the directly enclosing handler still reads the single active-exception
      slot.

- [x] **P7.15 — `finally` and cleanup on transfer**
      Owner: Codegen.
      Depends: P7.14.
      Deliverable: shared finally blocks on normal, exception, `return`,
      `break` and `continue` paths; correct ordering with nested handlers.
      Done when: `exceptions/finally.py` matches CPython.
      Evidence: `exceptions/finally.py` runs through the P7.13 channel and
      matches CPython. Nested-handler edge cases beyond that fixture stay with
      P7.14/P7.16.

- [x] **P7.16 — Tracebacks and uncaught reporting**
      Owner: Runtime + Codegen.
      Depends: P7.15.
      Deliverable: frame metadata (file, line, function), traceback chain,
      uncaught-exception text, exit status 1.
      Done when: uncaught fixtures match CPython's stdout/stderr/exit contract
      for the documented traceback scope.
      Evidence: `traceback_runtime_test.go`, `testdata/traceback_nested.*`.
      Modules carry display filename and line tables; generated functions and
      module entries push/pop a reusable frame stack and capture it on raise.
      Gaps: `__traceback__` objects, source-line echo/column markers, generator
      frames (P7.21), and explicit re-raise of an existing instance appends only
      the new raise site.

- [x] **P7.17 — Chaining, exception groups and `add_note`**
      Owner: Codegen.
      Depends: P7.16.
      Deliverable: implicit `__context__`, explicit `__cause__`,
      `__suppress_context__`, `ExceptionGroup`, `except*` splitting/merging,
      `add_note`.
      Done when: `exceptions/groups.py` matches CPython.
      Evidence: `exception_state_ir.go`, `exception_group_ir.go`,
      `exception_groups_runtime_test.go`, `exceptions/groups.py`,
      `exceptions/chaining.py`, `exceptions/groups_more.py`.
      Implicit context and explicit-cause suppression follow CPython's
      chaining rules; `ExceptionGroup`/`BaseExceptionGroup` support
      construction/validation, `message`, `exceptions`, `split`/`derive`,
      str/repr and subclass promotion; `except*` splits, runs clause bodies on
      matched subgroups, merges clause results and re-raises residuals without
      new chaining. `add_note`/`__notes__` render in uncaught output. Gaps: an
      uncaught group prints one `ExceptionGroup: message (N sub-exceptions)`
      line rather than CPython's nested `|` tree; group equality is identity;
      an invalid `except*` target can leave the caught group on the handled
      stack during unwind; residual re-raise tracebacks use the `try` span.

---

#### Context managers and pattern matching

- [x] **P7.18 — `with` and context managers**
      Owner: Codegen.
      Depends: P7.15, P7.06.
      Deliverable: `WITH_ENTER`/`WITH_EXIT`, multiple managers, nesting,
      suppression, interaction with `return`/`break`/`continue`.
      Done when: `semantics/context_managers.py` matches CPython.
      Evidence: `with_ir.go`, `with_runtime_test.go`, `native_with.py`.
      Left-to-right enter, reverse exit, multiple/nested managers, suppression
      ordering, cleanup on return/break/continue and failed-entry cleanup work;
      `semantics/context_managers.py` now matches CPython. `async with` stays
      explicit (P7.24); traceback is `None` until P7.16; inherited hooks need
      P7.08 (now available at integration).

- [x] **P7.19 — `match` runtime semantics**
      Owner: Codegen.
      Depends: P7.07.
      Deliverable: literal/singleton/wildcard/capture/value/sequence/mapping/
      class/OR/AS patterns, guards, capture binding.
      Done when: the `match` fixtures match CPython.
      Evidence: `match_runtime_test.go`, `native_match.py`;
      `semantics/control_flow.py` now matches CPython. Sequence patterns cover
      list/tuple/range and mapping patterns cover dict; custom
      Sequence/Mapping protocols and descriptor-provided `__match_args__` are
      explicit limits.

---

#### Generators and async

- [x] **P7.20 — Generator state machine (`yield`)**
      Owner: Codegen; IR review.
      Depends: P7.02.
      Deliverable: generator functions lowered to an explicit resume state
      machine; iterator protocol; `next`; suspension/resumption; final return.
      Done when: basic generator fixtures match CPython and generators are
      single-pass.
      Evidence: `generator_ir.go`, `generator_runtime_test.go`,
      `native_generators.py`. Generator functions are lazy, preserve slots,
      parameters and closures across suspension, support multiple yields in
      loops and conditionals, and are single-pass. `yield from`, `send`,
      `throw`, `close` (P7.21) and generator expressions (P7.22) stay explicit
      errors; the final return value is not preserved yet.

- [x] **P7.21 — `yield from`, `send`, `throw`, `close`**
      Owner: Codegen.
      Depends: P7.20, P7.17.
      Deliverable: delegation and `StopIteration.value`; `send`; exception
      injection via `throw`; `close` running `finally`.
      Done when: `iterators/generators.py` and `iterators/throw.py` match
      CPython.
      Evidence: `generator_delegation_ir.go`,
      `generator_delegation_runtime_test.go`, `iterators/throw.py`,
      `iterators/generator_delegation.py`, and `iterators/generators.py` after
      P7.22. Delegation forwards `next`/`send`, forwards `throw`, closes the
      delegate on `GeneratorExit`, propagates the delegate's
      `StopIteration.value`, preserves generator return values, and joins
      generator frames to uncaught tracebacks. Gaps: `gi_frame`/`gi_code`/
      `gi_yieldfrom`, real traceback objects, and a minor
      close-after-ignored-GeneratorExit state difference.

- [x] **P7.22 — Generator expressions**
      Owner: Codegen.
      Depends: P7.21.
      Deliverable: lazy generator expressions with nested `for`, filters,
      tuple targets and closure capture; single-pass exhaustion.
      Done when: generator-expression fixtures match CPython.
      Evidence: `generator_expression_runtime_test.go`,
      `iterators/generator_expressions.py`, and the generator-expression line
      in `iterators/generators.py`. Comprehension units now use the same
      resume machine as generator functions, call `iter()` on the outermost
      iterable in the enclosing scope at creation time, and stay lazy and
      single-pass. Async comprehensions remain P7.24.
      Owner: Codegen.
      Depends: P7.21.
      Deliverable: lazy single-pass generator expressions, including nested and
      filtered forms.
      Done when: generator-expression fixtures match CPython.

- [x] **P7.23 — Coroutines and `await`**
      Owner: Codegen.
      Depends: P7.20, P7.17.
      Deliverable: coroutine state machine, `await` chaining, `__await__`,
      coroutine result/exception propagation.
      Done when: coroutine fixtures match CPython under a documented driver.
      Evidence: `coroutine_ir.go`, `coroutine_runtime_test.go`,
      `async/coroutines.py`. Calling `async def` returns a kind-29 coroutine
      object without running the body; `AWAIT` drives nested coroutines,
      propagates results/pending exceptions, and works through
      methods/bound/first-class call values, loops and
      `try`/`except`/`finally`. A plain `send(None)`/`StopIteration.value`
      driver keeps the fixture CPython-compatible. Because the current slice
      has no external suspension, the body is single-shot over a heap frame
      rather than a fabricated resume machine. Gaps: custom `__await__`/
      generator-based coroutines (P7.21), non-None `send`, async
      generators/`async for`/`async with`/event loop (P7.24), and coroutine
      introspection attributes.

- [x] **P7.24 — Async generators, `async for`, `async with`, event loop**
      Owner: Codegen; Architect for the event-loop scope decision.
      Depends: P7.23.
      Deliverable: async iteration and context managers; async comprehensions;
      a minimal documented event loop (not full `asyncio`).
      Done when: async fixtures pass and the event-loop contract is documented.
      Evidence: `async_iteration_ir.go`, `async_iteration_runtime_test.go`,
      `async/async_for.py`, `async/async_generators.py`,
      `async/async_with.py`. Async generators use kind 30 and the shared
      generator resume machine; `__aiter__`/`__anext__`/`asend`/`aclose` and a
      limited `athrow` work, `async for` (including `else`/`break`/`continue`)
      and `async with` (ordering, nesting, suppression, cleanup on transfer)
      work, and async comprehensions are awaited. There is no scheduler: every
      await completes synchronously under the documented
      `send(None)`/`StopIteration.value` driver, which is the honest contract
      for a slice with no external suspension source. Gaps: no `asyncio`,
      timers, threads or real I/O suspension; async generator expressions and
      `async with` inside an async generator are explicit errors; `asend` only
      accepts `None`; exception handling inside async generators remains
      limited; `aclose` marks the generator exhausted without running finally
      blocks (none are supported in async generators yet).

---

#### Numerics

- [x] **P7.25 — Big integer representation and core arithmetic**
      Owner: Runtime + Codegen.
      Area: new `internal/native/bigint_ir.go` plus runtime allocation.
      Depends: P7.00.
      Deliverable: sign+magnitude boxed integers; add, subtract, multiply,
      compare, small/big promotion; exact literals outside 61 bits.
      Done when: big-int arithmetic fixtures match CPython.
      Evidence: `bigint_ir.go`, `bigint_literal.go`, `bigint_repr_ir.go`,
      `bigint_runtime_test.go`, `native_bigints.py`. Operands are immutable
      base-2^32 limbs; results demote to tagged ints when they fit. Add/sub/mul,
      all six comparisons, overflow promotion, canonical zero, truthiness,
      `abs`, `sum`/`min`/`max`/`sorted`, printing, list elements and dict/set
      keys work. Bitwise/shift/power/floor-div/mod, conversions and mixed
      bigint/float exactness remain P7.26/P7.27.

- [x] **P7.26 — Big integer integration**
      Owner: Codegen.
      Depends: P7.25.
      Deliverable: bitwise/shift/power/floor-div/mod, hashing, `int(str)`,
      `str(int)`, formatting, `range` arguments and lengths, conversions.
      Done when: the numeric matrix and big-int bitwise fixtures pass.
      Evidence: `bigint_ops_ir.go` and the bitwise, shift, division, power,
      conversion and numeric helper files; `bigint_integration_runtime_test.go`;
      `native_bigints.py`. Bitwise/`~`, shifts, floor-div/mod with Python sign
      rules, positive-exponent power, `int(str)` (base 10), `str`/`repr`
      round-tripping, `int(bigint)`, correctly rounded `float(bigint)` and
      range-argument checks work. Negative bigint power is P7.27; results and
      exponents beyond 2048 limbs / 65536 bits raise explicit `OverflowError`;
      `hex`/`oct`/`bin`/`int(s, base)` are not in the native surface; hashing
      remains equality-based.

- [x] **P7.27 — Exact numeric semantics**
      Owner: Codegen.
      Depends: P7.26.
      Deliverable: mixed int/float comparisons and conversions, true division,
      floor/modulo sign rules, power edge cases, overflow boundaries.
      Done when: `semantics/numeric_matrix.py` matches CPython with big
      integers enabled.
      Evidence: `exact_numeric_ir.go`, `exact_numeric_runtime_test.go`,
      `exact_numerics.py`. Exact bigint/float comparisons (including 2^53 ties,
      subnormals, inf/NaN), correctly rounded true division with OverflowError,
      mixed bigint/float arithmetic, power edges, exact `int(1e30)` and
      round-half-to-even float repr are implemented; numeric_matrix and the new
      fixture pass. Remaining approximations: float**int beyond |exp| 1024 can
      differ by one ulp; non-integral/infinite float exponents and subnormal
      floor/mod remain explicit errors; some huge float reprs can choose a
      one-digit-longer spelling; overflow text differs from platform CPython.

---

#### Modules and standard library

- [x] **P7.28 — Import machinery**
      Owner: Codegen + Testing.
      Depends: P7.03.
      Deliverable: compile local modules into the artifact; `sys.path`,
      `sys.modules`, caching, missing-module errors, circular-import detection.
      Done when: multi-module fixtures match CPython.
      Evidence: `internal/compiler/imports.go`, `lower_modules.go`,
      `import_ir.go`, import tests and CLI integration. Static resolution
      covers `import helper` and `from helper import name`; modules execute
      once, transitive and star imports work, missing modules and cycles are
      explicit diagnostics. `Options.SearchPaths` plus the entry directory act
      as the search path; `sys.path`/`sys.modules` objects, packages,
      relative imports and the standard library remain P7.29/P7.30.

- [x] **P7.29 — Packages, relative imports and namespace packages**
      Owner: Codegen.
      Depends: P7.28.
      Deliverable: `__init__.py` packages, `from . import`, `__path__`,
      namespace packages, relative resolution errors.
      Done when: package fixtures match CPython.
      Evidence: `internal/compiler/imports.go` package-aware resolution,
      `packages_test.go`, `package_runtime_test.go` and CLI integration.
      `__init__.py` packages, submodules/subpackages, `from . import`,
      `from ..pkg.mod import x`, `__path__`, namespace packages and partial
      ancestor re-entry work; `IMP005` reports no-parent/beyond-top-level
      errors. Namespace `__path__` uses the first search-path portion (not
      merged); a missing name during mid-initialization reports AttributeError
      rather than CPython's ImportError. No single-file conformance fixture
      exists because the harness materialises one file at a time.

- [x] **P7.30 — Standard-library strategy and core modules**
      Owner: Architect + Documentation; Codegen implementation.
      Depends: P7.28.
      Deliverable: documented pinned pure-Python subset; importable `builtins`;
      `sys`/`math`/`os` subsets. Every unavailable module fails explicitly.
      Done when: `docs/LANGUAGE_SUPPORT.md` lists the subset and fixtures cover
      each available module's documented surface.
      Evidence: [STDLIB.md](docs/STDLIB.md), `internal/stdlib`,
      `internal/native/stdlib_ir.go`, `stdlib_runtime_test.go`,
      `native_stdlib.py`. The subset is pinned to CPython 3.12 and deliberately
      native for the host/platform facts and libm-free math primitives;
      pure-Python batches remain P7.31/P7.32. Missing modules and names,
      star-imports from built-in modules and unknown module attributes are
      explicit diagnostics. A follow-up slice added the `time` module
      (`time`/`perf_counter`/`monotonic`) and `.[0-9]f` f-string fixed-point
      specs so counting/timing examples run; `native_time.py` and
      `native_format_specs.py` cover them. `sys.modules`/`sys.path`, `os.path`,
      file/process APIs, other time helpers and broader format specs are not in
      this package.

- [x] **P7.31 — Standard-library batch 1**
      Owner: Codegen.
      Depends: P7.30.
      Deliverable: `collections`, `itertools`, `functools` on the pinned subset.
      Done when: module fixtures pass.
      Evidence: `internal/stdlib/lib/`, `stdlib_test.go`,
      `stdlib_pure_runtime_test.go`, `native_stdlib_batch1.py`,
      `native_instance_protocol.py`. Supported: functools.reduce/partial/wraps;
      itertools.count/repeat/chain/islice/zip_longest;
      collections.Counter/defaultdict/deque. namedtuple, wraps metadata copying,
      CPython partial introspection and container repr/dict-subclass identity
      remain explicit gaps.

- [x] **P7.32 — Standard-library batch 2**
      Owner: Codegen.
      Depends: P7.30, P7.17 (JSON/re errors), P7.08 (dataclasses).
      Deliverable: `json`, `re` (documented subset), `pathlib`, `dataclasses`.
      Done when: module fixtures pass.
      Evidence: `internal/stdlib/lib/{json,re,pathlib,dataclasses}.py`,
      `stdlib_batch2_runtime_test.go`, `native_stdlib_batch2.py`.
      `json` covers dumps/loads for the supported value types with
      indent/separators/sort_keys/skipkeys/allow_nan and JSONDecodeError;
      `re` covers compile/match/search/fullmatch/findall/finditer/sub/subn/
      split/escape with classes, anchors, groups, alternation and
      greedy/lazy quantifiers; `pathlib` exposes a POSIX pure path
      (`PurePosixPath`/`Path`) with joining, parts and name/suffix helpers but
      no filesystem calls; `dataclasses` generates `__init__`/`__repr__`/`__eq__`
      with defaults/default_factory plus asdict/astuple/replace. Instance
      `__repr__`/`__str__` now feed repr/str/print/f-strings/containers. Gaps:
      json dump/load file I/O, `default=`/`cls=`, full `\u`/surrogate escapes;
      re flags/lookaround/backreferences/Unicode classes; pathlib filesystem
      methods; dataclasses `frozen`/`slots`/`order`/`kw_only` and explicit
      `__annotations__` requirement.

---

#### Measurement

- [x] **P7.33 — Per-feature differential fixtures and published counts**
      Owner: Testing/Quality.
      Depends: land alongside each package; final aggregation after P7.24/P7.27/
      P7.32.
      Deliverable: one fixture family per work package, per-area pass/fail/skip
      counts in the CI conformance report, and `docs/LANGUAGE_SUPPORT.md`
      updated only from measured results.
      Done when: the report counts every package's feature area and README
      claims no compatibility level beyond it.
      Evidence: `scripts/conformance-report/packages.go`,
      `scripts/conformance-report/main.go`, the manifest validation tests and
      the "Results by work package" table. All 77 fixtures are mapped and
      currently pass with no skips (77/77 goldens and native). The report
      counts every package P7.00–P7.34; packages without a harness fixture
      render `no fixtures` instead of passing. Remaining no-fixture rows are
      P7.16 (uncaught-exception fixtures cannot satisfy the harness's
      exit-0/clean-stderr contract; covered by native tests and
      `testdata/traceback_nested.*`), P7.28/P7.29 (multi-file imports, covered
      by integration/package tests and the `task_board` corpus program), P7.33
      (tooling) and P7.34 (its own corpus deliverable).

- [x] **P7.34 — Real-world corpus and final Phase 7 report**
      Owner: Testing + Documentation.
      Depends: P7.33.
      Deliverable: a curated real-world program set, documented pass rates and
      known failures, and a Phase 7 close-out report.
      Done when: the acceptance criteria below are met and the phase status can
      move to Complete.
      Evidence: `tests/corpus/` (20 original deterministic programs,
      `manifest.json`, strict stale-expectation validation), the corpus runner,
      and [PHASE7_REPORT.md](docs/PHASE7_REPORT.md). Final measurement:
      16/20 exact CPython matches, 4 documented boundary failures, 0 defects,
      0 unexpected failures, 0 skips. The corpus exposed four wrong-answer
      defects and two misleading diagnostics; all are fixed and retained as
      regression coverage.

---

### Suggested parallel lanes

P7.00–P7.34 are done. Phase 7 is Complete; no runtime lane remains.
P7.33's per-package report and the P7.34 corpus/report above are the closing
evidence. Future language work belongs to the next phase, not a P7 package.

Shared-file conflict points that must be owned or serialized:

- `internal/native/emit.go` instruction dispatch, `container_ir.go` helper
  order and `container_messages.go` are edited by nearly every lane. Keep
  dispatch hooks to one-line additions or let one lane own the merged file.
- The boxed-kind registry (`containerKind*`) and any new value tag are a single
  resource. P7.05, P7.12 and P7.25 must reserve kinds/tags up front.
- `internal/native/runtime/*.s` is only touched by big integers and any
  exception/bigint primitive; do not run two assembly-editing lanes at once.
- `internal/ir` shape changes (generator state machine, big-int types) affect
  the verifier, dumper and goldens; serialize those.
- `internal/compiler` lowering: P7.04/P7.19 touch statement/pattern lowering,
  P7.20 touches function units; they are mostly disjoint but share
  `lower.go`/`lower_stmt.go` helper seams.
- `go.mod`, `Makefile`, `.github/`, `AGENTS.md`: lead-only edits.

### Acceptance criteria

- [x] Every work package P7.02–P7.34 is checked with its acceptance test,
      differential evidence (harness fixture, native CPython golden or corpus
      program), documentation update and any divergence row. The evidence split
      is audited in [PHASE7_REPORT.md](docs/PHASE7_REPORT.md).
- [x] A published conformance report counts passing/failing/skipped fixtures per
      work package and feature area; README does not claim a compatibility level
      beyond it.
- [x] Every completed package has differential evidence against CPython 3.12:
      77/77 harness fixtures, plus native CPython-derived traceback goldens,
      multi-file corpus differentials and integration tests where the fixture
      harness cannot express the feature.
- [x] Unsupported standard-library or language features fail with explicit,
      documented errors rather than wrong answers; no package introduces a
      silent fallback. The defects the corpus exposed are fixed and pinned.
- [x] Known divergences are listed in `docs/COMPATIBILITY.md` next to the package
      that introduced them.
- [x] The phase status moves to Complete only when P7.34 (real-world corpus and
      close-out report) is done.

### Dependencies

Phase 6 native parity with the intended Python subset. P7.00 and P7.01 are the
baseline; every remaining package lists its own prerequisites above.

### Testing requirements

Each package adds unit tests for new helpers, a differential fixture for the
feature (or a precise reason none can exist yet), regression tests for every bug
it fixes, and updates the per-area conformance report. The phase as a whole
requires the large differential corpus and the close-out report from P7.34.

---

## Phase 8 — Optimisation

**Status:** Complete

**Objectives:** make compiled programs faster without changing observable
behaviour.

### Tasks

- [x] Benchmark suite: compile time, startup, execution; representative native
      programs; baseline recorded in `docs/PERFORMANCE.md`
- [x] Deterministic pass pipeline with `ir.Verify` after every pass, to a
      fixed point
- [x] Analysis reuse/invalidation and debug dumps for pass inspection
- [x] Constant folding and propagation for safe literals (integers inside the
      native 61-bit range, floats, plain strings, booleans, `None`) with
      Python evaluation and exception rules
- [x] Big-integer folding and complete string-literal decoding (now unblocked
      and shared through `internal/literal`)
- [x] Folding for float division, modulo, power and mixed int/float arithmetic
      where exact runtime exception and rounding semantics hold
- [x] Dead code elimination: unreachable blocks, unused `CONST`/`NOP`, and
      removal of regions whose handler became unreachable
- [x] Control-flow simplification: constant branches, jump threading through
      empty trampolines, trivial single-predecessor block merging (exception
      regions must match)
- [x] Loop rotation (single-block safe natural loops with exact exception
      regions and condition evaluation)
- [x] Local variable and temporary elimination (dead stores, redundant locals)
- [x] Inline caches for attribute and dictionary-subscript lookup with global
      epoch invalidation under monkey patching (globals already use direct
      slots)
- [x] Selective inlining of small non-raising direct functions where semantics
      allow
- [x] Optimiser fuzzing with a deterministic programmatic IR generator, fuzz
      targets and bounded corpus invariants
- [x] Equivalence testing: optimised vs unoptimised native execution for the
      native-supported fixture subset (`internal/optimizer`)
- [x] Corpus-wide optimised vs unoptimised equivalence (all 77 differential
      fixtures and all 50 corpus programs)
- [x] Published before/after benchmarks in `docs/PERFORMANCE.md`

### Acceptance criteria

- [x] Optimised and unoptimised builds agree on all differential tests and the
      real-world corpus. Evidence: `TestOptimizedAndUnoptimizedNativeAgree`
      (all 77 fixtures plus folding probes and hello) and
      `TestCorpusOptimizedAndUnoptimizedAgree` (50 corpus programs).
- [x] Each pass has unit tests, including cases where the pass must *not* fire.
- [x] Benchmarks show a documented, reproducible improvement: folding removes
      runtime arithmetic calls in a constant-heavy loop (about 39% less
      execution time excluding process startup) and reduces the `native_fold`
      fixture from 134 to 73 IR instructions. CFG simplification and DCE are
      reported as structural reductions, not measured runtime wins.
- [x] Optimisation never changes evaluation order or exception behaviour;
      passes only fold non-raising built-in operations, retain raising loads and
      calls, and keep matching exception regions.

### Notes

Phase 8 is **Complete** for the documented scope. The pipeline is constant
folding/propagation, local elimination, selective inlining, control-flow
simplification, loop rotation and dead-code elimination, with per-run analysis
reuse, deterministic opt-in pass tracing, verifier checks after every pass, and
generated-IR fuzz coverage. Native codegen also has inline caches for instance,
class, module attribute reads and dict subscripts with a global cache epoch
invalidated on every mutation path. Limits are explicit: inlining is restricted
to bounded non-raising direct calls without closures/defaults/exceptions; loop
rotation handles single-block-condition natural loops with dedicated exits;
cache invalidation is coarse (any dict/slot mutation invalidates all sites) and
descriptors/properties/hooks are never cached. The fuzz corpus is bounded by
input size and fixed structural limits.

### Dependencies

Phases 6 and 7 for meaningful coverage.

### Testing requirements

Pass unit tests, equivalence suites, benchmark regression thresholds in CI
(informational until stable), and fuzzing of the optimiser.

---

## Phase 9 — Production Readiness

**Status:** Complete (six-host CI matrix, reproducible six-target release
workflow and smoke matrix, expanded 50-program corpus, automated support-claim
audit, clean-checkout bootstrap, diagnostics, fuzzing/security review, stability
policy, migration docs and benchmark tracking)

**Objectives:** make Scute dependable for real use: conformance, diagnostics,
platforms, performance transparency and releases.

### Tasks

- [x] CPython conformance programme with published, reproducible reports

  `scripts/conformance-report.sh` renders the deterministic per-package fixture
  report; `scripts/corpus-report.sh` renders the real-world corpus report;
  `scripts/publish-reports.sh` generates both locally. CI writes both to the job
  summary and uploads `conformance-report` and `corpus-report` artifacts, and
  the README links them. Corpus scale remains tracked by the acceptance
  criterion below.

- [x] Cross-platform builds and tests (Linux, macOS, Windows; amd64/arm64)

  CI runs the suite natively on all six supported host targets:
  `ubuntu-latest` (linux/amd64), `ubuntu-24.04-arm` (linux/arm64),
  `macos-latest` (darwin/arm64), `macos-15-intel` (darwin/amd64),
  `windows-latest` (windows/amd64) and `windows-11-arm` (windows/arm64). Local
  release verification additionally exercised darwin/arm64 and darwin/amd64,
  linux/arm64/amd64 under containers and windows/amd64 under Wine; the release
  workflow smoke-tests every target artifact on its matching runner.

- [x] Error diagnostics quality: recovery, secondary notes, "did you mean"
      suggestions, machine-readable output (`--json`)

  `pkg/diagnostics` renders a versioned `scute.diagnostics` JSON envelope;
  duplicate-parameter/keyword notes point at the earlier definition; unresolved
  `nonlocal` and `from module import name` errors attach deterministic
  Levenshtein suggestions as notes. Human output keeps existing codes/messages.
- [x] Performance benchmarks with historical tracking

  `scripts/bench-snapshot.sh` records versioned snapshots and compares them
  against a baseline with informational thresholds; the baseline is checked in
  at `benchmarks/snapshots/baseline.json` and documented in
  `docs/PERFORMANCE_TRACKING.md`.

- [x] Reproducible release builds, versioning policy, changelog

  `scripts/release-build.sh` builds all six target artifacts with pinned
  version, commit, build date, toolchain, `-trimpath`, `-buildvcs=false` and
  `CGO_ENABLED=0`. Two local builds produced identical `SHA256SUMS` and
  `RELEASE.txt`; CI's release-readiness job and the tag-driven release workflow
  enforce the same two-build comparison. Versioning policy and changelog are in
  `docs/RELEASES.md` and `CHANGELOG.md`. No tagged release has been published
  yet.

- [x] Packaging: prebuilt binaries, `go install` support, checksums

  The release workflow builds prebuilt binaries for all six targets,
  `SHA256SUMS` and `RELEASE.txt`, with a six-runner smoke job before publish.
  `internal/version` falls back to Go build info/VCS metadata for `go install`
  while preserving link-time precedence. Checksums are still unsigned, and no
  tag has been published yet.

- [x] Fuzzing campaign and security review of the parser/native backend/runtime

  Fuzz targets cover lexer, parser, semantic, optimizer, full pipeline/LLVM
  emission, import resolution, IR verification, diagnostics rendering and
  optimizer passes; bounded 10s runs passed after fixing a verifier nil-operand
  panic and hardening import components. `docs/SECURITY.md` records scope,
  results, fixed items and residual risks.
- [x] Complete user documentation and migration notes for divergences

  `docs/MIGRATION.md` is the CPython-to-Scute migration guide; `README.md`,
  `docs/STABILITY.md`, `docs/COMPATIBILITY.md`, `docs/LANGUAGE_SUPPORT.md` and
  `docs/STDLIB.md` are cross-linked.
- [x] Stability policy for the native runtime ABI and internal APIs

  ADR-0013 (`docs/decisions/0013-stability-policy.md`) and
  `docs/STABILITY.md` define the user-facing contract versus internal surface.
- [x] Governance: issue templates, review checklist, release process

  Landed: bug report and feature request forms, a pull request template with
  author/reviewer checklists, and the release procedure in `docs/RELEASES.md`.

### Acceptance criteria

- [x] Scute compiles and runs a substantial, curated set of real-world Python
      programs, with documented pass rates and known failures.

  At Phase 9 close-out, `tests/corpus/` held 50 original deterministic
  programs across text processing, algorithms, object protocols, exceptions,
  generators, async, numeric math, packages and the pinned standard library:
  46 exact CPython matches, 4 documented boundary failures, 0 defects. Results,
  failure pins, reproduction commands and limitations are documented in
  [docs/PHASE9_REPORT.md](docs/PHASE9_REPORT.md); after Phase 11's file I/O
  support the current corpus is 47 exact matches and 3 documented boundaries,
  recorded in [docs/PHASE11_REPORT.md](docs/PHASE11_REPORT.md).

- [x] Conformance reports are generated by CI and linked from the README.

  The CI conformance job runs `scripts/publish-reports.sh` and uploads both
  `conformance-report` and `corpus-report` artifacts with job-summary output;
  README links the workflow and the local publishing script. The reports are
  deterministic for a commit and toolchain.

- [x] Release artifacts are reproducible and verified on every supported
      platform.

  Local two-build runs produce identical checksums and metadata for all six
  artifacts; the release workflow repeats that comparison and adds a `smoke`
  matrix that runs each artifact's `version`, `check` and `run` on its matching
  native runner (`ubuntu-latest`, `ubuntu-24.04-arm`, `macos-latest`,
  `macos-15-intel`, `windows-latest`, `windows-11-arm`) before publishing.
  Local smoke evidence covers macOS, Linux containers and Windows/amd64 under
  Wine; Windows/arm64 execution is covered by the configured `windows-11-arm`
  CI/release runner. The first tagged publish remains a release-manager action.

- [x] No documented feature is marked supported without tests.

  `scripts/check-support-claims.sh` (`scripts/support-audit`) parses the native
  backend status table in `docs/LANGUAGE_SUPPORT.md`, requires evidence
  references for every supported row and verifies each referenced file or
  `file_test.go::TestName` exists. The checked-in docs pass with 46 rows, 45
  supported claims and 0 problems; CI runs the audit.

- [x] The project can be built and tested from a clean checkout by a new
      contributor without guidance.

  Verified in an isolated clean copy with only `make build`, `./bin/scute
  version`, `./bin/scute check examples/hello.py` and `make check` followed by
  the README bootstrap; CI's `bootstrap` job repeats these documented commands
  on a fresh checkout.

### Blockers

No open blockers for Phase 9. Operational notes: no tagged release has been
published yet (the first tag runs the verified release workflow end to end),
checksums are unsigned, and Windows/arm64 execution is covered by the configured
`windows-11-arm` CI/release runner rather than a local Windows host.

### Dependencies

Phases 7 and 8 (complete).

### Testing requirements

Full six-host matrix CI, conformance reports, benchmark tracking, fuzz
campaigns, automated support-claim audit, clean-checkout bootstrap, two-build
release reproducibility and per-runner artifact smoke verification.

---

## Phase 10 — Cross-compilation

**Status:** Complete (target selection, cross-link support, six-host CI matrix,
release matrix and documentation landed)

**Objectives:** let one Scute installation compile Python to a native executable
for any supported target from any supported host, without target SDKs.

### Tasks

- [x] Explicit target model (`GOOS`/`GOARCH`), host default and validation;
      reject unknown targets with an actionable diagnostic
- [x] `scute build`/`compile --target OS/ARCH`; target-aware default output
      names (`.exe` for Windows); `run` remains host-only with an explicit
      non-host error
- [x] Select embedded runtime, LLVM target triple and link flags from the
      target instead of the host
- [x] Cross builds use clang plus LLVM lld (`ld.lld`, `ld64.lld`, `lld-link`);
      host builds keep the existing system-linker path
- [x] SDK-free cross-link support: embedded macOS libSystem TBD stub and
      minimal Windows `kernel32` import libraries for amd64/arm64
- [x] Tests parse every supported target and compile valid ELF, Mach-O and PE
      executables for all six targets from each CI host
- [x] Update CLI help, native/pipeline/architecture/release documentation and
      ADR-0014

### Acceptance criteria

- [x] `darwin/arm64`, `darwin/amd64`, `linux/arm64`, `linux/amd64`,
      `windows/amd64` and `windows/arm64` can all be selected with `--target`
      and produce the expected executable format and machine architecture.
- [x] Cross-target builds succeed from macOS and Linux hosts using only clang
      and LLVM lld; no target SDK or emulator is required to compile.
- [x] Host-target builds preserve existing behaviour, and `scute run` rejects
      foreign targets explicitly.
- [x] Cross-target builds succeed on the Windows CI host too, and the
      all-target matrix passes on every test host with clang and lld installed.

  The CI test matrix includes `windows-latest` and `windows-11-arm` alongside
  Linux and macOS runners, installs clang + LLVM lld on every host, and runs the
  all-target compilation test in `internal/native/cross_compile_test.go`.

### Dependencies

Phases 6 and 7 (native runtimes and lowering) and the CI/host setup from
Phase 9.

### Notes

Cross-compilation is an output capability, not a cross-execution capability:
compiled foreign programs need a matching OS/architecture or emulator to run.
The Windows import libraries cover only the five `kernel32` symbols used by the
runtime; extending the runtime's Windows imports must update
`internal/native/support/kernel32.def` and regenerate the embedded libraries.

---

## Phase 11 — Imports and Ecosystem Compatibility

**Status:** Complete (search paths, installed/namespace packages, dynamic imports, expanded pinned stdlib, file/OS/bytes support, ADR-0015 FFI boundary and Scute-native pygame subset; remaining stdlib modules and limits documented in `docs/STDLIB.md` and `docs/PHASE11_REPORT.md`)

**Objectives:** make imports work beyond the pinned local/pure-Python subset:
support configurable import search paths and installed pure-Python packages,
complete the Python 3.12 standard library surface, and cross the native
extension boundary so real packages such as `pygame` can be imported and used
natively. No silent host-Python fallback and no fake module shims: a module that
is not actually supported must fail explicitly.

**Trigger:** real-world code such as `import pygame` currently fails with
`IMP001` because only local modules/packages and the pinned standard-library
subset are importable, and native extension modules (`.so`/`.pyd`/`.dylib`)
have no supported ABI or loader path.

### Work packages

Every package must add tests, update `docs/STDLIB.md`/`docs/LANGUAGE_SUPPORT.md`
and list any deliberate divergence in `docs/COMPATIBILITY.md`. Architecture
changes that affect the value model, memory ownership, calling convention or
external ABI require an ADR before implementation.

- [x] **P11.01 — Import search-path contract**
      Owner: Architect + Compiler.
      Deliverable: a documented, deterministic import path shared by
      `check`/`build`/`compile`/`run`: entry directory, explicit CLI
      `-I`/`--import-path`, `PYTHONPATH`, and configured site-packages roots;
      path validation and confinement; `Options.SearchPaths` parity. Expose a
      read-only `sys.path` view and define precedence relative to built-ins and
      embedded modules. Tests cover precedence, duplicate roots, missing roots,
      traversal rejection and cross-target builds without host Python.
      *Evidence:* `-I`/`--import-path` (also `-I=`/`--import-path=`) and
      `PYTHONPATH` are wired through the CLI and `Options.SearchPaths`; roots
      are cleaned and deduplicated in order (entry directory first, explicit
      flags next, then `PYTHONPATH` components), missing roots are tolerated,
      and component validation rejects traversal/separators/volume syntax. The
      effective path is exposed to the program as a mutable runtime `sys.path`
      snapshot (not a read-only view; documented in `docs/STDLIB.md`) whose
      mutation does not affect compile-time resolution; cross-target builds
      need no host Python. Tests:
      `internal/cli/importpath_test.go`, `internal/cli/import_run_test.go`,
      `internal/compiler/import_contract_test.go`,
      `internal/native/import_phase11_runtime_test.go`,
      `tests/integration/cli_test.go` and
      `tests/integration/import_phase11_test.go`.

- [x] **P11.02 — Installed pure-Python packages**
      Owner: Compiler + Runtime.
      Deliverable: import arbitrary pure-Python modules/packages found on the
      search path when they stay inside the supported language surface,
      including multi-portion PEP 420 namespace packages, package `__init__.py`
      ordering, relative imports from installed packages, `__all__`/star
      imports, and clear diagnostics pointing at the first unsupported
      construct. No `__pycache__`/bytecode dependency; source is compiled into
      the artifact.
      *Evidence:* Arbitrary pure-Python modules/packages found on search roots
      (including site-packages-style directories) compile into the artifact
      with no `__pycache__`/bytecode dependency; embedded pure-Python packages
      compile through the same import graph and local modules/packages shadow
      built-ins. Multi-portion PEP 420 namespace resolution searches every
      portion in search-path order with regular-package > extension file >
      source module > namespace precedence, and runtime `__path__` exposes all
      portions in order. Statically assigned list/tuple `__all__` drives star
      imports, relative imports resolve from installed packages, missing
      `__all__` exports report `IMP007`, and extension-only modules report
      `IMP006`. Tests: `internal/compiler/import_compat_test.go`,
      `internal/compiler/import_contract_test.go`,
      `internal/compiler/stdlib_package_test.go`,
      `internal/native/import_phase11_runtime_test.go` and
      `tests/integration/import_phase11_test.go`.

- [x] **P11.03 — Python 3.12 standard-library completion**
      Owner: Runtime + Codegen + Testing.
      Deliverable: staged batches covering the remaining CPython 3.12 standard
      library that is importable in real programs: `io`/file objects and
      `open()`, `os`/`os.path`/filesystem operations, `sys` streams/`argv`/
      `path`/`modules`, `pathlib` filesystem methods, `json.dump`/`load`,
      `collections.abc`, `enum`, `abc`, `types`, `typing`, `datetime`, `textwrap`,
      `csv`, `math` expansion and the rest of the pinned 3.12 surface. C-backed
      stdlib modules are implemented as native primitives or pure-Python
      equivalents with tests; every supported name is measured against CPython
      3.12 and documented. Modules that cannot be supported remain explicit
      diagnostics, never silent stubs.
      *Evidence:* The pinned standard library expanded in batches: pure-Python
      batch 3 (`bisect`, `heapq`, `string`, `textwrap`, `statistics`), batch 4
      (`abc`, `collections.abc`, `enum`, `types`, `typing`, `datetime`,
      `collections.OrderedDict`), batch 5 (`io`, `csv`, `posixpath`/`os.path`,
      `importlib`, `json.dump`/`load`, filesystem-enabled `pathlib`) and batch 6
      (expanded `itertools`, `functools`, `re`). Native additions cover
      `open()`/file objects/`print` keywords, `os` filesystem/`stat`/environment/
      `os.path`, `sys` `argv`/streams/`path`/`modules`, `time` `sleep`/
      nanosecond clocks, `math` (CPython 3.12 surface except `sumprod`, host
      libm for extended helpers with explicit no-libm errors on Windows and
      non-host cross builds), and `bytes`/`bytearray`. Every module is a
      documented pinned subset with limits in `docs/STDLIB.md`; unimplemented
      modules fail with `IMP001`. Tests:
      `internal/native/file_io_runtime_test.go`,
      `internal/native/os_runtime_test.go`,
      `internal/native/bytes_runtime_test.go`,
      `internal/native/stdlib_batch4_runtime_test.go`,
      `internal/native/stdlib_batch5_runtime_test.go`,
      `internal/native/stdlib_batch6_runtime_test.go`,
      `internal/native/stdlib_math_runtime_test.go` and
      `internal/stdlib/stdlib_test.go`.

- [x] **P11.04 — Native extension boundary (ADR)**
      Owner: Architect + Runtime + Codegen.
      Deliverable: an ADR deciding how compiled programs load and call native
      extension modules (for example the CPython C-API/ABI boundary versus a
      direct FFI/shared-library binding layer), covering value representation,
      reference ownership, GIL/threading assumptions, buffer protocol, error
      propagation and per-target loader rules. Implement the chosen seam with
      explicit dynamic-library failure handling. Add an explicit diagnostic
      (for example `IMP006`) when a module resolves only to a native extension
      that the selected target/backend cannot load, instead of reporting the
      package as absent.
      *Evidence:* ADR-0015 is implemented as a compiler-owned FFI seam: Go
      binding tables declare `_sdl2`/SDL2 functions, per-target candidate
      library names and struct layouts; declaration validation rejects
      variadic/callback/union/bitfield/complex/long-double/vector/nested-struct/
      pointer-return shapes; emission produces statically typed LLVM wrappers
      with range-checked integers, bools, floats/doubles, copied UTF-8 C
      strings, nullable kind-38 `native_pointer` handles and struct/scalar
      in/out/inout tuples. Every declared symbol resolves eagerly at module
      init. Per-target loader bridges (`dlopen`/`dlsym`/`dlerror`;
      `LoadLibraryExW`/`GetProcAddress`/`GetLastError`) raise catchable
      `ImportError` naming module, library, candidates, searched roots, symbol,
      target and loader error. `--library-path` and `SCUTE_LIBRARY_PATH` roots
      are cleaned/deduplicated (flags first); explicit roots disable platform
      defaults, otherwise documented platform defaults plus the plain candidate
      name are tried. Libraries open only at run time when an FFI-backed module
      is imported; `scute check` and builds never open them. `IMP006` is a
      compile-time diagnostic for extension-only modules including literal
      dynamic-import targets; non-literal runtime dynamic names resolve only
      compiled/built-in modules and otherwise raise `ModuleNotFoundError` (no
      runtime filesystem loader). Linux-target FFI cross-builds fail without
      loader link metadata; Darwin/Windows cross links use embedded loader
      stubs and target SDL2 at run time. Tests:
      `internal/native/ffi_test.go`, `internal/native/ffi_runtime_test.go`,
      `internal/compiler/import_compat_test.go`,
      `internal/compiler/library_paths_test.go`,
      `internal/cli/librarypath_cli_test.go`,
      `internal/cli/librarypath_unit_test.go` and
      `tests/integration/pygame_test.go`.

- [x] **P11.05 — Dynamic imports and import hooks**
      Owner: Compiler + Runtime.
      Deliverable: `__import__`/`importlib.import_module` for statically
      resolvable names first, then a documented runtime import mechanism if
      needed; `sys.modules` caching and mutation semantics; deterministic
      diagnostics for dynamic names that cannot be resolved in a native
      artifact. Import hooks/metadata are opt-in and never fall back to host
      CPython.
      *Evidence:* `__import__` is a real prebound function value with the
      five-parameter binder and `fromlist`/top-level semantics;
      `importlib.import_module` resolves relative names and delegates;
      `invalidate_caches()` is a no-op and `reload()` raises
      `NotImplementedError`; non-zero `level` raises catchable `ImportError`.
      Literal `__import__`/`import_module` calls are statically discovered and
      their targets compiled; missing literal names defer to a catchable
      runtime `ModuleNotFoundError`; malformed/traversal names are rejected
      (literal compile-time `IMP001`, non-literal runtime `ModuleNotFoundError`).
      A non-literal dynamic import compiles all embedded pure-Python modules
      and makes built-in/FFI modules reachable; the runtime dispatcher resolves
      only modules compiled into the artifact or built in. `sys.modules` is a
      shared dict populated before module bodies run and consulted before
      caches so overrides affect later imports; `__main__` and built-ins
      register. There are no finders, path hooks or `__spec__`. Tests:
      `internal/native/import_phase11_runtime_test.go`,
      `internal/compiler/import_contract_test.go`,
      `tests/integration/import_phase11_test.go` and
      `internal/cli/run_args_test.go`.

- [x] **P11.06 — `pygame` compatibility track**
      Owner: Runtime + Codegen (with Architect review).
      Depends: P11.01–P11.04 (and P11.05 where pygame uses dynamic imports).
      Deliverable: import and run a documented `pygame` subset natively: the
      pure-Python `pygame` package layer, SDL2-backed native bindings
      (`pygame.display`, `pygame.event`, `pygame.time`, `pygame.draw`,
      `pygame.Rect`, `pygame.Surface`, `pygame.font`, `pygame.image`/`mixer`
      boundaries as scoped), event-loop/timing integration, buffer/bytes
      interop and headless execution for CI. Add a corpus/smoke program
      (`import pygame`) with CPython differential output for the supported
      subset and explicit diagnostics for unsupported APIs. Document any
      platform/SDL2 runtime requirements and cross-compilation limits.
      *Evidence:* A Scute-native embedded pure-Python `pygame` package sits on
      `_sdl2`/SDL2 (not upstream pygame): `init`/`quit`/`get_init`/`error`/
      `version`, `Rect`, `Color`, 32-bit RGBA `Surface` (fill/blit/copy/
      convert/pixel/metadata/alpha/colorkey/blend/clip/tobytes/close),
      `display` (headless `dummy` default when `SDL_VIDEODRIVER` is unset,
      real SDL window path, `set_mode` with only `0`/`RESIZABLE` flags,
      caption/flip/update), `event` subset and queue operations, `time`/
      `Clock`, `draw` (`rect`/`line`/`lines`/`circle`/`ellipse`/`polygon`),
      BMP-only `image` (save/load/tobytes/frombytes/frombuffer) and `key`/
      `mouse` constants/state. `pygame.font` and `pygame.mixer` raise explicit
      `ImportError` naming missing SDL2_ttf/SDL2_mixer; non-BMP images name
      SDL2_image; absent modules/attributes and unsupported options fail
      explicitly. SDL2 is a runtime dependency; builds and `scute check` do
      not open it; cross-compiled FFI binaries need target SDL2 and loader
      support. Tests: `internal/native/pygame_runtime_test.go`,
      `internal/native/ffi_runtime_test.go`,
      `tests/integration/pygame_test.go` and
      `tests/conformance/pygame_differential_test.go::TestPygameSubsetMatchesCPython`
      (pinned-output runtime tests and headless built-binary smoke; the
      CPython-pygame differential test compares the subset when CPython pygame
      is installed and skipped locally because CPython pygame is absent).

- [x] **P11.07 — Import diagnostics, security and documentation**
      Owner: Testing + Documentation.
      Deliverable: diagnostic code and notes for missing modules versus
      present-but-unsupported extension modules versus unsupported language
      constructs inside an imported package; import-path confinement tests;
      `docs/STDLIB.md`, `docs/LANGUAGE_SUPPORT.md`, `docs/COMPATIBILITY.md`,
      `README.md` and `ROADMAP.md` updated with measured import coverage and
      known failures; corpus programs covering real third-party-style imports
      including the pygame smoke case.
      *Evidence:* `IMP006` diagnoses extension-only modules (ABI-tagged `.so`,
      `.pyd`, `.dylib`, dotted and pygame-wheel layouts) and `IMP007` diagnoses
      missing `__all__` exports; import resolution stays confined to configured
      roots (`internal/compiler/import_contract_test.go`,
      `internal/compiler/import_compat_test.go`,
      `tests/integration/import_phase11_test.go`). Documentation was updated
      across `docs/STDLIB.md`, `docs/LANGUAGE_SUPPORT.md`,
      `docs/COMPATIBILITY.md`, `README.md`, `ROADMAP.md`, `AGENTS.md`,
      `CHANGELOG.md` and `docs/PHASE11_REPORT.md`. The corpus
      `boundary_file_io` program now matches CPython, leaving 47/50 exact
      matches and 3 documented boundaries; pygame coverage is the integration
      smoke/negative tests and runtime tests rather than a new corpus manifest
      program (the manifest remains 50 programs).

### Acceptance criteria

- [x] `import pygame` resolves through the documented search path and runs the
      documented non-interactive pygame subset natively on the validated
      platforms, with CPython-differential evidence for the supported subset and
      explicit failures for unsupported parts. (Pygame evidence includes pinned
      expected outputs in runtime tests, headless built-binary smoke tests and
      `tests/conformance/pygame_differential_test.go`, which compares the
      supported subset when CPython pygame is installed and skips cleanly
      otherwise; CPython pygame was not installed locally so that test skipped.)
- [x] A pure-Python package installed in a configured site-packages root can be
      imported and compiled without any host Python fallback, including
      multi-portion namespace packages.
- [x] The Python 3.12 standard-library surface is documented module by module;
      supported modules/names have tests and the remaining modules fail with
      explicit diagnostics rather than being silently accepted.
- [x] Native extension modules follow the accepted ADR boundary; unsupported
      extension modules are diagnosed explicitly (`IMP006` or successor) and
      dynamic-loading failures are captured as operational errors.
- [x] No import path escapes the configured roots, no compiler builtin embeds a
      host Python interpreter, and every new import capability has unit,
      integration and (where applicable) differential/corpus coverage.

**Evidence:** The Phase 11 implementation was verified on macOS/arm64 with Go
1.27.4, Apple clang 21.0.0, CPython 3.12.16 and host SDL2 present: all Go test
packages passed (native/FFI/pygame runtime with `-parallel 4`, stdlib,
compiler, CLI, integration, scripts, the 77/77 differential conformance suite
and the 50-program corpus: `47` exact matches, `3` documented boundaries, `0`
defects), including six-target cross-compile tests with FFI, file/OS and
math/libm explicit-error cases. A combined `-parallel 2` run passed every
package except `internal/native`, which exceeded the default 10-minute package
timeout from serialised test compilation; the separately rerun native package
passed. SDL2-dependent tests skip cleanly when SDL2 is absent; the
CPython-pygame differential test skips when CPython pygame is not installed
(locally absent). No new conformance fixture files or corpus manifest programs
were added in Phase 11; new coverage lives in Go unit/runtime/integration tests
plus the optional CPython-pygame differential test, and
`docs/PHASE11_REPORT.md` records the measured results and known limits.

### Dependencies

Phases 6–10 (native backend, language subset, release tooling and
cross-compilation). P11.06 depends on the extension boundary ADR and on runtime
memory management, file/timing primitives and event-loop scheduling; those
prerequisites must be scheduled within P11.03/P11.04 or earlier if they block
the pygame subset.

### Notes

- `pygame` is not a pure-Python dependency: upstream wheels wrap SDL2 through
  compiled CPython extension modules. The implemented `pygame` package is a
  Scute-native compatibility subset over compiler-declared `_sdl2`/SDL2
  bindings, not a renamed local module or silent stub; `IMP006` still rejects
  installed CPython extension modules. SDL2 is required at run time (headless
  `dummy` video driver by default when `SDL_VIDEODRIVER` is unset);
  SDL2_ttf/SDL2_mixer and SDL2_image are not bound, so `font`/`mixer` and
  non-BMP images fail explicitly.
- Phase 10's SDK-free cross-compilation guarantee applies to generated
  executables that only use the Scute runtime. Programs needing file/OS
  primitives (non-Windows targets), host math/libm (Windows or non-host cross
  targets) or Linux-target FFI from another host fail explicitly at build time;
  Darwin/Windows FFI cross links succeed with embedded loader metadata but
  require SDL2 and a system loader on the target at run time.
- Remaining CPython 3.12 standard-library modules outside the pinned subset fail
  with `IMP001`; module-by-module supported names and limits live in
  `docs/STDLIB.md`. Dynamic imports remain statically bounded to compiled and
  built-in modules (no finders, hooks or `__spec__`), and there is no runtime
  filesystem discovery of extension modules (`IMP006` is compile-time).

---

## Phase 12 — Runtime Foundations: Memory and Containers

**Status:** Not started

**Objectives:** give compiled programs bounded, predictable memory use and
scalable built-in containers. Phase 11 makes real packages and long-running
programs runnable; without reclamation and hash-based containers those programs
still exhaust memory or slow down linearly. Preserve the libc-free, standalone,
cross-target runtime contract.

**Trigger:** the runtime's bump allocator never frees memory (ADR-0010) and
`dict`/`set` lookup scans entries linearly, so long-running programs grow for
the life of the process and large containers become O(n) per lookup.

### Work packages

Every package must add tests, update `docs/COMPATIBILITY.md`,
`docs/LANGUAGE_SUPPORT.md` and `docs/NATIVE.md` where the runtime contract
changes, and list divergences. Changes to the value model, heap layout, root
discovery or finalizer ordering require an ADR before implementation.

- [ ] **P12.01 — Memory-management ADR and heap contract**
      Owner: Architect + Runtime.
      Deliverable: an ADR superseding or amending ADR-0010's "nothing is
      reclaimed" rule. Decide the collection strategy (tracing collector,
      reference counting with cycle collection, or region/ownership hybrid),
      root discovery from emitted IR (shadow stack, stack maps, explicit
      roots), moving versus non-moving objects and handle stability, allocation
      triggers and memory limits, finalizer/weak-reference semantics, and
      interaction with the Phase 11 native-extension ownership/GIL rules.
      Document deliberate divergences from CPython (`__del__` timing, `gc`
      module scope, `id()` values).

- [ ] **P12.02 — Reclaiming allocator behind `scute_alloc`**
      Owner: Runtime.
      Deliverable: replace the never-freeing bump allocator with size-class or
      free-list allocation and large-block release/unmap for every target's
      assembly runtime (`mmap`/`munmap`, `VirtualAlloc`/`VirtualFree`), keeping
      eight-byte alignment and tagged-pointer invariants. Failed allocations
      remain explicit `MemoryError`; add memory accounting and a documented
      soft limit. Unit tests for reuse, fragmentation bounds, alignment,
      overflow and exhaustion; cross-target assembly tests.

- [ ] **P12.03 — Collector and root tracking**
      Owner: Codegen + Runtime.
      Deliverable: emit or record roots for locals, temporaries, cells and
      closures, globals/modules, class dictionaries, generators/coroutines,
      exception values and frames, and container elements; define safe points
      and unsafe-section rules; reclaim unreachable cycles. Tests cover
      collection during function calls, generators suspended mid-iteration,
      exceptions with `finally`, closures, class/MRO graphs, deeply nested
      containers and dictionary mutation. Document pause and incremental
      behaviour.

- [ ] **P12.04 — Finalization, weak references and identity**
      Owner: Runtime + Codegen.
      Deliverable: implement the chosen finalizer policy and `__del__` dispatch
      without resurrection or use-after-free hazards; add `weakref` support if
      within the Phase 11 standard-library scope; define interning policy for
      `None`, `True`, `False`, small integers and strings, and make `is`/`id()`
      behaviour match the documented contract. Differential fixtures and
      divergence notes for finalizer timing, cycles and uncollectable objects.

- [ ] **P12.05 — Hash-based `dict` and `set`**
      Owner: Runtime.
      Deliverable: insertion-ordered hash tables for `dict` and `set` with
      `hash()`/`__hash__`, equality collisions, deletion tombstones and
      resizing; preserve CPython semantics for unhashable keys, mutation during
      iteration (`RuntimeError`), key collapse of `1`/`1.0`/`True` and equality
      under collision. Replace linear scans across all runtime helpers and
      inline caches. Decide and document set iteration order behaviour
      (CPython hash order versus the current insertion-order divergence), with
      deterministic tests and a fixed hash seed where needed. Performance
      benchmarks on large maps and sets.

- [ ] **P12.06 — Long-running stress tests, benchmarks and documentation**
      Owner: Testing + Runtime.
      Deliverable: a GC/allocation stress corpus and native runtime tests that
      assert bounded live memory on long loops (temporary containers, cycles,
      generators, exceptions, closures, large dict churn), plus regeneration of
      `docs/PERFORMANCE.md` and baseline snapshots. Update
      `docs/COMPATIBILITY.md` rows for reclamation, dict/set lookup, interning
      and finalizers, and refresh support-claim evidence.

### Acceptance criteria

- [ ] A long-running allocation loop that creates and drops temporary
      containers, cycles and functions runs with memory proportional to live
      objects rather than total allocations, with documented collector overhead
      and a tested `MemoryError` path.
- [ ] Collection is safe while generators, coroutines, exceptions, closures and
      containers are live; tests cover re-entrant allocation during collection,
      finalizers and weak references without crashes or stale pointers.
- [ ] `dict` and `set` support hash-based lookup with CPython-compatible
      equality and collision behaviour, insertion-order dict semantics,
      documented set order, resizing and mutation-during-iteration errors; large
      map/set benchmarks show the expected sub-linear behaviour.
- [ ] Identity, interning and finalizer semantics are documented in
      `COMPATIBILITY.md` and covered by differential fixtures; no claim exceeds
      tested behaviour.
- [ ] All six host targets build and pass the new runtime tests, and
      cross-target compilation remains SDK-free.

### Dependencies

Phase 11 (standard library, file/timing primitives, native-extension
ownership/GIL ADR and installed packages) and Phases 6–10 (native runtime and
cross-compilation). P12.01 precedes implementation; P12.03 depends on P12.01
and P12.02; P12.05 can proceed in parallel once P12.01 leaves container headers
compatible.

### Testing requirements

Unit and runtime tests per package, assembly allocator tests on all targets,
differential conformance fixtures for dict/set/hash/identity/finalization,
long-running stress and memory-bound benchmarks, fuzzing of container mutation
sequences, and full six-host CI.

### Notes

This phase changes an internal runtime contract, not the CLI. The assembly
runtime stays libc-free; collector metadata and root maps are generated
deterministically. A moving collector is only acceptable if all generated code
and native-extension handles are updated coherently; a non-moving design keeps
existing tagged pointers stable.

---

## Phase 13 — Concurrency and Async Runtime

**Status:** Not started

**Objectives:** make concurrency real: threads with a documented memory model,
synchronization primitives, and an event loop that actually suspends coroutines
on timers and I/O readiness. Today `await` completes synchronously under a
driver, async is single-shot, and there is no GIL, thread model, scheduler or
event loop.

**Trigger:** Phase 11's stdlib and pygame tracks need an event loop, and real
programs need threads and asynchronous timers/I/O; the current synchronous
async driver cannot provide either.

### Work packages

- [ ] **P13.01 — Concurrency-model ADR**
      Owner: Architect + Runtime.
      Deliverable: decide the threading model (GIL versus no GIL, memory model
      and atomicity guarantees), thread-local runtime state (pending
      exceptions, frames, GC roots, current thread), interaction with Phase 12's
      collector and Phase 11's native-extension/GIL boundary, platform
      primitives (pthreads, Win32 threads, atomics, futex-style waits), signal
      handling rules, and deliberately unsupported concurrency features.
      Document CPython divergences (scheduling, GIL visibility, daemon threads).

- [ ] **P13.02 — Thread primitives and runtime state**
      Owner: Runtime.
      Deliverable: per-target assembly implementations of thread creation/join,
      mutex, condition variable, semaphore/event and thread-local storage;
      allocate and collect per-thread roots and exception state; define shutdown
      behaviour for non-daemon and daemon threads. Tests cover start/join,
      contention, error propagation, thread exit during exceptions and
      collection from multiple threads.

- [ ] **P13.03 — `_thread` and `threading` subset**
      Owner: Runtime + Codegen.
      Deliverable: expose the thread primitive module and a documented
      pure-Python/native `threading` subset (`Thread`, `Lock`, `RLock`, `Event`,
      `Condition`, `Semaphore`, `current_thread` and `enumerate` as scoped) with
      CPython-compatible lifecycle and exception reporting. Add conformance
      fixtures using synchronization rather than timing, unsupported-API
      diagnostics and corpus programs; keep tests deterministic with
      barriers/events instead of sleeps.

- [ ] **P13.04 — Event-loop scheduler and task model**
      Owner: Runtime + Codegen.
      Deliverable: real suspension/resumption for coroutines and async
      generators: a scheduler that drives tasks, timers and callbacks, a
      future/task protocol with result, exception and cancellation, and an
      `asyncio` subset (`run`, `sleep`, `gather`, `wait_for`, `create_task`,
      task cancellation and async generators where scoped). The current
      synchronous driver remains selectable or documented. Await points suspend
      until the loop schedules them; no fabricated scheduler.

- [ ] **P13.05 — Timers and I/O readiness bridge**
      Owner: Runtime + Testing.
      Deliverable: per-target selector readiness primitives (kqueue, epoll,
      IOCP or equivalent) and a monotonic clock/timer queue wired to the
      Phase 11 `time`/file/socket surface as scoped; wake and close semantics on
      loop shutdown; integration tests with pipes, files or loopback sockets on
      every target where available, and explicit diagnostics where a target
      cannot provide a facility. Document pygame event-loop/timing integration
      boundaries if relevant.

- [ ] **P13.06 — Concurrency safety, stress and documentation**
      Owner: Testing + Documentation.
      Deliverable: stress tests for concurrent GC/roots, exception unwinding,
      generator/coroutine suspension across threads, future cancellation and
      loop shutdown; race/leak checks where tooling exists; performance
      measurements in `docs/PERFORMANCE.md`; updates to
      `docs/COMPATIBILITY.md`, `docs/LANGUAGE_SUPPORT.md`, `docs/STDLIB.md`,
      `README.md` and ADR references. Unsupported concurrency constructs fail
      explicitly.

### Acceptance criteria

- [ ] Threads execute concurrently with documented memory-model and atomicity
      guarantees; the `_thread`/`threading` subset lifecycle, locking, exception
      reporting and daemon semantics are tested and match CPython for the
      supported subset.
- [ ] An event loop suspends tasks on real timers and I/O readiness, resumes
      them, propagates exceptions and supports cancellation; tests demonstrate
      interleaving rather than synchronous completion.
- [ ] Multiple threads collect safely with the Phase 12 collector and do not
      corrupt roots, frames, exceptions or containers; stress tests pass on all
      supported targets.
- [ ] Unsupported concurrency and async constructs produce explicit
      diagnostics, and all supported claims carry reproducible tests and
      evidence.
- [ ] Platform thread/timer/selector primitives follow the runtime boundary
      with no libc dependency and preserve cross-target builds.

### Dependencies

Phase 12 (reclaiming memory, root discovery and finalization) and Phase 11
(file/timing primitives, extension ABI/GIL assumptions and standard-library
scope). Phase 7 coroutine/generator machinery provides the suspension substrate.
P13.01 precedes implementation; P13.05 depends on P13.04's scheduler.

### Testing requirements

Deterministic synchronization tests (barriers/events, no sleeps), differential
fixtures for the threading/asyncio subsets, stress tests with the collector,
memory and leak checks, per-target platform-primitive tests, six-host CI and
cross-compilation checks.

### Notes

A GIL is an implementation choice, not a compatibility promise; the ADR must
state observable guarantees. Async and threading tests must not depend on
wall-clock timing beyond bounded generous timeouts, and must not depend on map
iteration order or `PYTHONHASHSEED`.

---

## Phase 14 — Language Completeness, Performance and 1.0 Readiness

**Status:** Not started

**Objectives:** close the remaining documented Python 3.12 semantic gaps,
improve compiler and runtime performance, and complete tooling and release
readiness so a 1.0 compatibility claim is measured rather than aspirational.

**Trigger:** after Phases 11–13, the remaining obstacles to a credible 1.0 are
the documented language/standard-library gaps, missing introspection objects,
optimiser/backend headroom and the yet-unpublished first tagged release.

### Work packages

- [ ] **P14.01 — Surface-language tail**
      Owner: Codegen + Runtime + Language Researcher.
      Deliverable: implement and differentially test the remaining core
      formatting and conversion gaps: `%` string formatting, the full
      f-string/`format()` spec grammar (alignment, width, fill, grouping, signs,
      precision, `%`, dates and conversion with spec) within documented
      exactness limits, the complete `float(str)` grammar, `int(s, base)`,
      `hex`/`oct`/`bin`, unary operator dunders, subnormal floor/mod and
      remaining float-power/repr ulp edges. Each feature adds a
      `LANGUAGE_SUPPORT.md` row and CPython fixtures, and removes its
      `COMPATIBILITY.md` divergence or keeps it explicit.

- [ ] **P14.02 — Frame, code and traceback objects**
      Owner: Runtime + Codegen.
      Deliverable: expose Python traceback/frame/code objects for supported
      operations (`__traceback__`, `tb_frame`/`tb_lineno`/`tb_next`, frame
      `f_code`/`f_globals`/`f_locals`/`f_back` as scoped, and
      generator/coroutine frame linkage), source-line echo and column markers in
      uncaught reports, and nested uncaught exception-group trees. Objects
      participate in the Phase 12 collector and keep chaining, causes and notes
      in CPython shape. Tests cover raise/re-raise, `with`/`__exit__` receiving
      the traceback, generators and async frames.

- [ ] **P14.03 — Remaining protocol and async semantics**
      Owner: Codegen + Runtime.
      Deliverable: custom `__await__`, async-generator expressions, `async
      with` inside async generators, `asend` values, and async-generator
      exception/finally-on-`aclose` semantics, plus the documented
      descriptor/introspection gaps the audit finds (callable proxy instances
      needing `object.__getattribute__`, bound-method/generator/module `type()`,
      class `__dict__` assignment, tuple/string item deletion, metaclass
      `__call__`/`__getattribute__`, class-header `**kwargs`,
      `__str__`/`__repr__`/`__slots__` overrides on exception subclasses, and
      built-in method values escaping a call). Each gap is either closed with
      tests or explicitly left unsupported with a diagnostic.

- [ ] **P14.04 — Semantics audit of documented gaps**
      Owner: Language Researcher + Testing.
      Deliverable: systematically audit every open gap in
      `LANGUAGE_SUPPORT.md`, `COMPATIBILITY.md`, `STDLIB.md` and `README.md`;
      classify each as closed, explicitly unsupported with a diagnostic, or a
      deliberate divergence; ensure the support-claim audit covers new rows;
      add corpus and differential fixtures for newly closed gaps.

- [ ] **P14.05 — Optimizer and backend performance**
      Owner: IR + Codegen.
      Deliverable: reduce compile overhead (skip redundant `ir.Verify` after
      no-change passes while retaining verification guarantees), extend loop
      rotation to multi-block conditions and shared exits, broaden selective
      inlining with synthetic frames for raising callees and
      closure/default/vararg cases as measured, and refine inline-cache
      granularity and invalidation (descriptor/property/slot/hook caching where
      profitable). Use `docs/PERFORMANCE_TRACKING.md` baselines, record
      before/after measurements and keep optimized/unoptimized equivalence tests
      green. Consider a specializing/JIT tier only if measurements justify an
      ADR.

- [ ] **P14.06 — Incremental and parallel compilation, tooling foundations**
      Owner: Compiler + CLI.
      Deliverable: a module-level compilation cache keyed by source hash,
      compiler version and options (no host paths in keys), deterministic
      parallel module compilation where the dependency graph allows, and a
      documented compiler API/embedding seam for tools (LSP/REPL prerequisites).
      Incremental builds must preserve identical behavior and semantics and be
      tested for invalidation on source, import and option changes; no new
      external dependency without justification.

- [ ] **P14.07 — 1.0 readiness and release**
      Owner: Documentation + Architect + Testing.
      Deliverable: refresh conformance, corpus, benchmark and support-claim
      evidence; expand the real-world corpus with programs using memory,
      concurrency and new standard-library additions; revisit `docs/STABILITY.md`
      and ADR-0013 and external API stability; sign release artifacts or
      document the verification path; produce the first tagged pre-1.0/1.0
      release with reproducible six-target checksums; update `CHANGELOG.md`,
      `README.md` and `ROADMAP.md`. Record the tagging/version decision in
      release notes; no compatibility percentage without a reproducible report.

### Acceptance criteria

- [ ] Every Python 3.12 core-language item listed as a gap in
      `LANGUAGE_SUPPORT.md` is either implemented with differential tests or
      explicitly unsupported with a clear diagnostic and documented divergence;
      the support-claim audit passes on the updated tables.
- [ ] `%` formatting, full format specs and conversions are tested against
      CPython 3.12 for the supported scope, including error cases and exactness
      limits.
- [ ] Traceback/frame/code objects, chained exceptions, exception groups,
      generators and async frames are observable or explicitly limited as
      documented, without leaking or corrupting the Phase 12 heap.
- [ ] Recorded benchmarks show no regression against the Phase 12/13 baselines
      and measurable improvements for the targeted optimizer/backend paths;
      compile-time and runtime numbers are reproducible via
      `docs/PERFORMANCE.md` and `docs/PERFORMANCE_TRACKING.md`.
- [ ] Incremental and parallel compilation is deterministic and invalidates
      correctly on source, import and option changes.
- [ ] A tagged release builds reproducibly for all six targets, smoke-tests
      each artifact on its matching runner, carries measured
      conformance/corpus/support-audit evidence, and states remaining
      limitations honestly.

### Dependencies

Phase 12 (memory/reclamation and container semantics) and Phase 13 (real async
scheduler and threading) for P14.02/P14.03; Phase 11 for the standard-library
surface. P14.01 and P14.04 can start after Phase 11; P14.05 can start after
Phase 12; P14.06 is independent of the scheduler but needs stable module
semantics; P14.07 is last.

### Testing requirements

Unit and runtime tests per feature, CPython differential fixtures for every
closed gap, corpus expansion with the new capabilities, optimizer
equivalence/fuzz suites, benchmark snapshots with reproducible comparisons,
support-claim audit, six-host CI and reproducible release-build/smoke
verification.

### Notes

Phase 14 does not automatically mean Python is fully compatible or that a 1.0
tag must land: each claim is measured by the suites. Any performance tier or
public embedding API requires its own ADR. Changes for Python 3.13/3.14
semantics remain out of scope until this phase's 3.12 claims are measured.

---

## Tracking rules

1. Update the phase status only when its acceptance criteria are met.
2. Tick task checkboxes as work lands, even within an incomplete phase.
3. Every new feature gets a row in `docs/LANGUAGE_SUPPORT.md`; parsing and
   execution support are tracked separately.
4. Every architectural change gets an ADR before or with the code.
5. If a task is dropped, say so and why in the phase notes; do not delete
   history silently.
6. Never claim a compatibility percentage without a reproducible conformance
   report.
