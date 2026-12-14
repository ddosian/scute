package native

import "testing"

func TestClangArgsPassesWindowsSystemLibraryToLinker(t *testing.T) {
	t.Parallel()

	args, err := clangArgs("windows", "program.exe", "module.ll", "runtime.s")
	if err != nil {
		t.Fatalf("clangArgs: %v", err)
	}
	var found bool
	for _, arg := range args {
		if arg == "kernel32.lib" {
			t.Fatalf("kernel32.lib passed as a clang input file: %v", args)
		}
		if arg == "-Wl,kernel32.lib" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing -Wl,kernel32.lib in args: %v", args)
	}
}

func TestClangArgsRejectsUnsupportedPlatform(t *testing.T) {
	t.Parallel()

	if _, err := clangArgs("plan9", "program", "module.ll", "runtime.s"); err == nil {
		t.Fatal("clangArgs accepted unsupported platform")
	}
}
