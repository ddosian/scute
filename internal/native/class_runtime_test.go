package native_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeClassCore covers the P7.05 type/instance core: class bodies,
// class and instance namespaces, __init__, attribute mutation and the
// one-argument type() builtin.
func TestNativeClassCore(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class C:
    kind = "class"
    def __init__(self, value):
        self.value = value

c = C(3)
print(c.value, c.kind, C.kind)
print(type(c) is C)
print(C.__name__)
print(C.__qualname__)
c.value = 9
print(c.value)
C.kind = "changed"
print(c.kind, C.kind)
c.extra = [1, 2]
print(c.extra)
del c.extra
`)
	want := "3 class class\nTrue\nC\nC\n9\nchanged changed\n[1, 2]\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClassNamespaces checks that class bodies keep their own namespace
// and fall back to module globals and builtins for names they do not define.
func TestNativeClassNamespaces(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `global_name = "global"

class A:
    value = global_name
    size = len("abcd")
    made = value + "!"

class B:
    value = "other"

class ShadowsBuiltin:
    len = 99

print(A.value, A.size, A.made, B.value, global_name)
print(len([1, 2]), ShadowsBuiltin.len)
`)
	want := "global 4 global! other global\n2 99\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClassInitialisation covers the default __init__, argument binding
// and the implicit __init__ behaviour of a class without one.
func TestNativeClassInitialisation(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `class Defaults:
    def __init__(self, a, b=2, *, c=3):
        self.total = a + b + c

d = Defaults(1, c=10)
print(d.total)
e = Defaults(1, 4, c=5)
print(e.total)

class Empty:
    pass

f = Empty()
print(type(f) is Empty)
`)
	want := "13\n10\nTrue\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClassClosures checks that a class body can capture an enclosing
// function's locals and that its methods observe the captured value.
func TestNativeClassClosures(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def make(prefix):
    class C:
        label = prefix
        def __init__(self, value):
            self.text = prefix + str(value)
    return C

C = make("x")
c = C(2)
print(C.label, c.text)
`)
	want := "x x2\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClassDecorators checks that a class value can be passed to and
// returned from a decorator once P7.05 provides the type object.
func TestNativeClassDecorators(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `log = []

def mark(name):
    def deco(cls):
        log.append(name)
        cls.tag = name
        return cls
    return deco

@mark("outer")
@mark("inner")
class C:
    pass

print(log, C.tag)

def replace(cls):
    class Other:
        pass
    return Other

@replace
class D:
    pass
print(D.__name__)
`)
	want := "['inner', 'outer'] outer\nOther\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeClassRuntimeErrors covers the explicit failure paths that P7.05
// keeps instead of returning a wrong answer.
func TestNativeClassRuntimeErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "init returns a value",
			source:  "class C:\n    def __init__(self):\n        return 1\nC()\n",
			message: "__init__() should return None",
		},
		{
			name:    "arguments without init",
			source:  "class C:\n    pass\nC(1)\n",
			message: "class takes no arguments",
		},
		{
			name:    "missing instance attribute",
			source:  "class C:\n    pass\nprint(C().missing)\n",
			message: "AttributeError",
		},
		{
			name:    "attribute on a list",
			source:  "xs = []\nprint(xs.foo)\n",
			message: "AttributeError",
		},
		{
			name:    "delete a missing instance attribute",
			source:  "class C:\n    pass\nc = C()\ndel c.missing\n",
			message: "AttributeError",
		},
		{
			name:    "delete a missing class attribute",
			source:  "class C:\n    pass\ndel C.missing\n",
			message: "AttributeError",
		},
		{
			name:    "type of a bound method",
			source:  "class C:\n    def m(self):\n        pass\nprint(type(C().m))\n",
			message: "type() is not supported",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded; stdout %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}

// TestNativeClassCompileRejections covers construct forms P7.05 deliberately
// refuses before emission so the error stays a precise unsupported diagnostic.
func TestNativeClassCompileRejections(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "class-header mapping unpacking",
			source:  "opts = {}\nclass C(**opts):\n    pass\n",
			message: "class-header *args/**kwargs are not supported yet",
		},
		{
			name:    "super as a value",
			source:  "s = super\n",
			message: "super as a value is not supported",
		},
		{
			name:    "calling object",
			source:  "object()\n",
			message: "calling object() is not supported yet",
		},
		{
			name:    "zero-argument super outside a method",
			source:  "super()\n",
			message: "zero-argument super() outside a method is not supported",
		},
		{
			name:    "super with one argument",
			source:  "super(1)\n",
			message: "super() with this many arguments is not supported yet",
		},
		{
			name:    "object construction",
			source:  "object()\n",
			message: "calling object() is not supported yet",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "class_reject.py",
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
				t.Fatalf("native backend accepted the rejected class form")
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
