package native_test

import (
	"strings"
	"testing"
)

// TestNativeSliceAssignment covers contiguous, insertion, deletion and
// extended list slice assignment, including alias visibility.
func TestNativeSliceAssignment(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `a = [0, 1, 2, 3, 4, 5]
a[1:3] = [10, 11, 12]
print(a)
a[2:2] = [99]
print(a)
a[-2:] = []
print(a)
b = [0, 1, 2, 3, 4]
b[::2] = [10, 20, 30]
print(b)
c = [1, 2, 3, 4, 5]
c[::-1] = [10, 20, 30, 40, 50]
print(c)
d = [1, 2, 3]
e = d
d[0:1] = [9, 8]
print(e)
f = [1, 2]
f[:] = "xy"
print(f)
print([x for x in range(4)][1:3])
mapped = [0, 0, 0]
mapped[:] = {1: "x", 2: "y"}
print(mapped)
mapped[:] = {9}
print(mapped)
self_rev = [1, 2, 3]
self_rev[::-1] = self_rev
print(self_rev)
self_copy = [4, 5, 6]
self_copy[:] = self_copy
print(self_copy)
print(range(10)[2:5])
print(range(10)[::-1])
print(range(0, 10, 2)[1:3])
print(range(0, 10, 2)[::-1])
print(list(range(20)[3:17:4]))
`)
	want := "[0, 10, 11, 12, 3, 4, 5]\n[0, 10, 99, 11, 12, 3, 4, 5]\n[0, 10, 99, 11, 12, 3]\n[10, 1, 20, 3, 30]\n[50, 40, 30, 20, 10]\n[9, 8, 2, 3]\n['x', 'y']\n[1, 2]\n[1, 2]\n[9]\n[3, 2, 1]\n[4, 5, 6]\nrange(2, 5)\nrange(9, -1, -1)\nrange(2, 6, 2)\nrange(8, -2, -2)\n[3, 7, 11, 15]\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeRepeatedSliceAssignment keeps aliases correct across many
// contiguous slice assignments (which compress the superseded chain).
func TestNativeRepeatedSliceAssignment(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `q = [0, 0]
alias = q
i = 0
while i < 5000:
    q[0:1] = [i]
    i += 1
print(q)
print(alias)
`)
	want := "[4999, 0]\n[4999, 0]\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}

// TestNativeSliceAssignmentErrors keeps the explicit failure path for extended
// slice length mismatches and immutable targets.
func TestNativeSliceAssignmentErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		source  string
		message string
	}{
		{"a = [1, 2, 3]\na[::2] = [1]\n", "extended slice of a different size"},
		{"a = [1, 2]\na[:] = 5\n", "can only assign an iterable"},
		{"t = (1, 2)\nt[0:1] = [9]\n", "tuple"},
		{"s = 'ab'\ns[0:1] = 'x'\n", "str"},
	}
	for _, test := range cases {
		run := runNative(t, test.source)
		if run.status == 0 {
			t.Fatalf("source %q succeeded, want failure", test.source)
		}
		if !strings.Contains(run.stderr, test.message) {
			t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
		}
	}
}
