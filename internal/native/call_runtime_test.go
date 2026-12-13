package native_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

// These tests exercise keyword arguments, defaults, keyword-only parameters,
// *args and **kwargs for statically resolved direct calls through the full
// native pipeline. Expected stdout follows CPython 3.12 semantics.

func TestNativeCallBinding(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "positional defaults",
			source: `def f(a=1, b=2):
    return a * 10 + b
print(f())
print(f(7))
print(f(7, 8))
`,
			want: "12\n72\n78\n",
		},
		{
			name: "keyword and positional mixing",
			source: `def f(a, b, c):
    return a * 100 + b * 10 + c
print(f(1, 2, 3))
print(f(c=3, a=1, b=2))
print(f(1, c=3, b=2))
print(f(1, 2, c=3))
`,
			want: "123\n123\n123\n123\n",
		},
		{
			name: "keyword-only parameters",
			source: `def f(a, *, b, c=10):
    return a + b + c
print(f(1, b=2))
print(f(1, b=2, c=3))
print(f(a=1, b=2))
`,
			want: "13\n6\n13\n",
		},
		{
			name: "varargs",
			source: `def f(a, *rest):
    print(a, rest)
    return len(rest)
print(f(1))
print(f(1, 2))
print(f(1, 2, 3, 4))
`,
			want: "1 ()\n0\n1 (2,)\n1\n1 (2, 3, 4)\n3\n",
		},
		{
			name: "kwargs",
			source: `def empty(**kw):
    print(len(kw), kw)
def full(**kw):
    print(len(kw))
    print(kw["x"])
    for key in kw:
        print(key)
empty()
full(x=42, y=7)
`,
			want: "0 {}\n2\n42\nx\ny\n",
		},
		{
			name: "all parameter kinds",
			source: `def f(a, b=2, /, c=3, *rest, d, e=5, **kw):
    print(a, b, c, rest, d, e, kw)
f(1, d=6)
f(1, 2, 3, 4, d=6, e=7, z=8)
`,
			want: "1 2 3 () 6 5 {}\n1 2 3 (4,) 6 7 {'z': 8}\n",
		},
		{
			name: "defaults evaluated at definition time",
			source: `def side():
    print("side")
    return 5
def f(x=side()):
    return x
print(f())
print(f())
`,
			want: "side\n5\n5\n",
		},
		{
			name: "mutable default identity",
			source: `def f(x=[0]):
    x[0] = x[0] + 1
    return x[0]
print(f())
print(f())
`,
			want: "1\n2\n",
		},
		{
			name: "recursive function with defaults",
			source: `def fact(n=5):
    if n <= 1:
        return 1
    return n * fact(n - 1)
print(fact())
print(fact(3))
`,
			want: "120\n6\n",
		},
		{
			name: "lambda with defaults",
			source: `f = lambda a, b=10: a + b
print(f(5))
print(f(5, 1))
`,
			want: "15\n6\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, test.want)
			}
		})
	}
}

func TestNativeCallBindingErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "missing required positional",
			source: `def f(a):
    return a
print(f())
`,
			message: "TypeError: f() missing 1 required positional argument: 'a'",
		},
		{
			name: "missing required keyword-only",
			source: `def f(*, d):
    return d
print(f())
`,
			message: "TypeError: f() missing 1 required keyword-only argument: 'd'",
		},
		{
			name: "unexpected keyword",
			source: `def f(a):
    return a
print(f(1, x=2))
`,
			message: "TypeError: f() got an unexpected keyword argument 'x'",
		},
		{
			name: "duplicate argument",
			source: `def f(a):
    return a
print(f(1, a=2))
`,
			message: "TypeError: f() got multiple values for argument 'a'",
		},
		{
			name: "keyword for positional-only parameter",
			source: `def f(a, /):
    return a
print(f(a=1))
`,
			message: "TypeError: f() got some positional-only arguments passed as keyword arguments: 'a'",
		},
		{
			name: "too many positional arguments",
			source: `def f(a):
    return a
print(f(1, 2))
`,
			message: "TypeError: f() takes 1 positional argument but 2 were given",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded, want a non-zero exit status; stdout: %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}

func TestNativeStarCallIsUnsupported(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `def f(a):
    return a
values = [1]
print(f(*values))
`
	driver := compiler.New()
	_, err := driver.Run(context.Background(), compiler.Options{
		Filename: "star.py",
		Source:   []byte(source),
	}, nil, nil, nil)
	if err == nil {
		t.Fatal("Run accepted a star-expanded call")
	}
	if !compiler.IsUnsupported(err) {
		t.Fatalf("error = %v, want an explicit unsupported diagnostic", err)
	}
	if !strings.Contains(err.Error(), "star-expanded call arguments are not supported yet") {
		t.Errorf("error = %v", err)
	}
}
