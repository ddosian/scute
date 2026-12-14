# Scute

**Scute is a Python compiler written in Go.**

Scute aims to compile real-world Python programs — not a subset of examples —
into **native executables** that run with CPython-compatible semantics. It is a
long-term compiler engineering project: a hand-written frontend, a verified
intermediate representation, an optimiser and a native backend that emits
textual LLVM IR and links a hand-written assembly runtime. The compiler itself
is Go; the produced program is native machine code and does not embed an
interpreter, a VM or a C runtime.

[![CI](https://github.com/ddosian/scute/actions/workflows/ci.yml/badge.svg)](https://github.com/ddosian/scute/actions/workflows/ci.yml)

---

## Status

**Phases 0–8 complete. Phase 9 (production readiness) is the current
milestone and is still scaffolding.** Scute builds a native backend that emits
textual LLVM IR and links a per-target assembly runtime with `clang`. The
bytecode backend, `.scbc` format, bytecode VM, IR reference executor and Go
runtime were deleted. Bytecode is not part of the compiler or the product.

Phase 8 added the deterministic IR optimiser (constant folding for big integers,
full string literals and exact float/mixed operations; constant propagation;
analysis reuse; local/temporary elimination; selective inlining; loop rotation;
DCE/CFG simplification; opt-in pass tracing; generated-IR fuzzing) and inline
caches for attribute and dict-subscript lookups with epoch invalidation under
monkey patching. Production-readiness scaffolding exists: reproducible
conformance reports, a tag-driven release procedure, issue templates and
versioned benchmark snapshots with comparison tooling. None of the Phase 9
acceptance criteria are met, and there are no tagged releases yet.
Cross-compilation support (`--target OS/ARCH`, Phase 10) emits all six native
targets from any supported host using clang and LLVM lld.

Phase 7 closed the compatibility milestone for the measured native subset:
classes, inheritance and metaclasses; descriptors/properties/slots;
exceptions with `try`/`except`/`finally`, chaining, groups and CPython-shaped
tracebacks; generators and generator expressions; single-shot coroutines and
async iteration; `match`; decorators; imports, packages and pinned pure-Python
stdlib batches; big integers and exact numeric semantics. The final evidence is
the 77/77 differential fixture suite, the 20-program real-world corpus in
`tests/corpus/` (16 exact matches, 4 documented boundaries, 0 defects) and
[docs/PHASE7_REPORT.md](docs/PHASE7_REPORT.md). macOS/arm64, macOS/amd64
(Rosetta), Linux/arm64/amd64 and Windows amd64 (PE, in the Windows CI test
job) are executed targets; the Windows arm64 runtime is implemented but not yet
executed in CI. Compatibility is a measured property of the tested subset, not
a claim about Python as a whole.

The earlier C prototype files were removed. Generated code is textual LLVM IR;
the runtime is hand-written assembly with raw syscalls and no libc calls.
macOS/arm64, macOS/amd64 (Rosetta), Linux/arm64/amd64 and Windows amd64 are
executed targets. The Windows arm64 runtime is implemented and shim-tested, but
its PE artifacts are not executed in CI.

What exists today:

| Area | State |
|------|-------|
| Repository, build, CI, test harness | Working |
| Source loading, encoding validation, line/column mapping | Working, tested |
| Structured diagnostics with source spans and rendering | Working, tested |
| Python 3.12 lexer (tokens, indentation, literals, PEP 701 f-strings) | Working, tested against CPython 3.12 `tokenize` |
| Python 3.12 parser and AST | Working, tested with golden trees, recovery tests, fuzzing, a CPython acceptance corpus and the CPython 3.12 standard library |
| Semantic analysis: scopes, bindings, closures, validation, C3 checks | Working, tested with golden symbol tables, CPython differentials and the 3.12 standard library |
| Typed CFG IR, lowering, deterministic dumper and verifier | Working, tested with golden IR, verifier negative tests and the 3.12 standard library |
| Native code generation (textual LLVM IR + `clang`) | Working; Phase 7 compatibility surface and Phase 8 optimiser integrated |
| Deterministic IR optimiser | Working, tested: folding, analysis reuse, local/temporary elimination, selective inlining, loop rotation, CFG simplification/DCE, pass tracing and equivalence/fuzz tests |
| Inline caches | Working, tested for attribute reads and dict subscripts with epoch invalidation under monkey patching |
| Assembly runtime and native ABI | macOS/arm64, macOS/amd64 and Linux/arm64/amd64 executed; Windows shim-tested |
| CLI (`check`, `build`, `compile`, `run`, `version`, `help`) | Working; `build`/`compile` produce native executables, `run` builds and executes, `check` needs no toolchain |
| Cross-compilation | `build`/`compile --target OS/ARCH` emits all six supported targets from any supported host with clang + LLVM lld |
| Native differential subset | all 77 fixtures match CPython 3.12; none are skipped |
| Real-world corpus | 20 deterministic programs: 16 exact CPython matches, 4 documented boundaries, 0 defects; see [docs/PHASE7_REPORT.md](docs/PHASE7_REPORT.md) |
| Multi-module compilation and imports | Local modules, packages, relative imports and a pinned stdlib subset compile into the artifact |
| Memory management | Not implemented; the bootstrap runtime does not reclaim |
| Bytecode backend, `.scbc` format, VM, IR executor, Go runtime, C runtime | Removed with the native-target decision |
| AST node model, Walk and deterministic dump | Working, tested |

`scute check` validates source, lexes, parses and analyses names and scopes; it
exits 0 for valid programs and reports `SRC`/`LEX`/`PAR`/`SEM` diagnostics
otherwise. It never invokes `clang`. `scute build` and `scute compile`
lower verified IR to textual LLVM IR and link a native executable; `scute run`
builds a temporary executable and executes it. Unsupported constructs fail with
an explicit `native: ... not supported yet` error. `examples/hello.py` builds and
runs natively, and `tests/fixtures/semantics/native_basics.py` matches CPython
3.12.

See [ROADMAP.md](ROADMAP.md) for the current milestone,
[docs/LANGUAGE_SUPPORT.md](docs/LANGUAGE_SUPPORT.md) for the per-feature
compatibility matrix, [docs/NATIVE.md](docs/NATIVE.md) for the native ABI,
[docs/COMPATIBILITY.md](docs/COMPATIBILITY.md) for deliberate divergences from
CPython, and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the design.

Scute targets the **Python 3.12 language level** initially. Newer language
versions are planned; deliberate differences from CPython are documented, never
hidden.

### Remaining capabilities

Phase 9 (production readiness) is the active milestone. The following do not
yet exist or are not yet complete and are tracked in [ROADMAP.md](ROADMAP.md):

- A memory-management strategy for the assembly runtime and documented lifetime
  semantics.
- A scheduler/event loop, custom `__await__`, and file I/O or standard-library
  modules outside the documented subset.
- Cross-platform validation across the full target matrix: Windows amd64 PE
  execution runs in the CI test job, while Windows arm64 execution and release
  artifacts remain unverified.
- A larger published conformance programme and expanded real-world corpus
  beyond the current 77-fixture / 20-program seed.
- Reproducible tagged releases, prebuilt binaries and verified checksums.

---

## Vision

- **A real compiler**: tokenizer, parser, semantic analysis, IR, optimiser and
  backend are separate, independently testable stages with documented
  interfaces.
- **Python semantics first**: dynamic typing, reference semantics, closures,
  descriptors, MRO, exceptions, generators and the rest of the hard parts are
  architectural requirements, not afterthoughts.
- **Honest compatibility**: behaviour is measured by differential tests against
  CPython 3.12+. Claims in the documentation are backed by test results.
- **Native output**: generated programs are native executables with a
  hand-written assembly runtime. There is no bytecode VM, C runtime or libc
  dependency in the product path.
- **Multiple backends eventually**: the IR and backend boundary are designed so
  other targets can follow without rewriting the frontend.
- **A Go compiler with an accepted toolchain**: the frontend and `scute check`
  are pure Go; `scute build`, `scute compile` and `scute run` require `clang`.
  The produced program has no Go runtime dependency.

These are goals, not claims. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for
the design and [docs/decisions/](docs/decisions/) for the decisions behind it.

---

## Installation

Scute is not released yet. The reproducible release workflow and platform
matrix are documented in [docs/RELEASES.md](docs/RELEASES.md), but no tag has
been published. Until then, build from source with Go 1.24 or newer:

```sh
git clone https://github.com/ddosian/scute.git
cd scute
make build
./bin/scute version
```

Or install into your Go bin directory:

```sh
make install
```

The compiler itself is pure Go. Producing or running a program requires a
working `clang` and platform linker; cross-target builds additionally require
the LLVM lld linkers (`ld.lld`, `ld64.lld`, `lld-link`) on `PATH`. macOS/arm64
is currently validated as the primary host target, and Windows PE execution is
validated by the Windows CI test job; see [docs/NATIVE.md](docs/NATIVE.md) for
the target matrix. `scute check` does not need the toolchain. CPython is only
needed for the conformance tests, not to use Scute.

---

## Usage

```sh
scute check program.py          # validate, lex, parse and analyse scopes
scute build program.py          # build ./program (native executable)
scute build program.py -o app   # build ./app
scute build program.py --target linux/arm64 -o app # cross-compile
scute compile program.py -o app # alias for build; native executable
scute run program.py            # build a temporary executable and run it
scute version                   # build metadata
scute help [command]            # help, per command too
```

`scute compile` writes a native executable, not a bytecode module. There is no
`.scbc` artifact and no bytecode input mode. `build` and `compile` accept
`--target OS/ARCH` for `darwin/arm64`, `darwin/amd64`, `linux/arm64`,
`linux/amd64`, `windows/amd64` and `windows/arm64`; the default is the host
target. Cross-target builds need clang and LLVM lld, but no target SDK.
`scute run` executes host-target programs only. Program arguments for `run` are
not forwarded yet. Use `-` as the file name to read from standard input:

```sh
echo 'print("hi")' | scute check -
```

Exit codes:

| Code | Meaning |
|------|---------|
| 0 | success |
| 1 | compilation failed, the program reported a runtime error, input unreadable, toolchain missing/failing, or internal error |
| 2 | invalid command-line usage |

`scute run` returns the program's exit status when it executes; compiler and
toolchain failures use status 1. Unsupported features fail with an explicit
backend error. The CLI is part of Scute's user-facing contract and is covered by
integration tests.

---

## Building and testing

```sh
make build          # bin/scute
make test           # all Go tests (unit, integration, conformance goldens)
make test-race      # unit tests under the race detector
make test-integration
make check          # gofmt check + vet + tests + build (the commit gate)
make coverage
```

Conformance tests compare Scute with CPython and are skipped when no
interpreter is available (an explicitly set `SCUTE_PYTHON` that cannot be used
is an error). To run them explicitly:

```sh
SCUTE_PYTHON=python3.12 go test ./tests/conformance/...
```

To produce the same deterministic, per-fixture report CI publishes:

```sh
SCUTE_PYTHON=python3.12 scripts/conformance-report.sh -out conformance-report.md
```

The report records pass/fail/skip status for every fixture and lists the
diagnostic for each skip. A skip is not a pass and no compatibility percentage
is computed. CI uploads the report as the `conformance-report` artifact on the
[CI workflow](https://github.com/ddosian/scute/actions/workflows/ci.yml); see
[docs/CONFORMANCE.md](docs/CONFORMANCE.md) for what it does and does not prove.

Execution fixtures live in `tests/fixtures/`; their `.out` files are CPython's
exact stdout, with newlines normalized to LF so the harness is
platform-independent. Lexer fixtures live in `tests/lexer/fixtures/` and are
compared token-by-token with CPython `tokenize`; unit-level token and diagnostic
goldens live in `internal/lexer/testdata/`, AST goldens in
`internal/parser/testdata/`, semantic goldens in `internal/semantic/testdata/`,
and IR goldens in `internal/compiler/testdata/ir/`. Regenerate execution goldens deliberately with
CPython 3.12:

```sh
SCUTE_PYTHON=python3.12 go test ./tests/conformance -run TestFixturesMatchCPythonGoldens -update
```

More detail: [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

---

## Published reports

Generated reports are produced on demand and by CI from the commit under test;
stale generated snapshots are not committed as if they were current
measurements.

- **Conformance and corpus reports** — the `conformance report (informational)`
  job on the
  [CI workflow](https://github.com/ddosian/scute/actions/workflows/ci.yml) runs
  `scripts/publish-reports.sh`, writes both reports to the job summary and
  uploads the `conformance-report` and `corpus-report` artifacts (30-day
  retention). See [docs/CONFORMANCE.md](docs/CONFORMANCE.md) for what they
  measure and the measured Phase 7 fixture and corpus results in
  [docs/PHASE7_REPORT.md](docs/PHASE7_REPORT.md).
- **Local reports** — `SCUTE_PYTHON=python3.12 scripts/publish-reports.sh -out reports`
  writes `reports/conformance-report.md` and `reports/corpus-report.md` (the
  20-program corpus summary). Both are deterministic for a given commit and
  toolchain; see [scripts/README.md](scripts/README.md).
- **Performance snapshots** — the checked-in baseline is
  [benchmarks/snapshots/baseline.json](benchmarks/snapshots/baseline.json).
  `scripts/bench-snapshot.sh record` and `compare` provide versioned recording
  and informational regression tables; see
  [docs/PERFORMANCE_TRACKING.md](docs/PERFORMANCE_TRACKING.md) and
  [docs/PERFORMANCE.md](docs/PERFORMANCE.md).

---

## Repository layout

```
cmd/scute/            command entry point (process wiring only)
internal/cli/         command parsing, help, exit codes
internal/compiler/    pipeline driver
internal/source/      source loading, encoding validation, positions
internal/lexer/       tokenizer, indentation, literals
internal/ast/         syntax tree
internal/parser/      recursive-descent parser and AST builder
internal/semantic/    symbol tables, scopes, bindings and validation
internal/ir/          typed CFG IR, deterministic dump and verifier
internal/optimizer/   deterministic IR optimiser passes and tests
internal/native/      textual LLVM IR emitter and clang link step
internal/native/runtime/  per-target hand-written assembly runtimes (darwin_arm64.s)
pkg/diagnostics/      structured diagnostics         (public)
tests/                integration + conformance tests
examples/             small Python programs
benchmarks/           committed benchmark snapshots (snapshots/baseline.json)
scripts/              conformance, corpus, benchmark and release tooling
.github/              CI, release workflow, issue and PR templates
docs/                 architecture, pipeline, ADRs, language support
```

`AGENTS.md` contains the engineering rules every contributor and agent follows.

---

## Documentation

- [ROADMAP.md](ROADMAP.md) — milestones, acceptance criteria, status
- [AGENTS.md](AGENTS.md) — working rules, coding standards, ownership
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — components, boundaries, data flow
- [docs/COMPILER_PIPELINE.md](docs/COMPILER_PIPELINE.md) — what each stage does and guarantees
- [docs/IR.md](docs/IR.md) — typed CFG IR shape, opcodes, verifier and lowering
- [docs/NATIVE.md](docs/NATIVE.md) — native LLVM IR/assembly-runtime ABI and target matrix
- [docs/LANGUAGE_SUPPORT.md](docs/LANGUAGE_SUPPORT.md) — feature compatibility matrix
- [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md) — deliberate divergences from CPython
- [docs/STDLIB.md](docs/STDLIB.md) — pinned standard-library subset and policy
- [docs/CONFORMANCE.md](docs/CONFORMANCE.md) — what the differential harness measures and how to reproduce a report
- [docs/PHASE7_REPORT.md](docs/PHASE7_REPORT.md) — Phase 7 measured conformance close-out
- [docs/MIGRATION.md](docs/MIGRATION.md) — moving CPython scripts to Scute: supported subset, diagnostics, divergences and checklist
- [docs/STABILITY.md](docs/STABILITY.md) — what users can rely on across versions vs what is internal
- [docs/SECURITY.md](docs/SECURITY.md) — fuzzing scope, security review findings and residual risks
- [docs/RELEASES.md](docs/RELEASES.md) — versioning, platform matrix, release procedure and checksum verification
- [docs/PERFORMANCE_TRACKING.md](docs/PERFORMANCE_TRACKING.md) — benchmark snapshots, comparison workflow and measurement policy
- [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) — local setup, testing, CI
- [CHANGELOG.md](CHANGELOG.md) — unreleased changes and known limitations
- [docs/decisions/](docs/decisions/) — architecture decision records
- [docs/research/](docs/research/) — background research informing the design

---

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) and [AGENTS.md](AGENTS.md) first.
Contributions must include tests and documentation updates, and must pass
`make check`. Compatibility claims require evidence; "it parses" is not "it
works".

---

## Licence

MIT. See [LICENSE](LICENSE).
