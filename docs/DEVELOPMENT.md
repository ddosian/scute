# Development

Everything needed to build, test and change Scute.

---

## 1. Prerequisites

| Tool | Version | Required for |
|------|---------|--------------|
| Go | 1.24 or newer | building, tests |
| Git | any recent | version control |
| CPython | 3.12 or newer | conformance tests only |
| `staticcheck` | latest (optional) | `make lint` |

Scute itself is pure Go and has no runtime dependencies. CPython is a test
oracle, not part of the product.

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
pkg/diagnostics/    structured diagnostics, bags, rendering
tests/integration/  builds the binary and exercises it as a user would
tests/conformance/  differential harness against CPython
tests/fixtures/     Python programs + exact CPython stdout goldens
docs/               architecture, pipeline, language support, ADRs, research
```

Planned packages (`lexer`, `ast`, `parser`, `semantic`, `ir`, `optimizer`,
`codegen`, `bytecode`, `runtime`) are described in
[docs/COMPILER_PIPELINE.md](COMPILER_PIPELINE.md). They are created when their
phase starts; empty placeholders are intentionally absent.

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
disassembly) is compared after normalizing newlines to LF. Goldens live next to
the tests or in `testdata/`. Update them deliberately:

```sh
go test ./internal/lexer -update     # only where the package implements -update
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
and in-memory layout cases; the execution differential activates automatically
when `scute run` lands.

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

The lexer has a fuzz target; add one for the parser when it exists:

```sh
go test ./internal/lexer -run=^$ -fuzz=FuzzLex -fuzztime=60s
```

Fuzz targets must assert no panic, no unbounded loop, and forward progress.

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

- **test** job on Ubuntu, macOS and Windows: gofmt check, `go vet`,
  `go test -count=1 ./...`, `go build ./...`;
- **conformance** job on Ubuntu with CPython 3.12: differential tests. It is
  informational while the runtime is missing, and becomes blocking when the
  first executable milestone lands.

CI must stay green on `main`. If a job is flaky, fix or remove the flake; do
not retry until green.

---

## 9. Local debugging

- CLI behaviour without rebuilding: tests in `internal/cli` call `cli.Run`
  in-process; add a focused test instead of a shell loop.
- Rendered diagnostics: write a temporary Go test using `diagnostics.Render`,
  or pipe a broken file into `scute check -`.
- Compiler pipeline: the driver returns `UnimplementedError` with the stage and
  roadmap milestone, which tells you where wiring stops.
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
| `the parse stage is not implemented yet` | expected: parser not built | see ROADMAP Phase 2; this is not a bug |
| `unknown command` from CI | CLI change without help/test update | update `internal/cli` and its tests |
