package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/cli"
)

func TestCheckAcceptsLibraryPathWithoutOpeningLibraries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	if err := os.WriteFile(main, []byte("import _sdl2\nprint(_sdl2.SDL_GetTicks())\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "does-not-exist")
	stdout, stderr, code := run(t, "", false, "check", "--library-path", missing, main)
	if code != cli.ExitOK {
		t.Fatalf("check exit = %d, stderr = %q", code, stderr)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("check output = %q / %q, want empty", stdout, stderr)
	}
}

func TestLibraryPathFlagUsageErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	if err := os.WriteFile(main, []byte("print(1)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := [][]string{
		{"check", "--library-path"},
		{"check", "--library-path="},
		{"build", "--library-path"},
		{"build", "--library-path="},
		{"run", "--library-path", "-x", main},
		{"run", "--library-path="},
	}
	for _, args := range cases {
		_, stderr, code := run(t, "", false, args...)
		if code != cli.ExitUsage {
			t.Errorf("args %v: exit = %d, want %d (stderr %q)", args, code, cli.ExitUsage, stderr)
		}
		if !strings.Contains(stderr, "library-path") {
			t.Errorf("args %v: stderr = %q, want library-path usage error", args, stderr)
		}
	}
}

func TestRunExplicitLibraryPathOverridesEnvironment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	source := `try:
    import _sdl2
    print("loaded")
except ImportError:
    print("caught")
`
	if err := os.WriteFile(main, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	envEmpty := t.TempDir()
	lookup := envLookup(map[string]string{
		"SCUTE_LIBRARY_PATH": envEmpty,
	})
	stdout, stderr, code := runWithLookupEnv(t, "", false, lookup,
		"run", "--library-path", empty, main)
	if code != cli.ExitOK {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	// Explicit roots (CLI plus SCUTE_LIBRARY_PATH) disable the platform-default
	// roots, so when both point at empty directories the import fails as a
	// catchable ImportError even on a host where SDL2 is installed.
	if want := "caught\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}
