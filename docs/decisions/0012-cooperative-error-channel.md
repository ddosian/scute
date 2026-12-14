# ADR-0012: Cooperative error channel for catchable exceptions

- Status: Accepted
- Date: 2026-12-14
- Decision owners: Architect, Runtime Engineer, Code Generation Engineer
- Supersedes: —
- Superseded by: —

## Context

The native runtime currently reports Python-level errors by writing a message
from the assembly runtime and exiting the process. P7.12 introduces boxed
exception values and explicit `raise`; P7.13 must make errors produced by
runtime helpers catchable so `try`/`except` (P7.14), `finally` (P7.15),
generators (P7.21) and `with` (P7.18) can unwind correctly.

The IR already carries `Block.ExceptionRegions` with an innermost handler per
protected block. The generated code is textual LLVM IR linked with a
hand-written assembly runtime; there is no C runtime, no libc and no platform
unwinder. Any design must work identically on macOS, Linux and Windows without
a new per-target unwinder.

Three options were considered:

1. **LLVM `invoke`/`landingpad` with a custom personality and DWARF unwinder.**
   Semantically clean, but requires implementing an unwinder and personality
   routine in assembly for every target. Rejected for the bootstrap.
2. **Cooperative error returns.** Raising helpers set a pending exception and
   return; generated code checks the pending flag after each operation that can
   raise and branches to the block's handler.
3. **`setjmp`/`longjmp`-style runtime unwinder.** Small, but unsafe across LLVM
   SSA values unless every live value is spilled, and it bypasses the IR's
   structured exception regions. Rejected.

## Decision

Use the cooperative error channel, staged by raising family.

### Runtime state

The runtime owns one global pending-exception slot:

```llvm
@.scute_pending_exception = internal global i64 0
```

Zero means "no exception"; any other value is a tagged exception object (kind
18 from P7.12). A second slot records the innermost handler currently being
unwound if that proves necessary; it is an implementation detail, not part of
the helper contract.

### Helper contract

A helper that can raise:

- sets the pending-exception slot and returns a sentinel value (the helper's
  documented failure result, usually `None` or an empty status tuple), or
  returns a status word when the operation already returns a tuple;
- never calls the process-exiting `scute_rt_error` for a Python-level error.

`scute_rt_error` remains reserved for unrecoverable internal or operational
failures (allocator exhaustion that cannot be represented, impossible IR
states, platform failures). Python-level errors always use the channel.

### Emitter contract

After each instruction whose helper can raise, the emitter loads the pending
slot and branches to the innermost `ExceptionRegion.Handler` for the current
block. A block without a handler branches to the function's unwind edge, which
re-raises at the caller boundary. The check is a load, an integer compare and a
branch; operations that cannot raise pay nothing.

The IR verifier gains an invariant: every instruction in a raising family is
either protected by an `ExceptionRegion` or is explicitly allowed to terminate
the function. This prevents a future helper from silently escaping a handler.

### Operations

- `CATCH` stores the pending exception into a slot and clears the slot.
- `MATCH_EXCEPTION` matches by the exception type's MRO and branches to the
  match or no-match block.
- `RERAISE` restores the pending exception and unwinds.
- `RAISE` sets the pending exception directly.
- `finally` uses existing region shapes: normal and exceptional paths merge into
  the shared finally block; after cleanup, a still-pending exception is
  re-raised.
- At the module boundary, a pending exception is reported as an uncaught
  exception (P7.16 owns the final traceback text) and exits with status 1.

### Staging

Land one raising family at a time behind fixtures:

1. index, key and attribute lookup; call failures;
2. arithmetic and comparison errors;
3. unpacking and iteration;
4. remaining helpers.

Each family updates its helper contract, the emitter check, the verifier
invariant and a differential fixture in the same change.

## Consequences

Positive:

- One IR/LLVM mechanism works on every target; no per-target unwinder.
- `try`, `finally`, `with`, generators and async can share the same unwinding
  primitive.
- The non-raising path costs nothing; the raising path costs one flag check per
  potentially raising operation.

Negative:

- Every raising helper must be audited and converted; a missed helper turns a
  Python error into a process exit.
- Generated IR grows by one check per potentially raising instruction.
- The pending-exception slot is mutable global state. Scute has no threads, so
  this is safe today; a future threading model needs thread-local storage or an
  explicit exception context.
- Optimisation passes must treat the pending slot as observable state and must
  not reorder a raising operation across its check.

### Follow-ups

- P7.13 lands the slot, helper contract and the first three families.
- P7.14–P7.17 consume the channel for handlers, `finally`, tracebacks and groups.
- P7.33 must count converted and still-exiting helpers so no family is missed.

## Alternatives considered

- **LLVM `invoke`/`landingpad`.** Correct and familiar, but needs a DWARF
  unwinder/personality for six targets and pulls target-specific machinery into
  the bootstrap. Viable if the runtime later adopts a full unwinder.
- **`setjmp`/`longjmp`.** Minimal code, but unsafe with SSA values and bypasses
  the IR's structured regions. Rejected.
- **Exit on every error and implement `try` with process isolation.** Not Python
  semantics and not useful for generators or cleanup.
- **Return `{value, error}` from every helper.** Correct but expensive and
  invasive for helpers that never raise; the flag check keeps the non-raising
  path unchanged.

## Conditions that justify revisiting

1. Benchmarks show the per-operation pending check is a measured regression on
   the supported corpus.
2. The number of raising families makes the emitter checks unmanageable or the
   verifier invariant impossible to maintain.
3. A supported target gains a usable native unwinder that is cheaper than the
   cooperative channel.
4. A threading model is introduced and requires per-thread exception state.

## References

- `docs/PHASE7_PLAN.md` Stage 4 (exceptions and unwinding)
- `docs/IR.md` exception regions
- `ROADMAP.md` P7.12–P7.17
- `docs/NATIVE.md` runtime surface
