package native_test

import (
	"strings"
	"testing"
)

// The driver below is the coroutine protocol in its minimal form: send(None)
// starts the coroutine and StopIteration carries the result. It runs unchanged
// under CPython 3.12, which is what keeps the fixture differential honest.
const coroutineDriver = `def run(coro):
    try:
        coro.send(None)
    except StopIteration as stop:
        return stop.value
    raise RuntimeError("coroutine suspended")
`

func TestNativeCoroutines(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "calling does not run the body",
			source: `async def lazy(value):
    print("body", value)
    return value

coro = lazy(7)
print("created")
print(run(coro))
`,
			want: "created\nbody 7\n7\n",
		},
		{
			name: "errors stay lazy until the coroutine is driven",
			source: `async def fail():
    raise ValueError("late")

coro = fail()
print("created")
try:
    run(coro)
except ValueError as exc:
    print("late", exc)
`,
			want: "created\nlate late\n",
		},
		{
			name: "await chains results",
			source: `async def add(a, b):
    return a + b

async def chain():
    first = await add(2, 3)
    second = await add(first, 10)
    return second * 2

print(run(chain()))
`,
			want: "30\n",
		},
		{
			name: "nested await expressions",
			source: `async def add(a, b):
    return a + b

async def nested():
    return await add(await add(1, 2), 3)

print(run(nested()))
`,
			want: "6\n",
		},
		{
			name: "await in loops and branches",
			source: `async def add(a, b):
    return a + b

async def total(n):
    result = 0
    for i in range(n):
        if i % 2 == 0:
            result += await add(i, 100)
        else:
            result += i
    return result

print(run(total(5)))
`,
			want: "310\n",
		},
		{
			name: "await in try finally",
			source: `async def add(a, b):
    return a + b

async def with_finally():
    try:
        return await add(20, 22)
    finally:
        print("finally ran")

async def error_finally():
    try:
        await error()
    finally:
        print("finally on error")

async def error():
    raise ValueError("boom")

print(run(with_finally()))
try:
    run(error_finally())
except ValueError as exc:
    print("propagated", exc)
`,
			want: "finally ran\n42\nfinally on error\npropagated boom\n",
		},
		{
			name: "exception recovery through await",
			source: `async def add(a, b):
    return a + b

async def fail():
    raise ValueError("boom")

async def recover():
    seen = []
    for i in range(3):
        try:
            if i == 1:
                raise LookupError("mid")
            seen.append(await add(i, 1))
        except LookupError as exc:
            seen.append("error:" + str(exc))
    try:
        await fail()
    except ValueError as exc:
        seen.append("caught " + str(exc))
    return seen

print(run(recover()))
`,
			want: "[1, 'error:mid', 3, 'caught boom']\n",
		},
		{
			name: "first class coroutine values and keywords",
			source: `async def add(a, b, *, scale=1):
    return (a + b) * scale

async def indirect():
    f = add
    coro = f(10, 5, scale=2)
    return await coro

print(run(indirect()))
`,
			want: "30\n",
		},
		{
			name: "coroutines are single use and not iterable",
			source: `async def body():
    return 1

coro = body()
try:
    for item in coro:
        print(item)
except TypeError:
    print("not iterable")
print(run(coro))
try:
    run(coro)
except RuntimeError:
    print("reused")
`,
			want: "not iterable\n1\nreused\n",
		},
		{
			name: "await of a non-awaitable is a TypeError",
			source: `async def bad():
    await 1

try:
    run(bad())
except TypeError:
    print("bad await")
`,
			want: "bad await\n",
		},
		{
			name: "return in finally after an await",
			source: `async def add(a, b):
    return a + b

async def f():
    try:
        raise ValueError("x")
    finally:
        return await add(1, 2)

print(run(f()))
`,
			want: "3\n",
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
				t.Errorf("exit status = %d, want 0 (stderr: %s)", run.status, run.stderr)
			}
		})
	}
}

func TestNativeCoroutineUnsupportedForms(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "async generator",
			source: `async def values():
    yield 1

values()
`,
			message: "async generators are not supported yet",
		},
		{
			name: "async for",
			source: `async def consume(items):
    async for item in items:
        print(item)

consume([])
`,
			message: "async for is not supported yet",
		},
		{
			name: "async with",
			source: `async def manage(manager):
    async with manager:
        pass

manage(None)
`,
			message: "async with is not supported yet",
		},
		{
			name: "async comprehension",
			source: `async def collect():
    return [item async for item in []]

collect()
`,
			message: "async comprehensions are not supported yet",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			compileUnsupported(t, test.source, test.message)
		})
	}
}

func TestNativeCoroutineCustomAwaitIsExplicit(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, coroutineDriver+`class Awaitable:
    def __await__(self):
        return iter(())


async def consume():
    return await Awaitable()


consume().send(None)
`)
	if !strings.Contains(run.stderr, "custom __await__ object is not supported yet") {
		t.Errorf("stderr = %q, want an explicit custom __await__ diagnostic", run.stderr)
	}
	if run.status == 0 {
		t.Errorf("exit status = 0, want a non-zero status after the unsupported await")
	}
}

func TestNativeCoroutineSendRejectsNonNone(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `async def body():
    return 1

body().send(5)
`)
	if !strings.Contains(run.stderr, "can't send non-None value to a just-started coroutine") {
		t.Errorf("stderr = %q, want the non-None send diagnostic", run.stderr)
	}
	if run.status == 0 {
		t.Errorf("exit status = 0, want a non-zero status after an invalid send")
	}
}
