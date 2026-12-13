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
| 2 | Parsing | **In progress** (AST defined) |
| 3 | Semantic analysis | Not started |
| 4 | Intermediate representation | Not started |
| 5 | Runtime | Not started |
| 6 | Code generation | Not started |
| 7 | Python compatibility | Not started |
| 8 | Optimisation | Not started |
| 9 | Production readiness | Not started |

**Current milestone:** Phase 2 — Parsing.
**First actionable tasks:** see "Phase 2" below (`internal/ast` node model and
printer, then the recursive-descent statement parser and precedence-climbing
expression parser, with golden AST fixtures).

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

**Status:** In progress (AST foundation landed; parser not started)

**Objectives:** build a complete Python 3.12 AST with source spans, using a
hand-written recursive-descent parser plus precedence climbing for expressions,
with useful error recovery.

### Tasks

- [x] AST package: node interfaces, base span, statements, expressions,
      patterns, type parameters, arguments, comprehensions, f-string parts
- [x] AST printer/dump for golden tests and debugging (stable format)
- [ ] Recursive-descent statement parser: assignments and targets, annotated
      assignments, augmented assignment, `del`, `pass`, `break`, `continue`,
      `return`, `raise`, `assert`, `global`, `nonlocal`, `import`/`from`,
      `if`/`elif`/`else`, `while`/`else`, `for`/`else`, `try`/`except`/
      `except*`/`else`/`finally`, `with`, `def`, `async def`, `class`,
      decorators, `match`
- [ ] Expression parsing with correct precedence and associativity: conditional
      expressions, lambdas, boolean ops, comparisons/chaining, `not`,
      arithmetic, shifts, bitwise, unary, power (right-assoc), await, calls,
      attribute/subscript/slice, starred, walrus (with parenthesisation rules)
- [ ] Call arguments: positional, keyword, `*args`, `**kwargs`, positional-only
      marker `/`, keyword-only marker `*`
- [ ] Comprehensions: list/set/dict/generator, multiple `for`/`if` clauses,
      async comprehensions
- [ ] f-string parsing with `JoinedStr`/`FormattedValue`, conversion and format
      spec, nesting depth limits
- [ ] Pattern matching grammar: literals, capture, wildcard, value, sequence,
      mapping, class, or-patterns, `as` patterns, guards
- [ ] PEP 695 type parameter lists and `type` aliases (parse; runtime support
      deferred to Phase 7)
- [ ] Soft keyword handling (`match`, `case`, `_`, `type`) without breaking
      identifiers
- [ ] Error recovery: statement synchronisation sets, secondary-error
      suppression, max-error cap, parse diagnostics with codes and hints
- [ ] Parser fuzz target: no panics, guaranteed input progress
- [ ] Golden AST tests for each construct and recovery case
- [ ] Corpus check: every syntax fixture parses; every semantic fixture parses

### Acceptance criteria

- [ ] The parser accepts the full Python 3.12 grammar, including all constructs
      listed above, verified on a syntax corpus derived from CPython's own
      grammar test cases (adapted, not vendored).
- [ ] Every fixture in `tests/fixtures/` parses; unsupported constructs at this
      layer do not exist — parsing is complete even when execution is not.
- [ ] Syntax errors produce one primary diagnostic with a correct span and at
      least one useful recovery point; no panic and no infinite loop on any
      fuzz input.
- [ ] AST dumps are stable and reviewed; spans are present on every node.
- [ ] `scute check` reports parse diagnostics instead of the missing parser
      stage, and no longer errors on syntactically valid files.

### Dependencies

Phase 1.

### Testing requirements

Unit tests per production, golden AST dumps, error goldens, fuzzing, and a
parse-only differential corpus. Parsing success is explicitly *not* evidence of
compilation success.

---

## Phase 3 — Semantic Analysis

**Status:** Not started

**Objectives:** resolve every name to a binding, model Python's scoping rules
exactly, and reject invalid programs with precise diagnostics before lowering.

### Tasks

- [ ] Symbol table: modules, functions, classes, comprehensions, lambdas,
      implicit scopes, `__class__` cell
- [ ] Scope resolution: LEGB, `global`, `nonlocal`, class-scope specialness,
      comprehension scoping, walrus-in-comprehension rule
- [ ] Binding analysis: parameters (positional-only, keyword-only, defaults,
      `*args`, `**kwargs`), assignments, `del`, imports, exceptions handlers,
      pattern captures, match guards
- [ ] Free variables and cells: determine captured names, build closure
      metadata, preserve late binding
- [ ] Function metadata: defaults, annotations, decorators, async flag,
      generator/coroutine classification, qualified names
- [ ] Class metadata: bases, keywords, metaclass resolution, `__slots__`,
      `__set_name__` obligations, MRO computation (C3) with conflict
      diagnostics
- [ ] Validation: invalid assignment targets, duplicate parameters, `return`
      outside function, `break`/`continue` outside loop, `await` outside async,
      `yield` in comprehension (3.12 rules), `nonlocal` without binding,
      duplicate argument names
- [ ] Diagnostics with codes and spans for every semantic rule
- [ ] Annotation graph produced for type parameters and aliases (no inference)
- [ ] Golden symbol-table dumps and scope-resolution tests
- [ ] Differential scoping fixtures against CPython observable behaviour

### Acceptance criteria

- [ ] Scoping fixtures agree with CPython, including class scope, closures,
      comprehensions and `nonlocal`/`global` edge cases.
- [ ] Every semantic error class has a diagnostic, a test, and a documented
      code; invalid programs never reach lowering.
- [ ] Symbol tables are deterministic and dumped stably for review.
- [ ] C3 MRO matches CPython for a corpus of single/multiple inheritance and
      diamond cases, with a clear diagnostic for unresolvable hierarchies.
- [ ] `scute check` validates names and reports semantic errors on valid
      syntax, without executing anything.

### Dependencies

Phase 2; informs Phase 4 (lowering needs binding information).

### Testing requirements

Unit tests for the symbol table and each rule, CPython differential fixtures
for observable scoping, golden dumps, and negative tests for every diagnostic.

---

## Phase 4 — Intermediate Representation

**Status:** Not started

**Objectives:** define a target-independent IR that preserves Python semantics,
lower the AST into it, and verify its invariants mechanically.

### Tasks

- [ ] IR specification: values, instructions, basic blocks, control-flow graph,
      exception regions, function/class/module units, spans
- [ ] IR textual format and deterministic dumper
- [ ] IR verifier: dominance, terminators, stack/register consistency, use
      before definition, closure and exception-table validity
- [ ] Lowering for expressions with Python evaluation order and short-circuit
      semantics
- [ ] Lowering for statements, control flow, loops with `else`, `try`/`except`/
      `finally`/`except*`, `with`, `match`
- [ ] Lowering for functions, closures, cells, defaults, decorators,
      comprehensions, generators and `yield`
- [ ] Lowering for classes, descriptors and MRO metadata
- [ ] Explicit evaluation-order tests (including augmented assignment targets
      evaluated once)
- [ ] IR invariants document (`docs/IR.md`) and extension notes
- [ ] Golden IR dumps for a representative corpus
- [ ] Verifier negative tests: malformed IR is rejected with a precise message

### Acceptance criteria

- [ ] Every AST construct lowered in Phases 1–3 has an IR form with tests.
- [ ] The verifier accepts all generated IR and rejects each seeded
      malformation in its test suite.
- [ ] Lowering preserves evaluation order and short-circuit behaviour, proven
      by observable side-effect fixtures that run once the runtime lands.
- [ ] IR dumps are deterministic across runs and platforms.
- [ ] `docs/IR.md` documents every instruction and invariant.

### Dependencies

Phases 2 and 3. Blocks Phase 6.

### Testing requirements

Golden IR dumps, verifier property/negative tests, evaluation-order fixtures,
and determinism tests. No optimisation lives here yet.

---

## Phase 5 — Runtime

**Status:** Not started

**Objectives:** implement the Python object model and execution machinery
needed for compiled programs, with documented CPython divergences.

### Tasks

- [ ] Value representation and type objects; singletons (`None`, `True`,
      `False`, `NotImplemented`, `Ellipsis`); identity semantics
- [ ] Integers: machine fast path, arbitrary precision promotion, exact
      floor-division/modulo sign rules, hashing
- [ ] Floats and complex numbers, including repr and special values
- [ ] Strings and bytes: Unicode semantics, codepoint length/indexing,
      interning, f-strings, encode/decode subset
- [ ] Containers: list, tuple, dict (insertion ordered), set/frozenset, range,
      slice; mutation and identity semantics
- [ ] Truthiness, equality/hash contracts, comparisons and reflected operators
- [ ] Function objects, code objects, frames, argument binding, `*args`/
      `**kwargs`, defaults, closures and cells, bound methods
- [ ] Classes: instance/type attributes, descriptors, `__new__`/`__init__`,
      inheritance and MRO, `super`, `__slots__`, metaclasses (minimum viable)
- [ ] Exceptions: hierarchy, implicit/explicit chaining, `finally`, `except*`
      groups, tracebacks, uncaught-exception reporting and exit status
- [ ] Iterators and generators: `iter`/`next`, `send`/`throw`/`close`,
      `yield from`, `StopIteration` values
- [ ] Modules, builtins namespace, `sys.modules`, import machinery subset
- [ ] Memory management strategy: Go GC ownership, documented divergence for
      `__del__`/refcount observability, `id()` semantics
- [ ] Memory/recursion limits with `RecursionError`, no Go stack overflow
- [ ] `docs/COMPATIBILITY.md` listing every deliberate divergence
- [ ] Runtime test suite: unit tests per type and protocol, differential
      fixtures against CPython

### Acceptance criteria

- [ ] The first executable language subset (below) runs correctly with
      CPython-identical stdout for the differential fixture corpus.
- [ ] Integer and float arithmetic pass a sign/overflow/precision matrix
      against CPython.
- [ ] Exceptions, `finally` and generator close/throw behave as CPython on
      targeted fixtures; uncaught exceptions print a traceback and exit 1.
- [ ] Closures, defaults and classes pass the scoping/descriptor fixtures.
- [ ] Deliberate divergences are documented with rationale and observability
      impact.
- [ ] No Go panic escapes the VM for any Python-level error.

**First executable subset:** module-level code, int/float/bool/str/None, basic
containers, arithmetic/comparison/boolean operators, `print`, assignment,
`if`/`while`/`for`, functions with positional and keyword arguments, `return`,
basic exceptions, and simple classes.

### Dependencies

Phase 4 (IR shapes) and Phase 6 (bytecode contract) proceed in parallel; the
runtime can be developed against hand-written bytecode before the backend is
complete.

### Testing requirements

Unit tests per protocol, differential fixtures against CPython, allocator and
identity tests, recursion-limit tests, and fuzz targets for the decoder/VM.

---

## Phase 6 — Code Generation

**Status:** Not started

**Objectives:** emit verified bytecode modules for the Scute VM, integrate the
backend behind a stable interface, and make `scute run` and `scute compile`
real.

### Tasks

- [ ] Bytecode instruction set and encoding, versioned module format
      (`SCBC` v1), constant pool, code objects, exception tables, debug info
- [ ] Deterministic disassembler and bytecode golden tests
- [ ] Backend interface: `codegen.Backend` consuming verified IR and returning
      an artifact, with the bytecode backend as the first implementation
- [ ] Instruction selection for all Phase 5 features; local/register allocation
- [ ] Module linking/loading: single-file execution, then multi-module imports
- [ ] `scute run`: compile in-process and execute; stream program stdout/stderr;
      propagate exit status
- [ ] `scute compile`: write `.scbc` artifacts atomically; `scute run` accepts
      artifacts as well as sources
- [ ] Standalone executable strategy: embed bytecode in a host binary; document
      honestly until implemented
- [ ] Backend conformance tests: IR -> bytecode -> execute equals direct
      execution for the corpus
- [ ] ADR documenting the bytecode contract and future backend seam

### Acceptance criteria

- [ ] `scute run examples/hello.py` prints exactly `Hello, Scute!` and
      exits 0.
- [ ] Every fixture that the runtime supports agrees with CPython on stdout,
      stderr and exit status.
- [ ] Bytecode round-trips through the module format; a corrupted module is
      rejected with a diagnostic, not a panic.
- [ ] Compiled output is deterministic: identical source produces identical
      artifacts.
- [ ] The backend boundary is exercised by a second, test-only backend stub to
      prove the interface is real (not a placeholder in production).

### Dependencies

Phase 4 (verified IR) and Phase 5 (runtime/bytecode execution). Phase 7 extends
coverage.

### Testing requirements

Bytecode golden tests, round-trip and corruption tests, end-to-end
`compile`/`run` integration tests, and differential execution versus CPython.

---

## Phase 7 — Python Compatibility

**Status:** Not started

**Objectives:** extend from the first executable subset to broad, real-world
Python 3.12 compatibility, in measurable increments.

### Tasks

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

Phases 5 and 6.

### Testing requirements

Large differential corpora, per-feature suites, regression tests for every fixed
bug, and a conformance report generated by CI.

---

## Phase 8 — Optimisation

**Status:** Not started

**Objectives:** make compiled programs faster without changing observable
behaviour.

### Tasks

- [ ] Benchmark suite: compile time, startup, execution; representative
      programs; baseline recorded
- [ ] Pass infrastructure: analysis invalidation, deterministic pass ordering,
      debug dumps
- [ ] Constant folding and propagation with exact Python semantics (including
      exceptions and big integers)
- [ ] Dead code elimination and unreachable-block removal
- [ ] Control-flow simplification, jump threading, loop rotation where safe
- [ ] Local variable and temporary elimination; peephole on bytecode
- [ ] Inline caches for attribute/subscript/global lookup with correct
      invalidation under monkey patching
- [ ] Selective inlining of small functions where semantics allow
- [ ] Equivalence testing: optimised vs unoptimised execution across the corpus
- [ ] Published before/after benchmarks in `docs/PERFORMANCE.md`

### Acceptance criteria

- [ ] Optimised and unoptimised builds agree on all differential tests.
- [ ] Each pass has unit tests, including cases where the pass must *not* fire.
- [ ] Benchmarks show a documented, reproducible improvement over baseline, or
      the pass is removed.
- [ ] Optimisation never changes evaluation order or exception behaviour.

### Dependencies

Phases 6 and 7 for meaningful coverage.

### Testing requirements

Pass unit tests, equivalence suites, benchmark regression thresholds in CI
(informational until stable), and fuzzing of the optimiser.

---

## Phase 9 — Production Readiness

**Status:** Not started

**Objectives:** make Scute dependable for real use: conformance, diagnostics,
platforms, performance transparency and releases.

### Tasks

- [ ] CPython conformance programme with published, reproducible reports
- [ ] Cross-platform builds and tests (Linux, macOS, Windows; amd64/arm64)
- [ ] Error diagnostics quality: recovery, secondary notes, "did you mean"
      suggestions, machine-readable output (`--json`)
- [ ] Performance benchmarks with historical tracking
- [ ] Reproducible release builds, versioning policy, changelog
- [ ] Packaging: prebuilt binaries, `go install` support, checksums
- [ ] Fuzzing campaign and security review of the parser/VM/module loader
- [ ] Complete user documentation and migration notes for divergences
- [ ] Stability policy for bytecode format and internal APIs
- [ ] Governance: issue templates, review checklist, release process

### Acceptance criteria

- [ ] Scute compiles and runs a substantial, curated set of real-world Python
      programs, with documented pass rates and known failures.
- [ ] Conformance reports are generated by CI and linked from the README.
- [ ] Release artifacts are reproducible and verified on every supported
      platform.
- [ ] No documented feature is marked supported without tests.
- [ ] The project can be built and tested from a clean checkout by a new
      contributor without guidance.

### Dependencies

Phases 7 and 8.

### Testing requirements

Full matrix CI, conformance reports, benchmark tracking, fuzz campaigns, and
release verification.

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
