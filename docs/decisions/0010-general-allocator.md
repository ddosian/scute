# ADR-0010: General chunked allocator for container storage

- Status: Accepted
- Date: 2026-12-13
- Decision owners: Architect, Runtime Engineer, Code Generation Engineer
- Supersedes: ADR-0008 (fixed-arena allocation only; the container object model
  stays in force)
- Superseded by: —

## Context

ADR-0008 allocated every list, tuple, dict and set from one fixed 32 MiB BSS
arena. That kept the bootstrap simple and libc-free, but Phase 7 needs programs
that allocate in long-running loops. The arena is a hard ceiling: a program that
grows a large list, builds many temporary containers, or runs for long enough
fails with `MemoryError` even when the host has memory available.

The runtime must stay libc-free: no `malloc`, no C runtime and no C ABI. The
allocator must work on macOS, Linux and Windows, and generated LLVM IR must stay
target-independent.

## Decision

1. **The allocator requests memory from the platform runtime.** The emitted LLVM
   IR calls `scute_rt_map(i64 bytes)`, which each assembly runtime implements
   with the platform primitive:
   - macOS/Linux: `mmap` with `MAP_PRIVATE | MAP_ANONYMOUS` and read/write
     protection;
   - Windows: `VirtualAlloc` with `MEM_COMMIT | MEM_RESERVE` and
     `PAGE_READWRITE`.
2. **Allocation is a chunked bump allocator.** `scute_alloc` serves requests from
   the current chunk and asks for a new chunk when the request does not fit. The
   default chunk is 1 MiB; a larger request gets a dedicated mapping. Blocks are
   aligned to eight bytes so tagged pointers keep their tag in the low bits.
3. **Nothing is reclaimed.** This is general allocation, not a collector.
   Storage grows with allocation and is never freed. A failed mapping or an
   arithmetic overflow is an explicit `MemoryError`.
4. **Chunk addresses are stable.** Because chunks are never moved, existing
   tagged pointers remain valid; no handle indirection is introduced.

## Alternatives considered

- **Keep the fixed arena and raise its size.** Still a hard ceiling and still a
  large zero-filled BSS section in every executable. Rejected.
- **Use libc `malloc`/`free`.** Violates the libc-free constraint and adds a C
  ABI dependency. Rejected.
- **Implement a tracing collector now.** Correctness risk and much larger scope;
  reclamation can be added behind the same `scute_alloc` interface later.
  Deferred.

## Consequences

Positive:

- Programs are no longer bounded by a fixed 32 MiB container arena.
- One allocator implementation is shared by every target; only the mapping call
  is per-target assembly.
- The allocator interface (`scute_alloc`/`scute_alloc_words`) is unchanged, so
  container helpers did not move.

Negative:

- Total memory still grows without bound for allocation-heavy programs; this is
  not a fix for leaks.
- Every process that allocates pays at least one 1 MiB mapping.
- Windows allocation now depends on `VirtualAlloc`; PE execution remains
  unvalidated (see `docs/NATIVE.md`).

Follow-ups:

- Add a reclaiming or region-based strategy behind `scute_alloc` when long-lived
  workloads require it; that change needs a new ADR.
- Add a heap-growth stress fixture to the conformance corpus as programs grow.

## Conditions that justify revisiting

1. A supported program exhausts host memory because nothing is reclaimed.
2. A platform mapping primitive cannot provide the required alignment or
   protection.
3. A collector or region strategy is designed and supersedes this ADR.
