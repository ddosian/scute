package native_test

import "testing"

// TestNativeSmallIntFastPaths checks the guarded scalar fast paths against
// Python behaviour for arithmetic, comparisons, truthiness and fallback types.
func TestNativeSmallIntFastPaths(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `print(1 + 2)
print(7 - 10)
print(6 * 7)
print(True + True, True * False, True + 1)
print(1152921504606846975 + 1)
print(1152921504606846976 - 1)
print(1152921504606846976 * 3)
print(-1152921504606846976 - 1)
print(3037000500 * 3037000500)
print(1 + 2.5, 2.5 + 1)
print(1 < 2, 2 <= 2, 3 > 4, 4 >= 4, 5 == 5, 5 != 5)
print(True == 1, True != 0, False < True, True > False)
print(True + True == 2)
if 0:
    print("bad")
else:
    print("zero false")
if -1:
    print("neg true")
if None:
    print("bad")
if True:
    print("bool true")
if False:
    print("bad")
else:
    print("bool false")
if "":
    print("bad")
else:
    print("empty str false")
if [1]:
    print("list true")
if []:
    print("bad")
print("a" < "b", 1.5 < 2, "hi" != "no")
print([1, 2] < [1, 3])
i = 0
total = 0
while i < 10000:
    if i == 5:
        total += 1
    i += 1
print(i, total)
`)
	want := `3
-3
42
2 0 2
1152921504606846976
1152921504606846975
3458764513820540928
-1152921504606846977
9223372037000250000
3.5 3.5
True True False True True False
True True True True
True
zero false
neg true
bool true
bool false
empty str false
list true
True True True
True
10000 1
`
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}
