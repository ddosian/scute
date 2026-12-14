package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reproducible command:
//
//	go test ./internal/compiler -run='^$' -fuzz='^FuzzImportResolution$' -fuzztime=10s

// importFuzzFixture builds a module tree with an outside file next to the root
// so an escaping resolution is detectable.
func importFuzzFixture(tb testing.TB) (root string) {
	tb.Helper()
	base := tb.TempDir()
	root = filepath.Join(base, "root")
	files := map[string]string{
		"outside.py":               "SECRET = 1\n",
		"root/mod.py":              "VALUE = 1\n",
		"root/pkg/__init__.py":     "VALUE = 2\n",
		"root/pkg/sub.py":          "VALUE = 3\n",
		"root/pkg/sub/__init__.py": "",
	}
	for name, source := range files {
		path := filepath.Join(base, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tb.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			tb.Fatalf("write %s: %v", path, err)
		}
	}
	return root
}

func assertResolvedWithinRoot(tb testing.TB, root, path string) {
	tb.Helper()
	if path == "" {
		return
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		tb.Fatalf("resolved path %q escapes search root %q (rel=%q err=%v)", path, root, rel, err)
	}
}

// FuzzImportResolution ensures local module resolution only returns paths
// inside the configured search root for arbitrary dotted module names.
func FuzzImportResolution(f *testing.F) {
	root := importFuzzFixture(f)
	loader := &moduleLoader{dirs: []string{root}}
	seeds := []string{
		"", "mod", "pkg", "pkg.sub", "pkg/sub", "../outside", "..\\outside",
		"/etc/passwd", "mod/../../outside", "pkg..sub", "...", ".",
		"pkg.sub.extra", strings.Repeat("a.", 64),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if len(name) > 512 {
			return
		}
		loc, ok := loader.resolve(name)
		if !ok {
			return
		}
		assertResolvedWithinRoot(t, root, loc.path)
		assertResolvedWithinRoot(t, root, loc.packageDir)
		for _, dir := range loc.packageDirs {
			assertResolvedWithinRoot(t, root, dir)
		}
	})
}

// TestImportResolutionRejectsNonLocalComponents covers module-name components
// with path separators or traversal syntax directly, independent of the parser.
func TestImportResolutionRejectsNonLocalComponents(t *testing.T) {
	t.Parallel()
	root := importFuzzFixture(t)
	loader := &moduleLoader{dirs: []string{root}}
	rejected := []string{
		"", ".", "..", "...",
		"mod/secret", "mod\\secret", "../outside", "..\\outside",
		"/etc/passwd", "C:\\Windows", "pkg/../mod", "pkg\\..\\mod",
		"pkg..sub", "pkg.", ".pkg", "pkg/sub",
	}
	for _, name := range rejected {
		if loc, ok := loader.resolve(name); ok {
			t.Errorf("resolve(%q) = %+v, want rejection", name, loc)
		}
	}
	accepted := []struct {
		name string
		path string
	}{
		{"mod", filepath.Join(root, "mod.py")},
		{"pkg", filepath.Join(root, "pkg", "__init__.py")},
		{"pkg.sub", filepath.Join(root, "pkg", "sub", "__init__.py")},
	}
	for _, tc := range accepted {
		loc, ok := loader.resolve(tc.name)
		if !ok {
			t.Errorf("resolve(%q) failed, want %s", tc.name, tc.path)
			continue
		}
		if loc.path != tc.path {
			t.Errorf("resolve(%q).path = %q, want %q", tc.name, loc.path, tc.path)
		}
		assertResolvedWithinRoot(t, root, loc.path)
		assertResolvedWithinRoot(t, root, loc.packageDir)
		for _, dir := range loc.packageDirs {
			assertResolvedWithinRoot(t, root, dir)
		}
	}
}
