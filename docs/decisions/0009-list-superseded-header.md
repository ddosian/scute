# ADR-0009: List growth uses a negative-length superseded header

- Status: Accepted
- Date: 2026-12-13
- Decision owners: Architect, Code Generation Engineer, Runtime Engineer
- Supersedes: —
- Superseded by: —

## Context

ADR-0008 gave lists, dicts and sets a fixed arena and preserved aliases across
growth with a superseded record. Dicts and sets carry a leading kind word, so
their old header can hold kind 13 and a replacement pointer. Lists do not have a
kind word: their first word is the length, and a real length can be any
non-negative integer. List growth was previously limited to private
comprehension accumulators, so alias preservation was not yet required.

Built-in `list.append`, `extend` and `insert` make list growth observable
through arbitrary aliases (`y = x; y.append(1); x`), including lists nested in
other containers.

## Decision

When a list grows, the old header is overwritten with a superseded marker:

```
[ len = -1 ][ replacement tagged list pointer ]
```

Real list lengths are non-negative, so `-1` is unambiguous. `scute_list_resolve`
follows these markers to the live list and is called by every list entry point:
truthiness, `len`, repr, iteration, item get/set/delete, slicing, concatenation
and repetition, equality and membership, unpacking and the list methods. The
marker is safe to check on tuples because their length is also non-negative,
which lets shared sequence helpers resolve unconditionally.

Dict and set growth keep the kind-13 superseded record from ADR-0008.

## Consequences

### Positive

- Aliases and nested mutation see the same logical list after growth.
- The change is local to list entrance points and needs no owner rewriting.
- No extra word is added to every list header.

### Negative

- List growth leaves unreachable storage and a marker per growth step.
- Repeated growth builds a resolution chain; access is O(chain length). Long
  append loops leak memory until the arena is exhausted.
- Two superseded encodings now exist (kind 13 for boxed objects, negative length
  for lists), which readers must know.

### Follow-ups

- Replace the fixed arena with a reclaiming allocator under a new ADR.
- Collapse long resolution chains or switch lists to an explicit kind word when
  the allocator work lands.

## Alternatives considered

**Give lists a kind word.** Rejected for now: it changes every list layout and
all helpers, and wastes a word per list. The negative-length marker is smaller.

**Store lists indirectly through a stable cell.** Rejected: it box-allocates
every list and complicates iteration and slicing.

**Rebind the receiver at the call site.** Rejected: aliases would still point at
the old list, producing silent wrong answers.

## Revisit triggers

1. Append-heavy programs resolve long chains or exhaust the arena.
2. A reclaiming allocator or compacting collector is designed.
3. A list layout change makes an explicit kind word cheaper.

## References

- [ADR-0008](0008-native-containers.md)
- [NATIVE.md](../NATIVE.md)
- [COMPATIBILITY.md](../COMPATIBILITY.md)
