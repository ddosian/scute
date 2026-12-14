package native

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestEntryStackAlignment checks that the assembly entry point establishes the
// platform ABI stack alignment before calling generated LLVM code. On x86-64
// Darwin, _start is entered with rsp%16 == 8; calling _main without aligning
// makes LLVM spill aligned XMM values with movaps on a misaligned stack, which
// faults on Intel hardware even though Rosetta happens to tolerate it.
func TestEntryStackAlignment(t *testing.T) {
	t.Parallel()

	if runtime.GOARCH != "amd64" || (runtime.GOOS != "darwin" && runtime.GOOS != "linux") {
		t.Skip("entry alignment probe is for x86-64 Darwin and Linux")
	}
	clang := os.Getenv("SCUTE_CLANG")
	if clang == "" {
		clang = "clang"
	}
	if _, err := exec.LookPath(clang); err != nil {
		t.Skipf("clang is unavailable: %v", err)
	}

	runtimeName := runtime.GOOS + "_" + runtime.GOARCH + ".s"
	runtimeAssembly, err := runtimeFiles.ReadFile("runtime/" + runtimeName)
	if err != nil {
		t.Fatalf("reading runtime %s: %v", runtimeName, err)
	}

	probeSymbol := "scute_probe_stack"
	if runtime.GOOS == "darwin" {
		probeSymbol = "_" + probeSymbol
	}
	probe := ".text\n.globl " + probeSymbol + "\n" +
		probeSymbol + ":\n" +
		"    movq %rsp, %rax\n" +
		"    addq $8, %rax\n" +
		"    andq $15, %rax\n" +
		"    ret\n"
	module := `declare i64 @scute_probe_stack()

define i64 @scute_float_binary(i64 %op, i64 %left, i64 %right) {
entry:
  ret i64 3
}

define i64 @scute_float_compare(i64 %op, i64 %left, i64 %right) {
entry:
  ret i64 2
}

define ptr @scute_float_repr(i64 %bits) {
entry:
  ret ptr null
}

define i32 @main() {
entry:
  %misaligned = call i64 @scute_probe_stack()
  %status = trunc i64 %misaligned to i32
  ret i32 %status
}
`
	dir := t.TempDir()
	runtimePath := filepath.Join(dir, "runtime.s")
	probePath := filepath.Join(dir, "probe.s")
	modulePath := filepath.Join(dir, "module.ll")
	output := filepath.Join(dir, "program")
	for _, file := range []struct {
		path     string
		contents []byte
	}{
		{runtimePath, runtimeAssembly},
		{probePath, []byte(probe)},
		{modulePath, []byte(module)},
	} {
		if err := os.WriteFile(file.path, file.contents, 0o644); err != nil {
			t.Fatalf("writing %s: %v", file.path, err)
		}
	}

	args := []string{"-nostdlib", "-w", "-o", output, modulePath, runtimePath, probePath}
	switch runtime.GOOS {
	case "darwin":
		args = append(args, "-Wl,-e,_start", "-lSystem")
	case "linux":
		args = append(args, "-Wl,-e,_start")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, clang, args...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compiling alignment probe: %v\n%s", err, out)
	}

	run := exec.CommandContext(ctx, output)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("entry stack is misaligned: probe exit error %v (output %q)", err, out)
	}
}
