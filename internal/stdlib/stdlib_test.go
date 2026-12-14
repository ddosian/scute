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
