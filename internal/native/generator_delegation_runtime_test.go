package native_test

import (
	"strings"
	"testing"
)

// TestNativeGeneratorYieldFrom covers P7.21 delegation: forwarding next() and
// send(), propagating the delegate's StopIteration.value, and delegating to a
// plain iterator.
func TestNativeGeneratorYieldFrom(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "delegates to another generator and keeps its return value",
			source: `def counter(n):
    i = 0
    while i < n:
        yield i
        i += 1

def delegating():
    yield "start"
    yield from counter(2)
    return "done"

gen = delegating()
print(next(gen), next(gen), next(gen))
try:
    next(gen)
except StopIteration as exc:
    print("stopped", exc.value)
`,
			want: "start 0 1\nstopped done\n",
		},
		{
			name: "delegates to a list and stores the expression result",
			source: `def delegating():
    result = yield from [1, 2]
    print("result", result)
    yield "end"

gen = delegating()
print(next(gen))
print(next(gen))
print(next(gen))
`,
			want: "1\n2\nresult None\nend\n",
		},
		{
			name: "forwards sent values and the delegate return value",
			source: `def sub():
    received = yield "a"
    print("sub got", received)
    yield "b"
    return 42

def outer():
    result = yield from sub()
    print("result", result)
    yield "end"

gen = outer()
print(next(gen))
print(gen.send(10))
print(next(gen))
try:
    next(gen)
except StopIteration as exc:
    print("outer done", exc.value)
`,
			want: "a\nsub got 10\nb\nresult 42\nend\nouter done None\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, test.want, run.stderr)
			}
			if run.status != 0 {
				t.Errorf("exit status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

// TestNativeGeneratorSend covers the send() protocol, including priming,
// resumption at the yield expression and StopIteration.value.
func TestNativeGeneratorSend(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def g():
    x = yield 1
    print("got", x)
    y = yield 2
    print("got", y)
    return 99

gen = g()
print(gen.gi_suspended, gen.gi_running)
print(next(gen))
print(gen.send("one"))
try:
    gen.send("two")
except StopIteration as exc:
    print("stop", exc.value, exc.args)
print(gen.gi_suspended)
try:
    gen.send(None)
except StopIteration as exc:
    print("after stop", exc.value)
`)
	want := "False False\n1\ngot one\n2\ngot two\nstop 99 (99,)\nFalse\nafter stop None\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Errorf("exit status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeGeneratorThrow covers exception injection at the suspended yield,
// the unstarted and exhausted cases, and throw(type[, value]) argument rules.
func TestNativeGeneratorThrow(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "caught at the yield",
			source: `def gen():
    try:
        yield 1
        yield 2
    except ValueError as exc:
        yield "caught " + str(exc)

g = gen()
print(next(g), g.gi_suspended)
print(g.throw(ValueError("boom")))
try:
    next(g)
except StopIteration:
    print("done", g.gi_suspended)
`,
			want: "1 True\ncaught boom\ndone False\n",
		},
		{
			name: "unstarted generator raises the exception at the call site",
			source: `def gen():
    yield 1

g = gen()
try:
    g.throw(ValueError("early"))
except BaseException as exc:
    print(type(exc).__name__, exc, g.gi_suspended)
`,
			want: "ValueError early False\n",
		},
		{
			name: "class and value form",
			source: `def gen():
    try:
        yield 1
    except KeyError as exc:
        print("caught", exc.args)
        yield "ok"

g = gen()
next(g)
print(g.throw(KeyError, "k"))
`,
			want: "caught ('k',)\nok\n",
		},
		{
			name: "instance with a separate value is rejected",
			source: `def gen():
    yield 1

g = gen()
next(g)
try:
    g.throw(ValueError("v"), "extra")
except TypeError as exc:
    print(exc)
`,
			want: "instance exception may not have a separate value\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, test.want, run.stderr)
			}
			if run.status != 0 {
				t.Errorf("exit status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

// TestNativeGeneratorClose covers close(), finally cleanup during close, and
// the RuntimeError for a generator that ignores GeneratorExit.
func TestNativeGeneratorClose(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "finally runs and the generator stays closed",
			source: `def gen():
    try:
        yield 1
    finally:
        print("finally")

g = gen()
print(next(g))
g.close()
try:
    next(g)
except StopIteration as exc:
    print("closed", exc.value, exc.args)
print(g.gi_suspended)
`,
			want: "1\nfinally\nclosed None ()\nFalse\n",
		},
		{
			name: "unstarted close does not run the body",
			source: `def gen():
    print("body")
    yield 1

g = gen()
g.close()
print(g.gi_suspended)
`,
			want: "False\n",
		},
		{
			name: "ignoring GeneratorExit is a RuntimeError",
			source: `def gen():
    try:
        yield 1
    except GeneratorExit:
        yield 2

g = gen()
next(g)
try:
    g.close()
except BaseException as exc:
    print(type(exc).__name__, exc)
print(g.gi_suspended)
`,
			want: "RuntimeError generator ignored GeneratorExit\nFalse\n",
		},
		{
			name: "close propagates another exception",
			source: `def gen():
    try:
        yield 1
    except GeneratorExit:
        raise ValueError("v")

g = gen()
next(g)
try:
    g.close()
except BaseException as exc:
    print(type(exc).__name__, exc)
`,
			want: "ValueError v\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, test.want, run.stderr)
			}
			if run.status != 0 {
				t.Errorf("exit status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

// TestNativeGeneratorDelegationClose checks that closing an outer generator
// closes the delegate and runs both finally blocks.
func TestNativeGeneratorDelegationClose(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def sub():
    try:
        yield 1
    finally:
        print("sub close finally")

def outer():
    try:
        yield from sub()
    finally:
        print("outer close finally")

g = outer()
print(next(g))
g.close()
print(g.gi_suspended)
`)
	want := "1\nsub close finally\nouter close finally\nFalse\n"
	if run.stdout != want {
		t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Errorf("exit status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeGeneratorThrowTraceback checks that generator resumption joins the
// frame stack, so an uncaught exception reports the generator frame and line.
func TestNativeGeneratorThrowTraceback(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def gen():
    yield 1
    raise ValueError("inside")

g = gen()
next(g)
next(g)
`)
	if !strings.Contains(run.stderr, "Traceback (most recent call last):") ||
		!strings.Contains(run.stderr, "in gen") ||
		!strings.Contains(run.stderr, "ValueError: inside") {
		t.Errorf("stderr = %q, want a traceback naming gen and ValueError", run.stderr)
	}
	if run.status == 0 {
		t.Errorf("exit status = 0, want non-zero")
	}
}
