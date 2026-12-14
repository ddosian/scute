# Development

Everything needed to build, test and change Scute.

---

## 1. Prerequisites

| Tool | Version | Required for |
|------|---------|--------------|
| Go | 1.24 or newer | building, tests |
| Git | any recent | version control |
| macOS on arm64 | current | native `build`/`compile`/`run` (validated target) |
| `clang` | system | compiling LLVM IR and linking native programs |
| LLVM lld | system | cross-target linking (`ld.lld`, `ld64.lld`, `lld-link`) |
| CPython | 3.12 or newer | conformance tests only |
| `staticcheck` | latest (optional) | `make lint` |

Scute itself is pure Go. `scute check` needs no native toolchain. Building or
running a program requires `clang`; cross-target builds also need LLVM lld.
macOS/arm64, macOS/amd64, Linux arm64/amd64 and Windows amd64/arm64 are
executed natively by the CI test matrix. CPython is a test oracle, not part of
the product.

---

## 2. Bootstrap

```sh
git clone https://github.com/ddosian/scute.git
cd scute
make build            # bin/scute
./bin/scute version
make check            # format, vet, unit tests, build
```

`make check` mirrors the core CI gate (formatting, vet, tests, build). CI
additionally runs with `-count=1`, runs the race detector on Linux, and has a
separate conformance job. It must pass before any commit.

---

## 3. Repository tour

```
cmd/scute/          process wiring: signals, streams, exit status
internal/cli/       command dispatch, help, exit codes (tested in-process)
internal/compiler/  pipeline driver; the only package that sequences stages
internal/source/    file loading, encoding validation, line index, byte ranges
internal/lexer/     tokenizer: indentation, literals, PEP 701 f-strings
internal/ast/       syntax tree nodes, Walk and deterministic dump
internal/parser/    recursive-descent parser and AST builder
internal/semantic/  scopes, symbol tables, bindings and validation
internal/ir/        typed CFG IR, dumper and verifier
internal/optimizer/ deterministic IR optimizer passes and fuzz targets
internal/native/    textual LLVM IR emitter and clang invocation
internal/native/runtime/  per-target hand-written assembly runtimes
pkg/diagnostics/    structured diagnostics, bags, rendering
tests/integration/  builds the binary and exercises it as a user would
tests/conformance/  differential harness against CPython
tests/corpus/       real-world corpus programs and differential runner
tests/fixtures/     Python programs + exact CPython stdout goldens
scripts/            report, release, benchmark and audit tooling
docs/               architecture, pipeline, language support, ADRs, research
```

The optimizer and pipeline are described in
[docs/COMPILER_PIPELINE.md](COMPILER_PIPELINE.md); the native backend and
runtime ABI are documented in [docs/NATIVE.md](docs/NATIVE.md).

---

## 4. Make targets

| Target | What it does |
|--------|--------------|
| `make build` | builds `bin/scute` with version metadata |
| `make install` | `go install` into your Go bin directory |
| `make test` | `go test ./...` |
| `make test-race` | `go test -race -count=1 ./...` |
| `make test-integration` | integration tests only, verbose |
| `make coverage` | writes `coverage.txt`, prints the total |
| `make fmt` | formats all Go code |
| `make fmt-check` | fails if any file is not gofmt-clean |
| `make vet` | `go vet ./...` |
| `make lint` | staticcheck if installed |
| `make check` | fmt-check + vet + test + build |
| `make clean` | removes build and coverage artifacts |

Run a single test:

```sh
go test ./internal/source -run TestPosition -v
```

---

## 5. Testing

### Unit tests

Co-located with the package, table-driven where cases share a shape. Prefer
testing behaviour through exported APIs; use the same package only when
unexported internals genuinely need coverage.

```sh
go test ./pkg/diagnostics -run TestRender -v
```

### Golden tests

Stable textual output (diagnostic rendering, token dumps, AST/IR dumps,
generated LLVM IR) is compared after normalizing newlines to LF. Goldens live
next to the tests or in `testdata/`. Update them deliberately:

```sh
go test ./internal/lexer -update     # token and diagnostic goldens
go test ./internal/parser -update    # AST goldens
go test ./internal/semantic -update  # symbol-table goldens
go test ./internal/compiler -update  # IR goldens
```

Review the diff. A golden change is a behaviour change.

### Integration tests

`tests/integration` builds the CLI once in `TestMain` and runs it as a
subprocess. It asserts stdout, stderr and exit codes. These tests must not
depend on the developer's working directory: paths derive from the package
directory.

```sh
make test-integration
```

### Conformance tests

`tests/conformance` compares Scute with CPython. Fixtures are Python programs
in `tests/fixtures/`; each `.out` file is CPython's exact stdout after newline
normalization, so it can be compared on any platform.

```sh
SCUTE_PYTHON=python3.12 go test ./tests/conformance/... -v
```

Without CPython 3.12+ the tests skip with a clear reason. If `SCUTE_PYTHON` is
set but unusable, they fail instead: an explicitly configured oracle must not be
silently ignored. The tokenizer differential suite
(`lexer_differential_test.go`) is already active against `tests/lexer/fixtures/`
and in-memory layout cases; the parser and semantic acceptance corpora
(`parser_differential_test.go`, `semantic_differential_test.go`) compare Scute
with CPython, and the 3.12 standard library is parsed, analysed, lowered and
verified as a broad accept-only corpus. The execution differential runs every
fixture in `tests/fixtures/` against CPython 3.12; a fixture is skipped only
when the backend reports an explicit unsupported-construct diagnostic. The
real-world corpus in `tests/corpus/` is run with
`SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestRealWorldCorpus -v -count=1`.

Regenerate goldens only when you intend to change the reference output:

```sh
go test ./tests/conformance -run TestFixturesMatchCPythonGoldens -update # with SCUTE_PYTHON=python3.12
```

Rules for fixtures:

- exit 0 and write nothing to stderr (traceback fixtures come later with a
  normalisation format);
- deterministic output (`PYTHONHASHSEED=0` is set by the harness);
- one clear semantic point per fixture;
- name the file after the behaviour, not the syntax.

### Fuzzing

Fuzz targets cover the lexer, parser, semantic analysis, optimizer, full
pipeline/LLVM emission, import resolution, IR verifier and diagnostics
rendering (see [docs/SECURITY.md](SECURITY.md)):

```sh
go test ./internal/lexer -run=^$ -fuzz=FuzzLex -fuzztime=60s
go test ./internal/parser -run=^$ -fuzz=FuzzParse -fuzztime=60s
go test ./internal/semantic -run=^$ -fuzz=FuzzAnalyze -fuzztime=60s
go test ./internal/optimizer -run=^$ -fuzz=FuzzOptimizer -fuzztime=60s
go test ./internal/compiler -run=^$ -fuzz=FuzzPipeline -fuzztime=60s
go test ./internal/ir -run=^$ -fuzz=FuzzVerify -fuzztime=60s
```

Fuzz targets must assert no panic, no unbounded loop, and forward progress.

### Support-claim audit

`docs/LANGUAGE_SUPPORT.md` is checked mechanically:

```sh
scripts/check-support-claims.sh
```

Every row in the native backend status table marked supported must cite
existing tests or fixtures as evidence. CI runs the audit on every change.

### What to test

- happy path, boundary values, and every error path;
- Python's surprising cases: negative floor division, mutation during
  iteration, default-argument reuse, class-scope lookup, generator `finally`;
- determinism: compile twice, compare bytes or dumps.

Never weaken a test to make a change pass. If behaviour is wrong, fix it or
document the divergence and adjust the test only with an ADR-level reason.

---

## 6. Adding a diagnostic

1. Pick the owning package and its code prefix (`SRC`, `LEX`, `PAR`, `SEM`,
   `IR`, `CG`, `RT`).
2. Add a `Code...` constant with a doc comment.
3. Emit it with a precise span and message; add notes for hints.
4. Add a test asserting the rendered output (exact string) and the exit status.
5. Document the code in the package doc or the pipeline doc if it is
   user-visible.

Codes are stable. Renaming one is a user-facing change.

---

## 7. Adding a fixture

1. Write `tests/fixtures/<area>/<behaviour>.py` using only features the runtime
   supports (or mark it as a planned fixture area in the conformance README).
2. Run with CPython 3.12+ and confirm the output is deterministic.
3. Regenerate goldens with `-update` and review the diff.
4. Run `go test ./tests/conformance/...`.
5. If the fixture documents a bug, add the issue/roadmap reference in the file
   docstring.

---

## 8. CI

`.github/workflows/ci.yml` runs on pushes to `main`, pull requests and manual
dispatch:

- **test** job on all six host targets (`ubuntu-latest`, `ubuntu-24.04-arm`,
  `macos-latest`, `macos-15-intel`, `windows-latest`, `windows-11-arm`):
  gofmt check, shell syntax, support-claim audit, `go vet`,
  `go test -count=1 ./...`, race detector on Linux and `go build ./...`;
- **conformance** job on Linux with CPython 3.12: generates and publishes the
  deterministic conformance and corpus reports and uploads artifacts;
- **bootstrap** job: builds and runs `make check` from a clean checkout using
  only the documented commands;
- **release-readiness** job: builds the release artifact matrix twice and
  requires identical checksums.

CI must stay green on `main`. If a job is flaky, fix or remove the flake; do
not retry until green.

---

## 9. Local debugging

- CLI behaviour without rebuilding: tests in `internal/cli` call `cli.Run`
  in-process; add a focused test instead of a shell loop.
- Rendered diagnostics: write a temporary Go test using `diagnostics.Render`,
  or pipe a broken file into `scute check -`.
- Compiler pipeline: lower invalid IR or unsupported constructs fail with the
  stage-specific error or `native: ... not supported yet`; add a focused test in
  `internal/compiler` for wiring issues.
- Build metadata: `make build VERSION=0.1.0-dev` overrides link-time values.
- Race detector: conformance and integration tests should also pass with
  `-race` once they exercise concurrent code.

If something is surprising, add a test that demonstrates it before changing
code.

---

## 10. Dependencies and tooling policy

- Standard library first.
- A new dependency needs a justification, a licence check and a review; see
  `AGENTS.md` §4.
- No cgo in the default build.
- `staticcheck` is optional locally but findings should be addressed.
- Do not vendor modules until there is a concrete need.

---

## 11. Changing the architecture

1. Read `docs/ARCHITECTURE.md` and the relevant ADRs.
2. If the change affects boundaries, data flow, artifact formats, memory
   management or public APIs, write an ADR first.
3. Implement behind the documented seam; do not let backends or the runtime
   reach into frontend packages.
4. Update `ARCHITECTURE.md`, `COMPILER_PIPELINE.md`, `AGENTS.md` ownership and
   `ROADMAP.md`.
5. Verify with `make check` and the conformance suite.

ADRs are immutable. Supersede rather than edit.

---

## 12. Troubleshooting

| Symptom | Cause | Fix |
|---------|-------|-----|
| `gofmt needed on:` from `make check` | unformatted file | `make fmt` |
| Conformance tests skip | no CPython 3.12+ | install one or set `SCUTE_PYTHON` |
| Integration test cannot build the binary | repository moved or Go missing | run `go build ./cmd/scute` at the repo root |
| `clang: command not found` | no compiler/linker on `PATH` | install the Xcode command-line tools or set `SCUTE_CLANG` |
| `native: ... not supported yet` | the program uses a construct outside the bootstrap subset | port the feature or restrict the fixture; this is not a codegen bug |
| `native: no assembly runtime for GOOS/GOARCH` | the host target runtime file is missing | use macOS/arm64 (validated) or add the target runtime |
| `unknown command` from CI | CLI change without help/test update | update `internal/cli` and its tests |
