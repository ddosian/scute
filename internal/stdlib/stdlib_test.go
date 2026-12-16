package stdlib

import (
	"strings"
	"testing"
)

// TestPurePythonModules checks that every pure-Python module is registered and
// has embedded source, and that native modules do not claim pure sources.
func TestPurePythonModules(t *testing.T) {
	t.Parallel()

	for name, file := range pureSources {
		module, ok := Lookup(name)
		if !ok {
			t.Fatalf("%s: registered source but no module descriptor", name)
		}
		if !module.PurePython {
			t.Errorf("%s: module descriptor does not mark pure Python", name)
		}
		if len(module.Entries) != 0 {
			t.Errorf("%s: pure module has %d hand-written entries, want 0", name, len(module.Entries))
		}
		source, ok := Source(name)
		if !ok {
			t.Fatalf("%s: Source reported no embedded file (%s)", name, file)
		}
		if len(source) == 0 {
			t.Errorf("%s: embedded source is empty", name)
		}
		if !strings.HasPrefix(string(source), "# "+name+" --") {
			t.Errorf("%s: embedded source does not start with its pinned header", name)
		}
	}

	if _, ok := Source("math"); ok {
		t.Error("math: native module must not expose pure-Python source")
	}
	if math, ok := Lookup("math"); !ok || math.PurePython {
		t.Error("math: native module reported as pure Python")
	}
	for _, module := range modules {
		if !module.PurePython {
			continue
		}
		if _, ok := Source(module.Name); !ok {
			t.Errorf("%s: marked pure Python but has no embedded source", module.Name)
		}
	}
	if source, ok := Source("__missing__"); ok || source != nil {
		t.Error("unknown module exposed source")
	}
}

// TestEmbeddedPackageMetadata checks that embedded packages are registered
// with deterministic pseudo-paths and dotted submodules resolve through
// Lookup, IsBuiltin, Source and SourceFile.
func TestEmbeddedPackageMetadata(t *testing.T) {
	t.Parallel()

	pkg, ok := Lookup("collections")
	if !ok {
		t.Fatal("collections is not registered")
	}
	if !pkg.PurePython || !pkg.IsPackage {
		t.Fatalf("collections flags = pure:%v package:%v, want both true", pkg.PurePython, pkg.IsPackage)
	}
	if got, want := pkg.PackagePath(), "<stdlib>/collections"; got != want {
		t.Errorf("collections PackagePath() = %q, want %q", got, want)
	}
	if got, want := mustSourceFile(t, "collections"), "<stdlib>/collections/__init__.py"; got != want {
		t.Errorf("collections SourceFile = %q, want %q", got, want)
	}
	if got, want := mustSourceFile(t, "collections.abc"), "<stdlib>/collections/abc.py"; got != want {
		t.Errorf("collections.abc SourceFile = %q, want %q", got, want)
	}
	sub, ok := Lookup("collections.abc")
	if !ok {
		t.Fatal("collections.abc is not registered")
	}
	if !sub.PurePython || sub.IsPackage {
		t.Fatalf("collections.abc flags = pure:%v package:%v, want pure module", sub.PurePython, sub.IsPackage)
	}
	if sub.PackagePath() != "" {
		t.Errorf("plain submodule PackagePath() = %q, want empty", sub.PackagePath())
	}
	if !IsBuiltin("collections.abc") {
		t.Error("IsBuiltin(collections.abc) = false, want true")
	}
	if source, ok := Source("collections.abc"); !ok || len(source) == 0 {
		t.Error("Source(collections.abc) did not return embedded source")
	}
	if file, ok := SourceFile("math"); ok || file != "" {
		t.Errorf("SourceFile(math) = %q, %v, want missing", file, ok)
	}
	if got, want := mustSourceFile(t, "abc"), "<stdlib>/abc.py"; got != want {
		t.Errorf("abc SourceFile = %q, want %q", got, want)
	}
}

func mustSourceFile(t *testing.T, name string) string {
	t.Helper()
	file, ok := SourceFile(name)
	if !ok {
		t.Fatalf("SourceFile(%q) reported no embedded file", name)
	}
	return file
}
