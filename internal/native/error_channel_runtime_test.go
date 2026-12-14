package native_test

import (
	"strings"
	"testing"
)

// TestNativeErrorChannelCaughtLookups proves the cooperative channel for the
// index, key, attribute and call families: a runtime helper records a pending
// exception instead of exiting, and the emitter branches to the try handler.
// These are the minimal CATCH/MATCH_EXCEPTION semantics needed to prove the
// channel; full try/except/else ordering is P7.14.
func TestNativeErrorChannelCaughtLookups(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "list index",
			source: `try:
    print([1, 2][5])
except IndexError:
    print("caught list index")
`,
			want: "caught list index\n",
		},
		{
			name: "tuple index",
			source: `try:
    print((1, 2)[5])
except IndexError:
    print("caught tuple index")
`,
			want: "caught tuple index\n",
		},
		{
			name: "string index",
			source: `try:
    print("ab"[5])
except IndexError:
    print("caught string index")
`,
			want: "caught string index\n",
		},
		{
			name: "range index",
			source: `try:
    print(range(2)[5])
except IndexError:
    print("caught range index")
`,
			want: "caught range index\n",
		},
		{
			name: "dict key",
			source: `try:
    d = {"a": 1}
    print(d["b"])
except KeyError as exc:
    print("caught key", exc.args[0])
`,
			want: "caught key b\n",
		},
		{
			name: "missing dict delete",
			source: `try:
    d = {"a": 1}
    del d["b"]
except KeyError:
    print("caught delete")
`,
			want: "caught delete\n",
		},
		{
			name: "missing attribute",
			source: `class C:
    pass

try:
    print(C().missing)
except AttributeError:
    print("caught attribute")
`,
			want: "caught attribute\n",
		},
		{
			name: "delete missing attribute",
			source: `class C:
    pass

try:
    del C().missing
except AttributeError:
    print("caught attribute delete")
`,
			want: "caught attribute delete\n",
		},
		{
			name: "not callable",
			source: `def f():
    value = None
    return value()

try:
    f()
except TypeError:
    print("caught call")
`,
			want: "caught call\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
			if run.stderr != "" {
				t.Errorf("stderr = %q, want empty", run.stderr)
			}
		})
	}
}

// TestNativeErrorChannelHierarchy covers matching by the built-in base chain
// and tuple targets. User-defined exception classes need P7.08 inheritance.
func TestNativeErrorChannelHierarchy(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "lookup catches index",
			source: `try:
    [][0]
except LookupError:
    print("lookup index")
`,
			want: "lookup index\n",
		},
		{
			name: "lookup catches key",
			source: `try:
    {}["x"]
except LookupError:
    print("lookup key")
`,
			want: "lookup key\n",
		},
		{
			name: "exception catches index",
			source: `try:
    [][0]
except Exception:
    print("exception index")
`,
			want: "exception index\n",
		},
		{
			name: "tuple target",
			source: `try:
    {}["x"]
except (ValueError, KeyError):
    print("tuple key")
`,
			want: "tuple key\n",
		},
		{
			name: "first matching clause wins",
			source: `try:
    [][0]
except KeyError:
    print("wrong")
except IndexError:
    print("right")
`,
			want: "right\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeErrorChannelFunctionBoundary proves a pending exception unwinds
// through an unprotected callee to the caller's handler, and that a re-raise in
// a handler reaches an outer handler in the same function.
func TestNativeErrorChannelFunctionBoundary(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def lookup(xs, index):
    return xs[index]

def outer():
    try:
        lookup([1], 4)
    except IndexError:
        return "inner"
    return "missed"

print(outer())

def raise_it():
    raise ValueError("deep")

try:
    raise_it()
except ValueError as exc:
    print("caught", exc.args[0])

try:
    try:
        raise KeyError("k")
    except IndexError:
        print("wrong")
except KeyError:
    print("outer key")
`)
	want := "inner\ncaught deep\nouter key\n"
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeErrorChannelUncaught keeps the uncaught contract: the converted
// runtime error still reports a traceback-shaped message and exits 1.
func TestNativeErrorChannelUncaught(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		line   string
	}{
		{
			name:   "list index",
			source: "print([1, 2][5])\n",
			line:   "IndexError: list index out of range",
		},
		{
			name:   "dict key",
			source: "d = {\"a\": 1}\nprint(d[\"b\"])\n",
			line:   "KeyError: 'b'",
		},
		{
			name:   "attribute",
			source: "class C:\n    pass\nprint(C().missing)\n",
			line:   "AttributeError: attribute not found",
		},
		{
			name:   "not callable",
			source: "value = 5\nvalue()\n",
			line:   "TypeError: object is not callable",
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
			want := "Traceback (most recent call last):\n" + test.line + "\n"
			if run.stderr != want {
				t.Errorf("stderr = %q, want %q", run.stderr, want)
			}
		})
	}
}

// TestNativeErrorChannelBareReraise checks the current-exception slot: a bare
// raise inside a handler restores the exception, while a bare raise outside a
// handler is RuntimeError.
func TestNativeErrorChannelBareReraise(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	t.Run("restore", func(t *testing.T) {
		t.Parallel()
		run := runNative(t, `try:
    try:
        [][0]
    except IndexError:
        raise
except LookupError:
    print("reraised")
`)
		if run.status != 0 {
			t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
		}
		if run.stdout != "reraised\n" {
			t.Errorf("stdout = %q, want %q", run.stdout, "reraised\n")
		}
	})

	t.Run("outside handler", func(t *testing.T) {
		t.Parallel()
		run := runNative(t, "raise\n")
		if run.status != 1 {
			t.Fatalf("status = %d, want 1 (stderr: %s)", run.status, run.stderr)
		}
		if !strings.Contains(run.stderr, "RuntimeError: No active exception to reraise") {
			t.Errorf("stderr = %q, want the no-active-exception RuntimeError", run.stderr)
		}
	})
}
