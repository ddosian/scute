package native_test

import (
	"testing"
)

// TestNativeBigIntBitwise covers bitwise &, |, ^ and ~ on big integers,
// including negative operands with Python's infinite two's-complement
// semantics and mixed big/small operand pairs.
func TestNativeBigIntBitwise(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `a = 1152921504606846976
b = 1329227995784915872903807060280344576
print(a & 255)
print(a | 255)
print(a ^ 255)
print(-a & 255)
print(-a | 255)
print(-a ^ 255)
print(a & -a)
print(a | -a)
print(a ^ -a)
print(~a)
print(~-a)
print(~0)
print(-b ^ b)
print(-b | b)
print((-b) & b)
print(a & b)
print(a | b)
print(a ^ b)
`
	want := "0\n1152921504606847231\n1152921504606847231\n0\n-1152921504606846721\n-1152921504606846721\n1152921504606846976\n-1152921504606846976\n-2305843009213693952\n-1152921504606846977\n1152921504606846975\n-1\n-2658455991569831745807614120560689152\n-1329227995784915872903807060280344576\n1329227995784915872903807060280344576\n0\n1329227995784915874056728564887191552\n1329227995784915874056728564887191552\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeBigIntShifts covers left and right shifts, including negative
// values (rounding toward minus infinity), shift counts beyond one limb and
// promotion of a small shifted result.
func TestNativeBigIntShifts(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `a = 1152921504606846976
print(a << 37)
print(a << 64)
print(-a << 37)
print(a >> 37)
print(-a >> 37)
print(-1 >> 100)
print(a >> 100)
print((a+1) << 3)
print(3 << 100)
print(-3 << 100)
print(-3 >> 100)
print((a+3) & 0xffffffffffff)
`
	want := "158456325028528675187087900672\n21267647932558653966460912964485513216\n-158456325028528675187087900672\n8388608\n-8388608\n-1\n0\n9223372036854775816\n3802951800684688204490109616128\n-3802951800684688204490109616128\n-1\n3\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeBigIntFloorDivMod covers all four sign combinations of floor
// division and modulo, exact division, and mixed big/small operands. The
// invariant a == (a // b) * b + (a % b) holds throughout.
func TestNativeBigIntFloorDivMod(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `a = 1152921504606846976
print(a // 3)
print(a % 3)
print(-a // 3)
print(-a % 3)
print(a // -3)
print(a % -3)
print(-a // -3)
print(-a % -3)
print(a // a)
print(a % a)
print(-a // a)
print(-a % a)
print((a+1) // 7)
print((a+1) % 7)
print((-a-1) // 7)
print((-a-1) % 7)
print(7 // a, 7 % a, -7 // a, 7 // -a, 7 % -a, -7 % -a)
`
	want := "384307168202282325\n1\n-384307168202282326\n2\n-384307168202282326\n-2\n384307168202282325\n-1\n1\n0\n-1\n0\n164703072086692425\n2\n-164703072086692426\n5\n0 7 -1 -1 -1152921504606846969 -7\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeBigIntPower covers exact big results, zero and one bases, and
// negative bases with odd and even exponents.
func TestNativeBigIntPower(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `print(2 ** 100)
print(2 ** 200)
print(3 ** 40)
print((-2) ** 101)
print((-2) ** 100)
print(0 ** 0)
print(0 ** 5)
print(1 ** 100000)
print((-1) ** 100000)
print((-1) ** 100001)
print(10 ** 50)
print(1152921504606846976 ** 2)
print(1152921504606846976 ** 1)
print(1152921504606846976 ** 0)
`
	want := "1267650600228229401496703205376\n1606938044258990275541962092341162602522202993782792835301376\n12157665459056928801\n-2535301200456458802993406410752\n1267650600228229401496703205376\n1\n0\n1\n1\n-1\n100000000000000000000000000000000000000000000000000\n1329227995784915872903807060280344576\n1152921504606846976\n1\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeBigIntConversions covers int(str) promotion, str/repr round
// tripping, int(bigint) identity and correctly rounded float(bigint).
func TestNativeBigIntConversions(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `a = 1152921504606846976
print(int('123456789012345678901234567890'))
print(int('-123456789012345678901234567890'))
print(int('42'))
print(int('  -7  '))
print(int(a))
print(int(-a))
print(str(a))
print(repr(-a))
print(float(a))
print(float(-a))
print(float(2 ** 100))
print(float(2 ** 100 + 1))
print(float(-(2**100)+1))
print(float(2**1023))
`
	want := "123456789012345678901234567890\n-123456789012345678901234567890\n42\n-7\n1152921504606846976\n-1152921504606846976\n1152921504606846976\n-1152921504606846976\n1.152921504606847e+18\n-1.152921504606847e+18\n1.2676506002282294e+30\n1.2676506002282294e+30\n-1.2676506002282294e+30\n8.98846567431158e+307\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeBigIntContainers covers big integers as dict keys and set
// elements, including lookups with equal values computed at runtime, and the
// ordered builtins.
func TestNativeBigIntContainers(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `a = 1152921504606846976
b = 1329227995784915872903807060280344576
d = {a: 'a', -a: 'neg', b: 'b', 1: 'one'}
print(d[a], d[-a], d[b], d[1], len(d))
print(a in d, (a + 0) in d, (b + 0) in d, 2 in d)
s = {a, -a, b, 0, 1}
print(len(s), a in s, -a in s, b in s, a + 1 in s)
print(a == a + 0, a < b, -b < -a, (a | 0) == a, (a ^ a) == 0)
print(sum([a, b, -a]), abs(-b), min([a, -a]), max([a, -a]))
`
	want := "a neg b one 4\nTrue True True False\n5 True True True False\nTrue True True True True\n1329227995784915872903807060280344576 1329227995784915872903807060280344576 -1152921504606846976 1152921504606846976\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}
