# Migrating CPython programs to Scute

This guide is for taking an existing Python 3.12 script or project and trying it
under Scute. Scute compiles a **measured subset** of Python 3.12 to native
executables; it is not a drop-in replacement for CPython today. Nothing here
overrides the sources of truth:

- [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md) — feature-by-feature execution
  status of the native backend;
- [COMPATIBILITY.md](COMPATIBILITY.md) — deliberate divergences from CPython;
- [STDLIB.md](STDLIB.md) — the pinned standard-library subset;
- [CONFORMANCE.md](CONFORMANCE.md) — what the differential harness measures and
  what it does not prove;
- [PHASE9_REPORT.md](PHASE9_REPORT.md) — current measured evidence;
- [PHASE7_REPORT.md](PHASE7_REPORT.md) — Phase 7 close-out.

**Measured baseline (Phase 9, macOS/arm64, CPython 3.12.16):**
77/77 differential fixtures pass with 0 skips, and the 50-program curated corpus
has 46 exact CPython matches, 4 documented boundaries and 0 defects. Those
numbers describe those suites on that host; they are not a compatibility
percentage. See [PHASE9_REPORT.md](PHASE9_REPORT.md) for the full result and
reproduction commands.

---

## 1. Supported subset at a glance

The authoritative matrix is [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md) and the
runtime/ABI detail is in [NATIVE.md](NATIVE.md). In summary, the native backend
currently supports:

- **Core values and control flow:** module-level code; `int` (with exact big
  integers), `float`, `bool`, `None`, `str`, `list`, `tuple`, `dict`, `set`,
  `range`; assignment/unpacking, slicing; `if`/`elif`/`else`,
  `while`/`for` with `break`/`continue`/`else`; comprehensions and lazy
  generator expressions; `match`.
- **Functions and closures:** positional/keyword/default/keyword-only/`*args`/
  `**kwargs` binding, closures and `nonlocal`, recursion, indirect calls,
  lambdas, function/class decorators.
- **Classes and operators:** classes/instances, bound methods,
  descriptors/properties/`__slots__`, inheritance with C3 MRO and `super()`,
  metaclasses and class hooks, operator overloading with `NotImplemented`,
  introspection (`type`, `isinstance`, `issubclass`, `getattr`/`setattr`/
  `delattr`, `vars`, `dir`, `__dict__`, `__getattribute__`).
- **Exceptions and cleanup:** built-in and user exception classes,
  `try`/`except`/`else`/`finally`, `raise ... from`, implicit/explicit
  chaining, `ExceptionGroup`/`except*`, `add_note`, `with`/context managers,
  CPython-shaped uncaught traceback frames with exit status 1.
- **Generators and async:** generators with `yield`, `yield from`, `send`,
  `throw`, `close`; single-shot coroutines with `await`; async generators,
  `async for`, `async with` and async comprehensions under a synchronous
  driver (no scheduler, timers or event loop).
- **Imports and standard library:** local modules, `__init__.py` packages,
  relative imports and namespace packages compiled into the artifact; pinned
  native `sys`, `math`, `os`, `time`, `builtins` and pinned pure-Python
  `collections`, `itertools`, `functools`, `json`, `re`, `pathlib`,
  `dataclasses`, `bisect`, `heapq`, `string`, `textwrap` and `statistics`
  subsets. See [STDLIB.md](STDLIB.md) for every available name.
  There is **no host Python fallback** and no third-party or C-extension
  support.

Unsupported constructs are intended to fail with an explicit
`native: ... not supported yet` error or another clear diagnostic; if you find
one that silently misbehaves, report it as a bug (see
`CONTRIBUTING.md`).

---

## 2. Checking, building and running

Build Scute from source (no tagged releases exist yet); see
[README.md](../README.md) and [RELEASES.md](RELEASES.md) for installation.
Producing or running a program needs `clang`; `scute check` does not.

```sh
scute check program.py          # source, lexer, parser, semantic analysis only
scute build program.py          # produce ./program native executable
scute build program.py -o app   # choose the output path
scute compile program.py -o app # alias for build
scute run program.py            # build a temporary executable and run it
scute run -I lib program.py     # add an import search root
PYTHONPATH=lib scute run program.py
echo 'print("hi")' | scute check -
```

Exit codes: `0` success, `1` compilation failure, program runtime error,
unreadable input, toolchain failure or internal error, and `2` invalid CLI
usage. `scute run` forwards the program's exit status. Program arguments for
`scute run` are not forwarded yet, and compiled programs do not receive a
usable `sys.argv` (see [STDLIB.md](STDLIB.md)).

Useful workflow for a migration attempt:

1. `scute check program.py` first. This catches unsupported syntax/semantic
   issues without needing `clang`.
2. `scute run program.py` on a validated target. macOS/arm64 is the primary
   validated path; macOS/amd64 (Rosetta), Linux arm64/amd64 and Windows
   amd64/arm64 (PE, in CI) are exercised. To produce an executable for another target, use
   `scute build --target OS/ARCH` with clang and LLVM lld. See
   [NATIVE.md](NATIVE.md) and [RELEASES.md](RELEASES.md).
3. Compare behavior against CPython 3.12 on the same inputs. The harness in
   [CONFORMANCE.md](CONFORMANCE.md) is the model: compare stdout, stderr and
   exit status.

---

## 3. Diagnosing unsupported features and errors

Scute fails in four distinct ways ([NATIVE.md](NATIVE.md) §9):

| Stage / kind | Typical signal | What to do |
|--------------|----------------|------------|
| Source, lexical, parse or semantic error | Spanned diagnostic with `SRC`/`LEX`/`PAR`/`SEM` code, file:line:column, exit 1 | Fix the Python error. `scute check` reports these without `clang`. |
| Unsupported native construct | `native: ... not supported yet` before `clang` runs, exit 1 | The construct is outside the current subset. Look for an alternative supported form or report/avoid it. |
| Python exception at run time | Caught by `try`/`except`/`except*`, or uncaught report on stderr with exit 1 | Normal Python semantics for documented exception families; see §5 for traceback and fatal-error gaps. |
| Operational/toolchain error | Captured `clang` output, missing `clang`, unreadable file | Install `clang`/fix the environment, `SCUTE_CLANG` if needed. |

Common diagnostics specific to Scute:

- **`IMP001`** — a module outside the pinned subset was imported (or the local
  file/package was not found on the search path). Add roots with
  `-I`/`--import-path` or `PYTHONPATH` for pure-Python code that fits the
  supported language subset; check [STDLIB.md](STDLIB.md). Native extension
  packages (for example `pygame`) are not available.
- **`IMP006`** — a module resolves only to a native extension file
  (`.so`/`.pyd`/`.dylib`/ABI-tagged). Scute does not load CPython binary
  extensions; Phase 11 tracks the FFI boundary and a Scute-native `pygame`
  layer.
- **`IMP004` / missing-attribute errors** — a name exists in CPython's module
  but not in Scute's pinned subset (for example `collections.namedtuple`,
  `functools.lru_cache`, `sys.argv`, `os.path`). See [STDLIB.md](STDLIB.md).
- **Explicit runtime `NotImplementedError`** — for example `open()` or dynamic
  `%` string formatting. These are deliberate boundaries, not bugs.

Start by isolating the failing construct in a small file and running
`scute check` / `scute run` on it. A `native:` message tells you the backend
recognized the construct and refused it; a wrong answer or crash on a supported
construct is a bug worth reporting.

---

## 4. Common divergences to expect

The complete list with rationale and impact is
[COMPATIBILITY.md](COMPATIBILITY.md). The ones most likely to bite a CPython
migration are:

### Language and runtime behavior

- **No memory reclamation.** There is no reference counting or tracing GC.
  Lists/tuples/dicts/sets/strings use a bump allocator that maps fresh chunks
  and never frees; floats use a fixed 65,536-cell pool. Long-running allocation
  loops grow the process, and pool or mapping exhaustion raises `MemoryError`.
  See [NATIVE.md](NATIVE.md) §11 and [COMPATIBILITY.md](COMPATIBILITY.md) §1.
- **`print` is positional-only.** One or more positional arguments separated by
  single spaces; `sep`, `end`, `file`, `flush` and keyword arguments are not
  supported.
- **Strings and formatting.** Strings are UTF-8 byte strings; length/indexing/
  slicing/iteration use code points, comparison is byte-oriented. `%` string
  formatting is unsupported (explicit error). Only `.[0-9]f` f-string format
  specs are supported, and tie rounding can differ in the last digit; other
  specs are refused. `upper()`/`lower()` are ASCII-only. See
  [COMPATIBILITY.md](COMPATIBILITY.md) §1 and [STDLIB.md](STDLIB.md) §7.
- **Containers.** Dict views (`keys`/`values`/`items`) and `enumerate`/`zip`/
  `reversed` are eager lists, not view/iterator objects; their repr/type
  differ. Sets iterate/print in insertion order rather than CPython hash order.
  Dict/set lookup is linear and equality-based; unhashable keys raise
  `TypeError`, and `__hash__`/`hash()` are not used for lookup. `sorted` has no
  `key`/`reverse`. Augmented assignment on a container rebinds the name instead
  of mutating in place (`a |= b` on a dict/list/set leaves aliases pointing at
  the old object). See [COMPATIBILITY.md](COMPATIBILITY.md) §1.
- **Built-ins as values.** `builtins.len(...)` works via `import builtins`, but
  `from builtins import len`, storing a builtin as a value or calling it
  indirectly is an error. Built-in method values that escape a direct
  `obj.method(...)` call are refused.
- **Imports are static and local.** `import`/`from ... import` resolves local
  `.py` modules/packages and the pinned stdlib at compile time; there are no
  `sys.path`/`sys.modules` objects, no `sys.argv`, no circular imports
  (rejected), and no host site-packages or third-party packages. Unreachable
  imports are still compile-time diagnostics. Namespace `__path__` uses the
  first search-path portion. See [COMPATIBILITY.md](COMPATIBILITY.md) §2 and
  [STDLIB.md](STDLIB.md) §15.
- **No file I/O or process/environment APIs.** `open()` is explicitly
  unsupported; `os` exposes platform constants only, `pathlib` is pure-path
  only, `json` has no `dump`/`load`. `time` has `time`/`perf_counter`/
  `monotonic` only (`perf_counter` and `monotonic` currently alias wall-clock
  time, so they are not guaranteed monotonic), and there is no `sleep`,
  formatting or timezone support. See [STDLIB.md](STDLIB.md).
- **No threads, GIL, `asyncio`, timers or C extensions.** `async`/`await`
  works under a synchronous driver; every await completes synchronously. There
  is no event loop, `asyncio`, `threading` or scheduler. Custom `__await__` and
  generator-based coroutines are explicit errors. Native CPython extensions are
  out of scope.
- **Exceptions and tracebacks.** Uncaught exceptions print CPython-shaped
  `File "...", line N, in name` frames and `Type: message`, cause chains and
  notes, and exit 1. Source-line echo, column markers, `__traceback__`/frame/
  code objects and generator frames are absent; explicit re-raise of an existing
  instance records only the new raise site; uncaught `ExceptionGroup` prints one
  summary line rather than CPython's nested `|` tree. Exception-subclass
  `__str__`/`__repr__`/`__slots__` overrides are ignored and `KeyError` uses the
  generic `str(args)` form. Unhashable-key errors and exhausted
  `next()`/`StopIteration` are still fatal rather than catchable. See
  [COMPATIBILITY.md](COMPATIBILITY.md) §2.
- **Objects and introspection.** Metaclass `__call__`/`__getattribute__`,
  class-header `**kwargs`, user `__new__`, custom `__prepare__` mappings,
  callable proxy instances, unary operator dunders, nested ordering of
  instances and `sorted`/`min`/`max` on instances are unsupported. `inspect`,
  bound-method `repr`/`__func__`/`__self__`, generator/module `type()`, class
  `__dict__` assignment, `__index__` in indices/slices/`range`, `__del__`,
  weak references and `id()` compatibility are absent or limited. Class
  `__qualname__` is the plain class name, not `outer.<locals>.C`. See
  [COMPATIBILITY.md](COMPATIBILITY.md) §1.
- **Numerics.** `int(s, base)`, `hex`/`oct`/`bin`, `int()` of huge finite
  floats, non-integral/infinite float exponents and subnormal float floor/mod
  are explicit errors; `float ** int` beyond `|exp|` 1024 can differ by one
  ulp; float-power overflow yields `inf` instead of `OverflowError`; some huge
  float reprs choose a one-digit-longer spelling; big-integer results are
  capped at 2048 limbs / 65536-bit exponents; `range` arguments must fit the
  tagged range. See [COMPATIBILITY.md](COMPATIBILITY.md) §1 and §2.
- **Recursion uses the native stack.** There is no Python recursion-limit check
  yet; very deep recursion can exhaust the process stack.
- **No identity/interning guarantee.** `is` and `id()` are not yet a
  compatibility claim (identity is handle identity; small-integer/string
  interning rules are not implemented).

### Standard-library subset reminders

The pinned modules are deliberately small; [STDLIB.md](STDLIB.md) lists every
available name and gap. Highlights that commonly require code changes:

- `math`: constants plus `sqrt`, `fabs`, `floor`, `ceil`, `trunc`, `isnan`,
  `isinf`, `copysign` (no trig/log/exp, no `pow`/`gcd`/`factorial`). No libm.
- `sys`: version/platform facts only (no `argv`, `path`, `modules`, `exit`,
  streams, recursion-limit functions).
- `os`: constants only; no `os.path`, `getcwd`, `environ`, file/dir operations.
- `functools`: `reduce`, `partial`, identity `wraps` only.
- `itertools`: `count`, `repeat`, `chain`, `islice`, `zip_longest` only.
- `collections`: `Counter`, `defaultdict`, `deque` as standalone classes (not
  dict subclasses); no `namedtuple`.
- `json`: `dumps`/`loads`/`JSONDecodeError` only, no file I/O, `default=`/`cls=`,
  only small `\uXXXX` escapes; non-ASCII always emitted as UTF-8.
- `re`: basic patterns/groups/quantifiers; no flags, lookaround,
  backreferences, inline flags or Unicode classes.
- `pathlib`: pure POSIX path helpers only, no filesystem methods.
- `dataclasses`: `dataclass`/`field`/`fields`/`asdict`/`astuple`/`replace`/
  `is_dataclass`/`MISSING`; requires an explicit `__annotations__` mapping;
  no `frozen`/`slots`/`order`/`unsafe_hash`/`kw_only`/`weakref_slot`.

---

## 5. Errors, diagnostics and tracebacks

- **Compiler diagnostics** use `error[CODE]: message`, a file/line/column
  location and optional notes, with stable code families (`SRC`, `LEX`, `PAR`,
  `SEM`, `IMP`). The rendered format is tested by goldens; see
  [ARCHITECTURE.md](ARCHITECTURE.md) §4.
- **Unsupported backend constructs** fail before `clang` runs with
  `native: ... not supported yet` and exit 1; there is no silent fallback.
- **Toolchain failures** (missing/failing `clang`) are operational errors with
  captured compiler output and exit 1, not Python diagnostics. Set
  `SCUTE_CLANG` to choose a compiler.
- **Uncaught Python exceptions** report frames in the form
  `File "...", line N, in name`, chaining and notes, then `Type: message`, and
  exit 1. Unlike CPython, there is no source-line echo or `^^^^` column marker,
  no `__traceback__` object available to code, and uncaught exception groups
  are flattened to one summary line. Compile-time display filenames/lines come
  from the source files you pass to Scute; run `scute run` from the directory
  your paths are written for so traceback and diagnostic paths are useful.

---

## 6. Performance and memory notes

- **Compilation model.** `scute build`/`compile`/`run` emit textual LLVM IR and
  invoke `clang` + the platform linker each time; expect a C-toolchain compile
  step per build. Optimised and unoptimised builds agree on all 77 fixtures and
  50 corpus programs (see [PERFORMANCE.md](PERFORMANCE.md) and
  [PHASE9_REPORT.md](PHASE9_REPORT.md)). `scute check` is pure Go and does not
  need the toolchain.
- **Runtime speed.** The native backend compiles to machine code, but don't
  assume CPython-relative speedups: the assembly runtime helper layer, linear
  dict/set lookup (equality-based), eager list views, absence of hash indexing
  and coarse inline-cache invalidation can make some workloads slower than
  expected. Phase 8 added constant folding, DCE, selective inlining, loop
  rotation and inline caches; published measurements live in
  [PERFORMANCE.md](PERFORMANCE.md) and benchmark policy in
  [PERFORMANCE_TRACKING.md](PERFORMANCE_TRACKING.md). Benchmark your actual
  workload instead of extrapolating from microbenchmarks.
- **Memory.** Storage is not reclaimed: lists/tuples/dicts/sets/strings grow by
  bump allocation over mapped chunks, and floats come from a fixed 65,536-cell
  pool. Container growth allocates replacement storage and leaves an
  unreachable old record; aliases follow a superseded header. `__del__`,
  weak references and finalizers are unsupported. Long-running allocation-heavy
  loops will grow memory until the process ends; design around bounded data or
  stay on CPython for long-running services.
- **Recursion.** Recursion uses the native stack with no Python recursion-limit
  check; deep recursion can crash instead of raising `RecursionError` (container
  representation/equality/ordering do cap nesting at depth 100 and raise
  `RecursionError`).
- **No concurrency.** No GIL, threads, timers, `asyncio` or I/O suspension; all
  `await`s complete synchronously under the documented driver.
- **Generated executables.** They are platform- and toolchain-specific, link
  the hand-written assembly runtime with no libc calls (only the platform
  loader/libSystem on macOS), and are not promised to be byte-reproducible or
  portable between machines/toolchains. See [NATIVE.md](NATIVE.md) and
  [STABILITY.md](STABILITY.md).

---

## 7. Practical migration checklist

1. **Confirm the target platform** is validated: macOS/arm64 is the primary
   validated target; macOS/amd64 (Rosetta), Linux arm64/amd64 and Windows
   amd64/arm64 (PE, in CI) are executed. Cross-target compilation is available
   with `--target OS/ARCH`.
2. **Run `scute check` first** on each entry module and fix `SRC`/`LEX`/`PAR`/
   `SEM`/`IMP` diagnostics. Compilation is static across local imports, so
   fix the whole import graph.
3. **Inventory imports** against [STDLIB.md](STDLIB.md). Replace file I/O
   (`open`, `json.dump`/`load`, `pathlib` filesystem methods), `sys.argv`,
   `os.environ`, `time.sleep`, `threading`, `asyncio`, `typing`, third-party
   packages and C extensions. These are hard boundaries today.
4. **Remove unsupported syntax/features:** `%` string formatting, f-string
   specs other than `.[0-9]f`, `int(s, base)`/`hex`/`oct`/`bin`, star-expanded
   call arguments (`f(*xs)`, `f(**d)`), unary operator dunders, metaclass
   `__call__`, class-header `**kwargs`, custom `__await__`, `inspect`.
5. **Find runtime-difference hazards** listed in [COMPATIBILITY.md](COMPATIBILITY.md):
   `print` keyword options, set ordering, dict view behavior, eager
   `enumerate`/`zip`/`reversed`, container in-place augmentation aliasing,
   `sorted(key=...)`, ASCII-only case folding, traceback introspection,
   identity/`id()`, recursion depth and missing GC.
6. **Run the program under both CPython 3.12 and `scute run`** with the same
   inputs and compare stdout, stderr and exit status. Expect explicit
   `native: ... not supported yet` errors for anything outside the subset and
   fix the code or defer that path.
7. **Check memory behavior** for allocation-heavy or long-running loops;
   remember float cells are capped and never freed.
8. **Re-run `scute check`/`tests` after each change.** When a boundary blocks
   you, record the precise diagnostic and the minimal reproducer; the project
   tracks capability gaps per feature in [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md)
   and the roadmap in [ROADMAP.md](../ROADMAP.md).

For reproducibility evidence and what pass counts mean, read
[CONFORMANCE.md](CONFORMANCE.md) and [PHASE7_REPORT.md](PHASE7_REPORT.md). For
what you can rely on across Scute versions, read [STABILITY.md](STABILITY.md).
