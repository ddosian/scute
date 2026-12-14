# Real-world corpus

A curated set of small but genuine Python programs, used to measure Scute on
tasks rather than on isolated language features. Every program is original
code written for this repository; there is no third-party source here, so no
attribution or licence notice is required.

The corpus complements the differential fixtures in `tests/fixtures/`:

- fixtures isolate one feature family;
- corpus programs combine features the way a real script does.

## Layout

```text
tests/corpus/
  manifest.json          program list, categories and pinned failures
  corpus_test.go         the runner: CPython vs Scute
  manifest_test.go       manifest validation
  manifest_cases_test.go validation unit tests
  programs/<name>/main.py
```

Every program is a directory with `main.py` as its entry point. A multi-file
program also contains its package modules; `multi_file` in the manifest makes
that explicit and is validated against the files on disk.

## Running

```sh
SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestRealWorldCorpus -v -count=1
```

The runner builds `scute` once, executes each `main.py` with CPython and with
`scute run`, and compares stdout, stderr and exit status. CPython runs with
`PYTHONHASHSEED=0`, `PYTHONDONTWRITEBYTECODE=1` and UTF-8 I/O so results are
deterministic. No program depends on the wall clock, filesystem state or map
iteration order.

The manifest and its validation run without Python or clang:

```sh
go test ./tests/corpus -run TestCorpusManifest -count=1
```

Set `SCUTE_CLANG` to choose the compiler; otherwise `clang` must be on `PATH`.
The execution test skips cleanly when CPython >= 3.12 or clang is unavailable.

## Statuses

Each program is one of:

- **pass** — Scute matches CPython exactly (stdout, stderr, exit status).
- **expected failure (boundary)** — a documented unsupported construct. The
  manifest pins the exit status and the explicit diagnostic text. This is not a
  pass and is reported separately.
- **expected failure (defect)** — a real disagreement that the corpus exposed
  in Scute itself. The manifest pins the observed symptom so a fix makes the
  expectation *stale* and fails the test instead of silently reclassifying it.
  Defects are recorded in `docs/PHASE7_REPORT.md`; they must be fixed before
  Phase 7 can be called complete.
- **unexpected failure** — a mismatch with no manifest entry. This fails the
  test and must be fixed or documented deliberately.

A stale expectation (Scute now matches CPython, or no longer shows the pinned
symptom) also fails the test. Expectations are never regenerated automatically.

## Adding a program

1. Create `programs/<name>/main.py`; add package modules only if the program is
   genuinely multi-file.
2. Add a manifest entry with a category and, only when necessary, an explicit
   expected failure with a reason and pinned diagnostic.
3. Run the corpus and the manifest test. Keep output deterministic and
   independent of set iteration order (sets in Scute iterate in insertion order,
   not CPython hash order).
4. Record any new boundary or defect in `docs/PHASE7_REPORT.md`.
