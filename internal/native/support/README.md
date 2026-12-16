# Cross-link support assets

The native backend embeds these files for cross-target links. They are not
runtime libraries; they only supply linker metadata that the generated programs
need at load time.

- `libSystem.tbd` is a minimal macOS TAPI stub that gives Mach-O cross-links the
  `/usr/lib/libSystem.B.dylib` load command without requiring a macOS SDK. It
  also declares the dynamic-loader entry points (`_dlopen`, `_dlsym`,
  `_dlerror`) used by the FFI binding layer.
- `kernel32_amd64.lib` and `kernel32_arm64.lib` are minimal COFF import
  libraries containing the `KERNEL32.dll` imports used by the Windows runtime,
  file/OS bridge and FFI loader: standard handles and file I/O, process
  argv/environment, directory and rename operations, timing/sleep, and
  `LoadLibraryExW`/`GetProcAddress`/`FreeLibrary`/`MultiByteToWideChar`.
  `kernel32.def` is the source of truth for the exact symbol list. Windows
  targets also link runtime math helpers through the host C runtime for the
  expanded `math` surface where available; the cross-link smoke test does not
  require them.

Regenerate the import libraries from `kernel32.def` with LLVM's `llvm-dlltool`:

```sh
llvm-dlltool -m i386:x86-64 -k -d kernel32.def -l kernel32_amd64.lib
llvm-dlltool -m arm64 -k -d kernel32.def -l kernel32_arm64.lib
```

`llvm-dlltool` produces deterministic output, so regeneration should not change
the checked-in files. If the Windows runtimes start importing additional
`kernel32` functions, add them to `kernel32.def`, regenerate both libraries and
update the embedded asset list in `internal/native/backend.go`.
