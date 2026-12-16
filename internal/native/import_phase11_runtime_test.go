package native_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
)

func runNativeSearch(t *testing.T, mainDir, mainSource string, searchPaths []string) nativeRun {
	t.Helper()
	main := filepath.Join(mainDir, "main.py")
	if err := os.WriteFile(main, []byte(mainSource), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	res, err := compiler.New().Run(ctx, compiler.Options{
		Filename:    main,
		Source:      []byte(mainSource),
		SearchPaths: searchPaths,
	}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run: %v (stderr: %s)", err, stderr.String())
	}
	if res.HasErrors() {
		t.Fatalf("compile diagnostics: %+v", res.Diagnostics)
	}
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}
}

func TestNativeSysPathContract(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root := filepath.Join(base, "root")
	missing := filepath.Join(base, "missing")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "helper.py"), []byte("VALUE = 41\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := runNativeSearch(t, entry, `import sys
import helper
print(len(sys.path))
print(sys.path[0])
print(sys.path[1])
print(sys.path[2])
print(helper.VALUE)
sys.path[0] = "/mutated"
import helper as again
print(again.VALUE)
print(sys.path[0])
`, []string{missing, root, filepath.Join(root, ".")})
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	entryClean := filepath.Clean(entry)
	rootClean := filepath.Clean(root)
	want := "3\n" + entryClean + "\n" + filepath.Clean(missing) + "\n" + rootClean + "\n41\n41\n/mutated\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestNativeSysModulesIdentityAndOverrides(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"target.py":      "import sys\nVALUE = 1\nSEEN = sys.modules['target'] is not None\n",
		"replacement.py": "VALUE = 99\n",
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := runNativeSearch(t, dir, `import sys
import sys
import math
import importlib
import target
import replacement
print(sys.modules['sys'] is sys)
print(sys.modules['math'] is math)
print(sys.modules['importlib'] is importlib)
print(sys.modules['target'] is target)
print(target.SEEN)
print(sys.modules['__main__'] is not None)
print(sys.modules['__main__'].__name__)
sys.modules['target'] = replacement
import target
print(target.VALUE)
sys.modules['math'] = replacement
import math
print(getattr(math, "VALUE"))
sys.modules['ghost'] = replacement
print(__import__('ghost').VALUE)
`, nil)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	want := "True\nTrue\nTrue\nTrue\nTrue\nTrue\n__main__\n99\n99\n99\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestNativeDynamicImports(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"helper.py":       "VALUE = 5\n",
		"pkg/__init__.py": "VALUE = 1\n",
		"pkg/mod.py":      "VALUE = 2\n",
		"pkg/sub.py":      "VALUE = 3\n",
	}
	for name, source := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := runNativeSearch(t, dir, `import importlib
import builtins
import helper
mod = __import__("helper")
print(mod.VALUE)
mod = __import__("pkg.mod")
print(mod.VALUE)
mod = __import__("pkg.mod", fromlist=["x"])
print(mod.VALUE)
mod = importlib.import_module("helper")
print(mod.VALUE)
mod = importlib.import_module("pkg.mod")
print(mod.VALUE)
mod = importlib.import_module(".sub", "pkg")
print(mod.VALUE)
name = "helper"
mod = __import__(name)
print(mod.VALUE)
mod = importlib.import_module(package="pkg", name="pkg.sub")
print(mod.VALUE)
print(builtins.__import__("helper").VALUE)
builtin_name = "functools"
mod = __import__(builtin_name)
print(mod.__name__)
missing_name = "does_not_exist"
try:
    __import__(missing_name)
except ModuleNotFoundError as exc:
    print("missing", exc.args[0])
try:
    __import__("literal_missing")
except ModuleNotFoundError as exc:
    print("literal", exc.args[0])
try:
    importlib.import_module("literal_missing")
except ModuleNotFoundError as exc:
    print("importlib", exc.args[0])
try:
    __import__("helper", level=1)
except ImportError as exc:
    print("level", exc.args[0])
mod = __import__(name="helper", globals={}, locals={}, fromlist=["x"], level=0)
print(mod.VALUE)
unknown = "not_compiled_anywhere"
try:
    __import__(unknown)
except ImportError as exc:
    print("dynamic", exc.args[0])
escape = "../outside"
try:
    __import__(escape)
except ModuleNotFoundError as exc:
    print("escape", exc.args[0])
try:
    importlib.reload(helper)
except NotImplementedError as exc:
    print("reload", exc.args[0])
importlib.invalidate_caches()
print("ok")
`, nil)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	want := "5\n1\n2\n5\n2\n3\n5\n3\n5\nfunctools\n" +
		"missing No module named 'does_not_exist'\n" +
		"literal No module named 'literal_missing'\n" +
		"importlib No module named 'literal_missing'\n" +
		"level non-zero relative import level is not supported yet\n" +
		"5\n" +
		"dynamic No module named 'not_compiled_anywhere'\n" +
		"escape No module named '../outside'\n" +
		"reload importlib.reload is not supported by Scute native artifacts\n" +
		"ok\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestNativePackageAllStarImport(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"extra.py":  "IMPORTED = 3\n",
		"helper.py": "from extra import IMPORTED\nVALUE = 1\n_hidden = 2\nother = 4\n__all__ = ['VALUE', '_hidden', 'IMPORTED']\n",
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := runNativeSearch(t, dir, `from helper import *
print(VALUE, _hidden, IMPORTED)
import helper
print(helper.__all__)
`, nil)
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	want := "1 2 3\n['VALUE', '_hidden', 'IMPORTED']\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestNativeNamespacePackagePortions(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root1 := filepath.Join(base, "root1")
	root2 := filepath.Join(base, "root2")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, source := range map[string]string{
		filepath.Join(root1, "ns", "a.py"): "VALUE = 1\n",
		filepath.Join(root2, "ns", "b.py"): "VALUE = 2\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := runNativeSearch(t, entry, `import ns
import ns.a
import ns.b
print(len(ns.__path__))
print(ns.__path__[0])
print(ns.__path__[1])
print(ns.a.VALUE, ns.b.VALUE)
`, []string{root1, root2})
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	want := "2\n" + filepath.Join(root1, "ns") + "\n" + filepath.Join(root2, "ns") + "\n1 2\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

func TestNativeInstalledPackageFromSearchRoot(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root := filepath.Join(base, "site-packages")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"installed/__init__.py": "from .sub import VALUE\n__all__ = ['VALUE', '_private']\n_private = 9\n",
		"installed/sub.py":      "VALUE = 11\n",
	}
	for name, source := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := runNativeSearch(t, entry, `import installed
from installed import *
print(installed.VALUE, VALUE, _private)
print(installed.__path__[0])
`, []string{root})
	if run.status != 0 {
		t.Fatalf("exit = %d, stderr = %s", run.status, run.stderr)
	}
	want := "11 11 9\n" + filepath.Join(root, "installed") + "\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}
