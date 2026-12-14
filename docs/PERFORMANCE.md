# Performance

This document records measured compile-time, startup and execution costs for the
current Scute toolchain, and the effect of the Phase 8 IR optimiser. It is a
snapshot, not a promise: the numbers below are reproducible on the recorded
machine with the commands shown, and they will move as the native backend and
runtime grow.

The optimiser is semantics-preserving and reads only verified IR; it does not
depend on a backend API. It folds arbitrary-precision integers up to the
runtime's 65536-bit bound, complete string literals and exact float/mixed
operations. It is enabled by default in `compiler.Driver`;
`compiler.Options.DisableOptimization` exists so the same program can be
compiled unoptimised for differential testing, and
`compiler.Options.OptimizerTrace` records deterministic per-pass dumps. The IR
contract it preserves is documented in [IR.md](IR.md).

---

## 1. Environment

| Item | Value |
|------|-------|
| Date | 2026-12-14 |
| Commit | `38f96ec` (Phase 8 wave 1: equivalence, folding, analysis reuse, local elimination) |
| Host | macOS 27.0.1 (26A434), Apple M4, arm64 |
| Go | go1.27.4 darwin/arm64 |
| clang | Apple clang 21.0.0 (clang-2100.4.1.1), target arm64-apple-darwin27.0.0 |
| Native target | `darwin_arm64` assembly runtime |
| Programs | `examples/hello.py`, `tests/fixtures/semantics/native_basics.py`, `internal/optimizer/testdata/native_fold.py`, `internal/optimizer/testdata/native_fold_extended.py`, `internal/optimizer/testdata/native_bench.py` |

The programs exercise the native subset: integers, booleans, strings, `None`,
`print`, comparisons, `if`/`while`, functions and recursion. Numbers for other
targets will differ; no cross-target comparison is claimed.

---

## 2. What the optimiser does

The default pipeline is deterministic and is run to a fixed point, with
`ir.Verify` after every pass. One analysis cache per optimisation run is shared
across passes and invalidated explicitly after mutations:

1. **constant folding** — pure built-in operations over known constants,
   including big integers within the runtime cap, complete string literals and
   exact float/mixed arithmetic;
2. **local constant propagation** — `LOAD_LOCAL` becomes `CONST` when a forward
   must-analysis proves the slot holds one constant on every normal path;
3. **constant folding again** — folds expressions enabled by propagation;
4. **local elimination** — liveness-based removal of dead local stores with
   non-raising right-hand sides and forwarding/removal of redundant local loads;
5. **control-flow simplification** — constant branches become jumps, jumps are
   threaded through empty trampolines, and trivial single-predecessor blocks are
   merged when exception regions match;
6. **dead-code elimination** — unreachable blocks and unused `CONST`/`NOP`
   instructions are removed.

Measured IR instruction/block counts:

| Program | Unoptimised | Optimised |
|---------|------------:|----------:|
| `native_fold.py` | 134 instr / 12 blocks | 61 instr / 5 blocks |
| `native_fold_extended.py` | 297 instr / 1 block | 156 instr / 1 block |
| `native_basics.py` | 70 instr / 6 blocks | 68 instr / 5 blocks |
| `hello.py` | 5 instr / 1 block | 4 instr / 1 block |

The optimiser deliberately does **not** fold or remove instructions that can
raise or observe Python behaviour:

- raising operations (zero divisors, negative shifts, overflowing conversions,
  unsupported non-integral float exponents, subnormal float floor/mod, power
  overflow and results beyond the 65536-bit cap) are left to the runtime;
- big integers and shifts are folded only within the runtime's exact bounds;
- local loads are only replaced when the slot is provably bound, because an
  unbound load raises `UnboundLocalError`;
- cells/free variables, globals, attributes, items, deletions and stores whose
  RHS may raise are retained;
- exception handlers start with no known constants and handler edges are
  included in liveness.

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

Median of three runs (200 iterations each) on the recorded host:

| Program | Unoptimised | Optimised | Optimiser overhead |
|---------|------------:|----------:|-------------------:|
| `hello.py` | 4.28 µs/op | 12.35 µs/op | +8.07 µs/op (2.88×) |
| `native_basics.py` | 44.85 µs/op | 199.07 µs/op | +154.22 µs/op (4.44×) |
| `native_fold.py` | 85.51 µs/op | 436.83 µs/op | +351.32 µs/op (5.11×) |

Allocations (median run): `hello` 105 → 180 allocs/op; `native_basics` 681 →
1960 allocs/op; `native_fold` 1213 → 4331 allocs/op.

The host was shared with other builds during measurement; repeated runs vary by
roughly ±10%. The overhead is absolute hundreds of microseconds per file and is
dominated by fixed-point rounds and IR verification, not by clang. Analysis
reuse removed repeated map construction across passes, but the verifier
`ir.Verify` after every pass remains the main cost. This is an honest cost of a
verifier-checked optimiser and a target for future work (skipping redundant
verification after no-change passes), not a hidden claim of "free"
optimisation.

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
    -benchtime=100x -count=3
```

| Program | Median wall time per run |
|---------|-------------------------:|
| `hello.py` | 2.00 ms |
| `native_basics.py` | 2.03 ms |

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
    -benchtime=100x -count=3
```

| Variant | Median wall time per run |
|---------|-------------------------:|
| Optimised | 21.95 ms |
| Unoptimised | 33.45 ms |

That is 11.5 ms less per run (34.4%). Subtracting the measured ~2.0 ms process
startup leaves roughly 19.95 ms versus 31.45 ms of actual execution, about 36.6%
less execution time. The improvement comes from removing runtime calls and the
dead local stores that kept the constant live in the loop body; there is no
claim that folding helps programs whose expressions are already dynamic.

The `hello` and `native_basics` fixtures do not change measurably: their work is
I/O and dynamic control flow, and the optimiser's effect on them is structural
(fewer blocks and instructions), not a runtime speed-up.

---

## 5. Reproduction and scope

Reproduce the numbers with the commands above on a `darwin/arm64` host with Go
and Apple clang installed. Benchmark output includes the Go version, `GOOS`,
`GOARCH`, CPU and package name.

Not measured or not implemented yet:

- **Loop rotation, inlining and inline caches**: deferred to the next Phase 8
  wave. Attribute and subscript inline caches need a runtime object-model
  invalidation contract.
- **Selective inlining and corpus-wide optimiser fuzzing**: not started.
- **String multiply/modulo/membership and non-finite float folding**: retained
  at the runtime; only exact non-raising cases are folded.
- **CI thresholds**: the measurements are informational. No performance number
  is asserted as a CI gate yet.

Correctness evidence for the optimiser is in `internal/optimizer`:
per-pass unit tests (including must-not-fire cases), fixed-point and determinism
tests, `ir.Verify` after every pass, trace tests, and
`TestOptimizedAndUnoptimizedNativeAgree`, which runs optimised and unoptimised
native builds of all 77 differential fixtures plus the folding probes and the
hello example. The real-world corpus is covered by
`TestCorpusOptimizedAndUnoptimizedAgree` in `tests/corpus`.
