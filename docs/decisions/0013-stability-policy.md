# ADR-0013: Stability policy for the native runtime ABI and internal APIs

- Status: Accepted
- Date: 2026-12-14
- Decision owners: Architect, Documentation Engineer
- Supersedes: —
- Superseded by: —

## Context

Scute is pre-1.0 and has no tagged releases yet. The compiler is a single Go
module; every compiler package except `pkg/diagnostics` lives under `internal/`.
The native product path emits textual LLVM IR and links a hand-written
per-target assembly runtime (ADR-0007). Its value representation, boxed-kind
IDs, runtime helper surface, generated function calling convention, container
superseded headers and exception state have all changed while language coverage
grew through Phases 6–8, and they can still change.

Users and contributors need a clear answer to two different questions:

1. What can a user rely on when moving to another Scute version — the CLI,
   diagnostics, source compatibility and the behaviour of compiled programs?
2. What is an internal implementation detail that may change without
   deprecation — Go packages, the tagged value layout, runtime helper
   signatures, boxed-kind IDs, the IR model and its text format?

Existing documents already state pieces of the answer: [NATIVE.md](../NATIVE.md)
says the tag layout is "not a public ABI" and the generated calling convention
is private; [ADR-0007](0007-native-codegen.md) names the typed IR as the backend
contract; [RELEASES.md](../RELEASES.md) applies Semantic Versioning with the
pre-1.0 caveat and says the native runtime ABI and internal Go packages are not
public API. This ADR turns those separate statements into one explicit policy.

## Decision

### 1. Separate the user-facing contract from internal interfaces

**User-facing contract (source, CLI and program behaviour).** Scute documents
and tests the following as its public surface:

- the CLI commands `check`, `build`, `compile`, `run`, `version` and `help`,
  their documented options, `-` as stdin, output paths and exit codes (0
  success, 1 compilation/runtime/operational failure, 2 invalid usage) — see
  [README.md](../../README.md);
- the target Python 3.12 source subset recorded in
  [LANGUAGE_SUPPORT.md](../LANGUAGE_SUPPORT.md), with deliberate divergences in
  [COMPATIBILITY.md](../COMPATIBILITY.md) and the pinned standard-library subset
  in [STDLIB.md](../STDLIB.md);
- explicit failure for unsupported constructs and modules, with a spanned
  `SRC`/`LEX`/`PAR`/`SEM`/`IMP` diagnostic or a `native: ... not supported yet`
  error rather than a silent fallback or wrong answer;
- diagnostic code families and their rendered shape (`error[CODE]: message`,
  location and notes);
- compiled executables being standalone on their build target at run time: they
  do not require Scute, CPython or a Scute runtime library to be present.

This contract is versioned per [RELEASES.md](../RELEASES.md). Before `1.0.0`,
incompatible changes to the CLI, diagnostics or the supported language surface
may land in a `0.MINOR` release; `0.MINOR.PATCH` is for fixes. No release
promises a fixed Python compatibility level: compatibility is measured per
commit by the conformance suite and reported according to
[CONFORMANCE.md](../CONFORMANCE.md). Platform and toolchain validation status is
part of the contract: generated programs are target- and toolchain-specific,
and unvalidated targets (currently Windows PE execution) are not supported
claims.

**Internal interfaces and ABI (no compatibility promise).** Everything below is
internal to the compiler and may be changed, renamed or removed in any release
(or between commits on `main`) without a deprecation period:

- all Go packages under `internal/` (source, lexer, AST, parser, semantic, IR,
  optimizer, compiler, native, stdlib, cli, version and their tests);
- `pkg/diagnostics` as a Go API. It is the only package outside `internal/` and
  is intended to remain importable, but before `1.0.0` its exported Go types
  and functions are not a versioned public API. User-facing diagnostic codes and
  rendering follow the user-facing contract above;
- the 64-bit tagged value layout, tag bits, boxed-kind IDs (for example the
  container superseded record, function, type, exception, generator, big
  integer, module, coroutine and async-generator kinds) and the internal word
  layouts of boxed objects (type objects, class dictionaries, MRO lists,
  exception instances, frames, cells, iterators);
- runtime helper names and signatures — the assembly `scute_rt_*` surface, the
  emitted `scute_c_*` helpers, `scute_raise` and the cooperative
  `.scute_pending_exception` slot from ADR-0012 — and all generated symbol
  naming;
- the generated function calling convention `(i32 argc, ptr argv, i64 closure)`,
  the private `argv` layout and binder ABI (ADR-0011);
- entry-point (`_start`/`scute_start`), linker flags, syscall conventions and
  any assembly-to-assembly contracts per target;
- the emitted textual LLVM IR as an artifact. It is generated for one build and
  is not a supported input or distribution format;
- the textual IR dump format of Scute's own IR. It is a deterministic
  test/debug format, not a cross-version wire format.

Changes to these internals must keep the compiler, verifier, runtime, tests,
goldens and documentation consistent within the same change. Architectural
changes that are expensive to reverse still require an ADR under the rules in
`AGENTS.md`.

### 2. The typed IR is the backend contract, not a public API

Verified `internal/ir` is the contract between the frontend/optimizer and every
backend in the tree: `internal/native` receives verified IR only and must not
depend on the AST, symbol tables or source files (ADR-0007). That boundary is
internal to Scute:

- the IR Go types, opcode set, instruction fields, verifier invariants and any
  serialisation format are unversioned and may change with the language and
  runtime;
- there is no IR file format, no `.scbc` format and no promise that IR emitted
  by one Scute version can be consumed by another;
- a second backend would consume the current verified IR within the tree, not a
  frozen external interface. A third-party IR producer or backend would need a
  new ADR defining a versioned schema.

Changing IR shape requires updating lowering, verifier, dumper, optimizer,
backend and goldens together; the verifier remains the mechanical gate that
every backend may assume.

### 3. Change documentation and versioning

- User-visible changes are recorded in [CHANGELOG.md](../../CHANGELOG.md).
  Releases follow the pre-1.0 SemVer policy in
  [RELEASES.md](../RELEASES.md).
- New or changed language features update
  [LANGUAGE_SUPPORT.md](../LANGUAGE_SUPPORT.md); new deliberate divergences
  update [COMPATIBILITY.md](../COMPATIBILITY.md); standard-library changes
  update [STDLIB.md](../STDLIB.md); runtime ABI detail updates
  [NATIVE.md](../NATIVE.md). A feature is never claimed without tests and
  measured conformance evidence.
- Expensive-to-reverse decisions (value model, calling convention, error
  contract, IR shape, ABI) require an ADR before or with the change.
- Internal Go/ABI changes need no user-facing version bump, no compatibility
  shim and no deprecation record beyond the normal ADR/CHANGELOG rules when they
  change observable behaviour.
- Generated executables are not reproducible byte-for-byte across toolchains or
  platforms, and a new Scute version does not guarantee identical IR, code size
  or performance. Behaviour of supported language features is the contract.

### 4. Deprecation expectations

- **Internal APIs and native ABI:** none. Callers outside the tree are not
  supported; anything may be deleted or reshaped in a single change, subject to
  tests and ADR review.
- **User-facing surface before 1.0:** incompatible changes are allowed in a
  `0.MINOR` release and must be described in `CHANGELOG.md` with the replacement
  or migration note where one exists. Pre-1.0 releases do not promise a
  deprecation window. Removing support for a construct must leave an explicit
  diagnostic, never silent wrong behaviour. [MIGRATION.md](../MIGRATION.md)
  collects practical migration guidance.
- **Diagnostic codes:** added freely; an existing code may change its message
  or span, and a code may be renamed or removed in a `0.MINOR` release with a
  changelog entry. Codes are not a stable machine-readable protocol until a
  dedicated schema (for example `--json`) is designed.

### 5. Explicitly not promised

- No stable binary ABI, object-file format, link interface or runtime embedding
  API for third-party code.
- No CPython C-extension ABI and no support for native extension modules.
- No portable IR, bytecode or executable artifact between platforms or
  compiler versions.
- No stable Go API for `internal/*` packages or, before `1.0.0`,
  `pkg/diagnostics`.
- No byte-identical executable output across toolchains or platforms, and no
  stable generated LLVM IR text.
- No Python compatibility percentage or fixed compatibility level per release.

This policy supersedes older wording that could imply otherwise; the user-facing
summary lives in [STABILITY.md](../STABILITY.md).

## Consequences

### Positive

- Users have a concrete list of what they may depend on and clear links to the
  measured compatibility evidence.
- Contributors can evolve the value representation, runtime helpers and IR
  without freezing ABI details before the object model and memory strategy
  settle.
- The IR remains a clean internal backend seam without accumulating a
  cross-version format commitment.
- The policy matches actual practice: pre-1.0 releases and no external
  consumers yet.

### Negative

- Users cannot mix a compiled object from one Scute version with another, or
  treat `pkg/diagnostics` as a stable library API yet.
- Every user-visible breaking change needs changelog and migration attention
  even though the project is pre-1.0.
- A future embedder, plugin or second external backend will require new ADRs
  and versioned interfaces.

### Follow-ups

- Keep [STABILITY.md](../STABILITY.md) and [MIGRATION.md](../MIGRATION.md) in
  sync with any change to the user-facing contract.
- When a machine-readable diagnostics mode (`--json`) is designed, specify its
  schema and stability separately from internal Go types.
- Re-evaluate this ADR before the first `1.0.0` tag or when an external consumer
  needs a stable interface.

## Alternatives considered

**Freeze the native ABI and IR now.** Would let external tools target the
format, but the value model is still changing (allocation, hashing, memory
management, traceback objects) and there are no external consumers. It would
add compatibility shims to every runtime and IR change during Phase 9 and
beyond. Rejected.

**Promise only the CLI and say nothing about internals.** Leaves users guessing
whether a compiled artifact, a runtime helper or `pkg/diagnostics` is stable,
and leaves future contributors unsure whether a wire format exists. Rejected.

**Treat the textual IR dump or generated LLVM IR as a versioned artifact.**
Neither is consumed outside the tree, and both change with lowering and
optimizer work. Versioning them would freeze internal details and invite
out-of-tree dependencies on an unstable backend. Rejected until a concrete
external consumer exists.

## Revisit triggers

1. The project prepares to tag `1.0.0`, or commits to a post-1.0 compatibility
   promise.
2. An external project imports `pkg/diagnostics` as a library or embeds the
   compiler pipeline.
3. A second backend or an out-of-tree backend/tool consumes Scute IR or native
   object/runtime interfaces.
4. A supported feature requires shipping precompiled runtime objects, an
   incremental-cache format or a stable executable/object ABI.
5. A machine-readable diagnostics contract is published and needs versioning.

## References

- [ADR-0007: native code generation](0007-native-codegen.md)
- [ADR-0010: general chunked allocator](0010-general-allocator.md)
- [ADR-0011: per-function binders for indirect calls](0011-indirect-call-binders.md)
- [ADR-0012: cooperative error channel](0012-cooperative-error-channel.md)
- [Native ABI](../NATIVE.md)
- [Intermediate Representation](../IR.md)
- [Releases and versioning](../RELEASES.md)
- [Stability summary for users](../STABILITY.md)
- [Migration guide](../MIGRATION.md)
- [Conformance](../CONFORMANCE.md)
