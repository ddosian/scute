# Phase 11 close-out report

**Status: Phase 11 is Complete.** This report records the measured evidence
for imports and ecosystem compatibility: configured search paths, installed
and embedded pure-Python packages, multi-portion namespace packages, dynamic
imports, the expanded pinned standard library, file/OS/bytes primitives, the
ADR-0015 native FFI boundary and the Scute-native `pygame` compatibility subset.
It is a statement about this repository and these suites, not a Python-wide or
full CPython-stdlib compatibility claim. See
[STDLIB.md](STDLIB.md), [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md),
[COMPATIBILITY.md](COMPATIBILITY.md) and
[ADR-0015](decisions/0015-native-extensions.md) for the contracts.

- Measurement date: 15 December 2026.
- Host: macOS/arm64.
- Reference interpreter: CPython 3.12.16
  (`SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12`).
- Toolchain: Go 1.27.4, Apple clang 21.0.0, LLVM lld.
- Runtime library for FFI tests: SDL2 present at
  `/opt/homebrew/lib/libSDL2-2.0.0.dylib`; CPython `pygame` is not installed on
  this host.
- Differential conformance: **77/77 fixture files pass, 0 skips** (fixture set
  unchanged from Phase 7; new Phase 11 coverage is in Go unit/runtime,
  integration and corpus tests). The optional CPython-pygame differential test
  skips when CPython pygame is absent.
- Real-world corpus: **50 programs — 47 exact CPython matches, 3 documented
  boundaries, 0 defects, 0 unexpected failures, 0 skips**. The previous file
  I/O boundary now passes.
- Standard-library coverage: **pinned native and embedded pure-Python subsets**,
  not the complete CPython 3.12 standard library; unlisted modules fail with
  `IMP001`.

---

## 1. Imports, packages and search paths (P11.01–P11.02)

`-I`/`--import-path` (including `-I=`/`--import-path=`) and `PYTHONPATH` are
parsed by every CLI command and combined with `Options.SearchPaths`: the entry
file's directory is searched first, then explicit flags, then `PYTHONPATH`
components. Roots are cleaned and deduplicated in first-seen order, empty
`PYTHONPATH` components are ignored, missing roots are tolerated, and empty
flag values are rejected as usage errors. Module components reject traversal,
path separators and volume syntax before any path is assembled; extension
sniffing scans only direct entries of configured roots. Cross-target builds do
not consult a host Python installation.

The effective search path is recorded in the verified IR and exposed at run
time as `sys.path`, a mutable list snapshot of the compile-time path. Mutating
`sys.path` does not change compile-time resolution. Local modules and packages
shadow embedded pure-Python packages and built-ins; built-ins and embedded
modules resolve only when no local file/package matches.

Installed pure-Python modules and packages found under search roots (including
site-packages-style directories) compile into the artifact through the ordinary
frontend and import graph; `__init__.py` packages, submodules, relative imports
and subpackage attachment work without a `__pycache__` or bytecode dependency.
PEP 420 namespace packages merge every matching portion across roots in
search-path order; regular package > extension file > source module > namespace
precedence applies within a root and earlier roots win across roots. The
runtime `__path__` of a multi-portion namespace exposes all portions in order.
A statically assigned top-level list/tuple `__all__` of string literals controls
`from module import *` (including underscore/imported names); missing `__all__`
exports report `IMP007`, and dynamic `__all__` falls back to public globals.

Extension-only modules (`.so`, `.pyd`, `.dylib`, `.abi3.so`, CPython-tagged
`.cpython-*` names, dotted paths and installed pygame-wheel layouts) are
reported with `IMP006` at compile time instead of being reported absent. Literal
`__import__`/`importlib.import_module` targets are resolved through the same
compile-time path, so extension-only literal targets also produce `IMP006` and
literal traversal produces `IMP001`.

Representative tests:

- `internal/cli/importpath_test.go`, `internal/cli/import_run_test.go`
- `internal/compiler/import_contract_test.go`,
  `internal/compiler/import_compat_test.go`,
  `internal/compiler/stdlib_package_test.go`
- `internal/native/import_phase11_runtime_test.go`
- `tests/integration/cli_test.go`,
  `tests/integration/import_phase11_test.go`

---

## 2. Pinned standard library and runtime primitives (P11.03)

Every module below is a documented subset pinned to CPython 3.12 behaviour with
explicit limits; [STDLIB.md](STDLIB.md) is the per-name source of truth.
Modules not in the registry fail with `IMP001`; there is no host-stdlib
fallback.

### Native additions and expanded built-ins

- **File I/O and streams:** `open(file, mode='r', buffering=-1, encoding=None,
  errors=None)` supports `r`/`w`/`a`/`x` with `b`/`t`/`+`, binary and text
  modes, file objects (`name`, `mode`, `encoding`, `closed`, `read`, `readline`,
  `readlines`, `write`, `writelines`, `flush`, `seek`, `tell`, `truncate`,
  `close`, `__enter__`/`__exit__`, iteration and `next()`), and `print` with
  `sep`/`end`/`file`/`flush`. Text streams use UTF-8/ASCII/Latin-1 with
  `strict`/`ignore`/`replace`; file access goes directly through the platform
  bridge with no userspace buffering or newline translation (`flush()` is a
  no-op, `tell()` is exact, CRLF is preserved). `buffering != -1`,
  `newline`/`closefd`/`opener`, starred arguments and non-`str` paths are
  explicit errors. Common errno/Windows errors map to catchable
  `FileNotFoundError`/`PermissionError`/`FileExistsError`/`IsADirectoryError`/
  `NotADirectoryError`/`OSError`.
- **`sys`:** `argv` (real process command line; `scute run FILE [ARG...]`
  forwards arguments), `stdin`/`stdout`/`stderr` text streams, `path` (runtime
  snapshot), `modules` (shared dict including pre-registered `__main__`),
  plus existing version/platform constants. Missing: `exit`,
  `getrecursionlimit`/`setrecursionlimit`, `_getframe`, tracing/profiling,
  `getsizeof`, path hooks.
- **`os` and `os.path`:** `environ`, `getcwd`, `chdir`, `listdir`, `mkdir`,
  `rmdir`, `remove`, `unlink`, `rename`, `replace`, `stat`, `getenv`,
  `putenv`, `unsetenv`; `os.stat` follows symlinks and returns a 10-field
  `os.stat_result` with CPython-shaped repr and integer-second timestamps.
  `os.path` is the embedded pure-Python `posixpath` module (`join`, path string
  helpers, predicates/metadata, `expanduser`/`expandvars`, `samefile`). Limits:
  `str` paths only, no `lstat`/symlink/chmod/utime/walk/scandir/open-fd/process
  APIs, `os.environ` direct mapping mutation does not update the OS
  environment, Windows `stat` uses a synthetic mode and zeroed metadata.
- **`time`:** `sleep`, `time_ns`, `perf_counter_ns`, `monotonic_ns` added to the
  existing wall/monotonic/perf clocks. On Darwin `monotonic`/`perf_counter`
  still alias the wall clock; Linux uses `CLOCK_MONOTONIC` and Windows
  `GetTickCount64`. No `process_time`, `strftime`/`strptime`, timezone helpers
  or `struct_time`.
- **`math`:** expanded to the CPython 3.12 function surface except `sumprod`
  (trigonometric, logarithmic, exponential, gamma/error, float helpers,
  `gcd`/`lcm`, `factorial`/`comb`/`perm`, `isqrt`, `prod`, `dist`, `fsum`,
  `isclose`, `modf`/`frexp`/`ldexp`, `nextafter`, `ulp`, and the existing core
  functions). Extended helpers use the host C math library: Linux host builds
  link `-lm` only for math-using programs; Windows targets and non-host math
  cross builds fail explicitly with a libm error. Simple programs remain
  libc/libm-free; `math.log(x, base)` divides logs and can differ in the last
  ulp from CPython.
- **`bytes`/`bytearray`:** byte 0..255 semantics, indexing/slicing/iteration/
  unpacking, membership, equality/ordering, concatenation/repetition,
  hashability (`bytes` hashable, `bytearray` unhashable), conversion builtins,
  UTF-8/ASCII/Latin-1 codecs with `strict`/`ignore`/`replace`, methods
  (`count`/`find`/`index`/`startswith`/`endswith`/`upper`/`lower`/`strip`/
  `split`/`join`/`replace`/`hex`/`decode`/`encode`), and bytearray mutation
  (`append`/`extend`/`insert`/`pop`/`remove`/`reverse`/`copy`/`clear`, item and
  slice assignment/deletion, `+=`). Limits: no `memoryview`, no other
  codecs/handlers, no `rfind`/`rsplit`/`translate`/`partition`/`fromhex`/
  `format`, and stepped bytearray slice deletion raises `NotImplementedError`.

### Embedded pure-Python batches

All embedded modules compile through the normal frontend/import graph; local
modules shadow them and missing names are compile-time diagnostics.

- **Batch 3:** `bisect`, `heapq`, `string`, `textwrap`, `statistics`.
- **Batch 4:** `abc` (`ABC`/`ABCMeta`, abstract decorators,
  `update_abstractmethods`, no virtual registration; `__abstractmethods__` is a
  tuple; checks run in `ABC.__init__`), `collections.abc` mixins, `enum`
  (`Enum`/`IntEnum`/`StrEnum`/`Flag`/`IntFlag`/`auto`/`unique`/`member`;
  standalone `IntEnum`/`StrEnum`, no class iteration/`len`/`Cls(value)` lookup),
  `types` (`SimpleNamespace`, `ModuleType`, `NoneType`, `FunctionType`), `typing`
  (runtime alias metadata; no `NamedTuple`/`TypedDict`, no annotation
  validation), `datetime` (`date`/`time`/`datetime`/`timedelta`/`timezone`;
  UTC for naive/local operations, fixed offsets only, no `strftime`/`strptime`/
  `isocalendar`/`astimezone`/pickling), and `collections.OrderedDict`.
- **Batch 5:** `io` (`open` delegating to the native builtin, `StringIO`,
  `BytesIO`; `buffering=-1`, no `newline`, generator iteration), `csv`
  (`reader`/`writer`/`DictReader`/`DictWriter`, dialect registry, quoting modes;
  readers are generators without `line_num`), `posixpath`/`os.path`,
  `importlib` (`import_module` with relative names, no-op
  `invalidate_caches`, explicit `reload` unsupported), `json.dump`/`load`, and
  filesystem-enabled `pathlib` (`cwd`/`home`, predicates, `open`/`read_text`/
  `read_bytes`/`write_text`/`write_bytes`/`stat`/`mkdir`/`touch`/`unlink`/
  `rmdir`/`rename`/`replace`/`iterdir`/`glob`/`rglob`/`resolve`/`absolute`/
  `match`/`as_uri`; POSIX-only, no symlink resolution, restricted
  `open`/`stat` options, polynomial hashes). `json` limits: `ensure_ascii`
  emits UTF-8 for non-ASCII, `\u` up to U+00FF only, hooks/`default`/`cls`
  rejected, 200-level circular cap.
- **Batch 6:** expanded `itertools` (`product`, `permutations`,
  `combinations`, `combinations_with_replacement`, `accumulate`, `starmap`,
  `groupby`, `tee`, `cycle`, `compress`, `pairwise`, `batched` with
  CPython-3.13-style `strict=`; some combinators materialise inputs, `groupby`
  yields lists, `tee` buffers), `functools` (`lru_cache`, `cache`,
  `cmp_to_key`, `total_ordering`; wrappers lack `cache_info`/`cache_clear` and
  `wraps` remains identity), expanded `re` (flags `I`/`M`/`S`/`X`/`A`/`U`/
  `NOFLAG`, backreferences, named groups, lookahead, callable/template
  `sub`/`subn`; no lookbehind/conditionals/inline flags/possessive forms,
  ASCII classes/case folding, patterns re-parse per call), and
  `collections.OrderedDict` plus standalone `Counter`/`defaultdict`/`deque`.

Representative tests:

- `internal/native/file_io_runtime_test.go`,
  `internal/native/os_runtime_test.go`,
  `internal/native/bytes_runtime_test.go`,
  `internal/native/stdlib_math_runtime_test.go`
- `internal/native/stdlib_batch4_runtime_test.go`,
  `internal/native/stdlib_batch5_runtime_test.go`,
  `internal/native/stdlib_batch6_runtime_test.go`
- `internal/stdlib/stdlib_test.go`
- Corpus: `tests/corpus/programs/boundary_file_io/main.py` now matches CPython.

---

## 3. Native FFI boundary per ADR-0015 (P11.04)

The accepted boundary is a **direct target-C-ABI shared-library FFI layer with
compiler-owned binding declarations**; Scute never embeds CPython or implements
the CPython C-API/ABI.

- **Declarations:** `internal/native/ffi_bindings.go` holds Go tables: module
  name (`_sdl2`), logical library (`SDL2`), per-OS candidate library names
  (Darwin dylibs, Linux `.so.0`/`.so`, Windows `SDL2.dll`), declared structs
  (`SDL_Rect`, `SDL_Point`, `SDL_Color`) and foreign function signatures.
  Validation rejects variadic functions, callbacks/function pointers, unions,
  bitfields, complex numbers, `long double`, SIMD/vector types, nested
  by-value structs and struct/scalar pointer returns before emission.
- **Code generation:** each declared function gets a statically typed LLVM
  wrapper generated from its signature (no libffi, generated C or generic
  runtime call engine). The supported marshalling subset covers `void`,
  `_Bool`, signed/unsigned 8/16/32/64-bit integers, `float`/`double`, opaque
  pointers, nullable C strings copied as UTF-8, naturally aligned structs by
  value and pointer (in/out/inout field tuples), scalar out/inout pointers and
  explicit padding. Out-of-range integers raise `OverflowError`, wrong types
  raise `TypeError`, and null pointers are rejected unless declared nullable.
  Foreign pointers are boxed kind-38 `native_pointer` handles
  (`type(ptr).__name__ == "native_pointer"`), not Python integers.
- **Loader seam:** per-target generated loader bridges use
  `dlopen`/`dlsym`/`dlerror` on Darwin/Linux and
  `LoadLibraryExW`/`GetProcAddress`/`GetLastError` on Windows. Embedded
  `libSystem.tbd` and `kernel32` import-library assets declare the needed
  symbols. Every declared symbol is resolved eagerly when the binding module
  initializes; there is no lazy/global fallback lookup. Missing libraries and
  missing symbols raise catchable `ImportError` naming the module, library,
  candidates, searched roots, symbol, target and captured loader error.
- **Library roots:** `--library-path DIR` (repeatable) and
  `SCUTE_LIBRARY_PATH` supply roots cleaned/deduplicated in order, with flags
  first. Non-empty explicit roots search only those roots and disable the
  platform-default search, so missing libraries can be forced deterministically.
  With no explicit roots, documented defaults are searched on Darwin
  (`/opt/homebrew/lib`, `/usr/local/lib`, `/usr/lib`) and Linux
  (`/usr/local/lib`, `/usr/lib`, `/lib` and multiarch directories), followed by
  the plain candidate name; Windows searches the plain candidate name or
  explicit roots. Missing roots are preserved and reported by the loader.
  Libraries open only at run time when an FFI-backed module is imported;
  `scute check` and builds never open them.
- **Link policy:** simple programs remain syscall-only and SDK-free. Host Linux
  builds add `-lc` only when a platform, FFI or math bridge is needed, plus
  `-ldl` for FFI and `-lm` for libm; Darwin uses `libSystem`; Windows uses
  kernel32. Non-host cross-compilation explicitly fails for non-Windows POSIX
  file/OS
  programs, Linux-target FFI programs (missing dynamic-loader link metadata)
  and any math/libm program (Windows has no libm path). Darwin/Windows FFI
  cross links succeed using the embedded loader metadata but require SDL2 and a
  system loader on the target at run time.
- **`IMP006`:** compile-time diagnostic for static imports and literal dynamic
  imports that resolve only to CPython-style extension files. For non-literal
  dynamic names, the runtime dispatcher has no filesystem loader and raises
  `ModuleNotFoundError` when the name is not compiled or built in; the ADR's
  desire for a runtime `IMP006` tag on non-literal extension resolution is a
  documented follow-up rather than implemented filesystem probing.

Representative tests:

- `internal/native/ffi_test.go` (declaration/type validation, struct layouts,
  stdlib registry consistency, loader asset symbols)
- `internal/native/ffi_runtime_test.go` (SDL2 marshalling, explicit empty-root
  failure, missing-symbol `ImportError`, cross-compile limits)
- `internal/compiler/library_paths_test.go`,
  `internal/compiler/import_compat_test.go`
- `internal/cli/librarypath_cli_test.go`,
  `internal/cli/librarypath_unit_test.go`
- `tests/integration/pygame_test.go` (built-binary explicit root and
  `SCUTE_LIBRARY_PATH` failure paths)

---

## 4. Dynamic imports and `sys.modules` (P11.05)

`__import__` is a real prebound function value implementing
`(name, globals=None, locals=None, fromlist=(), level=0)` with keyword and
positional binding; `fromlist` selects the leaf module and empty `fromlist`
returns the top-level package. Non-zero `level` raises catchable `ImportError`;
malformed names raise `ModuleNotFoundError`. Literal `__import__` and
`importlib.import_module` calls are statically discovered and their targets
compiled; missing literal names defer to a catchable runtime
`ModuleNotFoundError`, while literal traversal is a compile-time `IMP001`.
`importlib.import_module` resolves relative names against its `package`
argument and delegates to `__import__`; `invalidate_caches()` is a no-op and
`reload()` raises `NotImplementedError`.

A non-literal dynamic import compiles every embedded pure-Python built-in and
makes native built-in/FFI modules reachable; the runtime dispatcher resolves
only modules compiled into the artifact or built in, with no filesystem source
discovery, finders, path hooks or `__spec__`. `sys.modules` is one shared lazy
dictionary: modules register before their body runs, repeated imports return the
same object, and user overrides are returned by later imports and
`__import__` (a currently running module still returns its partial object).
`__main__` and built-in modules are registered.

Representative tests:

- `internal/native/import_phase11_runtime_test.go`
- `internal/compiler/import_contract_test.go`
- `internal/cli/run_args_test.go`
- `tests/integration/import_phase11_test.go`

---

## 5. Scute-native `pygame` compatibility subset (P11.06)

`pygame` is an embedded pure-Python package over the compiler-declared `_sdl2`
binding; it is **not** upstream pygame and cannot load CPython pygame wheels.
The supported subset:

- Package lifecycle and constants: `init`, `quit`, `get_init`, `error`,
  `version` (`ver = "2.6.0-scute"`, `vernum = (2, 6, 0)`), display/event/key/
  mouse/blend constants.
- `Rect`: constructors, mutable edge/corner/center/mid/size properties,
  indexing/len/iteration/equality/repr/copy, `move`/`inflate`/`clamp`/`union`/
  `unionall`/`intersect`/`colliderect`/`collidepoint` and in-place forms.
- `Color`: RGBA constructor forms, hex and curated named colors, components,
  indexing/iteration/equality/str/repr.
- `Surface`: 32-bit RGBA software surfaces over real `SDL_Surface*`:
  construction, `fill`, `blit` (no `special_flags`), `copy`, `convert`/
  `convert_alpha` (initialized display required), `get_at`/`set_at`,
  size/width/height/`get_rect`, flags/bitsize/bytesize/pitch/masks,
  colorkey/alpha/blendmode, clip, `tobytes`, idempotent `close`. Other depths,
  `subsurface`/`scroll`/`get_buffer` and `special_flags` are explicit errors.
- `display`: headless `dummy` driver default when `SDL_VIDEODRIVER` is unset;
  `init`/`quit`/`get_init`/`set_mode` (only flags `0`/`RESIZABLE`, depth `0`/`32`),
  `set_caption`/`get_caption`, `get_surface`, `flip`, `update`, `get_driver`.
  `set_mode` creates a real SDL window and borrowed surface; `quit` destroys the
  window and invalidates the borrowed surface without a double free.
- `event`: `Event` construction/equality/repr and `get`/`poll`/`pump`/`peek`/
  `clear`/`post` for `QUIT`, `KEYDOWN`, `KEYUP`, `MOUSEMOTION`,
  `MOUSEBUTTONDOWN`, `MOUSEBUTTONUP`, `WINDOWEVENT` and `TEXTINPUT` using real
  `SDL_PushEvent`/`SDL_PollEvent`; unsupported event types fail explicitly and
  undecoded polled events return type-only events.
- `time`: `get_ticks`, `delay`, `wait`, and `Clock` with `tick`,
  `tick_busy_loop`, `get_time`, `get_rawtime`, `get_fps` through
  `SDL_GetTicks`/`SDL_Delay`; measured/approximate timing only.
- `draw`: `rect`, `line`, `lines`, `circle`, `ellipse`, `polygon` writing real
  pixels with pygame width/clip semantics; boundary pixels can differ from
  pygame's rasteriser.
- `image`: BMP-only `load`/`save` via SDL2 BMP RWops, `tobytes` (`RGBA`/`RGB`),
  `frombytes`/`frombuffer` (copying); non-BMP formats raise `pygame.error`
  naming missing SDL2_image.
- `key`/`mouse`: common key/modifier/scancode/button constants and deterministic
  headless state helpers; no real device capture claimed.

`pygame.font` and `pygame.mixer`/`pygame.mixer.music` raise explicit
`ImportError` naming the unbound SDL2_ttf and SDL2_mixer libraries; other
upstream modules (`transform`, `sprite`, `mask`, ...) are absent and fail with
explicit attribute/missing-module errors. Surfaces/windows are freed by explicit
`close()`/`pygame.quit()` or process exit, not finalizers. SDL2 must be
available at run time; `scute check` and builds do not open it; cross-compiled
FFI binaries need target SDL2 and loader provisioning (Linux-target FFI
cross-builds from another host are rejected).

Evidence: the native runtime tests in
`internal/native/pygame_runtime_test.go` compare pinned expected outputs
(rect/color geometry, surface/blit/metadata, headless display ownership, video
driver error path, event queue, clock bounds, draw probes, BMP round-trip and
error paths, unsupported modules/attributes and local-module shadowing), and
`tests/integration/pygame_test.go` builds a binary and runs a headless smoke
program plus explicit library-path failure cases.
`tests/conformance/pygame_differential_test.go::TestPygameSubsetMatchesCPython`
compares the supported subset against a CPython pygame installation when one is
available (Rect/Color/Surface/draw/display basic output) and skips cleanly when
CPython pygame is absent. CPython pygame was not installed on the verification
host, so that differential test skipped locally; the pinned outputs and
integration smoke were the executed evidence. Running the differential test in
CI with a pinned CPython pygame/SDL2 environment remains a follow-up.

---

## 6. Diagnostics, security and documentation (P11.07)

Import diagnostics `IMP001`–`IMP007` are covered by unit and integration tests:
missing module (`IMP001`), circular import (`IMP002`), unsupported import form
(`IMP003`), missing from-import name (`IMP004`), bad relative import (`IMP005`),
extension-only module (`IMP006`) and missing `__all__` export (`IMP007`).
Search-path resolution is confined to configured roots; traversal/separators/
volume syntax are rejected, extension sniffing scans only direct entries, and no
path falls back to the host Python installation. `scute check` and builds never
open FFI libraries.

Documentation updates in Phase 11 cover
[STDLIB.md](STDLIB.md), [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md),
[COMPATIBILITY.md](COMPATIBILITY.md), [README.md](../README.md),
[ROADMAP.md](../ROADMAP.md), [AGENTS.md](../AGENTS.md),
[CHANGELOG.md](../CHANGELOG.md) and this report. The corpus manifest remains 50
programs; `boundary_file_io` is now an ordinary passing program, leaving three
documented boundaries. Pygame coverage is in the runtime and integration tests
rather than a corpus manifest program.

---

## 7. Measured results and reproduction

Local verification ran on the host/environment listed at the top with
`SDL_VIDEODRIVER` unset for pygame headless tests and with host SDL2 present.
The full package set was run with:

```sh
SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12 go test -count=1 -parallel 2 ./...
```

Every package passed except `internal/native`, where the 2-way test parallelism
made the large native package exceed the default 10-minute package timeout
while serialising many clang compilations; rerunning the package with
`go test -count=1 -parallel 4 -timeout 20m ./internal/native` passed cleanly.
(An earlier unbounded-parallel native run had one transient `signal: killed`
from the OS during concurrent clang compilation; the isolated failing test
`TestNativeDynamicImports` and the bounded runs passed.) Targeted commands:

```sh
SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12 go test -count=1 ./tests/conformance/...
SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12 go test -count=1 ./tests/corpus -run TestRealWorldCorpus -v
SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12 go test -count=1 ./tests/corpus -run TestCorpusOptimizedAndUnoptimizedAgree
SCUTE_PYTHON=/Users/ddos/.local/bin/python3.12 go test -count=1 ./tests/corpus -run TestCorpusManifest
```

Differential conformance remains 77/77 fixture files passing with no skips.
The optional `TestPygameSubsetMatchesCPython` differential test was also run
and skipped (`CPython pygame is not installed`). The corpus runner reported:

```text
corpus summary: total=50 pass=47 expected-failure=3 (boundary=3 defect=0) unexpected-failure=0 skipped=0
```

The three remaining documented boundaries are:

| Program | Pinned diagnostic |
|---------|-------------------|
| `boundary_format_spec` | f-string format specs other than `.[0-9]f` |
| `boundary_int_base` | `int(s, base)` |
| `boundary_percent_format` | `%` string formatting |

`boundary_file_io` now matches CPython exactly. SDL2-dependent native and
integration tests skip cleanly when SDL2 is not present in the documented
platform library roots; on this host they ran. The cross-compilation tests
(`internal/native/cross_compile_test.go`, `ffi_runtime_test.go`,
`file_io_runtime_test.go`, `stdlib_math_runtime_test.go`) passed with explicit
diagnostics for the unsupported cross-link cases listed above. The remaining
packages (`internal/compiler`, `internal/cli`, `internal/stdlib`,
`internal/optimizer`, frontend packages, scripts, `tests/integration`,
`tests/conformance` and `tests/corpus`) all passed in the combined run.
Race-detector and wall-clock timing measurements were not run for this report;
generated reports remain the authoritative per-fixture/per-program outputs for a
commit.

---

## 8. Known gaps, divergences and follow-ups

- **Pinned subsets, not full stdlib:** the supported standard-library surface
  is the measured registry in [STDLIB.md](STDLIB.md); all other modules fail
  with `IMP001`. Limits are documented per module (file/OS/bytes primitives,
  math/libm, JSON, `re`, `datetime`, `typing`, `abc`, `enum`, `dataclasses`,
  `collections`/`itertools`/`functools`, `pygame`).
- **Import model is static and frozen:** installed packages and literal dynamic
  targets are compiled into the artifact; non-literal dynamic imports resolve
  only compiled/built-in modules. There are no finders, path hooks, `__spec__`
  or runtime filesystem extension probing; `IMP006` is compile-time (the
  ADR-0015 runtime `IMP006` tag for non-literal extension resolution remains a
  follow-up). A missing name during package mid-initialization reports
  `AttributeError` rather than CPython's `ImportError`.
- **No CPython extension loading and limited FFI:** upstream CPython C
  extensions (including unmodified pygame wheels) are rejected with `IMP006`.
  Only compiler-declared `_sdl2` bindings exist; Python cannot load arbitrary
  libraries or resolve symbols. Variadics, callbacks/function pointers, unions,
  bitfields, complex/long-double/SIMD types, nested by-value structs and
  pointer returns are rejected; calls are synchronous with no foreign-thread
  callbacks/GIL.
- **Pygame subset limits:** no SDL2_ttf (`font`), no SDL2_mixer (`mixer`/
  `music`), no SDL2_image non-BMP formats, no `transform`/`sprite`/`mask`/
  `subsurface`, no `special_flags` blits, only 32-bit RGBA surfaces and
  `0`/`RESIZABLE` display flags, a documented event subset and approximate
  draw/timing behavior. No automatic native-resource finalization; surfaces
  must be closed or left to process exit. The CPython-pygame differential test
  exists but skips when CPython pygame is not installed; no live run was
  possible on the local host.
- **Platform/cross-build limits:** Windows targets and non-host math/libm cross
  builds reject math; non-host POSIX file/OS programs and Linux-target FFI
  cross builds fail at link time; cross-compiled FFI binaries require SDL2 and
  loader support on the target. On Darwin `time.monotonic`/`perf_counter` alias
  the wall clock.
- **Runtime foundations still pending:** no memory reclamation/GC (Phase 12)
  and no threads/scheduler/timers or custom `__await__` (Phase 13); no tagged
  release has been published yet.
