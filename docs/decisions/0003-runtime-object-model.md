# ADR-0003: Runtime object model and memory management

- Status: Superseded
- Date: 2026-12-13
- Decision owners: Architect, Runtime Engineer
- Supersedes: —
- Superseded by: ADR-0007

## Context

Python values are heap objects with dynamic types, identity, reference
semantics, descriptors and operator protocols. The runtime is written in Go,
whose garbage collector is tracing, moving-capable in principle and not
refcounted. CPython exposes refcount-sensitive behaviour: `sys.getrefcount`,
immediate `__del__`, `id()` addresses and weak references.

The runtime must also survive long-running loops, deep recursion and
exceptions. Host panic/recover and goroutines are available but change
semantics if used carelessly.

Detailed analysis: [`docs/research/runtime-design.md`](../research/runtime-design.md).

## Decision

**Object representation.** A uniform `Object` interface implemented by concrete
pointer types (`*Int`, `*Float`, `*Str`, `*List`, `*Dict`, `*Function`, …):

```go
type Object interface {
    Type() *Type
}
```

Protocols (getattr, call, subscript, iteration, truthiness, rich comparison,
arithmetic) are dispatched through per-`*Type` slot tables, not Go interface
methods. Type objects are mutable enough to support monkey patching; caches are
conservative and invalidated on type modification.

**Memory.** Go's tracing garbage collector owns all memory. Scute does not
implement reference counting, refcount fields or manual frees.

- `__del__`/finalizers are enqueued with Go cleanup facilities and drained by
  the VM at safepoints between bytecodes, on the interpreter goroutine.
- `sys.getrefcount` is unsupported and raises `NotImplementedError`.
- Weak references are out of scope for v1.
- `id()` exposes a per-object Go-derived identity that is stable while the
  object lives but does not correspond to CPython addresses.
- Object identity (`is`) is pointer identity; CPython-guaranteed interning
  (`None`, `True`, `False`, small integers, some strings) is reproduced where
  it is observable, and never relied on where CPython does not guarantee it.

**Frames and calls.** Frames are heap-allocated values containing locals,
cells, an operand stack, a pending-exception slot and a generator state. The VM
uses its own frame stack; Python's recursion limit is enforced explicitly and
raises `RecursionError` instead of overflowing the Go stack.

**Exceptions.** Python exceptions are VM values carried through explicit
pending-exception state and the code object's exception table. Go panics are not
used for Python control flow. Panics indicate runtime bugs and are recovered at
the interpreter boundary to print a crash report rather than corrupting the
process silently.

**Generators.** Generators are resumable state machines over heap frames, not
goroutines. This keeps `send`/`throw`/`close`, `yield from`, deterministic
execution and single-goroutine semantics straightforward.

**Concurrency.** No GIL is implemented. Threads are unsupported until a
concurrency model is designed and documented; the runtime does not pretend Go
goroutines are Python threads.

## Consequences

### Positive

- Object model maps directly onto Python semantics, including descriptors and
  monkey patching, without unsafe pointer tricks.
- Go GC removes a large class of use-after-free and refcount bugs.
- Heap frames make generators, tracebacks and closures natural, and bound host
  stack usage.
- Exceptions as values keep VM control flow explicit and testable.
- State-machine generators are deterministic and cheap.

### Negative

- `__del__` timing differs from CPython: finalizers run at safepoints, not at
  the instant the last reference drops. Cycles are collected when Go decides.
- `sys.getrefcount` cannot be faithfully implemented; weakrefs are missing
  initially.
- `id()` values are not CPython addresses, and any program that assumes a
  particular address range is broken — as it is in CPython, where addresses
  are not stable across runs.
- Interface boxing and slot-based dispatch cost performance; caches are needed.
- Heap-allocated frames are slower than a contiguous native stack, though they
  simplify suspension.

### Follow-ups

- Document every divergence in `docs/COMPATIBILITY.md` when the first runtime
  feature lands, with examples.
- Test finalizer ordering and exception interactions explicitly.
- Add allocation-growth tests for long loops to catch leaks.
- Decide weakref support scope before any standard-library module depends on it.
- Design the threading model separately; do not expose `threading` before it
  exists.

## Alternatives considered

**Tagged struct (`{Type *Type; Data any}`).** One allocation for the header plus
one for `Data`, ambiguous zero values, and identity becomes a pointer to a
wrapper rather than to the value. Rejected.

**Unsafe pointer header / C-style PyObject.** Faster in principle, invisible to
the Go GC, and a source of memory-safety bugs. Rejected: no ADR-worthy
performance evidence exists yet.

**Reference counting inside Go.** Requires write barriers or manual increments
that the Go compiler cannot see; easy to get wrong, pervasive in every
assignment and container mutation, and still needs a cycle collector. The
observable benefit is limited to `__del__`/`getrefcount` fidelity. Rejected until
there is a demonstrated requirement, at which point it would be a new ADR.

**Goroutines for generators/coroutines.** Natural for suspension but adds
scheduler cost, nondeterminism concerns and cross-goroutine panic complexity for
simple generators. Rejected for v1; revisit for `asyncio` support.

**Go panics for Python exceptions.** Cheap unwinding, but mixes host and
language control flow, makes `finally`/`except` handling fragile, and loses
typed exception state. Rejected.

**GIL emulation.** Go has no GIL; pretending otherwise would mislead users about
atomicity. Rejected, with documented divergence.

## Revisit triggers

1. A supported program genuinely requires refcount-observable behaviour
   (immediate `__del__`, `sys.getrefcount` fidelity, weakrefs) for a real
   compatibility target.
2. Benchmarks show slot-based dispatch dominating, justifying inline caches or
   a different representation.
3. Threads become a requirement, forcing a concurrency and memory-model design.
4. An embedding use case requires exposing object addresses or a C ABI.

## References

- [Runtime design](../research/runtime-design.md)
- [Backend evaluation](../research/backend-evaluation.md)
- [Architecture](../ARCHITECTURE.md), §9–§10
- [Language support — divergences](../LANGUAGE_SUPPORT.md#deliberate-divergences-planned)
