# Scute

**Scute is a Python compiler written in Go.**

Scute aims to compile real-world Python programs — not a subset of examples —
into artifacts that execute with CPython-compatible semantics. It is a
long-term compiler engineering project: a hand-written frontend, a verified
intermediate representation, an optimiser and a bytecode backend, all backed by
a Python runtime implemented in Go.

[![CI](https://github.com/ddosian/scute/actions/workflows/ci.yml/badge.svg)](https://github.com/ddosian/scute/actions/workflows/ci.yml)

---

## Status

**Early foundation.** Scute does not compile Python yet.

What exists today:

| Area | State |
|------|-------|
| Repository, build, CI, test harness | Working |
| Source loading, encoding validation, line/column mapping | Working, tested |
| Structured diagnostics with source spans and rendering | Working, tested |
| Python 3.12 lexer (tokens, indentation, literals, PEP 701 f-strings) | Working, tested against CPython 3.12 `tokenize` |
| CLI (`check`, `compile`, `run`, `version`, `help`) | Working for implemented stages |
| Compiler driver and stage sequencing | Runs source validation and lexing, then reports the next missing stage |
| AST node model, Walk and deterministic dump | Working, tested |
| Parser, semantics, IR, backend, runtime | Not started |

For valid Python the CLI now reports `the parse stage is not implemented yet
(ROADMAP.md Phase 2 - Parsing)`, and lexical errors are reported with stable
`LEX` diagnostics. That is deliberate: Scute never pretends to compile what it
cannot. See [ROADMAP.md](ROADMAP.md) for the current milestone and
[docs/LANGUAGE_SUPPORT.md](docs/LANGUAGE_SUPPORT.md) for the per-feature
compatibility matrix.

Scute targets the **Python 3.12 language level** initially. Newer language
versions are planned; deliberate differences from CPython are documented, never
hidden.

### Planned capabilities

None of the following exists yet; each is tracked as a milestone in
[ROADMAP.md](ROADMAP.md).

- A complete Python 3.12 parser building on the implemented lexer, with
  source-accurate diagnostics.
- Semantic analysis for Python's scoping, closures, classes and MRO metadata.
- A verified intermediate representation, an optimiser, and a bytecode backend.
- A Python runtime in Go: dynamic types, containers, functions, classes,
  descriptors, exceptions, generators and imports.
- Differential conformance against CPython, with published pass counts.
- A stable `.scbc` artifact format and, later, standalone executable packaging.
- Additional backends (C, LLVM, WebAssembly) behind the same IR boundary.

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
- **Multiple backends eventually**: the initial backend is the Scute bytecode VM;
  the IR and backend boundary are designed so native code, C or WebAssembly can
  follow without rewriting the frontend.
- **Go-native**: a single pure-Go toolchain, no cgo in the default build, and
  tooling that is easy to install and reason about.

These are goals, not claims. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for
the design and [docs/decisions/](docs/decisions/) for the decisions behind it.

---

## Installation

Scute is not released yet. Build from source with Go 1.24 or newer:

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

The binary is pure Go and has no runtime dependencies. CPython is only needed
for the conformance tests, not to run Scute.

---

## Usage

```sh
scute check program.py      # validate and lex, then report the missing parser
scute compile program.py    # compile to an artifact
scute run program.py        # compile and execute
scute version               # build metadata
scute help [command]        # help, per command too
```

Use `-` as the file name to read from standard input:

```sh
echo 'print("hi")' | scute check -
```

Exit codes:

| Code | Meaning |
|------|---------|
| 0 | success |
| 1 | compilation failed, input unreadable, or internal error |
| 2 | invalid command-line usage |

Every command that cannot do its job yet says so explicitly and exits 1. The
CLI is part of Scute's user-facing contract and is covered by integration tests.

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

Execution fixtures live in `tests/fixtures/`; their `.out` files are CPython's
exact stdout, with newlines normalized to LF so the harness is
platform-independent. Lexer fixtures live in `tests/lexer/fixtures/` and are
compared token-by-token with CPython `tokenize`; unit-level token and diagnostic
goldens live in `internal/lexer/testdata/`. Regenerate execution goldens
deliberately with CPython 3.12:

```sh
SCUTE_PYTHON=python3.12 go test ./tests/conformance -run TestFixturesMatchCPythonGoldens -update
```

More detail: [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

---

## Repository layout

```
cmd/scute/            command entry point (process wiring only)
internal/cli/         command parsing, help, exit codes
internal/compiler/    pipeline driver
internal/source/      source loading, encoding validation, positions
internal/lexer/       tokenizer, indentation, literals
internal/ast/         syntax tree
internal/parser/      parser                         (planned)
internal/semantic/    symbol tables and scopes       (planned)
internal/ir/          intermediate representation    (planned)
internal/optimizer/   IR passes                      (planned)
internal/codegen/     bytecode backend               (planned)
internal/bytecode/    bytecode and module format     (planned)
internal/runtime/     object model and VM            (planned)
pkg/diagnostics/      structured diagnostics         (public)
tests/                integration + conformance tests
examples/             small Python programs
docs/                 architecture, pipeline, ADRs, language support
```

`AGENTS.md` contains the engineering rules every contributor and agent follows.

---

## Documentation

- [ROADMAP.md](ROADMAP.md) — milestones, acceptance criteria, status
- [AGENTS.md](AGENTS.md) — working rules, coding standards, ownership
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — components, boundaries, data flow
- [docs/COMPILER_PIPELINE.md](docs/COMPILER_PIPELINE.md) — what each stage does and guarantees
- [docs/LANGUAGE_SUPPORT.md](docs/LANGUAGE_SUPPORT.md) — feature compatibility matrix
- [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) — local setup, testing, CI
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
