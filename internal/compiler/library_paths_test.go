package compiler_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

func compileIR(t *testing.T, source string, libraryPaths []string) *compiler.Result {
	t.Helper()
	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename:     "main.py",
		Source:       []byte(source),
		LibraryPaths: libraryPaths,
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	return &res
}

func TestCompilerRecordsCleanedLibraryPaths(t *testing.T) {
	t.Parallel()
	res := compileIR(t, "print(1)\n", []string{"/lib/b/", "/lib/a/../a", "/lib/b", "/lib/c", ""})
	want := []string{"/lib/b", "/lib/a", "/lib/c"}
	// filepath.Clean("/lib/a/../a") is "/lib/a"; keep the expectation derived
	// from Clean rather than hardcoding a platform separator.
	if !slices.Equal(res.IR.LibraryPaths, want) {
		t.Errorf("LibraryPaths = %q, want %q", res.IR.LibraryPaths, want)
	}
	if len(res.IR.NativeBindings) != 0 {
		t.Errorf("simple program NativeBindings = %v, want empty", res.IR.NativeBindings)
	}
}

func TestCompilerRecordsNativeBindings(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"static _sdl2", "import _sdl2\n", []string{"_sdl2"}},
		{"from _sdl2", "from _sdl2 import SDL_GetTicks\n", []string{"_sdl2"}},
		{"import pygame", "import pygame\n", []string{"_sdl2"}},
		{"literal dynamic _sdl2", "__import__(\"_sdl2\")\n", []string{"_sdl2"}},
		{"nonliteral dynamic", "name = \"_sdl2\"\n__import__(name)\n", []string{"_sdl2"}},
		{"no binding", "print(1)\n", nil},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := compileIR(t, tc.source, nil)
			if len(res.IR.NativeBindings) != len(tc.want) {
				t.Fatalf("NativeBindings = %v, want %v", res.IR.NativeBindings, tc.want)
			}
			for i := range tc.want {
				if res.IR.NativeBindings[i] != tc.want[i] {
					t.Errorf("NativeBindings = %v, want %v", res.IR.NativeBindings, tc.want)
					break
				}
			}
		})
	}
}

func TestInstalledPygameExtensionPackageReportsIMP006(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pygame/__init__.py", "from . import base\n")
	extPath := "pygame/base.cpython-312-darwin.so"
	writeTreeModule(t, dir, extPath, "")
	res, err := compileInDir(t, dir, "import pygame\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !res.HasErrors() || len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one IMP006", res.Diagnostics)
	}
	diag := res.Diagnostics[0]
	if diag.Code != compiler.CodeNativeExtensionUnsupported {
		t.Fatalf("code = %s, want IMP006", diag.Code)
	}
	for _, want := range []string{"pygame.base", "native extension", "CPython C-API/ABI", "not supported yet", "pygame compatibility"} {
		if !strings.Contains(diag.Message, want) {
			t.Errorf("message = %q, want substring %q", diag.Message, want)
		}
	}
	if !strings.Contains(diag.Message, "darwin/arm64") && !strings.Contains(diag.Message, "linux/") && !strings.Contains(diag.Message, "windows/") {
		t.Errorf("message = %q, want target name", diag.Message)
	}
	if !strings.Contains(diag.Message, extPath) {
		t.Errorf("message = %q, want extension path", diag.Message)
	}
}
