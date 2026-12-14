# Stability

**Scute is pre-1.0 and has published no tagged releases yet.** This page is the
user-facing summary of what you can rely on between versions and what is an
internal implementation detail. The binding decision is
[ADR-0013](decisions/0013-stability-policy.md); versioning mechanics are in
[RELEASES.md](RELEASES.md) and the practical adoption guide is
[MIGRATION.md](MIGRATION.md).

---

## What is part of the user-facing contract

- **CLI and exit codes.** `scute check`, `scute build`, `scute compile`,
  `scute run`, `scute version` and `scute help`, `-` for stdin, documented
  output paths and the exit-status contract (0 success, 1
  compilation/runtime/operational failure, 2 invalid usage). See
  [README.md](../README.md) for the current usage.
- **Python source behaviour for the documented subset.** Behaviour for the
  Python 3.12 subset in [LANGUAGE_SUPPORT.md](LANGUAGE_SUPPORT.md) is measured
  against CPython 3.12 by the differential harness described in
  [CONFORMANCE.md](CONFORMANCE.md). Current evidence is the Phase 9 report
  in [PHASE9_REPORT.md](PHASE9_REPORT.md): 77/77 differential fixtures pass with
  no skips, and the 50-program corpus has 46 exact CPython matches, 4 documented
  boundaries and 0 defects on the recorded host/toolchain. That is a measured
  property of those suites on the tested platform, not a compatibility
  percentage or a promise for every Python program.
- **Documented divergences and standard library.** Deliberate differences are
  listed in [COMPATIBILITY.md](COMPATIBILITY.md); the pinned standard-library
  subset and its policy are in [STDLIB.md](STDLIB.md). Everything outside the
  documented surface fails explicitly with a diagnostic instead of silently
  falling back to another interpreter or the host Python installation.
- **Diagnostics.** Compiler diagnostics carry a code family
  (`SRC`/`LEX`/`PAR`/`SEM`/`IMP`), a source span and a rendered message;
  unsupported backend constructs report `native: ... not supported yet` before
  `clang` runs.
- **Standalone executables.** A compiled program produced on a validated target
  does not need Scute, CPython or a runtime library at execution time. The
  target matrix and validation status are in [NATIVE.md](NATIVE.md) and
  [RELEASES.md](RELEASES.md). `build`/`compile --target OS/ARCH` can
  cross-compile all six targets when clang and LLVM lld are available. The CI
  test matrix covers all six supported host targets, and the release workflow
  smoke-tests every release artifact on its matching native runner before
  publishing; no tagged release has been published yet.

## What may change without notice

These are internal and carry **no compatibility promise** across commits or
releases:

- all Go packages under `internal/` — source, lexer, AST, parser, semantic, IR,
  optimizer, compiler, native backend, embedded stdlib and CLI;
- `pkg/diagnostics` as an importable Go API before `1.0.0` (diagnostic codes
  and rendering are user-facing; the exported Go types are not yet frozen);
- the tagged 64-bit value layout, tag bits and boxed-kind IDs;
- runtime helper signatures (`scute_rt_*`, emitted `scute_c_*`, `scute_raise`,
  the cooperative pending-exception slot) and generated symbol names;
- the generated function calling convention and private argument layout;
- internal runtime object word layouts (types, class dictionaries, MROs,
  exception instances, frames, cells, generators, coroutines, containers);
- entry-point and syscall conventions and linker flags per target;
- the emitted textual LLVM IR and Scute's textual IR dump format;
- `internal/ir` as a cross-version or external contract: verified IR is the
  internal contract between the frontend/optimizer and backends in this tree,
  not a published file format.

There is also no stable external binary ABI, no CPython C-extension ABI, no
bytecode or `.scbc` format, no portable artifact between platforms or compiler
versions, and no promise of byte-identical executables across toolchains.

## Versioning and change policy

Scute uses Semantic Versioning with the pre-1.0 caveat from
[RELEASES.md](RELEASES.md):

- before `1.0.0`, incompatible user-facing changes may land in a `0.MINOR`
  release; `0.MINOR.PATCH` is for fixes;
- user-visible changes are recorded in [CHANGELOG.md](../CHANGELOG.md);
- no release promises a fixed Python compatibility level — conformance is
  measured per commit and reported honestly, with skips not counted as passes;
- pre-1.0 releases do not promise a deprecation window for user-facing changes,
  and internal interfaces are never deprecated — they may change or be removed
  in any release;
- architectural changes to the value model, calling convention, error contract
  or IR shape still require an Architecture Decision Record in
  [docs/decisions/](decisions/).

## Will this be revisited?

Yes. This policy exists to keep Scute honest while the runtime and language
surface are still growing. It is revisited before a `1.0.0` tag or when a real
external consumer appears (for example an embedder, library use of
`pkg/diagnostics`, a second backend or a machine-readable diagnostics schema).
See [ADR-0013](decisions/0013-stability-policy.md) for the full decision and its
revisit triggers.
