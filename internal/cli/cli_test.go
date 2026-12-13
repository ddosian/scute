package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/cli"
	"github.com/ddosian/scute/internal/version"
)

func run(t *testing.T, stdin string, color bool, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = cli.Run(context.Background(), cli.Env{
		Stdin:  strings.NewReader(stdin),
		Stdout: &out,
		Stderr: &errOut,
		Color:  color,
	}, args)
	return out.String(), errOut.String(), code
}

func writeSource(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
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
	for _, cmd := range []string{"check", "compile", "run"} {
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
	for _, cmd := range []string{"check", "compile", "run"} {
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
			if !strings.Contains(stdout, "not implemented yet") {
				t.Errorf("help must state that the command is not implemented:\n%s", stdout)
			}
		})
	}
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

func TestFrontendNotImplemented(t *testing.T) {
	t.Parallel()
	path := writeSource(t, "ok.py", "print('hello')\n")
	for _, cmd := range []string{"check", "compile", "run"} {
		cmd := cmd
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			_, stderr, code := run(t, "", false, cmd, path)
			if code != cli.ExitFailure {
				t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
			}
			if !strings.Contains(stderr, "not implemented yet") {
				t.Errorf("stderr = %q, want an explicit not-implemented message", stderr)
			}
			if !strings.Contains(stderr, "Phase 2") {
				t.Errorf("stderr = %q, want the roadmap milestone", stderr)
			}
		})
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
	if code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", code, cli.ExitFailure)
	}
	// The source is valid, so the reported failure must be the missing stage.
	if !strings.Contains(stderr, "not implemented yet") {
		t.Errorf("stderr = %q", stderr)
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
