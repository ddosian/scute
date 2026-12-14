# ADR-0014: Cross-compilation by explicit target selection

- Status: Accepted
- Date: 2026-12-14
- Decision owners: Architect, Code Generation Engineer
- Supersedes: —
- Superseded by: —

## Context

The native backend emits target-independent LLVM IR and selects a hand-written
assembly runtime from `runtime.GOOS`/`runtime.GOARCH`. That means the compiler
can only produce an executable for the machine it runs on. The frontend, IR,
optimizer and backend lowering do not depend on the host; only selecting the
runtime, compiler target triple and linker inputs does.

Scute targets six native targets: `darwin/arm64`, `darwin/amd64`,
`linux/arm64`, `linux/amd64`, `windows/amd64` and `windows/arm64`. Users need
to produce an executable for any of those targets from any supported host
without installing a target SDK or reimplementing backend lowering.

## Decision

1. **Target selection is explicit and separate from the host.** `native.Target`
   contains `GOOS` and `GOARCH`; an empty target selects the host. The CLI
   accepts `--target OS/ARCH` on `build` and `compile`; `compiler.Options.Target`
   carries the selection internally. `run` remains host-only and rejects a
   non-host target with an explicit error rather than attempting emulation.
2. **Runtime and linkage are selected from the target.** The backend embeds
   all six assembly runtimes and selects the matching runtime file from the
   target, not from `runtime.GOOS`/`runtime.GOARCH`.
3. **Cross builds use clang plus LLVM lld.** A non-host target passes
   `-target <LLVM triple>` and `-fuse-ld=lld` to clang, which selects
   `ld.lld`, `ld64.lld` or `lld-link` for ELF, Mach-O or PE output. Host-target
   builds retain the existing clang invocation and system linker.
4. **No target SDK is required for the produced programs.** The runtime only
   needs the platform kernel ABI and, on macOS, a `libSystem` load command. For
   macOS cross-linking the backend supplies a small embedded TAPI stub
   (`support/libSystem.tbd`). For Windows cross-linking it supplies minimal
   embedded `kernel32` import libraries (`support/kernel32_amd64.lib`,
   `support/kernel32_arm64.lib`) covering the five imports used by the runtime;
   their source is `support/kernel32.def` and they are regenerated with
   `llvm-dlltool`. The executable still imports the real `KERNEL32.dll`
   functions at load time.
5. **Target validation is explicit.** Unknown targets are rejected before the
   frontend or compiler runs. Windows targets add the `.exe` suffix when the
   requested output path lacks it; default CLI output paths follow the selected
   target.

## Consequences

### Positive

- One Scute binary can produce executables for every supported target; the
  compiler itself remains pure Go and needs only clang plus lld on the build
  machine.
- Cross builds need no macOS SDK, MSVC, Windows SDK or target container.
- Target selection is deterministic and testable without executing foreign
  binaries: tests validate ELF, Mach-O and PE headers and machine types, and CI
  executes host-target builds on the runners that match those targets.

### Negative

- Cross-target builds add a toolchain requirement on LLVM lld (in addition to
  clang), reported as an operational error when missing.
- Embedded import/stub artifacts must stay in sync with the runtime's external
  symbol set; the Windows runtime currently imports five `kernel32` functions.
- Cross-compilation guarantees task output, not execution on the build host;
  foreign binaries still need a matching OS/architecture or emulator to run.

### Follow-ups

- CI installs lld and runs the cross-target compilation matrix on every test
  host.
- If the runtime starts importing additional Windows system libraries, extend
  the embedded import-library source set rather than requiring a Windows SDK.

## Alternatives considered

- **Require a target SDK or cross-toolchain for every cross build.** Rejected
  because the runtime has no libc dependency and only needs libSystem metadata
  or a tiny kernel32 import library.
- **Invoke linkers directly instead of through clang.** Rejected because clang
  already knows target triples, assembly parsing, section conventions and lld
  driver selection; duplicating that logic would add a second toolchain
  dispatcher.
- **Emit object files and implement ELF/Mach-O/PE linking in Go.** Rejected as
  disproportionate while clang/lld already provide a supported toolchain.

## Revisit triggers

- A supported target requires a runtime system library beyond the embedded
  libSystem stub or minimal kernel32 imports.
- Cross-target builds must work without LLVM lld, or a user-facing target
  requires a different linker/ABI version.
- A new backend target is added (for example WebAssembly); it must extend the
  target registry and embedded runtime set before it is advertised.

## References

- [ADR-0007](0007-native-codegen.md) — textual LLVM IR and per-target assembly
  runtimes
- [NATIVE.md](../NATIVE.md) — target matrix and ABI
- [COMPILER_PIPELINE.md](../COMPILER_PIPELINE.md) — backend and CLI contract
