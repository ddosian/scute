package integration_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBinaryInstalledPackageSearchRootAndSysPath(t *testing.T) {
	base := t.TempDir()
	libDir := filepath.Join(base, "site-packages")
	missingDir := filepath.Join(base, "missing")
	writeIntegrationTree(t, libDir, map[string]string{
		"installed_pkg/__init__.py": "from .sub import VALUE\n__all__ = ['VALUE']\n",
		"installed_pkg/sub.py":      "VALUE = 17\n",
	})
	mainDir := filepath.Join(base, "entry")
	if err := os.MkdirAll(mainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(mainDir, "main.py")
	source := "import sys\nimport installed_pkg\nfrom installed_pkg import *\nprint(installed_pkg.VALUE, VALUE)\nprint(len(sys.path))\n"
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("explicit duplicate roots with missing root", func(t *testing.T) {
		stdout, stderr, exit := runCLI(t, "", "run",
			"-I", missingDir, "-I", libDir, "--import-path="+libDir, main)
		if exit != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr)
		}
		if want := "17 17\n3\n"; stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("PYTHONPATH search root", func(t *testing.T) {
		sep := string(os.PathListSeparator)
		stdout, stderr, exit := runCLIWithEnv(t, "", map[string]string{
			"PYTHONPATH": missingDir + sep + libDir + sep + libDir,
		}, "run", main)
		if exit != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr)
		}
		if want := "17 17\n3\n"; stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})
}

func TestBinaryDynamicImportLiteralAndConfinement(t *testing.T) {
	dir := t.TempDir()
	writeIntegrationTree(t, dir, map[string]string{
		"helper.py": "VALUE = 23\n",
	})
	main := filepath.Join(dir, "main.py")
	source := `import importlib
mod = __import__("helper")
print(mod.VALUE)
print(importlib.import_module("helper").VALUE)
name = "../outside"
try:
    __import__(name)
except ModuleNotFoundError as exc:
    print("rejected", exc.args[0])
`
	if err := os.WriteFile(main, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, exit := runCLI(t, "", "run", main)
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %q", exit, stderr)
	}
	if want := "23\n23\nrejected No module named '../outside'\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}

	traversal := filepath.Join(t.TempDir(), "traversal.py")
	if err := os.WriteFile(traversal, []byte("__import__(\"../secret\")\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, exit = runCLI(t, "", "run", traversal)
	if exit != 1 {
		t.Fatalf("traversal exit = %d, want 1; stderr = %q", exit, stderr)
	}
	if !strings.Contains(stderr, "error[IMP001]") || !strings.Contains(stderr, "cannot find module \"../secret\"") {
		t.Errorf("stderr = %q, want IMP001 rejecting traversal", stderr)
	}
}
