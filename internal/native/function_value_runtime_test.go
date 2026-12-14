package native_test

import (
	"strings"
	"testing"
)

// TestNativeFunctionValues covers function objects flowing through names,
// arguments, returns, decorators and local aliases, called indirectly.
func TestNativeFunctionValues(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def f(x):
    return x + 1

g = f
print(g(2))

def apply(fn, value):
    return fn(value)

print(apply(f, 3))

def make():
    return f

print(make()(4))

def deco(fn):
    return fn

@deco
def doubled(x):
    return x * 2

print(doubled(5))

def local_alias(x):
    alias = f
    return alias(x)

print(local_alias(10))

def no_args():
    return 42

z = no_args
print(z())

def outer():
    def inner(x):
        return x * 3
    return inner

print(outer()(4))
`)
	want := "3\n4\n5\n10\n11\n42\n12\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeFunctionReassignment checks that rebinding a name to a non-callable
// value is observed by a later call instead of using the static definition.
func TestNativeFunctionReassignment(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def f():
    return 1
print(f())
f = 5
print(f())
`)
	if run.status == 0 {
		t.Fatalf("call after rebinding succeeded; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "not callable") {
		t.Errorf("stderr = %q, want not callable", run.stderr)
	}
}

// TestNativeIndirectDefaults covers positional defaults through an indirect
// call, including the missing-argument path.
func TestNativeIndirectDefaults(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def f(a, b=2, c=3):
    return a + b + c
g = f
print(g(1))
print(g(1, 10))
print(f(1))
`)
	want := "6\n14\n6\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}

	run = runNative(t, `def f(a, b=2):
    return a + b
g = f
print(g())
`)
	if run.status == 0 {
		t.Fatalf("missing required argument succeeded; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "missing required positional") {
		t.Errorf("stderr = %q, want missing-argument diagnostic", run.stderr)
	}
}

// TestNativeIndirectKeywords covers keyword, keyword-only, *args and **kwargs
// binding for indirectly called functions.
func TestNativeIndirectKeywords(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def f(a, b=2, c=3):
    return a + b + c

g = f
print(g(1))
print(g(1, 10))
print(g(a=1))
print(g(1, c=100))
print(g(a=1, b=20, c=300))

def h(a, *, b=5, c):
    return a + b + c

k = h
print(k(1, c=2))
print(k(a=1, b=10, c=2))

def v(a, *args, **kwargs):
    return (a, args, kwargs)

w = v
print(w(1, 2, 3, x=4))
`)
	want := "6\n14\n6\n103\n321\n8\n13\n(1, (2, 3), {'x': 4})\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeIndirectStarArgs covers *args and **kwargs expansion at an
// indirect call site, including mixing with explicit arguments.
func TestNativeIndirectStarArgs(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def f(a, b=2):
    return a + b

g = f
print(g(*[1]))
print(g(1, *[2]))
print(g(*(1, 2)))
print(g(**{'a': 1}))
print(g(*[1], **{'b': 20}))
print(g(a=1, **{'b': 2}))

def h(a, *args, **kwargs):
    return (a, args, kwargs)

k = h
print(k(*[1, 2, 3], **{'x': 4}))
`)
	want := "3\n3\n3\n3\n21\n3\n(1, (2, 3), {'x': 4})\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeIndirectStarErrors keeps the explicit failure paths for malformed
// star expansion.
func TestNativeIndirectStarErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		source  string
		message string
	}{
		{"def f(a):\n    return a\ng = f\nprint(g(**5))\n", "must be a mapping"},
		{"def f(a):\n    return a\ng = f\nprint(g(**{1: 2}))\n", "keywords must be strings"},
		{"def f(a):\n    return a\ng = f\nprint(g(**{'a': 1}, **{'a': 2}))\n", "multiple values"},
	}
	for _, test := range cases {
		run := runNative(t, test.source)
		if run.status == 0 {
			t.Fatalf("source %q succeeded, want failure", test.source)
		}
		if !strings.Contains(run.stderr, test.message) {
			t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
		}
	}
}

// TestNativeClosures covers captured cells, late binding, nested closures and
// nonlocal mutation across the defining frame.
func TestNativeClosures(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def outer():
    y = 2
    def inner(x):
        return x + y
    return inner

print(outer()(3))

def counter():
    n = 0
    def bump():
        nonlocal n
        n += 1
        return n
    return bump

bump = counter()
print(bump(), bump(), bump())

funcs = [lambda: i for i in range(3)]
print([f() for f in funcs])

def level1():
    a = 1
    def level2():
        b = 2
        def level3():
            return a + b
        return level3
    return level2()

print(level1()())

def changed():
    x = "outer"
    def inner():
        return x
    x = "changed"
    return inner

print(changed()())
`)
	want := "5\n1 2 3\n[2, 2, 2]\n3\nchanged\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClosureDefaults checks a closure captured through a default-bearing
// signature.
func TestNativeClosureDefaults(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def make():
    def add(x, y=1):
        return x + y
    return add

f = make()
print(f(2))
print(f(2, 10))
`)
	want := "3\n12\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
