package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ddosian/scute/internal/cli"
)

// TestRunPassesProgramArguments checks that scute run FILE ARG... forwards
// arguments after FILE to the compiled program and stops option parsing at FILE.
func TestRunPassesProgramArguments(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "args.py")
	source := "import sys\nprint(sys.argv[1:])\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run(t, "", false, "run", path, "alpha", "--looks-like-a-flag", "beta")
	if code != cli.ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, cli.ExitOK, stderr)
	}
	if stdout != "['alpha', '--looks-like-a-flag', 'beta']\n" {
		t.Fatalf("stdout = %q", stdout)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
}
