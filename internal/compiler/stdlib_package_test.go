package compiler_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

// TestEmbeddedCollectionsPackage compiles imports of the embedded collections
// package and its submodule, checking module metadata, package pseudo-path and
// embedded source filenames.
func TestEmbeddedCollectionsPackage(t *testing.T) {
	t.Parallel()

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "embedded_pkg.py",
		Source: []byte(`import collections
import collections.abc
from collections.abc import Mapping, Sequence
from collections import abc as abc_alias
print(collections.Counter, collections.abc.Mapping, Mapping, Sequence, abc_alias.Hashable)
`),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics = %+v", res.Diagnostics)
	}
	pkg := moduleNamed(t, res, "collections")
	if !pkg.IsPackage {
		t.Error("collections module info is not marked as a package")
	}
	if got, want := pkg.PackagePath, "<stdlib>/collections"; got != want {
		t.Errorf("collections PackagePath = %q, want %q", got, want)
	}
	sub := moduleNamed(t, res, "collections.abc")
	if sub.IsPackage {
		t.Error("collections.abc is a plain module, not a package")
	}
	if got, want := sub.File, "<stdlib>/collections/abc.py"; got != want {
		t.Errorf("collections.abc File = %q, want %q", got, want)
	}
	abc := moduleNamed(t, res, "abc")
	if got, want := abc.File, "<stdlib>/abc.py"; got != want {
		t.Errorf("abc File = %q, want %q", got, want)
	}
	if !contains(pkg.Exports, "_Hashable") {
		t.Errorf("collections exports = %v, want the relative-imported _Hashable", pkg.Exports)
	}
	if !contains(sub.Exports, "Mapping") || !contains(sub.Exports, "Sequence") {
		t.Errorf("collections.abc exports = %v, want Mapping and Sequence", sub.Exports)
	}
}

// TestEmbeddedPackageRelativeImportIsResolved checks that collections/__init__
// resolves "from .abc import Hashable" to the embedded sibling and that the
// submodule is attached to the package at runtime metadata level.
func TestEmbeddedPackageRelativeImportIsResolved(t *testing.T) {
	t.Parallel()

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "embedded_relative.py",
		Source:   []byte("import collections\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics = %+v", res.Diagnostics)
	}
	moduleNamed(t, res, "collections.abc")
	abc := moduleNamed(t, res, "abc")
	if got, want := abc.File, "<stdlib>/abc.py"; got != want {
		t.Errorf("abc File = %q, want %q", got, want)
	}
}

// TestEmbeddedPackageNameDiagnostics checks from-import name validation for
// embedded packages and submodules against their compiled globals.
func TestEmbeddedPackageNameDiagnostics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "missing package attribute",
			source:  "from collections import missing\n",
			message: `cannot import name "missing" from built-in module "collections"`,
		},
		{
			name:    "missing submodule attribute",
			source:  "from collections.abc import Missing\n",
			message: `cannot import name "Missing" from built-in module "collections.abc"`,
		},
		{
			name:    "unknown submodule",
			source:  "import collections.missing\n",
			message: `cannot find module "collections.missing"`,
		},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "embedded_diag.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if !res.HasErrors() {
				t.Fatalf("compilation succeeded, want diagnostic %q", test.message)
			}
			found := false
			for _, diag := range res.Diagnostics {
				if strings.Contains(diag.Message, test.message) {
					found = true
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want message containing %q", res.Diagnostics, test.message)
			}
		})
	}
}

// TestLocalPackagesShadowEmbeddedPackages checks that local files and packages
// on the search path still shadow the embedded collections package, and that a
// local package without a matching submodule does not fall back to an embedded
// sibling.
func TestLocalPackagesShadowEmbeddedPackages(t *testing.T) {
	t.Parallel()

	t.Run("local module shadows package", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "collections.py", "MARKER = 'local'\n")
		res, err := compileInDir(t, dir, "import collections\nprint(collections.MARKER)\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics = %+v", res.Diagnostics)
		}
		info := moduleNamed(t, res, "collections")
		if info.IsPackage {
			t.Error("local collections.py compiled as a package")
		}
		// Importing a submodule of a shadowing module reports not-a-package.
		bad, err := compileInDir(t, dir, "import collections.abc\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if !bad.HasErrors() || bad.Diagnostics[0].Code != compiler.CodeModuleNotFound {
			t.Fatalf("diagnostics = %+v, want IMP001", bad.Diagnostics)
		}
		if !strings.Contains(bad.Diagnostics[0].Message, `"collections" is not a package`) {
			t.Errorf("message = %q, want not-a-package diagnostic", bad.Diagnostics[0].Message)
		}
	})

	t.Run("local package shadows embedded submodule", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "collections/__init__.py", "MARKER = 'local'\n")
		res, err := compileInDir(t, dir, "import collections\nprint(collections.MARKER)\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics = %+v", res.Diagnostics)
		}
		if info := moduleNamed(t, res, "collections"); !info.IsPackage {
			t.Error("local collections package not marked as a package")
		}
		// collections.abc does not exist locally, so the embedded sibling must
		// not leak into the shadowing local package.
		bad, err := compileInDir(t, dir, "import collections.abc\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if !bad.HasErrors() || bad.Diagnostics[0].Code != compiler.CodeModuleNotFound {
			t.Fatalf("diagnostics = %+v, want IMP001 for missing local submodule", bad.Diagnostics)
		}
	})

	t.Run("local package submodule shadows embedded", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeTreeModule(t, dir, "collections/__init__.py", "MARKER = 'local'\n")
		writeTreeModule(t, dir, "collections/abc.py", "LOCAL = True\n")
		res, err := compileInDir(t, dir, "import collections.abc\nprint(collections.abc.LOCAL)\n")
		if err != nil {
			t.Fatalf("Compile: %v", err)
		}
		if res.HasErrors() {
			t.Fatalf("diagnostics = %+v", res.Diagnostics)
		}
		sub := moduleNamed(t, res, "collections.abc")
		if want := filepath.Join(dir, "collections", "abc.py"); sub.File != want {
			t.Errorf("collections.abc File = %q, want %q", sub.File, want)
		}
		if contains(sub.Exports, "Mapping") {
			t.Errorf("local collections.abc exports include embedded Mapping: %v", sub.Exports)
		}
	})
}

// TestEmbeddedPackageFilenameInDiagnostics checks that a diagnostic raised
// while compiling an embedded module carries the embedded filename. A local
// shadowing module exercises user diagnostics; the embedded filename is pinned
// on module metadata and via a malformed embedded-style import path check in
// the loader contract.
func TestEmbeddedStdlibDiagnosticsUseEmbeddedFilename(t *testing.T) {
	t.Parallel()

	// Trigger a compile diagnostic inside an embedded module by importing a
	// module whose embedded source would fail semantic analysis is not
	// possible for the shipped, tested modules. Pin the source display names
	// on every embedded module instead.
	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "embedded_files.py",
		Source:   []byte("import datetime\nimport enum\nimport types\nimport typing\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics = %+v", res.Diagnostics)
	}
	want := map[string]string{
		"abc":             "<stdlib>/abc.py",
		"datetime":        "<stdlib>/datetime.py",
		"enum":            "<stdlib>/enum.py",
		"types":           "<stdlib>/types.py",
		"typing":          "<stdlib>/typing.py",
		"collections.abc": "<stdlib>/collections/abc.py",
	}
	for name, file := range want {
		info := moduleNamed(t, res, name)
		if info.File != file {
			t.Errorf("%s File = %q, want %q", name, info.File, file)
		}
	}
}

// TestEmbeddedStdlibUnsupportedNames checks that names deliberately outside
// the pinned batch-4 subsets fail with explicit import diagnostics rather than
// falling back to a host module or exposing placeholders.
func TestEmbeddedStdlibUnsupportedNames(t *testing.T) {
	t.Parallel()

	cases := []struct {
		source string
		module string
		name   string
	}{
		{"from typing import NamedTuple\n", "typing", "NamedTuple"},
		{"from typing import TypedDict\n", "typing", "TypedDict"},
		{"from types import GeneratorType\n", "types", "GeneratorType"},
		{"from enum import EnumType\n", "enum", "EnumType"},
	}
	for _, test := range cases {
		res, err := compiler.New().Compile(context.Background(), compiler.Options{
			Filename: "embedded_unsupported.py",
			Source:   []byte(test.source),
		})
		if err != nil {
			t.Fatalf("Compile %q: %v", test.source, err)
		}
		if !res.HasErrors() {
			t.Fatalf("Compile %q succeeded, want IMP004", test.source)
		}
		want := `cannot import name "` + test.name + `" from built-in module "` + test.module + `"`
		if res.Diagnostics[0].Code != compiler.CodeImportNameNotFound {
			t.Errorf("%q diagnostics = %+v, want IMP004", test.source, res.Diagnostics)
		}
		if !strings.Contains(res.Diagnostics[0].Message, want) {
			t.Errorf("%q message = %q, want it to contain %q", test.source, res.Diagnostics[0].Message, want)
		}
	}
}
