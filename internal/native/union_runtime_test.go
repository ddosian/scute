package native_test

import "testing"

// TestNativeDictUnion covers the merge operator, including override order and
// the augmented-assignment form.
func TestNativeDictUnion(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `a = {"x": 1, "y": 2}
b = {"y": 20, "z": 30}
print(a | b)
print(b | a)
print(a)
print({} | a)
a |= {"x": 100, "w": 4}
print(a)
print(list((a | b).keys()))
`)
	want := "{'x': 1, 'y': 20, 'z': 30}\n{'y': 2, 'z': 30, 'x': 1}\n{'x': 1, 'y': 2}\n{'x': 1, 'y': 2}\n{'x': 100, 'y': 2, 'w': 4}\n['x', 'y', 'w', 'z']\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
