package native_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeExceptionRaiseBuiltins covers explicit raise of the built-in
// exception names: the uncaught report is traceback-shaped, names the exception
// type, renders str(args) and exits with status 1.
func TestNativeExceptionRaiseBuiltins(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		stderr string
	}{
		{
			name:   "value error",
			source: "raise ValueError(\"boom\")\n",
			stderr: "Traceback (most recent call last):\n  File \"container.py\", line 1, in <module>\nValueError: boom\n",
		},
		{
			name:   "type error",
			source: "raise TypeError(\"bad\")\n",
			stderr: "Traceback (most recent call last):\n  File \"container.py\", line 1, in <module>\nTypeError: bad\n",
		},
		{
			name:   "bare class",
			source: "raise ValueError\n",
			stderr: "Traceback (most recent call last):\n  File \"container.py\", line 1, in <module>\nValueError\n",
		},
		{
			name:   "assertion",
			source: "assert False, \"nope\"\n",
			stderr: "Traceback (most recent call last):\n  File \"container.py\", line 1, in <module>\nAssertionError: nope\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 1 {
				t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != "" {
				t.Errorf("stdout = %q, want empty", run.stdout)
			}
			if run.stderr != test.stderr {
				t.Errorf("stderr = %q, want %q", run.stderr, test.stderr)
			}
		})
	}
}

// TestNativeExceptionArgsAndText covers the args attribute and the str/repr
// rendering used by the uncaught report.
func TestNativeExceptionArgsAndText(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `exc = ValueError("a", 2)
print(exc.args)
print(exc.args[0])
print(exc.args[1])
print(str(exc))
print(repr(exc))
print(repr(ValueError()))
print(str(ValueError()))
print(repr(ValueError("x")))
print(str(ValueError("x")))
print(repr(ValueError))
raise exc
`)
	wantOut := "('a', 2)\na\n2\n('a', 2)\nValueError('a', 2)\nValueError()\n\nValueError('x')\nx\n<class 'ValueError'>\n"
	if run.stdout != wantOut {
		t.Errorf("stdout = %q, want %q", run.stdout, wantOut)
	}
	wantErr := "Traceback (most recent call last):\n  File \"container.py\", line 12, in <module>\nValueError: ('a', 2)\n"
	if run.stderr != wantErr {
		t.Errorf("stderr = %q, want %q", run.stderr, wantErr)
	}
	if run.status != 1 {
		t.Errorf("status = %d, want 1", run.status)
	}
}

// TestNativeExceptionRaiseFrom covers explicit cause chaining. The report is a
// simple two-exception chain; frame metadata is P7.16.
func TestNativeExceptionRaiseFrom(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	const separator = "The above exception was the direct cause of the following exception:"

	t.Run("chain", func(t *testing.T) {
		t.Parallel()
		run := runNative(t, "raise ValueError(\"outer\") from TypeError(\"inner\")\n")
		if run.status != 1 {
			t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
		}
		for _, want := range []string{
			"Traceback (most recent call last):",
			"TypeError: inner",
			separator,
			"ValueError: outer",
		} {
			if !strings.Contains(run.stderr, want) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, want)
			}
		}
		cause := strings.Index(run.stderr, "TypeError: inner")
		note := strings.Index(run.stderr, separator)
		outer := strings.Index(run.stderr, "ValueError: outer")
		if !(cause < note && note < outer) {
			t.Errorf("stderr = %q, want cause then separator then outer exception", run.stderr)
		}
	})

	t.Run("from none", func(t *testing.T) {
		t.Parallel()
		run := runNative(t, "raise ValueError(\"x\") from None\n")
		want := "Traceback (most recent call last):\n  File \"container.py\", line 1, in <module>\nValueError: x\n"
		if run.stderr != want {
			t.Errorf("stderr = %q, want %q", run.stderr, want)
		}
	})

	t.Run("class cause", func(t *testing.T) {
		t.Parallel()
		run := runNative(t, "raise ValueError(\"x\") from TypeError\n")
		if !strings.Contains(run.stderr, "TypeError\n") {
			t.Errorf("stderr = %q, want a bare TypeError cause line", run.stderr)
		}
		if !strings.Contains(run.stderr, "ValueError: x") {
			t.Errorf("stderr = %q, want it to contain the outer exception", run.stderr)
		}
	})

	t.Run("invalid cause", func(t *testing.T) {
		t.Parallel()
		run := runNative(t, "raise ValueError(\"x\") from 5\n")
		want := "Traceback (most recent call last):\n  File \"container.py\", line 1, in <module>\nTypeError: exception causes must derive from BaseException\n"
		if run.stderr != want {
			t.Errorf("stderr = %q, want %q", run.stderr, want)
		}
	})
}

// TestNativeExceptionRaiseNonException checks that raise converts a value that
// is neither an exception class nor an exception instance into a TypeError.
func TestNativeExceptionRaiseNonException(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		at     int
	}{
		{name: "int", source: "raise 5\n", at: 1},
		{name: "none", source: "raise None\n", at: 1},
		{name: "ordinary instance", source: "class C:\n    pass\nraise C()\n", at: 3},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			want := fmt.Sprintf("Traceback (most recent call last):\n  File \"container.py\", line %d, in <module>\nTypeError: exceptions must derive from BaseException\n", test.at)
			if run.stderr != want {
				t.Errorf("stderr = %q, want %q", run.stderr, want)
			}
			if run.status != 1 {
				t.Errorf("status = %d, want 1", run.status)
			}
		})
	}
}

// TestNativeExceptionIndirectConstructor checks a built-in exception class
// reached through a variable and called indirectly.
func TestNativeExceptionIndirectConstructor(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `E = ValueError
raise E("indirect")
`)
	want := "Traceback (most recent call last):\n  File \"container.py\", line 2, in <module>\nValueError: indirect\n"
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
	if run.status != 1 {
		t.Errorf("status = %d, want 1", run.status)
	}
}

// TestNativeExceptionShadowing checks that assigning to an exception name
// shadows the built-in for the compilation unit, like every other builtin.
func TestNativeExceptionShadowing(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `ValueError = TypeError
raise ValueError("shadowed")
`)
	want := "Traceback (most recent call last):\n  File \"container.py\", line 2, in <module>\nTypeError: shadowed\n"
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
	if run.status != 1 {
		t.Errorf("status = %d, want 1", run.status)
	}
}

// TestNativeExceptionMissingAttribute keeps unsupported attribute access on an
// exception instance an explicit AttributeError.
func TestNativeExceptionMissingAttribute(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, "print(ValueError(\"x\").missing)\n")
	if run.status == 0 {
		t.Fatalf("program succeeded; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "AttributeError") {
		t.Errorf("stderr = %q, want it to contain AttributeError", run.stderr)
	}
}

// TestNativeExceptionCompileRejections covers forms P7.12 deliberately refuses.
func TestNativeExceptionCompileRejections(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "constructor keyword",
			source:  "ValueError(\"x\", args=1)\n",
			message: "non-positional arguments is not supported",
		},
		{
			name:    "custom exception class",
			source:  "class MyError(Exception):\n    pass\n",
			message: "inheriting from built-in exception classes is not supported yet",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "exception_reject.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
			if artifact.TempDir != "" {
				t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
			}
			if buildErr == nil {
				t.Fatalf("native backend accepted the rejected exception form")
			}
			if !compiler.IsUnsupported(buildErr) {
				t.Errorf("error = %v, want an explicit unsupported diagnostic", buildErr)
			}
			if !strings.Contains(buildErr.Error(), test.message) {
				t.Errorf("error = %v, want it to contain %q", buildErr, test.message)
			}
		})
	}
}
