package conformance_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// TestFrontendAcceptsPython312Stdlib parses and semantically analyses the
// CPython 3.12 standard library as a broad accept-only corpus. It is not a
// substitute for the curated differential corpus, but it catches frontend
// regressions that small fixtures miss. Files the lexer already rejects are
// skipped: lexical strictness and literal decoding are tracked separately.
func TestFrontendAcceptsPython312Stdlib(t *testing.T) {
	python := requirePython(t)
	if !pythonIs312(t, python) {
		t.Skip("the standard-library corpus is pinned to CPython 3.12")
	}

	stdlib := pythonStdlib(t, python)
	var parsed, skipped int
	err := filepath.WalkDir(stdlib, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if stdlibSkippedDir(entry.Name()) {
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
		file := source.FromBytes(path, data)
		if len(file.Validate()) != 0 {
			skipped++
			return nil
		}
		lexed := lexer.Lex(file)
		if lexed.HasErrors() {
			skipped++
			return nil
		}
		res := parser.Parse(file, lexed.Tokens)
		if res.HasErrors() {
			var buf bytes.Buffer
			_ = diagnostics.Render(&buf, file.Text(), res.Diagnostics, diagnostics.RenderOptions{Filename: path})
			t.Errorf("parser rejected standard-library file %s:\n%s", path, buf.String())
			return nil
		}
		semanticResult := semantic.Analyze(file, res.Module)
		if semanticResult.HasErrors() {
			var buf bytes.Buffer
			_ = diagnostics.Render(&buf, file.Text(), semanticResult.Diagnostics, diagnostics.RenderOptions{Filename: path})
			t.Errorf("semantic analysis rejected standard-library file %s:\n%s", path, buf.String())
			return nil
		}
		parsed++
		return nil
	})
	if err != nil {
		t.Fatalf("walking the standard library: %v", err)
	}
	if parsed < 500 {
		t.Fatalf("analysed only %d standard-library files; the corpus is unexpectedly small", parsed)
	}
	t.Logf("analysed %d CPython 3.12 standard-library files (%d skipped by earlier stages)", parsed, skipped)
}

// stdlibSkippedDir reports whether a directory in the CPython tree contains
// packaging or interpreter test support rather than importable standard-library
// modules. Full installers (including the Windows toolchain) ship Lib/test and
// Lib/idlelib/idle_test, whose data directories contain intentionally invalid
// Python 2 and malformed Python sources.
func stdlibSkippedDir(name string) bool {
	switch name {
	case "site-packages", "dist-packages", "test", "tests", "idle_test":
		return true
	}
	return false
}

// pythonIs312 reports whether the interpreter is CPython 3.12.x.
func pythonIs312(t *testing.T, python string) bool {
	t.Helper()
	out, err := exec.Command(python, "-c", "import sys; print('%d.%d' % sys.version_info[:2])").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "3.12"
}

// pythonStdlib returns the interpreter's standard-library directory.
func pythonStdlib(t *testing.T, python string) string {
	t.Helper()
	out, err := exec.Command(python, "-c", "import sysconfig; print(sysconfig.get_paths()['stdlib'])").Output()
	if err != nil {
		t.Fatalf("locating the CPython standard library: %v", err)
	}
	dir := strings.TrimSpace(string(out))
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("standard-library directory %q is unavailable: %v", dir, err)
	}
	return dir
}
