# ADR-0002: Source spans and AST shape

- Status: Accepted
- Date: 2026-12-13
- Decision owners: Architect, Lexer/Parser Engineer
- Supersedes: —
- Superseded by: —

## Context

Every diagnostic and traceback needs an accurate source location. Two designs
are common:

1. store line/column pairs on every token and AST node (CPython's approach);
2. store byte offsets and derive line/column from the source file on demand.

Scute also needs an AST representation that makes invalid shapes hard to build,
keeps nodes small (the parser allocates a lot), and supports deterministic
dumps and traversal without per-node boilerplate.

## Decision

**Byte ranges in tokens and AST; positions at diagnostic time.**

- `source.Range` is a half-open byte range `{Start, End int}` into
  `source.File.Text()`.
- Tokens, AST nodes, IR instructions and bytecode debug entries carry
  `source.Range`.
- `File.Position(offset)` maps an offset to a one-based line and rune-based
  column with a binary search over the line index. `File.DiagnosticSpan(range)`
  produces a `diagnostics.Span` for rendering.
- Only `pkg/diagnostics` and the CLI deal with display positions. The lexer,
  parser, semantic analysis, IR and backend never do.
- Out-of-range offsets are clamped, so buggy ranges cannot panic the renderer.

**AST shape.**

- Interface hierarchy (`Node`, `Expr`, `Stmt`, …) with an embedded `Base` value
  carrying `source.Range`. Nodes travel as pointers.
- Async variants are folded into a boolean on `FunctionDef`, `For` and `With`
  instead of duplicating node types. Documented as an internal divergence from
  CPython's AST.
- Constant nodes carry an explicit constant kind plus a value, so `True` and
  `1` are distinguishable. Integer constants are `*big.Int`, never `float64`
  and never strings parsed later.
- Traversal is a single pre-order `ast.Walk` with pruning implemented by type
  switch. No `Accept` methods on nodes.
- `ast.Print` is a stable, position-free-by-default dump used for golden tests
  and debugging.
- No unparser: source text, parentheses and comments are not recoverable from
  the AST. Formatting, if ever added, consumes tokens and trivia.
- The AST package never imports the parser, the lexer or diagnostics.

## Consequences

### Positive

- Nodes are small (two machine words for the range), which matters because the
  parser allocates one per syntax element.
- Diagnostics cannot drift from the syntax tree: there is a single source of
  truth for offsets.
- Ranges copy cheaply into IR and bytecode debug tables.
- Illegal node shapes are unrepresentable; adding a node is a new type plus one
  `Walk` case.
- The AST has no dependency on the rendering layer, so it can be constructed
  and tested in isolation.

### Negative

- Any stage that reports a diagnostic needs the `source.File` to resolve
  positions. This is explicit, but it must be threaded through APIs.
- Column counts are Unicode code points, matching Python, so offset→column
  conversion cannot be a simple subtraction.
- The lexer must maintain byte-accurate ranges for every token, including
  multi-byte UTF-8 and f-string fragments.
- Folding async variants means code that conceptually distinguishes
  `AsyncFunctionDef` must check the flag. One representation is simpler overall.

### Follow-ups

- Emit line tables from IR ranges when codegen lands, so tracebacks and
  disassembly share the same locations.
- Add an exhaustive-node test that walks a table of zero values for every
  concrete AST type and fails if `Walk` handles none of them.
- Document the async folding in `internal/ast/doc.go` when the package is
  created.

## Alternatives considered

**Line/column pairs on every node.** Eliminates the `File` dependency, but
costs 24+ bytes per node, must be kept consistent by every transformation and
duplicates CPython's line bookkeeping. Rejected for size and drift risk.

**Enum-tagged struct with a union of fields.** Removes interface type switches
and can make `Walk` a table, but inflates every node to the size of the largest
variant, makes illegal states constructible, and taxes every downstream pass.
It becomes attractive only if benchmarking shows type switches dominating.

**One giant union struct.** Same problems as the tagged struct, worse.

**Positions only, no offsets.** Loses cheap ordering and slicing of spans;
offsets are also what the lexer naturally produces.

## Revisit triggers

1. Profiling shows offset→position conversion is a measurable hotspot (very
   unlikely; conversion happens only on diagnostics).
2. A second consumer (LSP, formatter) needs positions on every node and cannot
   afford a file lookup — add a derived position index rather than changing
   the AST.
3. The AST representation itself becomes a bottleneck for parser throughput in
   a measured benchmark.

## References

- [Frontend strategies](../research/go-frontend-strategies.md), §4 AST
  representation
- [Architecture](../ARCHITECTURE.md), §5 AST architecture
- [Compiler pipeline](../COMPILER_PIPELINE.md), §4 parser
