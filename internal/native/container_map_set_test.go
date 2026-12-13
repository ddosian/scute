package native_test

import (
	"strings"
	"testing"
)

func TestNativeDicts(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "literal repr and insertion order",
			source: `d = {"b": 2, "a": 1, "c": 3}
print(d)
print({"z": 26, "y": 25})
print({})
print(dict())
`,
			want: "{'b': 2, 'a': 1, 'c': 3}\n{'z': 26, 'y': 25}\n{}\n{}\n",
		},
		{
			name: "get set and duplicate keys",
			source: `d = {"a": 1, "b": 2}
print(d["a"])
print(d["b"])
d["a"] = 10
d["c"] = 3
print(d)
duplicates = {1: "first", 1.0: "second", True: "third"}
print(duplicates)
print(len(duplicates))
`,
			want: "1\n2\n{'a': 10, 'b': 2, 'c': 3}\n{1: 'third'}\n1\n",
		},
		{
			name: "len truthiness and membership",
			source: `d = {"a": 1, "b": 2}
print(len(d))
print(len({}))
print("a" in d)
print("z" in d)
print("z" not in d)
if d:
    print("truthy")
if {}:
    print("bad")
else:
    print("empty is falsy")
print(not {}, not d)
`,
			want: "2\n0\nTrue\nFalse\nTrue\ntruthy\nempty is falsy\nTrue False\n",
		},
		{
			name: "deletion and list deletion",
			source: `d = {"a": 1, "b": 2, "c": 3}
del d["b"]
print(d)
print(len(d))
items = [10, 20, 30, 40]
del items[1]
print(items)
del items[-1]
print(items)
`,
			want: "{'a': 1, 'c': 3}\n2\n[10, 30, 40]\n[10, 30]\n",
		},
		{
			name: "iteration over keys",
			source: `d = {"alpha": 1, "beta": 2, "gamma": 3}
for key in d:
    print(key)
total = 0
for key in d:
    total = total + d[key]
print(total)
`,
			want: "alpha\nbeta\ngamma\n6\n",
		},
		{
			name: "nested repr",
			source: `data = {"names": ["ann", "bob"], "meta": {"ok": True, "ratio": 1.5}}
print(data)
print({"tuple": (1, 2), "none": None})
print([{"a": 1}, {"b": 2}])
`,
			want: "{'names': ['ann', 'bob'], 'meta': {'ok': True, 'ratio': 1.5}}\n{'tuple': (1, 2), 'none': None}\n[{'a': 1}, {'b': 2}]\n",
		},
		{
			name: "equality is order insensitive",
			source: `print({"a": 1, "b": 2} == {"b": 2, "a": 1})
print({"a": 1} == {"a": 2})
print({"a": 1} == {"a": 1, "b": 2})
print({"a": [1, {"b": 2}]} == {"a": [1, {"b": 2}]})
print({"a": 1} == [1])
print({1: 2} != {1: 3})
`,
			want: "True\nFalse\nFalse\nTrue\nFalse\nTrue\n",
		},
		{
			name: "comprehensions",
			source: `print({x: x * x for x in range(4)})
print({x: x for x in [0, 1, 0, 2]})
print({word: len(word) for word in ["a", "bb"]})
`,
			want: "{0: 0, 1: 1, 2: 4, 3: 9}\n{0: 0, 1: 1, 2: 2}\n{'a': 1, 'bb': 2}\n",
		},
		{
			name: "growth keeps aliases live",
			source: `d = {"start": 0}
alias = d
for i in range(20):
    d[i] = i * 2
print(len(d))
print(alias[19])
print(alias is d)
nested = {"inner": {}}
for i in range(10):
    nested["inner"][i] = i
print(nested["inner"][9])
print(len(nested["inner"]))
`,
			want: "21\n38\nTrue\n9\n10\n",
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

func TestNativeSets(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "literal repr len and singleton",
			source: `print({1, 2, 3})
print({3, 2, 1})
print(set())
print({1})
print({1, 1, 2})
print(len({1, 2, 3}))
print(len(set()))
`,
			want: "{1, 2, 3}\n{3, 2, 1}\nset()\n{1}\n{1, 2}\n3\n0\n",
		},
		{
			name: "membership and iteration",
			source: `s = {4, 5, 6}
print(5 in s)
print(9 in s)
print(9 not in s)
for value in s:
    print(value)
if s:
    print("truthy")
if set():
    print("bad")
else:
    print("empty is falsy")
`,
			want: "True\nFalse\nTrue\n4\n5\n6\ntruthy\nempty is falsy\n",
		},
		{
			name: "equality is order insensitive",
			source: `print({1, 2, 3} == {3, 1, 2})
print({1, 2} == {1, 3})
print({1, 2} != {2, 1})
print(set() == set())
print({1} == [1])
`,
			want: "True\nFalse\nFalse\nTrue\nFalse\n",
		},
		{
			name: "comprehensions and builtin",
			source: `print({x * x for x in range(5)})
print({x for x in [3, 1, 3, 2, 1]})
print(set([1, 2, 2, 3]))
print(set("aba"))
print({x for x in range(30)} == {x for x in range(30)})
`,
			want: "{0, 1, 4, 9, 16}\n{3, 1, 2}\n{1, 2, 3}\n{'a', 'b'}\nTrue\n",
		},
		{
			name: "binary operators",
			source: `a = {1, 2}
b = {2, 3}
print(a | b)
print(a & b)
print(a - b)
print(a ^ b)
print(a | set())
print(a & set())
`,
			want: "{1, 2, 3}\n{2}\n{1}\n{1, 3}\n{1, 2}\nset()\n",
		},
		{
			name: "mixed scalar equality",
			source: `print({True, 1, 1.0})
print({(1, 2), (1, 2)})
print(1 in {True})
print(1.0 in {1})
`,
			want: "{True}\n{(1, 2)}\nTrue\nTrue\n",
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

func TestNativeDictAndSetErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "missing dict key",
			source:  "d = {\"a\": 1}\nprint(d[\"b\"])\n",
			message: "KeyError: 'b'",
		},
		{
			name:    "missing integer dict key",
			source:  "d = {1: 2}\ndel d[7]\n",
			message: "KeyError: 7",
		},
		{
			name:    "unhashable list key lookup",
			source:  "d = {}\nprint(d[[]])\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "unhashable dict key assignment",
			source:  "d = {}\nd[{}] = 1\n",
			message: "TypeError: unhashable type: 'dict'",
		},
		{
			name:    "unhashable set key",
			source:  "d = {}\nd[set()] = 1\n",
			message: "TypeError: unhashable type: 'set'",
		},
		{
			name:    "unhashable tuple element",
			source:  "d = {}\nd[(1, [2])] = 1\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "unhashable set element",
			source:  "print({[1]})\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "unhashable membership test",
			source:  "print([] in {1, 2})\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "set is not subscriptable",
			source:  "print({1, 2}[0])\n",
			message: "TypeError: 'set' object is not subscriptable",
		},
		{
			name:    "set item assignment",
			source:  "s = {1}\ns[0] = 2\n",
			message: "TypeError: 'set' object does not support item assignment",
		},
		{
			name:    "set item deletion",
			source:  "s = {1}\ndel s[0]\n",
			message: "TypeError: 'set' object does not support item deletion",
		},
		{
			name:    "list deletion out of range",
			source:  "items = [1, 2]\ndel items[5]\n",
			message: "IndexError: list assignment index out of range",
		},
		{
			name:    "dict ordering comparison",
			source:  "print({\"a\": 1} < {\"b\": 2})\n",
			message: "TypeError: unorderable types",
		},
		{
			name:    "set ordering comparison",
			source:  "print({1} < {2})\n",
			message: "TypeError: unorderable types",
		},
		{
			name:    "dict union",
			source:  "print({\"a\": 1} | {\"b\": 2})\n",
			message: "dict union is not supported yet",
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
