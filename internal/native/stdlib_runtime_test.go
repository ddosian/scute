package native_test

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeStdlibModules covers the P7.30 built-in stdlib subset.
func TestNativeStdlibModules(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import sys
import math
import os
import builtins

print(sys.platform, sys.maxsize, sys.byteorder, sys.float_repr_style)
print(sys.version_info)
print(math.pi, math.e, math.tau)
print(math.sqrt(9.0), math.fabs(-2.5), math.floor(2.9), math.ceil(2.1), math.trunc(-2.9))
print(math.isnan(math.nan), math.isinf(math.inf), math.copysign(3.0, -1.0))
print(os.name, os.sep, os.pathsep, os.curdir, os.pardir)
print(os.linesep == "\n")
print(builtins.__name__)
print(builtins.len([1, 2, 3]))
`)
	platform := "darwin"
	switch runtime.GOOS {
	case "linux":
		platform = "linux"
	case "windows":
		platform = "win32"
	}
	lineSeparator := "True"
	if runtime.GOOS == "windows" {
		lineSeparator = "False"
	}
	want := platform + " 9223372036854775807 little short\n" +
		"(3, 12, 0, 'final', 0)\n" +
		"3.141592653589793 2.718281828459045 6.283185307179586\n" +
		"3.0 2.5 2 3 -2\n" +
		"True True -3.0\n" +
		"posix / : . ..\n" +
		lineSeparator + "\n" +
		"builtins\n" +
		"3\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeStdlibFunctionsAsValues checks that math functions are ordinary
// function values: they can be aliased, passed and imported.
func TestNativeStdlibFunctionsAsValues(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	run := runNative(t, `import math
from math import sqrt, pi

root = math.sqrt
print(root(25.0))
print(sqrt(16.0), pi)

def apply(fn, value):
    return fn(value)

print(apply(math.fabs, -7.5))
`)
	want := "5.0\n4.0 3.141592653589793\n7.5\n"
	if run.stdout != want {
		t.Fatalf("stdout = %q, want %q (stderr: %s)", run.stdout, want, run.stderr)
	}
	if run.status != 0 {
		t.Fatalf("status = %d, want 0 (stderr: %s)", run.status, run.stderr)
	}
}

// TestNativeStdlibErrors covers the explicit failure paths for the subset.
func TestNativeStdlibErrors(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "math function wrong arity",
			source:  "import math\nmath.sqrt()\n",
			message: "math function called with the wrong arguments",
		},
		{
			name:    "math function non-number",
			source:  "import math\nmath.sqrt(\"4\")\n",
			message: "must be real number",
		},
		{
			name:    "math domain error",
			source:  "import math\nmath.sqrt(-1.0)\n",
			message: "math domain error",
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

// TestNativeStdlibCompileDiagnostics checks the compiler's import diagnostics
// for modules and names outside the documented subset.
func TestNativeStdlibCompileDiagnostics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "missing module",
			source:  "import json\n",
			message: "not in the documented standard-library subset",
		},
		{
			name:    "missing from-import name",
			source:  "from math import pow\n",
			message: "cannot import name \"pow\" from built-in module \"math\"",
		},
		{
			name:    "star import from builtin module",
			source:  "from math import *\n",
			message: "star import from built-in module",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "stdlib_reject.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if !res.HasErrors() {
				t.Fatalf("compilation succeeded, want a diagnostic")
			}
			found := false
			for _, diag := range res.Diagnostics {
				if strings.Contains(diag.Message, test.message) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want one containing %q", res.Diagnostics, test.message)
			}
		})
	}
}

// TestNativeStdlibUnsupportedAttribute checks explicit backend rejections for
// stdlib forms outside the documented subset.
func TestNativeStdlibUnsupportedAttribute(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "unknown math attribute",
			source:  "import math\nmath.pow(2, 3)\n",
			message: "math.pow is not supported yet",
		},
		{
			name:    "builtins from-import",
			source:  "from builtins import len\n",
			message: "from builtins import len is not supported yet",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "stdlib_attr.py",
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
				t.Fatalf("native backend accepted the unsupported stdlib form")
			}
			if !compiler.IsUnsupported(buildErr) {
				t.Errorf("error = %v, want an explicit unsupported diagnostic", buildErr)
			}
			if !strings.Contains(buildErr.Error(), test.message) {
				t.Errorf("error = %v, want it to contain %q", buildErr, test.message)
			}
		})
	}
}
