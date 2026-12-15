# Native ABI

Scute compiles Python to a native executable through textual LLVM IR and a
hand-written assembly runtime. This document describes the implemented native
backend contract and the per-target matrix. The bootstrap supports a small
subset and rejects everything else explicitly. Phase 6 is complete as the native
code-generation milestone; language breadth is Phase 7.

The decision is recorded in [ADR-0007](decisions/0007-native-codegen.md); the
pipeline contract is in [COMPILER_PIPELINE.md](COMPILER_PIPELINE.md).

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

- The backend is `internal/native`; it emits textual LLVM IR, not assembly.
- The runtime is hand-written assembly, one file per target, under
  `internal/native/runtime/`.
- There is no `.scbc` file, no bytecode module and no VM. Bytecode is not part of
  the compiler or the product.
- There is no C runtime, no generated C and no libc dependency in the produced
  program.

`clang -O2` compiles the generated LLVM IR, assembles the target runtime and
links the executable. On macOS, `libSystem` is linked only so the dynamic loader
can start the process; generated code and the runtime do not call libc functions.
To keep optimised code freestanding under `-nostdlib`, each module emits small
volatile-access definitions of the memory/string helpers clang may reference
(`memset`, `memcpy`, `memmove`, `memcmp`, `bcmp`, `bzero`, `__bzero`, `strlen`)
instead of linking a C runtime.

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
  - macOS: `-O2 -nostdlib -Wl,-e,_start ... -lSystem`;
  - Linux: `-O2 -nostdlib -Wl,-e,_start`;
  - Windows: `-O2 -nostdlib -Wl,/entry:scute_start /subsystem:console ...
    -Wl,kernel32.lib`.
- The entry point is `_start` on macOS/Linux and `scute_start` on Windows. There
  is no C `main` and no CRT startup.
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
target SDK or cross-compiler sysroot is required: cross Darwin links use the
embedded `support/libSystem.tbd` stub for the `libSystem` load command, and
cross Windows links use embedded minimal `kernel32` import libraries
(`support/kernel32_amd64.lib`, `support/kernel32_arm64.lib`) generated from
`support/kernel32.def`. Host-target builds keep using the normal system linker.
Cross-compilation produces an executable for the target; executing it needs a
matching machine/OS or an emulator.

A missing or failing `clang` or lld is an operational error with captured
output, not a Python diagnostic.

---

## 3. Value model

Runtime values are **64-bit tagged handles** (`i64` in LLVM IR):

- a value is a single 64-bit word;
- the tag distinguishes integer, boolean, `None`, string, float, list and tuple;
- iterators, ranges, slices, dictionaries, sets, function values, user-defined
  types and instances, bound methods, exception values, generators, big
  integers, local/package modules, property and slot descriptors and the
  `NotImplemented` singleton are boxed objects with a dedicated kind word,
  because the three tag bits can only encode tags 0–7;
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
- Local modules are compiled into the artifact as additional top-level units
  with namespaced globals. The first import initialises the module; later
  imports return the cached module object (kind 21). Missing modules and cycles
  are compile-time diagnostics.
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
  invariants and unconverted helpers.
- `scute_rt_uncaught` writes an uncaught-exception report (including implicit/
  explicit cause chains and notes) to stderr and exits 1.
- `scute_rt_time_us` returns wall-clock microseconds since the Unix epoch
  through `gettimeofday` (macOS), `clock_gettime(CLOCK_REALTIME)` (Linux) or
  `GetSystemTimeAsFileTime` (Windows). The `time` module converts it to float
  seconds.
- The runtime is implemented in assembly per target and uses raw syscalls:
  `write`, `exit`, and later `mmap`/`munmap`.
- On Darwin, syscalls use the Darwin ARM64 convention (`x16` for the syscall
  number, `svc #0x80`). Linux and Windows runtimes follow their own conventions
  as they land.

Lists, tuples, `range`, iterators, container repr, membership and `len` are
implemented as target-independent LLVM IR helpers (`scute_c_*`) emitted by
`internal/native`; the assembly runtimes keep only tag dispatch, primitives and
the raw write path.

`print` accepts one or more positional arguments separated by single spaces and
appends a newline. `sep`, `end`, `file`, `flush` and keyword arguments are not
supported.

---

## 6. Arithmetic, comparison and strings

- Integer arithmetic uses a 61-bit tagged fast path and promotes add/subtract/
  multiply results to boxed big integers (kind 20) instead of wrapping or
  overflowing. Bitwise/shift/power/floor-div/mod, exact mixed int/float
  semantics and conversions are implemented (P7.25–P7.27).
- Comparisons return boolean tagged values.
- String operations work on UTF-8 byte strings. `len()`, indexing, slicing and
  iteration use Unicode code points; `+` concatenates, `*` repeats, and
  `==`/`<`/... and substring `in` are supported. f-strings support interpolation,
  expressions, nesting, `!s`/`!r`/`!a` and `.Nf` fixed-point specs; other format
  specs and `%` formatting fail explicitly. String methods are implemented.
- Conversion builtins `str`, `repr`, `bool`, `int` and `float` operate on the
  supported scalar and container values. `int(str)` is ASCII decimal and
  promotes to big integers; `float(str)` accepts at most 15 significant digits
  and exponents in [-22, 22].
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
- There are no user-defined operator hooks; every value is a built-in type.

Unsupported operations take the runtime error path rather than returning a wrong
answer.

---

## 7. Globals and assignment

- Module and function names are stored in runtime-managed storage keyed by
  generated symbols.
- Assignment updates the current binding.
- Captured names use heap cells, so closures and `nonlocal` work after the
  defining frame returns.
- A missing global is a runtime error. The statically recognised builtins in the
  bootstrap subset are `print`, `len`, `range`, `dict` (zero arguments), `set`
  (zero or one iterable argument), `str`/`repr`/`bool`/`int`/`float` (zero or one
  positional argument), and `list`/`tuple`/`sorted`/`sum`/`min`/`max`/
  `enumerate`/`zip`/`reversed`/`abs`/`all`/`any` with their documented arities.
  `enumerate`, `zip` and `reversed` return eager lists rather than iterator/view
  objects.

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

The bootstrap native backend supports, on macOS/arm64:

- module-level code;
- integer, float, boolean, string, `None`, list, tuple, dict, set and `range`
  values;
- `print` with one or more positional arguments;
- f-strings with interpolation, expressions, nesting, `!s`/`!r`/`!a` and
  `.[0-9]f` fixed-point format specs; other specs fail explicitly;
- string concatenation, repetition, comparison and substring membership;
- `str`/`repr`/`bool`/`int`/`float` conversions for supported values;
- `list`/`tuple`/`sorted`/`sum`/`min`/`max`/`enumerate`/`zip`/`reversed`/
  `abs`/`all`/`any` builtins (positional only; `enumerate`/`zip`/`reversed`
  return eager lists);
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
- local absolute modules, packages and relative imports;
- the pinned `sys`, `math`, `os`, `time` and `builtins` standard-library subset;
- pinned pure-Python `functools`, `itertools`, `collections`, `json`, `re`,
  `pathlib` and `dataclasses` subsets;
- user `__repr__`/`__str__` dispatch through repr/str/print/f-strings and
  container formatting;
- f-string `.[0-9]f` fixed-point format specs;
- big-integer arithmetic, bitwise, shifts, power, floor-div/mod, comparisons,
  conversions and exact printing; exact bigint/float mixed numerics and true
  division.

Everything else is unsupported. In particular, the backend rejects
`__traceback__` objects, async generator expressions, custom
`__await__`/generator-based coroutines, schedulers/`asyncio`/timers/threads,
the standard library outside the documented
subset, metaclass `__call__`/`__getattribute__`, class-header `**kwargs`,
callable proxy instances, `int(s, base)`/`hex`/`oct`/`bin`, unary operator
dunders, some float-power/repr ulp edges, subnormal floor/mod, tuple/string item
deletion, f-string format specs other than `.[0-9]f`, `%` string formatting,
star-expanded call arguments, unsupported built-in method forms and threads.

Unsupported constructs are rejected with an explicit backend error before
`clang` runs. There is no silent fallback and no claim of Python compatibility
beyond this measured subset.

---

## 11. Memory and lifetime

- The runtime owns all value storage.
- There is no reference counting and no tracing collector yet.
- String and container storage is never reclaimed during the bootstrap. Lists,
  tuples, dicts and sets use a general bump allocator that maps fresh chunks from
  the runtime as needed, and floats use a fixed 65,536-cell pool; a failed
  mapping or pool exhaustion is an explicit `MemoryError`. Growing a list, dict
  or set allocates a replacement and leaves the old shape unreachable; aliases
  follow a superseded header (kind 13 for boxed objects, a negative length for
  lists) to the replacement.
- Object identity is handle identity; interning and small-integer identity rules
  are not yet a compatibility claim.
- `__del__`, weak references and `id()` semantics are not implemented.

A memory strategy is required before the runtime can support long-running
programs and must not depend on libc.

---

## 12. Non-goals

- A stable binary ABI for third-party code or CPython C extensions.
- A C runtime, libc calls or a generated-C intermediate.
- Bytecode or `.scbc` compatibility of any kind.
- Treating generated LLVM IR as a portable distribution artifact.
- Guaranteeing byte-identical executables across toolchains or platforms.
- Implementing the full Python object model in the bootstrap.
