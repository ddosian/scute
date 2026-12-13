# Compiler Pipeline

This document defines what each stage of Scute does, what it guarantees to the
next stage, and how failures propagate. It is the contract implementers follow;
[ARCHITECTURE.md](ARCHITECTURE.md) explains why the stages exist.

Every stage is a normal Go package with a concrete API. `internal/compiler` is
the only package that knows the full sequence.

---

## 1. Driver

`compiler.Driver` exposes three entry points that share the same frontend:

```go
Check(ctx, Options) (Result, error)    // source -> semantic diagnostics
Compile(ctx, Options) (Result, error)  // full pipeline -> artifact
Run(ctx, Options, stdout, stderr)      // compile + execute
```

`Options` carries the display filename and the source bytes. `Result` carries
the loaded `*source.File`, the diagnostics collected, and the artifact (when
one exists).

Failure classification:

| Kind | Representation | Meaning |
|------|----------------|---------|
| User error in source | `Result.Diagnostics` with severity error | The program is invalid or unsupported; render it and exit 1 |
| Operational failure | returned `error` | Bad path, cancelled context, I/O failure, internal bug |
| Missing stage | `*compiler.UnimplementedError` | Work not built yet; names the stage and roadmap milestone |

A driver method never returns both a pending `error` and diagnostics that
contradict it. If diagnostics contain errors, compilation stops and the error is
nil. This keeps the CLI's reporting unambiguous.

`UnimplementedError` exists so Scute refuses work instead of pretending. It is
deleted stage by stage as the pipeline is built; it must never be used to skip
parsing errors.

---

## 2. Stage: source

**Package:** `internal/source`

Input: a filesystem path, standard input, or an in-memory byte slice.

Produces: `*source.File` containing immutable source bytes, the original display
name and path, a line-start index, and BOM information.

Responsibilities:

- read bytes and report I/O failures as operational errors;
- strip a leading UTF-8 BOM (CPython accepts it) while remembering that it was
  present;
- build a line index for O(log n) offset→line/column conversion;
- validate encoding: invalid UTF-8 and NUL bytes are errors with spans;
- provide `Range` (byte offsets) and `Span` (resolved positions) conversions.

Guarantees: `Position` never panics and clamps out-of-range offsets; the line
index is valid for the returned text; `Text()` is never mutated.

Does not: tokenize, normalise newlines into tokens, or interpret coding cookies
initially.

Diagnostics: `SRC001` invalid UTF-8, `SRC002` NUL byte.

---

## 3. Stage: lexer

**Package:** `internal/lexer`

Input: `*source.File`.

Produces: a `[]lexer.Token` covering the entire file, including newline,
indent and dedent tokens; comments are retained as trivia with their ranges.

Responsibilities:

- scan UTF-8 identifiers and validate identifier start/continue characters;
- recognize keywords and soft keywords;
- recognize numeric and string literals as tokens without evaluating them
  (integer values are decoded exactly, never through float);
- implement Python line structure: logical lines, comments, blank lines,
  explicit `\` continuation, implicit continuation inside brackets;
- implement indentation: a stack of indent columns, tabsize 8, TabError on
  ambiguous mixing, INDENT/DEDENT at block boundaries, EOF dedenting;
- tokenize f-strings per PEP 701 (3.12) including nested fields and format
  specs;
- emit precise diagnostics for lexical errors.

Guarantees:

- token ranges are ordered and non-overlapping; comments and newlines are
  represented, while insignificant whitespace between tokens is not;
- INDENT and DEDENT are balanced; every logical line ends with NEWLINE or ENDMARKER;
- no infinite loop: every scan step consumes at least one byte;
- max nesting is bounded with an explicit diagnostic.

Does not: build AST nodes, evaluate literals, normalise identifiers, or decide
semantics. `Token.Text` keeps the verbatim source spelling (f-string middle
chunks collapse doubled braces as CPython does); `StringInfo` records the prefix
and quote shape for later decoding. ADR-0005 explains why token ranges remain
source-accurate even where CPython's tokenizer reports virtual positions.

Diagnostics: `LEX` range (unterminated string, invalid escape, malformed
number, bad indentation, unexpected character, line continuation, brackets,
f-string structure, nesting, non-ASCII bytes literals). Encoding declarations
are diagnosed by the source stage as `SRC003`.

Testing: token goldens, CPython `tokenize` differential corpus, error goldens,
`FuzzLexer`.

---

## 4. Stage: parser

**Package:** `internal/parser`, output in `internal/ast` (planned)

Input: the token slice and the source file (for diagnostic spans).

Produces: `*ast.Module`.

Responsibilities:

- recursive-descent statement parsing and precedence-climbing expression
  parsing for the full Python 3.12 grammar;
- assignment/expression disambiguation (`x = y` targets, chained assignment,
  augmented assignment, starred targets, slices, walrus parenthesisation);
- call argument grammar including positional-only `/`, keyword-only `*`,
  `*args`, `**kwargs`;
- decorators, `async` variants, `match` patterns, PEP 695 type parameters,
  f-string parts;
- statement-level error recovery with synchronisation sets and secondary-error
  suppression;
- attach `source.Range` to every node, in source order.

Guarantees:

- any accepted program is a complete, well-formed AST for the supported grammar;
- every node has a range inside the file, and child ranges are ordered;
- on error, at least one primary diagnostic names the unexpected or missing
  token, and recovery does not loop;
- parsing is deterministic and allocation-bounded by input size.

Does not: resolve names, evaluate constants, drop comments silently while
claiming round-trip support, or construct semantic annotations.

Diagnostics: `PAR` range (unexpected token, expected token, invalid target,
invalid pattern, nesting limit, f-string syntax).

Testing: AST dumps per construct, error goldens, corpus parse tests,
`FuzzParser`, recovery quality tests.

---

## 5. Stage: semantic analysis

**Package:** `internal/semantic` (planned)

Input: `*ast.Module`, source file for spans.

Produces: symbol tables, scope tree, per-binding information, per-function
metadata (parameter layout, cell/free variables, generator or coroutine kind,
qualified name), class metadata (bases, keywords, MRO-relevant ordering), and
diagnostics. The AST is annotated in place with binding references by node
identity.

Responsibilities:

- construct module, function, lambda, class and comprehension scopes;
- resolve names per Python rules: local, enclosing function, global, builtin;
  class scope visibility; comprehension scope; walrus binding target scope;
- process `global` and `nonlocal` declarations, including errors for names that
  cannot be declared;
- compute cells and free variables and validate closure formation;
- validate parameters: duplicates, defaults ordering, positional-only and
  keyword-only rules, `*`/`**` placement;
- validate control-flow statements that are statically checkable: `return`,
  `yield`, `await`, `break`, `continue`, `nonlocal`, `del`, assignment targets;
- record class bases, metaclass keywords and `__slots__` without executing them;
- perform static checks it can justify (for example duplicate keyword arguments
  in a call are a runtime error in Python and must not be rejected statically
  unless CPython does).

Guarantees:

- every name occurrence is either resolved or recorded as an intentional runtime
  lookup (module globals and builtins are dynamic by nature);
- symbol tables are deterministic and dumpable;
- no semantic pass rewrites control flow or lowers expressions.

Does not: infer types, fold constants, execute decorators, import modules or
decide MRO at compile time (the runtime owns C3).

Diagnostics: `SEM` range (invalid scope declaration, duplicate parameter,
invalid target, misplaced `await`/`yield`, illegal `return`, MRO metadata
problems).

Testing: golden symbol tables, scoping fixtures compared with CPython, negative
tests for every diagnostic.

---

## 6. Stage: lowering to IR

**Packages:** `internal/ir` (IR types and verifier). The lowering pass will be
implemented in the driver until it outgrows a reviewable size (ADR-0004); it is
not started.

Input: annotated AST and semantic metadata.

Produces: `*ir.Program` — one or more `ir.Function`/`ir.Module` units, each a
typed control-flow graph.

Responsibilities:

- make Python evaluation order explicit, left to right, with single evaluation
  of augmented-assignment targets and subexpressions;
- lower short-circuit boolean operators and chained comparisons without
  evaluating operands twice;
- lower `try`/`except`/`else`/`finally`, `with`, `for`/`else`, `while`/`else`,
  `match`, loops and `break`/`continue` into explicit CFGs and exception
  regions;
- lower function and class creation, defaults, decorators, closures and cells;
- lower comprehensions and generators into functions and suspension protocols;
- attach source ranges to instructions and line entries.

Guarantees:

- every value is typed, with `Dyn` where semantics do not prove more;
- every may-raise operation has an explicit unwind or handler path;
- locals, cells, globals and class namespaces are explicit slots;
- lowering is deterministic and stable across runs.

Does not: optimise, choose bytecode opcodes or allocate machine registers.

Diagnostics: mostly internal invariant panics during development; user-facing
diagnostics come from earlier stages. A lowering failure that is reachable from
valid input is a compiler bug and must be fixed, not reported as a user error.

Testing: golden IR dumps, verifier acceptance, evaluation-order fixtures that
become executable behaviour tests once the runtime exists.

---

## 7. Stage: verifier

**Package:** `internal/ir` verifier (planned)

Input: `*ir.Program`.

Produces: nil or an error describing the first violated invariant with context.

Checks:

- every block ends with exactly one terminator;
- dominance for SSA temporaries; no use before definition;
- type consistency of operands and operation results;
- frame slot consistency (declared, assigned before read where required, cells
  valid);
- exception regions cover valid blocks and preserve unwind paths;
- generator suspension points are balanced;
- source ranges exist on every instruction and terminator;
- program has an entry point and no unreachable required blocks.

The verifier is a compiler-internal gate. It runs in debug builds and in tests
always; the driver runs it before every backend. The optimizer must run it
after every transformation. A verifier failure is a compiler bug.

---

## 8. Stage: optimizer

**Package:** `internal/optimizer` (planned)

Input: verified IR.

Produces: verified IR with identical observable behaviour.

Rules:

- passes are explicit, ordered and deterministic;
- each pass documents which invariants it preserves and what it requires;
- constant folding must implement Python semantics exactly, including
  arbitrary-precision integers, float edge cases and exceptions raised by the
  folded operation;
- no pass may change evaluation order, exception identity, traceback line
  information representing a real source operation, or object identity that
  Python can observe;
- the verifier runs after the pass pipeline;
- optimised and unoptimised execution must agree on the full differential
  corpus.

Initially the optimizer is empty. It exists as a package boundary so passes have
a home, not as a placeholder that claims optimisation.

---

## 9. Stage: code generation

**Package:** `internal/codegen`, artifact definitions in `internal/bytecode`
(planned)

Input: verified IR plus `codegen.Options`.

Produces: an `Artifact` that can be written to disk or executed in process.

Backend contract:

```go
type Backend interface {
    Name() string
    Check(program *ir.Program) error
    Compile(ctx context.Context, program *ir.Program, opts Options) (Artifact, error)
}
```

- receives no AST, no symbol tables, no source file, no filesystem access;
- output is deterministic for identical input and options;
- `Check` performs target-specific legality checks without compiling;
- artifacts expose kind, required runtime ABI, manifest (imports/exports/entry
  point) and a writer;
- module writing is atomic and owned by the driver.

First backend: Scute bytecode. Encodes instructions, constant pool, code
objects, exception tables and debug line tables into a versioned `.scbc`
module. The loader validates magic, version, ABI and structure; corruption is a
diagnostic, never a panic.

Not implemented: C, LLVM, WebAssembly and native backends. The interface exists
so they can be added without frontend changes (ADR-0001).

Testing: disassembly goldens, deterministic byte comparison, round-trip and
corruption tests, and IR→execute equivalence.

---

## 10. Stage: runtime execution

**Package:** `internal/runtime` (planned)

Input: a loaded module (bytecode), program arguments and standard streams.

Produces: program behaviour — stdout/stderr, exit status, and Python-visible
results.

Responsibilities (contract level; details in ADR-0003 and
[runtime research](research/runtime-design.md)):

- object model, type objects, protocols and descriptors;
- frames, calls, argument binding, closures and generators;
- exceptions as values with chaining, `finally` and exception groups;
- import machinery and builtins;
- finalizer queue drained at safepoints so `__del__` runs between bytecodes;
- uncaught exceptions render a Python-style traceback and exit 1;
- no Go panic escapes for a Python-level failure.

The runtime never parses source and never depends on the compiler packages.

---

## 11. Diagnostics flow

```
stage -> diagnostics.Bag -> Result.Diagnostics -> CLI renderer -> stderr
```

- Each package owns a code prefix and documents its codes beside the constants.
- Spans are byte ranges until rendering; the renderer needs the same
  `source.File` the stage used.
- Rendering is stable: header (`error[CODE]: message`), location line
  (` --> file:line:col`), source excerpt with carets, notes.
- Ordering is by start offset, then severity, then message. Deterministic.
- The collector caps diagnostics; the cap itself produces a note.
- Warnings never stop compilation. Errors do, after the producing stage finishes
  its recovery attempt.
- Exit status: diagnostics with errors or an operational error → 1; invalid
  usage → 2; success → 0. Missing stages are operational failures with a
  roadmap reference.

---

## 12. CLI contract

```
scute check FILE     frontend diagnostics only; exit 0 when clean
scute compile FILE   full pipeline; planned to write FILE's artifact
scute run FILE       compile and execute; program streams pass through
```

- `FILE` may be `-` to read standard input, displayed as `<stdin>`.
- `check` succeeds silently on a clean file. Today a lexically valid file fails
  with `the parse stage is not implemented yet (ROADMAP.md Phase 2 - Parsing)`;
  lexical errors are reported as `LEX` diagnostics and exit 1 without a
  missing-stage message.
- `compile` and `run` have no output path flag yet; adding `-o` requires an ADR
  update only if the artifact naming policy changes.
- Program exit status for `run` will be the program's status, except for
  compiler failures which use the compiler's statuses. This distinction is
  documented when `run` becomes functional.
- Help text is part of the interface and is covered by tests.

---

## 13. Determinism

Requirements that every stage must satisfy:

- no dependence on Go map iteration order in output, diagnostics or artifacts;
- no timestamps, absolute paths, environment details or random values in
  artifacts (build metadata in the CLI is separate and not part of artifacts);
- stable ordering for diagnostics, tokens, IR blocks, passes and serialized
  tables;
- identical inputs and options produce byte-identical artifacts.

Determinism is tested directly (compile twice, compare bytes) and indirectly by
golden tests.

---

## 14. Incremental compilation (future)

Planned, not implemented:

- each module artifact carries a content hash and its import manifest;
- the driver caches artifacts by source hash + compiler version + options;
- invalidated modules are recompiled in dependency order;
- parallel compilation of independent modules is allowed because compilation
  units share no mutable state.

These requirements constrain the artifact format from v1; they do not affect the
frontend.

---

## 15. Stage status

| Stage | Package | State |
|-------|---------|-------|
| source | `internal/source` | Implemented, tested |
| diagnostics | `pkg/diagnostics` | Implemented, tested |
| lexer | `internal/lexer` | Implemented, tested (unit, golden, CPython differential, fuzz) |
| AST | `internal/ast` | Implemented, tested (node model, Walk, Print) |
| parser | `internal/parser` | Not started |
| semantic | `internal/semantic` | Not started |
| IR + verifier | `internal/ir` | Not started |
| optimizer | `internal/optimizer` | Not started |
| codegen | `internal/codegen` | Not started |
| bytecode format | `internal/bytecode` | Not started |
| runtime | `internal/runtime` | Not started |
| driver | `internal/compiler` | Source validation and lexing; reports the missing parser |
| CLI | `internal/cli` | Implemented, tested |
