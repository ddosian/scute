# Cross-link support assets

The native backend embeds these files for cross-target links. They are not
runtime libraries; they only supply linker metadata that the generated programs
need at load time.

- `libSystem.tbd` is a minimal macOS TAPI stub that gives Mach-O cross-links the
  `/usr/lib/libSystem.B.dylib` load command without requiring a macOS SDK.
- `kernel32_amd64.lib` and `kernel32_arm64.lib` are minimal COFF import
  libraries containing exactly the five `KERNEL32.dll` imports used by the
  Windows runtimes: `GetStdHandle`, `WriteFile`, `ExitProcess`, `VirtualAlloc`
  and `GetSystemTimeAsFileTime`.

Regenerate the import libraries from `kernel32.def` with LLVM's `llvm-dlltool`:

```sh
llvm-dlltool -m i386:x86-64 -k -d kernel32.def -l kernel32_amd64.lib
llvm-dlltool -m arm64 -k -d kernel32.def -l kernel32_arm64.lib
```

`llvm-dlltool` produces deterministic output, so regeneration should not change
the checked-in files. If the Windows runtimes start importing additional
`kernel32` functions, add them to `kernel32.def`, regenerate both libraries and
update the embedded asset list in `internal/native/backend.go`.
