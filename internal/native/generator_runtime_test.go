package native_test

import (
	"strings"
	"testing"
)

func TestNativeGenerators(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "lazy start and sequential yields",
			source: `print("before")
def simple():
    print("start")
    yield 1
    yield 2
    yield 3
    print("end")
gen = simple()
print("created")
for value in gen:
    print(value)
`,
			want: "before\ncreated\nstart\n1\n2\n3\nend\n",
		},
		{
			name: "next values and exhaustion sentinel",
			source: `def one():
    yield 7
    yield 8

gen = one()
print(next(gen))
print(next(gen))
print(next(gen, "stopped"))
print(next(gen, "stopped"))
`,
			want: "7\n8\nstopped\nstopped\n",
		},
		{
			name: "locals survive yields",
			source: `def local_state():
    total = 0
    label = "start"
    yield label
    total += 10
    label = "middle"
    yield total
    total += 5
    yield total

for value in local_state():
    print(value)
`,
			want: "start\n10\n15\n",
		},
		{
			name: "yield inside a loop and an if",
			source: `def mixed(n):
    for i in range(n):
        if i % 2 == 0:
            yield ("even", i)
        else:
            yield ("odd", i)

for value in mixed(5):
    print(value)
`,
			want: "('even', 0)\n('odd', 1)\n('even', 2)\n('odd', 3)\n('even', 4)\n",
		},
		{
			name: "parameters defaults and keyword-only",
			source: `def parameters(a, b=2, *, scale=1):
    yield a * scale
    yield b * scale
    yield (a + b) * scale

print(list(parameters(3)))
print(list(parameters(3, 4, scale=10)))
`,
			want: "[3, 2, 5]\n[30, 40, 70]\n",
		},
		{
			name: "closures and independent generators",
			source: `def outer(base):
    def inner(step):
        value = base
        for _ in range(3):
            yield value
            value += step
    return inner

make = outer(100)
first = make(1)
second = make(10)
print(next(first), next(second))
print(next(first), next(second))
print(next(first), next(second))
`,
			want: "100 100\n101 110\n102 120\n",
		},
		{
			name: "single pass and list materialisation",
			source: `def counter(n):
    i = 0
    while i < n:
        yield i
        i += 1

gen = counter(3)
print(list(gen))
print(list(gen))
print([x * x for x in counter(4)])
`,
			want: "[0, 1, 2]\n[]\n[0, 1, 4, 9]\n",
		},
		{
			name: "return ends the generator",
			source: `def stopped():
    yield 1
    yield 2
    return 99

values = []
for value in stopped():
    values.append(value)
print(values)
print(next(stopped()))
`,
			want: "[1, 2]\n1\n",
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

func TestNativeGeneratorNextStopIteration(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def one():
    yield 1

gen = one()
print(next(gen))
print(next(gen))
`)
	if !strings.Contains(run.stderr, "StopIteration") {
		t.Errorf("stderr = %q, want StopIteration", run.stderr)
	}
	if run.status == 0 {
		t.Errorf("exit status = 0, want a non-zero status after an uncaught StopIteration")
	}
	if run.stdout != "1\n" {
		t.Errorf("stdout = %q, want %q", run.stdout, "1\n")
	}
}

func TestNativeGeneratorUnsupportedForms(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name: "yield from",
			source: `def outer():
    yield from [1, 2]

outer()
`,
			message: "yield from is not supported yet",
		},
		{
			name: "generator expression",
			source: `def outer():
    yield (x for x in [1, 2])

outer()
`,
			message: "generator expressions are not supported yet",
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

func TestNativeGeneratorSendIsExplicitlyUnsupported(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `def one():
    yield 1

gen = one()
gen.send(2)
`)
	if !strings.Contains(run.stderr, "send/throw/close are not supported yet") {
		t.Errorf("stderr = %q, want an explicit unsupported message", run.stderr)
	}
	if run.status == 0 {
		t.Errorf("exit status = 0, want a non-zero status")
	}
}
