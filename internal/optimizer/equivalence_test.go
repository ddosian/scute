package optimizer_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/ir"
)

// TestOptimizedAndUnoptimizedNativeAgree compiles the native-supported fixture
// set twice — once with optimisation enabled and once disabled — runs both
// executables and compares observable behaviour. Optimisation is only accepted
// when the native result is identical.
func TestOptimizedAndUnoptimizedNativeAgree(t *testing.T) {
	t.Parallel()

	fixtures := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "native_fold.py",
			path:     filepath.Join("testdata", "native_fold.py"),
			expected: "45\n120\n3\n-4\n1\nTrue\n2\nTrue\nTrue\nTrue\nx\nTrue\n",
		},
		{
			name:     "hello.py",
			path:     filepath.Join("..", "..", "examples", "hello.py"),
			expected: "Hello, Scute!\n",
		},
		{
			name: "native_basics.py",
			path: filepath.Join("..", "..", "tests", "fixtures", "semantics", "native_basics.py"),
		},
	}

	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			source, err := os.ReadFile(fixture.path)
			if err != nil {
				t.Fatalf("reading fixture: %v", err)
			}

			optOut, optErrOut, optStatus := runNative(t, fixture.name, source, false)
			plainOut, plainErrOut, plainStatus := runNative(t, fixture.name, source, true)

			if optOut != plainOut {
				t.Errorf("stdout differs\n--- optimised ---\n%s\n--- unoptimised ---\n%s", optOut, plainOut)
			}
			if optErrOut != plainErrOut {
				t.Errorf("stderr differs\n--- optimised ---\n%s\n--- unoptimised ---\n%s", optErrOut, plainErrOut)
			}
			if optStatus != plainStatus {
				t.Errorf("exit status differs: optimised %d, unoptimised %d", optStatus, plainStatus)
			}
			if fixture.expected != "" && optOut != fixture.expected {
				t.Errorf("optimised stdout = %q, want %q", optOut, fixture.expected)
			}
		})
	}
}

// TestOptimizationChangesTheIR proves the equivalence test above is meaningful:
// for the fold fixture the optimiser must actually rewrite the program.
func TestOptimizationChangesTheIR(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile(filepath.Join("testdata", "native_fold.py"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	driver := compiler.New()
	optimized, err := driver.Compile(context.Background(), compiler.Options{
		Filename: "native_fold.py",
		Source:   source,
	})
	if err != nil {
		t.Fatalf("optimised Compile: %v", err)
	}
	unoptimized, err := driver.Compile(context.Background(), compiler.Options{
		Filename:            "native_fold.py",
		Source:              source,
		DisableOptimization: true,
	})
	if err != nil {
		t.Fatalf("unoptimised Compile: %v", err)
	}
	if err := ir.Verify(optimized.IR); err != nil {
		t.Fatalf("optimised IR failed verification: %v", err)
	}
	optDump := ir.Sprint(optimized.IR)
	plainDump := ir.Sprint(unoptimized.IR)
	if optDump == plainDump {
		t.Fatal("optimised and unoptimised IR are identical; the fixture does not exercise the optimiser")
	}
	if !strings.Contains(optDump, "CONST Int 14") {
		t.Errorf("optimised IR does not contain the folded loop constant 14:\n%s", optDump)
	}
}

func runNative(t *testing.T, name string, source []byte, disableOptimization bool) (string, string, int) {
	t.Helper()
	driver := compiler.New()
	var stdout, stderr strings.Builder
	res, err := driver.Run(context.Background(), compiler.Options{
		Filename:            name,
		Source:              source,
		DisableOptimization: disableOptimization,
	}, strings.NewReader(""), &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run (disableOptimization=%t): %v", disableOptimization, err)
	}
	return stdout.String(), stderr.String(), res.ExitStatus
}
