# Changelog

All notable changes to Scute are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/) with the pre-1.0 caveat described in
[docs/RELEASES.md](docs/RELEASES.md).

**No tagged release has been published yet.** Everything below is unreleased.

## [Unreleased]

### Added

- Built-in methods on lists (`append`, `extend`, `insert`, `pop`, `remove`,
  `index`, `count`, `reverse`, `clear`, `copy`), dicts (`get`, `keys`, `values`,
  `items`, `pop`, `update`, `clear`, `copy`), sets (`add`, `discard`, `remove`,
  `clear`, `copy`) and strings (`upper`, `lower`, `strip`, `split`, `join`,
  `startswith`, `endswith`, `replace`, `find`, `count`), bound statically for
  direct calls. List growth now leaves a superseded header so aliases see the
  same logical list (ADR-0009). Dict views are eager lists and case mapping is
  ASCII-only.
- Native `list`, `tuple`, `sorted`, `sum`, `min`, `max`, `enumerate`, `zip`,
  `reversed`, `abs`, `all` and `any` builtins. `enumerate`, `zip` and `reversed`
  return eager lists rather than CPython iterator/view objects; `sorted` is
  stable but has no `key`/`reverse` yet.
- Native keyword/default argument binding for direct calls: keyword calls,
  positional and keyword-only defaults, `*args` tuples, `**kwargs` dicts and the
  combined parameter layout. Defaults are evaluated once at definition time and
  keep identity. Star-expanded calls remain explicit errors.
- Native string operations (concatenation, repetition, comparison, substring
  membership), f-strings with interpolation, PEP 701 nesting and
  `!s`/`!r`/`!a` conversions, and `str`/`repr`/`bool`/`int`/`float` conversion
  builtins. Non-empty format specs are refused explicitly.
- Native dictionaries and sets: insertion-ordered dicts with get/set/delete,
  key membership, iteration, equality, comprehensions and `dict()`; sets with
  membership, equality, `|`/`&`/`-`/`^`, iteration, comprehensions and `set()`.
  Dict/set storage uses the same fixed arena and linear lookup. Sets iterate in
  insertion order, a documented divergence from CPython hash order.
- Native list and tuple values, `range`, `for`/`break`/`continue` with loop
  `else`, sequence unpacking (exact and starred), string indexing by code point,
  list/tuple/string slicing, list comprehensions, `len`, container
  membership/equality, container concatenation/repetition and multiple-argument
  `print`. Container storage is a fixed 32 MiB bump arena emitted as
  target-independent LLVM IR; CPython-verified differential fixtures cover the
  milestone.
- Deterministic conformance report tool (`scripts/conformance-report.sh` and
  `scripts/conformance-report`) that runs the CPython differential fixture
  harness, records per-fixture pass/fail/skip status, and refuses to count skips
  as passes. CI publishes the report as an artifact and job summary.
- Tag-driven release workflow, reproducible release build script
  (`scripts/release-build.sh`), SHA-256 checksums, embedded version metadata and
  a documented platform matrix. Windows artifacts are marked build-only because
  PE execution is not validated.
- Issue forms for bug reports and feature requests, a pull request template with
  author and reviewer checklists, and a release checklist in
  `docs/RELEASES.md`.
- Performance tracking scaffolding (`scripts/bench-report.sh`,
  `docs/PERFORMANCE_TRACKING.md`) that renders existing Go benchmark output and
  reports the absence of data rather than inventing measurements.
- `docs/CONFORMANCE.md` describing what the differential harness measures, how
  to reproduce a report, and its limitations.
- CI shell-script syntax check.

### Changed

- `README.md` and the Phase 9 section of `ROADMAP.md` now describe the
  production-readiness scaffolding accurately: Phase 9 remains in progress and
  blocked on Phases 7 and 8, and no Windows support claim is made.

### Known limitations at this point

- The native backend executes only the bootstrap subset; most differential
  fixtures are skipped with explicit unsupported diagnostics.
- No release has been built, published or verified end to end.
- Windows PE linking and execution remain unvalidated.
- There is no benchmark suite or historical performance baseline (Phase 8).
- Release checksums are not signed.

## Pre-release history

Scute was developed without tagged releases. The repository history covers the
foundation, lexer, parser, semantic analysis, typed CFG IR and the native
LLVM/assembly backend. The earlier bytecode virtual machine, `.scbc` format and
Go runtime were removed when the native target was adopted; they are not part of
the product and are not listed as compatibility features.
