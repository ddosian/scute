# ADR-0004: Package layout and dependency direction

- Status: Superseded
- Date: 2026-12-13
- Decision owners: Architect
- Supersedes: —
- Superseded by: ADR-0007

## Context

The project proposal sketched a package layout. Research on frontends and
backends suggested slightly different boundaries (`internal/vm`,
`internal/backend/bytecode`, `ir/verify`). The layout must:

- prevent import cycles as the compiler grows;
- keep the frontend, middle-end, backend and runtime separable;
- allow independently testable stages;
- keep the CLI thin and testable;
- avoid empty placeholder packages and premature interfaces.

## Decision

Adopt the following layout. New packages are created when their phase starts.

```
cmd/scute/            process wiring: args, streams, signals, exit status
internal/cli/         command parsing, help, dispatch, exit codes
internal/compiler/    pipeline driver; the only package knowing all stages
internal/source/      source text, encoding validation, line index, Range
internal/lexer/       tokens, indentation, trivia                  (Phase 1)
internal/ast/         syntax tree over source.Range                (Phase 2)
internal/parser/      recursive-descent + precedence parser        (Phase 2)
internal/semantic/    scopes, symbols, bindings, C3 metadata       (Phase 3)
internal/ir/          typed CFG IR + ir.Verify                      (Phase 4)
internal/optimizer/   deterministic IR pass pipeline               (Phase 8)
internal/codegen/     Backend seam + bytecode backend              (Phase 6)
internal/bytecode/    instruction set + .scbc module format        (Phase 6)
internal/runtime/     object model, VM, builtins, imports          (Phase 5)
internal/version/     build metadata
pkg/diagnostics/      diagnostics values, bags, renderer
tests/integration/    binary-level tests
tests/conformance/    CPython differential harness
```

Dependency direction (a DAG, enforced by review):

```
cmd/scute        -> internal/cli
internal/cli     -> internal/compiler, internal/source, internal/version, pkg/diagnostics
internal/compiler-> lexer, parser, semantic, ir, optimizer, codegen, runtime, source
internal/parser  -> ast, lexer, source, diagnostics
internal/lexer   -> source, diagnostics
internal/ast     -> source
internal/semantic-> ast, source, diagnostics
internal/ir      -> ast? no: IR is standalone; lowering lives in compiler or a
                    dedicated phase package and imports ast, semantic, source, ir
internal/optimizer -> ir
internal/codegen -> ir, bytecode
internal/runtime -> bytecode, diagnostics
pkg/diagnostics  -> standard library only
```

Rules and rationale:

- `internal/source` exists because line indexing and encoding validation are
  needed by every stage and must not live in the lexer. It is the only package
  that turns offsets into positions.
- `internal/bytecode` is separate from `internal/codegen` and
  `internal/runtime` so both can share the instruction set and module format
  without a codegen↔runtime cycle. It contains data and validation, not
  execution policy.
- The backend interface and the bytecode backend live together in
  `internal/codegen`; there is no `internal/backend/` layer until a second real
  backend exists. A directory with one implementation and one interface is
  enough.
- The verifier is `ir.Verify` rather than `internal/ir/verify`: it only reads IR,
  produces no new types, and a separate package would add import noise without a
  boundary.
- Lowering is a named phase in the driver. Its implementation starts in
  `internal/compiler` wiring and moves to its own package only if it outgrows
  the driver; the IR package stays free of AST imports.
- There is no generic `Stage` interface or registry. The driver calls concrete
  functions in order, so the data flow is visible in one file. The only planned
  such interface is `codegen.Backend`.
- The runtime never imports the compiler, AST, lexer, parser or semantic
  packages. It executes bytecode only.
- `pkg/*` never imports `internal/*`.

## Consequences

### Positive

- Cycles are structurally impossible in the intended direction.
- Each stage has a testable API without a framework.
- The runtime can be tested against hand-written bytecode before codegen
  exists.
- Additional backends can be added inside `internal/codegen` without touching
  the frontend.
- The CLI stays a thin, fully testable adapter.

### Negative

- The driver must be edited to add or reorder stages; there is no plugin
  discovery. That is intentional.
- `internal/source` is imported widely; changes to it ripple. Keep it small and
  stable.
- Lowering temporarily lives in the driver package, which can grow; split it if
  it exceeds a reviewable size.
- Package names differ slightly from the research notes; this ADR is the
  authority.

### Follow-ups

- Add a dependency-direction check (for example `go list -deps` assertions) to
  CI once there are enough packages to make the rule worth automating.
- Create `internal/bytecode` before the first backend, not during it.
- Document each new package's ownership in `AGENTS.md` when it is created.

## Alternatives considered

**One `internal/compiler` monolith.** Simplest initially, but destroys
independent testability and makes the runtime depend on frontend types.
Rejected.

**`internal/frontend`, `internal/middle`, `internal/backend` buckets.** Adds a
level of nesting without changing dependencies; Go package names already convey
the role. Rejected until there are multiple backends.

**Generic stage framework with registration and dependencies.** Flexible, but
premature: it hides ordering, complicates testing and enables accidental cycles.
Rejected.

**Put bytecode definitions in `internal/runtime`.** Forces codegen to import the
runtime (or duplicate opcodes) and mixes execution policy with format
definitions. Rejected.

**Put the AST in `internal/parser`.** Prevents other stages from importing the
AST without importing the parser; the AST is a data contract, not a parser
detail. Rejected.

## Revisit triggers

1. A second consumer of the pipeline (LSP, REPL, build server) needs stage
   composition, making a stage abstraction pay for itself.
2. A second real backend lands, justifying an `internal/backend` tree.
3. Lowering outgrows a reviewable file in the driver.
4. `internal/source` changes frequently enough that its wide import becomes a
   stability problem.

## References

- [Architecture](../ARCHITECTURE.md)
- [Compiler pipeline](../COMPILER_PIPELINE.md)
- [Frontend strategies](../research/go-frontend-strategies.md), §6
- [Backend evaluation](../research/backend-evaluation.md)
