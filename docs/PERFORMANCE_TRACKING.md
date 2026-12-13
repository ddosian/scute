# Performance tracking

**Status: scaffolding only.** Phase 8 (Optimisation) has not started, there is no
benchmark suite for compiled programs, and no historical performance data exists.
This document describes how measurements will be captured and reported without
inventing numbers.

---

## 1. What exists today

The only benchmarks in the repository are microbenchmarks of frontend
components:

| Benchmark | Package | Measures |
|-----------|---------|----------|
| `BenchmarkLex` | `internal/lexer` | tokenizer throughput on a fixed source |
| `BenchmarkValidateBinary` | `internal/source` | source validation throughput |

These are compiler-internal microbenchmarks. They are **not** the Phase 8
suite, they do not measure generated-program startup or execution time, and they
must not be presented as Scute performance results.

Phase 8 owns the benchmark suite: compile time, startup and execution over
representative programs, plus a recorded baseline. Until that lands there is no
performance claim to make anywhere in the documentation.

---

## 2. Recording benchmark output

Phase 8 will produce Go benchmark output with allocations:

```sh
go test -run '^$' -bench . -benchmem ./... > benchmarks/latest.txt
```

Any file in Go's benchmark format can be consumed. The expected record shape is:

```text
BenchmarkName-<GOMAXPROCS>    <iterations>    <value> ns/op    <value> B/op    <value> allocs/op
```

`MB/s` and other optional metrics are ignored by the renderer; the raw file
remains the source of truth.

Environment metadata belongs in the file or next to it. A measurement without
the commit, Go version, OS/arch, CPU and benchmark command is not reproducible
and must not be committed as a baseline.

Recommended layout once Phase 8 lands:

```text
benchmarks/
  README.md
  latest.txt                 # generated, not committed by default
  <commit>-<goos>-<goarch>.txt
```

Committed baselines are reviewed like code: they are evidence, and changing one
is a claim that performance changed.

---

## 3. Rendering a report

```sh
scripts/bench-report.sh -in benchmarks/latest.txt -out benchmarks/report.md
```

The script:

- copies iteration count, `ns/op`, `B/op` and `allocs/op` verbatim;
- sorts records by benchmark name for deterministic output;
- ignores comment lines and unparseable records;
- does nothing but explain the absence of data when the input file is missing.

It never runs a benchmark, averages runs, computes a speed-up, or fills a
missing metric. If the input does not exist, the report says so and exits 0.

`-in -` reads benchmark output from standard input; `-out -` (the default)
writes Markdown to standard output.

The report includes only the input path, not the machine or commit, because those
must come from the input's own metadata. Include them in the committed file name
or a companion note.

---

## 4. Policy

1. **No invented measurements.** Every number must come from a recorded command
   whose output is available for inspection.
2. **No percentages without data.** "Faster" is a claim that needs a baseline, a
   commit range and reproducible commands.
3. **Record the environment.** Commit, Go toolchain, OS/arch, CPU model, and the
   exact benchmark command.
4. **Measure before optimising.** A pass that cannot show a documented,
   reproducible improvement is removed (Phase 8 acceptance criterion).
5. **Never weaken a benchmark** to make a regression disappear. Investigate or
   document the regression.
6. **Keep the report out of the compatibility story.** Performance and language
   conformance are separate measurements; neither implies the other.
7. **Do not add a CI performance gate** until the suite is stable enough for a
   threshold to be meaningful. Informational runs first.

---

## 5. Future CI wiring

When Phase 8 lands, the intended flow is:

1. CI runs the benchmark suite on a pinned runner configuration.
2. The raw output is uploaded as an artifact, named by commit.
3. `scripts/bench-report.sh` renders the Markdown table for the job summary.
4. A human compares against the stored baseline and records regressions.

No job is added now: a workflow that reports numbers from a suite that does not
exist would fabricate confidence.
