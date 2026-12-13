# Performance

This document records measured compile-time, startup and execution costs for the
current Scute toolchain, and the effect of the Phase 8 IR optimiser. It is a
snapshot, not a promise: the numbers below are reproducible on the recorded
machine with the commands shown, and they will move as the native backend and
runtime grow.

The optimiser is semantics-preserving and reads only verified IR; it does not
depend on a backend API. Its integer folding policy is currently limited to the
native runtime's 61-bit range. It is enabled by default in `compiler.Driver`;
`compiler.Options.DisableOptimization` exists so the same program can be
compiled unoptimised for differential testing. The IR contract it preserves is
documented in [IR.md](IR.md).

---

## 1. Environment

| Item | Value |
|------|-------|
| Date | 2026-12-13 |
| Commit | `eae5e61` plus the Phase 8 optimiser and concurrent Phase 7 native work in the working tree |
| Host | macOS 27.0.1 (26A434), Apple M4, arm64 |
| Go | go1.27.4 darwin/arm64 |
| clang | Apple clang 21.0.0 (clang-2100.4.1.1), target arm64-apple-darwin27.0.0 |
| Native target | `darwin_arm64` assembly runtime |
| Programs | `examples/hello.py`, `tests/fixtures/semantics/native_basics.py`, `internal/optimizer/testdata/native_fold.py`, `internal/optimizer/testdata/native_bench.py` |

The programs are in the native bootstrap subset: integers, booleans, strings,
`None`, `print`, comparisons, `if`/`while`, functions and recursion. Numbers for
other targets will differ; no cross-target comparison is claimed.

---

## 2. What the optimiser does

The default pipeline is deterministic and is run to a fixed point, with
`ir.Verify` after every pass:

1. **constant folding** — pure built-in operations over known constants;
2. **local constant propagation** — `LOAD_LOCAL` becomes `CONST` when a forward
   must-analysis proves the slot holds one constant on every normal path;
3. **constant folding again** — folds expressions enabled by propagation;
4. **control-flow simplification** — constant branches become jumps, jumps are
   threaded through empty trampolines, and trivial single-predecessor blocks are
   merged when exception regions match;
5. **dead-code elimination** — unreachable blocks and unused `CONST`/`NOP`
   instructions are removed.

For `internal/optimizer/testdata/native_fold.py`, which exercises folding,
propagation, constant branches and unreachable statements, the IR shrinks from
134 instructions in 12 blocks to 73 instructions in 5 blocks. The smaller
`native_basics.py` fixture shrinks from 70 instructions in 6 blocks to 68
instructions in 5 blocks; most of that program's work is genuinely dynamic.

The optimiser deliberately does **not** fold or remove instructions that can
raise or observe Python behaviour:

- arithmetic that can raise (`/`, `%`, `//`, `**` with a negative exponent,
  shifts with negative counts, division by zero) is left to the runtime;
- integer constants are only materialised inside the 61-bit range the native
  runtime represents, so folding cannot turn a runtime overflow into a
  code-generation error;
- local loads are only replaced when the slot is provably bound, because an
  unbound load raises `UnboundLocalError`;
- unused loads and calls are retained because they can raise or have effects;
- exception handlers start with no known constants.

---

## 3. Compile time

Compile-to-IR measurements use `BenchmarkCompile` in
`internal/optimizer/bench_test.go`. They include source loading, lexing,
parsing, semantic analysis, lowering and (for the optimised variant) the IR
pipeline, but not `clang`.

```sh
go test ./internal/optimizer -run '^$' -bench '^BenchmarkCompile$' \
    -benchmem -benchtime=200x -count=5
```

Median of five runs (200 iterations each) on the recorded host:

| Program | Unoptimised | Optimised | Optimiser overhead |
|---------|------------:|----------:|-------------------:|
| `hello.py` | 3.71 µs/op | 10.33 µs/op | +6.62 µs/op (2.78×) |
| `native_basics.py` | 44.42 µs/op | 178.15 µs/op | +133.73 µs/op (4.01×) |
| `native_fold.py` | 91.67 µs/op | 477.47 µs/op | +385.80 µs/op (5.21×) |

Allocations (median run): `hello` 88 → 135 allocs/op; `native_basics` 664 → 1705
allocs/op; `native_fold` 1196 → 4368 allocs/op.

The host was shared with other builds during measurement; repeated runs vary by
roughly ±10%. The medians above are from one complete five-run set.

The overhead is absolute tens to hundreds of microseconds per file and is
dominated by repeated analysis-map construction and fixed-point rounds, not by
clang. It is small compared with a native build, but it is large relative to
frontend-only work on tiny programs. This is an honest cost of a
verifier-checked optimiser and a target for future work (analysis reuse and
pass-local invalidation), not a hidden claim of "free" optimisation.

A full native build adds clang assembly and linking:

```sh
go test ./internal/optimizer -run '^$' -bench '^BenchmarkNativeBuild$' \
    -benchmem -benchtime=5x -count=3
```

| Program | Median full build (optimised) |
|---------|------------------------------:|
| `hello.py` | 58.29 ms/op |

A shell-level check with the built CLI agrees:

```sh
for i in 1 2 3 4 5; do /usr/bin/time -p ./bin/scute build examples/hello.py -o /tmp/hello; done
```

Five warm runs produced real times of 0.05–0.06 s (median 0.05 s), including
process startup and filesystem effects.

---

## 4. Startup and execution

Execution measurements pre-build the executable before the timer starts, then
fork/exec it once per iteration. They therefore include operating-system process
startup, which dominates the tiny `hello` program.

```sh
go test ./internal/optimizer -run '^$' -bench '^BenchmarkNativeRun$' \
    -benchtime=1000x -count=3
```

| Program | Median wall time per run |
|---------|-------------------------:|
| `hello.py` | 1.76 ms |
| `native_basics.py` | 1.71 ms |

The near-identical values show that bootstrap startup is dominated by process
creation, not by program logic. There is no interpreter start-up cost because the
artifact is a native executable.

### Constant folding inside a loop

`internal/optimizer/testdata/native_bench.py` keeps the same observable result
while computing `2 + 3 * 4` on every one of 500,000 loop iterations. Unoptimised
IR calls the runtime arithmetic helpers each time; optimised IR uses the folded
constant 14.

```sh
go test ./internal/optimizer -run '^$' -bench '^BenchmarkNativeRunFoldLoop$' \
    -benchtime=200x -count=3
```

| Variant | Median wall time per run |
|---------|-------------------------:|
| Optimised | 5.25 ms |
| Unoptimised | 7.48 ms |

That is 2.23 ms less per run (29.8%). Subtracting the measured ~1.7 ms process
startup leaves roughly 3.54 ms versus 5.77 ms of actual execution, about 38.6%
less execution time. The improvement comes from removing runtime calls in the
loop body; there is no claim that folding helps programs whose expressions are
already dynamic.

The `hello` and `native_basics` fixtures do not change measurably: their work is
I/O and dynamic control flow, and the optimiser's effect on them is structural
(fewer blocks and instructions), not a runtime speed-up.

---

## 5. Reproduction and scope

Reproduce the numbers with the commands above on a `darwin/arm64` host with Go
and Apple clang installed. Benchmark output includes the Go version, `GOOS`,
`GOARCH`, CPU and package name.

Not measured or not implemented yet:

- **Loop rotation, local/temporary elimination, inlining and inline caches**:
  deferred. Attribute and subscript lookup need a runtime object model that
  Phase 7 has not landed.
- **Arbitrary-precision integer folding**: the IR can carry a `big.Int`, but the
  native runtime cannot represent values outside the 61-bit payload range, so
  the pass stays inside that range. This will broaden with Phase 7 numeric
  semantics.
- **Full string literal decoding**: folding handles already-decoded strings and
  plain quoted literals without escapes or prefixes; escaped, raw, bytes, triple
  quoted and adjacent literals await the dedicated literal-decoding pass.
- **Float division/modulo/power and mixed int/float folding**: these need exact
  Python exception and rounding rules and are left to the runtime.
- **CI thresholds**: the measurements are informational. No performance number
  is asserted as a CI gate yet.

Correctness evidence for the optimiser is in `internal/optimizer`:
per-pass unit tests (including must-not-fire cases), fixed-point and determinism
tests, `ir.Verify` after every pass, and
`TestOptimizedAndUnoptimizedNativeAgree`, which runs optimised and unoptimised
native builds of the supported fixtures and compares stdout, stderr and exit
status.
