package integration_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// scuteBin is the binary under test, built once by TestMain.
var (
	scuteBin string
	repoRoot string
)

func TestMain(m *testing.M) {
	root, err := filepath.Abs("../..")
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot resolve repository root: %v\n", err)
		os.Exit(1)
	}
	repoRoot = root

	dir, err := os.MkdirTemp("", "scute-integration-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot create temp dir: %v\n", err)
		os.Exit(1)
	}
	bin := filepath.Join(dir, "scute")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}

	build := exec.Command("go", "build", "-o", bin, "./cmd/scute")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building scute failed: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}

	scuteBin = bin
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func runCLI(t *testing.T, stdin string, args ...string) (stdout, stderr string, exit int) {
	t.Helper()
	return runCLIWithEnv(t, stdin, nil, args...)
}

func runCLIWithEnv(t *testing.T, stdin string, env map[string]string, args ...string) (stdout, stderr string, exit int) {
	t.Helper()
	cmd := exec.Command(scuteBin, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	cmd.Env = commandEnv(env)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running scute %v: %v", args, err)
		}
		return out.String(), errOut.String(), exitErr.ExitCode()
	}
	return out.String(), errOut.String(), 0
}

// commandEnv builds a deterministic child environment: host PYTHONPATH is
// removed so tests do not depend on the developer's environment, and overrides
// replace any inherited values for the same variable.
func commandEnv(overrides map[string]string) []string {
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if sameEnvKey(name, "PYTHONPATH") {
			continue
		}
		if hasEnvOverride(overrides, name) {
			continue
		}
		env = append(env, entry)
	}
	keys := make([]string, 0, len(overrides))
	for name := range overrides {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		env = append(env, name+"="+overrides[name])
	}
	return env
}

func hasEnvOverride(overrides map[string]string, name string) bool {
	for candidate := range overrides {
		if sameEnvKey(candidate, name) {
			return true
		}
	}
	return false
}

func sameEnvKey(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func TestBinaryVersion(t *testing.T) {
	stdout, stderr, exit := runCLI(t, "", "version")
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr)
	}
	if !strings.Contains(stdout, "scute 0.0.0-dev") {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestBinaryHelp(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"--help"}} {
		stdout, stderr, exit := runCLI(t, "", args...)
		if exit != 0 {
			t.Errorf("scute %v: exit = %d, stderr = %s", args, exit, stderr)
		}
		if !strings.Contains(stdout, "Scute is a Python compiler written in Go.") {
			t.Errorf("scute %v: stdout missing tagline:\n%s", args, stdout)
		}
	}
}

func TestBinaryUnknownCommand(t *testing.T) {
	_, stderr, exit := runCLI(t, "", "explode")
	if exit != 2 {
		t.Errorf("exit = %d, want 2", exit)
	}
	if !strings.Contains(stderr, "unknown command") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestBinaryCheckExample(t *testing.T) {
	example := filepath.Join(repoRoot, "examples", "hello.py")
	_, stderr, exit := runCLI(t, "", "check", example)
	if exit != 0 {
		t.Errorf("exit = %d, want 0; stderr = %s", exit, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty for a syntactically valid example", stderr)
	}
}

func TestBinaryCompileWritesNativeExecutable(t *testing.T) {
	example := filepath.Join(repoRoot, "examples", "hello.py")
	output := filepath.Join(t.TempDir(), "hello")
	if runtime.GOOS == "windows" {
		output += ".exe"
	}
	stdout, stderr, exit := runCLI(t, "", "compile", example, "-o", output)
	if exit != 0 {
		t.Fatalf("compile exit = %d, stderr = %q", exit, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatalf("stat executable: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("output mode %v is not executable", info.Mode())
	}
	cmd := exec.Command(output)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("running compiled executable: %v (stderr %q)", err, errOut.String())
	}
	if out.String() != "Hello, Scute!\n" {
		t.Errorf("executable stdout = %q", out.String())
	}
}

func TestBinaryRunExample(t *testing.T) {
	example := filepath.Join(repoRoot, "examples", "hello.py")
	stdout, stderr, exit := runCLI(t, "", "run", example)
	if exit != 0 {
		t.Errorf("exit = %d, want 0", exit)
	}
	if stdout != "Hello, Scute!\n" {
		t.Errorf("stdout = %q, want %q", stdout, "Hello, Scute!\n")
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestBinaryCheckMissingFile(t *testing.T) {
	_, stderr, exit := runCLI(t, "", "check", filepath.Join(repoRoot, "does-not-exist.py"))
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	if !strings.Contains(stderr, "cannot read") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestBinaryCheckStdin(t *testing.T) {
	_, stderr, exit := runCLI(t, "print('hi')\n", "check", "-")
	if exit != 0 {
		t.Errorf("exit = %d, want 0; stderr = %s", exit, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestBinaryReportsParseDiagnostics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.py")
	if err := os.WriteFile(path, []byte("x =\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, exit := runCLI(t, "", "check", path)
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	for _, want := range []string{"error[PAR", "bad.py:1:4"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "not implemented") {
		t.Errorf("stderr = %q, want a parse diagnostic rather than a missing stage", stderr)
	}
}

func TestBinaryReportsSemanticDiagnostics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.py")
	if err := os.WriteFile(path, []byte("def f(a, a):\n    pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, exit := runCLI(t, "", "check", path)
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	for _, want := range []string{"error[SEM001]", "duplicate argument"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "not implemented") {
		t.Errorf("stderr = %q, want a semantic diagnostic rather than a missing stage", stderr)
	}
}

func TestBinaryReportsLexerDiagnostics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.py")
	if err := os.WriteFile(path, []byte("x = \"unterminated\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, exit := runCLI(t, "", "check", path)
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	for _, want := range []string{"error[LEX002]", "unterminated string", "bad.py:1:5"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "not implemented") {
		t.Errorf("stderr = %q, want a lexical diagnostic rather than a missing stage", stderr)
	}
}

func TestBinaryReportsEncodingDiagnostics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.py")
	if err := os.WriteFile(path, []byte("x = \xff\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, exit := runCLI(t, "", "check", path)
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	for _, want := range []string{"error[SRC001]", "invalid UTF-8", "bad.py:1:5"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
}

func TestBinaryRejectsUnavailableModule(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	if err := os.WriteFile(main, []byte("import csv\nprint(csv.MARKER)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, exit := runCLI(t, "", "run", main)
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	for _, want := range []string{"error[IMP001]", "cannot find module"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
}

func TestBinaryRunsLocalModuleImports(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "main.py")
	if err := os.WriteFile(main, []byte("import helper\nfrom helper import add\nprint(helper.VALUE)\nprint(add(2, 3))\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "helper.py"), []byte("print('helper init')\nVALUE = 42\n\ndef add(a, b):\n    return a + b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, exit := runCLI(t, "", "run", main)
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr)
	}
	if want := "helper init\n42\n5\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

// writeIntegrationTree writes a package tree into dir. Slash-separated file
// names create the intermediate directories.
func writeIntegrationTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, source := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBinaryRunsPackageImports(t *testing.T) {
	dir := t.TempDir()
	writeIntegrationTree(t, dir, map[string]string{
		"main.py":         "import pkg\nfrom pkg import mod\nprint(pkg.VALUE)\nprint(mod.twice(3))\nprint(pkg.sub.VALUE)\n",
		"pkg/__init__.py": "print('pkg init')\nVALUE = 7\nfrom . import sub\n",
		"pkg/mod.py":      "def twice(x):\n    return x * 2\n",
		"pkg/sub.py":      "from . import mod\nVALUE = mod.twice(5)\n",
	})
	stdout, stderr, exit := runCLI(t, "", "run", filepath.Join(dir, "main.py"))
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr)
	}
	if want := "pkg init\n7\n6\n10\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestBinaryImportSearchPaths(t *testing.T) {
	libDir := t.TempDir()
	extraDir := t.TempDir()
	writeIntegrationTree(t, libDir, map[string]string{
		"helper.py": "VALUE = 42\n\ndef add(a, b):\n    return a + b\n",
		"alpha.py":  "VALUE = 'alpha'\n",
	})
	writeIntegrationTree(t, extraDir, map[string]string{
		"beta.py": "VALUE = 'beta'\n",
	})

	mainDir := t.TempDir()
	main := filepath.Join(mainDir, "main.py")
	if err := os.WriteFile(main, []byte("import helper\nprint(helper.VALUE)\nprint(helper.add(2, 3))\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	splitMain := filepath.Join(mainDir, "split_main.py")
	if err := os.WriteFile(splitMain, []byte("import alpha\nimport beta\nprint(alpha.VALUE)\nprint(beta.VALUE)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missingMain := filepath.Join(mainDir, "missing_main.py")
	if err := os.WriteFile(missingMain, []byte("import does_not_exist\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "42\n5\n"
	sep := string(os.PathListSeparator)

	t.Run("run with -I", func(t *testing.T) {
		stdout, stderr, exit := runCLI(t, "", "run", "-I", libDir, main)
		if exit != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr)
		}
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("run with --import-path=", func(t *testing.T) {
		stdout, stderr, exit := runCLI(t, "", "run", "--import-path="+libDir, main)
		if exit != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr)
		}
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("compile with --import-path", func(t *testing.T) {
		output := filepath.Join(t.TempDir(), "program")
		if runtime.GOOS == "windows" {
			output += ".exe"
		}
		stdout, stderr, exit := runCLI(t, "", "compile", main, "--import-path", libDir, "-o", output)
		if exit != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		cmd := exec.Command(output)
		var out, errOut bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		if err := cmd.Run(); err != nil {
			t.Fatalf("running compiled executable: %v (stderr %q)", err, errOut.String())
		}
		if out.String() != want {
			t.Errorf("executable stdout = %q, want %q", out.String(), want)
		}
	})

	t.Run("run with PYTHONPATH", func(t *testing.T) {
		stdout, stderr, exit := runCLIWithEnv(t, "", map[string]string{"PYTHONPATH": libDir}, "run", main)
		if exit != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr)
		}
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("PYTHONPATH split ignores empty components", func(t *testing.T) {
		pythonPath := libDir + sep + sep + extraDir + sep
		stdout, stderr, exit := runCLIWithEnv(t, "", map[string]string{"PYTHONPATH": pythonPath}, "run", splitMain)
		if exit != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr)
		}
		if want := "alpha\nbeta\n"; stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("missing module still fails", func(t *testing.T) {
		_, stderr, exit := runCLI(t, "", "run", "-I", libDir, missingMain)
		if exit != 1 {
			t.Errorf("exit = %d, want 1", exit)
		}
		for _, want := range []string{"error[IMP001]", "cannot find module"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr missing %q:\n%s", want, stderr)
			}
		}
	})
}

func TestBinaryCheckJSON(t *testing.T) {
	example := filepath.Join(repoRoot, "examples", "hello.py")
	stdout, stderr, exit := runCLI(t, "", "check", "--json", example)
	if exit != 0 {
		t.Fatalf("exit = %d, stderr = %q", exit, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	var env struct {
		Schema      string            `json:"schema"`
		Version     int               `json:"version"`
		Diagnostics []json.RawMessage `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(stderr), &env); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stderr)
	}
	if env.Schema != "scute.diagnostics" || env.Version != 1 {
		t.Errorf("schema/version = %q/%d", env.Schema, env.Version)
	}
	if env.Diagnostics == nil || len(env.Diagnostics) != 0 {
		t.Errorf("diagnostics = %v, want empty array", env.Diagnostics)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "bad.py")
	if err := os.WriteFile(path, []byte("x =\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, exit = runCLI(t, "", "check", "--json", path)
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	env.Diagnostics = nil
	if err := json.Unmarshal([]byte(stderr), &env); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stderr)
	}
	if len(env.Diagnostics) == 0 {
		t.Fatalf("diagnostics = %s, want a parse diagnostic", stderr)
	}
}

func TestBinarySuggestionHumanAndJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.py")
	src := "def outer():\n    option = 1\n    def inner():\n        nonlocal opton\n"
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, exit := runCLI(t, "", "check", path)
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	if !strings.Contains(stderr, `= note: did you mean "option"?`) {
		t.Errorf("stderr missing suggestion:\n%s", stderr)
	}
	_, stderr, exit = runCLI(t, "", "check", "--json", path)
	if exit != 1 {
		t.Errorf("JSON exit = %d, want 1", exit)
	}
	var env struct {
		Diagnostics []struct {
			Code  string `json:"code"`
			Notes []struct {
				Message string `json:"message"`
			} `json:"notes"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(stderr), &env); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stderr)
	}
	if len(env.Diagnostics) != 1 || env.Diagnostics[0].Code != "SEM011" {
		t.Fatalf("diagnostics = %+v", env.Diagnostics)
	}
	if len(env.Diagnostics[0].Notes) != 1 || env.Diagnostics[0].Notes[0].Message != `did you mean "option"?` {
		t.Errorf("notes = %+v", env.Diagnostics[0].Notes)
	}
}

func TestBinaryReportsPackageDiagnosticsAgainstTheRightFile(t *testing.T) {
	dir := t.TempDir()
	writeIntegrationTree(t, dir, map[string]string{
		"main.py":         "import pkg.mod\n",
		"pkg/__init__.py": "",
		"pkg/mod.py":      "from .. import VALUE\n",
	})
	_, stderr, exit := runCLI(t, "", "run", filepath.Join(dir, "main.py"))
	if exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	for _, want := range []string{"error[IMP005]", "attempted relative import beyond top-level package",
		filepath.Join("pkg", "mod.py") + ":1:1", "from .. import VALUE"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
}
