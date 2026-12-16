package native_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeMathFloatFunctions covers the libm-backed math surface and the
// float-only helpers added in P11.03.
func TestNativeMathFloatFunctions(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `import math

print(math.sin(1.0), math.cos(1.0), math.tan(1.0))
print(math.asin(0.5), math.acos(0.5), math.atan(1.0), math.atan2(1.0, -1.0))
print(math.sinh(1.0), math.cosh(1.0), math.tanh(1.0))
print(math.asinh(1.0), math.acosh(2.0), math.atanh(0.5))
print(math.exp(1.0), math.expm1(1.0), math.exp2(10.0))
print(math.log(math.e), math.log(100.0, 10.0), math.log1p(1.0), math.log2(8.0), math.log10(1000.0))
print(math.pow(2.0, 10.0), math.cbrt(27.0))
print(math.fmod(7.5, 2.0), math.remainder(7.5, 2.0), math.hypot(3.0, 4.0))
print(math.degrees(math.pi), math.radians(180.0))
print(math.erf(1.0), math.erfc(1.0), math.gamma(5.0), math.lgamma(5.0))
print(math.isfinite(1.0), math.isfinite(math.inf), math.isfinite(math.nan))
print(math.modf(3.25), math.modf(-3.25))
print(math.frexp(12.0), math.ldexp(0.75, 4))
print(math.nextafter(1.0, 2.0), math.ulp(1.0), math.ulp(0.0))
`
	want := "0.8414709848078965 0.5403023058681398 1.557407724654902\n" +
		"0.5235987755982988 1.0471975511965976 0.7853981633974483 2.356194490192345\n" +
		"1.1752011936438014 1.5430806348152437 0.7615941559557649\n" +
		"0.881373587019543 1.3169578969248166 0.5493061443340549\n" +
		"2.718281828459045 1.7182818284590453 1024.0\n" +
		"1.0 2.0 0.6931471805599453 3.0 3.0\n" +
		"1024.0 3.0\n" +
		"1.5 -0.5 5.0\n" +
		"180.0 3.141592653589793\n" +
		"0.8427007929497148 0.15729920705028516 24.0 3.1780538303479453\n" +
		"True False False\n" +
		"(0.25, 3.0) (-0.25, -3.0)\n" +
		"(0.75, 4) 12.0\n" +
		"1.0000000000000002 2.220446049250313e-16 5e-324\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("status = %d, stderr: %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeMathIntegerAndIterableFunctions covers exact integer helpers,
// iterable reductions and points.
func TestNativeMathIntegerAndIterableFunctions(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `import math

print(math.gcd(), math.gcd(-12, 18), math.gcd(0, -5), math.gcd(2**100, 6))
print(math.lcm(), math.lcm(4, 6), math.lcm(0, 5), math.lcm(12, 18, 24))
print(math.factorial(0), math.factorial(5), math.factorial(25), math.factorial(True))
print(math.comb(5, 0), math.comb(5, 2), math.comb(5, 6), math.comb(100, 50), math.comb(True, True))
print(math.perm(5), math.perm(5, 2), math.perm(5, 6), math.perm(100, 50))
print(math.isqrt(0), math.isqrt(17), math.isqrt(10**40), math.isqrt(True))
print(math.prod([]), math.prod([2, 3, 4]), math.prod([2, 3], start=5))
print(math.fsum([]), math.fsum([0.1, 0.2, 0.3]), math.fsum([1, 2, 3]))
print(math.dist([], []), math.dist([0, 0], [3, 4]), math.dist([0, 0, 0], [1, 2, 2]))
print(math.isclose(1.0, 1.0 + 1e-10), math.isclose(1.0, 1.1, rel_tol=0.2))
print(math.isclose(1.0, 2.0, abs_tol=1.5), math.isclose(1.0, 2.0, abs_tol=0.5))
print(math.isclose(math.nan, math.nan), math.isclose(math.inf, math.inf), math.isclose(math.inf, -math.inf))
print(math.isclose(100, 101, rel_tol=0.02))
`
	want := "0 6 5 2\n" +
		"1 12 0 72\n" +
		"1 120 15511210043330985984000000 1\n" +
		"1 10 0 100891344545564193334812497256 1\n" +
		"120 20 0 3068518756254966037202730459529469739228459721684688959447786986982158958772355072000000000000\n" +
		"0 4 100000000000000000000 1\n" +
		"1 24 30\n" +
		"0.0 0.6 6.0\n" +
		"0.0 5.0 3.0\n" +
		"True True\n" +
		"True False\n" +
		"False True False\n" +
		"True\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("status = %d, stderr: %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeMathFunctionsAsValuesAndKeywords covers from-imports, aliases,
// passing function values and keyword/default binding.
func TestNativeMathFunctionsAsValuesAndKeywords(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `import math
from math import sin, log, isclose, prod, gcd, hypot

def apply2(fn, a, b):
    return fn(a, b)

print(apply2(gcd, 84, 30), apply2(hypot, 6, 8))
print(math.sin(0.0), sin(0.0))
fn = math.log
print(fn(100.0, 10.0), fn(100.0))
print(log(100.0, 10.0))
print(isclose(1.0, 1.0000000001), isclose(1.0, 1.0000000001, rel_tol=1e-12))
print(prod([2, 3, 4], start=10))
print(math.hypot(), math.hypot(3), math.hypot(3, 4, 12))
`
	want := "6 10.0\n" +
		"0.0 0.0\n" +
		"2.0 4.605170185988092\n" +
		"2.0\n" +
		"True False\n" +
		"240\n" +
		"0.0 3.0 13.0\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("status = %d, stderr: %s", run.status, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeMathDomainAndTypeErrors checks that new math failures are explicit
// and catchable with the CPython exception class.
func TestNativeMathDomainAndTypeErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `import math

print(math.log(100.0, 10.0))
for label, fn in [
    ("asin", lambda: math.asin(2.0)),
    ("acos", lambda: math.acos(-1.5)),
    ("acosh", lambda: math.acosh(0.5)),
    ("atanh", lambda: math.atanh(1.0)),
    ("log0", lambda: math.log(0.0)),
    ("logbase1", lambda: math.log(10.0, 1.0)),
    ("log1p", lambda: math.log1p(-1.0)),
    ("powneg", lambda: math.pow(-2.0, 0.5)),
    ("fmod0", lambda: math.fmod(1.0, 0.0)),
    ("remainder0", lambda: math.remainder(1.0, 0.0)),
    ("gamma", lambda: math.gamma(0.0)),
    ("factorial", lambda: math.factorial(-1)),
    ("comb", lambda: math.comb(-1, 2)),
    ("perm", lambda: math.perm(5, -1)),
    ("isqrt", lambda: math.isqrt(-1)),
    ("dist", lambda: math.dist([1], [1, 2])),
    ("isclose", lambda: math.isclose(1.0, 1.0, rel_tol=-1.0)),
    ("prod_kw", lambda: math.prod([1], 2)),
]:
    try:
        fn()
    except ValueError as exc:
        print(label, "ValueError")
    except TypeError as exc:
        print(label, "TypeError")
    except OverflowError as exc:
        print(label, "OverflowError")
    except ZeroDivisionError as exc:
        print(label, "ZeroDivisionError")

for label, fn in [
    ("sin_type", lambda: math.sin("x")),
    ("gcd_type", lambda: math.gcd(1.5)),
    ("factorial_type", lambda: math.factorial(1.0)),
]:
    try:
        fn()
    except TypeError:
        print(label, "TypeError")

try:
    math.exp(1000.0)
except OverflowError:
    print("exp", "OverflowError")
try:
    math.ldexp(1.0, 100000000000)
except OverflowError:
    print("ldexp", "OverflowError")
`
	want := "2.0\n" +
		"asin ValueError\n" +
		"acos ValueError\n" +
		"acosh ValueError\n" +
		"atanh ValueError\n" +
		"log0 ValueError\n" +
		"logbase1 ZeroDivisionError\n" +
		"log1p ValueError\n" +
		"powneg ValueError\n" +
		"fmod0 ValueError\n" +
		"remainder0 ValueError\n" +
		"gamma ValueError\n" +
		"factorial ValueError\n" +
		"comb ValueError\n" +
		"perm ValueError\n" +
		"isqrt ValueError\n" +
		"dist ValueError\n" +
		"isclose ValueError\n" +
		"prod_kw TypeError\n" +
		"sin_type TypeError\n" +
		"gcd_type TypeError\n" +
		"factorial_type TypeError\n" +
		"exp OverflowError\n" +
		"ldexp OverflowError\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("status = %d, stdout: %q, stderr: %s", run.status, run.stdout, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeMathDomainErrorUncaught checks the historical uncaught diagnostic
// for an existing math helper remains intact.
func TestNativeMathDomainErrorUncaught(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, "import math\nmath.sqrt(-1.0)\n")
	if run.status == 0 {
		t.Fatalf("program succeeded; stdout %q", run.stdout)
	}
	if !strings.Contains(run.stderr, "math domain error") {
		t.Errorf("stderr = %q, want math domain error", run.stderr)
	}
}

// TestNativeMathCoreErrorsCatchable checks the existing core helpers travel
// the cooperative exception channel as well.
func TestNativeMathCoreErrorsCatchable(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	source := `import math

try:
    math.sqrt(-1.0)
except ValueError:
    print("sqrt ValueError")
try:
    math.sqrt("x")
except TypeError:
    print("sqrt TypeError")
try:
    math.floor(math.inf)
except OverflowError:
    print("floor OverflowError")
try:
    math.fsum([1e308, 1e308, -1e308])
except OverflowError:
    print("fsum OverflowError")
print(math.isfinite(10**400), math.isnan(2**100), math.isinf(2**100))
`
	want := "sqrt ValueError\n" +
		"sqrt TypeError\n" +
		"floor OverflowError\n" +
		"fsum OverflowError\n" +
		"True False False\n"

	run := runNative(t, source)
	if run.status != 0 {
		t.Fatalf("status = %d, stdout: %q, stderr: %s", run.status, run.stdout, run.stderr)
	}
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q", run.stdout, want)
	}
}

// TestNativeMathLibmGating checks simple programs keep no libm references while
// math programs emit them, and non-host math builds fail with a clear message.
func TestNativeMathLibmGating(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	ctx := context.Background()
	plain, err := compiler.New().Compile(ctx, compiler.Options{
		Filename: "plain.py",
		Source:   []byte("print('plain')\n"),
	})
	if err != nil {
		t.Fatalf("Compile plain: %v", err)
	}
	plainIR, err := native.EmitLLVM(plain.IR)
	if err != nil {
		t.Fatalf("EmitLLVM plain: %v", err)
	}
	if strings.Contains(plainIR, "declare double @sin") {
		t.Fatal("plain program emitted a libm declaration")
	}

	mathRes, err := compiler.New().Compile(ctx, compiler.Options{
		Filename: "math.py",
		Source:   []byte("import math\nprint(math.sin(0.0))\n"),
	})
	if err != nil {
		t.Fatalf("Compile math: %v", err)
	}
	mathIR, err := native.EmitLLVM(mathRes.IR)
	if err != nil {
		t.Fatalf("EmitLLVM math: %v", err)
	}
	if !strings.Contains(mathIR, "declare double @sin") {
		t.Fatal("math program did not emit libm declarations")
	}

	for _, target := range native.SupportedTargets() {
		if target.IsHost() {
			continue
		}
		_, err := native.Compile(ctx, mathRes.IR, native.Options{Target: target.String()})
		if err == nil {
			t.Fatalf("math program cross-compiled to %s without error", target)
		}
		if !strings.Contains(err.Error(), "libm") {
			t.Errorf("cross-compile error for %s = %v, want libm explanation", target, err)
		}
	}
}
