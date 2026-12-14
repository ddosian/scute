package integration_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// isolatedEnv returns a copy of the process environment with TMPDIR pointing
// at tmp and SCUTE_KEEP_TEMP cleared so leftover build directories are visible.
func isolatedEnv(tmp string) []string {
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "TMPDIR=") || strings.HasPrefix(entry, "SCUTE_KEEP_TEMP=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "TMPDIR="+tmp)
}

func runCLIInEnv(t *testing.T, tmp string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(scuteBin, args...)
	cmd.Env = isolatedEnv(tmp)
	out, err := cmd.CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return string(out), exitErr.ExitCode()
		}
		t.Fatalf("running scute %v: %v\n%s", args, err, out)
	}
	return string(out), 0
}

func assertTempDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) != 0 {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("temporary build directories were not cleaned up: %v", names)
	}
}

func TestBinaryRunCleansTemporaryBuildDirectory(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "main.py")
	if err := os.WriteFile(source, []byte("print('clean')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, exit := runCLIInEnv(t, tmp, "run", source)
	if exit != 0 {
		t.Fatalf("exit = %d, output = %s", exit, out)
	}
	if !strings.Contains(out, "clean\n") {
		t.Fatalf("output = %q, want program output", out)
	}
	assertTempDirEmpty(t, tmp)
}

func TestBinaryRunCleansTemporaryBuildDirectoryOnProgramFailure(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "main.py")
	if err := os.WriteFile(source, []byte("raise ValueError('boom')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, exit := runCLIInEnv(t, tmp, "run", source)
	if exit != 1 {
		t.Fatalf("exit = %d, want 1; output = %s", exit, out)
	}
	assertTempDirEmpty(t, tmp)
}

func TestBinaryCompileCleansTemporaryBuildDirectory(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "main.py")
	if err := os.WriteFile(source, []byte("print('compiled')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "main")
	out, exit := runCLIInEnv(t, tmp, "compile", source, "-o", output)
	if exit != 0 {
		t.Fatalf("exit = %d, output = %s", exit, out)
	}
	assertTempDirEmpty(t, tmp)
}
