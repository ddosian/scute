package native_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
)

// runNativeMaybe is runNative without the fatal compile-error path, so tests can
// pin diagnostics that the emitter produces before clang runs.
func runNativeMaybe(t *testing.T, source string) (nativeRun, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	driver := compiler.New()
	res, err := driver.Run(ctx, compiler.Options{
		Filename: "bigint.py",
		Source:   []byte(source),
	}, nil, &stdout, &stderr)
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}, err
}

// TestNativeBigInts exercises the P7.25 surface: exact literals outside the
// 61-bit payload, sign handling, add/subtract/multiply, mixed int/big
// arithmetic, promotion and demotion, comparisons, truthiness, printing and
// container membership.
func TestNativeBigInts(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "literals and printing",
			source: `a = 1152921504606846976
b = 1329227995784915872903807060280344576
print(a)
print(b)
print(-a)
print(-b)
print(0)
`,
			want: "1152921504606846976\n1329227995784915872903807060280344576\n-1152921504606846976\n-1329227995784915872903807060280344576\n0\n",
		},
		{
			name: "addition and subtraction carry chains",
			source: `a = 1152921504606846976
b = 1329227995784915872903807060280344576
print(a + a)
print(a + 1)
print(a - 1)
print(b + a)
print(b - a)
print(b - 1)
print(b + b)
`,
			want: "2305843009213693952\n1152921504606846977\n1152921504606846975\n1329227995784915874056728564887191552\n1329227995784915871750885555673497600\n1329227995784915872903807060280344575\n2658455991569831745807614120560689152\n",
		},
		{
			name: "multiplication carry chains",
			source: `a = 1152921504606846976
print(a * a)
print(a * 3)
print(-a * 3)
print(-a * -a)
print(a * 0)
print(4294967295 * 4294967295)
`,
			want: "1329227995784915872903807060280344576\n3458764513820540928\n-3458764513820540928\n1329227995784915872903807060280344576\n0\n18446744065119617025\n",
		},
		{
			name: "mixed int and bigint both directions",
			source: `a = 1152921504606846976
print(1 + a)
print(a + 1)
print(a - 1)
print(1 - a)
print(2 * a)
print(a * 2)
print(3 - a)
print(a - 3)
`,
			want: "1152921504606846977\n1152921504606846977\n1152921504606846975\n-1152921504606846975\n2305843009213693952\n2305843009213693952\n-1152921504606846973\n1152921504606846973\n",
		},
		{
			name: "promotion and demotion",
			source: `m = 1152921504606846975
print(m + 1)
print(m + m)
print(m * 2)
print((m + 1) - 1)
print((m + 1) == 1152921504606846976)
print(m - m)
x = -1152921504606846976
print(-x)
print(-True)
`,
			want: "1152921504606846976\n2305843009213693950\n2305843009213693950\n1152921504606846975\nTrue\n0\n1152921504606846976\n-1\n",
		},
		{
			name: "comparisons",
			source: `a = 1152921504606846976
b = 1329227995784915872903807060280344576
print(a == b)
print(a != b)
print(a < b)
print(b > a)
print(a <= a)
print(a >= b)
print(-a < 0)
print(-b < -a)
print(a < 1)
print(1 < a)
print(a == 1152921504606846976)
print(a > 1152921504606846975)
`,
			want: "False\nTrue\nTrue\nTrue\nTrue\nFalse\nTrue\nTrue\nFalse\nTrue\nTrue\nTrue\n",
		},
		{
			name: "zero and independent values",
			source: `a = 1152921504606846976
x = a + 7
y = a + 11
print(x)
print(y)
print(y - x)
print(x + y)
print(-a + a)
print(a - a)
`,
			want: "1152921504606846983\n1152921504606846987\n4\n2305843009213693970\n0\n0\n",
		},
		{
			name: "truthiness",
			source: `a = 1152921504606846976
if a:
    print("truthy")
if -a:
    print("negative truthy")
print(bool(a))
print(bool(-a))
print(a - a)
`,
			want: "truthy\nnegative truthy\nTrue\nTrue\n0\n",
		},
		{
			name: "numeric builtins",
			source: `a = 1152921504606846976
b = 1329227995784915872903807060280344576
print(abs(-a))
print(abs(-b))
print(abs(b))
print(sum([a, b, 1]))
print(min([b, -b, a]))
print(max([b, -b, a]))
print(sorted([b, -b, a, 0]))
`,
			want: "1152921504606846976\n1329227995784915872903807060280344576\n1329227995784915872903807060280344576\n1329227995784915874056728564887191553\n-1329227995784915872903807060280344576\n1329227995784915872903807060280344576\n[-1329227995784915872903807060280344576, 0, 1152921504606846976, 1329227995784915872903807060280344576]\n",
		},
		{
			name: "containers and membership",
			source: `a = 1152921504606846976
b = 1329227995784915872903807060280344576
print([a, b, -a])
print({a: "big", 1: "one"})
d = {a: "ok"}
print(d[a])
print(a in d)
print(a in [b, a])
print(b not in [a])
s = {a, b}
print(a in s)
print(len(s))
`,
			want: "[1152921504606846976, 1329227995784915872903807060280344576, -1152921504606846976]\n{1152921504606846976: 'big', 1: 'one'}\nok\nTrue\nTrue\nTrue\nTrue\n2\n",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status != 0 {
				t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
			}
			if run.stdout != test.want {
				t.Errorf("stdout mismatch\n got: %q\nwant: %q", run.stdout, test.want)
			}
		})
	}
}

// TestNativeBigIntUnsupported pins the operations that P7.27 owns and the
// explicit resource limits: they must fail rather than return a wrong answer.
func TestNativeBigIntUnsupported(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "mixed float equality",
			source:  "a = 1152921504606846976\nprint(a == 1.0)\n",
			message: "mixed big integer and float comparisons are not supported yet",
		},
		{
			name:    "mixed float addition",
			source:  "a = 1152921504606846976\nprint(a + 1.0)\n",
			message: "unsupported operand type(s) for arithmetic",
		},
		{
			name:    "negative power",
			source:  "a = 1152921504606846976\nprint(a ** -1)\n",
			message: "negative big integer powers are not supported yet",
		},
		{
			name:    "power too large",
			source:  "print(2 ** 100000)\n",
			message: "big integer power result is too large",
		},
		{
			name:    "division by zero",
			source:  "a = 1152921504606846976\nprint(a // 0)\n",
			message: "ZeroDivisionError: integer division or modulo by zero",
		},
		{
			name:    "negative shift count",
			source:  "a = 1152921504606846976\nprint(a << -1)\n",
			message: "ValueError: negative shift count",
		},
		{
			name:    "float conversion overflow",
			source:  "print(float(1 << 2000))\n",
			message: "int too large to convert to float",
		},
		{
			name:    "invalid int literal",
			source:  "print(int(\"12345678901234567890x\"))\n",
			message: "invalid literal for int() with base 10",
		},
		{
			name:    "len of big integer",
			source:  "a = 1152921504606846976\nprint(len(a))\n",
			message: "TypeError: object of type 'int' has no len()",
		},
		{
			name:    "range argument",
			source:  "a = 1152921504606846976\nprint(range(a))\n",
			message: "range() argument does not fit the native integer range",
		},
		{
			name:    "range length overflow",
			source:  "print(len(range(-1152921504606846976, 1152921504606846975)))\n",
			message: "range length exceeds the supported integer range",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run, err := runNativeMaybe(t, test.source)
			if err != nil {
				if !strings.Contains(err.Error(), test.message) {
					t.Errorf("error = %v, want it to contain %q", err, test.message)
				}
				return
			}
			if run.status == 0 {
				t.Fatalf("program succeeded, want a non-zero exit status; stdout: %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}
