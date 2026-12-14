# Standard Library

Scute does not use the host Python installation. A program can import a local
`.py` module or a module listed in the pinned standard-library subset below;
everything else fails with an explicit diagnostic. This document is the source
of truth for that subset and for the policy that grows it.

The registry lives in `internal/stdlib/stdlib.go`. The compiler uses it to
resolve imports and validate from-imports; the native emitter uses it to build
module objects and lower calls.

**Current scope:** this page describes the pinned subset from Phase 7. Broader
import support — configurable search paths, installed pure-Python packages,
the rest of the CPython 3.12 standard library, dynamic imports and native
extension/FFI boundaries for packages such as `pygame` — is planned as
[ROADMAP.md](../ROADMAP.md) Phase 11. Until those packages land, modules outside
this subset fail with `IMP001` as described below.

---

## 1. Policy

1. **Pinned to CPython 3.12.** Module behaviour, names and observable results
   are measured against CPython 3.12. A newer or older language version is out
   of scope until the 3.12 surface is measured.
2. **Pure Python first.** A module that can be expressed in the supported
   language subset should be vendored from CPython sources and compiled into
   the artifact, not reimplemented in the emitter.
3. **Native only for primitives.** `sys`, `math`, `os` and `time` expose host/
   platform facts, clocks and numeric primitives that cannot be written in pure
   Python without a host runtime. They are native built-in modules with a
   deliberately small surface.
4. **No silent fallback.** A module outside the list is not found, even if the
   machine running the compiler has it installed. Missing modules, missing
   names and unsupported attributes are diagnostics.
5. **Every available module is tested.** A module appears here only when a
   native test or differential fixture covers its documented surface.
6. **Growth is deliberate.** Adding a module or an attribute updates this file,
   `docs/LANGUAGE_SUPPORT.md` and the tests in the same change.

The pure-Python batches are P7.31 (`collections`, `itertools`, `functools`)
and P7.32 (`json`, `re`, `pathlib`, `dataclasses`). Their sources live in
`internal/stdlib/lib/` and are embedded with `//go:embed`;
`internal/compiler/imports.go` compiles them through the normal frontend and
import graph, so they share module caching and diagnostics. They are pinned
hand-written implementations of the supported subset, not vendored CPython
files, because CPython's versions delegate to C accelerators or use language
features the native backend does not support yet.

---

## 2. `sys`

| Name | Value / behaviour |
|------|-------------------|
| `__name__` | `"sys"` |
| `version` | `"3.12.0 (Scute native)"` |
| `version_info` | `(3, 12, 0, "final", 0)` as a plain tuple (not a named tuple) |
| `platform` | `"darwin"`, `"linux"` or `"win32"` for the build host |
| `maxsize` | `9223372036854775807` as a boxed big integer |
| `byteorder` | `"little"` |
| `float_repr_style` | `"short"` |

Not available: `argv`, `path`, `modules`, `exit`, `stdin`/`stdout`/`stderr`,
`getrecursionlimit`/`setrecursionlimit`, `_getframe`, tracing and profiling.
`sys.path` and `sys.modules` objects remain P7.29/P7.30 follow-ups; imports are
resolved statically.

## 3. `math`

Constants: `pi`, `e`, `tau`, `inf`, `nan`.

| Function | Result |
|----------|--------|
| `sqrt(x)` | Float square root |
| `fabs(x)` | Float absolute value |
| `floor(x)` | Integer floor of a finite float |
| `ceil(x)` | Integer ceiling of a finite float |
| `trunc(x)` | Integer truncation toward zero |
| `isnan(x)` | `True` for NaN |
| `isinf(x)` | `True` for positive or negative infinity |
| `copysign(x, y)` | Magnitude of `x` with the sign of `y` |

Arguments accept `int`, `bool` and `float`; other types raise
`TypeError: must be real number`. `sqrt` of a negative value raises
`ValueError: math domain error`. `floor`, `ceil` and `trunc` raise
`OverflowError` when the result is non-finite or outside the tagged integer
range. The functions are ordinary first-class function values: they can be
aliased, stored, passed and imported with `from math import sqrt`.

Not available: trigonometric, logarithmic and exponential functions, `pow`,
`fmod`, `gcd`, `factorial`, `hypot`, `dist`, `prod` and the rest of CPython's
`math`. The native runtime does not link libm: `floor`, `ceil`, `trunc` and the
fixed-point formatter's round-half-to-even use hand-written LLVM IR helpers and
integer code.

## 4. `os`

| Name | Value |
|------|-------|
| `__name__` | `"os"` |
| `name` | `"posix"` or `"nt"` |
| `sep` | `"/"` or `"\\"` |
| `linesep` | `"\n"` or `"\r\n"` |
| `pathsep` | `":"` or `";"` |
| `curdir` | `"."` |
| `pardir` | `".."` |

Not available: `os.path`, `getcwd`, `environ`, file and directory operations,
process control and `os.name`-specific APIs. Package/submodule imports exist
after P7.29, but the `os.path` module itself belongs to the pure-Python batch.

## 5. `time`

| Name | Value |
|------|-------|
| `time()` | Wall-clock seconds since the Unix epoch as a float |
| `perf_counter()` | Wall-clock seconds (best-effort monotonic; see below) |
| `monotonic()` | Wall-clock seconds (best-effort monotonic; see below) |

The runtime reads the clock through the platform primitive
`scute_rt_time_us`: `gettimeofday` on macOS, `clock_gettime(CLOCK_REALTIME)` on
Linux and `GetSystemTimeAsFileTime` on Windows. All three functions are
first-class function values and can be aliased or imported with
`from time import time`.

**Divergence:** `perf_counter` and `monotonic` currently return the same
wall-clock reading as `time`. They are not guaranteed monotonic if the system
clock is adjusted. A dedicated monotonic clock is a follow-up; use them for
short measurements only.

Not available: `sleep`, `time_ns`, `perf_counter_ns`, `monotonic_ns`,
`process_time`, `strftime`/`strptime`, timezone helpers and `struct_time`.

## 6. `builtins`

`import builtins` returns a module object. Its documented surface is
`__name__`, `__doc__` and direct calls such as `builtins.len(values)`,
`builtins.print(...)`, `builtins.isinstance(...)`, `builtins.issubclass(...)`,
`builtins.getattr(...)`, `builtins.setattr(...)`, `builtins.delattr(...)`,
`builtins.vars(...)` and `builtins.dir(...)`. The functions are lowered exactly
like the corresponding global builtin.

`from builtins import len` is still not supported: builtin functions are not
first-class values. Use `import builtins` and call `builtins.len(...)` directly.

## 7. F-string format specs

Only `.[0-9]f` is supported, for numeric values. The formatter scales the
double by 10^N, rounds with round-half-to-even, splits whole and fractional
parts, and zero-pads to N digits. Examples: `f"{1.23456:.4f}"` -> `1.2346`,
`f"{12:.3f}"` -> `12.000`, `f"{-0.0:.2f}"` -> `-0.00`.

**Divergence:** rounding is applied to the scaled binary double, not to the
exact decimal expansion of the binary value. A value exactly on a decimal tie
can therefore differ from CPython in the last digit (for example `0.00005:.4f`
is `0.0000` here and `0.0001` in CPython). Values whose scaled magnitude does
not fit a tagged integer raise `OverflowError`. Other format specs, alignment,
width, grouping, conversions combined with a spec, and dynamic specs remain
explicit errors.

## 8. `functools`

Pinned pure-Python subset. Only these names exist; every other name is a
missing-attribute diagnostic.

| Name | Behaviour |
|------|-----------|
| `reduce(function, iterable[, initial])` | Two- and three-argument forms; folds left to right and raises `TypeError` for an empty iterable without an initial value. |
| `partial(func, *args, **keywords)` | Returns a callable closure. Call-site keywords override stored keywords; positional and keyword-star forwarding work. It is not a `functools.partial` instance and has no `.func`/`.args`/`.keywords`. |
| `wraps(wrapped)` | Identity decorator. Scute functions have no writable metadata, so no metadata is copied; `assigned`/`updated` keyword arguments are not accepted. |

`cmp_to_key`, `lru_cache`, `cache`, `update_wrapper` and `singledispatch` are
absent.

## 9. `itertools`

Pinned pure-Python subset, lazily implemented with generators.

| Name | Behaviour |
|------|-----------|
| `count(start=0, step=1)` | Infinite lazy counter. |
| `repeat(object[, times])` | Lazy repeat; omitted `times` is infinite, `None`/non-int is `TypeError`, negative `times` yields nothing. |
| `chain(*iterables)` | Lazy concatenation. `chain.from_iterable` is absent. |
| `islice(iterable, stop)` / `islice(iterable, start, stop[, step])` | Lazy slicing with `None` bounds and eager argument validation. |
| `zip_longest(*iterables, fillvalue=None)` | Produces tuples. Each input is materialised with `list()` at first iteration because there is no first-class `iter()` builtin, so infinite inputs hang. |

`product`, `permutations`, `combinations`, `accumulate`, `starmap`, `groupby`,
`tee`, `cycle` and `compress` are absent.

## 10. `collections`

Pinned pure-Python subset.

| Name | Behaviour |
|------|-----------|
| `Counter` | Construction from iterable/mapping/`Counter`/`defaultdict`/keywords; `update`, `subtract`, `elements`, `most_common(n=None)`, `total`, `copy`, `clear`, `get`, `keys`, `values`, `items`; `c[key]` (missing → 0), item assignment/deletion, iteration, `len`, `in`; equality with Counter/defaultdict/dict; `+`, `-`, `&`, `|` and in-place forms; unhashable. It is a standalone class, not a dict subclass, so `dict(c)`, `isinstance(c, dict)` and object repr diverge. |
| `defaultdict` | Constructor/factory/initial mapping plus keyword data; `d[key]` through `__missing__`, assignment/deletion, iteration, `len`, `in`; `get`, `setdefault`, `pop`, `keys`, `values`, `items`, `update`, `copy`, `clear`; equality with dict/defaultdict/Counter; unhashable. Standalone class, not a dict subclass. |
| `deque` | Iterable/`maxlen` construction; `append`, `appendleft`, `pop`, `popleft`, `extend`, `extendleft` (self-extension safe), `rotate`, `remove`, `count`, `index`, `reverse`, `clear`, `copy`; integer indexing/assignment/deletion, slice reads return a list, iteration, `len`, `in`, equality with deque; unhashable. `maxlen` is writable rather than read-only. |

`namedtuple` is absent: three-argument `type()` and tuple subclass
construction are not supported, so the import fails with `IMP004`.

## 11. `json`

Pinned pure-Python subset, built on the supported value types.

| Name | Behaviour |
|------|-----------|
| `dumps(obj, *, skipkeys, ensure_ascii, check_circular, allow_nan, indent, separators, sort_keys, **unsupported)` | Serialises dict/list/tuple/str/int/float/bool/None. `indent` (None/int/str), `separators`, `sort_keys`, `skipkeys` and `allow_nan` work; special floats emit `NaN`/`Infinity`/`-Infinity`. `default=`/`cls=` are rejected. Non-ASCII is always emitted as UTF-8 even when `ensure_ascii` is true. |
| `loads(s, *, **unsupported)` | Parses the same types; `\uXXXX` escapes up to U+00FF, with larger escapes/surrogates/unknown escapes raising `JSONDecodeError`. `object_hook`/`parse_*` are rejected. |
| `JSONDecodeError` | Exception with `msg`, `doc`, `pos`. |

`dump`/`load` are absent because there are no file objects. Circular detection
is a 200-level nesting cap; float parsing inherits the documented `float()`
limits. Rejected keyword arguments raise explicitly rather than being ignored.

## 12. `re`

Pinned pure-Python backtracking engine. Patterns are re-parsed per call.

| Name | Behaviour |
|------|-----------|
| `compile`, `match`, `search`, `fullmatch`, `findall`, `finditer`, `sub`, `subn`, `split`, `escape` | `compile` returns a `Pattern`; match operations return `Match` or `None`. |
| Syntax | Literals, `.`, character classes/ranges/negation, `^`, `$`, `\A`, `\Z`, `\b`, `\d`/`\D`, `\w`/`\W`, `\s`/`\S`, capturing/non-capturing/named groups, alternation, greedy/lazy `*`, `+`, `?`, `{m}`, `{m,}`, `{m,n}`. |
| `Match` | `group`, `groups`, `groupdict`, `start`, `end`, `span`. |
| `error` | Raised for unsupported syntax. |

ASCII-only classes; no flags/case-insensitivity, lookaround, backreferences,
conditional groups, inline flags or possessive quantifiers. Empty matches
advance one code point. Quantifier/alternation ordering follows the engine's
leftmost-backtracking order.

## 13. `pathlib`

Pinned pure-Python POSIX path type.

| Name | Behaviour |
|------|-----------|
| `PurePosixPath`, `PurePath`, `PosixPath`, `Path` | Constructor joining, `joinpath`, `/` and right-hand `/`. |
| Properties | `name`, `suffix`, `suffixes`, `stem`, `parent`, `parents`, `parts`, `anchor`, `drive`, `root`, `is_absolute`. |
| Methods | `with_name`, `with_suffix`, `with_stem`, `as_posix`, `str`, `repr`, equality and hashing. |

POSIX-only; `parents` is a tuple, leading `//` collapses to `/`, and `repr`
prints `PurePosixPath(...)`. Filesystem methods (`cwd`, `home`, `exists`,
`open`, `read_text`, `glob`, `resolve`, `stat`, ...) are absent.

## 14. `dataclasses`

Pinned pure-Python decorator subset.

| Name | Behaviour |
|------|-----------|
| `dataclass`, `field`, `Field`, `fields`, `asdict`, `astuple`, `replace`, `is_dataclass`, `MISSING` | Generates `__init__`, `__repr__` and `__eq__`; supports defaults and `field(default=...)`/`field(default_factory=...)`. Nested dataclasses and containers format correctly. |

Requires an explicit `__annotations__` mapping because executable annotation
storage is not available. `frozen`, `slots`, `order`, `unsafe_hash`, `kw_only`
and `weakref_slot` raise explicit `TypeError`. The generated `__init__` uses
`*args/**kwargs` rather than a real signature, `default_factory` supports the
common builtin types, and generated repr uses `__name__`.

## 15. Import interaction

- Local absolute modules/packages (`import helper`, `from pkg import name`,
  `import pkg.mod`) and the built-in modules above share one resolver. The
  entry directory and `Options.SearchPaths` are searched first; built-in and
  embedded pure-Python modules take precedence only when no local file or
  package has that name.
- `__init__.py` packages, submodules/subpackages, relative imports and
  `__path__` are supported after P7.29. Namespace packages use the first
  search-path portion.
- `from math import *` and other star imports from built-in modules are
  rejected explicitly. Embedded pure-Python modules keep the built-in
  no-star-import rule. Star imports from local modules remain supported.
- A module outside the subset is an `IMP001` diagnostic naming the search path
  and the documented subset; it never falls back to the host interpreter.

## 16. Testing

- Differential fixtures: `native_stdlib.py` compares the documented
  `sys`/`math`/`os`/`builtins` surface with CPython; `native_time.py` checks the
  time relations; `native_format_specs.py` covers `.Nf` formatting;
  `native_stdlib_batch1.py` covers `collections`/`itertools`/`functools` and
  `native_instance_protocol.py` covers instance iteration and item hooks;
  `native_stdlib_batch2.py` covers `json`/`re`/`pathlib`/`dataclasses`.
- Native tests: `internal/native/stdlib_runtime_test.go` covers real results,
  first-class math functions, wrong arity/type errors, missing modules, missing
  imports, star-import rejection and unknown attributes.
  `internal/native/stdlib_pure_runtime_test.go` covers the embedded module
  surface and explicit errors; `internal/stdlib/stdlib_test.go` checks the
  embedded registry; `internal/native/stdlib_batch2_runtime_test.go` covers the
  batch-2 surface and repr/str hooks.
  `internal/native/time_format_runtime_test.go` covers clocks, aliases and
  fixed-format specs.
- The fixtures are part of the per-area conformance report in P7.33.
