# Performance tracking

**Status: active.** Phase 8's benchmark suite and measured numbers are in
[docs/PERFORMANCE.md](PERFORMANCE.md). Historical tracking uses versioned JSON
snapshots under `benchmarks/snapshots/`, recorded and compared by
`scripts/bench-snapshot.sh`. This document defines the snapshot format, the
workflow, the comparison thresholds and the measurement policy.

---

## 1. What exists today

| Benchmark | Package | Measures |
|-----------|---------|----------|
| `BenchmarkLex` | `internal/lexer` | tokenizer throughput on a fixed source |
| `BenchmarkValidateBinary` | `internal/source` | source validation throughput |
| `BenchmarkCompile/<fixture>/<variant>` | `internal/optimizer` | frontend, lowering and (un)optimised IR compile time for `hello`, `native_basics` and `native_fold` |
| `BenchmarkNativeBuild` | `internal/optimizer` | full native build of `hello.py`, including `clang` |
| `BenchmarkNativeRun/<fixture>` | `internal/optimizer` | process startup plus execution of prebuilt native executables |
| `BenchmarkNativeRunFoldLoop/<variant>` | `internal/optimizer` | execution of the constant-folding loop probe, optimised and unoptimised |
| `BenchmarkNativeInlineCacheLookup` | `internal/native` | warm native execution of an attribute/method/dict-subscript loop |

These are compiler and runtime microbenchmarks. They are host-, toolchain- and
load-dependent; they are not a compatibility claim and are not a gate while the
suite is still small (see §5).

---

## 2. Snapshot format (schema version 1)

```text
benchmarks/
  README.md
  snapshots/
    baseline.json                 # checked-in deliberate baseline
    <date>-<commit>-<goos>-<goarch>.json   # optional historical recordings
  latest.txt                      # local raw output, not committed
```

A snapshot is a deterministic JSON document:

```json
{
  "schema_version": 1,
  "metadata": {
    "date": "2026-12-14",
    "commit": "69c9524",
    "go_version": "go1.27.4",
    "goos": "darwin",
    "goarch": "arm64",
    "cpu": "Apple M4",
    "command": "go test -run '^$' -bench . -benchmem ..."
  },
  "benchmarks": [
    {
      "name": "BenchmarkLex",
      "iterations": 338,
      "samples": 3,
      "ns_per_op": 911280,
      "bytes_per_op": 1054498,
      "allocs_per_op": 830
    }
  ]
}
```

- `schema_version` is required and must be `1`; unknown fields and trailing
  data are rejected so a typo cannot silently drop a measurement.
- `metadata` records the commit, date (`YYYY-MM-DD`), Go version, `GOOS`,
  `GOARCH`, CPU and exact benchmark command. All fields are required. There is
  no run timestamp: the date is deliberate provenance metadata, not wall-clock
  noise.
- `benchmarks` is sorted by `name`. Go's trailing `-<GOMAXPROCS>` suffix is
  stripped so benchmark identity does not change with CPU count.
- Each entry records the iteration count, the number of samples (`1` for a
  single run), and median `ns/op`, `B/op` and `allocs/op`.
- Snapshots are recorded deliberately and committed as evidence. Measurement
  values vary run to run, so CI must not rewrite or auto-commit a baseline.
  Changing a committed snapshot is a reviewed claim that performance changed
  or that a new baseline was recorded on a documented host.

The checked-in baseline is `benchmarks/snapshots/baseline.json`. It was
recorded on 2026-12-14 on macOS/arm64 (Apple M4) with Go go1.27.4 at base
commit `69c9524` using:

```sh
scripts/bench-snapshot.sh record \
  -out benchmarks/snapshots/baseline.json \
  -benchtime 200ms -count 3 -date 2026-12-14 -commit 69c9524
```

The inner `go test` command is stored in the snapshot's `metadata.command`.

---

## 3. Recording a snapshot

```sh
scripts/bench-snapshot.sh record -out benchmarks/snapshots/candidate.json
```

`record` runs the existing benchmarks with `-benchmem` and writes the JSON
snapshot. Flags:

| Flag | Default | Meaning |
|------|---------|---------|
| `-out FILE` | `-` | snapshot output; `-` writes JSON to stdout |
| `-from FILE` | — | parse existing `go test -bench` output (`-` reads stdin) instead of running benchmarks |
| `-bench RE` | `.` | benchmark pattern passed to `go test -bench` |
| `-benchtime D` | `1s` | benchtime passed to `go test` |
| `-count N` | `1` | samples per benchmark; the snapshot records their median |
| `-packages LIST` | optimizer, native, lexer, source packages | comma- or space-separated Go packages |
| `-commit`, `-date`, `-go-version`, `-goos`, `-goarch`, `-cpu`, `-command` | auto | explicit metadata overrides |
| `-root DIR` | discovered from cwd | repository root |

To snapshot an already captured raw run:

```sh
go test -run '^$' -bench . -benchmem ./internal/optimizer \
  > benchmarks/latest.txt
scripts/bench-snapshot.sh record \
  -from benchmarks/latest.txt -command "go test -run '^$' -bench . -benchmem ./internal/optimizer" \
  -out benchmarks/snapshots/candidate.json
```

`-from` reads the `goos:`, `goarch:` and `cpu:` headers from the output when
present; pass metadata overrides when the output came from another host.

---

## 4. Comparing snapshots

```sh
scripts/bench-snapshot.sh compare \
  -base benchmarks/snapshots/baseline.json \
  -new benchmarks/snapshots/candidate.json \
  -out benchmarks/comparison.md
```

`compare` renders a deterministic Markdown table and summary. Flags:

| Flag | Default | Meaning |
|------|---------|---------|
| `-base FILE` | `benchmarks/snapshots/baseline.json` | base snapshot |
| `-new FILE` | `-` | new snapshot; `-` reads stdin |
| `-threshold PCT` | `10` | regression/improvement threshold in percent |
| `-fail-on-regression` | off | exit 1 when any benchmark is a regression |
| `-out FILE` | `-` | Markdown output; `-` writes to stdout |

Statuses for benchmarks present in both snapshots:

- **regression** — any metric increased by more than the threshold; an increase
  from a zero baseline has no percentage and is always a regression;
- **improvement** — no metric regressed and some metric decreased by more than
  the threshold;
- **within threshold** — every metric stayed within the threshold;
- **added** / **removed** — the benchmark exists in only one snapshot.

The report warns when `goos`, `goarch`, CPU or Go version differ between the
two snapshots; measurements from different environments are not directly
comparable. Comparison is **informational by default**: regressions are
reported and the command exits 0, so a noisy host cannot break CI. Use
`-fail-on-regression` only when deliberately running a stable gate.

`scripts/bench-report.sh` remains the raw-output renderer: it copies existing
`go test -bench` records verbatim into Markdown and never runs a benchmark or
invents a number.

---

## 5. Policy

1. **No invented measurements.** Every number must come from a recorded command
   whose output or snapshot is available for inspection.
2. **No percentages without data.** "Faster" is a claim that needs a base
   snapshot, a new snapshot, commits and reproducible commands.
3. **Record the environment.** Commit, date, Go toolchain, OS/arch, CPU and the
   exact benchmark command are required in every snapshot.
4. **Measure before optimising.** A pass that cannot show a documented,
   reproducible improvement is removed (Phase 8 acceptance criterion).
5. **Never weaken a benchmark** to make a regression disappear. Investigate or
   document the regression.
6. **Keep performance out of the compatibility story.** Performance and
   conformance are separate measurements; neither implies the other.
7. **Thresholds stay informational** until the suite and runner are stable
   enough for a threshold to be meaningful. No CI performance gate is added by
   default.
8. **Snapshots are not auto-updated in CI.** A baseline change is reviewed like
   code.

---

## 6. Future CI wiring

The intended flow, once a pinned benchmark runner is available:

1. CI runs the benchmark suite on a pinned runner configuration.
2. `scripts/bench-snapshot.sh record` captures a snapshot artifact named by
   commit, date and host (not committed to the repository).
3. `scripts/bench-snapshot.sh compare -base benchmarks/snapshots/baseline.json
   -new <artifact>` writes an informational comparison table to the job summary.
4. `scripts/bench-report.sh` can still render the raw `go test -bench` output.
5. A human compares against the baseline and records a deliberate new baseline
   when appropriate; a blocking threshold is a later decision.

No workflow job is added yet: timing on shared CI runners is too noisy for a
meaningful gate, and a job that implies precision it does not have would be
misleading.
