package native_test

import "testing"

// TestNativeListSortMethod covers the in-place list.sort() method, including
// alias visibility and nested container ordering.
func TestNativeListSortMethod(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `xs = [3, 1, 2]
alias = xs
result = xs.sort()
print(xs)
print(alias)
print(result)
ys = [[2], [1, 5], [1]]
ys.sort()
print(ys)
empty = []
empty.sort()
print(empty)
one = [7]
one.sort()
print(one)
`)
	want := "[1, 2, 3]\n[1, 2, 3]\nNone\n[[1], [1, 5], [2]]\n[]\n[7]\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeListSortMethodRejectsArguments keeps the explicit refusal for the
// unsupported key/reverse forms.
func TestNativeListSortMethodRejectsArguments(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	for _, source := range []string{
		"xs = [2, 1]\nxs.sort(reverse=True)\n",
		"xs = [2, 1]\nxs.sort(key=None)\n",
	} {
		compileUnsupported(t, source, "sort")
	}
}
