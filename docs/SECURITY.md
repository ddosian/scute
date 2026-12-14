# Security Review and Fuzzing Campaign

This document records the Phase 9 fuzzing campaign and focused security review of
the compiler frontend, IR verifier, native backend and hand-written assembly
runtimes. It is a point-in-time review of the commit series ending with this
change, not a standing guarantee.

## 1. Scope

Reviewed surfaces:

- untrusted source bytes through `internal/source`, `internal/lexer`,
  `internal/parser`, `internal/semantic`, `internal/ir`, `internal/optimizer`
  and textual LLVM IR emission in `internal/native`;
- the IR verifier and deterministic dumper (`internal/ir/verify*.go`,
  `internal/ir/dump.go`) against malformed and hostile structures;
- diagnostics rendering with malformed spans (`pkg/diagnostics/render.go`);
- local module/package resolution (`internal/compiler/imports.go`) and
  containment under `Options.Filename`'s directory and `Options.SearchPaths`;
- temporary build directories, output paths and `clang` invocation
  (`internal/native/backend.go`, `internal/compiler/compiler.go`,
  `internal/cli/`);
- LLVM IR text escaping for string literals, identifiers, module names and
  display filenames;
- runtime syscalls, allocation overflow checks and failure paths in
  `internal/native/runtime/*.s` and the emitted allocator in
  `internal/native/container_ir.go`.

Out of scope: sandboxing compiled programs from the host OS, side-channel or
timing analysis, Windows arm64 PE execution validation, and a formal proof of
the assembly runtimes.

## 2. Fuzz targets

Existing targets were kept and run:

| Target | Package | What it checks |
|--------|---------|----------------|
| `FuzzLex` | `internal/lexer` | Token ranges, kinds and termination |
| `FuzzParse` | `internal/parser` | Parse/AST dump without panic or hang |
| `FuzzAnalyze` | `internal/semantic` | Analysis and symbol dump |
| `FuzzOptimizer` | `internal/optimizer` | Generated IR verify, determinism, idempotence, fixed point |
| `FuzzOptimizerPasses` | `internal/optimizer` | Each pass in isolation and deterministic traces |

New targets:

- `FuzzPipeline` (`internal/compiler/fuzz_test.go`) drives arbitrary source
  bytes through source validation, lexing, parsing, semantic analysis, module
  graph loading, lowering, `ir.Verify`, optimisation and `native.EmitLLVM`
  without invoking `clang`. Each input is compiled twice with independent
  drivers; rendered diagnostics, IR dump, LLVM text/error and presence flags
  must be identical. Any internal `Compile` error, verifier rejection or
  non-`UnsupportedError` emission error fails the target. Inputs are capped at
  16 KiB and each iteration has a 10 s deadline with panic recovery. Seeds come
  from `internal/compiler/testdata/ir/*.py` plus encoding errors, NUL/BOM,
  nesting limits, diagnostic floods, optimiser size bounds and LLVM-injection
  attempts. `native.EmitLLVM` in `internal/native/backend.go` is the exported
  no-filesystem emission seam added for this.
- `FuzzImportResolution` (`internal/compiler/fuzz_imports_test.go`) resolves
  arbitrary dotted module names against a fixture tree containing an outside
  sibling file and requires every returned file/package path to remain inside
  the configured root.
- `FuzzVerify` (`internal/ir/fuzz_test.go`) deterministically mutates a valid
  IR program across slots, blocks, instructions, operands, results, literals,
  exception regions, imports, patterns and module metadata, then asserts
  `ir.Verify` never panics; any accepted program must dump deterministically
  and still verify if dumper-safe.
- `FuzzRender` (`pkg/diagnostics/fuzz_test.go`) feeds arbitrary source bytes
  and malformed span/line/column/offset values to `diagnostics.Render`,
  asserting no panic and deterministic output.

Bounded smoke tests (`TestPipelineFuzzSeeds`, `TestImportResolution...`,
`TestVerifyMutationsSmoke`, `TestRenderMalformedSpans`) run a fixed corpus
during ordinary `go test` so regressions are caught without invoking the
fuzzer.

## 3. Commands and results

Environment: Go 1.27.4, macOS/arm64, 10 fuzz workers. Every command below exited
0 with no saved crashers or hung inputs.

| Command | Execs in 10s | Result |
|---------|--------------|--------|
| `go test ./internal/lexer -run='^$' -fuzz='^FuzzLex$' -fuzztime=10s` | 201,981 | Pass |
| `go test ./internal/parser -run='^$' -fuzz='^FuzzParse$' -fuzztime=10s` | 614,521 | Pass |
| `go test ./internal/semantic -run='^$' -fuzz='^FuzzAnalyze$' -fuzztime=10s` | 730,511 | Pass |
| `go test ./internal/optimizer -run='^$' -fuzz='^FuzzOptimizer$' -fuzztime=10s` | 52,152 | Pass |
| `go test ./internal/optimizer -run='^$' -fuzz='^FuzzOptimizerPasses$' -fuzztime=10s` | 36,059 | Pass |
| `go test ./internal/compiler -run='^$' -fuzz='^FuzzPipeline$' -fuzztime=10s` | 121,391 | Pass |
| `go test ./internal/compiler -run='^$' -fuzz='^FuzzImportResolution$' -fuzztime=10s` | 2,193,265 | Pass |
| `go test ./internal/ir -run='^$' -fuzz='^FuzzVerify$' -fuzztime=10s` | 1,181,272 | Pass |
| `go test ./pkg/diagnostics -run='^$' -fuzz='^FuzzRender$' -fuzztime=10s` | 1,226,558 | Pass |

The bounded `go test` gate also passed:

```sh
gofmt -w internal pkg tests
go vet ./...
go build ./...
go test ./internal/... ./tests/integration -count=1
```

## 4. Findings

### Fixed during the campaign

1. **IR verifier nil-operand panic (fixed).** `verifyInstruction` skipped nil
   entries in `Instruction.Args` because `BUILD_SLICE` legitimately represents
   omitted bounds as nil placeholders, but `STORE_LOCAL`, `STORE_CELL`,
   `STORE_FREE` and `BRANCH` then dereferenced `Args[0]` while checking types.
   A malformed IR program could panic the verifier instead of receiving an
   invariant error. Fixed by explicit nil checks in those cases in
   `internal/ir/verify_ops.go`; covered by `TestVerifyRejectsNilOperand` and
   `FuzzVerify`. `FuzzVerify` also confirmed nil placeholders elsewhere are
   still accepted where valid.
2. **Import resolver component confinement (hardened).** Parser import names are
   identifier components, so source-level traversal was not reachable, but
   `moduleLoader.resolve` previously accepted arbitrary components containing
   separators or volume syntax at its internal boundary.
   `validModulePart` in `internal/compiler/imports.go` now requires a single
   local path element (`filepath.IsLocal`, no `/` or `\`, not `.`/`..`).
   Covered by `FuzzImportResolution` and
   `TestImportResolutionRejectsNonLocalComponents`.

No other crashes, panics, hangs, nondeterminism or invalid IR were found by the
fuzz runs above.

### Controls verified

- **Untrusted source and resource bounds.** `source.File.ValidateLimit`
  (`internal/source/source.go`) caps source diagnostics at 100 and tracks
  positions incrementally; lexer/parser/semantic diagnostics use
  `diagnostics.Bag` with `DefaultLimit`; the lexer caps bracket/f-string nesting
  at 200 and indentation at 99; the parser caps recursion at `maxParseDepth =
  200`; the optimizer bounds folded big integers and strings
  (`maxFoldedBigIntBits`, `maxFoldedStringBytes` in
  `internal/optimizer/constfold.go`).
- **Diagnostics rendering.** `diagnostics.Render` clamps or rejects invalid
  spans, clamps excerpt ranges to the source line table, and survives extreme
  line/column/offset values without panicking (`FuzzRender`,
  `TestRenderMalformedSpans`).
- **LLVM IR text injection.** String constants are emitted only through
  `llvmString` (`internal/native/emit.go`), which escapes `"`/`\` and every byte
  outside printable ASCII as `\XX`; user identifiers, globals, functions and
  module objects are assigned numeric symbols (`@.gN`, `@.strN`,
  `@scute_fn_N`) rather than interpolating source names into LLVM syntax.
  Display filenames and traceback names are emitted through string constants.
  Covered by `TestLLVMStringEscapesEveryUnsafeByte`,
  `TestLLVMIRCannotBeInjectedThroughStringsOrFilename` and `FuzzPipeline`.
- **Temporary files and toolchain invocation.** `native.Compile`
  (`internal/native/backend.go`) creates a private `0700` temp directory with
  `os.MkdirTemp`, removes it on every failure path, and passes an argument slice
  directly to `exec.CommandContext` (no shell). `compiler.Run` removes the
  returned temp directory on success and failure. Integration tests
  `TestBinaryRunCleansTemporaryBuildDirectory`,
  `TestBinaryRunCleansTemporaryBuildDirectoryOnProgramFailure` and
  `TestBinaryCompileCleansTemporaryBuildDirectory` assert `TMPDIR` is empty
  afterwards. `SCUTE_KEEP_TEMP` intentionally retains the directory and prints
  its path to stderr for debugging.
- **Runtime syscall surface and allocator.** The assembly runtimes use only
  process exit, stdout/stderr write, clock and memory-mapping primitives
  (`write`/`exit`/`mmap`/time syscalls on Unix; `GetStdHandle`/`WriteFile`/
  `ExitProcess`/`VirtualAlloc`/`GetSystemTimeAsFileTime` on Windows). No file
  open, network, process-spawn or environment access is exposed by the runtime;
  the pinned `os` stdlib module is constants only. The emitted
  `scute_alloc`/`scute_alloc_words` helpers (`internal/native/container_ir.go`)
  check size wrap and word-count bounds, align allocations to 8 bytes, and turn
  a null mapping into an explicit `MemoryError`. Float cells come from a fixed
  65,536-cell pool with an explicit exhaustion error.

### Residual risks

- **Resource limits for large inputs.** The CLI reads an entire file or stdin
  with `os.ReadFile`/`io.ReadAll` without a size cap, and frontend memory use is
  linear in input size. Compile untrusted very large inputs behind an external
  size/time/memory limit.
- **Runtime memory and recursion.** Generated programs have no GC/reclamation and
  no allocation ceiling beyond host memory; allocation grows until `mmap`
  fails. Recursion uses the native stack with no Python recursion-limit check
  (`docs/NATIVE.md`), so hostile recursion can overflow the native stack. Run
  compiled untrusted programs under OS resource limits.
- **Not a sandbox.** Compiled programs run with the invoking user's OS
  permissions and may write arbitrary output bytes to stdout/stderr. Terminal
  control-sequence sanitization is not performed for program output or for
  source excerpts/filenames in diagnostics; do not render diagnostics or program
  output from untrusted content directly into a privileged terminal.
- **Import roots are trusted configuration.** Resolution is confined to the
  configured roots lexically, but symlinks inside those roots are followed by
  `os.Stat`/`os.ReadFile`, matching normal Python import behaviour. Callers that
  compile untrusted directory trees should restrict mount/symlink layout
  externally.
- **Runtime platform breadth.** macOS/arm64 is the validated runtime target;
  Linux runtimes execute in containers, macOS/amd64 under Rosetta, and Windows
  runtimes are shim-tested; Windows amd64 PE execution runs in CI, while
  Windows arm64 PE execution is not yet validated. Assembly safety on
  unvalidated targets rests on review and cross-platform tests, not sanitizers.

## 5. Recommended follow-ups

- Run the fuzz targets on a schedule in CI with longer budgets and save crasher
  corpora; add a fuzz target for CLI argument parsing that does not touch the
  filesystem or invoke `clang`.
- Add a configurable frontend input-size limit and expose runtime
  recursion/memory limits so untrusted builds and programs fail cleanly.
- Add sanitizer (ASan/UBSan) builds of the generated LLVM IR or a native test
  harness for emitter helpers, and validate Windows arm64 PE execution in CI.
- Consider escaping control characters in displayed filenames and diagnostic
  excerpts when diagnostics are intended for terminals.
