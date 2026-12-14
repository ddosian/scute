package native_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
)

// P7.16 tracebacks. These tests run generated executables, so they belong with
// the native runtime tests rather than tests/conformance: the differential
// harness requires a fixture to exit 0 with clean stderr, while every case here
// is deliberately uncaught and must exit 1.
//
// The expected text is CPython's frame shape without source-line echoes or
// column markers. Every `File ...` line is asserted exactly, so a wrong file,
// function name or line number fails the test instead of being tolerated.

// runNativeNamed is runNative with a caller-chosen display filename, which
// traceback tests need to assert exact `File "..."` lines.
func runNativeNamed(t *testing.T, filename, source string) nativeRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	res, err := compiler.New().Run(ctx, compiler.Options{
		Filename: filename,
		Source:   []byte(source),
	}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run: %v (stderr: %s)", err, stderr.String())
	}
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}
}

// TestNativeTracebackNestedCalls covers the core P7.16 contract: an explicit
// raise three frames deep reports module, caller and callee frames oldest
// first, preserves prior stdout and exits 1.
func TestNativeTracebackNestedCalls(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `def outer():
    inner()

def inner():
    raise ValueError("boom")

print("before")
outer()
`
	run := runNativeNamed(t, "nested.py", source)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != "before\n" {
		t.Errorf("stdout = %q, want %q", run.stdout, "before\n")
	}
	want := `Traceback (most recent call last):
  File "nested.py", line 8, in <module>
  File "nested.py", line 2, in outer
  File "nested.py", line 5, in inner
ValueError: boom
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackRuntimeHelper covers frames for an exception raised by a
// converted runtime helper (division by zero) rather than by `raise`, including
// a method frame and a helper call inside a function.
func TestNativeTracebackRuntimeHelper(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `def divide(a, b):
    return a / b

class Calculator:
    def run(self):
        return divide(1, 0)

print("start")
Calculator().run()
`
	run := runNativeNamed(t, "helper.py", source)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != "start\n" {
		t.Errorf("stdout = %q, want %q", run.stdout, "start\n")
	}
	want := `Traceback (most recent call last):
  File "helper.py", line 9, in <module>
  File "helper.py", line 6, in run
  File "helper.py", line 2, in divide
ZeroDivisionError: division by zero
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackModuleFrame checks the module entry frame and that the
// module line follows the failing statement, not the file's first line.
func TestNativeTracebackModuleFrame(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNativeNamed(t, "module.py", "print(\"ok\")\nraise RuntimeError(\"late\")\n")
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	want := `Traceback (most recent call last):
  File "module.py", line 2, in <module>
RuntimeError: late
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackClassBody covers a class body frame named after the class
// and proves an exception escaping class-body execution stops the enclosing
// module instead of letting the next statement run.
func TestNativeTracebackClassBody(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `x = 1
class C:
    raise ValueError("in class")
print("after")
`
	run := runNativeNamed(t, "classbody.py", source)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != "" {
		t.Errorf("stdout = %q, want empty: execution continued past the class body", run.stdout)
	}
	want := `Traceback (most recent call last):
  File "classbody.py", line 2, in <module>
  File "classbody.py", line 3, in C
ValueError: in class
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackUnraisedCause checks CPython's chaining shape: an
// explicitly constructed cause that was never raised has no traceback, so it
// prints without a header, while the raised exception keeps its frames.
func TestNativeTracebackUnraisedCause(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `def fail():
    raise ValueError("outer") from TypeError("cause")

fail()
`
	run := runNativeNamed(t, "chain.py", source)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	want := `TypeError: cause

The above exception was the direct cause of the following exception:

Traceback (most recent call last):
  File "chain.py", line 4, in <module>
  File "chain.py", line 2, in fail
ValueError: outer
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackBareReraiseKeepsFrames proves a bare re-raise reports the
// original raise frames, not the handler's later calls or recycled records.
func TestNativeTracebackBareReraiseKeepsFrames(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `def g():
    [][0]

def h():
    i()

def i():
    pass

def f():
    try:
        g()
    except IndexError:
        h()
        raise

f()
`
	run := runNativeNamed(t, "reraise.py", source)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	want := `Traceback (most recent call last):
  File "reraise.py", line 17, in <module>
  File "reraise.py", line 12, in f
  File "reraise.py", line 2, in g
IndexError: list index out of range
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackBindingErrorHasCallerFrame proves a call that fails before
// entering the function reports the caller frame only, as CPython does.
func TestNativeTracebackBindingErrorHasCallerFrame(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `def f(a):
    pass

f()
`
	run := runNativeNamed(t, "binding.py", source)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	want := `Traceback (most recent call last):
  File "binding.py", line 4, in <module>
TypeError: f() missing 1 required positional argument: 'a'
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackFrameReuse checks that frame records are recycled: a long
// loop of calls must not accumulate frames in the report, and the uncaught
// traceback still names only the live call chain.
func TestNativeTracebackFrameReuse(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `def work(n):
    return n + 1

def run():
    total = 0
    for i in range(50000):
        total = work(total)
    return total

def fail():
    raise RuntimeError("after loop")

run()
fail()
`
	run := runNativeNamed(t, "reuse.py", source)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	want := `Traceback (most recent call last):
  File "reuse.py", line 14, in <module>
  File "reuse.py", line 11, in fail
RuntimeError: after loop
`
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackImportFailure proves an exception raised while executing
// an imported module stops the importer and reports both module frames with
// their own filenames.
func TestNativeTracebackImportFailure(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	dir := t.TempDir()
	helper := filepath.Join(dir, "helper.py")
	main := filepath.Join(dir, "main.py")
	if err := os.WriteFile(helper, []byte("print(\"helper start\")\nraise ValueError(\"import boom\")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mainSource := "print(\"before\")\nimport helper\nprint(\"after\")\n"
	if err := os.WriteFile(main, []byte(mainSource), 0o600); err != nil {
		t.Fatal(err)
	}

	run := runNativeNamed(t, main, mainSource)
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != "before\nhelper start\n" {
		t.Errorf("stdout = %q, want %q; execution continued past the import", run.stdout, "before\nhelper start\n")
	}
	want := "Traceback (most recent call last):\n" +
		"  File \"" + main + "\", line 2, in <module>\n" +
		"  File \"" + helper + "\", line 2, in <module>\n" +
		"ValueError: import boom\n"
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
}

// TestNativeTracebackFixture runs the checked-in nested-call fixture and
// compares the full stderr text against its golden. The fixture lives under
// internal/native/testdata because tests/conformance only accepts programs that
// exit 0 with clean stderr.
func TestNativeTracebackFixture(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	const filename = "testdata/traceback_nested.py"
	source, err := os.ReadFile(filepath.FromSlash(filename))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	wantBytes, err := os.ReadFile(filepath.FromSlash("testdata/traceback_nested.stderr"))
	if err != nil {
		t.Fatalf("reading golden: %v", err)
	}
	want := string(wantBytes)

	run := runNativeNamed(t, filename, string(source))
	if run.status != 1 {
		t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != "" {
		t.Errorf("stdout = %q, want empty", run.stdout)
	}
	if run.stderr != want {
		t.Errorf("stderr = %q, want %q", run.stderr, want)
	}
	if !strings.HasPrefix(run.stderr, "Traceback (most recent call last):\n  File \"") {
		t.Errorf("stderr = %q, want a traceback header followed by a File frame", run.stderr)
	}
}
