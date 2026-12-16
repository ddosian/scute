# AGENTS.md — Instructions for everyone working on Scute

Read this file before changing anything. It is the contract between the lead
architect, the specialised agents and future contributors. When this document
and a task description disagree, ask the lead; do not guess.

---

## 1. What Scute is

Scute is a Python compiler written in Go. It targets the Python 3.12 language
level and compiles Python source to native executables while preserving Python
semantics. The backend emits textual LLVM IR, which `clang` links with a
hand-written per-target assembly runtime; there is no interpreter, bytecode VM
or C runtime in the product path.

Scute is **not**:

- a Python interpreter with a compiler-shaped wrapper;
- a Python-to-Go transpiler;
- a parser that only handles hand-picked examples;
- a partial Python implementation that overstates its compatibility.

The project is a long-term engineering effort. Progress is measured by tested,
integrated behaviour, not by lines of code or aspirational documentation.

### Goals

- Compile a growing, measured subset of Python 3.12 through verified IR to
  native code, then broaden coverage until substantial real programs run
  correctly.
- Preserve Python semantics where supported: dynamic typing, reference
  semantics, closures, classes, exceptions, generators, imports.
- Keep every stage independently testable and every diagnostics path accurate.
- Support additional compilation backends through a stable IR boundary.
- Publish honest compatibility measurements against CPython 3.12+.
- Remain a single Go compiler toolchain; producing native programs requires
  `clang`, while `scute check` stays toolchain-free.

### Current status

The frontend and typed CFG IR exist: source loading and encoding validation,
structured diagnostics, a complete Python 3.12 tokenizer, parser and AST,
semantic analysis, and a verified IR. Phases 0–11 are complete. The native
backend emits textual LLVM IR and links hand-written assembly runtimes for
macOS/arm64, macOS/amd64, Linux/arm64/amd64 and Windows/amd64/arm64; all six
host targets are executed natively by the CI test matrix.

Phase 7 (Python compatibility) closed the measured native subset: module code,
containers and slicing, comprehensions and lazy generator expressions,
f-strings and string operations, core builtins and container methods, functions
with full parameter binding, closures, decorators, classes/instances, bound
methods, descriptors/properties/`__slots__`, C3 MRO and `super()`, metaclasses
and class hooks, introspection, operator overloading, `match`, `with`,
generators with `yield from`/`send`/`throw`/`close`, single-shot coroutines and
async iteration, exceptions with `try`/`except`/`else`/`finally`, chaining,
groups, `add_note` and CPython-shaped uncaught tracebacks, local
modules/packages/relative imports, arbitrary-precision integers and exact mixed
numeric semantics, pinned native `sys`/`math`/`os`/`time`/`builtins`, and
pinned pure-Python `collections`/`itertools`/`functools`/`json`/`re`/`pathlib`/
`dataclasses` subsets.

Phase 8 (optimisation) is complete: deterministic constant folding for big
integers, complete string literals and exact float/mixed operations, analysis
reuse with invalidation, opt-in pass tracing, local/temporary elimination,
selective inlining of small non-raising direct functions, single-block loop
rotation, CFG simplification/DCE, generated-IR fuzzing, corpus-wide
optimised/unoptimised equivalence, and inline caches for attribute and
dict-subscript lookup with epoch invalidation under monkey patching. Phase 9
(production readiness) and Phase 10 (cross-compilation) are complete: measured
corpus and support-claim auditing, six-host CI, reproducible six-target release
builds and artifact smoke tests are in place (`docs/PHASE9_REPORT.md`). Phase 11
(imports and ecosystem compatibility) is complete: `-I`/`--import-path` and
`PYTHONPATH`/`Options.SearchPaths` search roots with a runtime `sys.path`
snapshot; installed pure-Python packages and multi-portion PEP 420 namespace
packages with all portions in `__path__`; `__all__`/star imports and the
`IMP006`/`IMP007` diagnostics; `sys.modules`, `sys.argv`/streams/`modules` and
dynamic `__import__`/`importlib.import_module` over compiled and built-in
modules; file I/O, `os`/`os.path`/`os.stat_result`/`os.environ`,
`bytes`/`bytearray` and expanded `time`/`math`; an expanded pinned standard
library including `io`, `csv`, `abc`, `collections.abc`, `enum`, `types`,
`typing`, `datetime` and expanded `collections`/`itertools`/`functools`/`re`/
`json`/`pathlib`; ADR-0015's compiler-declared `_sdl2`/SDL2 FFI boundary; and a
Scute-native `pygame` compatibility subset over SDL2 with explicit boundaries
and headless tests. The real-world corpus now passes `boundary_file_io` (50
programs: 47 exact CPython matches, 3 documented boundaries); see
`docs/PHASE11_REPORT.md`. Phase 12 (runtime memory and containers) is next.

Not yet supported, and rejected with explicit errors where possible:
`__traceback__` objects and source-line echo, custom `__await__`, a scheduler/
`asyncio`/timers/threads, async-generator exception handling limits, unary
operator dunders, `%` string formatting, f-string specs beyond `.[0-9]f`,
`int(s, base)`/`hex`/`oct`/`bin`, metaclass `__call__`, class-header `**kwargs`,
some float-power/repr ulp edges, full CPython 3.12 standard-library modules
outside the pinned subsets in `docs/STDLIB.md`, CPython C-extension/ABI binary
modules (`.so`/`.pyd`/`.dylib`, including upstream `pygame` wheels, which report
`IMP006`), arbitrary user FFI (only compiler-declared `_sdl2` exists), runtime
import finders/hooks/`__spec__` and filesystem discovery for non-literal dynamic
imports, and memory reclamation/GC. `pygame` remains a Scute-native subset over
SDL2 (no `font`/SDL2_ttf, `mixer`/SDL2_mixer, non-BMP images/SDL2_image,
`transform`/`sprite`/`mask`, or automatic finalization). Linux-target FFI
cross-builds, non-host POSIX file/OS programs, and any Windows or non-host
math/libm program fail explicitly; pygame needs SDL2 at run time and defaults
the video driver to headless `dummy` when `SDL_VIDEODRIVER` is unset.

The former bytecode backend, `.scbc` format, bytecode VM, IR reference executor
and Go runtime were deleted; bytecode is not part of the compiler or the
product. Unsupported constructs are reported explicitly and never silently
accepted.

`ROADMAP.md` is the source of truth for what is done and what is next.
`docs/PHASE7_REPORT.md` is the Phase 7 close-out evidence,
`docs/PHASE9_REPORT.md` records production readiness,
`docs/PHASE11_REPORT.md` is the Phase 11 close-out evidence, and
`docs/PERFORMANCE.md` records the Phase 8 optimiser measurements.
`docs/LANGUAGE_SUPPORT.md` is the source of truth for per-feature compatibility
and `docs/STDLIB.md` for the pinned standard-library and pygame subsets.

---

## 2. Non-negotiable principles

1. Correctness over speed. A fast wrong answer is worse than a slow refusal.
2. Maintainability over cleverness. Optimise for the next reader.
3. Explicit architecture over accidental complexity.
4. Tests for every meaningful behaviour, including failure paths.
5. No fake implementations and no placeholder logic that pretends to work.
6. No silently ignored language features. Unsupported means an explicit
   diagnostic and an entry in `docs/LANGUAGE_SUPPORT.md`.
7. No misleading compatibility claims. "Implemented" requires tests.
8. No unnecessary abstractions. Introduce an interface when there is a second
   implementation or a real seam, not in anticipation of one.
9. No premature optimisation. Measure first, and record the measurement.
10. No giant monolithic files. A file that needs a table of contents is a
    design smell.
11. No undocumented architectural changes. Write an ADR (see
    `docs/decisions/`).
12. No committing broken code.
13. No marking incomplete work as complete.

Deliberate differences from CPython are allowed, but they must be documented in
`docs/COMPATIBILITY.md` (created when the first divergence lands) and in
`docs/LANGUAGE_SUPPORT.md` next to the feature they affect.

---

## 3. Architecture at a glance

```
Python source
  -> internal/source      load, validate encoding, line index
  -> internal/lexer       tokens, INDENT/DEDENT, positions
  -> internal/parser      AST                       (internal/ast)
  -> internal/semantic    symbols, scopes, bindings
  -> internal/ir          target-independent IR, verified
  -> internal/optimizer   IR passes                   (internal/literal decoder)
  -> internal/native      textual LLVM IR              (internal/native/runtime)
  -> clang                native executable
```

`internal/compiler` is the driver that sequences these stages. It is the only
package that knows the full pipeline.

Package dependency rules (enforced by review, and eventually by a lint check):

```text
cmd/scute         -> internal/cli
internal/cli      -> internal/compiler, internal/source, internal/version, pkg/diagnostics
internal/compiler -> all pipeline packages
internal/semantic -> internal/ast, internal/source, pkg/diagnostics
internal/parser   -> internal/ast, internal/lexer, internal/source, pkg/diagnostics
internal/lexer    -> internal/source, pkg/diagnostics
internal/ir       -> internal/source
internal/ast      -> internal/source (byte ranges only)
internal/source   -> pkg/diagnostics
internal/optimizer-> internal/ir, internal/literal
internal/native   -> internal/ir, internal/literal
internal/literal  -> standard library only
internal/native/runtime -> assembly only (no Go packages)
pkg/diagnostics   -> standard library only
```

Rules:

- `pkg/*` must never import `internal/*`.
- `internal/ast` must never import the parser or the lexer, and must not depend
  on diagnostic rendering: nodes carry byte ranges, not display positions.
- Tokens and AST nodes carry `source.Range` byte offsets. Line/column numbers
  are computed from the file when a diagnostic is emitted (ADR-0002).
- The native runtime must never import the compiler, parser or AST. Emitting
  assembly is separate from executing it.
- No package cycles, ever. If a cycle appears, the shared types belong in a
  lower-level package.
- Compiler frontend, middle-end, backend and runtime stay separable. Backends
  consume verified IR so additional targets can be added without touching the
  frontend.
- There is no bytecode backend, VM or interpreter in the product path. Do not
  reintroduce one without an ADR that supersedes ADR-0007.

Design details and trade-offs live in `docs/ARCHITECTURE.md`,
`docs/COMPILER_PIPELINE.md` and the ADRs under `docs/decisions/`.

---

## 4. Go coding standards

- All code must be `gofmt`-clean. CI fails otherwise.
- `go vet ./...` must pass. `staticcheck` findings should be fixed when
  reasonable.
- Follow idiomatic Go: short receiver names, early returns, errors as values.
- Exported identifiers need doc comments that start with the identifier name.
  Unexported code needs comments when the intent is not obvious.
- Wrap errors with context using `%w`; compare with `errors.Is`/`errors.As`.
  Never match on error strings.
- No `panic` for expected failures. Panics are reserved for invariant
  violations that indicate a compiler bug; recover only at process boundaries
  where a crash would be user-hostile.
- Avoid global mutable state. Pass dependencies explicitly. The only allowed
  globals are immutable tables and build metadata.
- Use `context.Context` for cancellable, potentially long operations.
- Prefer `any` over `interface{}` (Go 1.18+).
- Do not reach for `unsafe` or `reflect` without an ADR and a benchmark.
- Do not introduce cgo (required by some LLVM bindings) without an ADR; the
  default build must stay pure Go.
- Keep files focused. Split by responsibility, not by line count, but a file
  over roughly 600 lines deserves review.
- Determinism matters: never depend on Go map iteration order for anything
  user-visible or test-asserted.
- Use `slices`/`maps` from the standard library where they simplify code.

Dependency policy:

1. The standard library is the default.
2. Every new module dependency needs a justification in the pull request and,
   if it affects architecture, an ADR.
3. Dependencies must be actively maintained, permissively licensed and must not
   pull in cgo for the default build.
4. Do not vendor until there is a concrete need.

---

## 5. Testing requirements

Every meaningful behaviour needs tests. A change without tests is incomplete.

Required layers:

- **Unit tests** co-located with the package (`*_test.go`), table-driven where
  the cases share a shape.
- **Golden tests** for stable textual output (token dumps, AST dumps, IR dumps,
  symbol tables, rendered diagnostics, generated LLVM IR). Goldens are reviewed
  like code; update them deliberately with an explicit `-update` flag, never
  blindly.
- **Integration tests** in `tests/integration/` that exercise the built binary
  and its exit codes.
- **Differential/conformance tests** in `tests/conformance/` that compare Scute
  with CPython 3.12+ (stdout, stderr, exit status, and later observable
  semantics). Set `SCUTE_PYTHON` to choose the reference interpreter.
- **Fuzz tests** for the lexer, the parser, semantic analysis and the IR
  optimiser: no panics, no hangs, progress guarantees and output invariants.
- **Benchmarks** for compiler and runtime hot paths (`b.ReportAllocs()`).

Rules:

- Tests must be deterministic. No sleeps, no wall-clock assertions, no
  dependence on map order or `PYTHONHASHSEED` (fix the seed where CPython is
  involved).
- Use `t.Parallel()` for independent tests, but never share mutable state.
- Use `t.TempDir()` for filesystem work.
- Tests must pass with `go test ./...` and `go test -race ./...`.
- An expected failure must be encoded as a precise fixture with a reason. Do
  not silence a test with a vague skip.
- Never weaken a test to make a change pass.

The gate before any commit:

```sh
make check        # gofmt check, go vet, go test ./..., go build ./...
make test-race
```

---

## 6. Language-compatibility discipline

Python semantics are the specification. When behaviour is ambiguous, CPython
3.12 is the reference; record surprising cases as fixtures.

Before implementing a feature:

1. Add or update its row in `docs/LANGUAGE_SUPPORT.md` (`In progress`).
2. Note whether the work covers parsing, semantics, runtime or codegen — these
   are tracked separately.
3. If the feature has known edge cases, list them in the row's notes.

Before claiming completion:

1. Tests exist for the feature and its edge cases.
2. The differential harness agrees with CPython, or the divergence is
   documented as deliberate.
3. `docs/LANGUAGE_SUPPORT.md` says `Tested` or `Fully supported`, and the
   roadmap checkbox is only checked when the milestone acceptance criteria are
   met.

Never describe Scute as "compatible with Python" without a passing
conformance count. Compatibility is a measured property.

---

## 7. Agent roles and file ownership

Agents are dispatched by the lead. One owner per area at a time prevents
conflicting edits. If you need a change outside your area, report it instead of
making it.

| Role | Owns | Reviews |
|------|------|---------|
| Architect (lead) | `docs/ARCHITECTURE.md`, `docs/decisions/`, package boundaries, integration | cross-component interfaces, ADRs |
| Language Researcher | `docs/research/`, `docs/LANGUAGE_SUPPORT.md` | semantic questions, CPython edge cases |
| Lexer/Parser Engineer | `internal/lexer/`, `internal/parser/`, `internal/ast/`, lexer/parser tests | grammar and AST shape |
| Semantic Analysis Engineer | `internal/semantic/` and its tests | symbol tables, scoping, closures |
| IR Engineer | `internal/ir/`, `internal/optimizer/`, lowering code in `internal/compiler/`, IR tests | IR invariants and lowering |
| Runtime Engineer | `internal/native/runtime/`, assembly runtime tests | tagged values, syscalls, call machinery, error paths |
| Codegen Engineer | `internal/native/` (emitters, container and object helpers), codegen tests | LLVM IR emission, backend contract, link integration |
| Testing/Quality Engineer | `tests/`, `scripts/`, CI test configuration | coverage, differential harness, fixtures |
| Documentation Engineer | `README.md`, `ROADMAP.md`, `CONTRIBUTING.md`, `docs/*.md` except ADRs | accuracy of status claims |

Shared files (`go.mod`, `Makefile`, `.github/`, `AGENTS.md`) are changed only by
the lead or with the lead's explicit approval.

---

## 8. Workflow for an assigned task

1. Read `AGENTS.md` (this file), then the relevant docs and ADRs.
2. Inspect the existing code and tests in your area before changing anything.
   Do not delete or rewrite unfamiliar work without understanding it.
3. Restate the task's acceptance criteria in your own report.
4. Implement in small, verifiable increments.
5. Add tests first or alongside the implementation; run the package tests and
   then the full suite.
6. Update `docs/LANGUAGE_SUPPORT.md` and `ROADMAP.md` if status changed.
7. Report back to the lead with: what changed (file list), why, how it was
   verified, what is still missing, and any blockers or follow-ups.
8. Do not commit unless the task explicitly authorises it. The lead integrates.

If you cannot complete a task, document the blocker precisely: what you tried,
what failed, and what decision is needed. Do not leave the tree broken.

---

## 9. Git workflow

- The default branch is `main`. History is linear and reviewed; do not rewrite
  published history.
- Commit messages follow Conventional Commits:
  `feat(parser): support match statements`,
  `fix(runtime): correct floor division for negative divisors`,
  `docs: record backend decision`,
  `test(lexer): add indentation fixtures`.
- Scope names come from the package or area: `lexer`, `parser`, `ast`,
  `semantic`, `ir`, `optimizer`, `runtime`, `codegen`, `cli`, `diagnostics`,
  `docs`, `ci`.
- A commit must build and pass `make check`. Do not commit broken or
  half-integrated work.
- Keep commits reviewable. Do not mix refactors with behaviour changes.
- Only the lead commits to shared branches, and only after reviewing the
  staged diff.
- Never push without explicit authorisation from the repository owner.
- Do not add "generated by" or co-author trailers for AI tools.
- Commit messages explain *why* in the body when the change is not obvious.

---

## 10. Documentation requirements

A change is not done until its documentation is accurate.

- `ROADMAP.md`: tick a checkbox only when the acceptance criterion is met.
- `docs/LANGUAGE_SUPPORT.md`: update the feature's status and notes.
- `docs/ARCHITECTURE.md`: update when a boundary, data flow or ownership rule
  changes.
- `docs/COMPILER_PIPELINE.md`: update when stages, artifacts or diagnostics
  flow change.
- `docs/decisions/`: add an ADR for decisions that are expensive to reverse —
  backend choice, IR shape, object model, memory strategy, public API,
  dependency additions.
- `README.md`: update user-facing status and usage when the CLI changes.
- `AGENTS.md`: update when working rules or ownership change.

ADRs are immutable once accepted. Supersede them with a new ADR instead of
editing history; mark the old one `Superseded by ADR-NNNN`.

---

## 11. Definition of done

A feature is complete only when all of the following hold:

- The implementation exists and is integrated into the pipeline.
- Unit, integration and (where applicable) differential tests pass.
- Behaviour is documented, including deliberate divergences.
- Edge cases and error paths are covered.
- No regressions: the full suite and the race detector pass.
- `docs/LANGUAGE_SUPPORT.md` and `ROADMAP.md` reflect reality.
- The change was reviewed by the lead, and any interface change was reviewed by
  the architect.

---

## 12. Where to go next

- New contributor: `README.md`, then `docs/DEVELOPMENT.md`.
- Implementing a stage: `docs/COMPILER_PIPELINE.md` and the matching ADR.
- Choosing the next task: `ROADMAP.md`, first unchecked box in the earliest
  incomplete phase.
- Language questions: `docs/LANGUAGE_SUPPORT.md` and `docs/research/`.
- Architectural questions: `docs/ARCHITECTURE.md` and `docs/decisions/`.
