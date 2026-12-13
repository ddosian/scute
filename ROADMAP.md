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
| 7 | Python compatibility | **In progress** (native language parity) |
| 8 | Optimisation | **In progress** (core IR passes; coverage blocked by Phase 7) |
| 9 | Production readiness | **In progress** (scaffolding; blocked on Phases 7–8) |

**Current milestone:** Phase 7 — Python Compatibility.
**State:** Phases 0–6 are complete. The frontend and verified IR exist, and the
native backend emits textual LLVM IR linked with per-target hand-written
assembly runtimes. Phase 6 is complete as the code-generation milestone; Phase 7
extends the supported language and standard-library surface.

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

**Status:** In progress (native language parity)

**Objectives:** extend from the first executable subset to broad, real-world
Python 3.12 compatibility, in measurable increments.

### Tasks

- [x] Floats with fixed-pool allocation, arithmetic/comparisons and shortest-round-trip repr
- [ ] Lists, tuples, sets and dictionaries with general allocation
- [ ] Exception values, `try`/`except`/`finally` and tracebacks
- [ ] Arbitrary-precision integers and exact numeric semantics
- [ ] Classes, methods, descriptors, inheritance and closures
- [ ] Generators, `yield`, `for`/`break`/`continue` and comprehensions
- [ ] Keyword/default arguments, `with`, `match`, decorators and async

**Progress (partial, task stays open):** lists, tuples, dicts, sets, `range`,
sequence unpacking, string indexing, slicing, string operations, f-strings,
conversion builtins, core builtins (`sorted`, `sum`, `min`, `max`, `enumerate`,
`zip`, `reversed`, `abs`, `all`, `any`), built-in list/dict/set/string methods,
keyword/default arguments (`*args`/`**kwargs` included), `for`/`break`/`continue`,
list/dict/set comprehensions, `len`, membership, multiple-argument `print` and
set operators are implemented natively and pass the differential fixtures
`native_lists`, `native_tuples`, `native_dicts`, `native_sets`,
`native_iteration`, `native_ranges`, `native_comprehensions`,
`native_dict_comprehensions`, `native_container_repr`, `native_unpacking`,
`native_string_indexing` and `native_slicing`. The four container types exist,
but storage still uses a fixed 32 MiB bump arena rather than general allocation,
so the task stays open. Container methods and ordering, dict union, slice
assignment, mutation-during-iteration checks, non-empty f-string format specs,
`%` formatting, classes, exceptions, generators, imports and the remaining
tasks are still open. Sets iterate in insertion order rather than CPython hash
order (`docs/COMPATIBILITY.md`).

- [ ] Import system: packages, relative imports, `sys.path`, caching,
      circular imports, namespace packages
- [ ] Pure-Python standard library strategy: compile a pinned subset; document
      what is and is not available
- [ ] Decorators: function, class, parameterised; correct descriptor behaviour
- [ ] Context managers: `with`, multiple managers, `async with`, `ExitStack`
      interaction
- [ ] Comprehensions and generator expressions at full fidelity, including
      async comprehensions
- [ ] Descriptors, `__getattr__`/`__getattribute__`, `__set_name__`,
      `__slots__`, properties
- [ ] Metaclasses, `__init_subclass__`, `__class_getitem__`, dynamic class
      creation
- [ ] Multiple inheritance and C3 MRO across the corpus; `super()` proxies
- [ ] Operator overloading: full rich-comparison and reflected-operator
      fallbacks, in-place operators, `__index__`, `__int__`, `__float__`
- [ ] Async: coroutines, `await`, async generators, async iteration, a minimal
      event loop (documented scope)
- [ ] Introspection: `type`, `isinstance`, `issubclass`, `getattr`/`setattr`/
      `delattr`, `vars`, `dir`, `__dict__`, `inspect` subset
- [ ] Monkey patching and dynamic attribute lookup semantics
- [ ] Exception groups, `except*`, `add_note`, chaining edge cases
- [ ] `match` runtime semantics at full fidelity
- [ ] Feature-by-feature differential conformance runs with published counts
- [ ] Update `docs/LANGUAGE_SUPPORT.md` from measured results

### Acceptance criteria

- [ ] A published conformance report counts passing/failing fixtures per
      feature area; README does not claim a compatibility level beyond it.
- [ ] All features listed above have differential tests against CPython 3.12.
- [ ] Unsupported standard-library or language features fail with explicit,
      documented errors rather than wrong answers.
- [ ] Known divergences are listed in `docs/COMPATIBILITY.md`.

### Dependencies

Phase 6 native parity with the intended Python subset.

### Testing requirements

Large differential corpora, per-feature suites, regression tests for every fixed
bug, and a conformance report generated by CI.

---

## Phase 8 — Optimisation

**Status:** In progress (core IR optimiser landed; coverage blocked by Phase 7)

**Objectives:** make compiled programs faster without changing observable
behaviour.

### Tasks

- [x] Benchmark suite: compile time, startup, execution; representative native
      programs; baseline recorded in `docs/PERFORMANCE.md`
- [x] Deterministic pass pipeline with `ir.Verify` after every pass, to a
      fixed point
- [ ] Analysis reuse/invalidation and debug dumps for pass inspection
- [x] Constant folding and propagation for safe literals (integers inside the
      native 61-bit range, floats, plain strings, booleans, `None`) with
      Python evaluation and exception rules
- [ ] Big-integer folding and complete string-literal decoding (blocked by
      Phase 7 numeric/literal semantics)
- [ ] Folding for float division, modulo, power and mixed int/float arithmetic
      (needs exact runtime exception and rounding semantics)
- [x] Dead code elimination: unreachable blocks, unused `CONST`/`NOP`, and
      removal of regions whose handler became unreachable
- [x] Control-flow simplification: constant branches, jump threading through
      empty trampolines, trivial single-predecessor block merging (exception
      regions must match)
- [ ] Loop rotation
- [ ] Local variable and temporary elimination (dead stores, redundant locals)
- [ ] Inline caches for attribute/subscript/global lookup with correct
      invalidation under monkey patching
- [ ] Selective inlining of small functions where semantics allow
- [x] Equivalence testing: optimised vs unoptimised native execution for the
      native-supported fixture subset (`internal/optimizer`)
- [ ] Corpus-wide optimised vs unoptimised equivalence (blocked by Phase 7
      execution coverage)
- [x] Published before/after benchmarks in `docs/PERFORMANCE.md`

### Acceptance criteria

- [ ] Optimised and unoptimised builds agree on all differential tests.
      Evidence currently covers only the native-supported fixture subset; the
      remaining fixtures do not execute natively yet.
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

The phase stays **In progress**, not Complete. The optimiser is integrated and
enabled by default, but meaningful coverage is blocked by Phase 7: runtime
numeric and object-model coverage is still landing (floats are in progress,
while arbitrary-precision integers, attribute/subscript objects, closures and a
standard-library surface are absent), so inline caches, inlining, loop rotation
and corpus-wide equivalence cannot be implemented honestly yet. String folding
handles already-decoded literals and plain quoted literals without escapes; a
dedicated literal decoder is still future work. Dead stores are deliberately
retained because Phase 8 has no local/temporary elimination pass yet. Fuzzing of
the optimiser is deferred until the IR grows a textual or programmatic
generator; pass unit tests and the verifier currently provide the safety net.

### Dependencies

Phases 6 and 7 for meaningful coverage.

### Testing requirements

Pass unit tests, equivalence suites, benchmark regression thresholds in CI
(informational until stable), and fuzzing of the optimiser.

---

## Phase 9 — Production Readiness

**Status:** In progress (scaffolding only; blocked on Phases 7 and 8)

**Objectives:** make Scute dependable for real use: conformance, diagnostics,
platforms, performance transparency and releases.

### Tasks

- [ ] CPython conformance programme with published, reproducible reports

  *Scaffolding landed:* `scripts/conformance-report.sh` runs the differential
  fixture harness with a pinned `SCUTE_PYTHON`, writes a deterministic
  per-fixture report, and CI uploads it as the `conformance-report` artifact.
  Coverage is still the bootstrap fixture corpus and the CI job is deliberately
  informational. A published programme over a real-world corpus is not done.

- [ ] Cross-platform builds and tests (Linux, macOS, Windows; amd64/arm64)

  CI runs the suite on Linux, macOS (arm64 and amd64) and Windows. Runtime
  validation is uneven: macOS/arm64 is the validated target, macOS/amd64 runs
  under Rosetta, Linux runtimes are executed in containers, and Windows PE
  linking/execution is **not** validated.

- [ ] Error diagnostics quality: recovery, secondary notes, "did you mean"
      suggestions, machine-readable output (`--json`)
- [ ] Performance benchmarks with historical tracking

  *Scaffolding landed:* `scripts/bench-report.sh` renders existing Go benchmark
  output without inventing measurements, and `docs/PERFORMANCE_TRACKING.md`
  records the policy. Phase 8 owns the benchmark suite and baseline; none exist
  yet.

- [ ] Reproducible release builds, versioning policy, changelog

  *Scaffolding landed:* `scripts/release-build.sh`, the tag-driven release
  workflow, version metadata, `CHANGELOG.md` and the policy in
  `docs/RELEASES.md`. No tagged release has been built, published or verified,
  so this task is not complete.

- [ ] Packaging: prebuilt binaries, `go install` support, checksums

  The release workflow produces per-platform binaries and `SHA256SUMS` when a
  tag is pushed; no release has been published, checksums are not signed, and
  `go install` does not embed release metadata.

- [ ] Fuzzing campaign and security review of the parser/native backend/runtime
- [ ] Complete user documentation and migration notes for divergences
- [ ] Stability policy for the native runtime ABI and internal APIs
- [x] Governance: issue templates, review checklist, release process

  Landed: bug report and feature request forms, a pull request template with
  author/reviewer checklists, and the release procedure in `docs/RELEASES.md`.

### Acceptance criteria

- [ ] Scute compiles and runs a substantial, curated set of real-world Python
      programs, with documented pass rates and known failures.

  Blocked by Phase 7. The differential corpus is a bootstrap subset: only
  `semantics/native_basics.py` runs natively today, while the other fixtures are
  skipped with explicit unsupported diagnostics. No curated real-world corpus
  exists.

- [ ] Conformance reports are generated by CI and linked from the README.

  Reports are generated by the CI conformance job and uploaded as artifacts;
  the README and `docs/CONFORMANCE.md` explain how to obtain them. They are not
  yet published for a real-world corpus, so the acceptance criterion (and the
  Phase 7 report requirement) remains open.

- [ ] Release artifacts are reproducible and verified on every supported
      platform.

  Reproducibility is checked by building twice and diffing checksums, but no
  release has run through the workflow, and Windows execution is unvalidated.

- [ ] No documented feature is marked supported without tests.

  Currently true by review convention; it needs an automated or audited check
  before Phase 9 can claim it.

- [ ] The project can be built and tested from a clean checkout by a new
      contributor without guidance.

  Not verified by an external contributor; the documented commands pass on the
  maintainer machines.

### Blockers

- **Phase 7 (native parity):** most language features are unsupported, so
  real-world programs do not compile and conformance cannot be meaningful at
  scale.
- **Phase 8 (optimisation):** no benchmark suite or baseline exists, so
  performance tracking has no data to consume.
- **Windows:** PE linking and execution are unvalidated; Windows artifacts are
  build-only and must not be described as supported.
- **Releases:** no tag has been published, and the release workflow has not run
  end to end. Checksums are unsigned.
- **Corpus:** there is no curated real-world program set or per-feature fixture
  metadata yet, which blocks published pass rates.

### Dependencies

Phases 7 and 8.

### Testing requirements

Full matrix CI, conformance reports, benchmark tracking, fuzz campaigns, and
release verification. Until those exist, the scaffolding is verified by
`make check`, the CI shell-syntax step, YAML validation during review, and the
release workflow's two-build checksum comparison.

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
