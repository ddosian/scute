package native_test

import (
	"strings"
	"testing"
)

// TestNativeSequenceOrdering covers lexicographic ordering of lists and
// tuples, including nested sequences and prefix rules.
func TestNativeSequenceOrdering(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `print([1, 2] < [1, 3])
print([1, 2] < [1, 2, 0])
print([1, 2, 0] < [1, 2])
print([1, 2] <= [1, 2])
print([1, 2] > [1, 1, 9])
print([1, 2] >= [1, 2])
print((1, 2) < (2,))
print((1, (2, 3)) < (1, (2, 4)))
print([] < [0])
print(() >= ())
print(sorted([[2], [1, 5], [1]]))
`)
	want := "True\nTrue\nFalse\nTrue\nTrue\nTrue\nTrue\nTrue\nTrue\nTrue\n[[1], [1, 5], [2]]\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeSequenceOrderingErrors checks that incomparable container types
// still fail explicitly rather than reporting an order.
func TestNativeSequenceOrderingErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	for _, source := range []string{
		"print([1] < (1,))\n",
		"print([1] < 2)\n",
		"print({1: 2} < {3: 4})\n",
	} {
		run := runNative(t, source)
		if run.status == 0 {
			t.Fatalf("source %q succeeded, want failure", source)
		}
	}
}

// TestNativeOrderingRecursion guards against a stack overflow when ordering
// self-referential sequences.
func TestNativeOrderingRecursion(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `a = [1]
a.append(a)
b = [1]
b.append(b)
print(a < b)
`)
	if run.status == 0 {
		t.Fatalf("comparison succeeded, want RecursionError; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "RecursionError") {
		t.Errorf("stderr = %q, want RecursionError", run.stderr)
	}
}
