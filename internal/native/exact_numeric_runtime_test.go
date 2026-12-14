package native_test

import (
	"strings"
	"testing"
)

// TestNativeExactMixedComparisons covers exact int/float comparisons,
// including the 2**53 tie region where a lossy int -> double conversion would
// report the wrong answer, and big integers against finite, infinite and NaN
// floats.
func TestNativeExactMixedComparisons(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `a = 2**100
print(2**53 + 1 == float(2**53), 2**53 + 1 > float(2**53))
print(2**53 + 3 < float(2**53 + 4), 2**53 + 3 == float(2**53 + 4))
print(a == float(a), a == float(a) + 1.0, a != float(a) + 1.0)
print(a < float('inf'), a > float('-inf'), -a < float('-inf'))
print(a == float('nan'), a != float('nan'), a < float('nan'), a > float('nan'))
print(bool(1) == 1.0, True < 1.5, False >= 0.0)
print(1 > 5e-324, -1 < -5e-324, 2**100 > 2.225073858507201e-308)
print(min([a, float(a)]), max([a, 2.0]), min([float(a), a]))
`
	want := "False True\n" +
		"True False\n" +
		"True True False\n" +
		"True True False\n" +
		"False True False False\n" +
		"True True True\n" +
		"True True True\n" +
		"1267650600228229401496703205376 1267650600228229401496703205376 1.2676506002282294e+30\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeExactTrueDivision pins correctly rounded int/int division,
// including ties above 2**53, huge operands, the subnormal boundary and the
// sign of a zero result.
func TestNativeExactTrueDivision(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `print(1/3, 7/-2, -7/2, 0/-5)
print((2**53+1)/3, (2**53+3)/3, (2**53+5)/3)
print((2**100)/3, (2**100)/(10**20+1), (2**1023)/2)
print(1/(2**1074), 1/(2**1075), 1/(2**1076))
print(2**1023 / 2**-1)
print((10**20)/7)
`
	want := "0.3333333333333333 -3.5 -3.5 -0.0\n" +
		"3002399751580331.0 3002399751580331.5 3002399751580332.5\n" +
		"4.2255020007607644e+29 12676506002.282293 4.49423283715579e+307\n" +
		"5e-324 0.0 0.0\n" +
		"inf\n" +
		"1.4285714285714287e+19\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeExactPowerEdges covers zero and unit bases with arbitrary integer
// exponents, negative big-integer powers (exact reciprocal), float
// subnormals and the positive-exponent overflow boundary.
func TestNativeExactPowerEdges(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `print(0**0, 0.0**0, 0**5, 0.0**5)
print(1**100000, (-1)**100001, (-1)**100000)
print(1 ** -(10**30), (-1) ** -(10**30))
print((-2) ** -(10**30), (-1) ** -(10**30 + 1), 2 ** -(10**30))
print((-1.0)**(2**60+1), (-0.0)**(2**60+1), float('-inf')**(2**60+1))
print((2**100)**-1, (2**100)**-2, (-(2**100))**-1, (-(2**100))**-2)
print((10**20+1)**-1, 3**-100, (-3)**-101)
print((2**1023)**-2, 2.0**-1074, 2.0**-1075)
print(0.5**-1023, 2.0**1023)
print(1.5**3, 1.5**-3, (-2.5)**3, (-2.5)**-3)
print(0.1**100, 0.1**-100, 10.0**100, 10.0**-100)
print(2.0**-1074, 2.0**-1075, 0.5**-1023, 0.5**1023)
print(1.0000001**1000, 1.0000001**-1000)
print(5e-324**1, 1e-323**1, 1e-323**2)
`
	want := "1 1.0 0 0.0\n" +
		"1 -1 1\n" +
		"1.0 1.0\n" +
		"0.0 1.0 0.0\n" +
		"1.0 0.0 inf\n" +
		"7.888609052210118e-31 6.223015277861142e-61 -7.888609052210118e-31 6.223015277861142e-61\n" +
		"1e-20 1.9403252174826328e-48 -6.467750724942109e-49\n" +
		"0.0 5e-324 0.0\n" +
		"8.98846567431158e+307 8.98846567431158e+307\n" +
		"3.375 0.2962962962962963 -15.625 -0.064\n" +
		"1.0000000000000056e-100 9.999999999999944e+99 1e+100 1e-100\n" +
		"5e-324 0.0 8.98846567431158e+307 1.1125369292536007e-308\n" +
		"1.0001000049952247 0.9999000050047745\n" +
		"5e-324 1e-323 0.0\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeExactMixedArithmetic covers bigint/float promotion, mixed
// floor-division/modulo sign rules and exact float -> int conversion.
func TestNativeExactMixedArithmetic(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `a = 2**100
print(a + 1.0, a - 1.0, a * 2.0)
print(a // 3.0, a % 3.5, -a % 3.5)
print(7.5 // 2, 7.5 % 2, -7.5 // 2, -7.5 % 2)
print(7.5 // -2, 7.5 % -2, -7.5 // -2, -7.5 % -2)
print(int(1e30), int(-1e30), int(2.0**100))
print(float(2**100+1), float(2**53+1), float(2**53+3))
`
	want := "1.2676506002282294e+30 1.2676506002282294e+30 2.535301200456459e+30\n" +
		"4.2255020007607644e+29 2.0 1.5\n" +
		"3.0 1.5 -4.0 0.5\n" +
		"-4.0 -0.5 3.0 -1.5\n" +
		"1000000000000000019884624838656 -1000000000000000019884624838656 1267650600228229401496703205376\n" +
		"1.2676506002282294e+30 9007199254740992.0 9007199254740996.0\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeExactFloatReprTies pins round-half-to-even in shortest float
// repr: these exact decimal midpoints are adjacent to two equally short
// candidates, and CPython picks the even one.
func TestNativeExactFloatReprTies(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `print(1270012287507051.25, 734770390264860.25)
print(1334247388477103.25, 2221446904688397.25)
print(2.2250738585072014e-308, 5e-324, 1.7976931348623157e308)
`
	want := "1270012287507051.2 734770390264860.2\n" +
		"1334247388477103.2 2221446904688397.2\n" +
		"2.2250738585072014e-308 5e-324 1.7976931348623157e+308\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, want)
	}
}

// TestNativeExactNumericErrors pins the overflow and zero-power boundaries:
// they must fail explicitly rather than return an infinity or a rounded value.
func TestNativeExactNumericErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "true division overflow",
			source:  "print(10**400 / 1)\n",
			message: "OverflowError: integer division result too large for a float",
		},
		{
			name:    "true division boundary",
			source:  "print(2**1024 / 1)\n",
			message: "OverflowError: integer division result too large for a float",
		},
		{
			name:    "mixed float division conversion overflow",
			source:  "print((2**1024) / 1.0)\n",
			message: "OverflowError: int too large to convert to float",
		},
		{
			name:    "float power overflow",
			source:  "print(2.0**1024)\n",
			message: "OverflowError",
		},
		{
			name:    "negative float power overflow",
			source:  "print(0.5**-1024)\n",
			message: "OverflowError",
		},
		{
			name:    "negative power of float base",
			source:  "print(0.0**-1)\n",
			message: "ZeroDivisionError: zero to a negative power",
		},
		{
			name:    "negative power of int base",
			source:  "print(0**-1)\n",
			message: "ZeroDivisionError: zero to a negative power",
		},
		{
			name:    "negative power conversion overflow",
			source:  "print((2**1024)**-2)\n",
			message: "OverflowError: int too large to convert to float",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded, want a non-zero exit status; stdout: %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}
