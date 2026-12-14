# Phase 7 close-out report

**Status: Phase 7 remains In progress. This report does not declare it
Complete.** The lead architect makes that call after reviewing the evidence
below, fixing or accepting the defects it records, and deciding whether the
documented no-fixture packages satisfy the phase acceptance criteria.

- Measurement date: 14 December 2026.
- Baseline commit measured: `10ed563` (`docs: close async iteration and
  per-package conformance packages`). The P7.34 change that adds this report,
  the corpus and the corpus runner touches tests, tooling text and
  documentation only.
- Host: macOS/arm64.
- CPython: 3.12.16 (`SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12`).
- Toolchain: Go 1.27.4, Apple clang 21.0.0.
- Read this with [CONFORMANCE.md](CONFORMANCE.md),
  [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md), [STDLIB.md](STDLIB.md) and
  [COMPATIBILITY.md](COMPATIBILITY.md). Those files remain the source of truth
  for feature status and deliberate divergences.

---

## 1. Method

Phase 7 is measured by two independent suites:

1. **Differential fixtures** (`tests/fixtures/`, harness in
   `tests/conformance/`). Each fixture is a focused program with a CPython
   3.12 stdout golden. The harness requires identical stdout, stderr and exit
   status under `scute run`.
2. **Real-world corpus** (`tests/corpus/`, runner in
   `tests/corpus/corpus_test.go`). Each program is a complete, deterministic
   task that combines features. The runner executes it under CPython and Scute
   and compares stdout, stderr and exit status. An explicit expected failure
   pins a known boundary or a known defect; it is never counted as a pass.

Neither suite computes a compatibility percentage. A passing fixture family
proves that family on the tested host; it does not prove Python compatibility.

---

## 2. What Phase 7 delivered, by stage

The frontend (source, lexer, parser, semantic analysis, verified IR) was
already complete before Phase 7. Phase 7 delivered native **execution** for the
following areas. "Done" below means the package's roadmap evidence exists and
its fixtures pass; it does not override the acceptance audit in §9.

| Area | Packages | Delivered surface |
|------|----------|-------------------|
| Containers and numeric baseline | P7.00, P7.25–P7.27 | General container allocation; list/tuple/dict/set/range/slice, ordering, dict union, slice assignment, `list.sort`; arbitrary-precision integers with exact add/sub/mul, bitwise, shifts, power, floor-div/mod, conversions and printing; exact mixed int/float comparisons, true division and power edges |
| Functions, cells and decorators | P7.01–P7.04b | First-class function values, heap cells, closures and `nonlocal`, full direct/indirect argument binding (defaults, keyword-only, `*args`, `**kwargs`), function/class decorators, descriptor-correct class decorators |
| Object model | P7.05–P7.11 | Classes and instances, methods and bound methods, descriptors/properties/`__slots__`, multiple inheritance with C3 MRO and `super()`, metaclasses and class hooks, operator overloading with `NotImplemented` and in-place hooks, introspection (`type`, `isinstance`, `issubclass`, `getattr`/`setattr`/`delattr`, `vars`, `dir`, `__dict__`, `__getattribute__`) |
| Exceptions and cleanup | P7.12–P7.17 | Boxed exceptions, `raise`/`raise ... from`, cooperative catchable error channel for lookup/call/arithmetic/comparison/unpack/iteration failures, `try`/`except`/`else`/`finally`, CPython-shaped uncaught frames and exit 1, implicit/explicit chaining, `ExceptionGroup`/`except*`, `add_note` |
| Context managers and patterns | P7.18–P7.19 | `with` and multiple/nested managers with suppression and cleanup on transfer; `match` literal/singleton/capture/value/sequence/mapping/class/OR/AS patterns with guards |
| Generators and async | P7.20–P7.24 | Lazy single-pass generators, `yield from`, `send`/`throw`/`close`, `StopIteration.value`, generator expressions, coroutines under a documented `send(None)` driver, async generators, `async for`, `async with`, async comprehensions |
| Modules and standard library | P7.28–P7.32 | Static local modules and packages with relative imports, execute-once caching, namespace packages; pinned native `sys`/`math`/`os`/`time`/`builtins`; pinned pure-Python `collections`/`itertools`/`functools` and `json`/`re`/`pathlib`/`dataclasses` |
| Measurement and corpus | P7.33–P7.34 | Per-package conformance report with manifest validation; this real-world corpus and close-out report |

The pinned standard-library subset is deliberately narrow; §6–§8 list what is
not there.

---

## 3. Differential fixture result

Source of truth: `scripts/conformance-report.sh`, which runs the harness and
renders `scripts/conformance-report/packages.go`. The P7.34 baseline run at
commit `10ed563` produced:

| Suite | Result | Passed | Failed | Skipped | Not run | Total |
|-------|--------|-------:|-------:|--------:|--------:|------:|
| CPython goldens | pass | 71 | 0 | 0 | 0 | 71 |
| Native differential | pass | 71 | 0 | 0 | 0 | 71 |

By feature area:

| Area | Passed | Failed | Skipped | Total |
|------|-------:|-------:|--------:|------:|
| async | 4 | 0 | 0 | 4 |
| exceptions | 5 | 0 | 0 | 5 |
| iterators | 4 | 0 | 0 | 4 |
| semantics | 58 | 0 | 0 | 58 |

The per-work-package table is generated by the report, not copied here. Its
fixture counts (shared fixtures counted for each package that owns them):
P7.00 27, P7.01 1, P7.02 2, P7.03 3, P7.04a 1, P7.04b 1, P7.05 1, P7.06 1,
P7.07 1, P7.08 2, P7.09 1, P7.10 1, P7.11 1, P7.13a 1, P7.14 2, P7.15 1,
P7.17 3, P7.18 2, P7.19 2, P7.20 1, P7.21 3, P7.22 2, P7.23 1, P7.24 3,
P7.25 1, P7.26 1, P7.27 2, P7.30 3, P7.31 2, P7.32 1.

Packages with **no differential fixture** are reported as gaps, not passes:

| Package | Why no execution fixture | Alternative evidence |
|---------|--------------------------|----------------------|
| P7.12 Exception values and explicit raise | Uncaught exceptions exit 1 with stderr, which the golden format does not cover | `exception_runtime_test.go`; caught paths in other fixtures |
| P7.13b Remaining error families | Arithmetic/unpack/iteration errors are exercised through caught paths; no dedicated fixture family | `error_channel_runtime_test.go`, emitter tests |
| P7.16 Tracebacks | Same exit-1/clean-stderr limitation | `traceback_runtime_test.go`, `testdata/traceback_nested.*` |
| P7.28 Import machinery | Imports need multiple files; the harness materialises one file at a time | import tests, CLI integration tests, corpus `task_board` |
| P7.29 Packages and relative imports | Same single-file harness limitation | `packages_test.go`, package runtime tests, corpus `task_board` |
| P7.33 Measurement tooling | Tooling, not a language feature | the report itself and manifest validation tests |
| P7.34 Corpus and report | Its deliverable is `tests/corpus`, measured by its own runner | §4 and §5 of this report |

Reproduce:

```sh
SCUTE_PYTHON=python3.12 scripts/conformance-report.sh -out /tmp/conformance-report.md
```

A green fixture report means "no mapped fixture regressed". It does not cover
the corpus in §4, and it does not prove the standard library or the language as
a whole.

---

## 4. Real-world corpus result

`tests/corpus/` contains 20 programs. Twelve are original programs that look
like real tasks; four are minimal boundary programs for documented unsupported
features; four are minimal defect reproducers found while writing the corpus.
No third-party code is included.

Run:

```sh
SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestRealWorldCorpus -v -count=1
```

Measured result on the baseline environment:

| Outcome | Count |
|---------|------:|
| Pass (exact CPython match) | 12 |
| Expected failure — documented boundary | 4 |
| Expected failure — known defect | 4 |
| Unexpected failure | 0 |
| Skipped | 0 |
| **Total** | **20** |

The runner prints `corpus summary: total=20 pass=12 expected-failure=8
(boundary=4 defect=4) unexpected-failure=0 skipped=0`. Expected failures are
reported by name and reason, not skipped; a stale expectation fails the test.

### 4.1 Passing programs

| Program | Category | Features exercised |
|---------|----------|--------------------|
| `text_report` | text processing | `re.findall`/`re.split`, dict counting, tuple sorting, f-strings, `strip`/`startswith`/`join` |
| `csv_summary` | text processing | string splitting, int conversion, dict aggregation, percentages, `.1f`/`.2f` formatting |
| `log_analysis` | text processing | `re.compile`/`match`/`sub`/`findall`, named logic via groups, `Counter`, status/path aggregation |
| `algorithms` | data structures and algorithms | list mutation, insertion/merge sort, binary search, sieve, recursion, arbitrary-precision factorial, Collatz |
| `graph_search` | data structures and algorithms | dict graphs, `deque` BFS, recursive DFS, Kahn topological sort, cycle detection |
| `lru_cache` | data structures and algorithms | class state, dict delete/reinsert recency, exception-free misses, memoised recursion |
| `shapes_hierarchy` | classes and inheritance | `super()`, properties with validation, `__repr__`, `__add__`/`__eq__`, `isinstance`, `__mro__`, `math` |
| `inventory_dataclass` | classes and standard library | `@dataclass`, `asdict` for display, `Counter`, dict-comprehension records, `json.dumps`/`loads` |
| `transactions` | exceptions and context managers | custom exception hierarchy, `with` rollback, `__exit__` exception type, `try`/`except`/`finally` |
| `generator_pipeline` | generators and iterators | lazy generator stages, `yield from`, single-pass exhaustion, generator expressions, `itertools.chain`/`islice` |
| `config_merge` | standard library (json, pathlib) | recursive dict merge with comprehensions, `json.dumps`/`loads`, `indent`/`sort_keys`, `Path` pure path operations |
| `task_board` | imports and packages | package `__init__`, relative imports, nested `util` subpackage, re-exports, custom exceptions, sorting and truncation |

### 4.2 Expected boundary failures

These are documented unsupported constructs. Each is pinned so the corpus
cannot silently change category.

| Program | Scute result | Pinned symptom |
|---------|--------------|----------------|
| `boundary_format_spec` | exit 1 | `native: f-string format spec ">5" is not supported yet` — only `.[0-9]f` specs are supported |
| `boundary_int_base` | exit 1 | `native: int() with 2 arguments is not supported yet` — `int(s, base)` is not implemented |
| `boundary_percent_format` | exit 1 | `TypeError: unsupported operand type(s) for arithmetic` — **not** an explicit percent-formatting diagnostic |
| `boundary_file_io` | exit 1 | `NameError: name 'open' is not defined` — **not** an explicit unsupported-file-I/O diagnostic |

The first two are examples of the intended explicit-refusal model. The last
two show where the model is not yet honest: the user sees a misleading runtime
error instead of "percent formatting is not supported" or "file I/O is not
supported".

### 4.3 Expected defect failures

These are not boundaries. They are places where Scute accepts the program and
produces a wrong answer or fails for the wrong reason. They are pinned as
expected failures so the corpus stays green while the defects are visible, and
so a fix makes the expectation stale. **They block a Complete claim.**

| Program | Scute result | Observed symptom |
|---------|--------------|------------------|
| `defect_triple_quote` | exit 0, wrong stdout | `print("""scute runs native""")` prints `scute runs native""` |
| `defect_adjacent_strings` | exit 0, wrong stdout | `("scute " "runs " "native")` prints quote characters and indentation instead of `scute runs native` |
| `defect_updated_dict` | exit 1 | after `d = {}; d["a"] = 1`, `type(d)` raises `TypeError: type() is not supported for this value yet`; `isinstance(d, dict)` is `False` |
| `defect_asdict_json` | exit 1 | `json.dumps(dataclasses.asdict(Point(2, 3)))` raises the same `TypeError` |

---

## 5. Defects the corpus exposed

These were found by ordinary corpus code, not by adversarial tests. They are
reproducible at the baseline commit.

### 5.1 Triple-quoted string values keep two closing quotes

```python
print("""abc""")   # CPython: abc ; Scute: abc""
```

`decodeString` in `internal/native/emit.go` strips the three opening quotes but
only one closing quote, so two quote characters remain in the value. Triple
quotes are usually used only for docstrings, which are not observable, so the
71-fixture suite never caught it. `examples/word_frequency.py` assigns a
triple-quoted value; its output happens to be unaffected because the extra
characters attach to a word that is not printed.

**Root cause:** string-literal decoding, not the lexer. Suggested fix:
consume all three closing delimiters for triple-quoted literals and add a
differential fixture whose *value* is a triple-quoted string.

### 5.2 Adjacent string literals are not concatenated

```python
print("scute "
      "runs "
      "native")
```

CPython prints `scute runs native`. Scute prints the quote characters and the
indentation of the continuation lines. This is the normal way multi-line
string constants are written, so the gap is broader than the corpus workaround
suggests. The root cause was not diagnosed here; the parser/IR/emitter boundary
for adjacent `Constant` nodes needs review. Add a fixture with two adjacent
literals, one with an escape and one across a line break.

### 5.3 A dict mutated after creation loses its type identity

```python
d = {}
d["a"] = 1
print(type(d).__name__, isinstance(d, dict))  # CPython: dict True
```

After the first insertion, `type(d)` raises and `isinstance(d, dict)` is
`False`; `repr`, `len`, iteration and lookup still work. Dict *comprehensions*
and dict literals are unaffected; only mutation after creation is affected.
This looks like the dict-growth replacement path leaving a stale kind/tag on
the value (the allocator has a similar superseded-header mechanism for lists).

Consequences:

- `json.dumps` of any dict built by normal assignment fails, because the JSON
  encoder dispatches on `isinstance(value, dict)`;
- `json.loads` results cannot be re-serialised, so a JSON round-trip program
  cannot work even though both halves exist;
- `dataclasses.asdict` builds its mapping by assignment, so its result cannot
  be passed to `json.dumps` (`defect_asdict_json`);
- `type()`-based dispatch and introspection on updated dicts is wrong.

This directly weakens the P7.11 introspection and P7.32 JSON claims. Add
differential tests for `type()`/`isinstance` on literals, comprehensions,
updated dicts, parsed JSON and `asdict` results.

### 5.4 Why the fixture suite did not catch these

The fixture corpus is strong on operation families but tends to use literal
dict displays, single-quoted strings and docstrings. It does not test
mutation-then-introspection, triple-quoted values, adjacent literals, or JSON
round-trips of parsed/asdict values. The corpus exists to catch exactly this
class of composition gap; it has now done so.

---

## 6. Documented unsupported surface and known divergences

This is a summary. [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md) and
[COMPATIBILITY.md](COMPATIBILITY.md) are authoritative.

### Language and object model

- Metaclass `__call__`/`__getattribute__`, class-header `**kwargs`, custom
  `__prepare__` mappings, user-defined `__new__`, callable proxy instances and
  proxies that need `object.__getattribute__`.
- Unary operator dunders; `sorted`/`min`/`max` over user instances with keys or
  nested ordering; a general `hash()` builtin and hash-indexed dict/set lookup
  (lookup is linear and equality-based; `__hash__` values are not consumed).
- `__index__` is not used by indices, slices or `range`.
- `%` string formatting and f-string specs other than `.[0-9]f` (alignment,
  width, grouping, dates and conversion-with-spec are refused).
- Bound-method `repr`/`str`, `__func__`/`__self__`, `type()` of bound methods,
  generators and modules; `inspect`.
- Class `__dict__` assignment; class/instance `repr` beyond user
  `__repr__`/`__str__` hooks; exception-subclass `__str__`/`__repr__` and
  `__slots__` overrides are ignored.
- Sets iterate and print in insertion order, not CPython hash order; dict
  views are eager lists; `enumerate`/`zip`/`reversed` are eager lists;
  `print` has no `sep`/`end`/keyword forms; container augmented assignment
  rebinds instead of mutating in place.
- No reference counting or GC: storage grows for the life of the process.
  Floats come from a fixed pool. Deep recursion uses the native stack.
- Identity/interner rules and `id()` are not compatibility claims.

### Exceptions and tracebacks

- `__traceback__` objects, frame/code objects, source-line echo and column
  markers are absent. Uncaught reports carry file/line/function frames only.
- Generator frames are absent from tracebacks; explicit re-raise of an
  existing instance records the new raise site only.
- An uncaught `ExceptionGroup` prints one summary line, not CPython's nested
  `|` tree; group equality is identity.
- `KeyError` uses the generic `str(args)` form, not CPython's quoted key.
- Unhashable-key errors and exhausted `next()`/StopIteration remain fatal
  rather than catchable.

### Generators and async

- `gi_frame`/`gi_code`/`gi_yieldfrom` are absent; a close-after-ignored-
  `GeneratorExit` state differs.
- Custom `__await__` and generator-based coroutines are explicit errors.
- There is no scheduler, event loop, `asyncio`, timers, threads or real I/O
  suspension. Every await completes synchronously under the documented
  `send(None)`/`StopIteration.value` driver.
- `asend` accepts only `None`; async generator expressions and `async with`
  inside an async generator are errors; exception handling inside async
  generators and `finally` on `aclose` are limited.

### Imports and standard library

- Imports are static and local: no `sys.path`/`sys.modules` objects, no
  circular imports, no host-site-packages fallback. Namespace `__path__` uses
  the first search-path portion.
- Available: `sys`, `math`, `os`, `time`, `builtins` (native subset);
  `collections`, `itertools`, `functools`, `json`, `re`, `pathlib`,
  `dataclasses` (pinned pure-Python subsets).
- No file I/O (`open` is not defined), no `os.path`, no process APIs, no
  `sys.argv`/`stdin`/`stdout`, no `time.sleep` or formatting/timezone helpers,
  no `typing`, no third-party modules, no C extensions.
- Stdlib gaps include `namedtuple`, `functools.wraps` metadata copying,
  `partial` introspection, JSON file I/O/`default=`/`cls=`, regex
  flags/lookaround/backreferences/Unicode classes, filesystem `pathlib`
  methods, and frozen/slots/order/kw-only `dataclasses`.

### Numerics

- `int(s, base)`, `hex`/`oct`/`bin`, non-integral/infinite float exponents and
  subnormal float floor/mod are explicit errors.
- `int()` of huge finite floats overflows instead of producing a big integer.
- `float ** int` beyond |exp| 1024 can differ by one ulp; overflow of float
  power yields `inf` instead of `OverflowError`; some huge float reprs choose a
  one-digit-longer spelling; overflow text differs by platform.
- `range` arguments must fit the tagged integer range; big-int results are
  capped at 2048 limbs / 65536-bit exponents.

### Platform and tooling

- macOS/arm64 is the validated target. macOS/amd64 runs under Rosetta; Linux
  arm64/amd64 are exercised in containers; Windows PE linking/execution is
  **not** validated.
- `scute build`/`compile`/`run` require `clang`; `scute check` does not.
- No GIL, threads, concurrency or CPython C-extension ABI.

---

## 7. Notable explicit gaps called out by the P7.34 brief

| Gap | Status at baseline | Observable effect |
|-----|--------------------|-------------------|
| `__traceback__` objects and source echo | Not implemented | Catch handlers see a traceback argument that is `None`; uncaught text has frames but no source lines/columns |
| Custom `__await__` | Explicit error | Only coroutine-to-coroutine `await` works |
| Scheduler / `asyncio` | Not started | No timers, I/O suspension, task scheduling or real concurrency |
| Async-generator exception handling | Limited | `throw` support is partial; `aclose` does not run `finally` |
| Unary dunders | Explicit error | `-obj`, `~obj`, `not obj` do not dispatch to user `__neg__`/`__invert__`/`__bool__` beyond built-in coercion |
| `%` formatting | Unsupported, misleading failure | Raises arithmetic `TypeError` instead of an explicit unsupported-format diagnostic |
| File I/O | Unsupported, misleading failure | `open()` is an undefined name; no `read`/`write`/`json.dump` to files |
| Triple-quoted and adjacent string values | **Defective** | Wrong output; see §5.1–§5.2 |
| Mutated dict identity | **Defective** | `type()`/`isinstance` wrong; JSON/asdict composition broken; see §5.3 |

---

## 8. What is not Python-compatible

Stated plainly:

- Scute is **not** a Python implementation. It is a compiler for a measured
  subset of Python 3.12, and that subset still has wrong-answer defects.
- 71/71 differential fixtures is **not** a compatibility percentage. It is 71
  focused programs covering the mapped feature families on one platform.
- 12/20 corpus programs passing is **not** a compatibility percentage either.
  Eight of the 20 are deliberately outside the working subset or expose
  defects; none is a silent skip.
- A successful `scute check` only proves that the source is valid Python 3.12
  and passes name/scope validation. It does not prove the program can execute.
- Programs that depend on file I/O, networking, `asyncio`/scheduling, threads,
  third-party packages, C extensions, `%` formatting, `int(s, base)`, unary
  dunders, JSON round-trips of parsed data, or triple-quoted/adjacent string
  values are not expected to work today.
- Runtime memory is never reclaimed. Long-running allocation loops grow the
  process; this is a divergence, not a tuning detail.
- Platform claims are uneven: Windows PE execution is unvalidated, and a
  report from macOS/arm64 does not prove Linux or macOS/amd64.
- Some shared documentation lags the implementation (see §10); where this
  report and a shared doc disagree about measured results, this report records
  the measurement, but the shared docs still need the lead's update.

---

## 9. Phase 7 acceptance-criteria audit

Criteria quoted from the end of the Phase 7 section of `ROADMAP.md`, audited
against the tree and the measurements above.

| Criterion | Verdict | Evidence and reason |
|-----------|---------|---------------------|
| Every work package P7.02–P7.34 is checked only when its acceptance test, differential fixture, documentation update and any divergence row are in the same change. | **Partly met** | P7.02–P7.33 are checked with acceptance evidence in the roadmap and package manifest. However, P7.12, P7.13b, P7.16, P7.28 and P7.29 have **no differential fixture**; their evidence is unit/integration tests with a documented reason. The package rules allow "a precise reason none can exist yet", but this criterion's wording is stricter. P7.34 is delivered here; the roadmap box is intentionally left for the lead. |
| A published conformance report counts passing/failing/skipped fixtures per work package and feature area; README does not claim a compatibility level beyond it. | **Met with caveats** | `scripts/conformance-report.sh` produces deterministic per-package and per-area counts (71/71 native, 0 skips) and the README's "all 71 fixtures match CPython 3.12; none are skipped" matches the measurement. The report is a CI artifact, not a committed/published page, and it does not include the real-world corpus, which has its own runner. |
| Every completed package has differential tests against CPython 3.12. | **Not met literally** | Five packages have no execution fixture (P7.12, P7.13b, P7.16, P7.28, P7.29), and P7.33/P7.34 are tooling/corpus rather than language fixtures. Their alternative evidence is real, but the criterion as written is not satisfied for every package. The lead must decide whether the documented exceptions are acceptable. |
| Unsupported standard-library or language features fail with explicit, documented errors rather than wrong answers; no package introduces a silent fallback. | **Not met** | Three wrong-answer defects (§5.1–§5.3) violate this directly. In addition, `%` formatting fails as a misleading arithmetic `TypeError` and `open()` as an undefined-name `NameError`, rather than explicit unsupported-feature diagnostics (§4.2). The f-string width spec and `int(s, base)` cases show the intended model, but it is not universal. |
| Known divergences are listed in `docs/COMPATIBILITY.md` next to the package that introduced them. | **Partly met** | The divergence table covers the major documented boundaries (value model, object model, exceptions, async, imports, stdlib). The four corpus defects and the `%`/`open` diagnostic gaps are **not** listed there, and some rows are stale (e.g. the section that says `for` over arbitrary iterables and generators is unsupported). This report records them; the lead owns the shared-doc update. |
| The phase status moves to Complete only when P7.34 is done. | **Pending lead decision** | The P7.34 deliverables exist: `tests/corpus`, the runner with manifest validation, measured results, and this report. But the two clauses above are not fully met, and the defects are real, so this report does not move Phase 7 to Complete. |

Phase-level testing requirement ("the large differential corpus and the
close-out report"): the 71-fixture suite plus the 20-program corpus is a
credible start, but 20 programs is a curated seed corpus, not a large one.
Growing it is recommended before Phase 9 leans on published pass rates.

---

## 10. Documentation drift found during this work

These are shared files outside the P7.34 edit scope; they are recorded here for
the lead rather than edited.

- `docs/CONFORMANCE.md` §4 still says "As of the last run, 31 fixtures pass and
  11 are skipped" and lists classes, exceptions, generators, imports, `match`,
  `with`, descriptors and big integers as unsupported. The measured result is
  71/71 with zero skips.
- `docs/LANGUAGE_SUPPORT.md` says "Fifty-one differential fixtures pass" and
  that the remaining fixtures are skipped; the native matrix has also not kept
  pace with `with`/`match`/async/stdlib support. Its opening summary is more
  current than the stale paragraphs, but the file still needs review.
- `README.md` says "Phase 8 has not started" (Phase 8 is In progress in the
  roadmap) and says classes, exceptions, generators, imports, `match`, `with`,
  descriptors, f-string format specs, `%` formatting and big integers "are
  Phase 7 work and fail explicitly today". Most now work; `%` formatting and
  most non-`.Nf` format specs still do not, and file I/O never had an explicit
  diagnostic.
- `docs/COMPATIBILITY.md` has a stale "No `for` ... over arbitrary iterables"
  row: generators, `yield from`, `send`/`throw`/`close` and generator
  expressions are implemented and tested. The row should be reduced to the
  remaining gap (user-defined iterator protocol/`iter()`/`next()` exposure).
- The corpus defects are new evidence and should get divergence/known-issue
  rows when they are fixed or accepted.

---

## 11. Recommendations and handoff

1. **Fix the string-literal defects before declaring Phase 7 Complete.**
   Consume all three closing quotes in `decodeString`; then diagnose adjacent
   literal concatenation and add fixtures whose values are triple-quoted and
   adjacent literals. Remove the two `defect_*` corpus expectations when they
   pass.
2. **Fix mutated-dict identity.** Find where the dict growth/replacement path
   loses the value kind, add `type()`/`isinstance` differential tests for
   literal, comprehension, mutated, `json.loads` and `asdict` dictionaries,
   and then re-enable JSON round-trip corpus coverage. This also restores
   `json.dumps(dataclasses.asdict(...))`.
3. **Make unsupported `%` formatting and file I/O explicit.** Either implement
   them or emit an explicit "not supported yet" diagnostic (and document it),
   instead of an arithmetic `TypeError` or an undefined `open`.
4. **Decide the no-fixture policy.** Either provide differential coverage for
   P7.12/P7.13b/P7.16/P7.28/P7.29 (a multi-file/exit-1 harness extension would
   cover most of them) or amend the acceptance wording so the documented
   alternative evidence is sufficient.
5. **Wire the corpus into CI** with pinned CPython 3.12 and clang, upload the
   summary as an artifact, and make stale expectations visible. Keep it
   informational until the defects are fixed, then make it blocking.
6. **Update the shared docs** in §10 from measured results, and add the corpus
   defects to `COMPATIBILITY.md` next to the packages they affect.
7. **Grow the corpus** after the defects are fixed: file I/O and JSON
   round-trips, `os.path`/`pathlib` filesystem operations, more stdlib
   composition, larger multi-module programs, and async only if a real driver
   exists. Keep every program deterministic and original.

---

## Appendix A — Reproducing every number in this report

```sh
# Baseline environment
python3.12 --version        # 3.12.16
clang --version             # Apple clang 21.0.0
go version                  # go1.27.4 darwin/arm64

# Fixture differential (71/71)
SCUTE_PYTHON=python3.12 scripts/conformance-report.sh -out /tmp/conformance-report.md

# Real-world corpus (12 pass, 4 boundary, 4 defect, 0 unexpected)
SCUTE_PYTHON=python3.12 go test ./tests/corpus -run TestRealWorldCorpus -v -count=1

# Corpus manifest only (no Python/clang required)
go test ./tests/corpus -run TestCorpusManifest -count=1

# Repository gates
gofmt -l .
go vet ./...
go build ./...
SCUTE_PYTHON=python3.12 go test ./tests/... ./scripts/... -count=1
```

## Appendix B — Corpus inventory

Single-file programs: `text_report`, `csv_summary`, `log_analysis`,
`algorithms`, `graph_search`, `lru_cache`, `shapes_hierarchy`,
`inventory_dataclass`, `transactions`, `generator_pipeline`, `config_merge`,
plus the four boundary programs and four defect reproducers.

Multi-file program: `task_board` (`main.py`, `taskboard/__init__.py`,
`models.py`, `store.py`, `report.py`, `taskboard/util/__init__.py`,
`taskboard/util/formatting.py`).

Every program is original code written for this corpus. Output is
deterministic: fixed hash seed for CPython, insertion-ordered iteration where
Scute differs from CPython, no wall-clock or environment-dependent values, and
no shared mutable state between programs.
