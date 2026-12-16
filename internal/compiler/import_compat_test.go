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

func compileWithSearchPaths(t *testing.T, entryDir string, searchPaths []string, mainSource string) (compiler.Result, error) {
	t.Helper()
	return compiler.New().Compile(context.Background(), compiler.Options{
		Filename:    filepath.Join(entryDir, "main.py"),
		Source:      []byte(mainSource),
		SearchPaths: searchPaths,
	})
}

func TestMultiPortionNamespaceImportsAcrossSearchRoots(t *testing.T) {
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
		"import ns.a\nimport ns.b\nprint(ns.a.VALUE + ns.b.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}

	ns := moduleNamed(t, res, "ns")
	if !ns.IsPackage {
		t.Error("namespace package ns is not marked as a package")
	}
	// PackagePath keeps the deterministic primary portion while PackagePaths
	// lists every namespace portion in search-path order for runtime __path__.
	if want := filepath.Join(root1, "ns"); ns.PackagePath != want {
		t.Errorf("ns PackagePath = %q, want primary portion %q", ns.PackagePath, want)
	}
	if want := []string{filepath.Join(root1, "ns"), filepath.Join(root2, "ns")}; !slices.Equal(ns.PackagePaths, want) {
		t.Errorf("ns PackagePaths = %q, want %q", ns.PackagePaths, want)
	}
	if got, want := moduleNamed(t, res, "ns.a").File, filepath.Join(root1, "ns", "a.py"); got != want {
		t.Errorf("ns.a file = %q, want %q", got, want)
	}
	if got, want := moduleNamed(t, res, "ns.b").File, filepath.Join(root2, "ns", "b.py"); got != want {
		t.Errorf("ns.b file = %q, want %q", got, want)
	}
}

func TestNestedNamespaceSubpackageSearchesAllPortions(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root1 := filepath.Join(base, "root1")
	root2 := filepath.Join(base, "root2")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, root1, "ns/sub/x.py", "VALUE = 1\n")
	writeTreeModule(t, root2, "ns/sub/y.py", "VALUE = 2\n")

	res, err := compileWithSearchPaths(t, entry, []string{root1, root2},
		"import ns.sub.x\nimport ns.sub.y\nprint(ns.sub.x.VALUE + ns.sub.y.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}

	sub := moduleNamed(t, res, "ns.sub")
	if !sub.IsPackage {
		t.Error("nested namespace package ns.sub is not marked as a package")
	}
	if want := filepath.Join(root1, "ns", "sub"); sub.PackagePath != want {
		t.Errorf("ns.sub PackagePath = %q, want primary portion %q", sub.PackagePath, want)
	}
	if want := []string{filepath.Join(root1, "ns", "sub"), filepath.Join(root2, "ns", "sub")}; !slices.Equal(sub.PackagePaths, want) {
		t.Errorf("ns.sub PackagePaths = %q, want %q", sub.PackagePaths, want)
	}
	if got, want := moduleNamed(t, res, "ns.sub.x").File, filepath.Join(root1, "ns", "sub", "x.py"); got != want {
		t.Errorf("ns.sub.x file = %q, want %q", got, want)
	}
	if got, want := moduleNamed(t, res, "ns.sub.y").File, filepath.Join(root2, "ns", "sub", "y.py"); got != want {
		t.Errorf("ns.sub.y file = %q, want %q", got, want)
	}
}

func TestNamespacePortionOrderIsDeterministic(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root1 := filepath.Join(base, "root1")
	root2 := filepath.Join(base, "root2")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, root1, "ns/mod.py", "VALUE = 1\n")
	writeTreeModule(t, root2, "ns/mod.py", "VALUE = 2\n")

	compile := func(paths []string) string {
		t.Helper()
		res, err := compileWithSearchPaths(t, entry, paths, "import ns.mod\nprint(ns.mod.VALUE)\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics: %+v", res.Diagnostics)
		}
		for _, info := range res.IR.Modules {
			if info.Name == "ns.mod" {
				return info.File
			}
		}
		t.Fatal("module ns.mod not compiled")
		return ""
	}

	forward := compile([]string{root1, root2})
	if want := filepath.Join(root1, "ns", "mod.py"); forward != want {
		t.Errorf("root1-first ns.mod file = %q, want %q", forward, want)
	}
	if again := compile([]string{root1, root2}); again != forward {
		t.Errorf("repeat compile ns.mod file = %q, want deterministic %q", again, forward)
	}
	reverse := compile([]string{root2, root1})
	if want := filepath.Join(root2, "ns", "mod.py"); reverse != want {
		t.Errorf("root2-first ns.mod file = %q, want %q", reverse, want)
	}
}

func TestRegularPackageInLaterRootWinsOverNamespacePortion(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root1 := filepath.Join(base, "root1")
	root2 := filepath.Join(base, "root2")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, root1, "ns/a.py", "VALUE = 1\n")
	writeTreeModule(t, root2, "ns/__init__.py", "VALUE = 2\n")
	writeTreeModule(t, root2, "ns/b.py", "VALUE = 3\n")

	res, err := compileWithSearchPaths(t, entry, []string{root1, root2}, "import ns\nimport ns.b\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	ns := moduleNamed(t, res, "ns")
	if want := filepath.Join(root2, "ns"); ns.PackagePath != want {
		t.Errorf("ns __path__ = %q, want regular package %q", ns.PackagePath, want)
	}
	if got, want := moduleNamed(t, res, "ns.b").File, filepath.Join(root2, "ns", "b.py"); got != want {
		t.Errorf("ns.b file = %q, want %q", got, want)
	}

	// The regular package replaces the namespace portions entirely, so a file
	// from the earlier namespace portion is not visible.
	missing, err := compileWithSearchPaths(t, entry, []string{root1, root2}, "import ns.a\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !missing.HasErrors() {
		t.Fatal("Compile resolved ns.a from a namespace portion shadowed by a regular package")
	}
	if missing.Diagnostics[0].Code != compiler.CodeModuleNotFound {
		t.Errorf("diagnostics = %+v, want IMP001", missing.Diagnostics)
	}
}

func TestModuleFileInLaterRootWinsOverNamespacePortion(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	root1 := filepath.Join(base, "root1")
	root2 := filepath.Join(base, "root2")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, root1, "ns/a.py", "VALUE = 1\n")
	writeTreeModule(t, root2, "ns.py", "VALUE = 9\n")

	res, err := compileWithSearchPaths(t, entry, []string{root1, root2}, "import ns\nprint(ns.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	ns := moduleNamed(t, res, "ns")
	if ns.IsPackage {
		t.Error("ns resolved to a module file, so it must not be marked as a package")
	}
	if got, want := ns.File, filepath.Join(root2, "ns.py"); got != want {
		t.Errorf("ns file = %q, want %q", got, want)
	}
}

func TestNativeExtensionModuleIsDiagnosed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		file string
	}{
		{"exact .so", "native.so"},
		{"exact .pyd", "native.pyd"},
		{"exact .dylib", "native.dylib"},
		{"cpython tagged .so", "native.cpython-312-darwin.so"},
		{"abi3 tagged .so", "native.abi3.so"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeTreeModule(t, dir, tc.file, "")
			res, err := compileInDir(t, dir, "import native\n")
			if err != nil {
				t.Fatalf("Compile returned an operational error: %v", err)
			}
			if !res.HasErrors() {
				t.Fatal("Compile accepted an import that resolves only to a native extension")
			}
			if len(res.Diagnostics) != 1 {
				t.Fatalf("diagnostics = %+v, want one IMP006", res.Diagnostics)
			}
			diag := res.Diagnostics[0]
			if diag.Code != compiler.CodeNativeExtensionUnsupported {
				t.Errorf("code = %s, want %s", diag.Code, compiler.CodeNativeExtensionUnsupported)
			}
			wantPath := filepath.Join(dir, tc.file)
			for _, want := range []string{`"native"`, wantPath, "native extension", "not supported yet"} {
				if !strings.Contains(diag.Message, want) {
					t.Errorf("message = %q, want substring %q", diag.Message, want)
				}
			}
			if res.IR != nil {
				t.Error("Compile lowered a program with an unsupported native extension import")
			}
		})
	}
}

func TestDottedNativeExtensionIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "VALUE = 1\n")
	writeTreeModule(t, dir, "pkg/ext.cpython-312-darwin.so", "")
	extPath := filepath.Join(dir, "pkg", "ext.cpython-312-darwin.so")

	for _, source := range []string{"import pkg.ext\n", "from pkg import ext\n"} {
		res, err := compileInDir(t, dir, source)
		if err != nil {
			t.Fatalf("Compile %q: %v", source, err)
		}
		if !res.HasErrors() {
			t.Fatalf("Compile %q accepted a dotted native extension import", source)
		}
		if len(res.Diagnostics) != 1 {
			t.Fatalf("Compile %q diagnostics = %+v, want one IMP006", source, res.Diagnostics)
		}
		diag := res.Diagnostics[0]
		if diag.Code != compiler.CodeNativeExtensionUnsupported {
			t.Errorf("Compile %q code = %s, want IMP006", source, diag.Code)
		}
		for _, want := range []string{`"pkg.ext"`, extPath, "native extension", "not supported yet"} {
			if !strings.Contains(diag.Message, want) {
				t.Errorf("Compile %q message = %q, want substring %q", source, diag.Message, want)
			}
		}
	}
}

func TestExtensionAndPythonModulePrecedenceFollowsSearchPath(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	entry := filepath.Join(base, "entry")
	rootExt := filepath.Join(base, "root_ext")
	rootPy := filepath.Join(base, "root_py")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTreeModule(t, rootExt, "ext.so", "")
	writeTreeModule(t, rootPy, "ext.py", "VALUE = 7\n")

	// Search order stops at the first root that contains a matching module;
	// an earlier extension file is not skipped in favour of a later .py file.
	res, err := compileWithSearchPaths(t, entry, []string{rootExt, rootPy}, "import ext\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !res.HasErrors() || len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != compiler.CodeNativeExtensionUnsupported {
		t.Fatalf("extension-first diagnostics = %+v, want one IMP006", res.Diagnostics)
	}
	if want := filepath.Join(rootExt, "ext.so"); !strings.Contains(res.Diagnostics[0].Message, want) {
		t.Errorf("message = %q, want extension path %q", res.Diagnostics[0].Message, want)
	}

	// When the .py root is earlier, the local Python module wins.
	res, err = compileWithSearchPaths(t, entry, []string{rootPy, rootExt}, "import ext\nprint(ext.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("python-first diagnostics: %+v", res.Diagnostics)
	}
	if got, want := moduleNamed(t, res, "ext").File, filepath.Join(rootPy, "ext.py"); got != want {
		t.Errorf("ext file = %q, want %q", got, want)
	}

	// Within one directory the extension file takes precedence over a sibling
	// .py source file, matching CPython's loader order (and yielding IMP006).
	sameRoot := filepath.Join(base, "same")
	writeTreeModule(t, sameRoot, "ext.so", "")
	writeTreeModule(t, sameRoot, "ext.py", "VALUE = 8\n")
	res, err = compileWithSearchPaths(t, entry, []string{sameRoot}, "import ext\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != compiler.CodeNativeExtensionUnsupported {
		t.Fatalf("same-root diagnostics = %+v, want one IMP006", res.Diagnostics)
	}
}

func TestMissingModuleStillReportsIMP001WithExtensionsPresent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "present.so", "")
	res, err := compileInDir(t, dir, "import missing\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted an import of a genuinely missing module")
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != compiler.CodeModuleNotFound {
		t.Fatalf("diagnostics = %+v, want one IMP001", res.Diagnostics)
	}
	if got := res.Diagnostics[0].Message; !strings.Contains(got, `cannot find module "missing"`) {
		t.Errorf("message = %q, want an explicit missing-module diagnostic", got)
	}
}

func TestExtensionFilesDoNotChangeImportNameSuggestions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "helper.py", "VALUE = 1\n")
	writeTreeModule(t, dir, "other.so", "")
	res, err := compileInDir(t, dir, "from helper import VALUR\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if !res.HasErrors() || len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one IMP004", res.Diagnostics)
	}
	diag := res.Diagnostics[0]
	if diag.Code != compiler.CodeImportNameNotFound {
		t.Errorf("code = %q, want %s", diag.Code, compiler.CodeImportNameNotFound)
	}
	if want := `cannot import name "VALUR" from local module "helper"`; diag.Message != want {
		t.Errorf("message = %q, want %q", diag.Message, want)
	}
	if len(diag.Notes) != 1 || diag.Notes[0].Message != `did you mean "VALUE"?` {
		t.Errorf("notes = %+v, want VALUE suggestion unchanged", diag.Notes)
	}
}
