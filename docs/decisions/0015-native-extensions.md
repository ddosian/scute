# ADR-0015: Native extensions via a target-C-ABI FFI binding layer

- Status: Accepted
- Date: 2026-12-14
- Decision owners: Architect, Runtime Engineer, Code Generation Engineer
- Supersedes: —
- Superseded by: —

## Context

Phase 11 must let real packages such as `pygame` be imported and used by
compiled Scute programs. Those packages are not pure Python: their public
package layer imports compiled native extension modules. A CPython extension
module (`.so` with an ABI tag, `.pyd`, or a macOS `.so`) is a shared library
whose entry points use the CPython C-API (`PyModule_Create`, `PyObject`,
`PyTypeObject`, reference counting, the buffer protocol, the GIL and CPython's
argument parser). Loading one requires a CPython interpreter with CPython's
object layout and C-API ABI.

Scute's product path deliberately has none of that:

- generated programs are native executables produced from verified IR and a
  hand-written per-target assembly runtime ([ADR-0007](0007-native-codegen.md));
- there is no interpreter, bytecode VM, C runtime or generated C;
- Python values are 64-bit tagged handles owned by the runtime, not
  `PyObject*` pointers;
- values, calling conventions and runtime helpers are internal and unversioned
  ([ADR-0013](0013-stability-policy.md));
- there is no GIL, no Python thread model and no reclamation/finalizer subsystem
  yet ([NATIVE.md](../NATIVE.md), [COMPATIBILITY.md](../COMPATIBILITY.md));
- targets are `darwin/arm64`, `darwin/amd64`, `linux/arm64`, `linux/amd64`,
  `windows/amd64` and `windows/arm64`; the runtime uses raw platform syscalls
  and does not depend on libc, with platform loader metadata only for starting
  the executable ([ADR-0014](0014-cross-compilation.md));
- `scute check` is toolchain-free and must not probe or load host libraries.

At the same time, a package such as `pygame` sits on top of ordinary C shared
libraries — SDL2, SDL2_image, SDL2_ttf and SDL2_mixer — with stable C ABIs and
dynamic-loading entry points (`dlopen`/`dlsym` on POSIX,
`LoadLibraryExW`/`GetProcAddress` on Windows). SDL2 is not a CPython extension;
it is a portable C library. The problem is therefore to define a native
boundary that can call C shared libraries without importing CPython, without
pretending CPython extension modules work, and without freezing a premature ABI
for third-party code.

The concrete forcing case for P11.06 is `pygame`. Pygame's shipped compiled
extensions target the CPython C-API, so a Scute-native `pygame` compatibility
layer will call SDL2 through the FFI boundary rather than loading pygame's
`.so`/`.pyd` files unmodified. That divergence must be documented and
observable, not hidden behind a fake module. Detailed requirements and a staged
subset are in [pygame-compat.md](../research/pygame-compat.md).

## Decision

### 1. Do not embed CPython or implement the CPython C-API/ABI

Scute does not link `libpython`, start an embedded interpreter, proxy Python
objects to CPython, or implement a CPython C-API compatibility shim in this
phase. A CPython binary extension module cannot be imported or executed by a
Scute program. No code path may fall back to the host Python installation,
bytecode, or a CPython process.

A CPython C-API compatibility shim over Scute values is not planned for
P11.04. It would have to reproduce CPython's type layouts, refcounting,
allocator hooks, GIL, exception API, buffer protocol and C-API versioning for
every extension ever compiled, permanently coupling Scute's value model and
runtime to CPython internals. If it is ever revisited it requires a new ADR
that supersedes this exclusion.

When import resolution finds only a CPython extension for a module that Scute
cannot load, the compiler or runtime reports an explicit diagnostic
(`IMP006`; §9), never "module not found" and never an empty or fake shim.

### 2. Chosen boundary: a native FFI layer with Scute-native bindings

The boundary is a **direct C-ABI shared-library FFI layer** owned by Scute,
plus **Scute-native binding modules** written against it.

- The FFI layer loads a declared shared library, resolves declared symbols,
  marshals arguments and return values between Scute's tagged values and the
  target C ABI, and reports loader or symbol errors as Python exceptions. It is
  implemented by the per-target assembly/native runtime for loading and error
  capture, and by backend-emitted LLVM IR for typed calls and marshalling.
- A **binding declaration** is compiler-owned trusted metadata: a module name,
  the logical libraries it requires, per-target library candidate names, and
  the foreign functions/types it exposes (C signature, ownership and
  nullability). Initial declarations live in Go tables in the compiler
  distribution alongside the existing native-module and stdlib registries; a
  serialized on-disk binding format is out of scope for this ADR.
- **Scute-native modules** present Python APIs on top of those declarations.
  They are either emitted/native built-in modules (like the existing `math` and
  `time` modules) or embedded pure-Python wrapper modules compiled through the
  normal import pipeline. They own the mapping from Python objects to native
  resources (for example a `Surface` wrapper around an `SDL_Surface*`), error
  translation, and exposed constants.
- Python code does not receive raw callable pointers and cannot call `dlopen`
  or `dlsym` by naming an arbitrary path. There is no `ctypes`-style public
  entry point in this phase; binding declarations are the capability grant.
  A user-facing general FFI module would require a new ADR and security model.

This keeps the product path free of an interpreter and a C runtime while giving
packages such as `pygame` a real implementation rather than stubs.

### 3. FFI call convention and code generation

Foreign signatures are **statically known at compile time** in the binding
declaration. The backend does not implement a generic runtime call engine or
link `libffi`, and does not synthesize machine-code trampolines at run time.

For each declared foreign function, the emitter generates an LLVM IR wrapper
with the exact target C signature:

1. The module initialisation resolves all declared symbols eagerly through the
   runtime loader surface and caches the address in module/process storage.
   Missing symbols fail module import with an explicit error naming the library
   and symbol. No lazy fallback hides a missing symbol.
2. The typed call site converts the resolved address to a typed function
   pointer (`ptrtoint`/`inttoptr` as required) and emits an LLVM `call` with the
   declared C types. LLVM and `clang` perform target ABI lowering: integer and
   floating-point register classes, stack alignment, struct classification and
   calling convention are the target's C ABI, not a Scute-invented ABI.
3. The wrapper receives Scute tagged values through the normal private call
   convention, unmarshals each argument into target-native LLVM values, calls
   the foreign function, converts the result back to a Scute value, and checks
   the cooperative error channel ([ADR-0012](0012-cooperative-error-channel.md))
   after any Python-visible failure.

The generated wrapper is private generated code; no public C header or binary
ABI is created. Return values and argument values are stored only in the
wrapper's native registers/stack frames; foreign code never sees a Scute
tagged word unless a binding explicitly passes an opaque handle or a buffer
address.

Type widths are target-resolved rather than host-assumed. In particular C
`long` is 64-bit on LP64 Darwin/Linux and 32-bit on LLP64 Windows; `size_t`,
`wchar_t`, pointer width and alignment come from the selected target. Binding
declarations use target-neutral C type names and the backend resolves them from
the target descriptor.

Initial supported C signature subset:

- `void`, `_Bool`; signed/unsigned 8/16/32/64-bit integers; `float`, `double`;
- fixed C enums represented by a declared integer width;
- pointers, including `char*`, `const char*`, `void*` and pointers to opaque
  structs or declared structs;
- structs passed by pointer, and by-value structs whose layout is fully
  declared as an ordered list of primitive/pointer fields with explicit
  padding where needed to match the C layout;
- out/in-out pointers to scalars, structs and buffers;
- fixed-length `char`/byte arrays as pointer-plus-length buffers.

Explicitly unsupported at this boundary, failing with a diagnostic or
`TypeError`: variadic C functions initially, function-pointer arguments and
callbacks, unions by value, bitfields, packed or unaligned structs unless
declared with explicit byte padding and validated per target, complex numbers,
`long double`, SIMD/vector types and C++ linkage. These can be added by
extending the binding descriptors and wrapper emitter without changing the
loader seam.

### 4. Argument and return marshalling

Marshalling is driven by the declared C type, not by heuristics. The low-level
marshaller passes and returns typed native slots; Python-facing conversion
errors are Python exceptions (`TypeError`, `OverflowError`, `ValueError`) via
the cooperative channel.

- **Integers:** Python `int` values must fit the declared signed/unsigned C
  width. Out-of-range values raise `OverflowError`; floats and non-integers
  raise `TypeError` (booleans are accepted as `int` per Python's numeric
  model). No silent truncation or wraparound. C integer results become Python
  `int` values.
- **Booleans:** `_Bool` maps to Python `bool`; integral return values are
  normalised to `True`/`False`.
- **Floats:** Python `int`/`float` converts to C `float` or `double` with
  documented rounding; results become Python `float`. NaN and infinities pass
  through as IEEE values.
- **Pointers:** a foreign pointer is a boxed Scute native-pointer handle
  carrying the address and binding provenance; it is not an `int` and does not
  support arithmetic. Null pointers map to `None` when the declaration allows
  null; a non-nullable pointer argument rejects `None`. Binding wrappers turn
  handles into Python objects or consume them internally; they never expose a
  raw address as an integer by default.
- **Strings:** `const char*`/`char*` for text is declared as UTF-8, copied
  immediately from/to Scute-owned storage, and converted to Python `str` with
  an explicit error on invalid UTF-8 unless the binding declares `bytes`
  semantics. A returned `char*` is copied immediately; the binding declaration
  states whether a returned pointer is borrowed or requires the declared free
  function. Input strings are NUL-terminated copies by default.
- **Structs:** by-value structs are emitted as LLVM struct types matching the
  declared C layout; fields are marshalled recursively. Python wrappers
  normally use opaque handles or binding-defined classes; automatic mapping of
  Python sequences to structs is not part of the low-level FFI layer. Out/in-out
  struct pointers use aligned scratch storage in the runtime, and the result is
  copied back into the caller's binding object or returned value.
- **Buffers:** a buffer argument is declared as pointer plus length, direction
  (`in`, `out`, `inout`) and element type. The FFI layer accepts contiguous
  writable/readable buffer objects (initially `bytes`, `bytearray` and
  binding-owned native buffers such as pixel spans; alignment and length are
  checked). Non-contiguous or wrongly typed objects raise `TypeError`. Input
  buffers are passed directly when layout and lifetime allow; writable or
  misaligned/out-parameter storage uses an aligned scratch copy and copies back
  after the call. Python buffer pointers are valid only for the duration of the
  call unless a binding explicitly pins a native buffer object. A retained
  pointer requires stable native storage and a declared ownership rule.

The Python-level buffer protocol (memoryview-style views, format negotiation)
is a separate stdlib/binding concern; this ADR requires only the narrow
contiguous buffer seam needed by the FFI and surface bindings.

### 5. Shared-library loading, symbols and errors per target

The runtime gains a small platform loader surface (working names:
`scute_rt_ffi_open`, `scute_rt_ffi_sym`, `scute_rt_ffi_last_error`; exact symbol
names remain internal under ADR-0013). Loading is explicit and only happens
when a binding module is imported or initialised.

- **macOS:** `dlopen(path, RTLD_NOW | RTLD_LOCAL)`, `dlsym`, `dlerror`, and
  `dlclose` at controlled shutdown if ever used. These are in `libSystem`,
  which is already loaded for the process; the embedded
  `support/libSystem.tbd` stub used by cross builds must declare the loader
  symbols used. `RTLD_LOCAL` prevents accidental symbol interposition between
  libraries. Loader errors are captured from `dlerror()` and copied into
  Scute-owned memory before the next loader call.
- **Linux:** `dlopen`/`dlsym`/`dlerror` from the platform dynamic loader
  interface (`libdl` or the libc that provides it on modern glibc). FFI-enabled
  Linux builds link only that loader interface, not a C runtime or CRT;
  `-nostdlib` remains. Static or loader-free builds reject FFI-enabled
  bindings with an operational error. Loader errors are copied from
  `dlerror()`.
- **Windows:** `LoadLibraryExW`, `GetProcAddress`, `FreeLibrary` and
  `GetLastError` from `KERNEL32.dll`, using UTF-16 paths. The embedded minimal
  `kernel32` import library (`support/kernel32.def` and generated `.lib` files
  from ADR-0014) must be extended with these imports. Windows error text is
  formatted from the Win32 error code, or reported numerically if formatting
  needs imports not present in the stub.

Common rules:

- **Deterministic search:** a binding declares per-target candidate library
  names (for example SDL2's `libSDL2-2.0.so.0`, `libSDL2-2.0.0.dylib`,
  `SDL2.dll`). Scute resolves explicit library roots first (a documented
  `--library-path`/environment mechanism introduced by P11.01/P11.04), then
  the platform's documented system search. Current working directories are not
  added implicitly; POSIX names containing `/` are resolved only against
  explicit roots. The binding manifest fixes which library names may be opened.
- **Local handles and no silent unload:** each library handle is cached for
  the process lifetime. Handles are not unloaded while function pointers or
  native objects may refer to them; process exit reclaims them. This avoids
  dangling foreign pointers from threads, callbacks or wrapper objects.
- **Eager symbol resolution:** every symbol declared by an imported binding
  module is resolved during module initialisation. A missing symbol fails the
  import with `ImportError` naming the library, symbol and target; no
  process-wide fallback symbol lookup is attempted. If a future lazy-binding
  case is needed, it must preserve the same error text and explicit failure.
- **Failure classes:** a missing library, wrong architecture/ABI or failed
  symbol resolution is a catchable Python `ImportError` (or `OSError` where
  the binding maps a library I/O failure) with the captured loader message and
  target name. `scute check` never opens libraries; cross-target builds never
  probe target libraries on the host. Runtime loading happens on the target
  machine, so cross-compiled FFI executables require the target libraries and
  loader support to be present at run time.
- **Cross-compilation accounting:** FFI-enabled cross builds need target
  loader link metadata (extended TAPI stub on Darwin, kernel32 import library
  on Windows, loader link input on Linux). SDK-free cross-compilation from
  ADR-0014 remains true for executables that do not use the FFI runtime; a
  cross build that cannot supply the loader metadata fails as an operational
  error rather than emitting an executable that cannot resolve symbols.
- **Native crashes are not Python exceptions:** a null dereference, memory
  corruption or abort inside a foreign library terminates the process like
  any native crash. The FFI layer validates pointers and buffer lengths it
  controls, but does not sandbox libraries or install signal-to-exception
  recovery.

### 6. Memory ownership and finalization

Scute currently has no reference counting, tracing collector, weak references
or `__del__` ([NATIVE.md](../NATIVE.md) §11). FFI bindings therefore use
explicit ownership annotations and deterministic resource wrappers; they do
not rely on CPython reference-count finalization.

Binding declarations distinguish:

- **Borrowed for call:** pointer/string/buffer valid only during the foreign
  call; Scute supplies scratch or a temporary conversion and does not expose it
  afterwards.
- **Borrowed return:** pointer owned by a longer-lived native object; Scute
  copies scalar/string data immediately or wraps the pointer with a lifetime
  tied to that owner. No automatic free.
- **Owned return:** pointer ownership transfers to Scute; the binding names the
  exact destructor/free function to call. Without a declared destructor Scute
  never guesses at `free`.
- **Native resource:** wrapper objects own a handle and expose explicit
  `close()`/`free()`/`quit()` and context-manager cleanup where the library
  provides it. Destroying a resource releases its C allocation exactly once
  and invalidates outstanding borrowed views/pointers. Double close is an
  explicit error or idempotent no-op as documented by the binding, never a
  double free.
- **Python-to-native retention:** passing a Python buffer or string to a
  library that may keep the pointer past the call is forbidden unless the
  binding transfers an owned copy or pins a dedicated native buffer object with
  a stable address and lifetime.

When Scute later gains a reclaiming memory manager, an accompanying ADR will
define finalizer registration for native handles. Any finalizer must be
idempotent, run without invoking arbitrary Python code, and call only a
declared C destructor through the FFI layer; it must not resurrect objects or
assume CPython `__del__` timing. Until then process exit relinquishes native
resources to the OS, and long-running FFI-heavy programs must call explicit
cleanup methods.

### 7. Threading and GIL stance

Scute has no GIL and no Python threads. An FFI call executes synchronously on
the caller's thread and blocks it until the C function returns; there is no
"release the GIL" operation because none exists.

- Scute values, the runtime allocator, exception state and generated frames
  are not thread-safe and must only be touched by the thread driving the
  program.
- A foreign library may create internal OS threads and perform its own
  synchronization, provided those threads never call Scute code, allocate
  Scute values or touch Scute handles. This is the intended shape for SDL2
  audio/video internals: keep callbacks C-only and communicate through queues
  or polling from the main Scute thread.
- Python callbacks passed to C libraries, callbacks invoked on foreign threads,
  and asynchronous re-entry from C into Scute are unsupported in this phase.
  Same-thread synchronous callbacks would still require a trampoline, closure
  lifetime and exception-capture design and are deferred.
- Libraries with main-thread requirements (for example SDL2 video/event
  pumping on macOS and Windows) are called from the program's main thread.
  Bindings must not move such calls to helper threads.
- If a threading model and GIL are designed later, a new ADR must specify where
  the GIL is released around blocking FFI calls, how it is reacquired before
  touching Scute values and how foreign-thread callbacks are serialised.

### 8. Security and loading policy

Trusted binding declarations, not arbitrary Python code, choose which libraries
and symbols may be opened. Python cannot construct a path, call `dlopen`, or
resolve an arbitrary symbol through this boundary. Additional rules:

- Library roots are explicit and validated; path traversal outside configured
  roots is rejected. Missing roots are reported as import errors, not ignored.
- Candidate library names come from the binding declaration and are matched
  per target; Scute never scans for generic `.so`/`.dylib`/`.pyd` names to
  "see if something works".
- No CPython extension suffix discovery or `PyInit_*` probing occurs. A file
  that looks like a CPython extension is diagnosed as unsupported rather than
  loaded.
- Library loading is confined to the runtime loader path; generated code
  receives only function pointers returned by declared symbol resolution, and
  scalar/pointer marshalling enforces the declared types and lengths.
- Version or capability checks are the binding's responsibility: a missing
  symbol or an unsatisfied declared version fails explicitly. There is no
  silent fallback to a different major ABI.
- Platform hardening rules (for example macOS hardened-runtime library
  validation or Windows DLL search policy) may reject a library at load time;
  Scute reports the loader error and does not bypass OS policy.

### 9. CPython extension diagnostics (`IMP006`)

Import resolution must distinguish three cases:

1. no module/package found on the search path: existing missing-module
   diagnostic (`IMP001` or its successor);
2. a candidate resolved but uses an unsupported language construct: the
   existing source/parse/semantic/native diagnostic with its span;
3. a module resolves only to a CPython binary extension (recognised extension
   suffixes and ABI tags such as `.cpython-312-*.so`, `.abi3.so`, plain
   extension `.so`, or `.pyd` on Windows) that this target/backend cannot load:
   **`IMP006`**, e.g. "native extension module 'pygame.base' found at
   `.../pygame/base.cpython-312-darwin.so` cannot be loaded: Scute does not
   implement the CPython C-API/ABI". The diagnostic includes the path, target,
   and a note pointing at Scute-native bindings or the `pygame` compatibility
   track.

Static imports report `IMP006` as a spanned compile-time diagnostic where the
resolution is known at compile time. Dynamic or runtime-only resolution raises
`ImportError` with the same message and the `IMP006` tag so the failure stays
greppable and never degrades to "not found". A binding module explicitly
provided by Scute (for example the Scute-native `pygame` package) takes
precedence only according to the documented import/search-path rules; an
unrelated installed CPython package is not silently shadowed merely because a
same-named binding exists. Exact precedence and the installed-package layout
are fixed in P11.01/P11.06.

If a library needed by a Scute-native binding is absent or unloadable at run
time, that is a distinct loader/import failure with the loader message, not
`IMP006`; `IMP006` means the module format is unsupported, not that a required
native binding library is missing.

### 10. `pygame` implications

`pygame`'s shipped compiled extension modules target the CPython C-API, so they
cannot be loaded unmodified. The `pygame` compatibility track provides a
Scute-native `pygame` package and native bindings backed by SDL2 (plus
SDL2_image, SDL2_ttf and SDL2_mixer as scoped) through this FFI boundary. It
must document its supported subset, platform library requirements and
divergences, and must fail explicitly for unsupported modules or operations.
No fake SDL layer, no silent CPython fallback and no claim that the installed
CPython pygame wheel is being used. The analysis and staged subset are in
[pygame-compat.md](../research/pygame-compat.md).

## Consequences

### Positive

- Compiled Scute programs can call real C libraries and support packages such
  as `pygame` without introducing an interpreter, bytecode VM, C runtime or
  CPython dependency.
- The loader seam is small and per target; symbol and argument marshalling
  stays type-directed and is checked by the compiler/binding declarations.
- LLVM handles target C ABI details such as struct passing and floating-point
  conventions, avoiding a hand-written generic call engine or `libffi`.
- The tagged value model, cooperative error channel and missing-GIL stance stay
  intact; Python-facing objects and ownership rules live in reviewable binding
  wrappers.
- Present-but-unloadable CPython extensions fail honestly with `IMP006`.
- FFI-enabled programs remain dynamically loaded executables: they do not link
  SDL2 at build time, so cross-compilation can produce the binary without a
  target SDK, while runtime resolution is explicit on the target.

### Negative

- FFI-enabled programs add a platform loader dependency (even if limited to
  dynamic-loader entry points) to the previously syscall-only runtime; the
  embedded loader stubs/import libraries must stay in sync on every target.
- The binding declaration subset deliberately rejects variadics, callbacks,
  by-value unions/bitfields and arbitrary FFI; some libraries will need
  Scute-native wrapper code instead of a generated one-to-one binding.
- There is no automatic finalization yet, so wrappers must expose explicit
  cleanup and can leak native resources if user code forgets it.
- Foreign library crashes, thread misuse and retained pointers remain
  programmer errors that can corrupt or abort the process; Scute cannot sandbox
  C libraries.
- Each supported target/platform needs its own validation for loader symbols
  and shared-library availability; cross-compiled FFI binaries still need
  target-side libraries to run.
- The pygame compatibility layer is a Scute-maintained subset, not a
  drop-in installation of upstream pygame's extension modules; API and pixel
  parity must be measured and documented.

### Follow-ups

- Implement the loader primitives and typed-call/marshalling emitter seam in
  P11.04 with per-target tests for success, missing library, missing symbol,
  wrong architecture and malformed signatures.
- Extend the embedded Darwin `libSystem` TAPI stub and Windows `kernel32`
  import library metadata for the loader symbols; decide and document the
  Linux loader link input for host and cross builds.
- Add `IMP006` recognition and static/runtime diagnostics, plus tests for
  missing module versus extension-only module versus unsupported source.
- Define the `--library-path`/library-root configuration in P11.01/P11.04 and
  document precedence and confinement.
- Provide the narrow contiguous buffer seam and explicit native resource
  wrappers needed by the SDL2 bindings; align with P11.03's file/IO and
  buffer work.
- Schedule monotonic clock and sleep primitives needed by event-loop timing in
  P11.03/P11.04 or alongside P11.06.
- Deliver the Scute-native `pygame` subset and its differential/headless tests
  under P11.06 per [pygame-compat.md](../research/pygame-compat.md).
- Revisit finalizer integration when a reclamation/GC design lands.

## Alternatives considered

**Embed CPython and call its C-API extensions through it.** Would make
unmodified CPython wheels loadable, but it embeds an interpreter in the product
path, reintroduces CPython's object model, GIL and runtime, contradicts
ADR-0007's no-interpreter/no-VM contract, and effectively turns Scute into a
launcher around CPython. Rejected; it would require superseding ADR-0007.

**Implement a CPython C-API/ABI compatibility shim over Scute tagged values.**
Could in principle let selected CPython extension binaries run, but requires
reproducing CPython's headers, type/object layouts, refcounts, allocator
hooks, GIL, buffer protocol, exception API and per-version ABI. It couples
Scute permanently to CPython internals, would be a huge and fragile surface,
and cannot be honestly claimed without a broad test corpus. Rejected for now;
a future optional subset would need a new ADR and strict scope.

**Use `libffi` or an assembly generic-call dispatcher.** A runtime generic call
engine could support arbitrary dynamic signatures without compile-time binding
descriptors, but adds a dependency, complicates callbacks/varargs and bypasses
LLVM's per-target ABI handling; the static-signature LLVM call wrapper covers
the required C libraries more simply. Rejected for the initial boundary; a
future ADR could add libffi for a general FFI feature if a concrete need
appears.

**Pure-Python ports only.** Reimplementing libraries such as SDL2 or pygame's
C extensions in Python would avoid FFI, but SDL2 needs OS windowing, input,
audio and GPU APIs that Python cannot access without a native boundary anyway,
and pygame's compiled surface/draw/font behavior would be a full reimplementation
rather than a binding. Insufficient for P11.06.

**Load and silently substitute a stub when a library is missing.** Rejected by
the project's no-fake-implementation and no-silent-fallback rules: missing
libraries and unsupported APIs must fail explicitly.

**Expose unrestricted `ctypes`-style loading to Python code.** Would give users
arbitrary FFI but bypass binding review, type safety, path confinement and
import diagnostics, and invites loading CPython extension objects by mistake.
Rejected for this phase; a future general FFI would need a capability and
security design.

## Revisit triggers

1. A required package cannot be reasonably bound through the static signature
   subset (for example it needs general callbacks, variadics, unions/bitfields
   or arbitrary dynamic signatures), and a concrete ADR-quality design for that
   extension is proposed.
2. pygame or another target package needs APIs that cannot be expressed without
   a general runtime FFI module or a stable external ABI promise.
3. A reclamation/GC design or a threading/GIL model lands and must integrate
   with finalizers or FFI call boundaries.
4. A supported target cannot provide the loader symbols via the existing stub/
   import-library approach, or FFI-enabled cross builds become a blocking
   requirement.
5. There is a concrete demand to run unmodified CPython binary extensions and a
   scoped CPython compatibility layer is judged worth a new ADR (not implied by
   this decision).

## References

- [ADR-0007: native code generation via textual LLVM IR and assembly runtimes](0007-native-codegen.md)
- [ADR-0010: general chunked allocator](0010-general-allocator.md)
- [ADR-0012: cooperative error channel](0012-cooperative-error-channel.md)
- [ADR-0013: stability policy](0013-stability-policy.md)
- [ADR-0014: cross-compilation by explicit target selection](0014-cross-compilation.md)
- [Native ABI](../NATIVE.md)
- [Architecture](../ARCHITECTURE.md)
- [Compatibility and deliberate divergences](../COMPATIBILITY.md)
- [Standard library](../STDLIB.md)
- [pygame compatibility research](../research/pygame-compat.md)
- [Roadmap](../../ROADMAP.md) — Phase 11, especially P11.04 and P11.06
