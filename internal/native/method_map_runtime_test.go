package native_test

import (
	"strings"
	"testing"
)

// These tests exercise dict and set built-in methods through the full native
// pipeline. keys(), values() and items() return lists in insertion order, a
// documented divergence from CPython's view objects, so the expected output
// uses len(), iteration and indexing instead of comparing repr output.

func TestNativeDictAndSetMethods(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "dict get keys values items",
			source: `d = {"a": 1, "b": 2}
print(d.get("a"), d.get("z"), d.get("z", 42))
print(len(d.keys()), len(d.values()), len(d.items()))
for key in d.keys():
    print(key)
print(d.values()[0], d.values()[1])
print(d.items()[0][0], d.items()[0][1])
print(d.items()[1])
`,
			want: "1 None 42\n2 2 2\na\nb\n1 2\na 1\n('b', 2)\n",
		},
		{
			name: "dict pop update copy clear",
			source: `d = {"a": 1, "b": 2}
print(d.pop("a"), d)
print(d.pop("zz", 7))
d.update({"b": 20, "c": 30})
print(d)
cp = d.copy()
cp["d"] = 4
print(d)
print(cp)
d.clear()
print(d, cp)
print(len(d.keys()))
`,
			want: "1 {'b': 2}\n7\n{'b': 20, 'c': 30}\n{'b': 20, 'c': 30}\n{'b': 20, 'c': 30, 'd': 4}\n{} {'b': 20, 'c': 30, 'd': 4}\n0\n",
		},
		{
			name: "dict values follow alias growth through a container",
			source: `values = [1]
d = {"values": values}
alias = values
alias.append(2)
print(d["values"])
print(len(d["values"]))
`,
			want: "[1, 2]\n2\n",
		},
		{
			name: "set add discard remove copy clear",
			source: `s = {1, 2}
t = s
t.add(3)
print(s)
s.discard(2)
s.discard(99)
print(s)
s.remove(3)
print(s)
c = s.copy()
c.add(5)
print(s, c)
s.clear()
print(s, c)
print(2 in {1, 2}, 9 in {1, 2})
`,
			want: "{1, 2, 3}\n{1, 3}\n{1}\n{1} {1, 5}\nset() {1, 5}\nTrue False\n",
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

func TestNativeDictAndSetMethodErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "dict pop missing key",
			source:  "print({\"a\": 1}.pop(\"z\"))\n",
			message: "KeyError: 'z'",
		},
		{
			name:    "dict pop no arguments",
			source:  "print({\"a\": 1}.pop())\n",
			message: "TypeError: pop() takes at least 1 argument",
		},
		{
			name:    "set remove missing element",
			source:  "print({1}.remove(2))\n",
			message: "KeyError: 2",
		},
		{
			name:    "update non-dict",
			source:  "d = {\"a\": 1}\nd.update([1, 2])\n",
			message: "TypeError: update() argument must be a dict",
		},
		{
			name:    "dict get unhashable key",
			source:  "print({\"a\": 1}.get([]))\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "set add unhashable element",
			source:  "s = {1}\ns.add([])\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "set discard unhashable element",
			source:  "s = {1}\ns.discard([])\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "set membership unhashable element",
			source:  "print([] in {1})\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "dict membership unhashable key",
			source:  "print([] in {\"a\": 1})\n",
			message: "TypeError: unhashable type: 'list'",
		},
		{
			name:    "method not available for receiver type",
			source:  "print(\"abc\".keys())\n",
			message: "TypeError: method 'keys' is not supported for this type",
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
