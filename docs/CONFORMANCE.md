# Conformance

Scute is measured against CPython 3.12, not described as compatible in the
abstract. This document explains what the harness measures, what the generated
report contains, and what may **not** be concluded from it.

A skipped fixture is not a pass. A passing fixture subset is not a compatibility
percentage.

---

## 1. What is measured

The execution conformance harness lives in `tests/conformance/`:

| Test | Purpose |
|------|---------|
| `TestFixturesMatchCPythonGoldens` | Checks that each fixture is valid Python and that its `.out` golden is byte-exact CPython stdout |
| `TestScuteMatchesCPython` | Compiles and runs each fixture with Scute and compares stdout, stderr and exit status with CPython |

Both run against `tests/fixtures/**.py`. The fixtures are small programs grouped
by area (`exceptions/`, `iterators/`, `semantics/`). At the time of writing the
native backend executes `semantics/native_basics.py`; the remaining fixtures are
skipped with an explicit `native: ... not supported yet` diagnostic. The report
is the authoritative record of exactly which fixtures ran, skipped or failed for
a given commit.

The following suites are **outside** the conformance report's scope because they
are not execution fixtures:

- the lexer differential suite against CPython `tokenize`;
- the parser differential suite and the CPython acceptance corpus;
- the semantic-analysis differential suite;
- standard-library parsing/lowering scans;
- unit, golden and integration tests.

The real-world corpus in `tests/corpus/` has its own runner and deterministic
report (`scripts/corpus-report.sh`); see §3.

They run in CI as part of `go test ./...` and may be added to future reports, but
the report must never imply that their results are execution results.

### What Scute's output comparison covers

For a fixture that the backend supports, the harness requires:

- identical stdout after normalising CRLF to LF;
- identical stderr;
- identical exit status.

Traceback formatting is not compared yet: the fixture format requires programs
to exit 0 with empty stderr. That limitation is deliberate and is tracked in the
roadmap.

---

## 2. Running the harness

```sh
SCUTE_PYTHON=python3.12 go test ./tests/conformance/...
```

- `SCUTE_PYTHON` selects the interpreter. An explicitly set interpreter that is
  missing or older than 3.12 is a hard failure, not a skip.
- When `SCUTE_PYTHON` is unset, the harness tries `python3` and skips cleanly if
  it is unavailable.
- Goldens are canonical for CPython 3.12. Regenerate them deliberately with
  `-update`; the harness refuses `-update` in CI and with a non-3.12 interpreter.
- Running the native differential requires `clang`. `scute check` and the
  frontend tests do not.

### Regenerating goldens

```sh
SCUTE_PYTHON=python3.12 go test ./tests/conformance \
  -run TestFixturesMatchCPythonGoldens -update
```

Review the diff before committing. A golden change means Python's behaviour or
the fixture changed; it is never a mechanical update.

---

## 3. The reproducible report

```sh
scripts/conformance-report.sh -out conformance-report.md
```

The script runs the two harness tests with `go test -json`, parses the machine
readable events, and writes Markdown containing:

- environment metadata (commit, Go version, CPython version, host, clang);
- pass/fail/skip/not-run counts per suite and per feature area;
- a "Results by work package" table sourced from the checked-in
  `scripts/conformance-report/packages.go` manifest, with `no fixtures` rows
  called out as gaps rather than evidence of support;
- a per-fixture status table;
- the diagnostic for every skipped or failing fixture;
- the command needed to reproduce the run.

Every fixture must be mapped to at least one Phase 7 work package in the
manifest; an unmapped fixture fails report validation instead of disappearing
from the package table. Shared fixtures are listed explicitly for the packages
that legitimately depend on them.

The report intentionally contains **no timestamps or elapsed times**, so two
runs of the same commit with the same toolchains produce the same file. It does
not compute a compatibility percentage.

Exit status:

| Status | Meaning |
|--------|---------|
| 0 | Harness completed and every fixture produced a pass or skip result with no failures |
| 1 | A fixture failed, a fixture produced no result, or the harness itself did not complete |

Skips alone do not fail the report. A report where every native fixture is
skipped says so explicitly and contains no evidence of execution compatibility.

The report tool is `scripts/conformance-report`; the shell entry point exists so
the command works from any directory and is easy to wire into CI.

### Corpus report

The 20-program real-world corpus has a separate deterministic report:

```sh
SCUTE_PYTHON=python3.12 scripts/corpus-report.sh -out corpus-report.md
```

It runs `TestRealWorldCorpus` with `go test -json` and writes environment
metadata, summary counts, per-category and per-program outcomes, reasons for
expected failures, and captured failure output. Exact CPython matches are kept
separate from documented boundary/defect expected failures, which are never
counted as passes. It exits 1 on unexpected failures, missing results or a
harness error.

### Local publishing

Generate both reports into a local directory:

```sh
SCUTE_PYTHON=python3.12 scripts/publish-reports.sh -out reports
```

This writes `reports/conformance-report.md` and `reports/corpus-report.md`.
Both are deterministic for a given commit and toolchain and are deliberately not
committed; regenerate them on demand for the commit under test. The README's
"Published reports" section links the checked-in Phase 7 report
(`docs/PHASE7_REPORT.md`) and the CI workflow.

### CI

The `conformance report (informational)` job in
[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) pins CPython 3.12 and a
current `clang`, runs the script, writes the report to the job summary, and
uploads it as the `conformance-report` artifact (30-day retention). The job is
still informational while the native backend skips most fixtures; making it a
blocking gate is a roadmap decision that requires broader coverage, not a
workflow tweak.

Download the artifact from the Actions run for the commit you care about. No
generated report is committed to the repository, because a static report in the
tree would go stale and would be mistaken for a current measurement.

CI follow-up (workflow owned by the lead): the corpus report is currently local
only. Once the corpus is broader, the conformance job can call
`scripts/publish-reports.sh`, write both reports to the job summary and upload
the corpus report as a second artifact alongside `conformance-report`.

---

## 4. Current status and honest limitations

- The fixture corpus is a **bootstrap subset**, not a real-world corpus. It
  exercises the minimal native subset and records explicit refusals for the
  rest. Phase 7 and Phase 9 extend it.
- The native backend currently supports the constructs in
  `semantics/native_basics.py`, `semantics/native_floats.py` and the
  `semantics/native_*` container fixtures: integers, floats, booleans, `None`,
  strings, lists, tuples, dicts, sets, `range`, `for` loops, unpacking, slicing,
  slice assignment, sequence ordering, dict union, comprehensions, f-strings,
  string operations, conversion builtins,
  `list`/`tuple`/`sorted`/`sum`/`min`/`max`/`enumerate`/`zip`/`reversed`/`abs`/
  `all`/`any`, `len`, membership, multiple-argument `print`, direct built-in
  methods, keyword/default/`*args`/`**kwargs` binding for direct calls,
  arithmetic and comparisons, assignment, `if`/`while`, and functions with
  `return`. As of the last run, 31 fixtures pass and 11 are skipped.
- Classes, exceptions, generators, imports, `match`, `with`, descriptors,
  non-empty f-string format specs, `%` formatting, star-expanded call arguments,
  indirect calls with complex signatures and big integers are unsupported and
  fail explicitly.
  The report lists the diagnostic for each skipped fixture. Sets iterate in
  insertion order rather than CPython hash order; fixtures avoid order-sensitive
  set output.
- A fixture is skipped only when stderr carries an explicit `native:` backend
  diagnostic. A Python runtime error that happens to contain the word
  "unsupported" is a failure, not a skip.
- Platform coverage is uneven: macOS/arm64 is the validated target,
  macOS/amd64 runs under Rosetta, Linux runtimes are executed in containers, and
  Windows PE execution is **not** validated. A conformance report from one
  platform does not prove another.
- A green report means "no fixture regressed", not "Scute is Python-compatible".

When the corpus grows, keep these rules:

1. Add the fixture and its golden together.
2. Report skips honestly; never mark an unsupported construct as passing.
3. Do not quote pass counts without linking the report they came from.
4. Update `docs/LANGUAGE_SUPPORT.md` only from measured results.
