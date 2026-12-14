# Standalone executables

> **Historical page — superseded.** This page described packaging a `.scbc`
> bytecode module with a runner. Scute no longer has bytecode, a `.scbc` format
> or a VM (ADR-0007). `scute build` and `scute compile` target a native executable
> directly, and `scute run` builds a temporary executable and runs it.

The native bootstrap targets macOS/arm64, macOS/amd64, Linux/arm64,
Linux/amd64, Windows/amd64 and Windows/arm64; each host target is exercised by
the CI test matrix and release smoke tests. The produced executable links `libSystem` only for the dynamic loader on
macOS and does not call libc. It does not need `scute` installed at run time.

Native executable support is implemented for the bootstrap subset documented in
[NATIVE.md](NATIVE.md). It does not cover the retired VM's language subset, other
platforms or a stable external binary ABI.

## Non-goals

- Reviving `.scbc` packaging or a bytecode runner.
- A CPython-compatible native executable ABI.
- Claiming standalone support for platforms or features the native backend does
  not implement.
