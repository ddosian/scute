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
Check(ctx, Options) (Result, error)           // source -> semantic diagnostics (no import graph)
Compile(ctx, Options) (Result, error)         // frontend + import graph + lowering/opt -> verified IR
Build(ctx, Options, output) (Result, error)   // verified IR -> native executable
Run(ctx, Options, stdin, stdout, stderr)      // build temporary executable + execute
```

`Options` carries the display filename, source bytes, `DisableOptimization`,
`DisableImportResolution` (single-module acceptance scans), `OptimizerTrace`,
`SearchPaths` (entry directory is prepended by the driver; `-I`/`--import-path`
and `PYTHONPATH`), `LibraryPaths` (`--library-path` and `SCUTE_LIBRARY_PATH`),
`Target`, `ProgramArgs` (passed by `Run` after the executable path) and
`WorkingDir` (used by `Run` as the child process working directory). `Result`
carries the loaded `*source.File`, parsed AST, semantic info, verified/optimised
IR (`SearchPaths`, `LibraryPaths`, `NativeBindings`, `NativeModules`, and module
metadata with all package paths/`__all__`), diagnostics, output path and exit
status. `scute check` maps onto `Check`; `scute build`/`compile` onto `Build`;
`scute run` onto `Run`, which executes only the host target and forwards
`ProgramArgs`/`WorkingDir` and standard streams.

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

- before lowering, `internal/compiler/imports.go` builds the module graph:
  resolve local `.py` modules, regular packages, multi-portion PEP 420
  namespace packages, installed pure packages on `SearchPaths` and embedded
  pure-Python packages/modules (compiled through the normal frontend with
  `<stdlib>` display filenames); reject missing modules (`IMP001`), static
  cycles (`IMP002`), unsupported import forms (`IMP003`), missing from-import
  names (`IMP004`), bad relative imports (`IMP005`), extension-only modules
  (`IMP006`) and missing static `__all__` exports (`IMP007`); discover literal
  `__import__`/`importlib.import_module` targets (with traversal confinement and
  deferred missing literals); for non-literal dynamic imports load all embedded
  pure-Python built-ins and mark native/FFI built-ins reachable; honor static
  list/tuple string-literal `__all__` for star exports; record package primary
  and all namespace paths; distinguish local/embedded/built-in modules so local
  sources shadow embedded packages and built-ins; track `NativeBindings` (FFI
  modules such as `_sdl2`) and `NativeModules` (native modules such as `math`)
  for link gating;
- make Python evaluation order explicit, left to right, with single evaluation
  of augmented-assignment targets and subexpressions;
- lower short-circuit boolean operators and chained comparisons without
  evaluating operands twice;
- lower `try`/`except`/`else`/`finally`, `with`, `for`/`else`, `while`/`else`,
  `match`, loops and `break`/`continue` into explicit CFGs and exception
  regions;
- lower function and class creation, defaults, decorators, closures and cells;
- lower comprehensions and generators into functions and suspension protocols;
- lower modules as additional top-level units with namespaced globals, module
  objects, `sys.modules` registration hooks, `__import__` dispatch, package
  `__path__` metadata, `__all__` star imports and `sys.path`/`sys.argv`
  materialization;
- lower bytes/file/stat/FFI pointer kinds and calls to their emitted helpers
  and target-aware platform/FFI/math bridges;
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

**Package:** `internal/optimizer` (implemented, Phase 8)

Input: verified IR.

Produces: verified IR with identical observable behaviour. `Optimize` runs the
default pipeline in fixed-point rounds (`OptimizeWithTrace` writes a
deterministic pass/change/IR trace when requested); every pass verifies the IR
after mutating it. The ordered default pipeline is: `constant-fold`,
`constant-propagation`, `constant-fold` again,
`local-elimination`, `inline`, `control-flow-simplify`, `loop-rotation`,
`dead-code-elimination`. Cached analyses are invalidated after each mutating
pass.

Rules:

- passes are explicit, ordered and deterministic;
- constant folding covers exact arbitrary-precision integers up to the
  runtime's result-size bound, decoded string literals and numeric operations
  whose Python semantics and exception contract match the runtime (including
  float/mixed edge handling); no host shortcuts;
- local elimination removes dead ordinary-local stores/redundant loads and
  exposes single-definition local callees; selective inlining expands only
  bounded non-raising direct calls; control-flow simplification and DCE remove
  unreachable blocks/unused constants; loop rotation keeps guarded semantics;
- no pass may change evaluation order, exception identity, traceback line
  information representing a real source operation, or object identity that
  Python can observe;
- the verifier runs after every pass and the full pipeline;
- optimised and unoptimised execution must agree on the differential fixtures
  and corpus (covered by the equivalence/fuzz suites).

Native inline caches for attribute/dict-subscript lookup are emitted by the
backend (`internal/native/inline_cache_ir.go`) with epoch invalidation under
monkey patching rather than IR passes here.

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

Host link flags (conditional on bridge requirements `emitNeeds`):

- macOS: `-Wl,-e,_start -lSystem` (libSystem serves dyld and the optional POSIX
  file/OS bridge; simple programs call no libc);
- Linux: `-Wl,-e,_start`; host-target builds append `-lc` when platform/FFI/math
  is needed, `-ldl` for FFI and `-lm` for math. Simple Linux programs stay
  libc-free;
- Windows: `-Wl,/entry:scute_start -Wl,/subsystem:console -Wl,kernel32.lib`;
  kernel32 supplies runtime and expanded platform/FFI bridge symbols.

Cross-target link flags additionally pass `-target` for the target triple and
`-fuse-ld=lld`, plus target support assets:

- Darwin cross: `-L<build-dir> -lSystem` with an embedded `libSystem.tbd` stub
  (no macOS SDK needed);
- Windows cross: `-Wl,-libpath:<build-dir> -Wl,kernel32.lib` with an embedded
  expanded `kernel32` import library for amd64 or arm64 (no Windows SDK needed);
- Linux cross: the same `-Wl,-e,_start` entry flag with lld producing ELF; any
  needed libc/libm/dl metadata is unavailable in this no-sysroot path.

`native.Compile` rejects before `clang` where bridge requirements are
unsupported for the target: POSIX platform-bridge (file/OS) programs cannot be
cross-compiled to non-host POSIX targets; Linux-target FFI programs cannot be
cross-compiled from another host; any math/libm program fails for Windows and
non-host targets (host Linux links `-lm`); Windows-target file/OS programs use
the kernel32 bridge. Supported targets are `darwin/arm64`, `darwin/amd64`,
`linux/arm64`, `linux/amd64`, `windows/amd64` and `windows/arm64` (ADR-0014).
Cross builds require clang with all LLVM targets and `ld.lld`, `ld64.lld` and
`lld-link` on `PATH`. The resulting executable is made mode `0755`.
`native.Artifact` carries the executable path and, for `scute run`, the
temporary directory to remove.

Contract:

- receives no AST, symbol tables or source file; the driver owns paths and
  process execution and passes the IR metadata (`SearchPaths`, `LibraryPaths`,
  `NativeBindings`, `NativeModules`, module/package/`__all__` metadata);
- the generated LLVM IR is target-aware and deterministic for identical input,
  options and target;
- unsupported IR operations, literals, parameter kinds, cells/free variables,
  starred displays/call arguments, keyword call arguments and other
  unimplemented constructs return an explicit `native: ... not supported yet`
  error before `clang` runs; validation of FFI declarations rejects unsupported
  C shapes explicitly at emission time;
- `clang` is `SCUTE_CLANG` when set, otherwise `clang` from `PATH`; its stdout
  and stderr are captured and returned with the failure;
- output is written directly to the requested path. Atomic publication is a
  follow-up, not a current guarantee;
- native executables are platform- and toolchain-specific and have no artifact
  compatibility promise;
- the runtime, emitted bridges and linker flags are selected by the requested
  target (`GOOS`/`GOARCH`), defaulting to the host; an unknown target or missing
  runtime is an explicit operational error;
- Windows targets append `.exe` to an output path that lacks it; CLI default
  output paths follow the target OS.

Instruction selection is direct: each supported verified IR operation becomes
LLVM IR plus calls into the assembly runtime or target-independent emitted
helpers. The backend compiles the textual IR with `clang -O2`; because
optimisation and instruction selection can lower aggregate zeroing/copies and
string scans to standard-libc symbols even under `-nostdlib`, every module
embeds small freestanding `memset`, `memcpy`, `memmove`, `memcmp`, `bcmp`,
`bzero`, `__bzero` and `strlen` definitions using volatile byte accesses. This
keeps simple generated executables free of libc calls on all six targets,
including cross-links with no target sysroot; only programs that use optional
host bridges reference their expected libc/libm/loader/kernel32 symbols.

Target-aware emission also gates and emits:

- the POSIX or Windows platform bridge (`scute_os_*` wrappers/declarations)
  only when file I/O, `os`, streams, environment or stat is used; otherwise
  internal stubs call `scute_rt_error`;
- FFI loader/wrapper/binder IR (`scute_ffi_*`, `dlopen`/`dlsym`/`dlerror` or
  `LoadLibraryExW`/`GetProcAddress`/`GetLastError`) only when
  `ir.Program.NativeBindings`/reached `_sdl2` imports require it; otherwise
  stub init helpers emit no loader symbols. Library roots come from
  `ir.Program.LibraryPaths`, resolved at runtime when the FFI module is
  imported;
- extended math IR/libm declarations only when `ir.Program.NativeModules`/
  imports reach `math` (`usesMath`); core math helpers remain hand-written;
- bytes/bytearray (kinds 34/35) and file/stat/pointer (36–38) helpers and their
  runtime support, plus `sys.path`/`sys.modules`/`sys.argv`/stream and dynamic
  import dispatcher helpers.

Scalar operations emit guarded inline fast paths before calling the generic
helpers: int/bool add/subtract/multiply, ordering/equality comparisons and
truthiness execute inline when both operands (or the operand) carry a small-int
tag, with overflow and every other type falling back to the exact dynamic
helper. The contract is specified in [NATIVE.md](NATIVE.md).

### Implemented native subset

The native backend supports the documented subset on all six targets (see
`docs/LANGUAGE_SUPPORT.md` for the authoritative rows and evidence):

- module-level code; `int` with exact big integers, `float`, `bool`, `None`,
  `str`, `bytes`, `bytearray`, `list`, `tuple`, `dict`, `set`, `range`;
  `print` with `sep`/`end`/`file`/`flush`; f-strings with `.[0-9]f` specs;
- containers/slicing/unpacking/comprehensions, arithmetic/comparisons, dict
  union, set operators, `len`, conversions, `sorted`/`sum`/`min`/`max`/
  `enumerate`/`zip`/`reversed`/`abs`/`all`/`any`/`next` builtins;
- functions/closures/cells/indirect calls/decorators with full positional,
  keyword, default, keyword-only, `*args`/`**kwargs` binding; recursion;
- classes/instances, bound methods, descriptors/properties/`__slots__`,
  multiple/diamond inheritance with C3 MRO/`super()`, metaclasses/class hooks,
  introspection, operator overloading, `with`, `match`;
- full exception support (built-in/user classes, chains, groups/`except*`,
  notes, uncaught traceback frames with flattened uncaught group text);
- generators with `yield from`/`send`/`throw`/`close`, generator expressions,
  single-shot coroutines and synchronous async iteration/`async for`/`async
  with` (no scheduler);
- bytes/bytearray with UTF-8/ASCII/Latin-1 codecs and documented methods;
  file I/O/open/file objects/streams over the target platform bridge;
- imports: static module graph with `sys.path` snapshot, `sys.modules`, real
  `__import__`/`importlib.import_module`, literal dynamic discovery,
  multi-portion namespace packages (all `__path__` portions), embedded and
  installed pure packages, static `__all__` star imports, `IMP` diagnostics;
- native `sys`/`math`/`os`/`os.path`/`time`/`builtins` and compiler-declared
  `_sdl2` FFI binding; embedded pure-Python `collections` (with
  `collections.abc`/`OrderedDict`), `itertools`, `functools`, `json`, `re`,
  `pathlib`, `dataclasses`, `bisect`, `heapq`, `string`, `textwrap`,
  `statistics`, `importlib`, `io`, `csv`, `posixpath`/`os.path`, `abc`,
  `enum`, `types`, `typing`, `datetime` and the Scute-native `pygame` subset;
- f-string `.[0-9]f` fixed-point format specs; big-integer/exact numeric
  semantics.

Everything else — `__traceback__`/source-line echo, `%` formatting, other
f-string specs, `int(s, base)`/`hex`/`oct`/`bin`, unary operator dunders,
metaclass `__call__`/class-header `**kwargs`, star-expanded call arguments,
unsupported built-in method forms, `memoryview`/unlisted codecs, buffered or
newline-translating file options, PathLike/bytes paths, OS `lstat`/process APIs,
arbitrary Python FFI declarations, CPython binary extensions (`IMP006`),
SDL2_ttf/mixer/non-BMP SDL2_image features, threads/GIL/callbacks, and
cross-target cases blocked by bridge/link requirements — is unsupported. The
backend returns an explicit error naming the construct (or an explicit runtime
error where compile-time decision is impossible). There is no fallback to a
bytecode VM.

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

- the 64-bit tagged value model (integer, boolean, `None`, string, float, list,
  tuple and boxed kinds 8–38 including bytes/bytearray/file/stat/FFI handles);
- runtime-owned storage with a general mapping-based allocator and fixed float
  pool; allocation/reclamation semantics are documented in `NATIVE.md` §11
  (no GC yet);
- assembly runtime routines for truthiness, unary/binary/comparison primitives,
  printing/writing, error reporting, mapping, process entry/exit, `argc`/`argv`
  capture (Windows command-line forwarding), wall/monotonic clocks and sleep
  (`scute_rt_*` declarations in generated IR);
- emitted target-independent LLVM IR helpers for containers, strings,
  bytes/bytearray/codecs, files/streams, OS/environment/stat, modules/imports,
  exceptions/frames, classes/descriptors/generators/coroutines and math
  (including host bridge/wrapper/loader IR when required);
- process entry (`_start` on macOS/Linux, `scute_start` on Windows) and exit
  through the platform path; raw syscalls on Darwin/Linux and kernel32 calls
  on Windows (plus optional target-aware host bridges only when used).

Error handling:

- converted Python failures (lookup/call/attribute, arithmetic/comparison,
  unpack, iteration, unhashable/exhausted-next, OS/file/codec, FFI marshalling
  and math type/domain/range errors) publish exceptions on the cooperative
  channel (ADR-0012) and are catchable by `try`/`except`/`except*`; uncaught
  exceptions render file/line/function frames, chains and notes and exit 1.
- `scute_rt_error` remains for internal invariants and a few legacy arity
  paths (for example some `time` binders): it writes a short message to stderr
  and exits non-zero.
- `__traceback__` objects, source-line echo and the nested uncaught group tree
  are not emitted (see `COMPATIBILITY.md`).
- the runtime never parses Python source and has no bytecode input.

The former Go `internal/runtime` object model and the `internal/vm`/`internal/irvm`
executors have been deleted. There is no general C runtime or generated C;
optional host bridges call libc/kernel32/libm/loader symbols only in programs
that need file/OS, FFI or math support.

Deliberate divergences (no memory reclamation, UTF-8/limited bytes codecs,
unbuffered files/integer stat times/Darwin monotonic alias, frozen runtime
import path/dynamic-import limits, host-libm math, compiler-owned FFI/pygame
subset, flattened uncaught groups) are recorded in
[COMPATIBILITY.md](COMPATIBILITY.md).

Testing: source-driven native execution tests, differential fixtures/corpus,
file/OS/bytes/FFI/pygame runtime tests, error-path/exit-status tests, cross-link
restriction tests and toolchain-failure tests.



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
scute check FILE [-I DIR] [--import-path DIR] [--library-path DIR] [--json]
scute build FILE [-o PATH] [--target OS/ARCH] [-I DIR] [--import-path DIR]
                 [--library-path DIR] [--json]
scute compile FILE [-o PATH] [--target OS/ARCH] [-I DIR] [--import-path DIR]
                   [--library-path DIR] [--json]
scute run FILE [ARG...] [-I DIR] [--import-path DIR] [--library-path DIR]
           [--json]
```

- `--json` may appear before or after `FILE` for check/build/compile;
  `build`/`compile` also accept `--json=true|false`. For `run`, option parsing
  stops at `FILE`, so global flags (`-I`/`--import-path`/`--library-path`/
  `--json`) must appear before `FILE`; everything after `FILE` is a program
  argument passed through verbatim (even if it looks like a flag). JSON
  diagnostics go to stderr so `run` program output on stdout is unchanged.
- `-I DIR` / `--import-path DIR` (also `=DIR`) repeat to add import search
  roots after the entry file's directory; `PYTHONPATH` entries are appended in
  order. Roots are cleaned and deduplicated, missing roots are tolerated and
  empty directories are usage errors. The effective clean list is exported to
  the program as runtime `sys.path`.
- `--library-path DIR` (also `=DIR`) repeat to add native FFI shared-library
  roots; `SCUTE_LIBRARY_PATH` path-list entries are appended. Roots are cleaned
  and deduplicated; missing/non-directory roots are preserved so the runtime
  can report them in a catchable `ImportError`. Non-empty roots disable the
  platform-default library search. `scute check`/build never open libraries;
  linking only records the roots and emits loader support for programs reaching
  an FFI module.
- `build`/`compile` write the executable directly to the output path and set
  mode `0755`. Output is not published through a temporary rename yet; atomic
  publication is a follow-up.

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
  `check` stops after semantic analysis: it does not resolve the import graph,
  emit `IMP` diagnostics, parse search-path contents, discover or invoke
  `clang`, or open shared libraries. `-I`/`--library-path` are accepted and
  validated syntactically for CLI compatibility; import diagnostics require
  `build`/`compile`/`run`.
- `build`, `compile` and `run` use `SCUTE_CLANG` when set, otherwise `clang` from
  `PATH`. Cross-target `build`/`compile` also require the LLVM lld linkers
  (`ld.lld`, `ld64.lld`, `lld-link`) on `PATH`. A missing or failing toolchain is
  an operational error with captured output, never a missing-stage message.
  Bridge/link-planning failures (POSIX bridge cross-compile, Linux FFI
  cross-build, Windows/non-host math) are explicit errors before `clang`.
- `run` builds a host executable into a temporary directory, executes it with
  `ProgramArgs` (arguments after `FILE`) and the current working directory,
  forwards stdin/stdout/stderr, propagates the program's exit status, and
  removes the temporary files. Compiler and toolchain failures use status 1.
  `run` does not accept `--target`; its Go API rejects non-host targets.
- `run` accepts Python source only. There is no bytecode input mode and no
  `.scbc` artifact.
- The backend compiles the entry module plus its reachable local/embedded pure
  modules/packages into one artifact. Imports and relative imports are resolved
  during compilation; unsupported modules produce `IMP` diagnostics and
  dynamic imports resolve only over compiled/built-in modules.
- Unsupported constructs are reported as `scute: <command>: native: ...` errors,
  not as source diagnostics, and exit 1. FFI library open failures and missing
  symbols occur at runtime as catchable `ImportError` naming module/library/
  candidate/root/symbol/target/loader error.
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
| IR + verifier | `internal/ir` | Implemented, tested (golden dumps, verifier negative tests, stdlib lowering, import/module/search-path/library-path metadata) |
| optimizer | `internal/optimizer` | Implemented, tested (fixed-point pass pipeline, constant fold/prop, local elimination, inlining, CFG/loop rotation, DCE, trace, equivalence/fuzz) |
| native codegen | `internal/native` | Implemented: target-aware deterministic LLVM IR, conditional platform/FFI/libm bridges, explicit unsupported-feature and cross-link errors; Phase 11 surface |
| assembly runtime | `internal/native/runtime/` | Six target runtimes; all six executed natively by CI; exception/clock/argv/entry support |
| driver | `internal/compiler` | Frontend, import graph, lowering, verification, optimizer, `Build`/`Run` with search/library paths, program args and working directory |
| CLI | `internal/cli` | `check`, `build`, `compile`, `run`, `version`, `help`; `-I`/`--import-path`, `--library-path`, `run FILE [ARG...]` and JSON diagnostics tested |
| bytecode backend, VM, IR executor, Go runtime | — | Deleted with the native-target decision |
