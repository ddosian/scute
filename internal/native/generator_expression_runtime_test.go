package native_test

import (
	"testing"
)

// TestNativeGeneratorExpressions covers P7.22: generator expressions lower to
// the same lazy resume machine as generator functions, so the outermost
// iterable is evaluated once at creation time, the body runs only on demand,
// and the result is a single-pass iterator whose loop variables stay scoped to
// the expression.
func TestNativeGeneratorExpressions(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "body is lazy and the result is single pass",
			source: `def source():
    print("source start")
    for v in [1, 2, 3]:
        print("yield", v)
        yield v

g = (v * 10 for v in source())
print("created")
print(next(g))
print(list(g))
print(list(g))
`,
			want: "created\nsource start\nyield 1\n10\nyield 2\nyield 3\n[20, 30]\n[]\n",
		},
		{
			name: "nested clauses, filters and tuple targets",
			source: `rows = [(1, (2, 3)), (4, (5, 6))]
print(list(a + b + c for a, (b, c) in rows if a > 0))
print(list((i, j) for i in range(3) for j in range(3) if i < j))
print(sum(i * j for i in range(1, 4) for j in range(1, 4) if i == j))
`,
			want: "[6, 15]\n[(0, 1), (0, 2), (1, 2)]\n14\n",
		},
		{
			name: "closes over enclosing locals and does not leak the loop variable",
			source: `def make(limit):
    base = 100
    g = (base + v for v in range(limit))
    base = 200
    return list(g)

print(make(3))


def no_leak():
    g = (item for item in range(2))
    list(g)
    try:
        return item
    except NameError:
        return "not leaked"


print(no_leak())
`,
			want: "[200, 201, 202]\nnot leaked\n",
		},
		{
			name: "outermost iterable is iterated at creation time",
			source: `def mark(name, value):
    print("eval", name)
    return value


def numbers():
    print("iterated")
    return [1, 2]


g = (mark("body", v) for v in mark("outer", numbers()))
print("created")
print(list(g))
try:
    (x for x in 4)
except TypeError as exc:
    print("creation TypeError", type(exc).__name__)
`,
			want: "iterated\neval outer\ncreated\neval body\neval body\n[1, 2]\ncreation TypeError TypeError\n",
		},
		{
			name: "consumed by next, list, tuple, sum, ordering and for",
			source: `print(next(x + 1 for x in range(3)))
print(list(x * x for x in range(4)))
print(tuple(x - 1 for x in range(3)))
print(sum(x for x in range(5)))
print(min(x for x in [3, 1, 2]))
print(max(x for x in [3, 1, 2]))
print(sorted(x for x in [3, 1, 2]))
print(list(enumerate(v for v in [10, 20])))
print(list(zip((v for v in [1, 2]), (w for w in [3, 4]))))
total = 0
for value in (v * v for v in range(4)):
    total += value
print(total)
`,
			want: "1\n[0, 1, 4, 9]\n(-1, 0, 1)\n10\n1\n3\n[1, 2, 3]\n[(0, 10), (1, 20)]\n[(1, 3), (2, 4)]\n14\n",
		},
		{
			name: "body exceptions propagate and partial consumption resumes",
			source: `def body():
    yield 1
    yield 2
    raise ValueError("body failed")

try:
    print(sum(v * 2 for v in body()))
except ValueError as exc:
    print("caught", exc)

# A partially consumed generator expression keeps its position.
g = (v for v in range(6) if v % 2 == 0)
print(next(g))
for value in g:
    if value == 4:
        break
print(list(g))
g2 = (v for v in [1, 2, 3])
print(next(g2))
g2.close()
print(list(g2))
`,
			want: "caught body failed\n0\n[]\n1\n[]\n",
		},
		{
			name: "nested generator expressions, delegation and nonlocal capture",
			source: `def outer(limit):
    offset = 5

    def middle():
        nonlocal offset
        offset += 1
        return ((offset + i) * j for i in range(limit) for j in range(2))

    return list(middle())


print(outer(3))


def delegate():
    yield from (v for v in ["a", "b"])
    yield "end"


print(list(delegate()))


def factory():
    return (v for v in range(3))


inner = factory()
print(list(sum(x for x in inner) for _ in range(2)))
`,
			want: "[0, 6, 0, 7, 0, 8]\n['a', 'b', 'end']\n[3, 0]\n",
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
