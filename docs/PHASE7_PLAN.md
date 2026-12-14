# Phase 7 implementation plan

Phase 7 is the object-model, unwinding and standard-library programme. It is not
a single feature: each stage below changes the value model or the calling
convention, so the order matters. This plan records the intended design and the
acceptance evidence for each stage. It is a plan, not a claim of completion.

Status: stages 0 and 1, P7.02 (cells and closures), P7.03 (indirect call
binding), P7.04a (function decorators and class-decorator application), P7.05
(type and instance core), P7.06 (bound methods), P7.07 (descriptors,
properties, hooks and slots), P7.10 (operator overloading), P7.12 (exception
values and explicit raise), P7.13a (cooperative channel for lookup/call),
P7.15 (finally), P7.20 (basic generators), P7.25/P7.26 (big-integer core and
integration), P7.28/P7.29 (local modules, packages and relative imports) and
P7.30 (standard-library strategy and core modules) are implemented. P7.04b,
P7.08–P7.09, P7.11, P7.13b–P7.14, P7.16–P7.19, P7.21–P7.24, P7.27 and
P7.31–P7.34 are not.

The assignable package IDs live in `ROADMAP.md` Phase 7. Mapping:

| Stage | Packages |
|-------|----------|
| 0 General allocation | P7.00 |
| 1 Function values | P7.01 |
| 2 Cells and closures | P7.02–P7.04 |
| 3 Classes and object model | P7.05–P7.11 |
| 4 Exceptions | P7.12–P7.17 |
| 5 Generators | P7.20–P7.22 |
| 6 `with`, `match`, decorators | P7.04, P7.18–P7.19 |
| 7 Imports and stdlib | P7.28–P7.32 |
| 8 Async | P7.23–P7.24 |
| 9 Big integers | P7.25–P7.27 |
| 10 Conformance | P7.33–P7.34 |

---

## Stage 0 — General allocation (done)

- mmap/`VirtualAlloc`-backed chunked allocator; ADR-0010.
- Evidence: 40 MB single allocation, >40 MB across many allocations.

## Stage 1 — Function values and indirect calls (done, limited)

- Boxed kind 14: `[kind][code pointer][arity][simple]`.
- Functions can be stored, passed, returned and called indirectly with
  positional arguments. Simple decorators work.
- Direct-call fast path is used only when a global has exactly one store and
  that store is a known function; otherwise the call goes through the value, so
  rebinding is observed.
- Evidence: `function_value_runtime_test.go`, `native_function_values.py`.

Limitations recorded in `docs/COMPATIBILITY.md`: indirect calls require a
simple signature; defaults, keyword-only parameters, `*args`, `**kwargs` and
closures are not supported indirectly.

---

## Stage 2 — Cells and closures

Goal: nested functions capture `nonlocal` cells; closures survive the defining
frame.

Design:

1. A cell is a heap box `[value]` allocated by `scute_alloc_words(1)` and
   initialised to `None`. `SlotKind == CellSlot` and `FreeSlot` slots hold a
   cell pointer, not the value.
2. `LOAD_CELL`/`STORE_CELL`/`DELETE_CELL` load/store through the cell pointer.
3. `MAKE_FUNCTION` with `Cells` builds
   `[kind=14][code][arity][simple][cell count][cell0]...`. The function object
   takes the cell pointers it needs, in `Instruction.Cells` order.
4. Calling convention becomes `i64 @scute_fn_N(i32 argc, ptr argv, i64 closure)`.
   The callee reads its free cells from the closure object. Direct calls pass
   the callee value (a function object) so its captured cells travel with it.
5. Indirect calls pass the callee object; `scute_call_value` extracts the code
   pointer and closure.
6. Late binding: `LOAD_FREE` always reads the current cell value, so reassigning
   an outer variable before the closure runs is visible.

Acceptance:

- `scoping.py` runs natively and matches CPython (late binding, nonlocal,
  default identity, lambdas).
- Closures returned from functions work after the defining frame returns.
- Recursion through closures does not alias environments incorrectly.
- No dangling stack pointers: cells are heap-allocated.

Risk: the calling-convention change touches every emitted call and every direct
call site. Do it in one staged commit with the full fixture corpus as the gate.

---

## Stage 3 — Classes, instances, descriptors and MRO

Goal: `class`, methods, `__init__`, inheritance, `super`, properties,
`__slots__`, descriptors, `__getattr__`, `isinstance`/`type`.

Design:

1. New boxed kinds: type `15`, instance `16`, bound method `17`, property `18`,
   slot descriptor `19`.
2. Type object: `[kind][name][bases][dict][mro][flags]`. Instance:
   `[kind][type][dict or slots]`.
3. Attribute protocol: data descriptors in the type, then instance dict, then
   non-data descriptors/functions, then `__getattr__`. Functions become
   descriptors that bind `self`.
4. Class bodies execute as functions that populate a namespace dict passed via
   the Stage 2 closure/context convention; `BUILD_CLASS` creates the type,
   computes C3 MRO (the frontend already computes static C3 where possible),
   calls `__set_name__`, and applies decorators.
5. `super()` uses the `__class__` cell and the current frame's first argument.
6. Operators dispatch through the type's dunder entries with reflected and
   in-place fallbacks; `__index__`, `__int__`, `__float__`, `__bool__`, `__len__`.

Current status (P7.05–P7.07 and P7.10, done): boxed type/instance kinds,
class-body namespaces, `BUILD_CLASS`, `__init__`, attribute get/set/delete and
the one-argument `type()` builtin work. The class namespace carries `__name__`,
`__qualname__` and `__module__`; class bodies may capture enclosing cells.
Function-valued class attributes bind as first-class bound methods. The
descriptor protocol (data/non-data precedence, user `__get__`/`__set__`/
`__delete__`), `property`, `__getattr__`/`__setattr__`/`__delattr__`,
`__set_name__`, `__slots__`, rich comparisons, reflected/in-place operators,
`NotImplemented` and conversion dunders are implemented. Own-class lookup only:
inheritance, C3 MRO, `super`, metaclasses and introspection remain P7.08–P7.11.
Class/instance/bound-method/property/slot `repr` remains P7.11.

Acceptance:

- `classes.py` and `scoping.py` pass the differential harness.
- Descriptor precedence, property setter/deleter, slots, MRO and `super`
  fixtures match CPython.
- `isinstance`/`issubclass`/`type`/`vars`/`dir`/`getattr`/`setattr` tests.

---

## Stage 4 — Exceptions and unwinding

This is the hardest stage and needs an explicit decision.

Options:

1. **LLVM `invoke`/`landingpad` with a custom personality and unwinder.** Correct
   but requires implementing a DWARF unwinder in assembly for six targets.
   Rejected for the bootstrap: too much target-specific machinery.
2. **Cooperative error returns.** Every runtime helper that can raise returns a
   status word (or `{value, error}`); generated code checks it after each
   operation and branches to the block's `ExceptionRegion.Handler`. The IR
   already carries `Block.ExceptionRegions`.
3. **Setjmp/longjmp-style runtime unwinder.** Small but unsafe across LLVM SSA
   values unless everything is spilled; rejected.

Recommended: option 2, staged. The decision is recorded as
[ADR-0012](decisions/0012-cooperative-error-channel.md).

Current status (P7.12, P7.13a and P7.15, done): boxed exception values, the
built-in `BaseException` hierarchy, `raise`, bare `raise E`, `raise ... from`,
`args`, `str`/`repr` and uncaught reporting are implemented. The cooperative
channel catches index/key/attribute/call failures; minimal CATCH,
MATCH_EXCEPTION and RERAISE work, and `exceptions/finally.py` matches CPython.
Arithmetic/comparison, unpack and iteration still terminate (P7.13b). Full
`try`/`except`/`else` review (P7.14), tracebacks (P7.16) and groups (P7.17)
remain. User-defined exception classes need P7.08 inheritance.

Design:

1. Runtime errors set a global `current_exception` (a boxed exception value) and
   return a sentinel instead of exiting. `scute_rt_error` keeps its
   exit-on-uncaught behaviour only at the module boundary.
2. Helpers gain an error channel. Start with operations that the IR marks as
   possibly raising and that the fixtures need: index, key, call, attribute,
   arithmetic, unpack, iteration.
3. The emitter, after each possibly-raising instruction, emits
   `if (error_pending) br handler`. The handler is the innermost
   `ExceptionRegion.Handler`, or the function's unwind edge.
4. `CATCH` stores the current exception in a slot and clears the pending flag.
   `MATCH_EXCEPTION` matches by MRO. `RERAISE` restores it. `RAISE` sets it.
5. `finally` uses the existing region shape: normal and exceptional paths merge
   into the shared finally block, then rethrow if an exception is pending.
6. Exception values carry `args`, `__cause__`, `__context__`,
   `__suppress_context__`, `__traceback__` (frame list) and `add_note`.
7. Exception groups and `except*` split by the exception type tree.
8. Uncaught exceptions print a traceback from the frame list and exit 1.

Acceptance:

- `exceptions/finally.py`, `exceptions/custom.py`, `exceptions/groups.py` match
  CPython (stdout, stderr, exit status) including traceback text scope.
- `try`/`except` ordering, chaining, re-raise, return-in-finally, break/continue
  cleanup and context-manager suppression.
- Runtime errors that are Python exceptions no longer terminate immediately.

Risk: touching every helper's contract. Do one raising family at a time behind
a verifier-checked invariant.

---

## Stage 5 — Generators

Goal: `yield`, `yield from`, `send`, `throw`, `close`, generator expressions.

Design: lower generator functions to an explicit state machine in IR (resume
labels plus slot state), or use LLVM coroutine intrinsics. Prefer the explicit
state machine: it keeps the ABI under project control and works on every target
without a coroutine runtime. `yield from` delegates through the iterator
protocol; `throw`/`close` inject exceptions once Stage 4 exists.

Current status (P7.20, done): basic generators use an emitter-level resume state
machine with a heap frame, lazy start, preserved slots/parameters/closures,
`next`, `for` iteration and single-pass exhaustion. `yield from`, `send`,
`throw`, `close`, generator expressions and the final `StopIteration.value` are
P7.21/P7.22.

Acceptance: `iterators/generators.py`, `iterators/throw.py` pass; generator
expressions are lazy and single-pass; `StopIteration.value` is preserved.

---

## Stage 6 — `with`, `match`, decorators and context managers

Depends on stages 1–5.

- `with`: `WITH_ENTER`/`WITH_EXIT` lower to `__enter__`/`__exit__`, nesting and
  suppression; `ExitStack` is pure Python once the standard-library subset
  exists.
- `match`: runtime pattern matching (sequence, mapping, class, OR, guards) using
  the Stage 3 object model.
- Decorators: function, class and parameterised decorators, including stateful
  decorators and decorators that return closures, are implemented (P7.04a).
  Descriptor-correct class decorators follow the descriptor work (P7.04b,
  after P7.07).

Acceptance: `context_managers.py`, the `match` fixtures, decorator fixtures.

---

## Stage 7 — Imports and standard library

- Compile local modules and packages into the artifact; implement `sys.path`,
  `sys.modules`, relative imports, circular-import detection and namespace
  packages.
- Pin a pure-Python standard-library subset and document exactly what is
  available; unsupported modules fail with `ModuleNotFoundError` or an explicit
  diagnostic.
- `builtins` as an importable module; `sys`, `math`, `os` subsets.

Current status (P7.28/P7.29, done): local absolute modules resolve statically
from the entry directory plus `Options.SearchPaths`, compile into the artifact,
execute once and cache, and support `import m`, `from m import x` and star
imports. P7.29 adds `__init__.py` packages, submodules/subpackages, relative
imports, `__path__` and namespace packages, with `IMP005` for no-parent/beyond-
top-level errors. Missing modules and cycles are explicit diagnostics.

Current status (P7.30, done): [STDLIB.md](STDLIB.md) pins the subset and policy.
`sys`, `math`, `os`, `time` and an importable `builtins` are native built-in
modules; `math`/`time` functions are first-class values; unavailable modules,
names, attributes and built-in star imports are explicit diagnostics. Simple
`.[0-9]f` f-string specs are supported. The pure-Python batches remain
P7.31/P7.32; `sys.path`/`sys.modules` objects remain open.

Acceptance: multi-module programs, package imports and the documented subset.

---

## Stage 8 — Async

Depends on generators and the event loop decision.

- Coroutines and `await` as generator-like state machines.
- Async generators and `async for`/`async with`.
- A minimal documented event loop (scope to be decided; `asyncio` is not a goal
  until the loop contract is written).

Acceptance: async fixtures for coroutine ordering, `await` chaining, async
iteration and context managers.

---

## Stage 9 — Arbitrary-precision integers and exact numerics

- Add a boxed big-integer kind with sign + magnitude limbs.
- Route arithmetic, comparisons, hashing, conversions, formatting and `range`
  through a shared integer layer that handles small and big values.
- Preserve exact floor/modulo/power/shift semantics and `int(str)`/`str(int)`
  round-tripping.

Current status (P7.25/P7.26, done): sign+magnitude base-2^32 big integers
support exact literals, add/sub/mul, all six comparisons, small/big promotion
and demotion, canonical zero, truthiness, `abs`, `sum`/`min`/`max`/`sorted`,
exact printing, list elements and dict/set keys. P7.26 adds bitwise/`~`,
shifts, floor-div/mod with Python sign rules, positive-exponent power,
`int(str)` (base 10), round-tripping, `int(bigint)`, correctly rounded
`float(bigint)` and range checks. Negative bigint power, mixed bigint/float
exactness and true division remain P7.27; power/shift results are capped at
2048 limbs (65536 bits) and exponents at 65536 with explicit errors.

Acceptance: the numeric matrix fixture, big-int arithmetic/bitwise/power,
exact `float`/`int` interactions and overflow boundaries match CPython.

---

## Stage 10 — Conformance corpus and published counts

- Curate real-world programs and per-feature fixtures.
- Run the differential harness in CI and publish per-feature counts.
- Update `docs/LANGUAGE_SUPPORT.md` only from measured results.

---

## Cross-cutting rules

- Every stage updates `docs/LANGUAGE_SUPPORT.md`, `docs/COMPATIBILITY.md` and
  the roadmap.
- Any change to the value model or calling convention gets an ADR before code.
- Unsupported paths stay explicit; no stage may silently accept a construct it
  does not implement.
- `make check` and `make test-race` gate every stage.
