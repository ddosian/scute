# ADR-0008: Native container object model and fixed-arena allocation

- Status: Accepted
- Date: 2026-12-13
- Decision owners: Architect, Code Generation Engineer, Runtime Engineer
- Supersedes: —
- Superseded by: ADR-0010 (fixed-arena allocation only; the container object
  model below remains in force)

## Context

ADR-0007 chose 64-bit tagged values, textual LLVM IR and hand-written per-target
assembly runtimes. It deferred lists, tuples, dictionaries, sets, floats and
allocation to later work. Phase 7 now needs containers, iteration, unpacking,
indexing and slicing.

Two constraints shape the decision:

- the tagged-value format has three tag bits, so only tags 0–7 are
  representable; pointers are 8-byte aligned and use the low bits for the tag;
- the runtime must stay libc-free and must not introduce a C runtime or a C ABI.

Implementing each container separately in six assembly files would multiply the
same semantics six times and let the targets drift. It would also make operator
dispatch, repr and growth logic hard to test once.

## Decision

1. **Containers are tagged handles.** Integers, booleans, `None`, strings,
   floats, lists and tuples use tags 1–7. Iterators, ranges, slices,
   dictionaries and sets use tag 0 plus a leading kind word: 8 iterator,
   9 range, 10 slice, 11 dict, 12 set.
2. **Growth preserves aliases through superseded records.** A grown container
   leaves a kind-13 record at its old address pointing at the replacement.
   Every container entry point resolves superseded chains, so existing pointers
   held by names, other containers or nested values keep observing the same
   logical object without rewriting owners.
3. **Container helpers are target-independent LLVM IR.** Allocation, growth,
   repr, equality, membership, indexing, slicing, unpacking, iteration and
   operator dispatch are emitted from Go as `scute_*` helpers. Per-target
   assembly keeps only primitives, tag dispatch, syscalls, the error exit and a
   raw byte writer. LLVM IR is compiled for each target by `clang`, so one
   implementation serves all targets.
4. **Storage is a fixed 32 MiB BSS arena with a bump allocator.** Allocation is
   8-byte aligned and never freed or reused. Exhaustion is an explicit
   `MemoryError`. Floats keep their separate fixed 65,536-cell pool. Old
   container shapes leak when a container grows.
5. **Layouts** (i64 words; the handle points at the first word):
   - list `[len][cap][elem0]...`
   - tuple `[len][elem0]...`
   - dict `[kind][len][cap][key0][value0]...`
   - set `[kind][len][cap][elem0]...`
   - iterator `[kind][index][source]`
   - range `[kind][start][stop][step]`
   - slice `[kind][lower][upper][step]`
6. **Lookup is linear.** Dict and set lookup scans entries and uses Python
   equality (so `1`, `1.0` and `True` are the same dict key). There is no hash
   table yet. Keys and elements must be hashable: `int`, `bool`, `None`,
   `float`, `str` and recursively hashable tuples; lists, dicts, sets and
   slices are rejected explicitly.
7. **Dictionaries preserve insertion order.** Sets also iterate and print in
   insertion order. This is a deliberate divergence from CPython's hash order,
   recorded in `docs/COMPATIBILITY.md`.
8. **Unsupported container operations fail explicitly.** Dict union, set
   ordering, star-expanded displays, dict unpacking in displays, slice
   assignment and mutation-during-iteration detection are not silent no-ops.

## Consequences

### Positive

- One container implementation serves every target and cannot drift six ways.
- Tag dispatch, equality, repr and error paths are testable on the validated
  macOS/arm64 target.
- Growth preserves aliases, including nested assignment and self-references.
- Memory exhaustion is deterministic and explicit rather than corruption.
- No libc, no C runtime and no cgo are introduced.

### Negative

- Programs are bounded by a 32 MiB container arena and never reclaim memory.
- Dict and set operations are O(n); large mappings are slow.
- Sets print and iterate in insertion order, which differs from CPython.
- Mutating a container while iterating it is not detected, unlike CPython.
- A 32 MiB zero-filled BSS section is reserved by every produced executable.
- Container methods (`dict.get`, `set.add`, ...) are still unavailable because
  attribute lookup is not implemented.

### Follow-ups

- Replace the fixed arena with an `mmap`-backed or reclaiming allocator under a
  new ADR once object lifetimes are modelled.
- Add a hash table for dict and set lookup, keeping insertion order.
- Detect mutation during iteration and raise `RuntimeError`.
- Add container methods and dict union once attribute lookup exists.

## Alternatives considered

**Implement containers in each assembly runtime.** Rejected: six copies of
complex semantics, high drift risk, and no way to test repr/equality once.

**Use libc `malloc` or a C runtime.** Rejected by ADR-0007 and the project's
no-libc, no-C-runtime constraint.

**Allocate with `mmap` immediately.** Deferred, not rejected: a fixed BSS arena
is portable across all six targets without per-target allocation code, which
keeps the first container milestone small. It does not support long-running
programs, so it must be replaced.

**Add a hash table now.** Deferred: linear lookup is correct and easy to verify;
a hash table adds probing, resize and equality rules before the object model is
stable.

## Revisit triggers

1. A supported program exhausts the 32 MiB arena in normal use.
2. Dict or set benchmarks show linear lookup dominating execution time.
3. Set ordering or mutation-during-iteration differs from CPython in a required
   corpus case.
4. Container methods, dict union or attribute lookup become required.
5. A reclaiming allocator is designed and supersedes the fixed arena.

## References

- [ADR-0007](0007-native-codegen.md)
- [NATIVE.md](../NATIVE.md)
- [COMPATIBILITY.md](../COMPATIBILITY.md)
- [LANGUAGE_SUPPORT.md](../LANGUAGE_SUPPORT.md)
