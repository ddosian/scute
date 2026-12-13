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
| 64-bit integers | Integers are signed 64-bit values. Values outside the range overflow or produce a runtime error; big integers are not implemented. | Bootstrap value model. Arithmetic-heavy programs can fail where CPython would succeed. |
| UTF-8 byte strings | Strings are runtime-owned byte sequences. Length, indexing and comparison are byte-oriented until Unicode codepoint semantics land. | Minimal tagged value model. Non-ASCII and embedded-NUL cases are follow-ups. |
| Floats use a fixed pool | Floats are 8-byte cells from a fixed 65,536-cell runtime pool. Cells are never freed; exhaustion raises an explicit `MemoryError`. | No general allocator yet; float-heavy loops can hit the limit. |
| `float ** int` and mixed exactness | Float power uses repeated squaring, so rare one-ulp differences are possible; overflow produces `inf` instead of `OverflowError`. Mixed int/float comparisons and int/int true division are exact only to 2^53. | Keeps the runtime libc-free. |
| No list, tuple, dict or set | These containers do not exist in the bootstrap. Programs using them fail with an explicit backend error. | Deliberately narrow first subset; no silent misbehaviour. |
| `print` takes one argument | Multiple arguments, `sep`, `end`, `file` and `flush` are unsupported. | Minimal assembly print path; formatting is a follow-up. |
| No reference counting or GC | The runtime owns storage and does not reclaim it yet. Long-running programs grow for the life of the process. | Allocation and collection are follow-ups; libc `malloc` is not used. |
| Identity is handle identity | `is` and `id()` are not yet a compatibility claim. Small-integer and string interning rules are not implemented. | Value identity follows the tagged representation. |

## 2. Execution model

| Divergence | Behaviour | Rationale / impact |
|------------|-----------|--------------------|
| Runtime errors terminate the process | Division by zero, overflow and bad operand types write a short message to stderr and exit non-zero. There are no exception objects. | The assembly runtime has a single error path. `try`/`except`/`finally` are unsupported. |
| No tracebacks | Errors do not include Python file/line frames or source excerpts. | Source-location plumbing is a follow-up. |
| No `for`, `break` or `continue` | Only `if` and `while` exist in the bootstrap. | Deliberately small control-flow subset. |
| No closures, cells or `nonlocal` | Functions have positional parameters and access module/function names only. | Frame and closure models are future work. |
| Recursion uses the native stack | There is no Python recursion-limit check. Deep recursion can exhaust the process stack. | Limit handling is a follow-up. |
| No keyword/default arguments | Calls accept positional arguments only; other forms are rejected by the backend. | Simple calling convention first. |
| No generators | `yield`, `yield from`, `send` and `throw` are unsupported. | The runtime is not a state machine yet. |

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
| Compiled standard library | The standard library is not available in the bootstrap. | Explicit failures; coverage is a later milestone. |

---

## Reporting a new divergence

When a test shows a difference from CPython that Scute intends to keep:

1. Add a row here with the behaviour, the rationale and the observable impact.
2. Add the corresponding note to [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md).
3. Add a fixture under `tests/fixtures/` that records the expected Scute
   behaviour, keeping it out of the strict CPython differential set if needed.
