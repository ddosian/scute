package native_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeTime covers the P7.30 time module.
func TestNativeTime(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import time

start = time.time()
value = 0
for i in range(1000):
    value = value + i
end = time.time()

print(end >= start, start > 0.0, end > 0.0)
print(time.perf_counter() >= 0.0)
print(time.monotonic() >= 0.0)

from time import time as now
print(now() > 0.0)

f = time.time
print(f() > 0.0)
`)
	want := "True True True\nTrue\nTrue\nTrue\nTrue\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeFixedFormat covers the supported `.Nf` format spec.
func TestNativeFixedFormat(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `print(f"{1.23456:.4f}")
print(f"{-0.0:.2f}")
print(f"{0.0012:.4f}")
print(f"{12:.3f}")
print(f"{1.5:.0f}", f"{2.5:.0f}", f"{-2.5:.0f}")
print(f"{1e10:.2f}")
`)
	want := "1.2346\n-0.00\n0.0012\n12.000\n2 2 -2\n10000000000.00\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeFormatSpecErrors covers explicit failures for unsupported specs and
// non-numeric values.
func TestNativeFormatSpecErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "non-numeric value",
			source:  "x = \"text\"\nprint(f\"{x:.2f}\")\n",
			message: "format code 'f' requires a number",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := runNative(t, test.source)
			if run.status == 0 {
				t.Fatalf("program succeeded; stdout %q", run.stdout)
			}
			if !strings.Contains(run.stderr, test.message) {
				t.Errorf("stderr = %q, want it to contain %q", run.stderr, test.message)
			}
		})
	}
}

// TestNativeFormatSpecCompileRejection checks that unsupported literal format
// specs fail before emission.
func TestNativeFormatSpecCompileRejection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{"type spec", "x = 1.5\nprint(f\"{x:.2d}\")\n"},
		{"alignment spec", "print(f\"{5:>3}\")\n"},
		{"width spec", "x = 1\nprint(f\"{x:03d}\")\n"},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "format_reject.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
			if artifact.TempDir != "" {
				t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
			}
			if buildErr == nil {
				t.Fatalf("native backend accepted an unsupported format spec")
			}
			if !compiler.IsUnsupported(buildErr) {
				t.Errorf("error = %v, want an explicit unsupported diagnostic", buildErr)
			}
			if !strings.Contains(buildErr.Error(), "format spec") {
				t.Errorf("error = %v, want a format-spec diagnostic", buildErr)
			}
		})
	}
}
