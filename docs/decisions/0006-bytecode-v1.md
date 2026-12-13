# ADR-0006: Bytecode v1 contract and backend seam

- Status: Superseded
- Date: 2026-12-13
- Decision owners: Architect, Code Generation Engineer
- Supersedes: —
- Superseded by: ADR-0007

## Context

ADR-0001 chose a custom stack-based bytecode VM fed by typed IR. Phase 5 built
the object model and a bootstrap executor over verified IR. Phase 6 must turn
that into a real artifact pipeline: a stable instruction encoding, a versioned
module format, a backend seam, a VM that executes the artifact, and CLI support
for writing and running `.scbc` files.

The format must be deterministic, reject corruption, keep the frontend out of
the artifact, and leave room for later instruction selection and optimisation
without changing the frontend or the runtime object model.

## Decision

1. `internal/bytecode` owns the v1 format and instruction set. It does not import
   `internal/ir`. `internal/codegen` imports verified IR and bytecode;
   `internal/vm` imports bytecode and runtime. `internal/runtime` never imports
   the frontend or codegen.
2. The VM is stack-based. IR instructions are selected as operand pushes, one
   opcode, and `STORE_VALUE` spills for results. Temporary values are stored in a
   per-frame value area so control-flow joins are stack-depth independent.
3. The artifact starts with the `SCBC` magic, a format version and a runtime ABI.
   It contains a module name, base filename, entry index and code objects with
   slots, parameters, blocks, exception regions and instruction metadata.
   Encoding is explicit little-endian binary, not reflection or JSON.
4. `internal/codegen.Backend` is the seam:

   ```go
   type Backend interface {
       Name() string
       Check(*ir.Program) error
       Compile(context.Context, *ir.Program, Options) (Artifact, error)
   }
   ```

   `Bytecode` is the first implementation. `Artifact` carries both bytes and the
   in-memory module so `scute run` does not decode its own output.
5. `scute compile` writes artifacts atomically; `scute run` executes source or an
   artifact. The driver exposes `RunArtifact` for decoded modules.
6. `internal/irvm` remains as the Phase 5 IR reference executor for conformance
   tests. The production path is codegen plus `internal/vm`.
7. v1 performs direct instruction selection. There is no optimizer, register
   allocator or superinstruction; every temporary is spilled. This is a
   correctness-first baseline, not a performance claim.

## Consequences

### Positive

- The artifact is executable, versioned, deterministic and testable
  independently of the frontend.
- The backend seam is concrete and can be exercised by a future second backend.
- The runtime and VM stay free of parser, AST and lowering dependencies.
- Every fixture runs through both the IR reference executor and the bytecode VM,
  making semantic drift visible immediately.

### Negative

- Stack spilling and boxed values make the baseline interpreter slow.
- The format carries IR-shaped metadata (value IDs, slots, patterns) and may
  change as instruction selection improves.
- Two executors exist during Phase 6; `irvm` is test infrastructure, not a
  second product.

### Follow-ups

- Add a line table and frame-level traceback metadata.
- Freeze the format for external tooling only after the instruction set settles.
- Add a second test-only backend stub to prove the seam.
- Add multi-module linking and an import manifest.
- Replace the goroutine-backed generator protocol with frame state machines.
- Add bytecode golden files for a representative corpus.

## Alternatives considered

**Serialize IR directly.** Rejected: it would make the artifact the IR and the
"VM" a deserializer, violating ADR-0001's separation and the project's
no-fake-implementations rule.

**Register/SSA bytecode.** Rejected for v1: more instruction selection and
allocation work before semantics are proven; the stack design is simpler to
verify and debug.

**JSON or gob encoding.** Rejected: not stable, not deterministic across Go
versions, and not a real module format.

**Decode artifacts back into IR and run `irvm`.** Rejected as a placeholder: it
would not exercise a bytecode execution engine.

## Revisit triggers

1. A second backend needs a richer artifact contract.
2. Profiling shows dispatch/spilling dominates and a register allocation pass
   has a measured win.
3. Debugging requires a line table or standalone packaging.
4. Multi-module linking requires an import manifest and symbol table.

## References

- [ADR-0001](0001-compilation-target.md)
- [Bytecode format](../BYTECODE.md)
- [Compiler pipeline](../COMPILER_PIPELINE.md)
- [Architecture](../ARCHITECTURE.md)
