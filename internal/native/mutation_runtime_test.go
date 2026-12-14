package native_test

import (
	"strings"
	"testing"
)

// TestNativeMutationDuringIteration covers CPython's size-change detection for
// lists, dicts and sets. Value replacement that keeps the size is allowed.
func TestNativeMutationDuringIteration(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "dict insert",
			source:  "d = {'a': 1}\nfor k in d:\n    d['b'] = 2\nprint('unreachable')\n",
			message: "dictionary changed size during iteration",
		},
		{
			name:    "dict delete",
			source:  "d = {'a': 1, 'b': 2}\nfor k in d:\n    del d['a']\nprint('unreachable')\n",
			message: "dictionary changed size during iteration",
		},
		{
			name:    "set add",
			source:  "s = {1}\nfor x in s:\n    s.add(2)\nprint('unreachable')\n",
			message: "Set changed size during iteration",
		},
		{
			name:    "set remove",
			source:  "s = {1, 2}\nfor x in s:\n    s.remove(1)\nprint('unreachable')\n",
			message: "Set changed size during iteration",
		},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded, want failure; stdout %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}

// TestNativeListMutationDuringIteration matches CPython: list iterators are
// index-based and are not size-checked, unlike dict and set iterators.
func TestNativeListMutationDuringIteration(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `a = [1, 2, 3, 4]
seen = []
for x in a:
    seen.append(x)
    a.pop()
print(seen)
print(a)

b = [1, 2, 3]
seen = []
for x in b:
    seen.append(x)
    del b[0]
print(seen)
print(b)
`)
	want := "[1, 2]\n[1, 2]\n[1, 3]\n[3]\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeValueReplacementDuringIteration keeps the allowed mutation forms
// working: replacing an existing list item or dict value does not change size.
func TestNativeValueReplacementDuringIteration(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `xs = [1, 2, 3]
total = 0
for x in xs:
    xs[0] = 99
    total = total + x
print(total)
d = {"a": 1, "b": 2}
seen = []
for k in d:
    d[k] = d[k] + 10
    seen.append(k)
print(seen)
print(d)
`)
	want := "6\n['a', 'b']\n{'a': 11, 'b': 12}\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}
