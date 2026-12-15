# Compiler Pipeline

This document defines what each stage of Scute does, what it guarantees to the
next stage, and how failures propagate. It is the contract implementers follow;
[ARCHITECTURE.md](ARCHITECTURE.md) explains why the stages exist.

Every stage is a normal Go package with a concrete API. `internal/compiler` is
the only package that knows the full sequence.

---

## 1. Driver

`compiler.Driver` exposes four entry points that share the same frontend:

```go
Check(ctx, Options) (Result, error)           // source -> semantic diagnostics
Compile(ctx, Options) (Result, error)         // frontend + lowering -> verified IR
Build(ctx, Options, output) (Result, error)   // verified IR -> native executable
Run(ctx, Options, stdin, stdout, stderr)      // build temporary executable + execute
```

`Options` carries the display filename and the source bytes. `Result` carries
the loaded `*source.File`, the parsed AST, semantic info, verified IR, the
diagnostics collected, the executable path and the program exit status. `scute
build` and `scute compile` map onto `Build`; `scute run` maps onto `Run`.

Failure classification:

| Kind | Representation | Meaning |
|------|----------------|---------|
| User error in source | `Result.Diagnostics` with severity error | The program is invalid; render it and exit 1 |
| Unsupported construct | returned `error` matching `compiler.IsUnsupported` | The native backend does not implement it; report the backend error and exit 1 |
| Operational failure | returned `error` | Bad path, cancelled context, I/O failure, missing or failing `clang`, internal bug |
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

**Package:** `internal/parser`, output in `internal/ast`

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

Diagnostics: `PAR` range (`PAR001` unexpected token, `PAR002` expected token,
`PAR003` invalid target, `PAR004` invalid pattern, `PAR005` nesting limit,
`PAR006` f-string syntax, `PAR007` parameter list, `PAR008` invalid numeric
literal).

Testing: AST dumps per construct, error goldens, corpus parse tests,
`FuzzParser`, recovery quality tests.

---

## 5. Stage: semantic analysis

**Package:** `internal/semantic`

Input: `*ast.Module`, source file for spans.

Produces: a [symbol table and scope tree](../internal/semantic), per-binding
information, per-function metadata (parameter layout, defaults/annotations,
cell/free variables, generator or coroutine kind, qualified name), class
metadata (bases, keywords, metaclass expression, slots, `__set_name__`
candidates, static C3 MRO), PEP 695 annotation scopes, and diagnostics. Name
occurrences are mapped to their resolution by node identity.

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
make the final MRO decision. It computes static C3 metadata only for hierarchies
whose bases are all classes declared in the module (or `object`); everything
else is deferred to the runtime.

Diagnostics: `SEM` range. `SEM001` duplicate parameter, `SEM002` return
outside function, `SEM003`/`SEM004` break/continue outside loop, `SEM005`
await outside async, `SEM006` yield outside function, `SEM007` yield in
comprehension, `SEM008` yield-from in async, `SEM009` return value in async
generator, `SEM010`/`SEM011` nonlocal placement/binding, `SEM012`-`SEM019`
global/nonlocal declaration rules, `SEM020` import star placement, `SEM021`
duplicate type parameter, `SEM022` duplicate keyword, `SEM023`-`SEM024`
walrus placement, `SEM025`-`SEM027` async placement, `SEM028`/`SEM029` pattern
captures, `SEM030`-`SEM032` MRO/base errors, `SEM033` walrus rebinding a
comprehension variable, `SEM034`-`SEM037` PEP 695 annotation-scope and type
parameter restrictions.

Testing: golden symbol tables, negative tests for every code, CPython
differential accept/reject and C3 comparisons, and a parse-and-analyse pass over
the CPython 3.12 standard library.

---

## 6. Stage: lowering to IR

**Packages:** `internal/ir` (IR types, dumper and verifier) and
`internal/compiler` (lowering, ADR-0004). Implemented.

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

Does not: optimise, choose LLVM constructs or allocate backend registers.

Diagnostics: mostly internal invariant panics during development; user-facing
diagnostics come from earlier stages. A lowering failure that is reachable from
valid input is a compiler bug and must be fixed, not reported as a user error.

Testing: golden IR dumps, verifier acceptance and negative tests,
evaluation-order assertions, and a lowering-and-verification pass over the
CPython 3.12 standard library. Full `docs/IR.md` documents every opcode and
invariant. Executable side-effect fixtures arrive with the runtime.

---

## 7. Stage: verifier

**Package:** `internal/ir` verifier. Implemented.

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

## 9. Stage: native code generation

**Package:** `internal/native`. The backend emits textual LLVM IR. The runtime is
a hand-written assembly file per target under `internal/native/runtime/`
(`darwin_arm64.s`, `darwin_amd64.s`, `linux_arm64.s`, `linux_amd64.s`,
`windows_amd64.s`, `windows_arm64.s`). Cross-link metadata lives under
`internal/native/support/`.

The former bytecode path (`internal/bytecode`, the bytecode implementation in
`internal/codegen`, `internal/vm`, `internal/irvm` and the Go `internal/runtime`)
has been deleted, and the interim C prototype files have been removed. Bytecode is
not a compiler stage and not a product artifact.

Input: verified IR plus `native.Options` (output path, optional `clang` path,
optional target `GOOS`/`GOARCH`; empty target means host).

Produces: a native executable for the selected target. `native.Compile` writes a
temporary build directory containing the generated `module.ll` and the selected
runtime assembly (`runtime.s`), plus cross-link support files when the target
differs from the host, then invokes `clang`:

```text
clang -O2 -nostdlib -w [-target TRIPLE -fuse-ld=lld] -o OUTPUT module.ll runtime.s [link flags]
```

Host link flags:

- macOS: `-Wl,-e,_start -lSystem`;
- Linux: `-Wl,-e,_start`;
- Windows: `-Wl,/entry:scute_start -Wl,/subsystem:console -Wl,kernel32.lib`.

Cross-target link flags additionally pass `-target` for the target triple and
`-fuse-ld=lld`, plus target support assets:

- Darwin cross: `-L<build-dir> -lSystem` with an embedded `libSystem.tbd` stub
  (no macOS SDK needed);
- Windows cross: `-Wl,-libpath:<build-dir> -Wl,kernel32.lib` with an embedded
  minimal `kernel32` import library for amd64 or arm64 (no Windows SDK needed);
- Linux cross: the same `-Wl,-e,_start` entry flag with lld producing ELF.

Supported targets are `darwin/arm64`, `darwin/amd64`, `linux/arm64`,
`linux/amd64`, `windows/amd64` and `windows/arm64` (ADR-0014). Cross builds
require clang with all LLVM targets and `ld.lld`, `ld64.lld` and `lld-link` on
`PATH`. On macOS, `libSystem` is linked only for the dynamic loader; generated
code and the runtime do not call libc. The resulting executable is made mode
`0755`. `native.Artifact` carries the executable path and, for `scute run`, the
temporary directory to remove.

Contract:

- receives no AST, symbol tables or source file; the driver owns paths and
  process execution;
- the generated LLVM IR is deterministic for identical input and options;
- unsupported IR operations, literals, parameter kinds, cells/free variables,
  starred displays, keyword call arguments and other unimplemented constructs
  return an explicit `native: ... not supported yet` error before `clang` runs;
- `clang` is `SCUTE_CLANG` when set, otherwise `clang` from `PATH`; its stdout
  and stderr are captured and returned with the failure;
- output is written directly to the requested path. Atomic publication is a
  follow-up, not a current guarantee;
- native executables are platform- and toolchain-specific and have no artifact
  compatibility promise;
- the runtime and linker flags are selected by the requested target
  (`GOOS`/`GOARCH`), defaulting to the host; an unknown target or missing runtime
  is an explicit operational error;
- Windows targets append `.exe` to an output path that lacks it; CLI default
  output paths follow the target OS.

Instruction selection is direct: each supported verified IR operation becomes
LLVM IR plus calls into the assembly runtime. The backend compiles the textual
IR with `clang -O2`; because optimisation and instruction selection can lower
aggregate zeroing/copies and string scans to standard-libc symbols even under
`-nostdlib`, every module embeds small freestanding `memset`, `memcpy`,
`memmove`, `memcmp`, `bcmp`, `bzero`, `__bzero` and `strlen` definitions using
volatile byte accesses. This keeps generated executables free of libc calls on
all six targets, including cross-links with no target sysroot.

Scalar operations emit guarded inline fast paths before calling the generic
helpers: int/bool add/subtract/multiply, ordering/equality comparisons and
truthiness execute inline when both operands (or the operand) carry a small-int
tag, with overflow and every other type falling back to the exact dynamic
helper. The contract is specified in [NATIVE.md](NATIVE.md).

### Implemented native subset

The bootstrap native backend supports, on macOS/arm64:

- module-level code;
- integer, float, boolean, string, `None`, list, tuple, dict, set and `range`
  values;
- `print` with positional arguments;
- f-strings, string concatenation/repetition, comparison and substring
  membership;
- `str`/`repr`/`bool`/`int`/`float` conversions;
- `list`/`tuple`/`sorted`/`sum`/`min`/`max`/`enumerate`/`zip`/`reversed`/
  `abs`/`all`/`any` builtins;
- direct built-in methods on lists, dicts, sets and strings, and user-defined
  bound methods;
- arithmetic, comparisons and big-integer add/sub/mul with exact printing,
  including container equality, membership and set operators;
- `len` for `str`, `list`, `tuple`, `dict`, `set` and `range`;
- assignment, including list item assignment and dict assignment/deletion;
- `if` and `while`;
- `for` over list, tuple, dict, set, `range` and `str`, with `break`, `continue`
  and loop `else`;
- list, dict and set comprehensions;
- slicing, unpacking and sequence/structure displays;
- user-defined functions with positional, keyword, default, keyword-only,
  `*args` and `**kwargs` parameters, `return` and recursion;
- closures, cells, indirect calls and function decorators;
- class and instance namespaces, `__init__`, attribute access, bound methods and
  one-argument `type()`;
- descriptors, `property`, `__set_name__`, attribute hooks and `__slots__`;
- multiple/diamond inheritance, C3 MRO, `__mro__` and `super()`;
- built-in type objects, `isinstance`/`issubclass`, `getattr`/`setattr`/
  `delattr`, `vars`/`dir`/`__dict__` and `__getattribute__`;
- rich comparisons, reflected/in-place operator hooks and `NotImplemented`;
- basic generators (`yield`, `next`, `for` and single-pass exhaustion);
- exception values with `raise`/`raise ... from`, uncaught reporting,
  catchable lookup/arithmetic/unpack/iteration failures and minimal
  `try`/`except`/`finally`;
- `with` / synchronous context managers;
- local absolute modules, packages and relative imports;
- the pinned `sys`/`math`/`os`/`time`/`builtins` standard-library subset;
- f-string `.[0-9]f` fixed-point format specs;
- big-integer arithmetic, bitwise, shifts, power, floor-div/mod, comparisons,
  conversions and exact mixed numeric semantics.

Everything else — metaclasses and class hooks, full `try`/`except`/`else`
review and user exception classes, traceback frames, implicit exception context
and groups, `yield from`, `send`/`throw`/`close`, generator expressions, the
standard library outside the documented subset, `match`, async,
`int(s, base)`/`hex`/`oct`/`bin`, unary operator dunders, some float-power/repr
ulp edges, star-expanded call arguments and unsupported built-in method forms —
is unsupported. The backend returns an explicit error naming the construct.
There is no fallback to a bytecode VM.

Testing: deterministic LLVM IR emission, rejection of unsupported IR, native
execution of the supported subset, integration tests for `build`/`compile`/`run`
and `check`, and conformance fixtures that skip unsupported programs with the
backend error.

---

## 10. Stage: native runtime execution

**Package:** the per-target assembly runtime under `internal/native/runtime/`,
assembled and linked into each executable. macOS/arm64 and macOS/amd64,
Linux/arm64/amd64 and Windows/amd64/arm64 are executed natively by the CI test
matrix.

Input: a native executable, program arguments and standard streams.

Produces: program behaviour — stdout/stderr, exit status, and Python-visible
results.

Responsibilities:

- the 64-bit tagged value model (integer, boolean, `None`, string);
- runtime-owned storage; allocation and reclamation are not implemented yet;
- runtime routines for truthiness, unary/binary operations, comparison, printing
  and error reporting (`scute_rt_*` declarations in the generated IR);
- process entry (`_start` on macOS/Linux, `scute_start` on Windows) and exit
  through the platform path;
- raw syscalls: `write` for stdout/stderr, `exit` for status, later
  `mmap`/`munmap` for allocation.

Error handling is deliberately bootstrap-level:

- runtime errors (division by zero, integer overflow, unsupported type, missing
  global) call `scute_rt_error`, which writes a short message to stderr and exits
  with a non-zero status;
- there are no exception values, `try`/`except`, traceback frames or
  source-line metadata yet;
- the runtime never parses Python source and has no bytecode input.

The former Go `internal/runtime` object model and the `internal/vm`/`internal/irvm`
executors have been deleted. There is no C runtime.

Deliberate divergences (64-bit integers, UTF-8 byte strings, no memory
reclamation, no exceptions, limited builtins) are recorded in
[COMPATIBILITY.md](COMPATIBILITY.md).

Testing: runtime coverage through source-driven native execution tests, CPython
differentials over the supported subset, error-path and exit-status tests, and
toolchain-failure tests.



---

## 11. Diagnostics flow

```
stage -> diagnostics.Bag -> Result.Diagnostics -> CLI renderer -> stderr
                                             \-> RenderJSON (--json) -> stderr
```

- Each package owns a code prefix and documents its codes beside the constants.
- Spans are byte ranges until rendering; the renderer needs the same
  `source.File` the stage used.
- Rendering is stable: header (`error[CODE]: message`), location line
  (` --> file:line:col`), source excerpt with carets, attached notes
  (`= note: ...`).
- Ordering is by start offset, then severity, then message. Deterministic.
- Notes are attached as `SeverityNote` diagnostics or `Diagnostic.Notes`;
  duplicate parameters/keywords point at the earlier definition, and unresolved
  `nonlocal` / missing module-export errors attach deterministic edit-distance
  "did you mean" suggestions. Suggestions never change codes, messages or exit
  status and are omitted when no candidate is close enough.
- `--json` on `check`/`build`/`compile`/`run` writes a deterministic
  `scute.diagnostics` version-1 envelope to stderr: `schema`, `version` and a
  sorted `diagnostics` array with file, severity, code, message, byte/line/column
  range (`null` if no valid span) and a `notes` array. Successful commands still
  emit an envelope with an empty `diagnostics` array; stdout stays reserved for
  program output and compiled artifacts.
- The collector caps diagnostics; the cap itself produces a note.
- Warnings never stop compilation. Errors do, after the producing stage finishes
  its recovery attempt.
- Unsupported native constructs are returned as explicit backend errors, not
  source diagnostics; they are reported as `scute: <command>: native: ...` and
  exit 1.
- External toolchain failures are operational failures, not diagnostics. The
  CLI reports the command, the tool exit status and captured output; it never
  pretends a missing `clang` is a source error.
- Exit status: diagnostics with errors or an operational error → 1; invalid
  usage → 2; success → 0. Missing stages are operational failures with a
  roadmap reference.

---

## 12. CLI contract

Implemented commands for the native backend:

```
scute check FILE [--json]                               frontend diagnostics only; no toolchain needed
scute build FILE [-o PATH] [--target OS/ARCH] [--json]  full pipeline; writes a target executable
scute compile FILE [-o PATH] [--target OS/ARCH] [--json] alias for build
scute run FILE [--json]                                 build a temporary host executable and run it
```

- `--json` may appear before or after `FILE`; `build`/`compile` also accept
  `--json=true|false`. JSON diagnostics go to stderr so `run` program output on
  stdout is unchanged.

- `build` compiles the entry module, links the assembly runtime and writes the
  executable. The default output is `FILE` without the `.py` suffix, or
  `FILE.out` when the name has no `.py` suffix. Windows targets get a `.exe`
  suffix if the output path does not already have one.
- `--target OS/ARCH` selects the executable target
  (`darwin/arm64`, `darwin/amd64`, `linux/arm64`, `linux/amd64`,
  `windows/amd64`, `windows/arm64`); the default is the host. Unknown targets
  are usage errors listing the supported spellings.
- `compile` is an alias for `build`: same pipeline, same output rules, native
  executable only.
- `FILE` may be `-` to read standard input, displayed as `<stdin>`. `build` and
  `compile` require `-o` when the input is standard input.
- `check` succeeds silently on a program with no source, lexical, parse or
  semantic errors. Failures are `SRC`/`LEX`/`PAR`/`SEM` diagnostics and exit 1.
  `check` never discovers or invokes `clang`.
- `build`, `compile` and `run` use `SCUTE_CLANG` when set, otherwise `clang` from
  `PATH`. Cross-target `build`/`compile` also require the LLVM lld linkers
  (`ld.lld`, `ld64.lld`, `lld-link`) on `PATH`. A missing or failing toolchain is
  an operational error with captured output, never a missing-stage message.
- `build` and `compile` write the executable directly to the output path and set
  mode `0755`. Output is not published through a temporary rename yet; atomic
  publication is a follow-up.
- `run` builds a host executable into a temporary directory, executes it,
  forwards stdin/stdout/stderr, propagates the program's exit status, and
  removes the temporary files. Compiler and toolchain failures use status 1.
  `run` does not accept `--target`; its Go API rejects non-host targets.
- `run` accepts Python source only. There is no bytecode input mode and no
  `.scbc` artifact.
- The bootstrap backend compiles a single module. Imports are unsupported and
  produce an explicit backend error.
- Unsupported constructs are reported as `scute: <command>: native: ...` errors,
  not as source diagnostics, and exit 1.
- Program arguments are not yet forwarded to `run`.
- Help text is part of the interface and is covered by tests.

---

## 13. Determinism

Requirements that every stage must satisfy:

- no dependence on Go map iteration order in output, diagnostics or generated
  LLVM IR;
- no timestamps, absolute paths, environment details or random values in
  generated LLVM IR or diagnostics (build metadata in the CLI is separate);
- stable ordering for diagnostics, tokens, IR blocks, passes and generated
  symbols;
- identical inputs and options produce identical LLVM IR text.

The native executable is produced by `clang` and the platform linker, which may
embed toolchain- and platform-specific metadata. Byte-identical executables are
not promised. Determinism is tested on the LLVM IR (build twice, compare text)
and on observable program behaviour, not on executable bytes.

---

## 14. Incremental compilation (future)

Planned, not implemented:

- each compiled unit carries a content hash and its import manifest;
- the driver caches native objects or executables by source hash, compiler
  version, target and toolchain version;
- invalidated units are recompiled in dependency order;
- parallel compilation of independent units is allowed because compilation
  units share no mutable state.

---

## 15. Stage status

| Stage | Package | State |
|-------|---------|-------|
| source | `internal/source` | Implemented, tested |
| diagnostics | `pkg/diagnostics` | Implemented, tested |
| lexer | `internal/lexer` | Implemented, tested (unit, golden, CPython differential, fuzz) |
| AST | `internal/ast` | Implemented, tested (node model, Walk, Print) |
| parser | `internal/parser` | Implemented, tested (unit, golden AST, recovery, repository corpus, CPython acceptance corpus, 3.12 stdlib parse, fuzz) |
| semantic | `internal/semantic` | Implemented, tested (scopes, closures, metadata, validation, C3, goldens, CPython differentials, 3.12 stdlib) |
| IR + verifier | `internal/ir` | Implemented, tested (golden dumps, verifier negative tests, stdlib lowering) |
| optimizer | `internal/optimizer` | Not started |
| native codegen | `internal/native` | Implemented bootstrap: deterministic LLVM IR, link step, explicit unsupported-feature errors; Phase 6 complete |
| assembly runtime | `internal/native/runtime/` | Six target runtimes; macOS/Linux executed, Windows shim-tested |
| driver | `internal/compiler` | Frontend, lowering, verification, `Build` and `Run` wired to the native backend |
| CLI | `internal/cli` | `check`, `build`, `compile`, `run`, `version`, `help`; native bootstrap path tested |
| bytecode backend, VM, IR executor, Go runtime | — | Deleted with the native-target decision |
