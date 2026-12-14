package optimizer_test

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/ir"
)

// TestOptimizedAndUnoptimizedNativeAgree compiles each program twice — once
// with optimisation enabled and once disabled — runs both executables and
// compares observable behaviour. Optimisation is only accepted when the native
// result is identical.
//
// Coverage: every differential fixture under tests/fixtures (77 at Phase 7
// close, discovered dynamically so new fixtures join automatically), plus the
// optimizer's folding probe and the hello example. Every fixture is also
// checked against its checked-in CPython golden stdout. Corpus programs are
// covered by TestCorpusOptimizedAndUnoptimizedAgree in tests/corpus.
func TestOptimizedAndUnoptimizedNativeAgree(t *testing.T) {
	t.Parallel()

	fixtures := equivalenceFixtures(t)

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

type equivalenceFixture struct {
	name     string
	path     string
	expected string
}

// equivalenceFixtures discovers every differential fixture with its CPython
// golden, then adds the optimizer-specific and example programs. Fixtures are
// sorted so subtest order and output are deterministic.
func equivalenceFixtures(t *testing.T) []equivalenceFixture {
	t.Helper()

	var fixtures []equivalenceFixture

	root := filepath.Join("..", "..", "tests", "fixtures")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".py") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		goldenPath := strings.TrimSuffix(path, ".py") + ".out"
		golden, err := os.ReadFile(goldenPath)
		if err != nil {
			return err
		}
		fixtures = append(fixtures, equivalenceFixture{
			name:     filepath.ToSlash(rel),
			path:     path,
			expected: string(golden),
		})
		return nil
	})
	if err != nil {
		t.Fatalf("discovering differential fixtures: %v", err)
	}
	if len(fixtures) == 0 {
		t.Fatal("no differential fixtures found")
	}

	fixtures = append(fixtures,
		equivalenceFixture{
			name:     "native_fold.py",
			path:     filepath.Join("testdata", "native_fold.py"),
			expected: "45\n120\n3\n-4\n1\nTrue\n2\nTrue\nTrue\nTrue\nx\nTrue\n",
		},
		equivalenceFixture{
			name:     "hello.py",
			path:     filepath.Join("..", "..", "examples", "hello.py"),
			expected: "Hello, Scute!\n",
		},
	)

	sort.Slice(fixtures, func(i, j int) bool { return fixtures[i].name < fixtures[j].name })
	return fixtures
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
	if !strings.Contains(optDump, "CONST Int 45") {
		t.Errorf("optimised IR does not contain the folded arithmetic result 45:\n%s", optDump)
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
