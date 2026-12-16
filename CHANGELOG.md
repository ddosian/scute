# Changelog

All notable changes to Scute are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/) with the pre-1.0 caveat described in
[docs/RELEASES.md](docs/RELEASES.md).

**No tagged release has been published yet.** Everything below is unreleased.

## [Unreleased]

### Added

- Phase 11 imports and ecosystem compatibility completed: configurable search
  paths (`-I`/`--import-path`, `PYTHONPATH`, `Options.SearchPaths`), a mutable
  runtime `sys.path` snapshot, installed pure-Python modules/packages,
  multi-portion PEP 420 namespace packages with all portions in `__path__`,
  static `__all__`/star imports, `IMP006` extension-only and `IMP007`
  missing-`__all__` diagnostics, `sys.modules`, dynamic `__import__`/
  `importlib.import_module` over compiled and built-in modules, and
  `scute run FILE [ARG...]` argument forwarding. The pinned standard library
  expanded with file I/O (`open`, file objects, `print` `sep`/`end`/`file`/
  `flush`, `io.StringIO`/`BytesIO`), `os`/`os.path`/`os.stat_result`/
  `os.environ`, `sys` `argv`/streams/`path`/`modules`, `bytes`/`bytearray`
  with UTF-8/ASCII/Latin-1 codecs, expanded `math` (CPython 3.12 surface except
  `sumprod`, host libm for extended helpers), `time` `sleep`/nanosecond clocks,
  `json.dump`/`load`, filesystem `pathlib`, `abc`, `collections.abc`/
  `OrderedDict`, `enum`, `types`, `typing`, `datetime`, `csv`, and expanded
  `itertools`/`functools`/`re`. ADR-0015 is implemented as a compiler-declared
  target-C-ABI FFI layer (`_sdl2` over SDL2, `--library-path`/
  `SCUTE_LIBRARY_PATH` roots, typed wrappers/marshalling, eager symbol
  resolution, `native_pointer` handles, catchable `ImportError`s and explicit
  cross-target limits), and a Scute-native `pygame` compatibility subset covers
  Rect, Color, Surface, display, event, time, draw, BMP images, key/mouse
  constants and lifecycle APIs with explicit errors for `font`, `mixer`,
  non-BMP images and unsupported APIs. The corpus `boundary_file_io` program
  now matches CPython (50 programs: 47 exact matches, 3 documented boundaries);
  documentation adds `docs/PHASE11_REPORT.md` and updates `docs/STDLIB.md`,
  `docs/LANGUAGE_SUPPORT.md`, `docs/COMPATIBILITY.md`, `README.md`,
  `ROADMAP.md` and `AGENTS.md`. Tests cover compiler imports, CLI paths,
  native stdlib/file/OS/bytes/math/FFI/pygame runtimes, dynamic imports,
  integration smoke tests, an optional CPython-pygame differential test that
  skips when CPython pygame is absent, and the corpus/conformance suites; all
  Go test packages pass in the verified tree. No tagged release has been
  published.

- Phase 9 production readiness completed: the curated real-world corpus grew
  from 20 to 50 deterministic programs (46 exact CPython matches, 4 documented
  boundaries, 0 defects; see `docs/PHASE9_REPORT.md`); `scripts/check-support-claims.sh`
  mechanically audits every supported row in `docs/LANGUAGE_SUPPORT.md`; CI
  now runs on all six native host targets plus clean-checkout bootstrap and
  two-build release reproducibility jobs; and the release matrix covers all six
  targets with per-runner artifact smoke tests.
- Release metadata fallback and artifact smoke verification: `scute version`
  now derives `Version` from Go build info and `Commit`/`BuildDate` from
  embedded VCS metadata when `-X` link-time values are absent (for example
  `go install ...@vX.Y.Z`), while preserving link-time precedence and the
  development defaults. The release workflow adds a six-runner `smoke` job
  matrix that verifies tag/commit metadata, `check examples/hello.py` and
  `run examples/hello.py` output for every artifact before publishing, and the
  release matrix now includes `windows/arm64` alongside the other five targets.
- Cross-compilation (Phase 10, ADR-0014): `scute build`/`compile` accept
  `--target OS/ARCH` and the native backend can emit executables for
  `darwin/arm64`, `darwin/amd64`, `linux/arm64`, `linux/amd64`, `windows/amd64`
  and `windows/arm64` from any supported host. Cross builds use clang and the
  LLVM lld linkers with embedded minimal Windows import libraries and a macOS
  `libSystem` stub, so no target SDK is required; `run` remains host-only.
- Stability policy for the native runtime ABI and internal APIs (ADR-0013),
  with a user-facing summary in `docs/STABILITY.md` and a CPython-to-Scute
  migration guide in `docs/MIGRATION.md`; README documentation links now cover
  migration, stability, compatibility, standard library and the Phase 7 report.
- Phase 9 local production-readiness work: `--json` machine-readable
  diagnostics, secondary notes and deterministic "did you mean" suggestions;
  full-pipeline/import/verifier/diagnostics fuzzing plus a security review
  (`docs/SECURITY.md`); deterministic benchmark snapshots with compare and
  threshold tooling (`benchmarks/snapshots/baseline.json`); and a corpus report
  publisher wired into CI with both reports linked from the README.
- Phase 8 optimiser wave 2: loop rotation for safe single-block-condition
  natural loops; selective inlining of bounded non-raising direct functions;
  deterministic programmatic IR fuzzing (`FuzzOptimizer`, `FuzzOptimizerPasses`)
  with bounded corpus invariants and native equivalence checks; and inline
  caches for instance/class/module attribute reads and dict subscripts with a
  global epoch invalidated on every mutation path. Lookup-heavy benchmark
  improved about 7.5× including process startup.
- Phase 8 optimiser wave 1: full string-literal folding and native decoding
  through the shared `internal/literal` package; big-integer folding within the
  runtime cap; exact float/mixed folding for division, modulo, floor-division,
  power and comparisons where runtime semantics hold; per-run analysis reuse
  with explicit invalidation; deterministic opt-in pass tracing via
  `OptimizeWithTrace`/`Compiler.Options.OptimizerTrace`; liveness-based local
  and temporary elimination; and corpus-wide optimised-vs-unoptimised
  equivalence over all 77 fixtures and 20 corpus programs.
- Descriptor-correct class decorators (P7.04b): decorators may replace methods
  with descriptors, add properties/slots or return a subclass/proxy. Write-only
  descriptors return the descriptor itself, descriptor/property `AttributeError`
  falls through to `__getattr__`, and `property`/`member_descriptor` have type
  objects.
- Metaclasses and class hooks (P7.09): explicit/inherited metaclass selection,
  `__prepare__`, metaclass `__new__`/`__init__`, `__init_subclass__`,
  `__class_getitem__`, dynamic three-argument `type()`, classmethod/staticmethod
  and starred bases. Metaclass `__call__` and class-header `**kwargs` remain
  explicit errors.
- User exception classes and full `try`/`except`/`else` (P7.14): built-in
  exception classes are now type objects in the C3 MRO model, so
  `class MyError(Exception)`, multiple exception bases, `__init__` overrides,
  `super().__init__`, tuple targets and `isinstance`/`issubclass` share the
  class core. Handler bindings unbind on every exit path and bare re-raise
  preserves the caught exception.
- Tracebacks and uncaught reporting (P7.16): IR modules carry display filenames
  and line tables; generated functions and module entries push/pop a reusable
  frame stack, captured on raise. Uncaught reports print CPython-shaped
  `File "...", line N, in name` frames and exit 1. `__traceback__` objects and
  source-line echo are deferred.
- Exception chaining, groups and notes (P7.17): implicit `__context__`,
  explicit `raise ... from`/`from None` with `__suppress_context__`,
  `ExceptionGroup`/`BaseExceptionGroup` construction, `message`, `exceptions`,
  split/derive, `except*` clause splitting and residual merging, and
  `add_note`/`__notes__` rendering. Uncaught groups print a single summary line
  rather than CPython's nested tree. `exceptions/groups.py` now matches
  CPython.
- Coroutines and `await` (P7.23): calling `async def` returns a coroutine object
  without running the body; `await` drives nested coroutines through methods,
  loops and `try`/`except`/`finally`, propagating results and pending
  exceptions. A `send(None)`/`StopIteration.value` driver keeps fixtures
  CPython-compatible. The current slice is single-shot; custom `__await__`,
  async generators and the event loop remain P7.21/P7.24.
- Generator delegation and control (P7.21): `yield from` forwards `next`/`send`
  and thrown exceptions, closes the delegate on `GeneratorExit`, and propagates
  the delegate's `StopIteration.value`. Generators preserve their own return
  value, support `send`/`throw`/`close`, expose `gi_suspended`/`gi_running`, and
  join the frame stack for uncaught tracebacks. Generator expressions remain
  P7.22.
- Lazy generator expressions (P7.22): comprehension units use the same resume
  machine as generator functions; the outermost iterable has `iter()` called in
  the enclosing scope at creation time, and the body stays lazy and
  single-pass. Nested `for` clauses, filters, tuple targets and closure capture
  work. The generator fixtures passed with no skips.
- Async generators and async iteration (P7.24): kind-30 async generators share
  the generator resume machine and expose
  `__aiter__`/`__anext__`/`asend(None)`/`aclose`/limited `athrow`; `async for`
  (with `else`/`break`/`continue`), async comprehensions and `async with`
  (ordering, nesting, suppression, awaited `__aenter__`/`__aexit__`) work.
  There is no scheduler: every await completes synchronously under the
  documented `send(None)`/`StopIteration.value` driver.
- Standard-library batch 2 (P7.32): pinned pure-Python `json` (dumps/loads,
  indent/separators/sort_keys, JSONDecodeError), `re` (compile/match/search/
  fullmatch/findall/finditer/sub/subn/split/escape with groups, anchors,
  classes and greedy/lazy quantifiers), `pathlib` (POSIX pure paths and their
  name/suffix/join helpers, no filesystem calls) and `dataclasses`
  (`__init__`/`__repr__`/`__eq__`, defaults/default_factory,
  asdict/astuple/replace). Instance `__repr__`/`__str__` now feed
  repr/str/print/f-strings/containers.
- Structural `match` runtime semantics (P7.19): literal, singleton, wildcard,
  capture, value, sequence/star, mapping/rest, class (`__match_args__`), OR and
  AS patterns with guards and CPython-compatible capture cleanup; pattern errors
  are explicit `TypeError`s.
- Pinned pure-Python `collections`, `itertools` and `functools` subsets (P7.31):
  embedded with `go:embed` and compiled through the normal import graph, with
  local modules still shadowing them. Instance `__iter__`/`__getitem__`/
  `__setitem__`/`__delitem__` dispatch was added to support them.
- Closures, heap cells and `nonlocal` (P7.02): captured names live in
  heap-allocated cells carried by the function object; the calling convention
  gained a closure argument; late binding, nested closures and closures returned
  from their defining frame work. Unbound cells raise `NameError`.
- Full indirect call binding (P7.03): each function gets a generated binder, and
  indirect calls support positional arguments, defaults, keywords,
  keyword-only parameters, `*args` and `**kwargs` with duplicate/unknown/missing
  diagnostics. Rebinding a name to a non-callable is observed. See ADR-0011.
- General chunked allocator for container storage (ADR-0010): the emitted LLVM
  IR maps fresh chunks through `scute_rt_map` (`mmap` on macOS/Linux,
  `VirtualAlloc` on Windows) instead of using a fixed 32 MiB BSS arena.
- Lexicographic list/tuple ordering (`<`, `<=`, `>`, `>=`), dictionary union
  (`|`, `|=`), list slice assignment (contiguous and extended steps, including
  alias-safe self-assignment), `range` slicing, dict/set size-change detection
  during iteration (`RuntimeError`, matching CPython), and identity/depth guards
  so recursive container equality and ordering raise `RecursionError` instead of
  exhausting the native stack.

- Built-in methods on lists (`append`, `extend`, `insert`, `pop`, `remove`,
  `index`, `count`, `reverse`, `sort`, `clear`, `copy`), dicts (`get`, `keys`,
  `values`,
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
  Dict/set storage uses the same general allocator and linear lookup. Sets
  iterate in insertion order, a documented divergence from CPython hash order.
- Native list and tuple values, `range`, `for`/`break`/`continue` with loop
  `else`, sequence unpacking (exact and starred), string indexing by code point,
  list/tuple/string slicing, list comprehensions, `len`, container
  membership/equality, container concatenation/repetition and multiple-argument
  `print`. Container storage uses a general chunked allocator emitted as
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

### Fixed

- CI portability: the Linux/amd64 link no longer depends on libm symbols for
  `math.floor`/`ceil`/`trunc` or fixed-point formatting rounding (the helpers
  are emitted as LLVM IR), Windows runtime objects provide the `__chkstk` stack
  probe needed by PE linking and stage `.exe` outputs explicitly, the Windows
  link passes `kernel32.lib` to the linker through `-Wl,kernel32.lib` so clang
  uses the toolchain library search paths instead of checking the working
  directory, the x86-64 Darwin and Linux entry points align the stack before
  calling generated code (Darwin enters `_start` with `rsp % 16 == 8`, which
  faulted on aligned XMM spills on Intel), platform dependent fixtures use
  portable checks and `PurePosixPath`, Windows tests skip POSIX-only mode-bit
  and shell-script checks, and the CPython standard-library scans skip
  interpreter test directories and lower single modules without resolving
  their import graphs.
- Triple-quoted and implicitly concatenated string literals now decode to their
  correct values; f-string literal chunks decode escapes and preserve embedded
  quote characters. Evidence: `string_literal_test.go`,
  `native_string_literals.py`, `native_fstring_literals.py` and the corpus
  string regression programs.
- A dict or set mutated after creation now keeps its type identity:
  `type()`, `isinstance`, class patterns, `json.dumps` and
  `dataclasses.asdict` resolve the live container through superseded growth
  records. Evidence: `container_identity_runtime_test.go`,
  `native_container_identity.py`, `native_mutated_mapping_json.py`.
- `%` string formatting and `open()` now fail with explicit unsupported-feature
  diagnostics instead of misleading arithmetic/`NameError` messages; numeric
  modulo and undefined names are unchanged.
- Phase 7 closed with 77/77 differential fixtures passing, a 20-program corpus
  (16 exact matches, 4 documented boundaries, 0 defects) and
  `docs/PHASE7_REPORT.md`.

### Changed

- `README.md` and the Phase 9 section of `ROADMAP.md` now describe the
  production-readiness scaffolding accurately: Phase 9 remains in progress and
  blocked on Phase 8, and no Windows support claim is made.
- `ROADMAP.md`, `AGENTS.md`, `LANGUAGE_SUPPORT.md` and `README.md` record Phase 7
  as Complete for the measured native subset and Phase 8 as the current
  milestone.

### Known limitations at this point

- The native backend executes the measured Phase 7–11 subset; unsupported
  features fail explicitly. Known gaps and pinned subset limits are listed in
  `docs/COMPATIBILITY.md`, `docs/LANGUAGE_SUPPORT.md`, `docs/STDLIB.md` and
  `docs/PHASE11_REPORT.md`.
- No tagged release has been published; release checksums are unsigned. CI and
  the release workflow smoke-test all six targets on their matching runners.
- The runtime does not reclaim memory and has no threads/scheduler. The full
  CPython standard library, CPython extension binary modules and arbitrary user
  FFI are not supported; `pygame` is a Scute-native subset over SDL2, and
  math/libm, non-host POSIX file/OS and Linux-target FFI cross builds have
  explicit platform limits.
- Compatibility remains measured by the 77-fixture conformance suite and
  50-program corpus (47 exact matches, 3 documented boundaries), not a
  Python-wide claim.

## Pre-release history

Scute was developed without tagged releases. The repository history covers the
foundation, lexer, parser, semantic analysis, typed CFG IR and the native
LLVM/assembly backend. The earlier bytecode virtual machine, `.scbc` format and
Go runtime were removed when the native target was adopted; they are not part of
the product and are not listed as compatibility features.
