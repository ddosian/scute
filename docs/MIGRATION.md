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
- [PHASE11_REPORT.md](PHASE11_REPORT.md) — Phase 11 close-out evidence;
- [PHASE9_REPORT.md](PHASE9_REPORT.md) — historical Phase 9 measurement;
- [PHASE7_REPORT.md](PHASE7_REPORT.md) — Phase 7 close-out.

**Measured baseline (Phase 11 manifest, macOS/arm64, CPython 3.12.16):**
77/77 differential fixtures remain the conformance suite (0 skips) and the
50-program curated corpus manifest records 47 expected exact CPython matches,
3 documented boundary failures (`boundary_format_spec`, `boundary_int_base`,
`boundary_percent_format`) and 0 defects; `boundary_file_io` now passes after
file I/O landed. Those numbers describe those suites on that host; they are not
a compatibility percentage. See `tests/corpus/manifest.json`,
[CONFORMANCE.md](CONFORMANCE.md) and the historical [PHASE9_REPORT.md](PHASE9_REPORT.md)
for reproduction commands and earlier evidence.

---

## 1. Supported subset at a glance

The authoritative matrix is [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md) and the
runtime/ABI detail is in [NATIVE.md](NATIVE.md). In summary, the native backend
currently supports:

- **Core values and control flow:** module-level code; `int` (with exact big
  integers), `float`, `bool`, `None`, `str`, `bytes`, `bytearray`, `list`,
  `tuple`, `dict`, `set`, `range`; assignment/unpacking, slicing;
  `if`/`elif`/`else`, `while`/`for` with `break`/`continue`/`else`;
  comprehensions and lazy generator expressions; `match`. Bytes/bytearray
  support UTF-8/ASCII/Latin-1 codecs with `strict`/`ignore`/`replace` and the
  documented method subset (no `memoryview` or unlisted codecs/methods).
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
  relative imports, PEP 420 namespace packages (all portions exposed in
  `__path__`), installed pure-Python packages on `-I`/`--import-path` or
  `PYTHONPATH` roots, and embedded pure-Python packages compiled into the
  artifact. `sys.path` is a runtime snapshot of the effective compile-time
  search roots; `sys.modules` is shared and mutable; `__import__` and
  `importlib.import_module` dispatch over compiled/built-in modules (literal
  targets are discovered, non-literal dynamic imports compile all embedded
  pure-Python built-ins; reload is unsupported). Native built-ins `sys`
  (including `argv`/streams/path/modules), `math` (CPython 3.12 surface except
  `sumprod`; host libm required, unavailable on Windows/cross-math builds),
  `os` (filesystem/environment/stat and `os.path` via `posixpath`),
  `time` (`sleep` and ns clocks; Darwin monotonic aliases wall clock),
  `builtins` and the compiler-declared `_sdl2` SDL2 FFI binding. Embedded
  pure-Python `collections` (with `collections.abc`/`OrderedDict`),
  `itertools`, `functools`, `json`, `re`, `pathlib`, `dataclasses`, `bisect`,
  `heapq`, `string`, `textwrap`, `statistics`, `importlib`, `io`, `csv`,
  `posixpath`/`os.path`, `abc`, `enum`, `types`, `typing`, `datetime`, and a
  Scute-native `pygame` compatibility package over `_sdl2` (subset: Rect,
  Color, 32-bit Surface, headless-capable display, events, time/Clock, draw,
  BMP-only image, key/mouse; `font`/`mixer` fail explicitly because
  SDL2_ttf/SDL2_mixer are not bound, and non-BMP images need SDL2_image).
  File I/O (`open`, file/stream objects, `print` `sep`/`end`/`file`/`flush`)
  and `os`/environment/stat primitives run over a target-aware host bridge
  (POSIX libc on macOS/Linux; kernel32 on Windows). See [STDLIB.md](STDLIB.md)
  for every available name and divergence.
  There is **no host Python fallback**, no loading of CPython binary
  extensions, and no arbitrary Python FFI declaration support: only the
  compiler-owned `_sdl2` binding and Scute-native `pygame` subset exist.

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
scute check program.py          # source, lexer, parser and semantic analysis only
scute build program.py          # produce ./program native executable
scute build program.py -o app   # choose the output path
scute compile program.py -o app # alias for build
scute run program.py            # build a temporary executable and run it
scute run -I lib program.py arg1 arg2  # import root + program arguments
scute run --library-path /opt/sdl2 program.py
PYTHONPATH=lib scute run program.py
SCUTE_LIBRARY_PATH=/opt/sdl2 scute run program.py
echo 'print("hi")' | scute check -
```

Exit codes: `0` success, `1` compilation failure, program runtime error,
unreadable input, toolchain failure or internal error, and `2` invalid CLI
usage. `scute run` forwards the program's exit status and arguments after
`FILE` verbatim as the program's command-line arguments; compiled binaries
receive their real command line in `sys.argv` (Windows uses a simple
quote/whitespace split). `-I`/`--import-path` and `PYTHONPATH` add import
search roots; `--library-path` and `SCUTE_LIBRARY_PATH` add native FFI library
roots. `scute check` never opens FFI libraries and needs no toolchain;
`build`/`compile` record library roots and link loader support without opening
libraries, which happens only when a compiled program imports an FFI-backed
module at run time.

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
| Source, lexical, parse, semantic or import error | Spanned diagnostic with `SRC`/`LEX`/`PAR`/`SEM`/`IMP` code, file:line:column, exit 1 | Fix the Python/import error. `scute check` reports `SRC`/`LEX`/`PAR`/`SEM` without `clang`; `IMP` diagnostics are produced by `build`/`compile`/`run`. |
| Unsupported native construct | `native: ... not supported yet` before `clang` runs, exit 1 | The construct is outside the current subset. Look for an alternative supported form or report/avoid it. |
| Python exception at run time | Caught by `try`/`except`/`except*`, or uncaught report on stderr with exit 1 | Normal Python semantics for documented exception families; see §5 for traceback and fatal-error gaps. |
| Operational/toolchain error | Captured `clang` output, missing `clang`, unreadable file | Install `clang`/fix the environment, `SCUTE_CLANG` if needed. |

Common diagnostics specific to Scute:

- **`IMP001`** — a module outside the pinned subset was imported, or a local
  literal dynamic-import target was not found on the search path. Add roots
  with `-I`/`--import-path` or `PYTHONPATH` for pure-Python code that fits the
  supported language subset; check [STDLIB.md](STDLIB.md). Missing modules at
  runtime (dynamic names) raise `ModuleNotFoundError`; non-literal dynamic
  imports can only reach modules already compiled into the artifact or built
  in. CPython binary extensions are still unavailable.
- **`IMP006`** — a module resolves only to a CPython native extension file
  (`.so`/`.pyd`/`.dylib`/ABI-tagged). Scute does not load CPython binary
  extensions, including upstream `pygame` wheels. The compiler-owned `_sdl2`
  SDL2 FFI binding and Scute-native `pygame` subset are available instead;
  missing SDL2 at run time raises a catchable `ImportError` naming the
  candidates/search roots/target.
- **`IMP007`** — a module's statically declared `__all__` names an export the
  module does not define; fix the `__all__` list or module globals.
- **`IMP004` / missing-attribute errors** — a name exists in CPython's module
  but not in Scute's pinned subset (for example `collections.namedtuple`,
  `functools.update_wrapper`, `typing.NamedTuple`, `pygame.transform`,
  `math.sumprod`). See [STDLIB.md](STDLIB.md).
- **Explicit runtime `NotImplementedError` / `ImportError`** — for example
  `importlib.reload()`, `abc.ABC.register()` virtual registration, missing
  SDL2 libraries/symbols (`_sdl2` import), `pygame.font` (`SDL2_ttf`),
  `pygame.mixer` (`SDL2_mixer`) and non-BMP `pygame.image` formats
  (`SDL2_image`). Unsupported compile-time syntax/constructs (for example `%`
  string formatting, format specs beyond `.[0-9]f`, `int(s, base)` or `f(*xs)`)
  fail with `native: ... not supported yet` before `clang` runs. These are
  deliberate boundaries, not bugs.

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
- **Print/file details.** `print` supports `sep`, `end`, `file` and `flush`;
  `sep`/`end` must be strings (`None` is rejected) and unknown keywords or
  starred calls are compile-time errors. `open()` is unbuffered over the host
  bridge (`flush()` is a no-op, `tell()` is exact), rejects `buffering` other
  than `-1`, rejects `newline`/`closefd`/`opener` and starred arguments, and
  requires `str` paths (no bytes paths/`__fspath__`). Text reads preserve
  `\r\n`; codecs are UTF-8/ASCII/Latin-1 with `strict`/`ignore`/`replace`.
- **Strings, bytes and formatting.** Strings are UTF-8 byte strings;
  length/indexing/slicing/iteration use code points, comparison is
  byte-oriented, `upper()`/`lower()` are ASCII-only and embedded NULs are not
  reliably supported. Bytes/bytearray support byte 0..255 indexing/iteration,
  cross-kind equality/ordering, the documented methods and only the three
  codecs above (no `memoryview`, no stepped bytearray slice deletion, no
  unlisted codecs/methods). `%` string formatting is unsupported (explicit
  error). Only `.[0-9]f` f-string format specs are supported, and tie rounding
  can differ in the last digit; other specs are refused. See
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
- **Imports compile modules into the artifact; runtime import state is
  frozen.** `import`/`from ... import` resolves local `.py` modules/packages,
  namespace packages (all portions exposed in `__path__`) and pinned/embedded
  stdlib at compile time; `sys.path` is a mutable snapshot of the effective
  search roots but mutating it does not alter resolution, `sys.modules` is a
  shared dict with override semantics, and `__import__`/`importlib.import_module`
  can only resolve modules compiled into the artifact or built-ins. Static
  cycles are rejected. There is no host Python fallback, no CPython binary
  extension loader (IMP006), no finder/spec/reload API, and non-literal
  dynamic imports compile all embedded pure-Python built-ins but cannot pull in
  arbitrary local files at run time. See [COMPATIBILITY.md](COMPATIBILITY.md) §2
  and [STDLIB.md](STDLIB.md).
- **File/OS/bytes/time/math differences.** `open`, `os` filesystem/environment/
  stat, `os.path`, `json`/pathlib filesystem methods and `time.sleep`/ns clocks
  now exist, but paths must be `str` (no `__fspath__`/bytes paths), there is no
  userspace buffering/newline translation, `os.stat` timestamps are integer
  seconds (Windows zeros inode/dev/nlink/uid/gid/times), `os.environ` direct
  mapping writes do not update the OS environment, and there is no `lstat`,
  `chmod`, process control or Windows `ntpath` support. On Darwin
  `time.monotonic`/`perf_counter` alias the wall clock (microsecond
  resolution); Linux/Windows use real monotonic clocks (Windows ms granularity).
  `math` covers CPython 3.12 math except `sumprod`, calls host libm for
  extended helpers, computes `log(x, base)` by division, requires libm (so it
  fails explicitly on Windows or non-host cross builds), and `abc`/`enum`/
  `typing`/`datetime`/`io`/`csv`/`posixpath`/`re`/`functools`/`itertools`/
  `collections` have the pinned-subset gaps listed in [STDLIB.md](STDLIB.md).
  See [COMPATIBILITY.md](COMPATIBILITY.md) §1.
- **No threads, GIL, `asyncio`, timers, callbacks or CPython extensions.**
  `async`/`await` works under a synchronous driver; every await completes
  synchronously. There is no event loop, `asyncio`, `threading` or scheduler.
  Custom `__await__` and generator-based coroutines are explicit errors.
  CPython binary extensions are not loadable; the only native extension seam is
  the compiler-owned `_sdl2` SDL2 FFI binding with the Scute-native `pygame`
  subset (32-bit RGBA surfaces, BMP-only images, headless dummy display by
  default, no font/mixer because SDL2_ttf/SDL2_mixer are not bound, no
  callbacks/GIL, no arbitrary Python FFI declarations). Missing SDL2 libraries
  raise catchable `ImportError` at import; use `--library-path`/`SCUTE_LIBRARY_PATH`
  to select roots.
- **Exceptions and tracebacks.** Uncaught exceptions print CPython-shaped
  `File "...", line N, in name` frames (including generator frames) and
  `Type: message`, cause chains and notes, and exit 1. Source-line echo, column
  markers, `__traceback__`/frame/code objects and `gi_frame`/`gi_code`/
  `gi_yieldfrom` are absent; explicit re-raise of an existing instance records
  only the new raise site; uncaught `ExceptionGroup` prints one summary line
  rather than CPython's nested `|` tree. Exception-subclass
  `__str__`/`__repr__`/`__slots__` overrides are ignored and `KeyError` uses the
  generic `str(args)` form. Most runtime failures, including unhashable-key
  errors and exhausted `next()`/`StopIteration`, travel the catchable
  cooperative channel; a few legacy arity paths (for example some `time`
  calls) still exit through the fatal error path. See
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

- `math`: constants and the CPython 3.12 function surface except `sumprod`,
  including trig/log/exp/gamma/erf/hypot/fsum/prod/dist/isclose/gcd/lcm/
  factorial/comb/perm/isqrt/isfinite/modf/frexp/ldexp/nextafter/ulp. Any math
  import is marked as needing host libm (Linux `-lm`); Windows targets and
  non-host cross-compiled math programs fail explicitly. `math.log(x, base)`
  divides logs; no `sumprod`.
- `sys`: version/platform facts plus mutable `path` snapshot, shared `modules`,
  real `argv`, `stdin`/`stdout`/`stderr` text streams; no `exit`,
  recursion-limit functions, `_getframe`, tracing or profile hooks.
- `os`/`os.path`: constants, `environ` (plain dict; direct writes not synced
  to OS env), `getcwd`/`chdir`/`listdir`/`mkdir`/`rmdir`/`remove`/`unlink`/
  `rename`/`replace`/`stat` (10 integer-second fields)/`getenv`/`putenv`/
  `unsetenv`, plus embedded POSIX `posixpath` (`os.path`) path helpers and
  `stat`-based predicates. Paths must be `str`; no bytes paths/`__fspath__`,
  `lstat`, symlink APIs, process control or Windows `ntpath`; Windows `stat`
  zeroes inode/dev/nlink/uid/gid/timestamps.
- `time`: `time`, `perf_counter`, `monotonic`, `time_ns`, `perf_counter_ns`,
  `monotonic_ns`, `sleep`; no `process_time`, `strftime`/`strptime`, timezone
  helpers or `struct_time`. On Darwin `monotonic`/`perf_counter` alias wall
  time (microsecond resolution); Linux uses `CLOCK_MONOTONIC`; Windows uses
  millisecond-granularity `GetTickCount64`.
- `functools`: `reduce`, `partial`, identity `wraps`, `lru_cache` (decorator
  forms, `maxsize`, `typed`), `cache`, `cmp_to_key`, `total_ordering`; no
  `cache_info`/`cache_clear`, `partial` introspection, `update_wrapper` or
  `singledispatch`.
- `itertools`: `count`, `repeat`, `chain`, `islice`, `zip_longest`, `product`,
  `permutations`, `combinations`, `combinations_with_replacement`,
  `accumulate`, `starmap`, `groupby` (groups are lists), `tee` (buffers grow),
  `cycle`, `compress`, `pairwise`, `batched` (including `strict=`); no
  `chain.from_iterable`, `takewhile`, `dropwhile`, `filterfalse`, `zip`
  strict-style variants or other absent combinators.
- `collections`: `Counter`, `defaultdict`, `deque` and `OrderedDict` as
  standalone classes (not dict subclasses), plus `collections.abc` mixins; no
  `namedtuple`, `UserDict`, `ChainMap` or `defaultdict`/`Counter` dict views
  types.
- `json`: `dumps`/`loads`/`dump`/`load`/`JSONDecodeError`; no
  `default=`/`cls=`/object hooks, only `\uXXXX` up to U+00FF, non-ASCII always
  emitted as UTF-8, circular detection by depth 200, float parsing inherits
  `float()` limits.
- `re`: literals/classes/quantifiers, flags `I`/`M`/`S`/`X`/`A`/`U`, groups,
  named groups, numbered/named backreferences, lookahead, `sub`/`subn`/`split`/
  `finditer`; no lookbehind, conditionals, inline flags, possessive
  quantifiers or Unicode classes/case folding; no compile cache; `escape` is
  minimal.
- `pathlib`: POSIX `PurePosixPath`/`Path` only with path joining and
  filesystem methods (`cwd`, `home`, `exists`, `is_dir`, `is_file`, `open`,
  `read_text`/`read_bytes`, `write_text`/`write_bytes`, `stat`, `mkdir`,
  `touch`, `unlink`, `rmdir`, `rename`, `replace`, `iterdir`, `glob`/`rglob`,
  `resolve`/`absolute`, `match`, `as_uri`); no Windows paths, symlink
  resolution (`is_symlink()` false), `newline`/non-default `buffering`,
  `follow_symlinks=False`, or non-relative glob patterns.
- `io`/`csv`: `open` limited to `buffering=-1` and no `newline`, `StringIO`/
  `BytesIO` (no builtin `next()`), csv reader/writer/DictReader/DictWriter and
  dialect registry (reader generators have no `line_num`).
- `abc`/`enum`/`types`/`typing`/`datetime`: `abc` without virtual registration
  and with abstract checks in `ABC.__init__`; `enum` without class iteration/
  `len`/`Cls(value)` lookup and with standalone `IntEnum`/`StrEnum`; `types`
  limited to `SimpleNamespace`/`ModuleType`/`NoneType`/`FunctionType`;
  `typing` runtime metadata only (no `NamedTuple`/`TypedDict`, no annotation
  validation); `datetime` UTC for local/naive operations, fixed offsets only,
  no `strftime`/`strptime`/`isocalendar`/`astimezone`/pickling.
- `dataclasses`: `dataclass`/`field`/`fields`/`asdict`/`astuple`/`replace`/
  `is_dataclass`/`MISSING`; requires an explicit `__annotations__` mapping;
  no `frozen`/`slots`/`order`/`unsafe_hash`/`kw_only`/`weakref_slot`.
- `pygame`: Scute-native subset over `_sdl2` (Rect, Color, 32-bit Surface,
  headless dummy display by default, events, time/Clock, draw, BMP-only image,
  key/mouse); `font` and `mixer` fail explicitly (SDL2_ttf/SDL2_mixer not
  bound), non-BMP images need SDL2_image, and upstream pygame wheels/other
  modules are absent. SDL2 must be installed (system roots or
  `--library-path`/`SCUTE_LIBRARY_PATH`).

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
  on the 50-program corpus (including its 3 pinned boundaries; see
  [PERFORMANCE.md](PERFORMANCE.md), [PHASE11_REPORT.md](PHASE11_REPORT.md) and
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
  the hand-written assembly runtime and target-independent LLVM IR; simple
  programs use raw syscalls/kernel32 without libc, while programs using
  file/OS/FFI/math emit optional bridges that call host libc (`libSystem` on
  macOS, `-lc` on Linux), the platform loader or libm. They are not promised
  to be byte-reproducible or portable between machines/toolchains. See
  [NATIVE.md](NATIVE.md) and [STABILITY.md](STABILITY.md).

---

## 7. Practical migration checklist

1. **Confirm the target platform** is validated: macOS/arm64 is the primary
   validated target; macOS/amd64 (Rosetta), Linux arm64/amd64 and Windows
   amd64/arm64 (PE, in CI) are executed. Cross-target compilation is available
   with `--target OS/ARCH`.
2. **Run `scute check` first** on each entry module and fix `SRC`/`LEX`/`PAR`/
   `SEM` diagnostics. `scute check` does not resolve imports; run
   `scute build`/`compile` (or `run`) to validate the import graph and
   `IMP` diagnostics, since compilation is static across local imports.
3. **Inventory imports** against [STDLIB.md](STDLIB.md). File I/O, `sys.argv`,
   `os.environ`, `time.sleep`, `json.dump`/`load`, `pathlib` filesystem
   methods and a `math`/`abc`/`enum`/`typing`/`datetime`/`io`/`csv`/`re`/
   `collections`/`functools`/`itertools` subset are now available with the
   documented limits; replace `threading`, `asyncio`, unsupported stdlib
   modules, third-party CPython binary extensions and arbitrary third-party
   FFI with supported equivalents. Only the Scute-native `_sdl2` binding and
   `pygame` subset can load SDL2; upstream pygame wheels remain unavailable.
4. **Remove unsupported syntax/features:** `%` string formatting, f-string
   specs other than `.[0-9]f`, `int(s, base)`/`hex`/`oct`/`bin`, star-expanded
   call arguments (`f(*xs)`, `f(**d)`), unary operator dunders, metaclass
   `__call__`, class-header `**kwargs`, custom `__await__`, `inspect`,
   `memoryview`/unlisted bytes codecs, `buffer`/`newline` file options and
   unsupported FFI/pygame features (SDL2_ttf font, SDL2_mixer audio,
   non-BMP image formats).
5. **Find runtime-difference hazards** listed in [COMPATIBILITY.md](COMPATIBILITY.md):
   `print` keyword strictness, set ordering, dict view behavior, eager
   `enumerate`/`zip`/`reversed`, container in-place augmentation aliasing,
   bytes codec/bytearray limits, unbuffered file semantics, `os.stat` integer
   times/Windows zeros, `os.environ` sync, host-libm math and Darwin monotonic
   clock aliasing, frozen runtime import path/modules, ASCII-only case folding
   and regex classes, traceback introspection, identity/`id()`, recursion
   depth and missing GC.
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
