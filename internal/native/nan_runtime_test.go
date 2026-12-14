package native_test

import "testing"

// TestNativeNaNEqualityMatchesCPython pins the subtle difference between
// `nan == nan` (False) and identity-based membership/lookup (`nan in [nan]` and
// `d[nan]` are True for the same NaN object).
func TestNativeNaNEqualityMatchesCPython(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `nan = 1e308 * 10 - 1e308 * 10
print(nan == nan)
print(nan != nan)
print(nan in [nan])
d = {nan: 1}
print(d[nan])
print([nan] == [nan])
`)
	want := "False\nTrue\nTrue\n1\nTrue\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
}
