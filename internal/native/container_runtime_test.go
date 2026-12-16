package native_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// requireNativeRuntime skips unless the host can build and run the native
// backend's supported target.
func requireNativeRuntime(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skipf("native container tests require darwin/arm64, host is %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if _, err := exec.LookPath("clang"); err != nil {
		t.Skipf("clang is unavailable: %v", err)
	}
}

type nativeRun struct {
	stdout string
	stderr string
	status int
}

func runNative(t *testing.T, source string) nativeRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	driver := compiler.New()
	res, err := driver.Run(ctx, compiler.Options{
		Filename: "container.py",
		Source:   []byte(source),
	}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run: %v (stderr: %s)", err, stderr.String())
	}
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}
}

func TestNativeContainers(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "list basics",
			source: `numbers = [10, 20, 30, 40]
print(numbers)
print(numbers[0])
print(numbers[-1])
numbers[1] = 25
numbers[-1] = 45
print(numbers)
print(len(numbers))
print(len([]))
print(20 in numbers)
print(99 in numbers)
print(99 not in numbers)
`,
			want: "[10, 20, 30, 40]\n10\n40\n[10, 25, 30, 45]\n4\n0\nFalse\nFalse\nTrue\n",
		},
		{
			name: "tuple basics",
			source: `point = (3, 7)
print(point)
print((42,))
print(())
print(point[0])
print(point[-2])
print(len(point))
print(3 in point)
print(99 in point)
`,
			want: "(3, 7)\n(42,)\n()\n3\n3\n2\nTrue\nFalse\n",
		},
		{
			name: "for over sequences",
			source: `total = 0
for value in [4, 8, 15, 16]:
    total = total + value
print(total)
for word in ("alpha", "beta"):
    print(word)
for number in range(2, 7, 2):
    print(number)
for letter in "az":
    print(letter)
for row in range(2):
    for column in range(2):
        print(row, column)
`,
			want: "43\nalpha\nbeta\n2\n4\n6\na\nz\n0 0\n0 1\n1 0\n1 1\n",
		},
		{
			name: "list comprehensions",
			source: `print([x for x in range(5)])
print([x * x for x in range(6)])
evens = [x for x in range(10) if x % 2 == 0]
print(evens)
print([(x, y) for x in range(2) for y in range(2)])
print([[y for y in range(2)] for x in range(2)])
print([x for x in []])
`,
			want: "[0, 1, 2, 3, 4]\n[0, 1, 4, 9, 16, 25]\n[0, 2, 4, 6, 8]\n[(0, 0), (0, 1), (1, 0), (1, 1)]\n[[0, 1], [0, 1]]\n[]\n",
		},
		{
			name: "nested repr and print arguments",
			source: `print([])
print(())
print([[]])
print([(), (), ()])
print([[1, 2], [3, 4]])
print([(1, 2), (3, 4)])
print([1, (2, 3), [4, 5]])
print([True, False, None])
print(["a", "b", ""])
print([1, "two", 3.5, True, None])
print(1, 2)
print([1, 2], (3, 4))
print("value:", [5, 6], "count:", len([5, 6]))
`,
			want: "[]\n()\n[[]]\n[(), (), ()]\n[[1, 2], [3, 4]]\n[(1, 2), (3, 4)]\n[1, (2, 3), [4, 5]]\n[True, False, None]\n['a', 'b', '']\n[1, 'two', 3.5, True, None]\n1 2\n[1, 2] (3, 4)\nvalue: [5, 6] count: 2\n",
		},
		{
			name: "container truthiness",
			source: `if []:
    print("list truthy")
else:
    print("list falsy")
if [0]:
    print("list truthy")
if ():
    print("tuple truthy")
else:
    print("tuple falsy")
if (0,):
    print("tuple truthy")
print(not [], not [1], not (), not (0,))
`,
			want: "list falsy\nlist truthy\ntuple falsy\ntuple truthy\nTrue False True False\n",
		},
		{
			name: "concatenation repetition and range",
			source: `print([1, 2] + [3, 4])
print([1, 2] * 3)
print(3 * [7])
print([1, 2] * 0)
print([] * 5)
print((1, 2) + (3,))
print((1, 2) * 2)
print(len(range(4)))
print(len(range(10, 0, -2)))
print(range(3))
print(range(1, 7, 2))
print(range(5, 0, -2))
print(3 in range(10))
print(9 in range(10, 0, -2))
print(4 in range(2, 10, 3))
`,
			want: "[1, 2, 3, 4]\n[1, 2, 1, 2, 1, 2]\n[7, 7, 7]\n[]\n[]\n(1, 2, 3)\n(1, 2, 1, 2)\n4\n5\nrange(0, 3)\nrange(1, 7, 2)\nrange(5, 0, -2)\nTrue\nFalse\nFalse\n",
		},
		{
			name: "container equality and membership",
			source: `print([1, 2] == [1, 2])
print([1, 2] == [1, 3])
print([1, [2, 3]] == [1, [2, 3]])
print((1, 2) == (1, 2))
print([1, 2] == (1, 2))
print(1 != [1])
print(2 in [[1], [2]])
print([1, [2]] in [[1, [2]]])
print(range(0, 4, 2) == range(0, 3, 2))
print("b" in "abc")
print("bd" in "abc")
`,
			want: "True\nFalse\nTrue\nTrue\nFalse\nTrue\nFalse\nTrue\nTrue\nTrue\nFalse\n",
		},
		{
			name: "strings iterate by code point",
			source: `for letter in "aé👍z":
    print(letter)
print(len("aé👍z"))
`,
			want: "a\né\n👍\nz\n4\n",
		},
		{
			name: "string repr quoting",
			source: `print(["a'b", 'a"b', "a\\b", "a\nb"])
`,
			want: "[\"a'b\", 'a\"b', 'a\\\\b', 'a\\nb']\n",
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

func TestNativeContainerErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "list index out of range",
			source:  "numbers = [1, 2]\nprint(numbers[5])\n",
			message: "IndexError: list index out of range",
		},
		{
			name:    "tuple item assignment",
			source:  "point = (1, 2)\npoint[0] = 3\n",
			message: "TypeError: 'tuple' object does not support item assignment",
		},
		{
			name:    "range step zero",
			source:  "print(range(0, 5, 0))\n",
			message: "ValueError: range() arg 3 must not be zero",
		},
		{
			name:    "len of integer",
			source:  "print(len(5))\n",
			message: "TypeError: object of type 'int' has no len()",
		},
		{
			name:    "non-iterable for loop",
			source:  "for value in 5:\n    print(value)\n",
			message: "TypeError: object is not iterable",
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

// TestNativePrintRejectsKeywordArguments originally asserted the pre-P11.03
// rejection of print keyword arguments. It now deliberately verifies the
// supported sep/end/flush keywords and the explicit rejection of unknown ones;
// the historical name is kept because docs/LANGUAGE_SUPPORT.md cites it.
func TestNativePrintRejectsKeywordArguments(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `print(1, 2, sep=",", end="!\n")
print("styled", sep="|", end="\n", flush=True)
try:
    print(1, sep=2)
except TypeError:
    print("sep-error")
try:
    print(1, end=2)
except TypeError:
    print("end-error")
`)
	if run.status != 0 {
		t.Fatalf("exit status = %d, stderr:\n%s", run.status, run.stderr)
	}
	if run.stdout != "1,2!\nstyled\nsep-error\nend-error\n" {
		t.Fatalf("stdout = %q", run.stdout)
	}

	driver := compiler.New()
	res, err := driver.Compile(context.Background(), compiler.Options{
		Filename: "kwargs.py",
		Source:   []byte("print(1, bad=2)\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
	if artifact.TempDir != "" {
		t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
	}
	if buildErr == nil {
		t.Fatal("native backend accepted print with an unknown keyword argument")
	}
	if !compiler.IsUnsupported(buildErr) {
		t.Errorf("error = %v, want an explicit unsupported diagnostic", buildErr)
	}
	if !strings.Contains(buildErr.Error(), "keyword argument") {
		t.Errorf("error = %v, want it to name the rejected keyword argument", buildErr)
	}
}
