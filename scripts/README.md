# Scripts

Maintenance commands that are more than a one-liner live here. Every script must
be safe to re-run, must fail loudly, and must not hide a failure. The primary
build and test entry points remain Makefile targets (`make build`, `make test`,
`make check`); scripts must not duplicate them.

All shell scripts are POSIX `sh` (no bash-only features) and are syntax-checked
in CI with `sh -n`.

---

## `conformance-report.sh`

Runs the CPython differential fixture harness and writes a deterministic
Markdown report.

```sh
scripts/conformance-report.sh -out conformance-report.md
scripts/conformance-report.sh -python python3.12
```

- Requires Go 1.24+, CPython 3.12+ (`SCUTE_PYTHON`, default `python3`) and
  `clang` for the native fixtures.
- Reports pass/fail/skip/not-run counts and per-fixture status. It does not
  compute a compatibility percentage and never counts a skip as a pass.
- Output omits timestamps so repeat runs of the same commit are identical.
- Exits 1 when a fixture fails, a fixture reports no result, or the harness does
  not complete; skips alone do not fail the report.
- Implementation: `scripts/conformance-report/main.go` (`go run`). See
  [docs/CONFORMANCE.md](../docs/CONFORMANCE.md).

CI runs this script and uploads the report as the `conformance-report` artifact.

## `check-support-claims.sh`

Audits the Native backend status table in `docs/LANGUAGE_SUPPORT.md` so every
`Tested` or `Fully supported` row cites evidence that exists in the repository.

```sh
scripts/check-support-claims.sh
scripts/check-support-claims.sh -doc docs/LANGUAGE_SUPPORT.md
```

- Parses the Markdown table deterministically, including escaped pipes and
  variable column widths.
- Evidence cells list comma-separated, backticked repository-relative paths,
  globs (which must match at least one regular file), or `*_test.go::TestName`
  references naming an existing `Test...`/`Fuzz...` function.
- Missing or malformed evidence, unknown statuses, missing paths and missing
  test functions exit 1 with line-specific diagnostics.
- Implementation: `scripts/support-audit/main.go` (`go run`). See the
  "Support-claim audit" section of
  [docs/LANGUAGE_SUPPORT.md](../docs/LANGUAGE_SUPPORT.md).

CI runs this script.

## `bench-report.sh`

Renders existing Go benchmark output as a Markdown table.

```sh
scripts/bench-report.sh -in benchmarks/latest.txt -out benchmarks/report.md
scripts/bench-report.sh -in - < benchmarks/latest.txt
```

- Consumes output from `go test -run '^$' -bench . -benchmem ./...`; it never
  runs a benchmark or estimates a number.
- Missing input is reported explicitly and exits 0: absence of data is a fact,
  not a failure.
- Records are copied verbatim (`ns/op`, `B/op`, `allocs/op`) and sorted by name.
- See [docs/PERFORMANCE_TRACKING.md](../docs/PERFORMANCE_TRACKING.md).

## `bench-snapshot.sh`

Records and compares versioned JSON benchmark snapshots.

```sh
scripts/bench-snapshot.sh record \
  -out benchmarks/snapshots/baseline.json -benchtime 200ms -count 3
scripts/bench-snapshot.sh compare \
  -base benchmarks/snapshots/baseline.json \
  -new benchmarks/snapshots/candidate.json
```

- `record` runs the existing Go benchmarks with `-benchmem` (or parses captured
  output with `-from`) and writes schema-version-1 JSON with commit, date, Go
  version, OS/arch, CPU, command and median ns/B/allocs metrics.
- `compare` renders a deterministic Markdown regression table. Thresholds
  (default 10%) are informational; pass `-fail-on-regression` to gate.
- Implementation: `scripts/bench-snapshot/main.go` (`go run`). See
  [docs/PERFORMANCE_TRACKING.md](../docs/PERFORMANCE_TRACKING.md).

## `corpus-report.sh`

Runs the real-world corpus test and writes a deterministic Markdown report.

```sh
SCUTE_PYTHON=python3.12 scripts/corpus-report.sh -out reports/corpus-report.md
```

- Reports exact CPython matches separately from documented boundary/defect
  expected failures and unexpected failures; expected failures are not passes.
- Requires Go 1.24+, CPython 3.12+ and clang. Output omits timestamps.
- Exits 1 on unexpected failures, missing results or a harness error.
- Implementation: `scripts/corpus-report/main.go` (`go run`). See
  [docs/CONFORMANCE.md](../docs/CONFORMANCE.md) and
  [docs/PHASE7_REPORT.md](../docs/PHASE7_REPORT.md).

## `publish-reports.sh`

Generates the conformance and corpus reports together for local inspection.

```sh
SCUTE_PYTHON=python3.12 scripts/publish-reports.sh -out reports
```

- Writes `reports/conformance-report.md` and `reports/corpus-report.md`.
- Generated reports are not committed; regenerate them on demand for the commit
  under test. Requires Go 1.24+, CPython 3.12+ and clang.
- See [docs/CONFORMANCE.md](../docs/CONFORMANCE.md).

## `release-build.sh`

Builds reproducible release binaries, checksums and metadata for the documented
platform matrix.

```sh
scripts/release-build.sh 0.1.0 dist
(cd dist && sha256sum -c SHA256SUMS)
```

- Pins version, commit and build date (commit timestamp), uses `-trimpath`,
  `-buildvcs=false` and `CGO_ENABLED=0`, and writes `SHA256SUMS` plus
  `RELEASE.txt`.
- Building twice into different directories must produce identical checksums;
  the release workflow enforces this before publishing.
- Builds all six supported target artifacts, including `windows/amd64` and
  `windows/arm64`; the release workflow smoke-tests each artifact on a matching
  native runner before publishing.
- See [docs/RELEASES.md](../docs/RELEASES.md) for the release procedure.

---

## Conventions

- Fail loudly: no `|| true`, no swallowed errors, no silent fallbacks.
- Be deterministic: sort output; never depend on map or glob order.
- Never invent data. A missing measurement or report is reported as missing.
- Use `mktemp` for scratch files and clean them up with `trap`.
- Document a new script here before CI uses it.
