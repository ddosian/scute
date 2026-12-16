package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ddosian/scute/internal/cli"
)

func TestImportPathDuplicateAndMissingRootsResolveDeterministically(t *testing.T) {
	t.Parallel()
	first := t.TempDir()
	second := t.TempDir()
	missing := filepath.Join(t.TempDir(), "absent")
	if err := os.WriteFile(filepath.Join(first, "helper.py"), []byte("VALUE = 'first'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "helper.py"), []byte("VALUE = 'second'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	source := "import sys\nimport helper\nprint(helper.VALUE)\nprint(len(sys.path))\nprint(sys.path[1] != sys.path[2])\n"
	if err := os.WriteFile(main, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runWithLookupEnv(t, "", false, envLookup(nil),
		"run", "-I", missing, "-I", first, "--import-path="+filepath.Join(first, "."), main)
	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	// sys.path is [entryDir, missing, first]: duplicate first cleaned away and
	// missing roots tolerated without breaking resolution from the later root.
	if want := "first\n3\nTrue\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}
