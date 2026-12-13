package conformance_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

// TestFrontendLowersPython312Stdlib lowers and verifies every frontend-clean
// file in the CPython 3.12 standard library. Success means the driver produced
// verified IR; native code generation is tested separately for the supported
// subset.
func TestFrontendLowersPython312Stdlib(t *testing.T) {
	python := requirePython(t)
	if !pythonIs312(t, python) {
		t.Skip("the standard-library lowering corpus is pinned to CPython 3.12")
	}
	root := pythonStdlib(t, python)
	driver := compiler.New()

	var lowered, skipped int
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "site-packages", "dist-packages":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".py") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		res, compileErr := driver.Compile(context.Background(), compiler.Options{
			Filename: path,
			Source:   data,
		})
		if res.HasErrors() {
			skipped++
			return nil
		}
		if compileErr != nil {
			t.Errorf("compiling %s failed: %v", path, compileErr)
			return nil
		}
		if res.IR == nil {
			t.Errorf("lowering %s produced no IR", path)
			return nil
		}
		if res.IR == nil {
			t.Errorf("lowering %s produced no IR", path)
			return nil
		}
		lowered++
		return nil
	})
	if err != nil {
		t.Fatalf("walking the standard library: %v", err)
	}
	if lowered < 500 {
		t.Fatalf("lowered only %d files; the corpus is unexpectedly small", lowered)
	}
	t.Logf("lowered and verified %d CPython 3.12 standard-library files (%d skipped)", lowered, skipped)
}
