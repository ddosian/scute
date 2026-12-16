package compiler_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

func TestProgramSearchPathContract(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root1 := filepath.Join(base, "root1")
	root2 := filepath.Join(base, "root2")
	missing := filepath.Join(base, "missing")
	for _, dir := range []string{entry, root1, root2} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTreeModule(t, root2, "helper.py", "VALUE = 7\n")

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: filepath.Join(entry, "main.py"),
		Source:   []byte("import helper\nprint(helper.VALUE)\n"),
		// Duplicate, trailing, relative and missing roots must be handled
		// deterministically: cleaned, deduplicated, missing roots tolerated.
		SearchPaths: []string{
			missing,
			root2,
			root2,
			filepath.Join(root2, "."),
			root2 + string(filepath.Separator),
		},
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	want := []string{filepath.Clean(entry), filepath.Clean(missing), filepath.Clean(root2)}
	if !slices.Equal(res.IR.SearchPaths, want) {
		t.Errorf("SearchPaths = %q, want %q", res.IR.SearchPaths, want)
	}
	if got, want := moduleNamed(t, res, "helper").File, filepath.Join(root2, "helper.py"); got != want {
		t.Errorf("helper file = %q, want %q", got, want)
	}
}

func TestSearchPathEntryDirectoryDeduplicatesAgainstExplicitRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "helper.py", "VALUE = 1\n")
	res, err := compileWithSearchPaths(t, dir, []string{dir, filepath.Join(dir, ".")}, "import helper\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	if want := []string{filepath.Clean(dir)}; !slices.Equal(res.IR.SearchPaths, want) {
		t.Errorf("SearchPaths = %q, want %q", res.IR.SearchPaths, want)
	}
}

func TestStaticAllExports(t *testing.T) {
	t.Parallel()

	t.Run("all includes underscore and imported names", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "extra.py", "IMPORTED = 3\n")
		writeTreeModule(t, dir, "helper.py",
			"from extra import IMPORTED\nVALUE = 1\n_hidden = 2\nother = 4\n__all__ = [\"VALUE\", \"_hidden\", \"IMPORTED\"]\n")
		res, err := compileInDir(t, dir, "from helper import *\nprint(VALUE, _hidden, IMPORTED)\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics: %+v", res.Diagnostics)
		}
		helper := moduleNamed(t, res, "helper")
		if !helper.HasAll {
			t.Fatal("helper ModuleInfo.HasAll is false")
		}
		if want := []string{"VALUE", "_hidden", "IMPORTED"}; !slices.Equal(helper.All, want) {
			t.Errorf("helper.All = %q, want %q", helper.All, want)
		}
		if !slices.Contains(helper.Exports, "__all__") {
			t.Errorf("helper.Exports = %q, want __all__ as a normal module global", helper.Exports)
		}
		main := moduleNamed(t, res, "__main__")
		for _, name := range []string{"VALUE", "_hidden", "IMPORTED"} {
			if !slices.Contains(main.Exports, name) {
				t.Errorf("main exports = %q, missing star import %q", main.Exports, name)
			}
		}
		if slices.Contains(main.Exports, "other") {
			t.Errorf("main exports = %q, star import included name outside __all__", main.Exports)
		}
	})

	t.Run("tuple __all__ is honored", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "helper.py", "A = 1\nB = 2\n__all__ = ('B',)\n")
		res, err := compileInDir(t, dir, "from helper import *\nprint(B)\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics: %+v", res.Diagnostics)
		}
		helper := moduleNamed(t, res, "helper")
		if !slices.Equal(helper.All, []string{"B"}) {
			t.Errorf("helper.All = %q, want [B]", helper.All)
		}
		main := moduleNamed(t, res, "__main__")
		if slices.Contains(main.Exports, "A") {
			t.Errorf("main exports = %q, star import ignored __all__", main.Exports)
		}
	})

	t.Run("empty __all__ imports nothing", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "helper.py", "A = 1\n__all__ = []\n")
		res, err := compileInDir(t, dir, "from helper import *\nprint(1)\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics: %+v", res.Diagnostics)
		}
		helper := moduleNamed(t, res, "helper")
		if !helper.HasAll || len(helper.All) != 0 {
			t.Errorf("helper HasAll/All = %v/%q, want true/empty", helper.HasAll, helper.All)
		}
		main := moduleNamed(t, res, "__main__")
		if slices.Contains(main.Exports, "A") {
			t.Errorf("main exports = %q, want no star-imported names", main.Exports)
		}
	})

	t.Run("missing __all__ name is diagnosed", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "helper.py", "A = 1\n__all__ = [\"A\", \"missing\"]\n")
		res, err := compileInDir(t, dir, "from helper import *\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if !res.HasErrors() {
			t.Fatal("Compile accepted __all__ with a missing name")
		}
		found := false
		for _, diag := range res.Diagnostics {
			if diag.Code == compiler.CodeImportAllNotFound &&
				strings.Contains(diag.Message, `"missing"`) &&
				strings.Contains(diag.Message, "__all__") {
				found = true
			}
		}
		if !found {
			t.Fatalf("diagnostics = %+v, want IMP007 naming missing __all__ export", res.Diagnostics)
		}
	})

	t.Run("absent __all__ keeps public exports only", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "helper.py", "A = 1\n_hidden = 2\n")
		res, err := compileInDir(t, dir, "from helper import *\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics: %+v", res.Diagnostics)
		}
		helper := moduleNamed(t, res, "helper")
		if helper.HasAll {
			t.Error("helper.HasAll = true for module without __all__")
		}
		main := moduleNamed(t, res, "__main__")
		if !slices.Contains(main.Exports, "A") || slices.Contains(main.Exports, "_hidden") {
			t.Errorf("main exports = %q, want A without _hidden", main.Exports)
		}
	})
}

func TestNamespacePackageExposesAllPortions(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root1 := filepath.Join(base, "root1")
	root2 := filepath.Join(base, "root2")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, root1, "ns/a.py", "VALUE = 1\n")
	writeTreeModule(t, root2, "ns/b.py", "VALUE = 2\n")

	res, err := compileWithSearchPaths(t, entry, []string{root1, root2},
		"import ns.a\nimport ns.b\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	ns := moduleNamed(t, res, "ns")
	want := []string{filepath.Join(root1, "ns"), filepath.Join(root2, "ns")}
	if !slices.Equal(ns.PackagePaths, want) {
		t.Errorf("ns PackagePaths = %q, want %q", ns.PackagePaths, want)
	}
	if ns.PackagePath != want[0] {
		t.Errorf("ns PackagePath = %q, want primary %q", ns.PackagePath, want[0])
	}
}

func TestDynamicImportStaticDiscovery(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "helper.py", "VALUE = 1\n")
	writeTreeModule(t, dir, "pkg/__init__.py", "VALUE = 2\n")
	writeTreeModule(t, dir, "pkg/mod.py", "VALUE = 3\n")
	writeTreeModule(t, dir, "pkg/sub.py", "VALUE = 4\n")

	res, err := compileInDir(t, dir, `import importlib
__import__("helper")
importlib.import_module("pkg.mod")
importlib.import_module(".sub", "pkg")
__import__("pkg", fromlist=["sub"])
`)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	for _, name := range []string{"helper", "pkg", "pkg.mod", "pkg.sub", "importlib"} {
		moduleNamed(t, res, name)
	}
}

func TestDynamicImportLiteralRejectsTraversalAndDefersMissing(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, base, "outside.py", "SECRET = 1\n")

	t.Run("traversal literal is rejected at compile time", func(t *testing.T) {
		t.Parallel()
		res, err := compileWithSearchPaths(t, entry, nil, "__import__(\"../outside\")\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if !res.HasErrors() {
			t.Fatal("Compile accepted a traversal dynamic import literal")
		}
		found := false
		for _, diag := range res.Diagnostics {
			if diag.Code == compiler.CodeModuleNotFound &&
				strings.Contains(diag.Message, `cannot find module "../outside"`) {
				found = true
			}
		}
		if !found {
			t.Fatalf("diagnostics = %+v, want IMP001 naming ../outside", res.Diagnostics)
		}
	})

	t.Run("missing literal is deferred to runtime", func(t *testing.T) {
		t.Parallel()
		for _, source := range []string{
			"__import__(\"missing_mod\")\n",
			"import importlib\nimportlib.import_module(\"missing_mod\")\n",
		} {
			res, err := compileWithSearchPaths(t, entry, nil, source)
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if res.HasErrors() {
				t.Fatalf("Compile %q diagnostics = %+v, want runtime ModuleNotFoundError", source, res.Diagnostics)
			}
			for _, info := range res.IR.Modules {
				if info.Name == "missing_mod" {
					t.Fatal("missing module was compiled into the artifact")
				}
			}
		}
	})
}

func TestInstalledPurePackageFromSearchRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root := filepath.Join(base, "site-packages")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, root, "installed/__init__.py",
		"from .sub import VALUE\n__all__ = [\"VALUE\", \"_private\"]\n_private = 9\n")
	writeTreeModule(t, root, "installed/sub.py", "VALUE = 11\n")
	res, err := compileWithSearchPaths(t, entry, []string{root}, "import installed\nprint(installed.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	moduleNamed(t, res, "installed")
	moduleNamed(t, res, "installed.sub")
	if got, want := moduleNamed(t, res, "installed").PackagePath, filepath.Join(root, "installed"); got != want {
		t.Errorf("installed PackagePath = %q, want %q", got, want)
	}
}
