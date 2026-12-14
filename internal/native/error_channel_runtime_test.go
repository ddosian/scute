package native_test

import (
	"fmt"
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

// TestNativeErrorChannelCaughtArithmetic proves the P7.13b arithmetic and
// comparison families: division by zero, overflow, unsupported operand types,
// bad unary operands and unorderable types set the pending exception and the
// emitter branches to the handler instead of exiting.
func TestNativeErrorChannelCaughtArithmetic(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "floor division by zero",
			source: `try:
    print(1 // 0)
except ZeroDivisionError:
    print("caught floor division")
`,
			want: "caught floor division\n",
		},
		{
			name: "modulo by zero",
			source: `try:
    print(1 % 0)
except ZeroDivisionError:
    print("caught modulo")
`,
			want: "caught modulo\n",
		},
		{
			name: "true division by zero",
			source: `try:
    print(1 / 0)
except ZeroDivisionError:
    print("caught true division")
`,
			want: "caught true division\n",
		},
		{
			name: "float division by zero",
			source: `try:
    print(1.0 / 0.0)
except ZeroDivisionError:
    print("caught float division")
`,
			want: "caught float division\n",
		},
		{
			name: "big integer floor division by zero",
			source: `try:
    a = 1152921504606846976
    print(a // 0)
except ZeroDivisionError:
    print("caught big division")
`,
			want: "caught big division\n",
		},
		{
			name: "shift overflow",
			source: `try:
    print(1 << 100000)
except OverflowError:
    print("caught shift")
`,
			want: "caught shift\n",
		},
		{
			name: "power overflow",
			source: `try:
    print(2 ** 100000)
except OverflowError:
    print("caught power")
`,
			want: "caught power\n",
		},
		{
			name: "power size limit",
			source: `try:
    print((1 << 2000) ** 1000)
except OverflowError:
    print("caught power size")
`,
			want: "caught power size\n",
		},
		{
			name: "float arithmetic type error",
			source: `try:
    print(1.5 + "x")
except TypeError:
    print("caught float operand")
`,
			want: "caught float operand\n",
		},
		{
			name: "operand type error",
			source: `try:
    print("x" - 1)
except TypeError:
    print("caught operand")
`,
			want: "caught operand\n",
		},
		{
			name: "float bitwise type error",
			source: `try:
    print(1.5 & 2)
except TypeError:
    print("caught bitwise")
`,
			want: "caught bitwise\n",
		},
		{
			name: "unary type error",
			source: `try:
    print(-"x")
except TypeError:
    print("caught unary")
`,
			want: "caught unary\n",
		},
		{
			name: "unorderable scalars",
			source: `try:
    print(1 < "a")
except TypeError:
    print("caught order")
`,
			want: "caught order\n",
		},
		{
			name: "unorderable elements",
			source: `try:
    print([1] < ["a"])
except TypeError:
    print("caught element order")
`,
			want: "caught element order\n",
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

// TestNativeErrorChannelCaughtUnpack proves the unpack family: count errors and
// non-iterable targets are ValueError/TypeError instances whose argument keeps
// the historical message.
func TestNativeErrorChannelCaughtUnpack(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "too few values",
			source: `try:
    a, b = [1]
except ValueError as exc:
    print("caught", exc.args[0])
`,
			want: "caught not enough values to unpack (expected 2, got 1)\n",
		},
		{
			name: "too many values",
			source: `try:
    a, b = [1, 2, 3]
except ValueError as exc:
    print("caught", exc.args[0])
`,
			want: "caught too many values to unpack (expected 2)\n",
		},
		{
			name: "starred short",
			source: `try:
    a, *b, c = [1]
except ValueError as exc:
    print("caught", exc.args[0])
`,
			want: "caught not enough values to unpack (expected at least 2, got 1)\n",
		},
		{
			name: "non iterable target",
			source: `try:
    a, b = 5
except TypeError as exc:
    print("caught", exc.args[0])
`,
			want: "caught cannot unpack non-iterable int object\n",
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

// TestNativeErrorChannelCaughtIteration proves GET_ITER/ITER_NEXT failures are
// catchable: non-iterable values, non-iterator values and a dict that changes
// size during iteration all reach the handler.
func TestNativeErrorChannelCaughtIteration(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "for over non iterable",
			source: `try:
    for value in 5:
        print(value)
except TypeError as exc:
    print("caught", exc.args[0])
`,
			want: "caught object is not iterable\n",
		},
		{
			name: "next non iterator",
			source: `try:
    print(next(5))
except TypeError as exc:
    print("caught", exc.args[0])
`,
			want: "caught object is not an iterator\n",
		},
		{
			name: "dict changed size",
			source: `d = {"a": 1}
try:
    for key in d:
        d["b"] = 2
except RuntimeError:
    print("caught changed")
`,
			want: "caught changed\n",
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

// TestNativeErrorChannelUncaught keeps the uncaught contract for every
// converted family: the same traceback-shaped message and exit status 1.
func TestNativeErrorChannelUncaught(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		line   string
		at     int
	}{
		{
			name:   "list index",
			source: "print([1, 2][5])\n",
			line:   "IndexError: list index out of range",
			at:     1,
		},
		{
			name:   "dict key",
			source: "d = {\"a\": 1}\nprint(d[\"b\"])\n",
			line:   "KeyError: 'b'",
			at:     2,
		},
		{
			name:   "attribute",
			source: "class C:\n    pass\nprint(C().missing)\n",
			line:   "AttributeError: attribute not found",
			at:     3,
		},
		{
			name:   "not callable",
			source: "value = 5\nvalue()\n",
			line:   "TypeError: object is not callable",
			at:     2,
		},
		{
			name:   "floor division by zero",
			source: "print(1 // 0)\n",
			line:   "ZeroDivisionError: integer division or modulo by zero",
			at:     1,
		},
		{
			name:   "float division by zero",
			source: "print(1.0 / 0.0)\n",
			line:   "ZeroDivisionError: division by zero",
			at:     1,
		},
		{
			name:   "unsupported operand type",
			source: "print(\"x\" - 1)\n",
			line:   "TypeError: unsupported operand type(s) for arithmetic",
			at:     1,
		},
		{
			name:   "bad unary operand",
			source: "print(-\"x\")\n",
			line:   "TypeError: bad operand type for unary operator",
			at:     1,
		},
		{
			name:   "unorderable types",
			source: "print(1 < \"a\")\n",
			line:   "TypeError: unorderable types",
			at:     1,
		},
		{
			name:   "unpack too few",
			source: "a, b = [1]\n",
			line:   "ValueError: not enough values to unpack (expected 2, got 1)",
			at:     1,
		},
		{
			name:   "unpack too many",
			source: "a, b = [1, 2, 3]\n",
			line:   "ValueError: too many values to unpack (expected 2)",
			at:     1,
		},
		{
			name:   "non iterable target",
			source: "for value in 5:\n    print(value)\n",
			line:   "TypeError: object is not iterable",
			at:     1,
		},
		{
			name:   "non iterator value",
			source: "print(next(5))\n",
			line:   "TypeError: object is not an iterator",
			at:     1,
		},
		{
			name:   "shift overflow",
			source: "print(1 << 100000)\n",
			line:   "OverflowError: shift count is too large",
			at:     1,
		},
		{
			name:   "power overflow",
			source: "print(2 ** 100000)\n",
			line:   "OverflowError: big integer power result is too large",
			at:     1,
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
			want := fmt.Sprintf("Traceback (most recent call last):\n  File \"container.py\", line %d, in <module>\n%s\n", test.at, test.line)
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
