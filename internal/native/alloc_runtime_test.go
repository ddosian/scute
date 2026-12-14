package native_test

import "testing"

// TestNativeGeneralAllocation checks that container storage is backed by a
// general allocator rather than a fixed arena. It allocates a single object
// larger than the old 32 MiB arena and then more than 32 MiB across many small
// objects, proving the allocator asks the platform for additional mappings.
func TestNativeGeneralAllocation(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `big = [0] * 5000000
print(len(big))
print(big[0], big[4999999])

total = 0
for i in range(400000):
    total = total + len([i] * 8)
print(total)
`)
	want := "5000000\n0 0\n3200000\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
