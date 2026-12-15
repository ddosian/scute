package native

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ddosian/scute/internal/ir"
)

//go:embed runtime/*.s support/libSystem.tbd support/kernel32_amd64.lib support/kernel32_arm64.lib
var nativeAssets embed.FS

// UnsupportedError reports a construct the native backend does not implement.
type UnsupportedError struct{ Err error }

// Error implements error.
func (e *UnsupportedError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying diagnostic.
func (e *UnsupportedError) Unwrap() error { return e.Err }

// Options configures a native build.
type Options struct {
	// Output is the executable path. When empty, Compile writes to a temporary
	// directory and returns its path.
	Output string
	// Clang is the compiler driver. Empty means SCUTE_CLANG or "clang".
	Clang string
	// Target selects the executable target as GOOS/GOARCH. Empty means the
	// host target.
	Target string
}

// Artifact is a native executable.
type Artifact struct {
	Path    string
	TempDir string
}

// EmitLLVM lowers a verified program to textual LLVM IR without invoking
// clang or touching the filesystem. It is the fast half of [Compile] used by
// pipeline tests and fuzz targets.
func EmitLLVM(program *ir.Program) (string, error) {
	return emit(program)
}

// Compile lowers program to LLVM IR, links the target runtime and writes a
// native executable.
func Compile(ctx context.Context, program *ir.Program, opts Options) (Artifact, error) {
	if err := ctx.Err(); err != nil {
		return Artifact{}, err
	}
	target, err := ParseTarget(opts.Target)
	if err != nil {
		return Artifact{}, err
	}
	text, err := EmitLLVM(program)
	if err != nil {
		return Artifact{}, err
	}
	dir, err := os.MkdirTemp("", "scute-native-")
	if err != nil {
		return Artifact{}, fmt.Errorf("native: creating build directory: %w", err)
	}
	cleanup := opts.Output == ""
	if !cleanup && os.Getenv("SCUTE_KEEP_TEMP") == "" {
		defer os.RemoveAll(dir)
	}
	if os.Getenv("SCUTE_KEEP_TEMP") != "" {
		fmt.Fprintln(os.Stderr, "scute-native:", dir)
	}
	runtimeName := target.runtimeName()
	runtimeAssembly, err := nativeAssets.ReadFile("runtime/" + runtimeName)
	if err != nil {
		os.RemoveAll(dir)
		return Artifact{}, fmt.Errorf("native: no assembly runtime for %s (expected runtime/%s)", target, runtimeName)
	}
	if err := os.WriteFile(filepath.Join(dir, "runtime.s"), runtimeAssembly, 0o644); err != nil {
		os.RemoveAll(dir)
		return Artifact{}, err
	}
	irPath := filepath.Join(dir, "module.ll")
	if err := os.WriteFile(irPath, []byte(text), 0o644); err != nil {
		os.RemoveAll(dir)
		return Artifact{}, err
	}
	if target != HostTarget() {
		if err := writeCrossLinkSupport(target, dir); err != nil {
			os.RemoveAll(dir)
			return Artifact{}, err
		}
	}
	output := opts.Output
	if output == "" {
		output = filepath.Join(dir, "program")
	}
	// Windows linkers conventionally produce .exe files. Pass an explicit
	// .exe name so the path we report is the file that was actually written,
	// regardless of how the local linker treats extensionless /OUT paths.
	if target.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(output), ".exe") {
		output += ".exe"
	}
	clang := opts.Clang
	if clang == "" {
		clang = os.Getenv("SCUTE_CLANG")
	}
	if clang == "" {
		clang = "clang"
	}
	args, err := clangArgs(target, HostTarget(), output, irPath, filepath.Join(dir, "runtime.s"), dir)
	if err != nil {
		os.RemoveAll(dir)
		return Artifact{}, err
	}
	cmd := exec.CommandContext(ctx, clang, args...)
	var diagnostics bytes.Buffer
	cmd.Stdout = &diagnostics
	cmd.Stderr = &diagnostics
	if err := cmd.Run(); err != nil {
		os.RemoveAll(dir)
		return Artifact{}, fmt.Errorf("native: clang failed: %w\n%s", err, diagnostics.String())
	}
	if err := os.Chmod(output, 0o755); err != nil {
		os.RemoveAll(dir)
		return Artifact{}, err
	}
	if cleanup {
		// The caller owns the temporary directory through the artifact.
		return Artifact{Path: output, TempDir: dir}, nil
	}
	return Artifact{Path: output}, nil
}

func writeCrossLinkSupport(target Target, dir string) error {
	var assetName, outputName string
	switch target.GOOS {
	case "darwin":
		assetName = "support/libSystem.tbd"
		outputName = "libSystem.tbd"
	case "windows":
		assetName = "support/kernel32_" + target.GOARCH + ".lib"
		outputName = "kernel32.lib"
	default:
		return nil
	}
	data, err := nativeAssets.ReadFile(assetName)
	if err != nil {
		return fmt.Errorf("native: reading cross-link support for %s: %w", target, err)
	}
	if err := os.WriteFile(filepath.Join(dir, outputName), data, 0o644); err != nil {
		return fmt.Errorf("native: writing cross-link support for %s: %w", target, err)
	}
	return nil
}

func clangArgs(target, host Target, output, irPath, runtimePath, supportDir string) ([]string, error) {
	triple := target.llvmTriple()
	if triple == "" {
		return nil, fmt.Errorf("native: linking is not supported on %s", target)
	}
	cross := target != host
	args := []string{"-O2", "-nostdlib", "-w"}
	if cross {
		args = append(args, "-target", triple, "-fuse-ld=lld")
	}
	args = append(args, "-o", output, irPath, runtimePath)
	switch target.GOOS {
	case "darwin":
		args = append(args, "-Wl,-e,_start")
		if cross {
			// Non-macOS hosts have no SDK. ld64.lld still needs an
			// LC_LOAD_DYLIB for libSystem; a stub TBD supplies the install
			// name without any SDK dependency.
			args = append(args, "-L"+supportDir)
		}
		args = append(args, "-lSystem")
	case "linux":
		args = append(args, "-Wl,-e,_start")
	case "windows":
		args = append(args, "-Wl,/entry:scute_start", "-Wl,/subsystem:console")
		if cross {
			// Cross-linking has no Windows SDK. Use the embedded minimal
			// import library for the five kernel32 imports the runtime uses.
			args = append(args, "-Wl,-libpath:"+supportDir)
		}
		// Pass kernel32.lib through to the linker. A bare .lib argument is
		// treated as an input file by clang and checked in the current
		// directory instead of the toolchain's library search paths.
		args = append(args, "-Wl,kernel32.lib")
	default:
		return nil, fmt.Errorf("native: linking is not supported on %s", target)
	}
	return args, nil
}
