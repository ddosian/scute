package native_test

import (
	"strings"
	"testing"
)

// TestNativeAsyncGenerators exercises the P7.24 async-generator protocol:
// lazy creation, __anext__/asend, single-pass exhaustion, aclose and the
// limited athrow form. The shared coroutineDriver is the documented minimal
// event-loop driver: send(None) runs the coroutine to completion and
// StopIteration carries the result.
func TestNativeAsyncGenerators(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "lazy body and __anext__",
			source: `async def values(n):
    for i in range(n):
        print("body", i)
        yield i * 10

async def main():
    agen = values(2)
    print("created")
    first = await agen.__anext__()
    second = await agen.__anext__()
    return [first, second]

print(run(main()))
`,
			want: "created\nbody 0\nbody 1\n[0, 10]\n",
		},
		{
			name: "single pass exhaustion",
			source: `async def values():
    yield 1

async def main():
    agen = values()
    print(await agen.__anext__())
    for attempt in range(2):
        try:
            await agen.__anext__()
        except StopAsyncIteration:
            print("exhausted", attempt)
    return None

print(run(main()))
`,
			want: "1\nexhausted 0\nexhausted 1\nNone\n",
		},
		{
			name: "asend None and reuse rejection",
			source: `async def values():
    yield 1
    yield 2

async def main():
    agen = values()
    step = agen.asend(None)
    print(await step)
    try:
        await step
    except RuntimeError as exc:
        print("reuse")
    return await agen.__anext__()

print(run(main()))
`,
			want: "1\nreuse\n2\n",
		},
		{
			name: "asend rejects non-None",
			source: `async def values():
    yield 1

async def main():
    agen = values()
    try:
        await agen.asend(5)
    except RuntimeError:
        print("non-none")
    return await agen.__anext__()

print(run(main()))
`,
			want: "non-none\n1\n",
		},
		{
			name: "aclose unstarted and suspended",
			source: `async def values():
    print("body")
    yield 1
    yield 2

async def main():
    fresh = values()
    await fresh.aclose()
    try:
        await fresh.__anext__()
    except StopAsyncIteration:
        print("fresh closed")

    started = values()
    print(await started.__anext__())
    await started.aclose()
    try:
        await started.__anext__()
    except StopAsyncIteration:
        print("started closed")
    return None

print(run(main()))
`,
			want: "fresh closed\nbody\n1\nstarted closed\nNone\n",
		},
		{
			name: "athrow terminates and propagates",
			source: `async def values():
    yield 1
    yield 2

async def main():
    agen = values()
    print(await agen.__anext__())
    try:
        await agen.athrow(ValueError("boom"))
    except ValueError as exc:
        print("threw", exc)
    try:
        await agen.__anext__()
    except StopAsyncIteration:
        print("terminated")
    return None

print(run(main()))
`,
			want: "1\nthrew boom\nterminated\nNone\n",
		},
		{
			name: "await inside an async generator",
			source: `async def add(a, b):
    return a + b

async def values(n):
    for i in range(n):
        yield await add(i, 10)

async def main():
    out = []
    async for value in values(3):
        out.append(value)
    return out

print(run(main()))
`,
			want: "[10, 11, 12]\n",
		},
		{
			name: "awaited failure propagates to the driver",
			source: `async def broken():
    raise LookupError("late")

async def values():
    yield 1
    await broken()
    yield 2

async def main():
    agen = values()
    print(await agen.__anext__())
    try:
        await agen.__anext__()
    except LookupError as exc:
        print("propagated", exc)
    try:
        await agen.__anext__()
    except StopAsyncIteration:
        print("closed after error")
    return None

print(run(main()))
`,
			want: "1\npropagated late\nclosed after error\nNone\n",
		},
		{
			name: "nested async generators",
			source: `async def inner(n):
    for i in range(n):
        yield i

async def outer():
    async for value in inner(2):
        yield value * 10

async def main():
    out = []
    async for value in outer():
        out.append(value)
    return out

print(run(main()))
`,
			want: "[0, 10]\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, coroutineDriver+test.source)
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, test.want, run.stderr)
			}
			if run.status != 0 {
				t.Errorf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

// TestNativeAsyncFor covers async for over async generators and user async
// iterables, including else, break, continue and the non-async-iterable
// TypeError.
func TestNativeAsyncFor(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "async generator iteration",
			source: `async def values(n):
    for i in range(n):
        yield i * 2

async def main():
    total = 0
    async for value in values(4):
        total += value
    else:
        print("else", total)
    return total

print(run(main()))
`,
			want: "else 12\n12\n",
		},
		{
			name: "user async iterable",
			source: `class Counter:
    def __init__(self, n):
        self.n = n
        self.i = 0
    def __aiter__(self):
        return self
    async def __anext__(self):
        if self.i >= self.n:
            raise StopAsyncIteration
        self.i += 1
        return self.i

async def main():
    out = []
    async for value in Counter(3):
        out.append(value)
    return out

print(run(main()))
`,
			want: "[1, 2, 3]\n",
		},
		{
			name: "break continue and else",
			source: `async def values(n):
    for i in range(n):
        yield i

async def broken():
    total = 0
    async for value in values(6):
        if value == 2:
            continue
        if value == 4:
            break
        total += value
    else:
        total = 99
    return total

async def exhausted():
    total = 0
    async for value in values(3):
        total += value
    else:
        total += 100
    return total

print(run(broken()))
print(run(exhausted()))
`,
			want: "4\n103\n",
		},
		{
			name: "async comprehensions",
			source: `async def values(n):
    for i in range(n):
        yield i

async def main():
    doubled = [value * 2 async for value in values(3)]
    unique = {value % 2 async for value in values(4)}
    mapping = {value: value * value async for value in values(3)}
    return [doubled, sorted(unique), mapping]

print(run(main()))
`,
			want: "[[0, 2, 4], [0, 1], {0: 0, 1: 1, 2: 4}]\n",
		},
		{
			name: "non async iterable is a TypeError",
			source: `async def main():
    try:
        async for value in [1, 2]:
            print(value)
    except TypeError as exc:
        print("typeerror", exc)
    return None

print(run(main()))
`,
			want: "typeerror 'async for' requires an object with __aiter__ method, got list\nNone\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, coroutineDriver+test.source)
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, test.want, run.stderr)
			}
			if run.status != 0 {
				t.Errorf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

// TestNativeAsyncWith covers the asynchronous context-manager protocol:
// entry/exit order, multiple and nested managers, suppression, and cleanup on
// return, break and continue.
func TestNativeAsyncWith(t *testing.T) {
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
    async def __aenter__(self):
        print("enter", self.name)
        return self.name.upper()
    async def __aexit__(self, kind, exc, tb):
        print("exit", self.name, kind, exc, tb)

async def main():
    async with Manager("one") as value:
        print("body", value)
    return None

print(run(main()))
`,
			want: "enter one\nbody ONE\nexit one None None None\nNone\n",
		},
		{
			name: "multiple and nested managers",
			source: `class Manager:
    def __init__(self, name, suppress=False):
        self.name = name
        self.suppress = suppress
    async def __aenter__(self):
        print("enter", self.name)
        return self
    async def __aexit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__ if kind else None)
        return self.suppress

async def main():
    async with Manager("outer"), Manager("inner", suppress=True):
        raise ValueError("x")
    print("suppressed")

    async with Manager("first"):
        async with Manager("second"):
            print("nested body")
    return None

print(run(main()))
`,
			want: "enter outer\nenter inner\nexit inner ValueError\nexit outer None\nsuppressed\nenter first\nenter second\nnested body\nexit second None\nexit first None\nNone\n",
		},
		{
			name: "cleanup on return break and continue",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    async def __aenter__(self):
        print("enter", self.name)
        return self
    async def __aexit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__ if kind else None)
        return False

async def returning():
    async with Manager("return"):
        return 7

async def looping():
    total = 0
    for i in range(3):
        async with Manager("loop"):
            if i == 1:
                break
            if i == 2:
                continue
            total += i
    return total

print(run(returning()))
print(run(looping()))
`,
			want: "enter return\nexit return None\n7\nenter loop\nexit loop None\nenter loop\nexit loop None\n0\n",
		},
		{
			name: "exception passes through exit",
			source: `class Manager:
    def __init__(self, name):
        self.name = name
    async def __aenter__(self):
        print("enter", self.name)
        return self
    async def __aexit__(self, kind, exc, tb):
        print("exit", self.name, kind.__name__, exc.args[0], tb is None)
        return False

async def main():
    try:
        async with Manager("probe"):
            raise KeyError("k")
    except KeyError as exc:
        print("caught", exc.args[0])
    return None

print(run(main()))
`,
			want: "enter probe\nexit probe KeyError k True\ncaught k\nNone\n",
		},
		{
			name: "sync manager is a TypeError",
			source: `class Sync:
    def __enter__(self):
        return self
    def __exit__(self, kind, exc, tb):
        return False

async def main():
    try:
        async with Sync():
            pass
    except TypeError as exc:
        print("typeerror", exc)
    return None

print(run(main()))
`,
			want: "typeerror 'Sync' object does not support the asynchronous context manager protocol\nNone\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, coroutineDriver+test.source)
			if run.stdout != test.want {
				t.Errorf("stdout = %q, want %q (stderr: %s)", run.stdout, test.want, run.stderr)
			}
			if run.status != 0 {
				t.Errorf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

// TestNativeAsyncAwaitableReuse pins the single-shot __anext__/aclose/athrow
// awaitable objects, which is what CPython exposes and what the inline driver
// must not silently restart.
func TestNativeAsyncAwaitableReuse(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, coroutineDriver+`async def values(n):
    for i in range(n):
        yield i

async def main():
    agen = values(2)
    closing = agen.aclose()
    await closing
    try:
        await closing
    except RuntimeError:
        print("aclose reuse")

    throwing = values(2)
    step = throwing.athrow(ValueError("x"))
    try:
        await step
    except ValueError:
        print("athrow first")
    try:
        await step
    except RuntimeError:
        print("athrow reuse")
    return None

print(run(main()))
`)
	if !strings.Contains(run.stdout, "aclose reuse") || !strings.Contains(run.stdout, "athrow first") || !strings.Contains(run.stdout, "athrow reuse") {
		t.Errorf("stdout = %q (stderr: %s)", run.stdout, run.stderr)
	}
	if run.status != 0 {
		t.Errorf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
