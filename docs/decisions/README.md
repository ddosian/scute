# Architecture Decision Records

This directory records decisions that are expensive to reverse: compilation
targets, IR shape, object model, memory strategy, public APIs and significant
dependencies.

## Rules

- One decision per file, numbered `NNNN-short-title.md`.
- ADRs are immutable once **Accepted**. To change a decision, add a new ADR and
  mark the old one `Superseded by ADR-NNNN`.
- An ADR must state the decision, the alternatives considered, the consequences
  (positive, negative and follow-ups), and the conditions that would justify
  revisiting it.
- If code and an ADR disagree, the code is wrong until the ADR is superseded.
- Keep ADRs short enough to read. Detail belongs in `docs/research/` or the
  component documentation, linked from the ADR.

## Status values

| Status | Meaning |
|--------|---------|
| Proposed | Under discussion; not binding |
| Accepted | Decided and binding |
| Superseded | Replaced by a later ADR; kept for history |
| Rejected | Considered and not adopted; kept to prevent relitigating |

## Index

| ADR | Title | Status |
|-----|-------|--------|
| [0001](0001-compilation-target.md) | Initial compilation target: typed IR and a Go bytecode VM | Superseded by ADR-0007 |
| [0002](0002-source-spans-and-ast.md) | Source spans and AST shape | Accepted |
| [0003](0003-runtime-object-model.md) | Runtime object model and memory management | Superseded by ADR-0007 |
| [0004](0004-package-layout.md) | Package layout and dependency direction | Superseded by ADR-0007 |
| [0005](0005-lexer-token-ranges.md) | Lexer token ranges and CPython tokenize fidelity | Accepted |
| [0006](0006-bytecode-v1.md) | Bytecode v1 contract and backend seam | Superseded by ADR-0007 |
| [0007](0007-native-codegen.md) | Native code generation via textual LLVM IR and assembly runtimes | Accepted |
| [0008](0008-native-containers.md) | Native container object model and fixed-arena allocation | Superseded by ADR-0010 (allocation only) |
| [0009](0009-list-superseded-header.md) | List growth uses a negative-length superseded header | Accepted |
| [0010](0010-general-allocator.md) | General chunked allocator for container storage | Accepted |
| [0011](0011-indirect-call-binders.md) | Per-function binders for indirect calls | Accepted |
| [0012](0012-cooperative-error-channel.md) | Cooperative error channel for catchable exceptions | Accepted |
| [0013](0013-stability-policy.md) | Stability policy for the native runtime ABI and internal APIs | Accepted |
| [0014](0014-cross-compilation.md) | Cross-compilation by explicit target selection | Accepted |
| [0015](0015-native-extensions.md) | Native extensions via a target-C-ABI FFI binding layer | Accepted |

## Template

Copy this into `NNNN-title.md` and fill it in.

```markdown
# ADR-NNNN: Title

- Status: Proposed
- Date: YYYY-MM-DD
- Decision owners: role(s)
- Supersedes: —
- Superseded by: —

## Context

What problem forces a decision? What constraints apply (language target,
toolchain, semantics, team size, performance)?

## Decision

What is decided, stated in the active voice and in implementable terms.
Include the interface or invariant the decision establishes.

## Consequences

### Positive

### Negative

### Follow-ups

## Alternatives considered

For each: what it is, why it was rejected, and what would make it viable.

## Revisit triggers

Concrete, observable conditions. "If it feels slow" is not a trigger; a
benchmark threshold or a required feature is.

## References

Research, prior art, benchmarks, related ADRs.
```
