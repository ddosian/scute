# Benchmarks

Committed benchmark snapshots live in `snapshots/`. They are evidence recorded
deliberately from a documented command, not files that CI rewrites.

## Baseline

`snapshots/baseline.json` is the schema-version-1 baseline for Phase 9,
measured on 2026-12-14 on macOS/arm64 (Apple M4), Go go1.27.4, at base commit
`69c9524`:

```sh
scripts/bench-snapshot.sh record \
  -out benchmarks/snapshots/baseline.json \
  -benchtime 200ms -count 3 -date 2026-12-14 -commit 69c9524
```

The snapshot records the measured median of three samples per benchmark for the
packages `./internal/optimizer`, `./internal/native`, `./internal/lexer` and
`./internal/source`. Numbers are host- and toolchain-dependent and are not a
compatibility claim.

Raw `go test -bench` output (`latest.txt`) and rendered Markdown reports are
local scratch files and are not committed. See
[docs/PERFORMANCE_TRACKING.md](../docs/PERFORMANCE_TRACKING.md) for the schema,
recording workflow, comparison thresholds and policy.
