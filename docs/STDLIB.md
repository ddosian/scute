# Standard Library

Scute does not use the host Python installation. A program can import a local
`.py` module or package, or a module listed in the pinned standard-library
subset below; everything else fails with an explicit diagnostic. This document
is the source of truth for that subset and for the policy that grows it.

The registry lives in `internal/stdlib/stdlib.go`. The compiler uses it to
resolve imports and validate from-imports; the native emitter uses it to build
module objects and lower calls. Embedded pure-Python sources live under
`internal/stdlib/lib/` and are compiled through the normal frontend and import
graph.

**Current scope:** this page documents the completed Phase 11 standard-library
and ecosystem surface: configurable import and native-library search roots,
multi-portion namespace packages, static and dynamic imports (`sys.path`,
`sys.modules`, `__import__`, `importlib`), the expanded native core (`sys`,
`math`, `os`, `time`, `open()` file I/O, `bytes`/`bytearray`, and the expanded
exception hierarchy), the pinned pure-Python modules, the Scute-native
`_sdl2` FFI binding module (ADR-0015), and the Scute-native `pygame`
compatibility package over SDL2. Modules genuinely outside this subset fail
with `IMP001`; extension-only modules found on the search path fail with
`IMP006`.

---

## 1. Policy

1. **Pinned to CPython 3.12.** Module behaviour, names and observable results
   are measured against CPython 3.12. A newer or older language version is out
   of scope until the 3.12 surface is measured. Deliberate divergences forced
   by the native runtime or language subset are listed with each module.
2. **Pure Python first.** A module that can be expressed in the supported
   language subset is vendored or pinned as embedded Python and compiled into
   the artifact, not reimplemented in the emitter.
3. **Native only for primitives.** `sys`, `math`, `os`, `time`, file I/O,
   `bytes`/`bytearray` and the `_sdl2` native binding expose host/platform
   facts, clocks, memory buffers, OS primitives and a compiler-owned foreign
   function boundary that cannot be written in pure Python. They have a
   deliberately small surface.
4. **No silent fallback.** A module outside the list is not found, even if the
   machine running the compiler has it installed. Missing modules, missing
   names and unsupported attributes are diagnostics. Native extension modules
   are never loaded.
5. **Every available module is tested.** A module appears here only when a
   native test or differential fixture covers its documented surface. Claims
   below describe the implemented and tested subset, not the whole CPython
   module.
6. **Growth is deliberate.** Adding a module or an attribute updates this file,
   `docs/LANGUAGE_SUPPORT.md` and the tests in the same change.

The embedded pure-Python batches are P7.31 (`collections`, `itertools`,
`functools`), P7.32 (`json`, `re`, `pathlib`, `dataclasses`), the P11.03 batch
3 (`bisect`, `heapq`, `string`, `textwrap`, `statistics`), the additional P11
modules (`abc`, `collections.abc`, `enum`, `types`, `typing`, `datetime`, `io`,
`csv`, `posixpath`/`os.path`, `importlib`) and the Scute-native `pygame`
package. Existing batch modules were also extended during P11. Their sources
live in `internal/stdlib/lib/` and are embedded with `//go:embed`. They are
pinned hand-written implementations of the supported subset, not copied
CPython files, because CPython's versions delegate to C accelerators or use
language features the native backend does not support yet. Each source file
documents its exact surface and divergences.

---

## 2. `sys`

| Name | Value / behaviour |
|------|-------------------|
| `__name__` | `"sys"` |
| `__doc__` | `"Scute native sys subset"` |
| `version` | `"3.12.0 (Scute native)"` |
| `version_info` | `(3, 12, 0, "final", 0)` as a plain tuple (not a named tuple) |
| `platform` | `"darwin"`, `"linux"` or `"win32"` for the build target |
| `maxsize` | `9223372036854775807` as a boxed big integer |
| `byteorder` | `"little"` |
| `float_repr_style` | `"short"` |
| `path` | Mutable Python list of the effective compile-time search roots, in search order, cleaned and deduplicated (entry directory first, then explicit roots/`PYTHONPATH`). Mutating the list is visible to later `sys.path` reads but never changes compile-time resolution or imports already compiled into the artifact. |
| `modules` | One shared mutable `dict` mapping module names to module objects. See [Import interaction](#3-import-interaction-and-search-paths). |
| `argv` | List of process arguments: the program path first, then the arguments passed to the executable (`scute run FILE ARG...` forwards everything after `FILE` verbatim, including flag-like arguments). |
| `stdin`, `stdout`, `stderr` | Standard-stream file objects (text mode, UTF-8, strict errors, names `<stdin>`/`<stdout>`/`<stderr>`, modes `r`/`w`/`w`, `closed` initially `False`). They support the file methods below; closing a standard stream marks the object closed without closing the underlying OS handle. |

All functions and attributes above are ordinary module attributes. `sys.argv`
is built from the process command line (on Windows the bridge parses the
command-line string).

Not available: `exit`, `getrecursionlimit`/`setrecursionlimit`, `_getframe`,
`implementation`, tracing and profiling, and other CPython `sys` attributes not
listed above. Unknown names fail explicitly.

---

## 3. Import interaction and search paths

### Search roots

- The effective module search path is: the entry module's directory first
  (`.` when the entry has no filename or is stdin), followed by the explicit
  `-I`/`--import-path` roots in command-line order, followed by `PYTHONPATH`
  components from the CLI environment. Go callers set the same order through
  `compiler.Options.SearchPaths`. The same cleaned, deduplicated sequence is
  exposed as `sys.path`.
- `-I DIR`, `-I=DIR`, `--import-path DIR` and `--import-path=DIR` are accepted
  by `check`, `build`, `compile` and `run`; missing, empty or flag-looking
  values are usage errors (exit status 2). `PYTHONPATH` is split on the host
  path-list separator (`:` POSIX, `;` Windows); empty components are ignored.
  Explicit flags precede `PYTHONPATH`.
- Roots are cleaned with the platform path cleaner and deduplicated in
  first-seen order; the entry directory deduplicates against an explicit root
  naming the same directory. Missing roots are preserved in `sys.path` and are
  tolerated (they do not abort resolution from later roots). Relative roots
  are stored as cleaned paths.
- For `run`, option parsing stops at `FILE`; everything afterwards is a
  program argument, not a compiler option. `--` ends option parsing.

### Resolution and shadowing

- Local files and packages are searched before built-in or embedded modules:
  a local module/package with the same name shadows a built-in module or
  embedded pure-Python module or package entirely.
- Within one root the order is regular package (directory with
  `__init__.py`), native extension file, `.py` source module, namespace
  portion (directory without `__init__.py`). Across roots, a regular package,
  extension file or source module found in an earlier root stops the search;
  namespace portions are collected from every root and only win when no
  regular package, extension or source module exists anywhere on the search
  path. A regular package or module file in a later root replaces namespace
  portions entirely.
- A local package shadows an embedded package as a whole. Its missing child
  never falls back to an embedded sibling (for example, a local `collections`
  package does not gain the embedded `collections.abc` unless that file exists
  locally). An embedded package owns its embedded children once the parent
  resolves to the embedded package.
- `__init__.py` packages, submodules/subpackages, relative imports
  (`from . import`, `from ..pkg.mod import x`) and `__path__` are supported.
  PEP 420 namespace packages merge all matching search-path portions for
  resolution, including nested namespace subpackages; their runtime `__path__`
  exposes every portion in deterministic search-path order. Regular packages
  have a one-entry `__path__`.
- Module names are validated as dotted local path components. Traversal,
  separators and volume syntax are rejected before any filesystem path is
  assembled; resolution is confined to the configured roots.
- A module outside the subset is an `IMP001` diagnostic naming the searched
  roots and the documented standard-library subset; it never falls back to the
  host interpreter. Missing from-import names are `IMP004` (with a suggestion
  when close), unresolved relative imports are `IMP005`, circular static
  imports are `IMP002` and unsupported import forms are `IMP003`.
- A module that resolves only to a native extension file (`.so`, `.pyd`,
  `.dylib`, `.abi3.so`, or a CPython-tagged `cpython-*.so`) reports `IMP006`
  naming the module, extension path and target:
  `cannot import module "m": found native extension module "..."; native
  extension modules are not supported yet on target <target> (IMP006): Scute
  does not implement the CPython C-API/ABI; use a Scute-native binding such as
  the pygame compatibility package or pure Python sources`. Extension files are
  diagnosed even when a `.py` module exists later in another root or as a
  sibling in the same root; an earlier `.py` root wins over a later extension
  root. Missing modules still report `IMP001`.

### Embedded packages and relative imports

Embedded pure-Python packages (`collections` with `collections/abc.py`,
`pygame` with its submodules and `pygame.mixer` subpackage) are registered
under dotted names, compiled through the normal frontend and import graph, and
expose deterministic pseudo `__path__` values such as `<stdlib>/collections`.
Relative imports inside an embedded package resolve to embedded siblings;
`from pkg import submodule` attaches the submodule to the package object.

`os` is a native package whose `path` attribute and `import os.path` /
`from os import path` refer to the embedded pure-Python `posixpath` module.
Importing `os` pulls `os.path` into the artifact so both spellings share one
compiled module; `import posixpath` reaches the same source directly.

### `__all__` and star imports

- Star imports from local modules work. If a local module has a module-level
  `__all__` assigned to a list or tuple of string literals (including an
  annotated assignment with a value), the listed names are used in order,
  including names starting with `_` and imported names. A missing name listed
  in `__all__` is an `IMP007` diagnostic pointing at its definition. An empty
  `__all__` imports nothing. Without a static `__all__`, public (non-underscore)
  exports are imported.
- A later dynamic assignment to `__all__` invalidates the static view and
  falls back to the default public-name behavior.
- Star imports from built-in and embedded pure-Python modules are rejected
  explicitly (`IMP003`), matching the built-in-module no-star rule.

### `sys.modules`, `__main__` and dynamic imports

- `sys.modules` is one lazy shared dictionary used by every import path
  (static `import`, `from` imports, `__import__`, `importlib`). A module
  object is registered under its name before its top-level body runs; repeated
  imports return the same object. A user override
  (`sys.modules[name] = other`) is returned by later imports of non-running
  modules (including built-in modules), while a module whose state is
  `running` ignores the dictionary and returns its partially initialized
  cached object so circular package initialization stays deterministic.
  Static import cycles are still rejected at compile time (`IMP002`) unless the
  re-entered module is the current package/ancestor.
- A module whose body raises (for example the explicit `ImportError` from
  `pygame.font` or `pygame.mixer`) has its partial `sys.modules` entry removed
  and its state reset, so a later import retries and raises the same error
  instead of returning a partial module.
- The entry module is registered as `__main__` in `sys.modules` before its
  body runs, so modules can observe `sys.modules["__main__"]` and its
  `__name__`. The entry module's final globals are copied into the registered
  `__main__` object only after the entry body completes (finalization at the
  import epilogue).
- `__import__` is a real first-class builtin function value (prebound and also
  available as `builtins.__import__`). It accepts the CPython positional and
  keyword signature `(name, globals=None, locals=None, fromlist=(), level=0)`,
  validates argument types and duplicate/unknown/missing arguments, rejects
  non-zero `level` with a catchable `ImportError("non-zero relative import
  level is not supported yet")`, and returns the leaf module when `fromlist`
  is truthy/non-empty and the top-level package otherwise. `globals` and
  `locals` are accepted and ignored.
- Literal module-name arguments to `__import__` and
  `importlib.import_module` are discovered statically so their targets compile
  into the artifact. Literal `fromlist` entries that name package submodules
  are loaded too. Malformed literal names (traversal/path separators) are
  rejected at compile time with `IMP001`; a valid literal name that is not
  found is deferred to a catchable runtime `ModuleNotFoundError`. Relative
  `importlib.import_module(".sub", package)` literals are resolved against the
  package argument (including `__package__` in a module).
- A non-literal dynamic name makes the compiler include all embedded
  pure-Python modules and native built-in modules in the dispatcher (and FFI
  bindings when applicable). The runtime dispatcher checks `sys.modules`
  overrides first and then matches the name against every module compiled into
  the artifact plus the native built-in modules; a match not found raises a
  catchable `ModuleNotFoundError("No module named '<name>'")`. Dynamic imports
  therefore resolve only statically included/built-in modules, never arbitrary
  files on disk at run time.

---

## 4. `math`

Constants: `pi`, `e`, `tau`, `inf`, `nan`.

All functions are ordinary first-class function values: they can be aliased,
stored, passed and imported with `from math import ...`. Argument binding uses
the generated stdlib binders, so positional, keyword and default arguments are
supported where listed; arity/type/domain/range failures raise catchable
`TypeError`, `ValueError`, `OverflowError` or `ZeroDivisionError` on the
cooperative error channel.

| Function | Result / notes |
|----------|----------------|
| `sqrt(x)` | Float square root via LLVM intrinsic; negative raises `ValueError` |
| `fabs(x)` | Float absolute value |
| `floor(x)`, `ceil(x)`, `trunc(x)` | Integer floor/ceiling/truncation of a finite value; non-finite/NaN or a result outside the tagged integer range raises `OverflowError` |
| `isnan(x)`, `isinf(x)`, `isfinite(x)` | Predicates for NaN/infinity/finiteness; integers and big integers are finite |
| `copysign(x, y)` | Magnitude of `x` with sign of `y` |
| `sin`, `cos`, `tan`, `asin`, `acos`, `atan`, `atan2(y, x)` | Trigonometric functions; inverse domain violations raise `ValueError` |
| `sinh`, `cosh`, `tanh`, `asinh`, `acosh`, `atanh` | Hyperbolic functions; domain/range checks are explicit |
| `exp`, `expm1`, `exp2` | Exponentials; overflow raises `OverflowError` |
| `log(x[, base])`, `log1p`, `log2`, `log10` | Logarithms; `log` accepts an optional base (`base=1` raises `ZeroDivisionError`, non-positive domain raises `ValueError`) |
| `pow(x, y)` | C `pow` with explicit domain/overflow checks |
| `cbrt(x)` | Cube root |
| `fmod(x, y)`, `remainder(x, y)` | Remainder forms; zero divisor/infinite dividend raises `ValueError` |
| `hypot(*coordinates)` | Scaled Euclidean norm over zero or more coordinates (variadic, no keywords) |
| `degrees(x)`, `radians(x)` | Angle conversions |
| `erf(x)`, `erfc(x)` | Error functions |
| `gamma(x)`, `lgamma(x)` | Gamma and log-gamma; non-positive integers raise `ValueError` |
| `fsum(iterable)` | Compensated floating-point sum; NaN propagates, `-inf + inf` raises `ValueError`, intermediate overflow raises `OverflowError` |
| `prod(iterable, *, start=1)` | Product of values using Python multiplication semantics; `start` is keyword-only |
| `dist(p, q)` | Euclidean distance between equal-length coordinate iterables; dimension mismatch raises `ValueError` |
| `isclose(a, b, *, rel_tol=1e-09, abs_tol=0.0)` | Tolerance check; keyword-only tolerance arguments, negative tolerance raises `ValueError` |
| `gcd(*integers)`, `lcm(*integers)` | Variadic exact integer gcd/lcm (no keywords; accepts big integers) |
| `factorial(x)`, `comb(n, k)`, `perm(n[, k])` | Exact integer results via big-integer arithmetic; loop arguments must fit the tagged integer range and huge arguments raise `OverflowError`; negative arguments raise `ValueError` |
| `isqrt(n)` | Exact integer square root (supports big integers); negative raises `ValueError` |
| `modf(x)` | `(fractional, whole)` float tuple |
| `frexp(x)` | `(mantissa, exponent)` tuple |
| `ldexp(x, i)` | `x * 2**i`; out-of-range/infinite result raises `OverflowError` |
| `nextafter(x, y)`, `ulp(x)` | Adjacent float and ULP calculation |

Arguments to float helpers accept `int`, `bool`, `float` and big integers
(converted to double); other types raise `TypeError`. Integer helpers validate
integer/bool arguments. The original core helpers (`sqrt`, `fabs`, `floor`,
`ceil`, `trunc`, `isnan`, `isinf`, `copysign`) use hand-written LLVM IR/integer
code and do not themselves call libm; `sqrt` uses the LLVM intrinsic.

**libm policy:** libm-backed extended helpers and declarations are emitted only
when `math` is reachable (static import, literal dynamic import, or a dynamic
dispatcher). Programs that never reach `math` stay libm-free and SDK-free
cross-linkable. On macOS the math symbols resolve through the system
`libSystem` (no separate `-lm`); on host Linux the link line adds `-lc` and
`-lm` only when math is reachable. Windows targets have no libm and fail math
builds with an explicit operational error naming libm; cross-compiling a math
program to a non-host target fails with an explicit operational error (build on
the target host or avoid math functions requiring libm). Results follow the
platform libm, so last-ULP differences from CPython can occur (notably
`gamma`/`lgamma` and other platform math routines). `fsum` uses compensated
summation rather than CPython's exact-partials algorithm and can differ in the
last bits. `factorial`/`comb`/`perm` require loop arguments to fit tagged
integer range (big-integer results are still exact); `floor`/`ceil`/`trunc`
require results in the tagged integer range.

---

## 5. `os`, `os.stat_result` and `os.path` / `posixpath`

`os` is a native package; its `path` attribute is the embedded pure-Python
POSIX path module (`posixpath`). Constants: `__name__`, `__doc__`, `name`
(`"posix"` or `"nt"` for the target), `sep`, `linesep`, `pathsep`, `curdir`
(`"."`), `pardir` (`".."`), `environ`, `path`.

| Function | Behaviour |
|----------|-----------|
| `getcwd()` | Current working directory string |
| `chdir(path)` | Change working directory |
| `listdir(path=".")` | List entry names in native directory order, excluding `.` and `..` |
| `mkdir(path, mode=0o755)` | Create directory (`mode` must be int) |
| `rmdir(path)` | Remove empty directory |
| `remove(path)`, `unlink(path)` | Remove file; `unlink` is an alias for `remove` |
| `rename(src, dst)`, `replace(src, dst)` | Rename/move; `replace` replaces an existing destination |
| `stat(path)` | Return an `os.stat_result` record (below) |
| `getenv(key, default=None)` | Read from the shared `os.environ` mapping |
| `putenv(key, value)`, `unsetenv(key)` | Update the process environment and the shared `os.environ` mapping |
| `environ` | Plain dict materialized from the environment and shared by `getenv`/`putenv`/`unsetenv`. `putenv`/`unsetenv` update both the OS environment and the dict; direct dict item changes are visible to `os.environ` and `getenv` but do not call the process environment APIs. |

Paths must be `str`; `bytes` paths, `PathLike`/`__fspath__` and other path
objects are rejected with `TypeError`. Errors from OS calls are mapped by
platform error code to CPython-shaped `OSError` subclasses
(`FileNotFoundError`, `PermissionError`, `FileExistsError`,
`IsADirectoryError`, `NotADirectoryError`, generic `OSError`) with a message in
`args`; structured `errno`/`filename`/`strerror` attributes are not populated.

Not available: `lstat`, symlink operations, `chmod`/ownership, `chdir`-relative
variants beyond those listed, `scandir`, `walk`, `statvfs`, `getpid`, process
control, `os.path` helpers outside the posixpath list, and Windows path
semantics in `os.path` (`os.path` is POSIX `posixpath` on every target).

**Cross-compilation:** the platform bridge is host-linked. Host Linux builds
add `-lc` when platform/OS, FFI or math support is needed, plus `-ldl` for FFI
and `-lm` for math; simple programs stay libc-free. Cross-compiling a program
that needs platform file/OS symbols to a non-host, non-Windows target fails
with an explicit operational error (build on the target host or avoid file/OS
calls).

### `os.stat_result`

`os.stat(path)` returns a standalone record (not a tuple subclass) exposing the
10-tuple subset in order:

`st_mode`, `st_ino`, `st_dev`, `st_nlink`, `st_uid`, `st_gid`, `st_size`,
`st_atime`, `st_mtime`, `st_ctime`.

It supports `len(st) == 10`, integer indexing (including negative indices),
attribute access for those ten names, and `repr`/`str` beginning with
`os.stat_result(`. Unknown indices raise `IndexError`; unknown attributes raise
`AttributeError`. Timestamps are integer seconds from the platform stat
structure (not CPython's float timestamps with nanosecond precision); no
additional stat fields (`st_rdev`, `st_blocks`, nanosecond attributes, etc.)
are present.

### `os.path` / `posixpath`

Pinned pure-Python POSIX path module (`internal/stdlib/lib/posixpath.py`).
Constants: `sep="/"`, `altsep=None`, `extsep="."`, `pathsep=":"`,
`curdir="."`, `pardir=".."`, `defpath="/bin:/usr/bin"`, `devnull="/dev/null"`,
`supports_unicode_filenames=True`.

Supported names: `commonprefix`, `join`, `split`, `splitext`, `dirname`,
`basename`, `isabs`, `normcase`, `normpath`, `abspath`, `realpath`, `relpath`,
`exists`, `lexists`, `isfile`, `isdir`, `islink`, `getsize`, `getmtime`,
`getatime`, `getctime`, `expanduser`, `expandvars`, `samefile`.

Limitations (all explicit in the source): paths must be `str` (no `os.fspath`
or bytes paths); `realpath()` is `normpath(abspath())` and does not resolve
symlinks (`strict=True` checks existence and raises `FileNotFoundError`);
`islink()` always returns `False` and `lexists()` behaves like `exists()`
because there is no `lstat`; `expanduser()` handles only `~` via `HOME` and
returns `~user` unchanged; `getmtime`/`getatime`/`getctime` return integer
timestamps; `samefile()` compares normalized absolute path strings rather than
device/inode numbers (hard links are not detected). Normpath preserves exactly
two leading slashes as CPython does.

---

## 6. `time`

| Name | Behaviour |
|------|-----------|
| `time()` | Wall-clock seconds since the Unix epoch as a float |
| `time_ns()` | Wall-clock nanoseconds since the Unix epoch as an integer (promoted to big integer when needed) |
| `perf_counter()` | Monotonic seconds as a float |
| `perf_counter_ns()` | Monotonic nanoseconds as an integer |
| `monotonic()` | Monotonic seconds as a float |
| `monotonic_ns()` | Monotonic nanoseconds as an integer |
| `sleep(seconds)` | Sleep for a non-negative `int`/`float` duration; negative values sleep immediately, durations above 1e9 seconds are clamped; wrong arity/type is an explicit error |

All are first-class function values and can be aliased or imported with
`from time import ...`.

The runtime reads clocks through platform primitives: `scute_rt_time_us`/
`scute_rt_time_ns` use `gettimeofday` on macOS, `clock_gettime(CLOCK_REALTIME)`
on Linux and `GetSystemTimeAsFileTime` on Windows; `scute_rt_monotonic_ns` uses
`clock_gettime(CLOCK_MONOTONIC)` on Linux and `GetTickCount64` scaled to
nanoseconds (millisecond resolution) on Windows. **Darwin divergence:**
`monotonic`/`perf_counter` share the wall clock (`gettimeofday`) on macOS and
are not guaranteed monotonic if the system clock is adjusted; macOS `time_ns`
also has microsecond resolution (low three decimal digits zero). On Darwin and
Linux, `time()` and `time_ns()` remain wall-clock readings; use `monotonic`
where available or short measurements.

Not available: `process_time`, `strftime`/`strptime`, timezone helpers and
`struct_time`.

---

## 7. `builtins`, `print` and file objects

`import builtins` returns a native module object exposing `__name__`,
`__doc__` and direct calls for builtins: `print`, `len`, `range`, `dict`,
`set`, `str`, `repr`, `bool`, `int`, `float`, `bytes`, `bytearray`, `open`,
`type`, `list`, `tuple`, `sorted`, `sum`, `min`, `max`, `enumerate`, `zip`,
`reversed`, `abs`, `all`, `any`, `next`, `isinstance`, `issubclass`, `getattr`,
`setattr`, `delattr`, `vars`, `dir` and `__import__`. Direct calls lower
exactly like the corresponding global builtin. `__import__` is the one builtin
exposed as a real first-class function value (`builtins.__import__` can be
aliased/called); other builtin functions are not first-class values, and
`from builtins import len` is still rejected. Use `import builtins` and call
`builtins.len(...)` directly.

### `open()`

`open(file, mode="r", buffering=-1, encoding=None, errors=None)` is lowered by
the native backend. Positional and keyword forms for `file`, `mode`,
`encoding` and `errors` are accepted; duplicate arguments and a missing `file`
are compile-time errors. Only literal `buffering=-1` is accepted; other
buffering values are rejected as unsupported at compile time. `newline`,
`closefd`, `opener`, stars and unknown keywords are rejected explicitly at
compile time.

- Modes are non-empty `str`: one of `r`, `w`, `a`, `x`, optional `+`, optional
  `b` or `t` (not both). Invalid modes raise `ValueError`. Binary mode with an
  encoding or errors argument raises `ValueError`.
- Paths must be `str` (`TypeError` otherwise); `bytes` paths, `PathLike` and
  `__fspath__` are not supported. Opening a directory raises
  `IsADirectoryError`; missing paths/errors map through the `OSError` family.
- Text mode defaults to UTF-8 with strict errors. Supported encodings are
  UTF-8, ASCII and Latin-1 (with the codec aliases below); unknown encodings
  raise `LookupError`. Supported error handlers are `strict`, `ignore` and
  `replace`; unknown handlers raise `LookupError`.
- Reads and writes go directly through the platform bridge with **no
  userspace buffering**: `flush()` is a no-op after the open check, `tell()`
  is the OS byte offset, and `seek(offset, whence=0)` supports whence `0`, `1`,
  `2` with explicit type/whence errors.
- Supported methods: `read(size=-1)`, `readline()` (no optional size),
  `readlines()` (no optional hint), `write(s)`, `writelines(iterable)`,
  `flush()`, `seek()`, `tell()`, `truncate(size=None)`, `close()` (idempotent),
  `__enter__()` (returns self), `__exit__()` (closes, returns `None`), and line
  iteration (`for line in f`, `next(f)`). Text and binary reads/writes return
  `str`/`bytes` and enforce their mode. Writing to a read-only file raises
  `ValueError("not writable")`; reading a write-only file raises
  `ValueError("not readable")`; operations on a closed file raise
  `ValueError("I/O operation on closed file")`.
- Attributes: `name`, `mode`, `closed`, and `encoding` (string in text mode,
  `None` in binary mode). `errors`, `newlines`, `fileno`, `buffer`,
  `line_buffering`, `readable`/`writable`/`seekable` and other CPython file
  attributes/methods are absent.
- There is **no newline translation** (`newline=` is rejected); CRLF bytes are
  returned/kept as-is. Text line splitting stops at `\n` only. There is no
  userspace buffering, text cookie, or `__fspath__`/bytes path support.

### `print()`

`print(*objects, sep=' ', end='\n', file=None, flush=False)` accepts real
keyword arguments `sep`, `end`, `file` and `flush`; unknown keywords,
duplicates and starred arguments are rejected explicitly at compile time.
`sep` and `end` must be strings. With `file=None`, output goes directly to
stdout; an explicit file object writes through its file implementation, and
any other object with a callable `write(str)` method is supported. If `flush`
is truthy, `flush()` is called on the target (file or user object). `print`
returns `None`.

---

## 8. `bytes` and `bytearray`

Native boxed values: `bytes` is immutable inline data (kind 34) and `bytearray`
is a mutable stable header with separately allocated data (kind 35); aliases of
a `bytearray` observe in-place growth and mutation. All operations use the
stored length, so embedded NUL bytes are preserved.

- **Literals and display:** bytes literals (`b"..."`, raw/triple variants) and
  `str(bytes)`, `repr(bytes)`, `str(bytearray)`, `repr(bytearray)` follow
  CPython's `b'...'`/`bytearray(b'...')` shapes with escape selection and
  non-ASCII bytes escaped as `\xNN`.
- **Length, items, slicing, iteration, unpacking:** `len`, integer indexing
  returns byte `int` 0..255 (negative indices work), slicing returns the same
  type, iteration yields ints, unpacking (including starred targets) works,
  and `list(bytes)`/`tuple(bytearray)` work. Index out of range raises
  `IndexError`; non-integer index raises `TypeError`.
- **Comparison:** bytes/bytearray compare equal by content, including
  cross-type `bytes == bytearray`; equality against `str`/other types is
  `False`; ordering is lexicographic for bytes/bytearray and raises `TypeError`
  for incompatible types. `sorted` works on bytes. `bytes` is hashable and
  usable as a dict/set key; `bytearray` is unhashable (`TypeError`), and
  `bytes`/`bytearray` are distinct runtime types (`type(b"") is bytes`,
  `isinstance`, `issubclass`, `bytes.__name__`, `bytearray.__name__`).
- **Concatenation, repeat, membership:** `+` accepts bytes-like operands and
  produces the left operand's kind; `*` repeats with an integer on either side
  and returns the operand's kind (zero/negative gives empty; oversized
  repetition raises `OverflowError`). Membership accepts an `int` 0..255 or a
  bytes-like subsequence; out-of-range int raises `ValueError`, invalid types
  raise `TypeError`.
- **In-place and mutation:** `bytearray +=` with a bytes-like right operand
  mutates in place and preserves aliases; `bytearray *=` has no in-place
  override and rebinds to a new `bytearray` (divergence). `bytearray` supports
  index assignment (byte int 0..255), contiguous slice assignment
  (bytes-like, resizable), extended slice assignment (equal size required,
  else `ValueError`), item/contiguous-slice deletion, and extended-slice
  deletion raises `NotImplementedError`. `bytes` is immutable: item/slice
  assignment and deletion raise `TypeError`.
- **Methods:** both types support `decode(encoding="utf-8", errors="strict")`,
  `hex()`, `upper()`, `lower()`, `strip()`, `split(sep=None)`,
  `join(iterable)`, `startswith(prefix)`, `endswith(suffix)`,
  `replace(old, new)`, `find(sub)`, `count(sub)` and `index(sub)`.
  `bytearray` additionally supports `append(int)`, `extend(iterable)` (bytes-
  like or iterable of ints, self-extension safe), `insert(index, int)`,
  `pop([index])`, `remove(int)`, `reverse()`, `clear()` and `copy()`.
  `str.encode(encoding="utf-8", errors="strict")` returns bytes.
- **Constructors and codecs:** `bytes()`/`bytearray()` with no arguments,
  integer count (NUL-filled; negative `ValueError`, >1 GiB `OverflowError`),
  bytes-like copy, iterable of ints (0..255) and `str` plus an explicit
  encoding/errors. Supported codecs are UTF-8 (default), ASCII and Latin-1,
  with error handlers `strict`, `ignore` and `replace`; encoding/handler names
  are matched case-insensitively ignoring `-`/`_`, with aliases `utf8`/`u8`,
  `ascii`/`usascii`, `latin1`/`iso88591`/`l1`. Unknown codecs/handlers raise
  `LookupError`; failures raise `UnicodeEncodeError`/`UnicodeDecodeError`
  (both `UnicodeError`/`ValueError` subclasses). UTF-16/UTF-32 are not
  supported.
- **Limitations:** optional method arguments beyond those above are absent:
  `strip` takes no `chars`, `split` takes no `maxsplit`, `find`/`index`/
  `count`/`startswith`/`endswith` take no ranges or tuples, `replace` takes no
  `count`, `hex` takes no separator/bytes-per-sep, and `bytearray` mutation
  methods have no extra optional arguments beyond `pop`'s optional index. Many
  other CPython bytes methods (`lstrip`, `rstrip`, `partition`, `rsplit`,
  `center`, case/classification helpers, etc.) are absent. Percent (`%`)
  formatting is not implemented and fails explicitly rather than producing
  output. `memoryview`/buffer-protocol objects are not supported.

---

## 9. Exception hierarchy

The built-in exception hierarchy is available as class objects and participates
in `except`, `isinstance`/`issubclass`, raising, chaining and exception groups.
Additions used by the Phase 11 surface:

| Class | Base |
|-------|------|
| `UnicodeError` | `ValueError` |
| `UnicodeEncodeError` | `UnicodeError` |
| `UnicodeDecodeError` | `UnicodeError` |
| `OSError` | `Exception` |
| `FileNotFoundError` | `OSError` |
| `PermissionError` | `OSError` |
| `FileExistsError` | `OSError` |
| `IsADirectoryError` | `OSError` |
| `NotADirectoryError` | `OSError` |
| `EOFError` | `Exception` |

Codec and file operations raise the programmatic `UnicodeError` subclasses;
filesystem errors map platform codes to the `OSError` subclasses. The classes
carry CPython-shaped messages in `args`; structured `OSError` fields such as
`errno`, `filename`, `strerror` and `winerror` are not populated. `EOFError`
exists as a class but `input()` is not part of the subset.

---

## 10. F-string format specs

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
explicit errors. `%` formatting on strings/bytes is also unsupported.

---

## 11. Native library paths and FFI (`_sdl2`)

### Library search paths

- `--library-path DIR` and `--library-path=DIR` are repeatable compiler flags
  accepted by `check`, `build`, `compile` and `run`; Go callers use
  `compiler.Options.LibraryPaths`. `SCUTE_LIBRARY_PATH` supplies a path-list
  appended after explicit flags (explicit flags take precedence). Entries are
  cleaned and deduplicated in first-seen order; empty entries are ignored;
  missing/non-directory roots are preserved so the runtime loader reports them
  in a catchable `ImportError` and so explicit roots deterministically force
  missing-library failures.
- Any explicit roots (from `--library-path` or `SCUTE_LIBRARY_PATH`) disable
  the platform-default fallback. Without explicit roots, macOS searches
  `/opt/homebrew/lib`, `/usr/local/lib`, `/usr/lib` then plain candidate names;
  Linux searches `/usr/local/lib`, `/usr/lib`, `/lib`,
  `/usr/lib/x86_64-linux-gnu`, `/usr/lib/aarch64-linux-gnu`,
  `/lib/x86_64-linux-gnu`, `/lib/aarch64-linux-gnu` then plain candidate names;
  Windows has no configured roots and tries `SDL2.dll` through the OS loader.
  The current working directory is not added implicitly.
- Within each root, every candidate name is tried before moving to the next
  root. Candidate names for `_sdl2`: Darwin `libSDL2-2.0.0.dylib`,
  `libSDL2-2.0.dylib`, `libSDL2.dylib`; Linux `libSDL2-2.0.so.0`,
  `libSDL2-2.0.so`, `libSDL2.so`; Windows `SDL2.dll`.
- `scute check` and builds never open libraries; the library is opened only at
  run time when the compiled program imports the FFI-backed module. Loader
  handles are cached for the process lifetime and never unloaded.

### Binding declaration boundary (ADR-0015)

Bindings are compiler-owned trusted Go tables (`internal/native/ffi_bindings.go`),
not Python-visible configuration. Python code cannot choose a library path,
call `dlopen`/`dlsym`, or resolve an arbitrary symbol; there is no `ctypes`
surface and `_sdl2` is the only shipped FFI binding module. Unsupported C
shapes are rejected by declaration validation before code generation:

- **Supported:** `void`, `_Bool`; signed/unsigned 8/16/32/64-bit integers;
  `float`, `double`; opaque pointers (nullable); NUL-terminated UTF-8 C strings
  (nullable); by-value structs of primitive/pointer fields with explicit
  padding; struct pointers (in/out/in-out, nullable rules); scalar pointers
  (in/out/in-out); constants represented by integral widths. All six targets
  are 64-bit little-endian and use natural alignment with explicit padding
  fields where needed.
- **Unsupported (explicit declaration/validation error):** variadic functions,
  function-pointer arguments/callbacks, unions, bitfields, complex numbers,
  `long double`, SIMD/vector types, nested by-value structs, struct-pointer or
  scalar-pointer returns, nullable out-only pointers, and padding outside a
  struct.
- **Marshalling:** Python integers/bools must fit the declared C signed/unsigned
  width for 8/16/32-bit types; 64-bit integer/bool arguments are restricted to
  the tagged integer range (`-2^60..2^60-1` signed, `0..2^60-1` unsigned) and
  larger values including big integers raise `OverflowError`; non-integers
  raise `TypeError`. No silent truncation or wraparound. C integer results
  become Python ints (64-bit results promote to big integers when needed).
  Floats accept int/float/bool and return float. `_Bool` maps to `bool` and
  normalizes truthy results. Pointers are opaque boxed `native_pointer` handles
  (kind 38) carrying no arithmetic and no raw-address accessor; null maps to
  `None` only where nullable, and null for non-nullable arguments/returns
  raises an explicit `TypeError`/`RuntimeError`. C strings require a Python
  `str` input (copied to NUL-terminated UTF-8 storage) and are copied to a new
  Python `str` on return. Structs accept a tuple/list of field values (wrong
  length/type/range raises `ValueError`/`TypeError`/`OverflowError`); by-value
  struct returns are tuples, out/in-out parameters return `(retval, out1, ...)`
  in parameter order, and void functions return `None`. All errors are
  catchable Python exceptions rather than process termination.
- **Loader failures:** missing library or symbol resolution failures raise a
  catchable `ImportError` naming the module, candidate library/search list (or
  loaded library), symbol for missing symbols, target and captured loader
  error. A failed FFI module import does not cache a partial module object.
  Eager symbol resolution resolves every exported and internal symbol declared
  for the binding at module initialization; missing symbols never fall back.

### `_sdl2` native module

`import _sdl2` initializes the SDL2 binding eagerly. Module attributes:
`__name__`, `__doc__`, `SDL_PIXELFORMAT_RGBA32` (`0x16762004`), exported raw
SDL2 functions and helper functions (all first-class functions with stdlib
binders):

- **Raw exported functions:** `SDL_Init`, `SDL_InitSubSystem`, `SDL_Quit`,
  `SDL_QuitSubSystem`, `SDL_WasInit`, `SDL_GetError`, `SDL_ClearError`,
  `SDL_SetHint`, `SDL_CreateRGBSurfaceWithFormat`, `SDL_FreeSurface`,
  `SDL_FillRect`, `SDL_BlitSurface` (C symbol `SDL_UpperBlit`),
  `SDL_LockSurface`, `SDL_UnlockSurface`, `SDL_ConvertSurfaceFormat`,
  `SDL_SetSurfaceBlendMode`, `SDL_GetSurfaceBlendMode`, `SDL_SetColorKey`,
  `SDL_GetColorKey`, `SDL_SetSurfaceAlphaMod`, `SDL_GetSurfaceAlphaMod`,
  `SDL_SetClipRect`, `SDL_GetClipRect`, `SDL_CreateWindow`,
  `SDL_DestroyWindow`, `SDL_GetWindowSurface`, `SDL_UpdateWindowSurface`,
  `SDL_GetWindowFlags`, `SDL_SetWindowTitle`, `SDL_GetWindowTitle`,
  `SDL_GetCurrentVideoDriver`, `SDL_GetVideoDriver`, `SDL_GetTicks`,
  `SDL_Delay`, `SDL_GetPerformanceCounter`, `SDL_GetPerformanceFrequency`,
  `SDL_PumpEvents`, `SDL_RWFromFile`, `SDL_RWclose`, `SDL_LoadBMP_RW`,
  `SDL_SaveBMP_RW`. Internal symbols `SDL_MapRGBA`, `SDL_GetRGBA`,
  `SDL_PollEvent`, `SDL_PeepEvents`, `SDL_PushEvent` are resolved eagerly for
  generated helpers but are not exported as Python attributes.
- **Binding helpers:** `sdl_create_surface(width, height, flags=0,
  format=0x16762004)`, `sdl_surface_info(surface)` (11-field tuple: width,
  height, pitch, bits-per-pixel, bytes-per-pixel, flags, R/G/B/A masks,
  format), `sdl_surface_map_rgba(surface, r, g, b, a)`,
  `sdl_surface_get_rgba(surface, x, y)` -> `(r, g, b, a)`,
  `sdl_surface_set_rgba(surface, x, y, r, g, b, a)`,
  `sdl_surface_tobytes(surface)`, `sdl_surface_frombytes(surface, data)`,
  `sdl_surface_decode_pixel(surface, pixel)` -> `(r, g, b, a)`,
  `sdl_load_bmp(path)`, `sdl_save_bmp(surface, path)`, `sdl_poll_event()`,
  `sdl_peek_event(min_type, max_type)`,
  `sdl_push_event(kind, v1=0, v2=0, v3=0, v4=0, v5=0)`,
  `sdl_push_text_event(text)`, `sdl_char_code(text)`.

### Cross-compilation and linking

- Programs that do not reach an FFI binding emit loader stubs and reference no
  loader symbols; simple programs remain SDK-free cross-linkable.
- FFI-enabled macOS and Windows cross builds can link with the embedded loader
  link metadata (`support/libSystem.tbd` declaring `dlopen`/`dlsym`/`dlerror`;
  kernel32 import libraries declaring `LoadLibraryExW`/`GetProcAddress`/
  `FreeLibrary`/`MultiByteToWideChar`/`GetLastError`), subject to the available
  lld cross toolchain. The binary resolves SDL2 only on the target machine at
  run time; the target must provide the library and loader.
- Non-host Linux FFI builds fail with an explicit operational error because the
  Linux dynamic-loader link metadata (`libdl`/libc) is not supplied for cross
  builds; build on Linux or avoid FFI binding imports. Host Linux FFI builds
  link `-lc`/`-ldl` only when the FFI/loader support is needed while retaining
  `-nostdlib`.

---

## 12. `pygame` compatibility package (Scute-native)

`pygame` is a Scute-native pure-Python package over the `_sdl2` FFI binding,
not upstream pygame and not a wrapper around CPython pygame extension modules.
It is registered as an embedded package with submodules `version`, `_error`,
`_state`, `rect`, `color`, `surface`, `display`, `event`, `time`, `draw`,
`image`, `key`, `mouse`, `font`, `mixer` and `mixer.music`. A local `pygame.py`
or local `pygame/` package shadows the embedded package under the usual
search rules; an installed CPython pygame package with extension modules
reports `IMP006` for its `.so`/`.pyd` files.

Top-level surface: `pygame.init()`, `pygame.quit()`, `pygame.get_init()`,
`pygame.error`, `pygame.version`/`ver`/`vernum`/`rev`, classes `Rect`, `Color`,
`Surface`, `Event`, imported submodules (`display`, `event`, `time`, `draw`,
`image`, `key`, `mouse`, `rect`, `color`, `surface`), and surface/display/event/
key/mouse constants. `pygame.version.ver` is `"2.6.0-scute"`, `vernum` is
`(2, 6, 0)` and `rev` is `""` — code cannot mistake it for an upstream wheel.
`pygame.error` is an ordinary `Exception` subclass.

- **Lifecycle:** `init()` sets `SDL_VIDEODRIVER=dummy` with `os.putenv` only
  when the variable is unset, initializes SDL video and timer through
  `_sdl2.SDL_Init`, and returns `(1, 0)`; repeated `init()` is a no-op.
  `quit()` calls `display.quit()` and `SDL_Quit`, clears lifecycle state;
  `get_init()` returns the package boolean state. Missing/unloadable SDL2 makes
  `import pygame` raise a catchable `ImportError` naming SDL2/`_sdl2`; SDL
  initialization failures raise `pygame.error`.
- **`Rect`:** constructors `Rect()`, `Rect(x, y, w, h)`, `Rect((x, y), (w, h))`,
  `Rect((x, y, w, h))`, `Rect(other_rect)`; numeric coercion truncates to int.
  Readable/writable `x`, `y`, `width`, `height`, `w`, `h`, `left`, `top`,
  `right`, `bottom`, `centerx`, `centery`, `center`, `topleft`, `topright`,
  `bottomleft`, `bottomright`, `midtop`, `midbottom`, `midleft`, `midright`,
  `size`; indexing/setitem, `len`, iteration, equality (also with tuples/lists
  parsed as rects), `str`/`repr`, `copy`, `move`/`move_ip`,
  `inflate`/`inflate_ip`, `clamp`/`clamp_ip`, `union`/`union_ip`,
  `unionall`/`unionall_ip`, `intersect`/`intersect_ip`, `colliderect`,
  `collidepoint`, `contains`. No hash; derived properties use truncating half
  division like pygame's C integer division; zero-size rects never collide.
- **`Color`:** constructors `Color()`, `Color(r, g, b[, a])`,
  `Color((r, g, b[, a]))`, `Color(other_color)`, `Color("#rgb"/"#rgba"/
  "#rrggbb"/"#rrggbbaa")` with or without `#`, `Color(0xRRGGBBAA)`, and a
  curated case-insensitive set of basic named colors; packed ints are
  big-endian RGBA. Components `r`, `g`, `b`, `a`, `len`, indexing, iteration,
  equality (Color or tuple/list parsed as color), `str`/`repr` and
  `pygame.color.THECOLORS` (not re-exported at top level) are implemented.
  Divergences: components are ordinary writable attributes (assignment does
  not revalidate), the named set is curated rather than all CSS names, and
  there is no `normalize()` or content hash beyond default identity hashing.
- **`Surface`:** wraps a real SDL2 32-bit software `SDL_Surface` created with
  `SDL_PIXELFORMAT_RGBA32`. `Surface(size, flags=0, depth=32)` accepts depth
  `0` or `32` only (other depths raise `pygame.error`) and positive size.
  Supported: `fill(color, rect=None)` (clipped; returns dirty rect),
  `blit(source, dest, area=None, special_flags=0)` (nonzero `special_flags`
  raises `pygame.error`; returns updated destination rect; clips),
  `copy()`, `convert()`/`convert_alpha()` (require an initialized display mode,
  else `pygame.error`), `get_at`/`set_at`, `get_size`/`get_width`/
  `get_height`/`get_rect(**kwargs)`, `get_flags`/`get_bitsize`/`get_bytesize`/
  `get_pitch`/`get_masks`, `get_colorkey`/`set_colorkey`,
  `get_alpha`/`set_alpha`, `get_blendmode`/`set_blendmode` (modes
  `BLENDMODE_NONE/BLEND/ADD/MOD/MUL`), `get_clip`/`set_clip`,
  `tobytes()`, and idempotent `close()`. There are no public
  `Surface.frombytes`/`Surface.frombuffer` methods; byte creation is done
  through `pygame.image.frombytes`/`frombuffer` (below). `SRCALPHA` sets an
  initial alpha 255 and blend mode `BLEND`; `get_alpha()` is `None` until
  `set_alpha`/`SRCALPHA` sets it, and `set_alpha(None)` disables it.
  No CPython reference-count finalizer: owned surfaces must be closed with
  `close()` (or are reclaimed at process exit); display surfaces are borrowed
  from the SDL window and invalidated by `display.quit()`/replacing the mode
  without double free. `subsurface`, `scroll`, `get_buffer` and other upstream
  Surface methods are absent.
- **`display`:** `init`, `quit`, `get_init`, `set_mode(size, flags=0,
  depth=0)`, `set_caption(title, icontitle=None)`, `get_caption`,
  `get_surface`, `flip`, `update(rect=None)`, `get_driver`. Only flags `0` and
  `RESIZABLE` and depths `0`/`32` are supported; other flags/depths raise
  `pygame.error`. When `SDL_VIDEODRIVER` is unset, the dummy driver is selected;
  when set, it is respected (an invalid driver raises `pygame.error`). The
  display surface is a borrowed wrapper around the real SDL window surface;
  `get_surface()` is `None` before `set_mode`/after quit. `flip`/`update` call
  `SDL_UpdateWindowSurface` and raise if no video mode is set; `update` ignores
  its rect argument. `set_mode` replaces an existing window/surface; `quit`
  invalidates the borrowed surface and destroys the window.
- **`event`:** `Event(type, attributes=None, **kwargs)` with `type`, typed
  default fields, arbitrary attributes, equality and repr; constants for
  `QUIT`, `KEYDOWN`, `KEYUP`, `MOUSEMOTION`, `MOUSEBUTTONDOWN/UP`,
  `WINDOWEVENT` (plus window-event subconstants), `TEXTINPUT`, other typed
  constants and `USEREVENT`/`NUMEVENTS`. `post(event)` pushes supported types
  (`QUIT`, `KEYDOWN`, `KEYUP`, `MOUSEMOTION`, `MOUSEBUTTONDOWN`,
  `MOUSEBUTTONUP`, `WINDOWEVENT`) through `SDL_PushEvent`; unsupported types
  raise `pygame.error`, and posting `TEXTINPUT` is explicitly unsupported on
  this SDL2 compatibility layer (polling native TEXTINPUT still decodes its
  text). Posted key-event unicode is held in a Scute-side FIFO pairing table
  keyed by `(key, scancode, mod)`; native SDL key events with no pairing report
  `unicode=""`. `poll()` returns one decoded event or `None`; `get(eventtype=
  None, pump=True, exclude=None)` pumps if requested, drains the queue via
  `SDL_PollEvent` and returns matching events (non-matching/excluded events are
  drained/discarded); `pump()` calls `SDL_PumpEvents`; `peek(eventtype=None,
  pump=True)` drains and re-posts retained events (returning whether a match
  existed); `clear(eventtype=None, pump=True)` drains, discards matching
  events, re-posts the rest and returns the removed count. Draining/reposting
  is used to avoid SDL_PeepEvents PEEK incompatibilities; timestamps are not
  exposed. Polled event types with no decoded field layout become type-only
  `Event` objects, never uninitialized memory. Event objects are ordinary
  Scute classes, not extension types.
- **`time`:** `get_ticks()`, `delay(ms)` (returns measured elapsed ms, clamps
  negative ms to zero), `wait(ms)` (sleeps until elapsed >= ms and returns
  elapsed ms), and `Clock` with `tick(framerate=0)`, `tick_busy_loop(...)`
  (delegates to `tick` using `SDL_Delay`, not a spin loop), `get_time()`,
  `get_rawtime()`, `get_fps()`. Clock `get_fps` is the average over frames
  observed since Clock creation, not pygame's rolling 10-frame window; elapsed
  values are never negative. Tests use tolerant timing bounds.
- **`draw`:** `rect`, `line`, `lines`, `circle`, `ellipse`, `polygon` with
  pygame width semantics (`0` fills, `>0` inside outline thickness); every
  pixel write goes through `_sdl2.sdl_surface_set_rgba` (real SDL mapping and
  surface pixel buffer), clipped to surface bounds and current clip rect;
  filled rects use `SDL_FillRect`; functions return the bounding `Rect` of
  drawn pixels (zero rect if none). Divergences: thick lines use a square brush
  around a Bresenham centreline (not bit-identical on every slope);
  circle/ellipse boundaries use pixel-centre distance tests and can differ by
  one pixel; polygon fill uses even-odd pixel-centre sampling. Anti-aliased
  variants (`aaline`/`aacircle`) are absent and raise `AttributeError`.
- **`image`:** `load(path, namehint="")`, `save(surface, path, namehint="")`,
  `tobytes(surface, format, flipped=False)`, `frombytes(data, size, format,
  flipped=False)`, `frombuffer(data, size, format, flipped=False)`. BMP paths
  use real `SDL_RWFromFile`/`SDL_LoadBMP_RW`/`SDL_SaveBMP_RW` and are converted
  to 32-bit RGBA; corrupt/missing BMPs raise `pygame.error` with SDL's message.
  Only path strings are accepted (no file objects). Non-BMP formats raise
  `pygame.error` explicitly naming the missing SDL2_image dependency rather
  than faking PNG/JPEG support. `tobytes` supports `"RGBA"` and `"RGB"` only;
  `frombytes` supports `"RGBA"` only (data must be at least
  `width*height*4` bytes); `frombuffer` copies into a new owned surface (no
  zero-copy view); `flipped=True` is an explicit error; `get_extended` is
  absent.
- **`key` and `mouse`:** common `K_*` keycode, `KMOD_*` modifier and `KSCAN_*`
  scancode constants; `key.get_pressed()` returns a deterministic all-released
  512-entry key-state view (len/index/iteration/equality/repr; any integer
  index returns `False` without bounds checking), `key.get_mods()` is `0`,
  `key.get_focused()` is `True`. Mouse exposes `BUTTON_*` constants;
  `mouse.get_pressed(num_buttons=3)` accepts 3 or 5 and returns all-`False`
  tuple (other values raise `ValueError`), `get_pos()`/`get_rel()` return
  `(0, 0)`, `get_focused()` is `True`. Headless state is deterministic; real
  pointer/keyboard capture, cursor/grab APIs and key-name mapping are not
  implemented.
- **Unsupported modules:** `pygame.font` and `pygame.mixer` (and
  `pygame.mixer.music`) exist as embedded modules whose import raises
  `ImportError` naming the missing SDL2_ttf / SDL2_mixer binding; no fake font
  or audio implementation. Other upstream pygame modules (`sprite`,
  `transform`, `mask`, ...) are not registered and fail at compile time with
  the compiler's explicit `IMP001` missing-module diagnostic. Local module
  shadowing applies to embedded `pygame` like every other embedded package.
- **General divergences:** Scute-native compatibility package, not upstream
  pygame; no CPython extension loading; limited 32-bit software surfaces and
  display modes; `special_flags`/advanced blit modes unsupported; drawing
  boundary differences; no automatic finalization (explicit `close()` /
  `quit()` only); opaque pointer ownership/borrowing as described above; no
  Python callbacks, threads or GIL (foreign calls run synchronously on the
  program's main thread; SDL callbacks/threads must not call Scute code).

---

## 13. Pure-Python modules

All modules in this section are embedded pinned pure-Python sources compiled
through the normal frontend/import graph. Unsupported names are absent from
each module, so imports fail with `IMP004` and attribute reads raise
`AttributeError`; there is no host-stdlib fallback.

### 13.1 `io`

- `open(file, mode="r", buffering=-1, encoding=None, errors=None)` delegates to
  the native `open`; any `buffering` other than `-1` raises `ValueError`, and
  the supported mode/encoding/errors surface and limitations are those of
  native `open` (no `newline` translation).
- `StringIO(initial_value="")` and `BytesIO(initial_bytes=b"")`: in-memory
  streams exposing `closed`, `write`, `writelines`, `read(size=-1)`,
  `readline(size=-1)`, `readlines(hint=-1)`, `seek(offset, whence=0)`, `tell`,
  `truncate(size=None)`, `getvalue`, `flush`, `close` (idempotent),
  `__enter__`/`__exit__`, and generator-based line iteration (`for line in
  stream`, `list(stream)`). `BytesIO` accepts bytes/bytearray only (no
  memoryview).
- **Limitations:** iteration is implemented with `__iter__` returning a
  generator because Scute has no user-defined `__next__` dispatch, so
  `next(stream)` is not supported; call `readline()`. `newline` is not a
  `StringIO`/`BytesIO` parameter. They are ordinary Python classes, not C `_io`
  types.

### 13.2 `csv`

Supported: `reader`, `writer`, `DictReader`, `DictWriter`, `Error`,
`QUOTE_MINIMAL` (0), `QUOTE_ALL` (1), `QUOTE_NONNUMERIC` (2), `QUOTE_NONE` (3),
`QUOTE_STRINGS` (4), `QUOTE_NOTNULL` (5), `Dialect`, `excel`, `excel_tab`
(`excel-tab`), `unix_dialect` (`unix`), `register_dialect`, `get_dialect`,
`unregister_dialect`, `list_dialects`.

- Dialect settings: `delimiter`, `quotechar`, `doublequote`, `escapechar`,
  `lineterminator`, `quoting`, `skipinitialspace`, `strict`. `reader(csvfile,
  dialect="excel", **fmtparams)` returns a generator yielding rows of `str`
  (or converted values under `QUOTE_NONNUMERIC`/`QUOTE_STRINGS`); it handles
  quoted fields containing delimiters, escaped/doubled quotes and embedded
  newlines, and validates non-string input lines. `writer` implements
  `writerow` (returns the written line length) and `writerows` (returns
  `None`) with the quoting modes; `DictReader` has `fieldnames` auto-header
  discovery, `restkey`/`restval`, `line_num` bookkeeping; `DictWriter` has
  `writeheader`, `writerow`, `writerows`, `extrasaction="raise"/"ignore"`
  (case-insensitive string) and `restval`.
- **Limitations:** `reader` is a generator, not a `_csv.reader`, so it has no
  `line_num`; `DictReader` is an ordinary class consumed with `for` (native
  `next()` does not dispatch user-defined `__next__`, so `next(DictReader)` is
  unsupported; internal generator `next` works). Dialects are ordinary Python
  classes/records, not C `_csv.Dialect` types. `QUOTE_NONNUMERIC`/`QUOTE_STRINGS`
  conversions use the native `float()` parser, so its documented limits apply
  (at most 15 significant digits, exponents in `[-22, 22]`). Strict error
  messages are simplified `csv.Error` messages for common cases.

### 13.3 `abc`

Supported: `ABC`, `ABCMeta`, `abstractmethod`, `abstractproperty`,
`abstractclassmethod`, `abstractstaticmethod`, `get_cache_token`,
`update_abstractmethods`.

`ABCMeta.__new__` collects abstract methods into `__abstractmethods__` (a
sorted tuple). Abstract decorators are descriptor wrappers preserving
instance/class/static binding; `update_abstractmethods(cls)` recomputes the
set; `get_cache_token()` returns `0`.

**Limitations:** Scute has no metaclass `__call__` hook, so `ABCMeta` cannot
reject instantiation itself. `ABC.__init__` raises `TypeError` when a class
still has abstract methods and either inherits `ABC.__init__` or calls
`super().__init__`; a subclass defining its own `__init__` without calling
`super` bypasses this check. `ABC.register`/`ABCMeta.register` raise
`NotImplementedError`: `isinstance`/`issubclass` follow only the real MRO, and
`__subclasshook__`, `__instancecheck__`, `__subclasscheck__` and virtual
subclass registration are not invoked. `__abstractmethods__` is a tuple, not a
frozenset. `ABC.register` is a classmethod on `ABC` because Scute class
attribute lookup does not expose metaclass methods through the class object.

### 13.4 `collections.abc`

Supported names: `Awaitable`, `Coroutine`, `AsyncIterable`, `AsyncIterator`,
`AsyncGenerator`, `Hashable`, `Iterable`, `Iterator`, `Generator`,
`Reversible`, `Sized`, `Container`, `Callable`, `Collection`, `Set`,
`MutableSet`, `Mapping`, `MutableMapping`, `MappingView`, `KeysView`,
`ItemsView`, `ValuesView`, `Sequence`, `MutableSequence`, `ByteString`.

They form the CPython inheritance hierarchy and implement the pure-Python
mixins that fit the subset: `Mapping` `get`, `keys`/`values`/`items`,
containment and equality; `MutableMapping` `pop`/`popitem`/`clear`/`update`/
`setdefault`; `Sequence` iteration, `reversed`, containment, `index`, `count`;
`MutableSequence` `append`/`reverse`/`extend`/`pop`/`remove`/`clear` and
`+=`; `Set` comparisons, `isdisjoint` and union/intersection/difference/
symmetric-difference operators (returning `type(self)(iterable)` where
possible); `MutableSet` `remove`/`pop`/`clear` and in-place set operators;
`Iterator.__iter__` returns self; mapping views implement length, iteration
and containment; `ByteString` is a marker.

**Limitations:** `isinstance`/`issubclass` follow only the real MRO; structural
`__subclasshook__` checks (such as `isinstance([], Iterable)`) and virtual
registrations are not invoked. Mapping view repr prints by class rather than
CPython's `dict_keys(...)` spelling; `Set`/`MutableSet` are standalone ABCs
not backed by the built-in `set` (mixins use iteration/membership, not
hashing); `ByteString` is only a marker and native bytes/bytearray are not its
subclasses; `list()`/`for`/`next()` consume only runtime iterators/generators,
not user classes defining only `__next__` (call `__next__` directly or
implement `__iter__` as a generator).

### 13.5 `enum`

Supported: `Enum`, `IntEnum`, `StrEnum`, `Flag`, `IntFlag`, `auto`, `unique`,
`member`, `EnumMeta`.

`EnumMeta.__new__` turns member assignments into member instances, resolves
`auto()` (sequential integers for `Enum`/`IntEnum`, powers of two for
`Flag`/`IntFlag`, lowercased names for `StrEnum`; `auto()` supports `|`, `&`,
`^`, `+`, `*` expressions), builds aliases for duplicate values, and records
`__members__`, `_member_map_`, `_member_names_`, `_value2member_map_`.
Members expose `.name`/`.value`, CPython-shaped repr/str, identity equality
(numeric equality for `IntEnum`/`IntFlag`/`StrEnum`), and `Cls["NAME"]`
lookup via `__class_getitem__`; composite `Flag` operations return existing
members or cached pseudo-members. `unique` raises `ValueError` on duplicate
values; `member(value)` wraps a value as a member; `_ignore_` is honored.

**Limitations:** no metaclass `__call__` and no class iteration/`len`, so
`list(Color)`, `len(Color)` and class iteration are unavailable; value lookup
`Color(value)` raises explicit `TypeError` — use `Color["NAME"]` or
`_value2member_map_`. `IntEnum` and `StrEnum` are standalone classes, not
subclasses of `int`/`str`: `isinstance(member, int)`/`isinstance(member, str)`
is `False`; `IntEnum` implements int comparison/arithmetic/conversion dunders
and `StrEnum` implements str conversion/comparison/concatenation and common
string-method delegation; `StrEnum` hashes with a deterministic polynomial
rather than `str`'s hash. Custom `__init__(self, value)` runs during member
construction with `_name_` still `None` (name is assigned after `__init__`).
`__members__` is a plain dict (not mappingproxy), immutability is absent,
`_missing_`/value coercion hooks are not implemented.

### 13.6 `types`

Supported: `SimpleNamespace`, `ModuleType`, `NoneType`, `FunctionType`,
`LambdaType` (alias of `FunctionType`).

`SimpleNamespace(**kwargs)` is a plain user class with an instance dictionary,
`__hash__=None`, CPython-shaped `namespace(...)` repr preserving insertion
order, attribute setting, `vars()` and equality; `ModuleType(name, doc=None)`
is a minimal module object (`__name__`, `__doc__`, arbitrary attributes,
`<module 'name'>` repr) with no import machinery attached; `NoneType` and
`FunctionType`/`LambdaType` re-export the runtime type objects.

**Limitations:** `GeneratorType`, `CoroutineType`, `AsyncGeneratorType`,
`MethodType`, `BuiltinFunctionType`, `MappingProxyType`, `TracebackType`,
`EllipsisType`, `NotImplementedType` and `UnionType` are absent and fail
explicitly because the runtime has no corresponding real type objects (type()
rejects generators/coroutines/bound methods/Ellipsis/NotImplemented and there
are no PEP 604 union objects); fake classes are not exposed.

### 13.7 `typing`

Supported names: `Any`, `Union`, `Optional`, `List`, `Dict`, `Tuple`, `Set`,
`FrozenSet`, `Callable`, `Iterable`, `Iterator`, `Generator`, `Sequence`,
`MutableSequence`, `Mapping`, `MutableMapping`, `MutableSet`, `Collection`,
`Reversible`, `Container`, `Sized`, `Hashable`, `Awaitable`, `Coroutine`,
`AsyncIterable`, `AsyncIterator`, `AsyncGenerator`, `ByteString`, `Type`,
`TypeVar`, `Generic`, `Protocol`, `runtime_checkable`, `Final`, `ClassVar`,
`Literal`, `NoReturn`, `AnyStr`, `cast`, `get_origin`, `get_args`, `overload`,
`NewType`, `TYPE_CHECKING`.

Subscripts such as `List[int]`, `Dict[str, int]`, `Optional[int]`,
`Union[int, str]`, `Callable[[int], str]` and `Literal["a"]` return lightweight
`_GenericAlias` objects exposing `__origin__`, `__args__`, `get_origin()` and
`get_args()`, with CPython-shaped reprs (metadata for annotations/introspection
only; type checking is not performed). `Optional[T]`/`Union` share
`get_origin() == typing.Union`; `Optional[T]` stores `(T, NoneType)`.
`FrozenSet` uses an internal origin marker because there is no frozenset type
object. `Final`/`ClassVar`/`Literal` are subscriptable special forms with
their own origins. `GenericAlias` equality compares origin and args; hashes
are constant `0`. `TypeVar` exposes `__name__`, `__constraints__`, `__bound__`,
`__covariant__`/`__contravariant__`; `AnyStr` is an unconstrained TypeVar.
`cast(typ, value)` returns `value`; `overload(func)` returns `func`;
`TYPE_CHECKING` is `False`; `NewType(name, tp)` returns an identity function.

**Limitations:** `NamedTuple` and `TypedDict` are absent (`IMP004`), as
annotations cannot be executed/built-in tuple/dict subclassed; `Generic[T]`
and `Protocol` base subscription returns the class itself rather than
recording parameters; `runtime_checkable` returns the class unchanged and
`isinstance`/`issubclass` use only the real MRO, so Protocol checks are nominal
and no structural checks occur. `NewType` does not produce a wrapper with
`__name__`/`__supertype__`; unsupported names fail explicitly.

### 13.8 `datetime`

Supported names: `MINYEAR` (1), `MAXYEAR` (9999), `date`, `time`, `datetime`,
`timedelta`, `timezone`, `tzinfo`.

- `date`: validated constructor, `year`/`month`/`day`, `replace`, `weekday`,
  `isoweekday`, `toordinal`, `fromordinal`, `isoformat`, `str`/`repr`,
  equality/ordering/hashing, `date +/- timedelta` (days) and `date - date`,
  `today()`, `fromisoformat`, `fromtimestamp`; class attributes `min`, `max`,
  `resolution`.
- `time`: validated constructor with `hour`, `minute`, `second`,
  `microsecond`, `tzinfo`, keyword-only `fold`, `replace`, `isoformat
  (timespec)`, `str`/`repr`, equality/ordering/hashing, tzinfo delegation
  (`utcoffset`/`dst`/`tzname`), `fromisoformat`, class attributes.
- `datetime`: validated date+time constructor, `replace`,
  `date()`/`time()`/`timetz()`, `isoformat(sep, timespec)`, `str`/`repr`,
  comparisons, naive/aware arithmetic with `timedelta`, `datetime - datetime`,
  `combine`, `now(tz)`, `utcnow()`, `today()`, `fromtimestamp`, `fromisoformat`,
  class attributes.
- `timedelta`: `days`/`seconds`/`microseconds`/`milliseconds`/`minutes`/
  `hours`/`weeks` with int and float inputs (nearest microsecond,
  half-to-even), normalization, `days`/`seconds`/`microseconds`,
  `total_seconds`, str/repr, comparisons, addition/subtraction, multiplication
  and division by int/float/timedelta, floor division, unary plus/minus/abs,
  truthiness.
- `timezone`: fixed offset validation, `timezone.utc`, `utcoffset`, `tzname`,
  `dst`, `fromutc`, equality/hash, str/repr; `tzinfo` base with the protocol
  hooks.

**Limitations:** local time-zone data is unavailable — `date.today()`,
`datetime.now()` without `tz`, `datetime.utcnow()` and `datetime.today()`
return UTC wall time, and naive `fromtimestamp(timestamp)` also uses UTC;
`now(timezone.utc)` and fixed offsets are exact. `tzinfo.fromutc` applies the
offset directly and does not model DST transitions/historical zone rules;
custom tzinfo subclasses implementing `utcoffset` work, other zones are absent.
`strftime`/`strptime`, `isocalendar`, `astimezone`, `timestamp`, `__format__`,
pickling and `timezone.utcfromtimestamp` deprecation warnings are absent.
`fromisoformat` accepts common extended/basic ISO date/time forms (YYYY-MM-DD/
YYYYMMDD, time with optional seconds/fraction, `T` or space separator, `Z` or
`±HH:MM[:SS[.f]]` offsets); week/ordinal dates and unusual separators are
rejected. Hash values are deterministic small integers derived from the
normalized key rather than CPython's per-process date hashes (equal objects
still hash equally). Constructor error messages are CPython-shaped for common
paths; some edge messages differ.

### 13.9 `importlib`

Supported: `import_module(name, package=None)`, `invalidate_caches()`,
`reload(module)`.

- `import_module` validates `str` arguments, resolves leading relative dots
  against `package` (TypeError when `package` is missing/non-str; ImportError
  beyond top level), and delegates to the runtime `__import__` dispatcher,
  returning the leaf module. Dynamic names resolve only modules compiled into
  the artifact or built-in modules (see Import interaction).
- `invalidate_caches()` is a no-op returning `None` (there is no finder
  cache).
- `reload(module)` raises `NotImplementedError` explicitly; native artifacts
  do not re-execute module bodies.
- **Limitations:** `find_spec`, discovery/meta-path/path-hook hooks and package
  `__spec__` metadata are not implemented.

### 13.10 `json`

Supported: `dumps`, `loads`, `dump`, `load`, `JSONDecodeError`.

`dumps(obj, *, skipkeys, ensure_ascii, check_circular, allow_nan, indent,
separators, sort_keys, cls, default, **keywords)` serialises dict/list/tuple/
str/int/float/bool/None. `indent` (None/int/str), `separators`, `sort_keys`,
`skipkeys`, `allow_nan` work; special floats emit `NaN`/`Infinity`/
`-Infinity`. `default=` and `cls=` are rejected explicitly, as is
`check_circular=False`. `dump(obj, fp, ...)` writes the `dumps()` text through
`fp.write` and returns `None`; `load(fp, ...)` reads `fp.read()` and calls
`loads()`. `loads(s, *, **unsupported)` parses the same value types; `cls=`,
object hooks and `parse_*` hooks are rejected explicitly with `TypeError`.
`JSONDecodeError` is a `ValueError` with `msg`, `doc`, `pos`.

**Limitations:** non-ASCII is always written as UTF-8 even when
`ensure_ascii` is true (no `ord`/`chr` to compute escapes; ASCII output is
byte-identical to CPython). `loads` accepts `\uXXXX` escapes only up to U+00FF
(`\u0000` is rejected because Scute strings cannot hold NUL; larger escapes,
surrogates and unknown escapes raise `JSONDecodeError`). Numeric parsing goes
through the documented `int()`/`float()` conversion subset — floats with more
than 15 significant digits or exponents outside `[-22, 22]` raise `ValueError`.
Circular detection is a 200-level nesting cap, not object-identity tracking.
Object keys must be `str`, `int`, `float`, `bool` or `None` (other key types
raise `TypeError`, or are skipped with `skipkeys=True`).

### 13.11 `re`

Supported names: `compile`, `match`, `search`, `fullmatch`, `findall`,
`finditer`, `sub`, `subn`, `split`, `escape`, `Pattern`, `Match`, `error`, and
flag constants `NOFLAG` (0), `TEMPLATE`/`T` (1), `IGNORECASE`/`I` (2),
`LOCALE`/`L` (4), `MULTILINE`/`M` (8), `DOTALL`/`S` (16), `UNICODE`/`U` (32),
`VERBOSE`/`X` (64), `DEBUG` (128), `ASCII`/`A` (256).

Syntax: literals, `.`, character classes/ranges/negation, `^`, `$`, `\A`,
`\Z`, `\b`, `\d`/`\D`, `\w`/`\W`, `\s`/`\S`, capturing/non-capturing/named
groups `(?P<name>...)`, numbered backreferences `\1`..`\9`, named backreferences
`(?P=name)`, positive/negative lookahead `(?=...)`/`(?!...)`, alternation and
greedy/lazy quantifiers `*`, `+`, `?`, `{m}`, `{m,}`, `{m,n}`. Flags
`IGNORECASE`, `MULTILINE`, `DOTALL`, `VERBOSE` and `ASCII`/`UNICODE` alter
matching; `TEMPLATE`/`T` and `DEBUG` are accepted constants with no additional
matching behavior; `LOCALE` is rejected for str patterns; `ASCII` and `UNICODE`
together are rejected; `Pattern.flags` reports the effective flags including
implicit `UNICODE`. `Pattern` exposes `.pattern`, `.flags`, `.groups`, `.groupindex`
(plain dict copy), and `match`/`fullmatch`/`search`/`findall`/`finditer`/`sub`/
`subn`/`split`; `Match` exposes `group`, `groups`, `groupdict`, `start`, `end`,
`span`, `re`, `string`; `error` is raised for unsupported syntax. Replacement
strings support `\1`..`\9`, `\g<name>` and escapes, and unmatched groups become
the empty string; `sub` accepts a callable replacement.

**Limitations:** the engine is a pure-Python backtracking matcher over code
points; patterns are re-parsed on every module-level call (no compile cache).
`\w`, `\d` and `\s` are ASCII-only and `IGNORECASE` folds only ASCII letters.
Lookbehind (`(?<=...)`/`(?<!...)`), conditional groups, inline flags
(`(?i:...)`), possessive quantifiers (`a++`), octal escapes and unknown
escapes raise `re.error` explicitly. `escape` escapes only regex
metacharacters, not CPython 3.12's additional whitespace/punctuation set.
`Pattern.groupindex` is a plain dict, not a mapping proxy. Quantifier/
alternation ordering follows the engine's leftmost-backtracking order; empty
matches advance one code point.

### 13.12 `pathlib`

Supported classes: `PurePosixPath`, `PurePath`, `PosixPath`, `Path` (all
aliases of the same POSIX flavour class on every host). Constructor joining,
`joinpath`, `/` and right-hand `/`; properties `name`, `suffix`, `suffixes`,
`stem`, `parent`, `parents`, `parts`, `anchor`, `drive`, `root`,
`is_absolute`; methods `with_name`, `with_suffix`, `with_stem`, `as_posix`,
`str`, `repr`, equality and hashing.

Filesystem surface: `cwd()`, `home()`, `exists()`, `is_dir()`, `is_file()`,
`is_symlink()`, `open(mode="r", buffering=-1, encoding=None, errors=None,
newline=None)`, `read_text(encoding=None, errors=None)`, `read_bytes()`,
`write_text(data, encoding=None, errors=None, newline=None)`, `write_bytes
(data)`, `stat(*, follow_symlinks=True)`, `mkdir(mode=0o777, parents=False,
exist_ok=False)`, `touch(mode=0o666, exist_ok=True)`,
`unlink(missing_ok=False)`, `rmdir()`, `rename(target)`, `replace(target)`,
`iterdir()`, `glob(pattern)`, `rglob(pattern)`, `resolve(strict=False)`,
`absolute()`, `match(pattern)`, `as_uri()`.

Filesystem methods use only the native `os` primitives and native `open`.
`mkdir(parents=True, exist_ok=True)` creates missing parents;
`rename`/`replace` return the new path; `iterdir`/`glob`/`rglob` are
generators yielding paths; `touch` uses append/create-exclusive modes and
ignores `mode`.

**Limitations:** POSIX-only (`Path is PurePosixPath`; no `PureWindowsPath`
and no host drive handling; repr prints `PurePosixPath(...)`, and derived
paths are `PurePosixPath`); the pure normalizer collapses repeated separators
and `.` but keeps `..` and collapses a leading `//` to `/`; `parents` is a
tuple of paths, not a lazy sequence; `__hash__` is a deterministic polynomial
over the path text, not CPython's string hash (collisions possible). `resolve()`
and `absolute()` do not resolve symbolic links (`resolve` is
`normpath(abspath())`, `absolute` prefixes the cwd without extra
normalization); `is_symlink()` always returns `False` (no `lstat`).
`open`/`write_text` reject non-`None` `newline` and `buffering != -1` with
`ValueError` because the native file open has no newline translation or
buffering controls; `touch` ignores its `mode`; `stat(follow_symlinks=False)`
raises `NotImplementedError`; `glob`/`rglob` accept relative patterns only
(absolute patterns raise `NotImplementedError`) and use a simple component
fnmatch matcher supporting `*`, `?`, `[seq]` and `**`; `as_uri()` requires an
absolute path and percent-encodes only `%`, space, `#` and `?` (other
characters left as-is); no `os.PathLike`/`__fspath__` protocol (only `str` or
path objects accepted).

### 13.13 `itertools`

Pinned pure-Python subset, lazily implemented with generators where the input
allows.

| Name | Behaviour |
|------|-----------|
| `count(start=0, step=1)` | Infinite lazy counter. |
| `repeat(object[, times])` | Lazy repeat; omitted `times` is infinite, `None`/non-int is `TypeError`, negative `times` yields nothing. |
| `chain(*iterables)` | Lazy concatenation. `chain.from_iterable` is absent because functions have no attributes. |
| `islice(iterable, stop)` / `islice(iterable, start, stop[, step])` | Lazy slicing with `None` bounds and eager argument validation. |
| `zip_longest(*iterables, fillvalue=None)` | Yields tuples; each input is materialised with `list()` at first iteration, so infinite inputs hang. |
| `product(*iterables, repeat=1)` | Cartesian product as tuples; validates `repeat` eagerly, materialises input pools on first iteration. |
| `permutations(iterable, r=None)` | Ordered permutations as tuples; eager `r` validation; materialises input on first iteration. |
| `combinations(iterable, r)` | Ordered combinations as tuples; eager `r` validation; materialises input on first iteration. |
| `combinations_with_replacement(iterable, r)` | Combinations with replacement as tuples; eager `r` validation; materialises input on first iteration. |
| `accumulate(iterable, func=None, *, initial=None)` | Lazy cumulative fold; `initial` (when not `None`) yielded first. |
| `starmap(function, iterable)` | Lazy `function(*args)` mapping. |
| `groupby(iterable, key=None)` | Lazy consecutive grouping yielding `(key, group)` where **each group is an eagerly collected list**, not a shared iterator. |
| `tee(iterable, n=2)` | Returns `n` independent lazy clones; validates `n` integer >= 0; buffers shared values in a list that never discards consumed entries, so memory grows with the source. |
| `cycle(iterable)` | Lazily yields items repeatedly, saving them in a list; empty input yields nothing. |
| `compress(data, selectors)` | Lazily yields selected data items, stopping at the shorter input. |
| `pairwise(iterable)` | Lazily yields overlapping `(previous, current)` tuples. |
| `batched(iterable, n, *, strict=False)` | Lazily yields tuples of up to `n`; `n < 1` raises `ValueError`; the keyword-only `strict` (a CPython 3.13 addition accepted here) raises `ValueError("batched(): incomplete batch")` for a short final batch. |

**Divergences:** the runtime has no first-class `iter()` builtin, so
combinators that walk an input either materialise it with `list()` on first use
(`product`, `permutations`, `combinations`,
`combinations_with_replacement`, `zip_longest`) or wrap it in a generator
expression; infinite inputs to materialising functions hang. Input validation
is eager at call time. `groupby` yields lists rather than `_grouper`
iterators; `tee` buffers without releasing consumed values. Still-absent names
(for example `chain.from_iterable`, `takewhile`, `dropwhile`, `filterfalse`)
fail explicitly.

### 13.14 `functools`

Pinned pure-Python subset. Only these names exist; every other name is a
missing-attribute diagnostic.

| Name | Behaviour |
|------|-----------|
| `reduce(function, iterable[, initial])` | Two- and three-argument forms; folds left to right and raises `TypeError` for an empty iterable without an initial value. |
| `partial(func, *args, **keywords)` | Returns a callable closure. Call-site keywords override stored keywords; positional and keyword-star forwarding work. It is not a `functools.partial` instance and has no `.func`/`.args`/`.keywords`. |
| `wraps(wrapped)` | Identity decorator. Scute functions have no writable metadata, so no metadata is copied; `assigned`/`updated` keyword arguments are not accepted. |
| `lru_cache(maxsize=128, typed=False)` | Usable as `@lru_cache`, `@lru_cache()`, `@lru_cache(maxsize=...)` and `typed=...`; caches results with argument/keyword keys, supports `maxsize=0` (no caching), negative maxsize normalized to 0, LRU eviction for `maxsize > 0` and unbounded caching for `maxsize=None`; `typed=True` includes argument type names in the key. Returns a closure, not a C wrapper. |
| `cache(user_function)` | Unbounded `lru_cache(maxsize=None)` alias usable as `@cache`. |
| `cmp_to_key(mycmp)` | Returns a callable key factory wrapping a standalone unhashable comparison object supporting `<`, `<=`, `>`, `>=`, `==`, `!=` via `mycmp`. |
| `total_ordering(cls)` | Mutates a class with `setattr`, installing missing ordering methods derived from the defined root operation in CPython's preference order; raises `ValueError` when no ordering operation is defined. |

**Limitations:** functions have no writable attributes, so `lru_cache`/`cache`
wrappers expose no `cache_info()`, `cache_clear()` or `cache_parameters()`;
`update_wrapper`, `WRAPPER_ASSIGNMENTS`, `WRAPPER_UPDATES` and
`singledispatch` are absent. `partial` is a closure and not introspectable as
a partial. `cmp_to_key` returns a key factory/closure (not a dynamically
created `KeyWrapper` class); because native `sorted()` has no `key=` keyword,
use the produced objects for direct comparisons. Unhashable arguments to a
cached function raise the runtime's `TypeError`.

### 13.15 `collections`

Embedded package (`collections/__init__.py` plus `collections/abc.py`, imported
via relative import and exposed as `collections.abc`).

| Name | Behaviour |
|------|-----------|
| `Counter` | Construction from iterable/mapping/`Counter`/`defaultdict`/keywords; `update`, `subtract`, `elements`, `most_common(n=None)`, `total`, `copy`, `clear`, `get`, `keys`, `values`, `items`; `c[key]` (missing → 0), item assignment/deletion, iteration, `len`, `in`; equality with Counter/defaultdict/dict; `+`, `-`, `&`, `|` and in-place forms; unhashable. Standalone class, not a dict subclass (`isinstance(c, dict)` False, `dict(c)` unsupported); `keys`/`values`/`items` return runtime dict views (printed as lists); no custom `__repr__`. |
| `defaultdict` | Constructor/factory/initial mapping plus keyword data; `d[key]` through `__missing__`, assignment/deletion, iteration, `len`, `in`; `get`, `setdefault`, `pop`, `keys`, `values`, `items`, `update`, `copy`, `clear`; equality with dict/defaultdict/Counter; unhashable. Standalone class, not a dict subclass; no custom `__repr__`. |
| `deque` | Iterable/`maxlen` construction; `append`, `appendleft`, `pop`, `popleft`, `extend`, `extendleft` (self-extension safe), `rotate`, `remove`, `count`, `index`, `reverse`, `clear`, `copy`; integer indexing/assignment/deletion, slice reads return a list, iteration, `len`, `in`, equality with deque; unhashable. `maxlen` is writable rather than read-only; slice deletion is an explicit error; no custom `__repr__`. |
| `OrderedDict` | Standalone class storing insertion-ordered keys and a dict; constructors accept OrderedDict/dict/Counter/defaultdict/iterable of key-value pairs/keywords; `__getitem__`/assignment/deletion, `len`/`in`/iteration, order-sensitive equality with another OrderedDict and order-insensitive equality with dict/Counter/defaultdict; `get`, `setdefault`, `pop`, `popitem(last=True)`, `move_to_end(key, last=True)`, `keys`/`values`/`items` (return lists), `update`, `clear`, `copy`; `__reversed__` is a method yielding reversed keys; repr is `OrderedDict()` or `OrderedDict({...})`; reinserting a deleted key moves it to the end. Standalone class, not a dict subclass. |

**Limitations:** `namedtuple` is absent (three-argument `type()` and built-in
tuple subclassing are unsupported; importing it fails with `IMP004`).
`OrderedDict.__reversed__` is a method rather than being recognized by the
runtime `reversed()` builtin (which accepts sequences only), so use
`list(od.__reversed__())`. Other CPython collections names (e.g. `ChainMap`,
`UserDict`) are absent.

### 13.16 `dataclasses`

Pinned pure-Python decorator subset: `dataclass`, `field`, `Field`, `fields`,
`asdict`, `astuple`, `replace`, `is_dataclass`, `MISSING`.

Generates `__init__`, `__repr__` and `__eq__`; supports defaults and
`field(default=...)`/`field(default_factory=...)`. Nested dataclasses and
containers format correctly. Requires an explicit `__annotations__` mapping in
the class body because executable annotation storage is unavailable. `frozen`,
`slots`, `order`, `unsafe_hash`, `kw_only` and `weakref_slot` raise explicit
`TypeError`; there is no `FrozenInstanceError`. The generated `__init__` uses
`*args/**kwargs` rather than a real signature, `default_factory` supports the
common builtin types, generated repr uses `__name__`, `__hash__` is `None` for
`eq=True`, and `__dataclass_params__` is not exposed.

### 13.17 `bisect`

Pinned pure-Python subset matching CPython 3.12's bisection algorithms.

| Name | Behaviour |
|------|-----------|
| `bisect_left`, `bisect_right`, `bisect` | Return the insertion index in a sorted sequence, with optional `lo=0`, `hi=None` and keyword-only `key=None`. `bisect` is an alias for `bisect_right`. Negative `lo` raises `ValueError("lo must be non-negative")`. |
| `insort_left`, `insort_right`, `insort` | Insert with `list.insert` at the matching bisection index, with the same bounds and `key=` support. `insort` is an alias for `insort_right`. |

The search compares with `<` only, matching CPython's bisect ordering. Missing
names are absent and fail explicitly.

### 13.18 `heapq`

Pinned pure-Python heap queue subset.

| Name | Behaviour |
|------|-----------|
| `heappush(heap, item)`, `heappop(heap)`, `heapreplace(heap, item)`, `heappushpop(heap, item)`, `heapify(heap)` | Standard min-heap operations on a `list`, mirroring CPython 3.12's pure-Python algorithms. Non-list arguments raise the CPython-shaped `TypeError`; popping or replacing in an empty heap raises `IndexError("index out of range")`. |
| `nsmallest(n, iterable, key=None)`, `nlargest(n, iterable, key=None)` | Stable selection equivalent to `sorted(..., reverse=True)[:n]`; ties retain input order. Non-positive `n` returns `[]`, and `n` larger than the input returns the full sorted result. |
| `merge(*iterables, key=None, reverse=False)` | Lazy generator yielding the sorted merge of sorted inputs, stable by iterable order. Unlike CPython it materialises each input on first iteration because the runtime has no first-class `iter()` builtin, so infinite inputs hang. |

The internal max-heap helpers (`_heapify_max`, `_heappop_max`,
`_heapreplace_max`) are absent; importing them is an explicit error.

### 13.19 `string`

Pinned pure-Python subset. Constants are byte-identical to CPython 3.12:
`whitespace`, `ascii_lowercase`, `ascii_uppercase`, `ascii_letters`, `digits`,
`hexdigits`, `octdigits`, `punctuation` and `printable`.

| Name | Behaviour |
|------|-----------|
| `capwords(s, sep=None)` | Splits with `sep` (whitespace runs when `None`), capitalises each word and joins with `sep` or a single space. Empty `sep` raises `ValueError("empty separator")`. |

**Divergence:** `capwords` uses ASCII case mapping; a non-ASCII code point
raises `NotImplementedError` instead of consulting Unicode case tables.
`Formatter` and `Template` are absent and fail explicitly.

### 13.20 `textwrap`

Pinned pure-Python subset.

| Name | Behaviour |
|------|-----------|
| `TextWrapper` | Mutable options `width`, `initial_indent`, `subsequent_indent`, `expand_tabs`, `replace_whitespace`, `fix_sentence_endings`, `break_long_words`, `drop_whitespace`, `break_on_hyphens`, `tabsize`, `max_lines` and `placeholder`, with `wrap(text)` and `fill(text)`. |
| `wrap(text, width=70, **kwargs)`, `fill(text, width=70, **kwargs)` | Convenience wrappers constructing `TextWrapper`. |
| `shorten(text, width, **kwargs)` | Collapses whitespace and truncates to one line with `placeholder`; `max_lines=` is rejected as a duplicate argument. |
| `dedent(text)` | Removes the common leading spaces/tabs across non-blank lines, normalises whitespace-only lines to empty lines, and preserves line endings. Mixed tabs and spaces are not considered equal, matching CPython. |
| `indent(text, prefix, predicate=None)` | Prefixes lines selected by `predicate` (by default non-whitespace lines), preserving line endings. |

**Divergences:** word/punctuation classification is ASCII-only (ASCII letters,
digits and underscore are word characters; other code points are ordinary
characters), and whitespace handling recognises the six US-ASCII whitespace
characters CPython's `textwrap` uses. `indent()` line splitting covers `\n`,
`\r\n`, `\r`, `\v` and `\f` rather than the full Unicode line-break set.
Invalid `width` and oversized `placeholder` raise CPython's `ValueError`
messages.

### 13.21 `statistics`

Pinned pure-Python subset using exact integer-ratio arithmetic for int, bool
and float inputs.

| Name | Behaviour |
|------|-----------|
| `StatisticsError` | `ValueError` subclass raised for empty/under-sized data and empty `mode` input. |
| `mean(data)`, `fmean(data)` | Exact arithmetic mean; `mean` returns `int` for exact int/bool results and otherwise `float`. `fmean` always returns a float via rounded exact sum then division. `fmean(weights=...)` raises an explicit `TypeError`. |
| `median(data)`, `median_low(data)`, `median_high(data)` | Sorted middle value; even-length `median` interpolates as `(a + b) / 2`. |
| `mode(data)`, `multimode(data)` | Most frequent value(s), retaining first-occurrence order for ties and multimodes. |
| `pvariance(data, mu=None)`, `variance(data, xbar=None)` | Population/sample variance; optional supplied center is applied with ordinary numeric subtraction like CPython. Return type follows CPython's int/float coercion. |
| `pstdev(data, mu=None)`, `stdev(data, xbar=None)` | Square roots of population/sample variance using CPython's exact round-to-odd integer square-root method for correctly rounded floats. |

**Divergences:** non-finite floats produce IEEE `NaN`/infinity results for all
of these functions, whereas CPython 3.12 happens to raise `AttributeError` from
`stdev`/`pstdev` on infinite input. `Decimal`, `Fraction` and custom real
types are unsupported, and `NormalDist`, `quantiles`, `median_grouped`,
geometric/harmonic means, covariance/correlation and linear regression are
absent.

---

## 14. Testing

- Differential/conformance fixtures: `native_stdlib.py` compares the
  documented `sys`/`math`/`os`/`builtins` surface with CPython; `native_time.py`
  checks time relations; `native_format_specs.py` covers `.Nf` formatting;
  `native_stdlib_batch1.py` covers `collections`/`itertools`/`functools`;
  `native_instance_protocol.py` covers instance iteration and item hooks;
  `native_stdlib_batch2.py` covers `json`/`re`/`pathlib`/`dataclasses`.
  `tests/conformance/pygame_differential_test.go` compares the supported pygame
  subset with an installed CPython pygame when available (skips cleanly when
  CPython pygame is absent). The `tests/corpus` program `boundary_file_io`
  now runs and passes rather than being an expected failure.
- Native runtime tests:
  - `internal/native/stdlib_runtime_test.go` (native stdlib basics,
    first-class math functions, errors, compile diagnostics, unsupported
    attributes), `stdlib_pure_runtime_test.go` (batch-1 embedded surface,
    shadowing, compile diagnostics, instance protocol hooks),
    `stdlib_batch2_runtime_test.go` (batch-2 surface, mutated mappings,
    explicit errors, repr hooks) and `stdlib_batch3_runtime_test.go` (batch-3
    surface, options, diagnostics, explicit errors).
  - `internal/native/stdlib_batch4_runtime_test.go` covers the embedded
    `collections` package/relative imports/shadowing, `abc`,
    `collections.abc` mixins, `enum`, `types`, `typing`, `datetime` and
    explicit error paths.
  - `internal/native/stdlib_batch5_runtime_test.go` covers `io`, `csv`,
    `os.path`/`posixpath`, `json.dump`/`load` and pathlib filesystem
    round-trips.
  - `internal/native/stdlib_batch6_runtime_test.go` covers expanded `itertools`
    (including `batched(strict=)`), `functools` (`lru_cache`, `cache`,
    `cmp_to_key`, `total_ordering`), expanded `re` flags/backreferences/
    lookahead, `OrderedDict`, explicit errors and compile-time absent-name
    diagnostics.
  - `internal/native/stdlib_math_runtime_test.go` covers the full extended
    `math` surface, first-class binders/keywords, catchable
    TypeError/ValueError/OverflowError/ZeroDivisionError paths and libm gating
    (no libm declarations in plain programs; explicit cross/Windows errors).
  - `internal/native/file_io_runtime_test.go` covers `open()` modes, encodings,
    errors, binary/text reads/writes/seeks/truncate, context manager
    finalization, `print(sep,end,file,flush)`, compile-time keyword rejection,
    cross-compile platform error and built-binary `sys.argv`;
    `os_runtime_test.go` covers OS filesystem/environment/stat/error paths,
    `sys.stdin`/`stdout`/`stderr` and extended `time`; `bytes_runtime_test.go`
    covers bytes/bytearray display, indexing/slicing/iteration/unpacking,
    comparisons/ordering, concat/repeat/in-place, membership, conversion
    builtins, codecs, methods, mutation, type/key behavior, NUL edge cases and
    catchable/uncaught errors.
  - `internal/native/import_phase11_runtime_test.go` covers `sys.path`
    contract, `sys.modules` identity/overrides, dynamic imports/literal
    discovery/reload/level errors, `__all__` star imports, namespace package
    portions and installed package search roots.
  - `internal/native/ffi_test.go` validates binding declarations (including
    unsupported C shapes and malformed declarations), struct layouts,
    `_sdl2` registry agreement and loader support assets;
    `ffi_runtime_test.go` covers real SDL2 marshalling/errors, explicit
    library-root failure, missing-symbol `ImportError` and cross-compile target
    matrix (Linux non-host explicit failure, macOS/Windows link success).
  - `internal/native/pygame_runtime_test.go` covers `Rect`/`Color`,
    `Surface` blit/metadata/close/ownership, headless display and env driver,
    event queue semantics, time/Clock, draw pixel probes, BMP image round-trip
    and SDL2_image errors, font/mixer unsupported imports, unsupported
    attributes and local-package shadowing.
- Compiler/CLI/integration tests:
  - `internal/compiler/import_compat_test.go` covers multi-portion namespace
    resolution/precedence and `IMP006` extension diagnostics;
    `internal/compiler/import_contract_test.go` covers effective `sys.path`,
    static `__all__`/`IMP007`, dynamic-import discovery/confinement and
    installed package roots; `internal/compiler/imports_test.go` covers base
    import diagnostics; `internal/compiler/library_paths_test.go` covers
    cleaned `LibraryPaths`, `NativeBindings` recording and installed pygame
    extension `IMP006`; `internal/compiler/stdlib_package_test.go` covers
    embedded package metadata, relative imports, shadowing, diagnostics
    filenames and unsupported-name diagnostics.
  - `internal/cli/importpath_test.go`, `internal/cli/import_run_test.go`,
    `internal/cli/cli_test.go` and `tests/integration/cli_test.go` cover
    `-I`/`--import-path` and `PYTHONPATH` resolution, duplicates/missing
    roots and `sys.path`; `internal/cli/librarypath_unit_test.go`,
    `internal/cli/librarypath_cli_test.go` and `run_args_test.go` cover
    `--library-path`/`SCUTE_LIBRARY_PATH`, `scute check` not opening libraries
    and `run` argument pass-through.
  - `tests/integration/import_phase11_test.go` covers built-binary installed
    package search roots/`sys.path`, dynamic imports and traversal
    confinement; `tests/integration/pygame_test.go` covers headless pygame
    binaries, explicit `--library-path` missing-library failure and
    `SCUTE_LIBRARY_PATH`.
  - `internal/stdlib/stdlib_test.go` checks every embedded source is
    registered and has its pinned header, and checks package pseudo-paths and
    dotted submodule metadata.
  - `internal/native/time_format_runtime_test.go` covers clocks, aliases and
    fixed-format specs; `internal/native/import_runtime_test.go` and
    `package_runtime_test.go` cover local module/package/namespace runtime
    behavior and local shadowing of built-ins.
- These tests encode both covered behavior and explicit failure paths. They do
  not claim that every CPython name in a partly covered module is implemented;
  absent names remain absent and fail explicitly as documented above.
