package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/cli"
	"github.com/ddosian/scute/internal/version"
	"github.com/ddosian/scute/pkg/diagnostics"
)

type testJSONEnvelope struct {
	Schema      string               `json:"schema"`
	Version     int                  `json:"version"`
	Diagnostics []testJSONDiagnostic `json:"diagnostics"`
}

type testJSONDiagnostic struct {
	File     string         `json:"file"`
	Severity string         `json:"severity"`
	Code     string         `json:"code"`
	Message  string         `json:"message"`
	Range    *testJSONRange `json:"range"`
	Notes    []testJSONNote `json:"notes"`
}

type testJSONRange struct {
	Start testJSONPosition `json:"start"`
	End   testJSONPosition `json:"end"`
}

type testJSONPosition struct {
	Offset int `json:"offset"`
	Line   int `json:"line"`
	Column int `json:"column"`
}

type testJSONNote struct {
	Message string         `json:"message"`
	Range   *testJSONRange `json:"range"`
}

func parseJSONDiagnostics(t *testing.T, text string) testJSONEnvelope {
	t.Helper()
	if strings.Contains(text, "error[") || strings.Contains(text, "-->") {
		t.Errorf("JSON output contains human diagnostics:\n%s", text)
	}
	var env testJSONEnvelope
	if err := json.Unmarshal([]byte(text), &env); err != nil {
		t.Fatalf("invalid JSON diagnostics: %v\n%s", err, text)
	}
	if env.Schema != diagnostics.JSONSchema {
		t.Errorf("schema = %q, want %q", env.Schema, diagnostics.JSONSchema)
	}
	if env.Version != diagnostics.JSONSchemaVersion {
		t.Errorf("version = %d, want %d", env.Version, diagnostics.JSONSchemaVersion)
	}
	if env.Diagnostics == nil {
		t.Errorf("diagnostics is null, want JSON array:\n%s", text)
	}
	return env
}

func noEnv(string) (string, bool) { return "", false }

func run(t *testing.T, stdin string, color bool, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	return runWithLookupEnv(t, stdin, color, noEnv, args...)
}

func runWithLookupEnv(t *testing.T, stdin string, color bool, lookupEnv func(string) (string, bool), args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = cli.Run(context.Background(), cli.Env{
		Stdin:     strings.NewReader(stdin),
		Stdout:    &out,
		Stderr:    &errOut,
		Color:     color,
		LookupEnv: lookupEnv,
	}, args)
	return out.String(), errOut.String(), code
}

func envLookup(values map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
}

func writeSource(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeModule(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHelp(t *testing.T) {
	t.Parallel()

	t.Run("no arguments", func(t *testing.T) {
		t.Parallel()
		stdout, stderr, code := run(t, "", false)
		if code != cli.ExitOK {
			t.Errorf("exit = %d, want %d", code, cli.ExitOK)
		}
		for _, want := range []string{"Scute is a Python compiler", "check", "compile", "run", "version"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("help output missing %q:\n%s", want, stdout)
			}
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want empty", stderr)
		}
	})

	t.Run("help command", func(t *testing.T) {
		t.Parallel()
		stdout, _, code := run(t, "", false, "help", "check")
		if code != cli.ExitOK {
			t.Errorf("exit = %d, want %d", code, cli.ExitOK)
		}
		if !strings.Contains(stdout, "scute check FILE") {
			t.Errorf("check help missing usage:\n%s", stdout)
		}
	})

	t.Run("help for unknown command", func(t *testing.T) {
		t.Parallel()
		_, stderr, code := run(t, "", false, "help", "frobnicate")
		if code != cli.ExitUsage {
			t.Errorf("exit = %d, want %d", code, cli.ExitUsage)
		}
		if !strings.Contains(stderr, "unknown command") {
			t.Errorf("stderr = %q", stderr)
		}
	})

	t.Run("dash h", func(t *testing.T) {
		t.Parallel()
		stdout, _, code := run(t, "", false, "-h")
		if code != cli.ExitOK || !strings.Contains(stdout, "Usage:") {
			t.Errorf("exit = %d, stdout = %q", code, stdout)
		}
	})
}

func TestVersion(t *testing.T) {
	t.Parallel()
	stdout, stderr, code := run(t, "", false, "version")
	if code != cli.ExitOK {
		t.Errorf("exit = %d, want %d", code, cli.ExitOK)
	}
	if !strings.Contains(stdout, version.Short()) {
		t.Errorf("version output %q does not contain %q", stdout, version.Short())
	}
	if !strings.Contains(stdout, "commit:") || !strings.Contains(stdout, "go:") {
		t.Errorf("version output is missing build fields:\n%s", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestUnknownCommand(t *testing.T) {
	t.Parallel()
	stdout, stderr, code := run(t, "", false, "transmogrify")
	if code != cli.ExitUsage {
		t.Errorf("exit = %d, want %d", code, cli.ExitUsage)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, `unknown command "transmogrify"`) {
		t.Errorf("stderr = %q", stderr)
	}
	if !strings.Contains(stderr, "Usage:") {
		t.Errorf("stderr does not include usage:\n%s", stderr)
	}
}

func TestMissingFileArgument(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"check", "build", "compile", "run"} {
		cmd := cmd
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			_, stderr, code := run(t, "", false, cmd)
			if code != cli.ExitUsage {
				t.Errorf("exit = %d, want %d", code, cli.ExitUsage)
			}
			if !strings.Contains(stderr, "missing FILE") {
				t.Errorf("stderr = %q", stderr)
			}
		})
	}
}

func TestTooManyArguments(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, "", false, "check", "a.py", "b.py")
	if code != cli.ExitUsage {
		t.Errorf("exit = %d, want %d", code, cli.ExitUsage)
	}
	if !strings.Contains(stderr, "expected one FILE") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestUnknownFlag(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, "", false, "check", "--frobnicate", "x.py")
	if code != cli.ExitUsage {
		t.Errorf("exit = %d, want %d", code, cli.ExitUsage)
	}
	if !strings.Contains(stderr, "frobnicate") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestCommandDashH(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"check", "build", "compile", "run"} {
		cmd := cmd
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			stdout, _, code := run(t, "", false, cmd, "-h")
			if code != cli.ExitOK {
				t.Errorf("exit = %d, want %d", code, cli.ExitOK)
			}
			if !strings.Contains(stdout, "scute "+cmd+" FILE") {
				t.Errorf("help missing usage:\n%s", stdout)
			}
			switch cmd {
			case "check":
				if !strings.Contains(stdout, "parsing") {
					t.Errorf("check help must describe the implemented parser:\n%s", stdout)
				}
			case "build", "compile":
				if !strings.Contains(stdout, "native executable") {
					t.Errorf("%s help must describe the native executable:\n%s", cmd, stdout)
				}
			case "run":
				if !strings.Contains(stdout, "native") {
					t.Errorf("run help must describe native execution:\n%s", stdout)
				}
			}
		})
	}
}

func TestBuildTargetFlagValidation(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "ok.py", "print('hi')\n")

	_, stderr, code := run(t, "", false, "build", path, "--target", "plan9/amd64")
	if code != cli.ExitUsage {
		t.Errorf("exit = %d, want %d", code, cli.ExitUsage)
	}
	for _, want := range []string{`unsupported target "plan9/amd64"`, "darwin/arm64", "windows/arm64"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q: %q", want, stderr)
		}
	}
	_, stderr, code = run(t, "", false, "compile", path, "--target=")
	if code != cli.ExitUsage {
		t.Errorf("--target= exit = %d, want %d", code, cli.ExitUsage)
	}
	if !strings.Contains(stderr, "requires a non-empty target") {
		t.Errorf("stderr = %q, want non-empty target error", stderr)
	}

	_, stderr, code = run(t, "", false, "build", path, "--target")
	if code != cli.ExitUsage {
		t.Errorf("missing --target exit = %d, want %d", code, cli.ExitUsage)
	}
	if !strings.Contains(stderr, "requires a target") {
		t.Errorf("stderr = %q, want missing-target error", stderr)
	}
}

func TestBuildHelpMentionsDynamicTargets(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"build", "compile"} {
		stdout, _, code := run(t, "", false, cmd, "-h")
		if code != cli.ExitOK {
			t.Errorf("%s -h exit = %d", cmd, code)
			continue
		}
		for _, want := range []string{"--target OS/ARCH", "linux/amd64", "windows/arm64"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("%s help missing %q:\n%s", cmd, want, stdout)
			}
		}
	}
}

func TestImportPathHelp(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"check", "build", "compile", "run"} {
		cmd := cmd
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			stdout, _, code := run(t, "", false, cmd, "-h")
			if code != cli.ExitOK {
				t.Fatalf("%s -h exit = %d", cmd, code)
			}
			for _, want := range []string{"-I DIR", "--import-path DIR", "--import-path=DIR", "PYTHONPATH", "FILE's directory"} {
				if !strings.Contains(stdout, want) {
					t.Errorf("%s help missing %q:\n%s", cmd, want, stdout)
				}
			}
		})
	}
}

func TestImportPathFlagValidation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing short directory", []string{"-I"}, "requires a directory"},
		{"missing long directory", []string{"--import-path"}, "requires a directory"},
		{"empty short equals", []string{"-I="}, "requires a non-empty directory"},
		{"empty long equals", []string{"--import-path="}, "requires a non-empty directory"},
		{"empty short argument", []string{"-I", ""}, "requires a non-empty directory"},
		{"flag instead of directory", []string{"-I", "--json"}, "requires a directory"},
	}
	for _, cmd := range []string{"check", "build", "compile", "run"} {
		cmd := cmd
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			for _, tc := range cases {
				tc := tc
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					args := append([]string{cmd}, tc.args...)
					_, stderr, code := run(t, "", false, args...)
					if code != cli.ExitUsage {
						t.Errorf("exit = %d, want %d; stderr = %q", code, cli.ExitUsage, stderr)
					}
					for _, want := range []string{tc.want, "usage: scute " + cmd} {
						if !strings.Contains(stderr, want) {
							t.Errorf("stderr missing %q: %q", want, stderr)
						}
					}
				})
			}
		})
	}
}

func TestImportSearchPathResolution(t *testing.T) {
	t.Parallel()
	firstLib := t.TempDir()
	secondLib := t.TempDir()
	writeModule(t, firstLib, "helper.py", "VALUE = 'first'\n")
	writeModule(t, secondLib, "helper.py", "VALUE = 'second'\n")
	writeModule(t, firstLib, "alpha.py", "VALUE = 'alpha'\n")
	writeModule(t, secondLib, "beta.py", "VALUE = 'beta'\n")

	sourceDir := t.TempDir()
	main := filepath.Join(sourceDir, "main.py")
	if err := os.WriteFile(main, []byte("import helper\nprint(helper.VALUE)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	splitMain := filepath.Join(sourceDir, "split_main.py")
	if err := os.WriteFile(splitMain, []byte("import alpha\nimport beta\nprint(alpha.VALUE)\nprint(beta.VALUE)\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	sep := string(os.PathListSeparator)
	cases := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"single short flag", []string{"-I", firstLib, main}, nil, "first\n"},
		{"single long equals", []string{"--import-path=" + secondLib, main}, nil, "second\n"},
		{"repeated flags keep order", []string{"-I", firstLib, "-I", secondLib, main}, nil, "first\n"},
		{"repeated flags reversed", []string{"--import-path", secondLib, "-I", firstLib, main}, nil, "second\n"},
		{"pythonpath fallback", []string{main}, map[string]string{"PYTHONPATH": firstLib}, "first\n"},
		{"split ignores empty components", []string{splitMain}, map[string]string{"PYTHONPATH": firstLib + sep + sep + secondLib + sep}, "alpha\nbeta\n"},
		{"explicit flag precedes pythonpath", []string{"-I", secondLib, main}, map[string]string{"PYTHONPATH": firstLib}, "second\n"},
		{"short equals precedes pythonpath", []string{"-I=" + secondLib, main}, map[string]string{"PYTHONPATH": firstLib}, "second\n"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			args := append([]string{"run"}, tc.args...)
			stdout, stderr, code := runWithLookupEnv(t, "", false, envLookup(tc.env), args...)
			if code != cli.ExitOK {
				t.Fatalf("exit = %d, want %d; stderr = %q", code, cli.ExitOK, stderr)
			}
			if stdout != tc.want {
				t.Errorf("stdout = %q, want %q", stdout, tc.want)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
		})
	}
}

func TestBuildCrossTargetDefaultOutput(t *testing.T) {
	t.Parallel()
	requireCrossCompileToolchain(t)

	target := "windows/amd64"
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		target = "windows/arm64"
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "program.py")
	if err := os.WriteFile(source, []byte("print('cross')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run(t, "", false, "compile", source, "--target", target)
	if code != cli.ExitOK {
		t.Fatalf("compile exit = %d, stderr = %q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	output := filepath.Join(dir, "program.exe")
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("reading cross-target output: %v", err)
	}
	if len(data) < 2 || data[0] != 'M' || data[1] != 'Z' {
		t.Errorf("output is not a PE executable")
	}
}

func requireCrossCompileToolchain(t *testing.T) {
	t.Helper()
	clang := os.Getenv("SCUTE_CLANG")
	if clang == "" {
		clang = "clang"
	}
	if _, err := exec.LookPath(clang); err != nil {
		t.Skipf("clang is required for cross-target tests: %v", err)
	}
	for _, linker := range []string{"ld.lld", "ld64.lld", "lld-link"} {
		if crossLinkerAvailable(clang, linker) {
			continue
		}
		t.Skipf("cross-target tests require LLVM lld (%s not found)", linker)
	}
}

func crossLinkerAvailable(clang, name string) bool {
	out, err := exec.Command(clang, "--print-prog-name="+name).Output()
	if err == nil {
		path := strings.TrimSpace(string(out))
		if path != "" && path != name {
			if _, statErr := os.Stat(path); statErr == nil {
				return true
			}
		}
	}
	for _, candidate := range []string{name, name + ".exe"} {
		if _, err := exec.LookPath(candidate); err == nil {
			return true
		}
	}
	return false
}

func TestUnreadableFile(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, "", false, "check", filepath.Join(t.TempDir(), "nope.py"))
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	if !strings.Contains(stderr, "cannot read") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestFrontendStages(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "ok.py", "print('hello')\n")

	_, stderr, code := run(t, "", false, "check", path)
	if code != cli.ExitOK {
		t.Errorf("check exit = %d, want %d; stderr = %q", code, cli.ExitOK, stderr)
	}
	if stderr != "" {
		t.Errorf("check stderr = %q, want empty for valid syntax", stderr)
	}

	stdout, stderr, code := run(t, "", false, "compile", path)
	if code != cli.ExitOK {
		t.Errorf("compile exit = %d, want %d; stderr = %q", code, cli.ExitOK, stderr)
	}
	if stdout != "" {
		t.Errorf("compile stdout = %q, want empty", stdout)
	}
	executable := strings.TrimSuffix(path, ".py")
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	info, err := os.Stat(executable)
	if err != nil {
		t.Fatalf("stat executable: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("compiled output mode %v is not executable", info.Mode())
	}

	stdout, stderr, code = run(t, "", false, "run", path)
	if code != cli.ExitOK {
		t.Errorf("run exit = %d, want %d; stderr = %q", code, cli.ExitOK, stderr)
	}
	if stdout != "hello\n" {
		t.Errorf("run stdout = %q, want %q", stdout, "hello\n")
	}
	if stderr != "" {
		t.Errorf("run stderr = %q, want empty", stderr)
	}
}

func TestCheckReportsSourceDiagnostics(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "ok\n\xff\n")
	_, stderr, code := run(t, "", false, "check", path)
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	for _, want := range []string{"error[SRC001]", "invalid UTF-8 byte 0xFF", "bad.py:2:1", "-->", "^"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "not implemented") {
		t.Errorf("source diagnostics should be reported before the missing-stage error:\n%s", stderr)
	}
}

func TestCheckReportsLexerDiagnostics(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "x = \"unterminated\n")
	_, stderr, code := run(t, "", false, "check", path)
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	for _, want := range []string{"error[LEX002]", "unterminated string", "bad.py:1:5"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "not implemented") {
		t.Errorf("lexical diagnostics should be reported before the missing-stage error:\n%s", stderr)
	}
}

func TestCheckReportsSemanticDiagnostics(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "def f(a, a):\n    pass\n")
	_, stderr, code := run(t, "", false, "check", path)
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	for _, want := range []string{"error[SEM001]", "duplicate argument"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "not implemented") {
		t.Errorf("semantic diagnostics should be reported instead of a missing stage:\n%s", stderr)
	}
}

func TestCheckRendersColorsWhenEnabled(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "a\x00b\n")
	_, stderr, code := run(t, "", true, "check", path)
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	if !strings.Contains(stderr, "\x1b[") {
		t.Errorf("colored output expected, got:\n%q", stderr)
	}
}

func TestCheckReadsStdin(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, "print('from stdin')\n", false, "check", "-")
	if code != cli.ExitOK {
		t.Errorf("exit = %d, want %d", code, cli.ExitOK)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
}

func TestCheckReportsParseDiagnostics(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "x =\n")
	_, stderr, code := run(t, "", false, "check", path)
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	for _, want := range []string{"error[PAR", "bad.py:1:4"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "not implemented") {
		t.Errorf("parse diagnostics should be reported instead of a missing stage:\n%s", stderr)
	}
}

func TestCheckStdinEncodingErrorUsesPseudoName(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, "\xff\n", false, "check", "-")
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	if !strings.Contains(stderr, "<stdin>:1:1") {
		t.Errorf("stderr = %q, want the stdin pseudo-filename", stderr)
	}
}

func TestCancelledContext(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "ok.py", "x = 1\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var out, errOut bytes.Buffer
	code := cli.Run(ctx, cli.Env{Stdout: &out, Stderr: &errOut}, []string{"check", path})
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	if !strings.Contains(errOut.String(), "interrupted") {
		t.Errorf("stderr = %q, want an interruption message", errOut.String())
	}
}

func TestCheckJSONSuccess(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "ok.py", "x = 1\n")
	stdout, stderr, code := run(t, "", false, "check", "--json", path)
	if code != cli.ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, cli.ExitOK, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	env := parseJSONDiagnostics(t, stderr)
	if len(env.Diagnostics) != 0 {
		t.Errorf("diagnostics = %+v, want empty", env.Diagnostics)
	}
}

func TestCheckJSONFailure(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "x =\n")
	stdout, stderr, code := run(t, "", false, "check", path, "--json")
	if code != cli.ExitFailure {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, cli.ExitFailure, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	env := parseJSONDiagnostics(t, stderr)
	if len(env.Diagnostics) == 0 {
		t.Fatal("missing parse diagnostic")
	}
	d := env.Diagnostics[0]
	if d.File != path {
		t.Errorf("file = %q, want input path %q", d.File, path)
	}
	if d.Severity != "error" {
		t.Errorf("severity = %q, want error", d.Severity)
	}
	if !strings.HasPrefix(d.Code, "PAR") {
		t.Errorf("code = %q, want PAR code", d.Code)
	}
	if d.Message == "" {
		t.Error("message is empty")
	}
	if d.Range == nil {
		t.Fatal("range is null")
	}
	if d.Range.Start.Line != 1 || d.Range.Start.Column != 4 || d.Range.Start.Offset < 0 {
		t.Errorf("range start = %+v", d.Range.Start)
	}
	if d.Range.End.Offset < d.Range.Start.Offset {
		t.Errorf("range end %+v precedes start %+v", d.Range.End, d.Range.Start)
	}
}

func TestCheckJSONStdin(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, "\xff\n", false, "check", "--json", "-")
	if code != cli.ExitFailure {
		t.Fatalf("exit = %d, want %d", code, cli.ExitFailure)
	}
	env := parseJSONDiagnostics(t, stderr)
	if len(env.Diagnostics) != 1 || env.Diagnostics[0].File != "<stdin>" {
		t.Errorf("diagnostics = %+v", env.Diagnostics)
	}
	if env.Diagnostics[0].Code != "SRC001" {
		t.Errorf("code = %q, want SRC001", env.Diagnostics[0].Code)
	}
}

func TestJSONDiagnosticsForAllCommands(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "x =\n")
	for _, cmd := range []string{"build", "compile", "run"} {
		cmd := cmd
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			stdout, stderr, code := run(t, "", false, cmd, "--json", path)
			if code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d; stderr = %q", code, cli.ExitFailure, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			env := parseJSONDiagnostics(t, stderr)
			if len(env.Diagnostics) == 0 || !strings.HasPrefix(env.Diagnostics[0].Code, "PAR") {
				t.Errorf("diagnostics = %+v, want a PAR diagnostic", env.Diagnostics)
			}
		})
	}
}

func TestCheckSuggestionHumanAndJSON(t *testing.T) {
	t.Parallel()
	src := "def outer():\n    option = 1\n    def inner():\n        nonlocal opton\n"
	path := writeSource(t, "bad.py", src)

	_, human, code := run(t, "", false, "check", path)
	if code != cli.ExitFailure {
		t.Errorf("human exit = %d, want %d", code, cli.ExitFailure)
	}
	for _, want := range []string{
		"error[SEM011]",
		`no binding for nonlocal "opton" found`,
		`= note: did you mean "option"?`,
	} {
		if !strings.Contains(human, want) {
			t.Errorf("human output missing %q:\n%s", want, human)
		}
	}

	_, stderr, code := run(t, "", false, "check", "--json", path)
	if code != cli.ExitFailure {
		t.Errorf("JSON exit = %d, want %d", code, cli.ExitFailure)
	}
	env := parseJSONDiagnostics(t, stderr)
	if len(env.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one", env.Diagnostics)
	}
	d := env.Diagnostics[0]
	if d.Code != "SEM011" || d.Severity != "error" {
		t.Errorf("diagnostic = %+v, want SEM011 error", d)
	}
	if d.Message != `no binding for nonlocal "opton" found` {
		t.Errorf("message = %q, want the original error message", d.Message)
	}
	if len(d.Notes) != 1 || d.Notes[0].Message != `did you mean "option"?` {
		t.Errorf("notes = %+v, want option suggestion", d.Notes)
	}
}

func TestCheckSecondaryNoteHumanAndJSON(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "bad.py", "def f(a, a):\n    pass\n")

	_, human, code := run(t, "", false, "check", path)
	if code != cli.ExitFailure {
		t.Errorf("human exit = %d, want %d", code, cli.ExitFailure)
	}
	for _, want := range []string{
		"note[SEM001]",
		`first "a" parameter defined here`,
		"error[SEM001]",
		`duplicate argument "a" in function definition`,
	} {
		if !strings.Contains(human, want) {
			t.Errorf("human output missing %q:\n%s", want, human)
		}
	}

	_, stderr, code := run(t, "", false, "check", "--json", path)
	if code != cli.ExitFailure {
		t.Errorf("JSON exit = %d, want %d", code, cli.ExitFailure)
	}
	env := parseJSONDiagnostics(t, stderr)
	var note, primary *testJSONDiagnostic
	for i := range env.Diagnostics {
		d := &env.Diagnostics[i]
		switch d.Severity {
		case "note":
			note = d
		case "error":
			primary = d
		}
	}
	if note == nil || primary == nil {
		t.Fatalf("diagnostics = %+v, want one note and one error", env.Diagnostics)
	}
	if note.Code != "SEM001" || note.Range == nil {
		t.Errorf("note diagnostic = %+v", note)
	}
	if primary.Message != `duplicate argument "a" in function definition` || primary.Range == nil {
		t.Errorf("primary diagnostic = %+v", primary)
	}
	if note.Range.Start.Offset >= primary.Range.Start.Offset {
		t.Errorf("note range %+v should precede error range %+v", note.Range.Start, primary.Range.Start)
	}
}

func TestImportSuggestionJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "helper.py"), []byte("VALUE = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "main.py")
	if err := os.WriteFile(main, []byte("from helper import VALUR\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run(t, "", false, "build", "--json", main)
	if code != cli.ExitFailure {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, cli.ExitFailure, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	env := parseJSONDiagnostics(t, stderr)
	if len(env.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one", env.Diagnostics)
	}
	d := env.Diagnostics[0]
	if d.Code != "IMP004" {
		t.Errorf("code = %q, want IMP004", d.Code)
	}
	if len(d.Notes) != 1 || d.Notes[0].Message != `did you mean "VALUE"?` {
		t.Errorf("notes = %+v, want VALUE suggestion", d.Notes)
	}
}

func TestJSONFlagAfterFileAndInvalidValue(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "ok.py", "x = 1\n")
	_, stderr, code := run(t, "", false, "check", path, "--json")
	if code != cli.ExitOK {
		t.Fatalf("exit = %d, want %d; stderr = %q", code, cli.ExitOK, stderr)
	}
	parseJSONDiagnostics(t, stderr)

	_, stderr, code = run(t, "", false, "build", "--json=maybe", path)
	if code != cli.ExitUsage {
		t.Errorf("exit = %d, want %d", code, cli.ExitUsage)
	}
	if !strings.Contains(stderr, "invalid value") {
		t.Errorf("stderr = %q", stderr)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
