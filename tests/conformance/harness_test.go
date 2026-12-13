// Package conformance_test contains Scute's differential test harness.
//
// A fixture is a small Python program in tests/fixtures. Its .out file records
// the exact stdout CPython produces for it; the harness checks that the golden
// is accurate and, once `scute run` exists, that Scute agrees with CPython.
//
// Goldens are regenerated deliberately, never automatically in CI:
//
//	go test ./tests/conformance -run TestFixturesMatchCPythonGoldens -update
//
// Set SCUTE_PYTHON to choose an interpreter (default: python3). CPython 3.12
// or newer is required; tests skip when it is unavailable.
package conformance_test

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "regenerate .out golden files from CPython output")

// TestFixturesMatchCPythonGoldens verifies that every fixture is valid Python
// and that its checked-in golden matches what CPython prints.
func TestFixturesMatchCPythonGoldens(t *testing.T) {
	if *update && os.Getenv("CI") != "" {
		t.Fatal("-update is not allowed in CI: regenerate goldens locally, review the diff, and commit it")
	}
	python := requirePython(t)
	root := fixturesRoot(t)
	files := findFixtures(t, root)

	for _, path := range files {
		path := path
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		t.Run(filepath.ToSlash(rel), func(t *testing.T) {
			t.Parallel()

			stdout, stderr, exit := runPython(t, python, path)
			if exit != 0 {
				t.Fatalf("fixture failed under CPython (exit %d):\n%s", exit, stderr)
			}
			if stderr != "" {
				t.Fatalf("fixture wrote to stderr, which the golden format does not cover:\n%s", stderr)
			}

			golden := strings.TrimSuffix(path, ".py") + ".out"
			if *update {
				if err := os.WriteFile(golden, []byte(stdout), 0o644); err != nil {
					t.Fatalf("writing golden: %v", err)
				}
				return
			}

			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden file %s\nrun: go test ./tests/conformance -run TestFixturesMatchCPythonGoldens -update", golden)
			}
			if stdout != string(want) {
				t.Errorf("CPython output differs from %s\n--- CPython ---\n%s\n--- golden ---\n%s", golden, stdout, want)
			}
		})
	}
}

// TestScuteMatchesCPython is the differential gate. It skips while the Python
// frontend is unimplemented and starts enforcing agreement with CPython as soon
// as `scute run` executes a program.
func TestScuteMatchesCPython(t *testing.T) {
	python := requirePython(t)
	scute := buildScute(t)
	root := fixturesRoot(t)
	files := findFixtures(t, root)

	// Probe once: when the CLI reports a missing stage, the comparison cannot
	// be meaningful yet. This keeps the skip reason accurate as the project
	// progresses instead of hard-coding it.
	_, stderr, exit := runScute(t, scute, files[0])
	if exit != 0 && strings.Contains(stderr, "not implemented yet") {
		t.Skipf("scute run is not implemented yet, so Scute output cannot be compared:\n%s", strings.TrimSpace(stderr))
	}

	for _, path := range files {
		path := path
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		t.Run(filepath.ToSlash(rel), func(t *testing.T) {
			t.Parallel()

			wantOut, wantErr, wantExit := runPython(t, python, path)
			if wantExit != 0 || wantErr != "" {
				t.Fatalf("fixture is not CPython-clean (exit %d, stderr %q)", wantExit, wantErr)
			}

			gotOut, gotErr, gotExit := runScute(t, scute, path)
			if backendUnsupported(gotErr) {
				t.Skipf("native backend does not support this fixture yet: %s", strings.TrimSpace(gotErr))
			}
			if gotExit != wantExit {
				t.Errorf("exit = %d, want %d\nstderr:\n%s", gotExit, wantExit, gotErr)
			}
			if gotOut != wantOut {
				t.Errorf("stdout differs from CPython\n--- scute ---\n%s\n--- CPython ---\n%s", gotOut, wantOut)
			}
			if gotErr != wantErr {
				t.Errorf("stderr differs from CPython\n--- scute ---\n%s\n--- CPython ---\n%s", gotErr, wantErr)
			}
		})
	}
}

// fixturesRoot returns the absolute path of tests/fixtures. The test binary
// runs in the package directory, so the fixtures live one level up.
func fixturesRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../fixtures")
	if err != nil {
		t.Fatalf("resolving fixtures dir: %v", err)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("fixtures directory %s is unavailable: %v", root, err)
	}
	return root
}

func findFixtures(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".py") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking fixtures: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no .py fixtures found")
	}
	sort.Strings(files)
	return files
}

// requirePython finds a CPython >= 3.12 interpreter or skips the test. An
// explicit SCUTE_PYTHON that cannot be used is a hard failure, so a broken
// environment cannot silently disable conformance runs.
func requirePython(t *testing.T) string {
	t.Helper()

	explicit := os.Getenv("SCUTE_PYTHON")
	candidates := []string{"python3"}
	if explicit != "" {
		candidates = []string{explicit}
	}

	var problems []string
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: not found", candidate))
			continue
		}
		out, err := exec.Command(path, "-c", "import sys; print('%d.%d' % sys.version_info[:2])").Output()
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: cannot run (%v)", path, err))
			continue
		}
		version := strings.TrimSpace(string(out))
		major, minor, ok := parseMajorMinor(version)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: unreadable version %q", path, version))
			continue
		}
		if major == 3 && minor >= 12 {
			if *update && minor != 12 {
				t.Fatalf("refusing to regenerate goldens with Python %s: goldens are canonical for CPython 3.12", version)
			}
			return path
		}
		problems = append(problems, fmt.Sprintf("%s: Python %s is older than 3.12", path, version))
	}

	detail := strings.Join(problems, "; ")
	if explicit != "" {
		t.Fatalf("SCUTE_PYTHON=%q is not usable: %s", explicit, detail)
	}
	t.Skipf("no CPython >= 3.12 available (%s); set SCUTE_PYTHON to enable conformance tests", detail)
	return ""
}

func parseMajorMinor(version string) (major, minor int, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) != 2 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return major, minor, true
}

func runPython(t *testing.T, python, path string) (stdout, stderr string, exit int) {
	t.Helper()
	cmd := exec.Command(python, filepath.Base(path))
	cmd.Dir = filepath.Dir(path)
	// Deterministic behaviour: fixed hash seed, no bytecode files, UTF-8 I/O.
	cmd.Env = append(os.Environ(),
		"PYTHONHASHSEED=0",
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONIOENCODING=utf-8",
	)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	return normalizeNewlines(out.String()), normalizeNewlines(errOut.String()), exitCode(err)
}

func runScute(t *testing.T, scute, path string) (stdout, stderr string, exit int) {
	t.Helper()
	cmd := exec.Command(scute, "run", path)
	cmd.Dir = filepath.Dir(path)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	return normalizeNewlines(out.String()), normalizeNewlines(errOut.String()), exitCode(err)
}

// backendUnsupported reports whether stderr is an explicit native-backend
// feature gap rather than a Python runtime error. Only the CLI's operational
// diagnostic carries the "native:" marker; a runtime TypeError can also contain
// the word "unsupported" and must not be mistaken for a skipped feature.
func backendUnsupported(stderr string) bool {
	if strings.Contains(stderr, "Traceback (most recent call last):") {
		return false
	}
	marked := strings.Contains(stderr, "scute: run: native:") ||
		strings.Contains(stderr, "internal error: native:")
	if !marked {
		return false
	}
	return strings.Contains(stderr, "not supported") ||
		strings.Contains(stderr, "unsupported")
}

func TestBackendUnsupportedClassification(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		stderr string
		want   bool
	}{
		{
			name:   "backend op gap",
			stderr: "scute: run: native: IR op RAISE is not supported by the native backend yet\n",
			want:   true,
		},
		{
			name:   "backend feature gap",
			stderr: "scute: run: native: big integers are not supported yet\n",
			want:   true,
		},
		{
			name:   "runtime unsupported operand",
			stderr: "Traceback (most recent call last):\nTypeError: unsupported operand type(s) for arithmetic\n",
			want:   false,
		},
		{
			name:   "runtime error mentioning native",
			stderr: "Traceback (most recent call last):\nTypeError: native: unsupported thing\n",
			want:   false,
		},
		{
			name:   "unrelated failure",
			stderr: "scute: run: native: clang failed: exit status 1\n",
			want:   false,
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := backendUnsupported(tc.stderr); got != tc.want {
				t.Errorf("backendUnsupported(%q) = %v, want %v", tc.stderr, got, tc.want)
			}
		})
	}
}

// normalizeNewlines makes output comparison platform-independent. Python's
// text-mode stdout uses CRLF on Windows; goldens and Scute's own output use LF.
func normalizeNewlines(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode()
	}
	return -1
}

// buildScute builds the CLI into a temporary directory and returns its path.
func buildScute(t *testing.T) string {
	t.Helper()
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolving repository root: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "scute")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/scute")
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building scute: %v\n%s", err, out)
	}
	return bin
}
