package native_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

func runNativeLibraryPaths(t *testing.T, source string, libraryPathsArg ...[]string) nativeRun {
	t.Helper()
	var libraryPaths []string
	if len(libraryPathsArg) > 0 {
		libraryPaths = libraryPathsArg[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	res, err := compiler.New().Run(ctx, compiler.Options{
		Filename:     "ffi.py",
		Source:       []byte(source),
		LibraryPaths: libraryPaths,
	}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run: %v (stderr: %s)", err, stderr.String())
	}
	if res.HasErrors() {
		t.Fatalf("compile diagnostics: %+v", res.Diagnostics)
	}
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}
}

func hostSDL2Available() bool {
	var candidates []string
	switch native.HostTarget().GOOS {
	case "darwin":
		candidates = []string{
			"/opt/homebrew/lib/libSDL2-2.0.0.dylib",
			"/usr/local/lib/libSDL2-2.0.0.dylib",
			"/usr/local/lib/libSDL2-2.0.dylib",
			"/usr/local/lib/libSDL2.dylib",
		}
	case "linux":
		candidates = []string{
			"/usr/local/lib/libSDL2-2.0.so.0",
			"/usr/lib/x86_64-linux-gnu/libSDL2-2.0.so.0",
			"/usr/lib/aarch64-linux-gnu/libSDL2-2.0.so.0",
			"/usr/lib/libSDL2-2.0.so.0",
		}
	default:
		return false
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func requireHostSDL2(t *testing.T) {
	t.Helper()
	if !hostSDL2Available() {
		t.Skip("SDL2 shared library is not present in the documented platform library roots")
	}
}

func TestFFIRuntimeSDL2Marshalling(t *testing.T) {
	requireNativeRuntime(t)
	requireHostSDL2(t)
	t.Parallel()
	run := runNativeLibraryPaths(t, `import _sdl2
from _sdl2 import SDL_GetTicks as ticks
f = ticks
print(_sdl2.__name__, type(f).__name__, f() >= 0)
print(_sdl2.SDL_Delay(ms=0) is None, _sdl2.SDL_GetError() == "")
s = _sdl2.SDL_CreateRGBSurfaceWithFormat(0, 4, 3, 32, _sdl2.SDL_PIXELFORMAT_RGBA32)
print(type(s).__name__, _sdl2.sdl_surface_info(s)[:6])
print(_sdl2.SDL_FillRect(s, (0, 0, 4, 3), _sdl2.sdl_surface_map_rgba(s, 1, 2, 3, 4)))
print(_sdl2.sdl_surface_get_rgba(s, 0, 0))
print(_sdl2.SDL_GetClipRect(s))
print(_sdl2.SDL_SetClipRect(s, (1, 1, 2, 1)), _sdl2.SDL_GetClipRect(s))
print(_sdl2.SDL_SetColorKey(s, 1, 4278190335), _sdl2.SDL_GetColorKey(s))
print(_sdl2.SDL_SetSurfaceAlphaMod(s, 200), _sdl2.SDL_GetSurfaceAlphaMod(s))
print(_sdl2.SDL_SetSurfaceBlendMode(s, 1), _sdl2.SDL_GetSurfaceBlendMode(s))
d = _sdl2.SDL_CreateRGBSurfaceWithFormat(0, 4, 3, 32, _sdl2.SDL_PIXELFORMAT_RGBA32)
print(_sdl2.SDL_BlitSurface(s, None, d, (0, 0, 4, 3)))
print(_sdl2.SDL_ConvertSurfaceFormat(s, _sdl2.SDL_PIXELFORMAT_RGBA32, 0) is not None)
print(_sdl2.SDL_SetHint("SCUTE_TEST_HINT", "1") >= 0)
print(_sdl2.SDL_GetPerformanceCounter() > 0, _sdl2.SDL_GetPerformanceFrequency() > 0)
try:
    _sdl2.SDL_Delay("x")
except TypeError as e:
    print("type", str(e))
try:
    _sdl2.SDL_Delay(-1)
except OverflowError as e:
    print("neg", str(e))
try:
    _sdl2.SDL_Delay(1 << 40)
except OverflowError as e:
    print("big", str(e))
try:
    _sdl2.SDL_Delay(1 << 70)
except OverflowError as e:
    print("bigint", str(e))
try:
    _sdl2.SDL_FreeSurface(None)
except TypeError as e:
    print("null", str(e))
try:
    _sdl2.SDL_FreeSurface(123)
except TypeError as e:
    print("ptrtype", str(e))
try:
    _sdl2.SDL_SetHint(1, "x")
except TypeError as e:
    print("strtype", str(e))
try:
    _sdl2.SDL_BlitSurface(s, None, s, (0, 0))
except Exception as e:
    print("structarity", type(e).__name__)
_sdl2.SDL_FreeSurface(s)
_sdl2.SDL_FreeSurface(d)
print("done")
`, nil)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	checks := []string{
		"_sdl2 function True",
		"True True",
		"native_pointer (4, 3, 16, 32, 4, 8)",
		"0\n(1, 2, 3, 4)",
		"(None, (0, 0, 4, 3))",
		"1 (None, (1, 1, 2, 1))",
		"0 (0, 4278190335)",
		"0 (0, 200)",
		"0 (0, 1)",
		"(0, (0, 0, 4, 3))",
		"True",
		"True True",
		"type expected int for C integer argument",
		"neg integer out of range for declared C type",
		"big integer out of range for declared C type",
		"bigint integer out of range for declared C type",
		"null null pointer passed for non-nullable parameter",
		"ptrtype expected a native pointer handle or None",
		"strtype expected str for C string argument",
		"structarity",
		"done",
	}
	for _, want := range checks {
		if !strings.Contains(run.stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, run.stdout)
		}
	}
}

func TestFFIExplicitLibraryRootsFailDeterministically(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	empty := t.TempDir()
	run := runNativeLibraryPaths(t, `try:
    import _sdl2
    print("loaded")
except ImportError as exc:
    msg = str(exc)
    print("module", "_sdl2" in msg)
    print("target", "darwin/arm64" in msg or "linux/amd64" in msg or "linux/arm64" in msg or "windows/amd64" in msg or "windows/arm64" in msg)
    print("candidate", "libSDL2" in msg or "SDL2.dll" in msg)
    print("searched", "/" in msg)
    print("loader", len(msg) > 120)
`, []string{empty})
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	for _, want := range []string{"module True", "target True", "candidate True", "searched True", "loader True"} {
		if !strings.Contains(run.stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, run.stdout)
		}
	}
	if strings.Contains(run.stdout, "loaded") {
		t.Fatalf("import unexpectedly succeeded with empty explicit library root:\n%s", run.stdout)
	}
}

func TestFFIMissingSymbolIsExplicitImportError(t *testing.T) {
	requireNativeRuntime(t)
	if native.HostTarget().GOOS != "darwin" && native.HostTarget().GOOS != "linux" {
		t.Skip("test builds a host shared library with clang")
	}
	clang := os.Getenv("SCUTE_CLANG")
	if clang == "" {
		clang = "clang"
	}
	if _, err := exec.LookPath(clang); err != nil {
		t.Skip("clang is required to build the test source library")
	}
	t.Parallel()
	dir := t.TempDir()
	source := filepath.Join(dir, "empty.c")
	if err := os.WriteFile(source, []byte("int scute_ffi_placeholder(void) { return 1; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	candidate := "libSDL2-2.0.0.dylib"
	buildArgs := []string{"-dynamiclib", "-o", filepath.Join(dir, candidate), source}
	if native.HostTarget().GOOS == "linux" {
		candidate = "libSDL2-2.0.so.0"
		buildArgs = []string{"-shared", "-fPIC", "-o", filepath.Join(dir, candidate), source}
	}
	if out, err := exec.Command(clang, buildArgs...).CombinedOutput(); err != nil {
		t.Fatalf("building test library: %v\n%s", err, out)
	}
	run := runNativeLibraryPaths(t, `try:
    import _sdl2
    print("loaded")
except ImportError as exc:
    msg = str(exc)
    print("missing", "missing symbol" in msg, "SDL_Init" in msg, "libSDL2" in msg, "darwin/arm64" in msg or "linux/amd64" in msg or "linux/arm64" in msg)
`, []string{dir})
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr:\n%s", run.status, run.stderr)
	}
	if want := "missing True True True True\n"; run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestFFICrossCompileTargets(t *testing.T) {
	requireCrossCompileToolchain(t)
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := compiler.New().Compile(ctx, compiler.Options{
		Filename: "ffi_cross.py",
		Source:   []byte("import _sdl2\nprint(_sdl2.SDL_GetTicks() >= 0)\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(res.IR.NativeBindings) != 1 || res.IR.NativeBindings[0] != "_sdl2" {
		t.Fatalf("NativeBindings = %v, want [_sdl2]", res.IR.NativeBindings)
	}
	for _, target := range native.SupportedTargets() {
		target := target
		t.Run(target.String(), func(t *testing.T) {
			artifact, err := native.Compile(ctx, res.IR, native.Options{
				Output: filepath.Join(t.TempDir(), "ffi"),
				Target: target.String(),
			})
			if target.GOOS == "linux" && !target.IsHost() {
				if err == nil {
					t.Fatal("cross Linux FFI build succeeded without loader link metadata")
				}
				if !strings.Contains(err.Error(), "dynamic-loader") || !strings.Contains(err.Error(), "not supported") {
					t.Fatalf("error = %v, want clear dynamic-loader cross diagnostic", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Compile(%s): %v", target, err)
			}
			if _, err := os.Stat(artifact.Path); err != nil {
				t.Fatalf("artifact missing: %v", err)
			}
		})
	}
}
