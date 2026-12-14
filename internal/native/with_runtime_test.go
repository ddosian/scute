package native_test

import (
	"testing"
)

// TestNativeWithStatement exercises the with protocol end to end: entry and
// exit order, multiple managers, target binding, suppression, nesting and the
// interaction with return, break and continue. Every case is compared with
// CPython 3.12 semantics; tracebacks are None until P7.16.
func TestNativeWithStatement(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "single manager with target",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    def __enter__(self):
        print("enter", self.name)
        return self.name.upper()
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind, exc, tb)

with Manager("one") as value:
    print("body", value)
`,
			want: "enter one\nbody ONE\nexit one None None None\n",
		},
		{
			name: "multiple managers enter left exit right",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    def __enter__(self):
        print("enter", self.name)
        return self.name
    def __exit__(self, kind, exc, tb):
        print("exit", self.name)

with Manager("outer"), Manager("middle"), Manager("inner") as value:
    print("body", value)
`,
			want: "enter outer\nenter middle\nenter inner\nbody inner\nexit inner\nexit middle\nexit outer\n",
		},
		{
			name: "suppression on the exceptional path",
			source: `class Manager:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress
    def __enter__(self):
        print("enter", self.name)
        return self
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__, exc, tb is None)
        return self.suppress

with Manager("quiet", suppress=True):
    raise ValueError("ignored")
print("after suppression")
`,
			want: "enter quiet\nexit quiet ValueError ignored True\nafter suppression\n",
		},
		{
			name: "inner suppression clears the outer exception",
			source: `class Manager:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress
    def __enter__(self):
        print("enter", self.name)
        return self
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__ if kind is not None else None)
        return self.suppress

try:
    with Manager("outer"), Manager("inner", suppress=True):
        raise ValueError("x")
    print("suppressed")
except ValueError:
    print("propagated")
`,
			want: "enter outer\nenter inner\nexit inner ValueError\nexit outer None\nsuppressed\n",
		},
		{
			name: "exception passes through exit",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    def __enter__(self):
        print("enter", self.name)
        return self
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__, exc.args[0], tb is None)
        return False

try:
    with Manager("probe"):
        raise KeyError("k")
except KeyError as exc:
    print("caught", exc.args[0])
`,
			want: "enter probe\nexit probe KeyError k True\ncaught k\n",
		},
		{
			name: "nested managers",
			source: `class Manager:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress
    def __enter__(self):
        print("enter", self.name)
        return self
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__ if kind is not None else None)
        return self.suppress

with Manager("outer"):
    with Manager("inner", suppress=True):
        raise ValueError("nested")
print("after nested")
`,
			want: "enter outer\nenter inner\nexit inner ValueError\nexit outer None\nafter nested\n",
		},
		{
			name: "return runs the exit",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    def __enter__(self):
        print("enter", self.name)
        return self
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind, exc)
        return False

def returns():
    with Manager("returning"):
        return "result"

print(returns())
`,
			want: "enter returning\nexit returning None None\nresult\n",
		},
		{
			name: "break and continue run the exit",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    def __enter__(self):
        print("enter", self.name)
        return self
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind)

for index in range(3):
    with Manager("loop"):
        if index == 0:
            continue
        if index == 1:
            break
        print("body", index)
print("done")
`,
			want: "enter loop\nexit loop None\nenter loop\nexit loop None\ndone\n",
		},
		{
			name: "failed entry runs the previous exits",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    def __enter__(self):
        print("enter", self.name)
        return self
    def __exit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__)
        return False

class Failing:
    def __enter__(self):
        print("enter failing")
        raise RuntimeError("boom")
    def __exit__(self, kind, exc, tb):
        print("wrong exit")

try:
    with Manager("first"), Failing():
        print("body")
except RuntimeError as exc:
    print("caught", exc)
`,
			want: "enter first\nenter failing\nexit first RuntimeError\ncaught boom\n",
		},
		{
			name: "non-manager values are rejected at run time",
			source: `try:
    with 1:
        print("body")
except TypeError:
    print("non-manager rejected")
`,
			want: "non-manager rejected\n",
		},
		{
			name: "missing protocol methods are explicit",
			source: `class NoExit:
    def __enter__(self):
        print("enter NoExit")
        return self

class NoEnter:
    def __exit__(self, kind, exc, tb):
        print("wrong exit")

try:
    with NoExit():
        print("body")
except TypeError:
    print("missing exit rejected")

try:
    with NoEnter():
        print("body")
except TypeError:
    print("missing enter rejected")
`,
			want: "missing exit rejected\nmissing enter rejected\n",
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

// TestNativeAsyncWithRejectsSyncManager pins the protocol boundary: an object
// with only __enter__/__exit__ cannot satisfy async with, and the failure must
// be an explicit TypeError, not a silent synchronous call.
func TestNativeAsyncWithRejectsSyncManager(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, coroutineDriver+`class Sync:
    def __enter__(self):
        return self
    def __exit__(self, kind, exc, tb):
        return False

async def f(manager):
    async with manager:
        pass

try:
    run(f(Sync()))
except TypeError as exc:
    print("async protocol", exc)
`)
	if run.stdout != "async protocol 'Sync' object does not support the asynchronous context manager protocol\n" {
		t.Errorf("stdout = %q (stderr: %s)", run.stdout, run.stderr)
	}
	if run.status != 0 {
		t.Errorf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
