# Compatibility and deliberate divergences

Scute targets CPython 3.12 semantics. This document records the known
deliberate divergences of the **current native bootstrap** and the reason each
exists. Anything not listed here is either part of the measured native subset or
unsupported and rejected with an explicit error. The per-feature status lives in
[LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md).

This file is not a claim of Python compatibility. Compatibility is measured by
the differential harness in `tests/conformance/`.

---

## 1. Value model

| Divergence | Behaviour | Rationale / impact |
|------------|-----------|--------------------|
| Tagged integers with a big-integer fallback | Integers use a 61-bit tagged fast path; add, subtract, multiply, comparisons and printing promote to boxed base-2^32 big integers instead of overflowing. Bitwise/shift/power/floor-div/mod, `int(str)`/`str(int)` formatting and mixed bigint/float exactness are not implemented. `range` arguments, sequence repetition counts and container lengths are still bounded by the tagged payload. | P7.25 covers exact core arithmetic; P7.26/P7.27 complete the numeric layer. |
| UTF-8 byte strings | Strings are runtime-owned byte sequences. `len()`, indexing, slicing and iteration use Unicode code points; `+` concatenates and `*` repeats. Comparison is byte-oriented. | Minimal tagged value model. `%` formatting and embedded-NUL cases are follow-ups. |
| f-string format specs | Interpolation, expressions, nesting and `!s`/`!r`/`!a` work. `.[0-9]f` fixed-point specs are supported for numbers. Other specs (alignment, width, grouping, `%`, dates, conversion combined with a spec) are refused with an explicit error. Rounding applies to the scaled binary double, so a value exactly on a decimal tie can differ in the last digit. | Keeps the first format-spec slice small; exact decimal formatting is future work. See [STDLIB.md](STDLIB.md). |
| Conversion limits | `int(str)` parses ASCII decimal with sign/whitespace and a 61-bit magnitude. `float(str)` accepts at most 15 significant digits and exponents in [-22, 22]. Out-of-range or unusual spellings (`inf`, `nan`, underscores) are refused explicitly. | Big integers and the full float grammar are not implemented. |
| `int()` of huge floats | `int(x)` overflows for finite floats outside the 61-bit range instead of producing an arbitrary-precision integer. | Big integers exist, but float-to-bigint conversion is P7.26/P7.27; the error is explicit. |
| Floats use a fixed pool | Floats are 8-byte cells from a fixed 65,536-cell runtime pool. Cells are never freed; exhaustion raises an explicit `MemoryError`. | Float cells keep their own fixed pool; the general allocator covers containers and strings. |
| Containers use a general allocator with no reclamation | Lists, tuples, dicts and sets are allocated by a bump allocator that requests fresh runtime mappings as it grows; there is no fixed arena limit. Storage is never freed or reused, so a long-running allocation loop grows the process. A failed mapping is an explicit `MemoryError`. | General allocation without a reclaiming collector; libc `malloc` is not used. |
| Container recursion is capped | Representation, equality/membership and lexicographic ordering of nested containers stop at depth 100 and raise `RecursionError`; CPython's limit is higher and depends on the interpreter recursion limit. Identity is checked first for membership/lookup and container element comparison, so `a in [a]` works for recursive containers; scalar `==`/`!=` on floats keeps IEEE semantics (`nan != nan`). | A fixed guard prevents native stack exhaustion from self-referential structures; the limit is deliberately conservative. |
| Huge requests may be ended by the OS, not `MemoryError` | The allocator reports `MemoryError` when the platform refuses a mapping or a size overflows. Under Linux/macOS memory overcommit a very large `mmap` can succeed and the process can be killed on first touch instead. | Avoiding overcommit would require touching or reserving pages, which costs startup time and does not remove the OS policy; the explicit path remains for refused mappings. |
| `float ** int` and mixed exactness | Float power uses repeated squaring, so rare one-ulp differences are possible; overflow produces `inf` instead of `OverflowError`. Mixed int/float comparisons and int/int true division are exact only to 2^53. | Keeps the runtime libc-free. |
| User-defined classes are a core subset | Class bodies, class and instance dictionaries, `__init__`, attribute get/set/delete, one-argument `type()` and first-class bound methods work. Inheritance, metaclasses, descriptors, user-defined `__new__` and class/instance/bound-method `repr`/`str` are unsupported and fail explicitly. | P7.05/P7.06 establish the type/instance/method core; the remaining object model lands in P7.07–P7.11. |
| Class names use a plain `__qualname__` | `__module__` is `__main__` and `__qualname__` is the class name, so a class nested in a function reports `C` rather than `outer.<locals>.C`. | The native runtime has no frame/qualname stack yet; the observable difference is limited to introspection strings. |
| Bound methods are values, not complete method objects | Bound methods can be stored, passed, returned and called with the full argument binder. `repr`/`str`, `__func__`, `__self__` and `type()` of a bound method are unsupported. | The binder needs only the function value and receiver; method-object introspection is P7.11. |
| `__init__` return value is checked | Returning a non-`None` value raises an explicit `TypeError`; CPython performs the same check. | The check runs in the generated class-call helper. |
| `type()` covers user objects only | `type(instance)` returns its class and `type(class)` returns the singleton `type` object; `type()` of a built-in value raises an explicit error. | Built-in type objects are not first-class values yet (P7.11). |
| Built-in methods still work only as direct calls | Built-in list/dict/set/str methods are bound at a direct `obj.method(...)` call; method values that escape a call are an explicit error. | Kept from the earlier bootstrap; the general bound-method object is P7.06. |
| Dict views are lists | `dict.keys()`, `values()` and `items()` return eager lists rather than CPython view objects. Iteration, `len`, indexing and `list(...)` work; repr and type differ. | No view object protocol yet. |
| ASCII-only case mapping | `str.upper()`/`lower()` map ASCII letters and raise an explicit error for non-ASCII input; `strip` takes no `chars` argument. | Full Unicode case tables are not implemented; refusing is honest. |
| Set order differs from CPython | Sets iterate and print in insertion order; CPython uses hash order. Dict order matches CPython's insertion order. | Linear set storage without a hash table. Programs that observe set order can print differently. |
| Linear dict/set lookup | Key lookup scans entries with Python equality rather than hashing. `1`, `1.0` and `True` still collapse to one key. Unhashable keys are rejected with an explicit `TypeError`. | Correct but O(n); a hash table is future work. |
| Mutation during iteration is detected by size for dicts and sets only | Dict and set iterators record the container size at creation and raise `RuntimeError` if it changes. List iterators are index-based and are **not** size-checked, matching CPython 3.12: mutating a list during iteration follows CPython's observable behaviour (including termination when all elements are removed). | Size checkpoints are cheaper than a full version counter; CPython checks dict/set views but not list iterators. |
| Augmented assignment rebinds container targets | `a |= b` on a dict, `a += b` on a list and `a |= b` on a set compute a new object and store it back into `a`; aliases that still refer to the old object do not observe the change. CPython mutates the container in place. | The IR has no in-place binary operation yet; a correct fix needs an in-place IR op and runtime support, not an emitter heuristic. |
| `enumerate`, `zip`, `reversed` return lists | These builtins materialise an eager list rather than a CPython iterator/view. Iteration, `len`, indexing and `list(...)` wrapping work; their repr and type differ. | No view/iterator object protocol yet. |
| `sorted` has no `key` or `reverse` | `sorted(iterable)` sorts ascending and stably; keyword forms are refused explicitly. | Keyword arguments to builtins are positional-only in the current backend. |
| `print` is positional only | One or more positional arguments are separated by single spaces. `sep`, `end`, `file`, `flush` and keyword arguments are unsupported. | Minimal print path; formatting options are a follow-up. |
| No reference counting or GC | The runtime owns storage and does not reclaim it yet. Long-running programs grow for the life of the process. | Allocation and collection are follow-ups; libc `malloc` is not used. |
| Identity is handle identity | `is` and `id()` are not yet a compatibility claim. Small-integer and string interning rules are not implemented. | Value identity follows the tagged representation. |

## 2. Execution model

| Divergence | Behaviour | Rationale / impact |
|------------|-----------|--------------------|
| Runtime errors still terminate the process | Explicit `raise` produces a boxed exception and the uncaught report; errors from arithmetic, indexing, attribute and call helpers still write a short message and exit instead of raising a catchable exception. | The cooperative error channel (P7.13) converts the helpers; `try`/`except`/`finally` (P7.14/P7.15) are unsupported until then. |
| Exception support is raise-only | Built-in exception values, `args`, `raise`, bare `raise E`, `raise ... from ...`, `str`/`repr` and an uncaught report with exit 1 work. There are no handlers, `finally`, implicit `__context__`, exception groups or frame tracebacks; `KeyError` uses the generic `str(args)` form rather than CPython's quoted key. | P7.12 lands values and explicit raise; P7.13–P7.17 add the channel, handlers, cleanup, tracebacks and groups. |
| No tracebacks | Errors do not include Python file/line frames or source excerpts. | Source-location plumbing is a follow-up. |
| No `for`, `break` or `continue` over arbitrary iterables | `for`, `break`, `continue` and loop `else` work over lists, tuples, dicts, sets, `range` and strings. User-defined iterables, iterators, generators and the iterator protocol are unsupported. | Deliberately small control-flow subset. |
| No Python frame objects | Functions have positional parameters, closures and cells, but runtime errors do not carry a Python frame or traceback yet. | Frame metadata lands with the exception work (P7.16). |
| Recursion uses the native stack | There is no Python recursion-limit check. Deep recursion can exhaust the process stack. | Limit handling is a follow-up. |
| Indirect calls use generated binders | Function values, including closures, can be stored, passed, returned and called. Direct and indirect calls both support positional, keyword, default, keyword-only, `*args` and `**kwargs` binding; indirect calls use a per-function binder (ADR-0011). Duplicate, unknown and missing argument diagnostics are explicit. | Binding is generated per function; the binder and `bindParameters` must agree on the argv layout. |
| Defaults are stored per IR function | Defaults are evaluated once at definition time and kept in per-function globals; mutable defaults keep identity. Re-entrant redefinition of the same nested `def` is not modelled. | No closure or function-object model. |
| Generators are a basic subset | Lazy single-pass generators with `yield`, `next`, `for` iteration and preserved locals/parameters/closures work. `yield from`, `send`/`throw`/`close`, generator expressions and `StopIteration.value` are unsupported. | P7.20 lands the resume state machine; P7.21/P7.22 add delegation, exception injection and generator expressions. |
| Local imports are static | `import m` and `from m import x` resolve local `.py` files at compile time from the entry directory plus `Options.SearchPaths`, compile into the artifact, execute once and cache. Unreachable imports are still compile-time diagnostics; circular imports are rejected rather than partially initialised; packages, relative imports and `sys.path`/`sys.modules` objects are unsupported. | P7.28 covers local absolute modules; P7.29 adds packages and relative imports. |
| Standard-library subset is native and pinned | `sys`, `math`, `os`, `time` and an importable `builtins` are the only standard-library modules. They never fall back to the host Python installation. `sys.version` is a Scute string, `math` is limited to libm-free constants and functions, `os` exposes platform constants only, `time.perf_counter`/`monotonic` alias the wall clock, and `os.path`/file/process APIs are absent. | P7.30 chooses a deliberately small, measured subset; pure-Python batches are P7.31/P7.32. See [STDLIB.md](STDLIB.md). |
| Builtin functions are direct-call values only | `import builtins; builtins.len(...)` works, but `from builtins import len`, storing a builtin as a value and using it indirectly are explicit errors. | Builtin functions become first-class with the P7.11 introspection/value work. |
| Decorator scope is application-only | Function decorators (single, stacked, parameterised, stateful and closure-returning) and class decorators that mutate or replace the class value work. A decorator that relies on descriptor behaviour cannot work until P7.07. | Decorator lowering already applies calls in reverse order; the runtime value model determines what those calls can do. |

## 3. Environment and toolchain

| Divergence | Behaviour | Rationale / impact |
|------------|-----------|--------------------|
| Uneven platform validation | macOS/arm64, macOS/amd64 (Rosetta) and Linux/arm64/amd64 are executed. Windows/amd64 and Windows/arm64 runtimes are behavior shim-tested; PE link/execution is pending CI. | Platform runtimes are hand-written assembly; Windows PE validation is a follow-up. |
| `libSystem` linked only for the loader | Generated code and the runtime do not call libc. On macOS the runtime uses raw BSD syscalls; other targets use their own syscall layer. | Minimal dependency and full control of runtime semantics. |
| External compiler/linker required | `scute build`, `scute compile` and `scute run` need `clang`. | Accepted toolchain dependency; `scute check` does not need it. |
| No bytecode artifact | There is no `.scbc` format, VM or bytecode input mode. | The bytecode path was removed with ADR-0007. |
| No C runtime | The runtime is hand-written assembly; there is no C ABI or C runtime. | Avoids a second implementation language and libc. |
| No GIL or threads | Concurrency is unsupported until a model is designed. | No threading runtime yet. |
| No CPython C-extension ABI | Packages with native extensions cannot run. | Out of scope; no CPython ABI. |
| Compiled standard library | Only the pinned `sys`/`math`/`os`/`builtins` subset is available; other modules fail with `IMP001`. Pure-Python batches are P7.31/P7.32. | Explicit failures; [STDLIB.md](STDLIB.md) is the source of truth. |

---

## Reporting a new divergence

When a test shows a difference from CPython that Scute intends to keep:

1. Add a row here with the behaviour, the rationale and the observable impact.
2. Add the corresponding note to [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md).
3. Add a fixture under `tests/fixtures/` that records the expected Scute
   behaviour, keeping it out of the strict CPython differential set if needed.
