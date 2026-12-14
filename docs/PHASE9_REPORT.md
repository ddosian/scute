# Phase 9 close-out report

**Status: Phase 9 is Complete.** This report records the production-readiness
evidence at the end of Phase 9: conformance and real-world corpus measurements,
the automated support-claim audit, cross-platform verification, reproducible
release artifacts and clean-checkout bootstrap. It is a measured statement about
this repository and these suites, not a claim of Python-wide compatibility. See
[CONFORMANCE.md](CONFORMANCE.md), [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md),
[COMPATIBILITY.md](COMPATIBILITY.md), [RELEASES.md](RELEASES.md) and
[STDLIB.md](STDLIB.md) for the feature and platform contracts.

- Measurement date: 14 December 2026.
- Host: macOS/arm64.
- Reference interpreter: CPython 3.12.16
  (`SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12`).
- Toolchain: Go 1.27.4, Apple clang 21.0.0, LLVM lld.
- Conformance: **77/77 differential fixtures pass, 0 skips**.
- Real-world corpus: **50 programs — 46 exact CPython matches, 4 documented
  boundaries, 0 defects, 0 unexpected failures, 0 skips**.
- Support-claim audit: **46 table rows, 45 supported claims, 0 problems**.
- Release build: **6/6 target artifacts**, two builds produced identical
  `SHA256SUMS` and `RELEASE.txt`.

---

## 1. Differential conformance

The execution harness in `tests/conformance/` compares `scute run` against
CPython 3.12 on stdout, stderr and exit status for every fixture in
`tests/fixtures/`. All 77 fixtures pass with no skips; see
[PHASE7_REPORT.md](PHASE7_REPORT.md) for the per-package map and the harness
contract. Reproduce:

```sh
SCUTE_PYTHON=python3.12 go test -count=1 ./tests/conformance/...
```

The deterministic report tools (`scripts/conformance-report.sh` and
`scripts/corpus-report.sh`) remain the authoritative per-fixture and
per-program outputs for a commit; generated snapshots are not committed.

---

## 2. Real-world corpus

`tests/corpus/` contains 50 original deterministic programs, each run under
CPython and Scute with `PYTHONHASHSEED=0`. An expected failure pins a documented
boundary's exit status and diagnostic; a stale expectation fails the suite.
The runner summary for this commit is:

```text
corpus summary: total=50 pass=46 expected-failure=4 (boundary=4 defect=0) unexpected-failure=0 skipped=0
```

### Coverage

| Area | Programs |
|------|---------:|
| Text processing and parsing | 6 |
| Data structures and algorithms | 7 |
| Classes, inheritance, descriptors, metaclasses and operators | 6 |
| Exceptions, generators, decorators, comprehensions, `match` and string methods | 10 |
| Numeric and big-integer math | 2 |
| Standard library (`json`, `re`, `pathlib`, `dataclasses`, `collections`, `itertools`, `functools`) | 7 |
| Multi-file packages and relative imports | 3 |
| Async coroutines, async generators and async context managers | 2 |
| String/container regression cases | 3 |
| Documented boundaries | 4 |
| **Total** | **50** |

The 30 programs added for Phase 9 cover realistic combinations of these
features: Markdown/INI parsing, word-level diffing, a binary heap, maze BFS, an
RPN calculator, a slots BST, cooperative diamond `super()`, descriptor
validation, exact rational operators, a metaclass registry, bounded resource
pools, exception groups, lazy generator streams and tree traversal, stacked and
parameterized decorators, nested comprehensions, a recursive-descent expression
parser/evaluator, modular exponentiation and RSA toy round-trips, statistics
with fixed `.Nf` formatting, JSON/regex/pathlib/`dataclasses` workflows,
event aggregation with `Counter`/`defaultdict`/`deque`/`itertools`, two
multi-file packages, async task batching and a string codec. The four original
`defect_*` programs remain as regression coverage.

### Known boundary failures

The four expected failures are documented unsupported constructs, not defects:

| Program | Pinned diagnostic |
|---------|-------------------|
| `boundary_format_spec` | f-string format specs other than `.[0-9]f` |
| `boundary_int_base` | `int(s, base)` |
| `boundary_percent_format` | `%` string formatting |
| `boundary_file_io` | `open()` / file I/O |

No corpus program exposes an unexpected failure or a new defect.

### Reproduce

```sh
SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestCorpusManifest -count=1
SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestRealWorldCorpus -v -count=1
SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestCorpusOptimizedAndUnoptimizedAgree -count=1
```

---

## 3. Support-claim audit

`scripts/check-support-claims.sh` runs `scripts/support-audit`, which parses the
native backend status table in [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md). Every
row marked `Tested`/`Fully supported` must carry backticked evidence references
resolved from the repository root: fixture paths, test files, or
`*_test.go::TestName` function references. Missing files, missing test
functions, invalid statuses and unsupported rows without evidence fail the
audit. CI runs it on every change.

```text
support-audit: 46 rows checked, 45 supported claims, 0 problems
```

---

## 4. Platforms and release artifacts

The CI test matrix exercises all six supported host targets natively:

| Target | CI runner | Verified local evidence |
|--------|-----------|-------------------------|
| `darwin/arm64` | `macos-latest` | Host artifact `version`, `check`, `run` and compiled hello |
| `darwin/amd64` | `macos-15-intel` | Artifact `version` and `check` under Rosetta |
| `linux/arm64` | `ubuntu-24.04-arm` | Artifact `version`/`check` and cross-compiled hello in an arm64 container |
| `linux/amd64` | `ubuntu-latest` | Artifact `version`/`check` and cross-compiled hello in an amd64 container |
| `windows/amd64` | `windows-latest` | Artifact `version`/`check` and cross-compiled hello under Wine |
| `windows/arm64` | `windows-11-arm` | PE header/machine validation locally; execution runs on the `windows-11-arm` CI runner |

`scripts/release-build.sh 0.1.0 <out>` built all six artifacts with pinned
version/commit/build-date metadata. Two independent builds produced identical
`SHA256SUMS` and `RELEASE.txt`, and every checksum verified. The release
workflow repeats the two-build comparison and its `smoke` job runs each
artifact's `version`, `check examples/hello.py` and `run examples/hello.py` on
the matching native runner before publishing. No tagged release has been
published yet; the first tag remains a release-manager action, and checksums are
unsigned.

`internal/version` derives `Version`, `Commit` and `BuildDate` from Go build
info/VCS metadata when link-time `-X` values are absent, so a future tagged
`go install` carries metadata while local development builds keep the
`0.0.0-dev` defaults.

---

## 5. Clean checkout

An isolated copy of the repository (without `.git`, `bin/` or build caches) was
tested with a minimal environment using only the documented commands:

```sh
make build
./bin/scute version
./bin/scute check examples/hello.py
make check
```

All passed. CI's `bootstrap` job repeats these commands on a fresh checkout.

---

## 6. Deliberate limits and remaining follow-ups

Phase 9 closes the production-readiness criteria for the measured scope. These
items remain deliberately outside or beyond it:

- **Unsupported language and library surface** — recorded in
  [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md), [COMPATIBILITY.md](COMPATIBILITY.md)
  and [STDLIB.md](STDLIB.md); unsupported constructs fail explicitly.
- **Runtime memory management and concurrency** — the assembly runtime does not
  reclaim memory, and there is no scheduler, event loop, threading or file I/O.
- **First tagged release** — the workflow and artifacts are reproducible and
  smoke-tested on all six runners when run, but no tag has been pushed and
  checksums are not signed.
- **Six-runner CI/release execution** — local verification covered macOS,
  Linux containers and Windows/amd64 under Wine; Windows/arm64 execution and
  the complete GitHub Actions matrix are exercised by the configured CI and
  release workflows.
