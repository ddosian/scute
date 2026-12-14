package native_test

import (
	"strings"
	"testing"
)

// TestNativeSelfReferentialEquality covers identity short-circuiting for
// recursive containers and the depth guard for distinct recursive structures.
func TestNativeSelfReferentialEquality(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `a = [1]
a.append(a)
print(a == a)
print(a != a)
print(a in [a])
print([a] == [a])
`)
	want := "True\nFalse\nTrue\nTrue\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeDeepEqualityWithinLimit checks that ordinary deep nesting below the
// documented depth cap compares normally (one level costs one depth unit).
func TestNativeDeepEqualityWithinLimit(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `a = [1]
b = [1]
i = 0
while i < 60:
    a = [a]
    b = [b]
    i += 1
print(a == b)
print(a < b)
`)
	want := "True\nFalse\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeRecursiveEqualityDepth checks that two distinct recursive
// structures raise RecursionError instead of exhausting the native stack.
func TestNativeRecursiveEqualityDepth(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `a = [1]
a.append(a)
b = [1]
b.append(b)
print(a == b)
`)
	if run.status == 0 {
		t.Fatalf("comparison succeeded, want RecursionError; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "RecursionError") {
		t.Errorf("stderr = %q, want RecursionError", run.stderr)
	}
}
