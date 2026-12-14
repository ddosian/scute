package compiler_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/ir"
)

func writeModule(t *testing.T, dir, name, source string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func compileInDir(t *testing.T, dir, mainSource string) (compiler.Result, error) {
	t.Helper()
	return compiler.New().Compile(context.Background(), compiler.Options{
		Filename: filepath.Join(dir, "main.py"),
		Source:   []byte(mainSource),
	})
}

func TestMissingLocalModuleIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	res, err := compileInDir(t, dir, "import csv\nprint(csv.MARKER)\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted an import of a module that is not on the local path")
	}
	if len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one IMP001", res.Diagnostics)
	}
	got := res.Diagnostics[0]
	if got.Code != compiler.CodeModuleNotFound {
		t.Errorf("code = %s, want %s", got.Code, compiler.CodeModuleNotFound)
	}
	if !strings.Contains(got.Message, `cannot find module "csv"`) {
		t.Errorf("message = %q, want an explicit missing-module diagnostic", got.Message)
	}
	if res.IR != nil {
		t.Error("Compile lowered a program with an unresolved import")
	}
}

func TestLocalModulesAreCompiledIntoOneProgram(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeModule(t, dir, "helper.py", "VALUE = 42\n\ndef add(a, b):\n    return a + b\n")
	res, err := compileInDir(t, dir, "import helper\nfrom helper import add, VALUE\nprint(helper.VALUE, add(VALUE, 8))\n")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	if res.IR == nil {
		t.Fatal("Compile returned no IR")
	}
	if len(res.IR.Modules) != 2 {
		t.Fatalf("modules = %d, want entry plus helper", len(res.IR.Modules))
	}
	if res.IR.Modules[0].Name != "__main__" || res.IR.Modules[0].Function != res.IR.Module {
		t.Errorf("entry module info = %+v", res.IR.Modules[0])
	}
	helper := res.IR.Modules[1]
	if helper.Name != "helper" {
		t.Fatalf("module name = %q, want helper", helper.Name)
	}
	if helper.Function == nil || helper.Function.Kind != ir.ModuleUnit || helper.Function.Parent != nil {
		t.Errorf("helper function = %+v, want a top-level module unit", helper.Function)
	}
	for _, name := range []string{"VALUE", "add"} {
		if !contains(helper.Exports, name) {
			t.Errorf("exports %v do not contain %q", helper.Exports, name)
		}
	}
}

func TestCircularLocalImportIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeModule(t, dir, "a.py", "import b\nA = 1\n")
	writeModule(t, dir, "b.py", "import a\nB = 2\n")
	res, err := compileInDir(t, dir, "import a\nprint(a.A)\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a circular import")
	}
	found := false
	for _, diag := range res.Diagnostics {
		if diag.Code == compiler.CodeCircularImport && strings.Contains(diag.Message, "circular import detected") {
			found = true
			if !strings.Contains(diag.Message, "a -> b -> a") {
				t.Errorf("message = %q, want the cycle chain", diag.Message)
			}
		}
	}
	if !found {
		t.Fatalf("diagnostics = %+v, want IMP002", res.Diagnostics)
	}
}

func TestMissingImportedNameIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeModule(t, dir, "helper.py", "VALUE = 1\n")
	res, err := compileInDir(t, dir, "from helper import absent\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a from-import of a name the module does not define")
	}
	if res.Diagnostics[0].Code != compiler.CodeImportNameNotFound {
		t.Fatalf("diagnostics = %+v, want IMP004", res.Diagnostics)
	}
}

func TestMissingImportedNameSuggestsCloseMatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeModule(t, dir, "helper.py", "VALUE = 1\n\ndef helper():\n    return VALUE\n")
	res, err := compileInDir(t, dir, "from helper import VALUR\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a from-import of an unknown name")
	}
	if len(res.Diagnostics) != 1 {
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
		t.Errorf("notes = %+v, want VALUE suggestion", diag.Notes)
	}
	if res.IR != nil {
		t.Error("Compile lowered a program with an unresolved import")
	}

	// No guess when nothing is close.
	res, err = compileInDir(t, dir, "from helper import totally_unrelated\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if len(res.Diagnostics) != 1 || len(res.Diagnostics[0].Notes) != 0 {
		t.Errorf("unexpected suggestion for unrelated name: %+v", res.Diagnostics)
	}
}

func TestMissingPackageIsDiagnosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	res, err := compileInDir(t, dir, "import pkg.sub\n")
	if err != nil {
		t.Fatalf("Compile returned an operational error: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("Compile accepted a submodule import whose package does not exist")
	}
	if res.Diagnostics[0].Code != compiler.CodeModuleNotFound {
		t.Fatalf("diagnostics = %+v, want IMP001", res.Diagnostics)
	}
	if !strings.Contains(res.Diagnostics[0].Message, `cannot find module "pkg"`) {
		t.Errorf("message = %q, want the missing parent package", res.Diagnostics[0].Message)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
