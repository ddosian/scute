package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/ir"
)

// writeTreeModule writes a module inside a package tree, creating the
// intermediate directories.
func writeTreeModule(t *testing.T, dir, name, source string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func moduleNamed(t *testing.T, res compiler.Result, name string) ir.ModuleInfo {
	t.Helper()
	for _, info := range res.IR.Modules {
		if info.Name == name {
			return info
		}
	}
	var names []string
	for _, info := range res.IR.Modules {
		names = append(names, info.Name)
	}
	t.Fatalf("module %q not compiled; modules = %v", name, names)
	return ir.ModuleInfo{}
}

func TestPackageInitAndSubmoduleAreCompiled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "VALUE = 1\n")
	writeTreeModule(t, dir, "pkg/mod.py", "def twice(x):\n    return x * 2\n")

	res, err := compileInDir(t, dir, "import pkg.mod\nprint(pkg.mod.twice(2))\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	if len(res.IR.Modules) != 3 {
		t.Fatalf("modules = %d, want entry, package and submodule", len(res.IR.Modules))
	}

	pkg := moduleNamed(t, res, "pkg")
	if !pkg.IsPackage {
		t.Error("pkg is not marked as a package")
	}
	if want := filepath.Join(dir, "pkg"); pkg.PackagePath != want {
		t.Errorf("pkg __path__ = %q, want %q", pkg.PackagePath, want)
	}
	if pkg.Function == nil || pkg.Function.Kind != ir.ModuleUnit {
		t.Errorf("pkg function = %+v, want a module unit", pkg.Function)
	}
	if !contains(pkg.Exports, "VALUE") {
		t.Errorf("pkg exports = %v, want VALUE", pkg.Exports)
	}

	mod := moduleNamed(t, res, "pkg.mod")
	if mod.IsPackage {
		t.Error("pkg.mod is a plain module, not a package")
	}
	if mod.PackagePath != "" {
		t.Errorf("plain module has __path__ %q", mod.PackagePath)
	}
	if !contains(mod.Exports, "twice") {
		t.Errorf("pkg.mod exports = %v, want twice", mod.Exports)
	}
}

func TestSubpackageIsResolved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "VALUE = 1\n")
	writeTreeModule(t, dir, "pkg/sub/__init__.py", "VALUE = 2\n")

	res, err := compileInDir(t, dir, "import pkg.sub\nprint(pkg.sub.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	sub := moduleNamed(t, res, "pkg.sub")
	if !sub.IsPackage {
		t.Error("pkg.sub has __init__.py, so it is a package")
	}
	if want := filepath.Join(dir, "pkg", "sub"); sub.PackagePath != want {
		t.Errorf("pkg.sub __path__ = %q, want %q", sub.PackagePath, want)
	}
}

func TestFromPackageImportSubmoduleIsCompiled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "")
	writeTreeModule(t, dir, "pkg/mod.py", "VALUE = 3\n")

	res, err := compileInDir(t, dir, "from pkg import mod\nprint(mod.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	moduleNamed(t, res, "pkg.mod")
}

func TestRelativeImportsResolveFromThePackageRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "VALUE = 1\n")
	writeTreeModule(t, dir, "pkg/sub/__init__.py",
		"from .. import VALUE\nfrom . import helper\nTOTAL = VALUE + helper.OFFSET\n")
	writeTreeModule(t, dir, "pkg/sub/helper.py", "OFFSET = 2\n")

	res, err := compileInDir(t, dir, "import pkg.sub\nprint(pkg.sub.TOTAL)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	for _, name := range []string{"pkg", "pkg.sub", "pkg.sub.helper"} {
		moduleNamed(t, res, name)
	}
}

func TestPackageSelfImportIsNotACycle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "from . import mod\nVALUE = 1\n")
	writeTreeModule(t, dir, "pkg/mod.py", "VALUE = 7\n")

	res, err := compileInDir(t, dir, "import pkg\nprint(pkg.mod.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
}

func TestRelativeImportBeyondTopLevelIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "")
	writeTreeModule(t, dir, "pkg/mod.py", "from .. import VALUE\n")

	res, err := compileInDir(t, dir, "import pkg.mod\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a relative import that escapes the top-level package")
	}
	diag := res.Diagnostics[0]
	if diag.Code != compiler.CodeRelativeImport {
		t.Fatalf("diagnostics = %+v, want IMP005", res.Diagnostics)
	}
	if !strings.Contains(diag.Message, "beyond top-level package") {
		t.Errorf("message = %q, want an escape diagnostic", diag.Message)
	}
	if !strings.HasSuffix(diag.Filename, filepath.Join("pkg", "mod.py")) {
		t.Errorf("filename = %q, want the importing module", diag.Filename)
	}
}

func TestRelativeImportWithoutParentPackageIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	res, err := compileInDir(t, dir, "from . import helper\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a relative import in a script with no package")
	}
	diag := res.Diagnostics[0]
	if diag.Code != compiler.CodeRelativeImport {
		t.Fatalf("diagnostics = %+v, want IMP005", res.Diagnostics)
	}
	if !strings.Contains(diag.Message, "no known parent package") {
		t.Errorf("message = %q, want a no-parent diagnostic", diag.Message)
	}
}

func TestMissingSubmoduleIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "VALUE = 1\n")

	res, err := compileInDir(t, dir, "from pkg import absent\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a from-import of a missing package member")
	}
	diag := res.Diagnostics[0]
	if diag.Code != compiler.CodeImportNameNotFound {
		t.Fatalf("diagnostics = %+v, want IMP004", res.Diagnostics)
	}
	if !strings.Contains(diag.Message, `cannot import name "absent" from package "pkg"`) {
		t.Errorf("message = %q", diag.Message)
	}
}

func TestMissingNestedModuleIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "")

	res, err := compileInDir(t, dir, "import pkg.absent\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted an import of a missing submodule")
	}
	if res.Diagnostics[0].Code != compiler.CodeModuleNotFound {
		t.Fatalf("diagnostics = %+v, want IMP001", res.Diagnostics)
	}
}

func TestCircularPackageImportIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "pkg/__init__.py", "")
	writeTreeModule(t, dir, "pkg/a.py", "from . import b\nA = 1\n")
	writeTreeModule(t, dir, "pkg/b.py", "from . import a\nB = 2\n")

	res, err := compileInDir(t, dir, "import pkg.a\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a circular import through a package")
	}
	if res.Diagnostics[0].Code != compiler.CodeCircularImport {
		t.Fatalf("diagnostics = %+v, want IMP002", res.Diagnostics)
	}
	if !strings.Contains(res.Diagnostics[0].Message, "pkg.a -> pkg.b -> pkg.a") {
		t.Errorf("message = %q, want the package cycle chain", res.Diagnostics[0].Message)
	}
}

func TestNamespacePackageDirectoryIsCompiled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "namespace/mod.py", "VALUE = 5\n")

	res, err := compileInDir(t, dir, "import namespace.mod\nprint(namespace.mod.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	ns := moduleNamed(t, res, "namespace")
	if !ns.IsPackage {
		t.Error("namespace package is not marked as a package")
	}
	if want := filepath.Join(dir, "namespace"); ns.PackagePath != want {
		t.Errorf("namespace __path__ = %q, want %q", ns.PackagePath, want)
	}
	moduleNamed(t, res, "namespace.mod")
}

func TestLocalModuleShadowsBuiltinModule(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTreeModule(t, dir, "math.py", "VALUE = 5\n")

	res, err := compileInDir(t, dir, "import math\nprint(math.VALUE)\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	if len(res.IR.Modules) != 2 {
		t.Fatalf("modules = %d, want entry plus the local math module", len(res.IR.Modules))
	}
	math := moduleNamed(t, res, "math")
	if !contains(math.Exports, "VALUE") {
		t.Errorf("math exports = %v, want the local module", math.Exports)
	}
}
