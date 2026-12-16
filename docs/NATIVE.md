# Native ABI

Scute compiles Python to a native executable through textual LLVM IR and a
hand-written assembly runtime. This document describes the implemented native
backend contract, target-aware bridges, FFI loader seam, value/kind layouts and
the per-target matrix for the current Phase 11 surface. Unsupported constructs
are rejected explicitly.

The decision is recorded in [ADR-0007](decisions/0007-native-codegen.md); the
FFI boundary is [ADR-0015](decisions/0015-native-extensions.md); the pipeline
contract is in [COMPILER_PIPELINE.md](COMPILER_PIPELINE.md).

---

## 1. Pipeline

```
Python source
  -> source, lexer, parser, semantic analysis
  -> typed Scute IR + verifier
  -> textual LLVM IR (.ll), 64-bit tagged i64 values
  -> clang + hand-written assembly runtime
  -> native executable
```

- The backend is `internal/native`; it is target-aware and emits textual LLVM
  IR, not assembly. It produces target-specific module code plus optional
  platform/FFI/math bridge helpers and records which optional bridges the
  program needs (`emitNeeds`: platform, FFI, math).
- The runtime is hand-written assembly, one file per target, under
  `internal/native/runtime/`.
- There is no `.scbc` file, no bytecode module and no VM. Bytecode is not part of
  the compiler or the product.
- There is no general C runtime, no generated C and no CRT startup. Simple
  programs use raw syscalls/kernel32 and reference no libc/libm/loader symbols.
  Programs that use file/OS primitives emit a target-aware bridge:
  - macOS/Linux: POSIX libc calls through `libSystem` (macOS already links it)
    or host `-lc` (Linux host target only when needed);
  - Windows: kernel32 API calls (`CreateFileA`, `ReadFile`, `WriteFile`,
    `SetFilePointerEx`, `GetFileSizeEx`, `CloseHandle`, `DeleteFileA`,
    `MoveFileExA`, directory/environment/stat APIs, `LoadLibraryExW`,
    `GetCommandLineA`, etc.);
  - FFI loader bridge: `dlopen`/`dlsym`/`dlerror` on POSIX (Linux host also
    `-ldl`) or `LoadLibraryExW`/`GetProcAddress`/`GetLastError` on Windows;
  - math bridge: libm symbols on host Linux (`-lm`); Windows and non-host math
    cross builds fail explicitly.
  The optional bridges are emitted as internal stubs that call
  `scute_rt_error` when a program does not use them, so simple programs keep
  their libc/libm/loader-free footprint and SDK-free cross-links.

`clang -O2` compiles the generated LLVM IR, assembles the target runtime and
links the executable. On macOS, `libSystem` is linked for the dynamic loader and
also resolves the POSIX file/OS bridge when that bridge is used; simple programs
do not call libc functions. To keep optimised code freestanding under
`-nostdlib`, each module emits small volatile-access definitions of the
memory/string helpers clang may reference (`memset`, `memcpy`, `memmove`,
`memcmp`, `bcmp`, `bzero`, `__bzero`, `strlen`) instead of linking a C runtime.

---

## 2. Target matrix and toolchain

| Target | Runtime file | Status |
|--------|--------------|--------|
| macOS / arm64 | `darwin_arm64.s` | Implemented, linked and executed |
| macOS / amd64 | `darwin_amd64.s` | Implemented; linked and executed under Rosetta |
| Linux / arm64 | `linux_arm64.s` | Implemented; linked and executed in a Linux container |
| Linux / amd64 | `linux_amd64.s` | Implemented; linked and executed in a Linux container |
| Windows / amd64 | `windows_amd64.s` | Implemented; linked and executed in the Windows CI test job |
| Windows / arm64 | `windows_arm64.s` | Implemented; linked and executed in the `windows-11-arm` CI test job |

The backend selects the runtime by the requested target (`GOOS`/`GOARCH`), not
by the host. The host target is the default. A missing runtime or unknown target
is an explicit operational error, not a silent fallback.

- `clang` discovery is `SCUTE_CLANG`, then `clang` on `PATH`.
- Host-target link flags:
  - macOS: `-O2 -nostdlib -Wl,-e,_start ... -lSystem` (`libSystem` is always
    linked for dyld and serves the optional platform bridge);
  - Linux: `-O2 -nostdlib -Wl,-e,_start`; host-target builds append `-lc` when
    the platform bridge, FFI or math is needed, `-ldl` additionally for FFI and
    `-lm` for math. Simple programs remain libc-free;
  - Windows: `-O2 -nostdlib -Wl,/entry:scute_start /subsystem:console ...
    -Wl,kernel32.lib`; kernel32 provides assembly runtime calls and the Windows
    platform/FFI bridges.
- The entry point is `_start` on macOS/Linux and `scute_start` on Windows. There
  is no C `main` and no CRT startup.
- Explicit cross-target link restrictions (returned before `clang` runs):
  - a program needing the POSIX platform bridge (file/OS) cannot be
    cross-compiled to a non-host non-Windows target;
  - a Linux-target FFI program cannot be cross-compiled from another host
    (missing dynamic-loader link metadata / `-ldl`);
  - any math/libm program fails for Windows and for non-host targets (host
    Linux works with `-lm`; host macOS resolves libm through `libSystem`).
    Simple programs and supported platform-bridge programs keep using embedded
    link support.
- `scute check` does not invoke any of this and needs no toolchain.
- macOS/arm64 is the primary validated target; macOS/amd64, Linux/arm64/amd64,
  Windows/amd64 and Windows/arm64 are executed natively by the CI test matrix
  (`macos-latest`, `macos-15-intel`, `ubuntu-latest`, `ubuntu-24.04-arm`,
  `windows-latest`, `windows-11-arm`).

### Cross-compilation

Any of the six targets can be built from any supported host with
`scute build --target OS/ARCH` or `scute compile --target OS/ARCH`
(`native.Options.Target` / `compiler.Options.Target` in the Go API). Supported
spellings are `darwin/arm64`, `darwin/amd64`, `linux/arm64`, `linux/amd64`,
`windows/amd64` and `windows/arm64`; an empty target means the host.

Non-host targets pass an LLVM triple and `-fuse-ld=lld` to clang:

- `darwin/arm64` → `-target arm64-apple-macos11`
- `darwin/amd64` → `-target x86_64-apple-macos11`
- `linux/arm64` → `-target aarch64-unknown-linux-gnu`
- `linux/amd64` → `-target x86_64-unknown-linux-gnu`
- `windows/amd64` → `-target x86_64-pc-windows-msvc`
- `windows/arm64` → `-target aarch64-pc-windows-msvc`

The build machine needs `clang` with all LLVM targets plus the LLVM lld linkers
on `PATH` (`ld.lld` for ELF, `ld64.lld` for Mach-O and `lld-link` for PE). No
target SDK or cross-compiler sysroot is required for the supported cross-link
cases: cross Darwin links use the embedded `support/libSystem.tbd` stub for the
`libSystem` load command, and cross Windows links use embedded `kernel32` import
libraries (`support/kernel32_amd64.lib`, `support/kernel32_arm64.lib`) generated
from `support/kernel32.def` (expanded for the file/OS, environment, command-line,
clock and loader APIs). Host-target builds keep using the normal system linker.
A cross build still rejects the optional-bridge cases listed in §2 (POSIX
platform bridge, Linux-target FFI, math/libm). Cross-compilation produces an
executable for the target; executing it needs a matching machine/OS or an
emulator and, for FFI modules, the target's SDL2 library at runtime.

A missing or failing `clang` or lld is an operational error with captured
output, not a Python diagnostic.

---

## 3. Value model

Runtime values are **64-bit tagged handles** (`i64` in LLVM IR):

- a value is a single 64-bit word;
- the three tag bits distinguish integer, boolean, `None`, string, float, list
  and tuple (tags 0–7; object tag 0 uses a leading kind word);
- boxed objects carry a dedicated kind word: iterators/ranges/slices,
  dictionaries, sets, function values, user-defined types and instances, bound
  methods, exception values, generators, big integers, local/package modules,
  property and slot descriptors, `NotImplemented`, `super`, classmethod/
  staticmethod, coroutines (kind 29), async generators/awaitables (kinds
  30–33), and the Phase 11 additions:
  - **kind 34 `bytes`**: `[kind][byte length][inline data at +16]`, immutable
    payload padded to the allocator's eight-byte alignment; NUL bytes are
    stored by length, never C-string terminated;
  - **kind 35 `bytearray`**: `[kind][length][capacity][data ptr]` with a
    stable header so aliases observe in-place mutation/growth; only the
    separately allocated data buffer is replaced when capacity grows;
  - **kind 36 file/stream**: 11 words
    `[kind][handle][mode flags][closed][name][mode][encoding][errors][is_standard][encoding code][errors code]`
    (flags: 1 read, 2 write, 4 append, 8 create, 16 exclusive, 32 truncate,
    64 binary);
  - **kind 37 `os.stat_result`**: `[kind][st_mode][st_ino][st_dev][st_nlink][st_uid][st_gid][st_size][st_atime][st_mtime][st_ctime]`
    (10 tuple-like fields, integer-second times);
  - **kind 38 `native_pointer`**: `[kind][raw pointer word]`, a boxed foreign
    handle returned by FFI bindings; `None` represents a nullable null pointer
    and Python cannot dereference or invent a raw pointer handle;
- there is no `ScuteValue*`, no boxed C struct and no C union;
- integers are signed 64-bit values in the bootstrap;
- strings are runtime-owned handles containing a length and bytes; they are
  UTF-8 byte strings, not Python codepoint sequences;
- lists, tuples, dicts and sets are runtime-owned arrays of tagged values;
  lists, dicts and sets grow by allocating a larger object and copying. Dict
  and set growth leaves a kind-13 superseded record; list growth leaves a
  negative-length header pointing at the replacement, so aliases resolve to the
  live object (ADR-0008, ADR-0009);
- `True`, `False` and `None` are singleton values.

The runtime's kind table is fixed in `internal/native/container_ir.go`; kinds
0–7 are the primitive/container tags and kinds 8–38 are documented in the
emitted `containerKind*` constants and in the `internal/native/*_ir.go` helper
headers (bytes/file/stat/FFI pointer layouts above).

The exact tag layout is owned by the assembly runtime and the emitted container
helpers. Generated LLVM IR and the runtime must agree on it, but it is not a
public ABI and may change while language coverage grows.

Container storage is allocated by a general bump allocator emitted as
target-independent LLVM IR. It starts empty and requests fresh anonymous
mappings from the runtime as it grows, so there is no fixed arena limit; nothing
is reclaimed, and a failed mapping is an explicit `MemoryError`. Float cells
keep their separate fixed pool. A reclaiming allocator is still future work and
must not depend on libc. Dict and set lookup scans entries linearly; sets
iterate in insertion order, a deliberate divergence from CPython's hash order.

---

## 4. Generated code ABI

- The assembly runtime defines the entry point (`_start`/`scute_start`), calls the
  generated module entry, and exits through the platform exit path with status 0
  or a runtime error status.
- Generated Python functions are LLVM functions returning `i64` and taking
  `(i32 argc, ptr argv, i64 closure)`. The bootstrap binds positional, keyword,
  default, keyword-only, `*args` and `**kwargs` parameters for direct calls and
  returns a tagged value. `closure` is the function object; nested functions read
  their captured cells from it.
- The convention is private to the emitter and runtime. It is not a C ABI and is
  not stable for external callers.
- Star-expanded call arguments (`f(*xs)`, `f(**d)`) are rejected explicitly.
  Calls through function values use the indirect positional convention.
- `scute_call_value` dispatches function values (kind 14), user-defined types
  (kind 15), bound methods (kind 17) and built-in exception classes (kind 18).
  Calling a type allocates an instance and invokes the class dictionary's
  `__init__` with the instance prepended; a bound method prepends its receiver;
  an exception class constructs an exception value.
- Class bodies are executed as ordinary generated functions whose `argv[0]` is
  the class namespace dictionary; `LOAD_NAME`/`STORE_NAME`/`DELETE_NAME` use
  that dictionary and fall back to module globals.
- Type objects carry a slot count after the class dictionary; `-1` means no
  `__slots__`, otherwise instances carry that many trailing slot words and no
  general dictionary. Attribute access implements data/non-data descriptor
  precedence, `property` (kind 22), slot descriptors (kind 23), the
  `__getattr__`/`__setattr__`/`__delattr__` hooks and `__set_name__`.
- Types carry an internal C3 MRO list after the slot count, exposed as a tuple
  through `__mro__`. `super()` uses the implicit `__class__` cell and the
  frame's first argument. Built-in type objects are lazily interned for
  `type()`/`isinstance`/`issubclass`.
- User-class binary/comparison dispatch uses `__r*` reflected hooks and the
  kind-25 `NotImplemented` singleton. Augmented assignment lowers to
  `INPLACE_BINARY`; built-in containers fall back to the binary protocol.
- `WITH_ENTER`/`WITH_EXIT` call the context-manager protocol and route cleanup
  through the same exception regions and pending-exception checks.
- Exact numeric helpers compare bigint/float without lossy conversion and
  implement correctly rounded true division and power edges without libm.
- The cooperative error channel keeps pending/current exception slots. Lookup
  and call helpers call `scute_raise` and the emitter checks the pending flag
  after converted instructions, branching to the block's exception handler.
- Package module objects carry a `__path__` attribute; submodules attach to
  their parent package through `scute_module_set_attr`.
- Generator functions return a generator object (kind 19) with a heap frame and
  resume state. The body starts on the first `next`/iteration, not at call time.
  The object also carries the sent value, return value and running flag, so
  `send`, `throw` and `close` inject into the suspended yield and a generator
  `return` surfaces as `StopIteration.value`. `YIELD_FROM` is an explicit
  delegation loop that forwards `next`/`send`/thrown exceptions, closes the
  delegate on `GeneratorExit` and propagates its return value. Generator resumes
  join the frame stack for uncaught tracebacks.
- Coroutine functions return a coroutine object (kind 29) with a heap frame.
  The body starts only when awaited or driven with `send(None)`; `await` drives
  nested coroutines and propagates values and pending exceptions. The current
  slice is single-shot because nothing can suspend externally yet.
- Async generators are kind 30 and share the generator resume machine. They
  expose `__aiter__`/`__anext__`/`asend(None)`/`aclose`/limited `athrow`;
  `async for` drives them through the same inline await, and `async with`
  awaits `__aenter__`/`__aexit__` with synchronous-with suppression and cleanup
  semantics. There is no scheduler or external suspension source.
- Local modules, regular/namespace packages and embedded pure-Python modules
  are compiled into the artifact as additional top-level units with namespaced
  globals (namespace packages have empty bodies; embedded packages expose a
  deterministic pseudo-path). The first import initialises the module; later
  imports return the cached module object (kind 21). Every import path consults
  the shared `sys.modules` dict first (user overrides win for non-running
  modules) and registers the module before its body runs; circular static
  imports are rejected at compile time, while a re-entered ancestor package
  returns its partial object. Module objects carry `__path__` with every
  namespace/package directory in search order.
- `sys.path` is materialised from `ir.Program.SearchPaths` as a mutable list;
  mutating it never changes the already compiled import graph. `__import__` is
  prebound as a real function value and dispatches through compiled/built-in
  module resolvers; `importlib.import_module` delegates to it. Literal dynamic
  targets are compiled into the artifact; non-literal dynamic imports compile
  all embedded pure-Python built-ins and mark native/FFI built-ins reachable.
- `sys.argv` is built from the process entry `argc`/`argv` captured by the
  runtime (Darwin/Linux register or stack capture; Windows parses
  `GetCommandLineA` with a small quote/whitespace splitter into the emitted
  list). `sys.stdin`/`stdout`/`stderr` lazily create kind-36 standard file
  objects (`is_standard=1`, UTF-8 strict, modes `r`/`w`).
- Bytes/bytearray, file, `os.stat_result` and FFI pointer values use the kind
  34–38 layouts above. The bytes/bytearray codec helpers handle UTF-8, ASCII
  and Latin-1 with strict/ignore/replace; file helpers call the platform bridge
  and never buffer; OS helpers call the same bridge and map errors to Python
  exception classes; stat results are kind-37 records with attribute/index
  dispatch and repr.
- FFI binding modules have a generated module-init helper that opens the
  declared library candidate through the target loader, resolves **every**
  declared symbol eagerly, caches handles/function pointers for the process
  lifetime, and raises a catchable `ImportError` naming module, library,
  candidates, searched paths, missing symbol, target and loader error.
  Typed wrappers marshal tagged Python values to/from exact C signatures and
  set the cooperative error channel for type/overflow/null errors; generated
  binders make foreign functions first-class and keyword-callable. Python
  code cannot invoke the loader directly.
- `open()`/file methods/`print(file=...)` and `os` functions call the emitted
  platform bridge (`scute_os_*`); `os.environ` is a lazily built Python dict
  backed by the process environment, with `putenv`/`unsetenv` also calling the
  host setter and copying the result into the dict.
- Recursion uses the native stack. There is no Python recursion-limit check yet.

Runtime errors carry file/line/function frame metadata and render CPython-shaped
uncaught tracebacks; there is no Python frame or traceback object and no
source-line echo (see §9).

---

## 5. Runtime surface

Generated LLVM IR calls a small runtime interface. The bootstrap declarations
are:

```llvm
declare void @scute_rt_print(i64)
declare i64  @scute_rt_truth(i64)
declare i64  @scute_rt_unary(i64, i64)
declare i64  @scute_rt_binary(i64, i64, i64)
declare i64  @scute_rt_compare(i64, i64, i64)
declare void @scute_rt_error(ptr)
declare ptr  @scute_rt_str(i64)
declare void @scute_rt_write_raw(ptr)
declare ptr  @scute_rt_map(i64)
declare i64  @scute_rt_time_us()
declare i64  @scute_rt_time_ns()
declare i64  @scute_rt_monotonic_ns()
declare void @scute_rt_sleep_ns(i64)
; per-target runtime entry/argv capture:
@scute_rt_argc_value = external global i64   ; Darwin/Linux
@scute_rt_argv_value = external global ptr   ; Darwin/Linux
declare ptr @scute_rt_command_line()         ; Windows (GetCommandLineA)
```

- `scute_rt_print` writes one primitive tagged value to stdout and appends a
  newline.
- `scute_rt_truth` implements truthiness for the primitive value types.
- `scute_rt_unary`, `scute_rt_binary` and `scute_rt_compare` implement the
  supported primitive operations.
- `scute_rt_str` formats a primitive value into static or scratch storage.
- `scute_rt_write_raw` writes a NUL-terminated byte string to stdout without a
  newline; the emitted container helpers use it for repr output.
- `scute_rt_map` requests a fresh anonymous read/write mapping for the general
  container allocator (`mmap` on macOS/Linux, `VirtualAlloc` on Windows).
- `scute_rt_error` writes an internal runtime error message to stderr and exits
  non-zero. Converted Python error families flow through the cooperative
  channel (`scute_raise`) instead; `scute_rt_error` remains for internal
  invariants and a few unconverted helpers/arity paths.
- `scute_rt_uncaught` writes an uncaught-exception report (including implicit/
  explicit cause chains and notes) to stderr and exits 1.
- `scute_rt_time_us`/`scute_rt_time_ns` return wall-clock microseconds/
  nanoseconds since the Unix epoch through `gettimeofday` (macOS),
  `clock_gettime(CLOCK_REALTIME)` (Linux) or `GetSystemTimeAsFileTime`
  (Windows). `scute_rt_monotonic_ns` uses `clock_gettime(CLOCK_MONOTONIC)` on
  Linux, `GetTickCount64`×1e6 on Windows (millisecond resolution) and
  **currently aliases `scute_rt_time_ns` on Darwin** (wall-clock divergence;
  `gettimeofday` gives microsecond resolution). `scute_rt_sleep_ns` sleeps
  through `select` (macOS), `nanosleep` (Linux) or `Sleep` (Windows, rounded up
  to milliseconds) and returns immediately for non-positive durations.
- `scute_rt_argc_value`/`scute_rt_argv_value` are captured at process entry on
  Darwin/Linux; Windows exposes `scute_rt_command_line` (forwarding
  `GetCommandLineA`) and the emitted argv builder splits it. `sys.argv[0]` is
  the executable path.
- The runtime is implemented in assembly per target and uses raw syscalls:
  `write`, `exit`, `mmap`, `munmap`, clock calls (Darwin/Linux) or kernel32
  calls (Windows: `GetStdHandle`, `WriteFile`, `ExitProcess`, `VirtualAlloc`,
  `GetSystemTimeAsFileTime`, `GetTickCount64`, `Sleep`, `GetCommandLineA`).
- On Darwin, syscalls use the Darwin ARM64/AMD64 convention; Linux and Windows
  runtimes follow their own conventions. The optional `scute_os_*` platform
  bridge and `scute_ffi_*` loader/wrapper helpers are emitted as LLVM IR and
  call the host APIs described above; when unused they become stubs that call
  `scute_rt_error`.

Lists, tuples, `range`, iterators, container repr, membership and `len` are
implemented as target-independent LLVM IR helpers (`scute_c_*`/`scute_m_*`)
emitted by `internal/native`; the assembly runtimes keep tag dispatch,
primitives, clocks, entry/argv, memory mapping and the raw write path.

`print` accepts one or more positional arguments with `sep`, `end`, `file` and
`flush` keyword arguments: `file=None` writes to stdout through the raw write
path, a file object writes through the file helper, and another object is
called through its `write`/`flush` methods. Unknown keywords and starred
arguments are rejected before code generation; `sep`/`end` must be `str`.

### Target-aware platform bridge

The emitter is selected by the requested target and emits one of two platform
bridges when `usesPlatform` is set (file I/O, `sys` streams, `os`, environment
and stat):

- **POSIX bridge** (macOS and Linux): emits LLVM declarations/call wrappers for
  `open`/`read`/`write`/`lseek`/`close`/`ftruncate`, `getcwd`/`chdir`/`mkdir`/
  `rmdir`/`unlink`/`rename`, `stat`, `opendir`/`readdir`/`closedir`,
  `getenv`/`setenv`/`unsetenv`, and `environ`; errno comes from `__error`
  (macOS) or `__errno_location` (Linux), and macOS amd64 uses `stat$INODE64`.
  Open flags/stat field offsets differ per OS/arch (including Darwin arm64/amd64
  and Linux amd64/arm64). `os.stat_result` values are read from the host `struct
  stat` offsets and have integer-second timestamps.
- **Windows bridge**: emits kernel32 calls such as `CreateFileA`, `ReadFile`,
  `WriteFile`, `SetFilePointerEx`, `GetFileSizeEx`, `CloseHandle`,
  `DeleteFileA`, `MoveFileExA`, `CreateDirectoryA`, `RemoveDirectoryA`,
  `GetCurrentDirectoryA`, `SetCurrentDirectoryA`, `GetFileAttributesA`,
  `FindFirstFileA`/`FindNextFileA`/`FindClose`, `GetEnvironmentVariableA`/
  `SetEnvironmentVariableA`, `GetLastError`, `GetStdHandle`, `SetEndOfFile`,
  `GetEnvironmentStringsA`/`FreeEnvironmentStringsA`, and for FFI the loader
  APIs. Windows stat fills a synthetic mode (directory/file read-only or
  writable) and file size; other fields and timestamps are zero.
- Both bridges map common error codes to `FileNotFoundError`, `PermissionError`,
  `FileExistsError`, `IsADirectoryError`, `NotADirectoryError` or `OSError` and
  publish the exception on the cooperative channel. When `usesPlatform` is
  false, `emitBridgeStubs` emits internal stubs calling `scute_rt_error`
  ("file/OS runtime support is not linked") and no libc/kernel32 bridge symbols
  are referenced. Windows kernel32 symbols remain required by the assembly
  runtime itself.

The link step uses the bridge requirements: Linux host-target builds append
`-lc` when platform/FFI/math is needed, `-ldl` for FFI and `-lm` for math;
Windows always links `kernel32.lib`; macOS always links `-lSystem`. Cross
builds with unsupported bridge requirements fail before invoking `clang`.

### FFI loader seam (ADR-0015)

The compiler owns the complete FFI declaration model in
`internal/native/ffi_bindings.go`: module name, logical library, per-target
candidate file names, struct layouts and function signatures. Declarations are
validated at build/emission time; invalid shapes are explicit backend errors.
The only shipped binding is `_sdl2` (SDL2) with candidates
`libSDL2-2.0.0.dylib`/`libSDL2-2.0.dylib`/`libSDL2.dylib` on Darwin,
`libSDL2-2.0.so.0`/`libSDL2-2.0.so`/`libSDL2.so` on Linux and `SDL2.dll` on
Windows.

- **Loader bridge:** on POSIX the emitted runtime declares `dlopen`, `dlsym`
  and `dlerror` (`RTLD_NOW|RTLD_LOCAL` on Darwin, `RTLD_NOW` on Linux); on
  Windows it declares `LoadLibraryExW`, `GetProcAddress`, `GetLastError`,
  `FreeLibrary` and `MultiByteToWideChar` (UTF-8 path conversion). Failure
  captures a loader error string into a tagged string.
- **Search roots:** `ir.Program.LibraryPaths` carries explicit roots from
  `--library-path` and `SCUTE_LIBRARY_PATH` (cleaned, deduplicated, flags
  first). When non-empty, *only* those roots are searched, trying every
  candidate in the first root before moving to the next (joined as
  `root/sep/candidate`; on Windows the joined path is passed to
  `LoadLibraryExW`). When empty, POSIX targets search documented platform
  defaults first (Darwin `/opt/homebrew/lib`, `/usr/local/lib`, `/usr/lib`;
  Linux `/usr/local/lib`, `/usr/lib`, `/lib`, `/usr/lib/x86_64-linux-gnu`,
  `/usr/lib/aarch64-linux-gnu`, `/lib/x86_64-linux-gnu`,
  `/lib/aarch64-linux-gnu`) and then the plain candidate name; Windows
  searches only the plain candidate name when no explicit roots are given.
  `scute check`/build never open libraries; the loader runs only when an
  FFI-backed module is imported at run time.
- **Eager resolution:** a generated `@scute_ffi_<module>_init` helper checks
  the cached handle, opens the first candidate that succeeds, then resolves
  every declared exported **and internal** symbol up front. Missing libraries
  or symbols raise a catchable `ImportError` whose message names the module,
  logical library, candidate list, searched paths, specific missing symbol (if
  any), target string and loader error. Handles and symbol pointers are cached
  for process lifetime. `scute_ffi_<module>_ready`/`loaded` globals track
  initialization.
- **Type subset and marshalling:** declaration types include void, bool,
  signed/unsigned i8/i16/i32/i64, f32/f64, opaque pointers, C strings, declared
  naturally aligned structs by value or pointer, scalar out/inout pointers and
  explicit padding. Pointer direction `in`/`out`/`inout` determines whether a
  Python field tuple is supplied and/or copied back in the result tuple; out
  parameters contribute no Python argument and are appended to the returned
  tuple. Struct layout uses natural 64-bit alignment/little-endian sizes with
  explicit padding; nested by-value structs, unions, bitfields, callbacks,
  variadics, complex/long-double/SIMD and pointer returns are rejected at
  validation time. Scalars are range-checked per declared C width; bigints or
  out-of-range tagged ints raise catchable `OverflowError`; wrong types and
  null/non-null pointer violations raise `TypeError`. Opaque pointers become
  kind-38 `native_pointer` boxes; null nullable results become `None`; C
  strings are copied in/out. Generated wrappers never dereference a pointer
  supplied by Python.
- **Exports/helpers:** raw SDL2 functions are exported from `_sdl2` under
  their C names; narrow generated helpers (`sdl_create_surface`,
  `sdl_surface_info`, pixel/event and BMP wrappers) perform SDL2 struct field
  access that the C signature cannot express directly, using resolved internal
  SDL2 symbols. Every exported function has a first-class binder and supports
  keyword calls where parameters are named.
- **Link-time gating:** if the program never reaches an FFI module, only stub
  init functions are emitted and no loader symbols are referenced. When FFI is
  reachable, Linux host-target builds add `-lc -ldl`; Darwin uses `-lSystem` and
  Windows uses `kernel32.lib`. Non-host Linux cross-builds of FFI programs fail
  explicitly because loader link metadata is unavailable; Darwin/Windows cross
  links succeed (execution still needs the target SDL2 library).

---

## 6. Arithmetic, comparison and strings

- Integer arithmetic uses a 61-bit tagged fast path and promotes add/subtract/
  multiply results to boxed big integers (kind 20) instead of wrapping or
  overflowing. Bitwise/shift/power/floor-div/mod, exact mixed int/float
  semantics and conversions are implemented (P7.25–P7.27).
- Comparisons return boolean tagged values.
- String operations work on UTF-8 byte strings. `len()`, indexing, slicing and
  iteration use Unicode code points; `+` concatenates, `*` repeats, and
  `==`/`<`/... and substring `in` are supported. `upper()`/`lower()` are
  ASCII-only; `str.encode(encoding, errors)` supports UTF-8/ASCII/Latin-1 and
  strict/ignore/replace. f-strings support interpolation, expressions, nesting,
  `!s`/`!r`/`!a` and `.Nf` fixed-point specs; other format specs and `%`
  formatting fail explicitly. String methods are implemented.
- `bytes` (kind 34, inline immutable payload) and `bytearray` (kind 35, stable
  header + buffer pointer) use explicit length-tracked operations, never
  NUL-terminated C-string assumptions. They support bytes literals/repr, byte
  0..255 indexing/iteration/unpacking, slices preserving kind, equality/ordering
  across bytes/bytearray (ordering with `str` is `TypeError`), `+`/`*`,
  membership by int/bytes-like, hashable bytes/unhashable bytearray,
  `bytes(...)`/`bytearray(...)` construction (`int`, iterable, bytes-like, or
  `str`+encoding/errors), and the documented methods (`count`, `find`, `index`,
  `startswith`, `endswith`, `upper`, `lower`, `strip`, `split`, `join`,
  `replace`, `hex`, `decode`; bytearray also `append`, `extend`, `insert`,
  `pop`, `remove`, `reverse`, `copy`, `clear`, item/slice assignment/deletion).
  Codecs normalize encoding/error names (case-insensitive, ignoring `-`/`_`),
  support UTF-8/ASCII/Latin-1 and strict/ignore/replace with catchable
  `UnicodeEncodeError`/`UnicodeDecodeError`/`LookupError`. In-place bytearray
  operations mutate through the stable header so aliases observe changes;
  stepped slice deletion is an explicit `NotImplementedError`; `memoryview` and
  unlisted codecs/methods are unsupported.
- Conversion builtins `str`, `repr`, `bool`, `int` and `float` operate on the
  supported scalar and container values. `int(str)` is ASCII decimal and
  promotes to big integers; `float(str)` accepts at most 15 significant digits
  and exponents in [-22, 22]. `str`/`bytes` `encode`/`decode` use the three
  codecs above.
- Lists and tuples support literals, repr, truthiness, indexing with negative
  indices, slicing, membership, equality, lexicographic ordering, unpacking,
  iteration and `len`. Lists additionally support item assignment, deletion,
  slice assignment, concatenation and repetition. Container ordering is
  implemented for list/list and tuple/tuple pairs; mixed list/tuple, set and
  dict ordering is rejected explicitly.
- Dictionaries preserve insertion order and support literals, repr, get/set,
  key deletion, membership, equality, union (`|`, `|=`), iteration over keys and
  `len`. Sets support literals, membership, equality, `|`/`&`/`-`/`^`,
  iteration, repr and `len`; they iterate in insertion order rather than CPython
  hash order.
- Dict and set iterators record the container size and raise `RuntimeError` if
  the container changes size during iteration. List iterators are index-based
  and are not size-checked, matching CPython.
- Built-in methods are bound at a direct `obj.method(...)` call: lists support
  `append`/`extend`/`insert`/`pop`/`remove`/`index`/`count`/`reverse`/`sort`/
  `clear`/`copy`, dicts support `get`/`keys`/`values`/`items`/`pop`/`update`/
  `clear`/`copy`, sets support `add`/`discard`/`remove`/`clear`/`copy`, and
  strings support `upper`/`lower` (ASCII), `strip`, `split`, `join`,
  `startswith`/`endswith`, `replace`, `find` and `count`. Dict views are eager
  lists; escaped method values are refused.
- `range` supports one to three integer arguments, negative steps, iteration,
  membership, `len`, repr and slicing. Slicing returns a `range` object.
- User-defined classes, descriptors, MRO operators, exceptions, generators,
  context managers and match dispatch are implemented in target-independent
  LLVM IR helpers (`internal/native/class_ir.go`, `descriptor_ir.go`,
  `operator_ir.go`, etc.); built-in types and user instances share the same
  attribute/dispatch contract.
- Math helpers live in `math_ir.go`/`math_int_ir.go`/`stdlib_ir.go`: core
  helpers (`sqrt`, `fabs`, floor/ceil/trunc, `isnan`/`isinf`, `copysign`,
  integer/iterable functions) are hand-written and do not reference libm, while
  extended float helpers emit C math declarations (`sin`, `cos`, `log`, `pow`,
  `tgamma`, `lgamma`, `erf`, etc.) and are gated by `ir.Program.NativeModules`
  reachability (`usesMath`). When reachable, host Linux links `-lm`; Windows
  and non-host math builds fail explicitly at link planning. `math.log(x,
  base)` divides logs and `math.sumprod` is absent.

Unsupported operations take the runtime error path rather than returning a wrong
answer.

---

## 7. Globals and assignment

- Module and function names are stored in runtime-managed storage keyed by
  generated symbols.
- Assignment updates the current binding.
- Captured names use heap cells, so closures and `nonlocal` work after the
  defining frame returns.
- A missing global is a runtime error. Statically recognised builtins include
  `print` (with `sep`/`end`/`file`/`flush`), `len`, `range`, `dict`, `set`,
  `str`/`repr`/`bool`/`int`/`float`, `bytes`/`bytearray`, `open`, `next`,
  `type`, `isinstance`/`issubclass`, `getattr`/`setattr`/`delattr`, `vars`,
  `dir`, `__import__` (prebound as a first-class value), and `list`/`tuple`/
  `sorted`/`sum`/`min`/`max`/`enumerate`/`zip`/`reversed`/`abs`/`all`/`any` with
  their documented arities. `enumerate`, `zip` and `reversed` return eager
  lists rather than iterator/view objects. Builtins remain direct-call helpers
  except `__import__`; `from builtins import <name>` for other builtins is an
  explicit error.

---

## 8. Functions and calls

- Functions are generated as LLVM functions with a private argv layout:
  `[fixed positional][vararg extras][keyword-only][kwargs dict]`.
- Calls evaluate arguments left to right, then branch to the callee. Direct
  calls bind positional and keyword arguments, fill defaults, collect `*args`
  into a tuple and `**kwargs` into a dict.
- Functions are also runtime values (boxed kind 14) carrying a code pointer,
  positional arity, a simple-signature flag and captured cell pointers. They can
  be stored, passed, returned and called through a name or parameter. Indirect
  calls go through a generated per-function binder (`@scute_bind_N`) and support
  positional arguments, positional defaults, keywords, keyword-only parameters,
  `*args` and `**kwargs`, with duplicate/unknown/missing diagnostics. See
  ADR-0011.
- A `CellSlot` or `FreeSlot` is a heap-allocated one-word box. `nonlocal`
  writes through the cell and later calls observe the new value; cells survive
  the defining frame. An unread cell is the sentinel `-1`, so reading one raises
  `NameError` instead of returning a stale value.
- Defaults are evaluated once when the definition executes and stored in
  per-function globals; call sites load them for missing parameters.
- `return` produces a tagged value; falling off the end returns `None`.
- Recursion works through the native stack; there is no Python recursion-limit
  check yet.
- Star-expanded call arguments (`f(*xs)`, `f(**d)`) are rejected explicitly;
  unsupported paths fail explicitly.

---

## 9. Error handling

There are four failure classes:

| Class | Owner | Behaviour |
|-------|-------|-----------|
| Source, lexical, parse or semantic error | frontend | spanned diagnostic; no executable; exit 1 |
| Unsupported construct for the native subset | `internal/native` | explicit `native: ... not supported yet` error; no executable; exit 1 |
| Python exception | generated IR + runtime helpers | boxed exception value published on the cooperative channel; caught by a matching `try`/`except`/`except*` or reported uncaught at the module boundary with exit 1 |
| Internal diagnostic with no Python equivalent | assembly runtime | `scute_rt_error` writes a message and exits non-zero |

- Python exceptions use ADR-0012's cooperative channel rather than
  `invoke`/`landingpad`. A raising helper stores the exception in
  `.scute_pending_exception`; generated code checks the slot after operations
  that can raise and branches to the block's exception handler or the function
  unwind edge.
- Built-in exception classes are type objects in the C3 MRO model. An instance
  is kind 18 with eleven words:
  `[kind][role = 1][class][args][cause][traceback][dict][context][suppress_context][notes][group children]`.
  `ExceptionGroup`/`BaseExceptionGroup` are type objects whose instances carry
  the normalized child tuple; construction validates the message and children
  and promotes `BaseExceptionGroup` to `ExceptionGroup` when every child is an
  ordinary exception.
- A handled-exception stack (`PUSH_EXCEPT`/`POP_EXCEPT`) tracks the active
  exception across nested handlers and `finally`; an escaping exception links
  to it as `__context__` unless a cause suppresses the link. `add_note`
  appends to `__notes__` and the uncaught report renders notes after the final
  line.
- Every generated function and the module entry push a frame record
  `[previous][name][file][line]`. On raise the chain is copied into the
  instance's traceback slot, so recycled live frames cannot rewrite a recorded
  traceback. The uncaught report prints CPython-shaped
  `File "...", line N, in name` frames followed by `Type: message`, implicit/
  explicit cause chains and notes, and exits 1. Source-line echo and
  `__traceback__` objects are not emitted; an uncaught group prints one summary
  line instead of CPython's nested tree.
- `except*` lowers to `SPLIT_EXCEPTION_GROUP` per clause and
  `MERGE_EXCEPTION_GROUP` for the clause results and final residual. Explicit
  `raise ... from` is the only writer of `__cause__` (it also sets
  `__suppress_context__`); bare re-raise republishes the caught instance
  without recapturing frames.
- Missing or failing `clang` is an operational error with captured output;
  invalid LLVM IR generated from verified IR is a compiler bug.

---

## 10. Supported subset

The native backend supports the documented subset on all six targets (executed
natively by CI on matching hosts):

- module-level code;
- integer (with exact big integers), float, boolean, string, bytes, bytearray,
  `None`, list, tuple, dict, set and `range` values;
- `print` with positional arguments and `sep`/`end`/`file`/`flush` keywords
  (strict string `sep`/`end`, user objects with `write`/`flush`);
- f-strings with interpolation, expressions, nesting, `!s`/`!r`/`!a` and
  `.[0-9]f` fixed-point format specs; other specs and `%` formatting fail
  explicitly;
- string concatenation, repetition, comparison, substring membership and the
  documented string methods; bytes/bytearray literals, indexing/slicing/
  iteration, comparisons, construction, methods, mutation and UTF-8/ASCII/
  Latin-1 strict/ignore/replace codecs;
- `str`/`repr`/`bool`/`int`/`float`/`bytes`/`bytearray` conversions for
  supported values; `open()` with modes/encoding/errors, file/stream objects
  and methods, context-manager/iteration/`next()` support, and `sys.stdin`/
  `stdout`/`stderr`;
- `list`/`tuple`/`sorted`/`sum`/`min`/`max`/`enumerate`/`zip`/`reversed`/
  `abs`/`all`/`any`/`next` builtins (sorted lacks key/reverse; enumerate/zip/
  reversed return eager lists);
- arithmetic and comparisons, including container equality, lexicographic
  ordering, membership, dict union and set operators;
- `len` for `str`, `list`, `tuple`, `dict`, `set` and `range`;
- assignment, including list item assignment, list slice assignment, dict
  assignment/deletion, and sequence unpacking;
- `if` and `while`;
- `for` over list, tuple, dict, set, `range` and `str`, with `break`, `continue`
  and loop `else`, plus dict/set size-change checks during iteration;
- list, dict and set comprehensions, including filtered and nested forms;
- direct built-in methods on lists, dicts, sets and strings, and user-defined
  bound methods;
- functions with positional, keyword, default, keyword-only, `*args` and
  `**kwargs` parameters, `return` and recursion;
- closures, cells, indirect calls and function decorators;
- class and instance namespaces, `__init__`, attribute access, bound methods and
  `type()`;
- descriptors, `property` setters/getters/deleters, `__set_name__`, attribute
  hooks and `__slots__`, including descriptor-correct class decorators;
- multiple/diamond inheritance, runtime C3 MRO, `__mro__`, inherited lookup and
  zero-arg/explicit `super()`;
- metaclass selection, `__prepare__`, `__new__`/`__init__`,
  `__init_subclass__`, `__class_getitem__`, dynamic three-argument `type()` and
  classmethod/staticmethod;
- built-in type objects, `isinstance`/`issubclass`, `getattr`/`setattr`/
  `delattr`, `vars`/`dir`/`__dict__` and `__getattribute__`;
- rich comparisons, reflected and in-place operator hooks, `NotImplemented` and
  the conversion/truth/len/hash hooks;
- generators, `yield from` delegation, `send`/`throw`/`close`,
  `StopIteration.value`, lazy generator expressions and generator frames in
  uncaught tracebacks (`gi_frame`/`gi_code`/
  `gi_yieldfrom` are explicit gaps);
- single-shot coroutines (`async def`/`await`, nested await chaining, result and
  exception propagation under a documented `send(None)` driver);
- async generators, `async for`, async comprehensions and `async with` under
  the same synchronous driver (no scheduler);
- built-in exception classes in the MRO model, user exception subclasses,
  `raise`/`raise ... from`, bare re-raise, full `try`/`except`/`else`/`finally`,
  implicit `__context__`, explicit-cause suppression, `ExceptionGroup`/
  `BaseExceptionGroup`, `except*` splitting/merging, `add_note`/`__notes__`,
  catchable lookup/arithmetic/unpack/iteration failures and CPython-shaped
  uncaught tracebacks (groups print a flattened summary line);
- `match` statements with literal, singleton, wildcard, capture, value,
  sequence/star, mapping/rest, class, OR and AS patterns and guards;
- `with` / synchronous context managers, including nested/multiple managers and
  suppression;
- local modules, regular/relative packages and multi-portion namespace packages
  (all `__path__` portions), installed pure packages on search roots, embedded
  pure packages, `sys.path` snapshot, shared `sys.modules` overrides,
  `__import__`/`importlib.import_module` dispatch with literal discovery and
  dynamic built-in fallback, and static `__all__` star imports;
- native built-ins `sys` (version facts, `path`, `modules`, real `argv`, text
  streams), `math` (CPython 3.12 function surface except `sumprod`; host libm
  for extended helpers, Windows/non-host explicit link error), `os` (filesystem,
  environment, `stat` result records with integer-second fields, embedded
  POSIX `os.path`), `time` (`time`/`perf_counter`/`monotonic`/ns variants/
  `sleep`; Darwin monotonic wall-clock alias), `builtins` and the
  compiler-owned `_sdl2` SDL2 FFI binding with eager loader resolution,
  library-root search, typed wrappers, struct/scalar in/out marshalling and
  kind-38 pointer handles;
- embedded pure-Python `collections` (package with `collections.abc` and
  `OrderedDict`), `itertools`, `functools`, `json` (incl. `dump`/`load`), `re`,
  `pathlib` (incl. POSIX filesystem methods), `dataclasses`, `bisect`, `heapq`,
  `string`, `textwrap`, `statistics`, `importlib`, `io`, `csv`, `posixpath`,
  `abc`, `enum`, `types`, `typing`, `datetime` and the Scute-native `pygame`
  package subset over `_sdl2`;
- user `__repr__`/`__str__` dispatch through repr/str/print/f-strings and
  container formatting;
- f-string `.[0-9]f` fixed-point format specs;
- big-integer arithmetic, bitwise, shifts, power, floor-div/mod, comparisons,
  conversions and exact printing; exact bigint/float mixed numerics and true
  division.

Everything else is unsupported. In particular, the backend rejects
`__traceback__` objects and source-line echo, async generator expressions,
custom `__await__`/generator-based coroutines, schedulers/`asyncio`/timers/
threads, metaclass `__call__`/`__getattribute__`, class-header `**kwargs`,
callable proxy instances, `int(s, base)`/`hex`/`oct`/`bin`, unary operator
dunders, some float-power/repr ulp edges, subnormal floor/mod, tuple/string
item deletion, f-string format specs other than `.[0-9]f`, `%` string
formatting, star-expanded call arguments, unsupported built-in method forms,
unlisted standard-library modules/attributes, `memoryview`/unlisted bytes
codecs, stepped bytearray slice deletion, buffering/newline/PathLike/bytes-path
file variants, `lstat`/process OS APIs, arbitrary Python FFI declarations,
CPython binary extensions (`IMP006`), SDL2_ttf/SDL2_mixer/non-BMP SDL2_image
features, callbacks/GIL, and cross-target cases blocked by the bridge/link
rules in §2 (POSIX bridge, Linux FFI, math/libm).

Unsupported constructs are rejected with an explicit backend error before
`clang` runs (or explicit runtime errors where the source cannot be decided at
compile time). There is no silent fallback and no claim of Python compatibility
beyond this measured subset.

---

## 11. Memory and lifetime

- The runtime owns all value storage it allocates (tagged primitives, strings,
  bytes/bytearray payloads, containers, big integers, frames/objects, file/stat
  records, module/property/descriptor objects and pointer-handle boxes).
- There is no reference counting and no tracing collector yet.
- Storage is never reclaimed during program execution. Strings, bytes,
  bytearrays, lists, tuples, dicts, sets and other objects use a general bump
  allocator that maps fresh chunks from the runtime as needed, and floats use a
  fixed 65,536-cell pool; a failed mapping or pool exhaustion is an explicit
  `MemoryError`. Growing a list, dict or set allocates a replacement and leaves
  the old shape unreachable; aliases follow a superseded header (kind 13 for
  boxed objects, a negative length for lists) to the replacement. Bytearray
  headers stay stable while only their separate data buffer is replaced.
- File descriptors are owned by kind-36 objects and closed explicitly by
  `close()`/context-manager exit (standard streams are not closed by process
  teardown), though GC/finalization does not close leaked files. FFI foreign
  resources (SDL2 surfaces/windows) are owned by the `pygame` wrapper and freed
  by `close()`/`pygame.quit()` or process exit; kind-38 pointer handles are raw
  handles with no lifetime tracking or validity checking beyond the wrapper.
- Object identity is handle identity; interning and small-integer identity rules
  are not yet a compatibility claim.
- `__del__`, weak references and `id()` semantics are not implemented.

A memory strategy is required before the runtime can support long-running
programs and must not depend on libc (the optional platform/FFI/math bridges
call host libraries, but the allocator itself remains mapping-based).

---

## 12. Non-goals

- A stable binary ABI for third-party code or CPython C extensions (the
  compiler-owned FFI binding model is internal and not a public plugin ABI).
- A general C runtime, generated C intermediate or unrestricted libc surface;
  optional host bridge calls (POSIX/Windows file/OS, loader, libm) are confined
  to the emitted platform/FFI/math helpers described above.
- Bytecode or `.scbc` compatibility of any kind.
- Treating generated LLVM IR as a portable distribution artifact.
- Guaranteeing byte-identical executables across toolchains or platforms.
- Implementing the full Python object model in the bootstrap.
