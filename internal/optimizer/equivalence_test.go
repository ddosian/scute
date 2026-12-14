package optimizer_test

import (
	"context"
	"fmt"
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
			name: "native_fold_extended.py",
			path: filepath.Join("testdata", "native_fold_extended.py"),
			expected: "1152921504606846977 1152921504606846977\n" +
				"1329227995784915872903807060280344576\n" +
				"1267650600228229401496703205376\n" +
				"-2535301200456458802993406410752\n" +
				"0.5 -0.5 0.0625\n" +
				"384307168202282325 1 -384307168202282326 2\n" +
				"158456325028528675187087900672 8388608 -8388608\n" +
				"0 -1152921504606846977\n" +
				"1152921504606846976 1152921504606846976\n" +
				"True False True\n" +
				"a\nb\n" +
				"abc\n" +
				"\\n café\n" +
				"line1line2\n" +
				"xA\ty\n" +
				"True True\n" +
				"3.5 3.5 3.5\n" +
				"3.0 -4.0 -4.0 3.0\n" +
				"1.5 0.5 -0.5 -1.5\n" +
				"3.0 1.5\n" +
				"-0.0 -0.0\n" +
				"1024.0 0.25 -8.0 1024.0\n" +
				"3.375 0.2962962962962963 1.0000000000000056e-100\n" +
				"5.562684646268003e-309\n" +
				"1.0 -0.0\n" +
				"2.5 -3.5 3.0 1.5\n" +
				"7.5 5.5 17.5 3.5\n" +
				"2.0 0.5\n" +
				"True True True True\n",
		},
		equivalenceFixture{
			name:     "native_inline.py",
			path:     filepath.Join("testdata", "native_inline.py"),
			expected: "42\ninline\n10\n7\nlocal\n5\nfirst\nsecond\nfirst second\n5\n",
		},
		equivalenceFixture{
			name:     "native_loop_rotation.py",
			path:     filepath.Join("testdata", "native_loop_rotation.py"),
			expected: "6 4\n108\n",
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

// TestLoopRotationFixtureIsRotated proves the runtime equivalence probe actually
// exercises the loop-rotation pass in both its while and for shapes.
func TestLoopRotationFixtureIsRotated(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile(filepath.Join("testdata", "native_loop_rotation.py"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	var trace strings.Builder
	driver := compiler.New()
	if _, err := driver.Compile(context.Background(), compiler.Options{
		Filename:       "native_loop_rotation.py",
		Source:         source,
		OptimizerTrace: &trace,
	}); err != nil {
		t.Fatalf("Compile: %v", err)
	}
	changes := 0
	for _, line := range strings.Split(trace.String(), "\n") {
		if !strings.HasPrefix(line, "pass loop-rotation changes=") {
			continue
		}
		var count int
		if _, err := fmt.Sscanf(line, "pass loop-rotation changes=%d", &count); err != nil {
			t.Fatalf("malformed loop-rotation trace line %q: %v", line, err)
		}
		changes += count
	}
	if changes != 2 {
		t.Fatalf("loop-rotation changes = %d, want 2 (while + for):\n%s", changes, trace.String())
	}
}

// TestExtendedFixtureFoldsNewConstants proves the extended equivalence fixture
// actually exercises the new folding paths: big integers, decoded strings and
// exact float operations all disappear from the optimised IR.
func TestExtendedFixtureFoldsNewConstants(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile(filepath.Join("testdata", "native_fold_extended.py"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	driver := compiler.New()
	optimized, err := driver.Compile(context.Background(), compiler.Options{
		Filename: "native_fold_extended.py",
		Source:   source,
	})
	if err != nil {
		t.Fatalf("optimised Compile: %v", err)
	}
	unoptimized, err := driver.Compile(context.Background(), compiler.Options{
		Filename:            "native_fold_extended.py",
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
		t.Fatal("optimised and unoptimised IR are identical")
	}
	for _, unwanted := range []string{"BINARY div", "BINARY pow", "COMPARE"} {
		if strings.Contains(optDump, unwanted) {
			t.Errorf("optimised IR still contains %s:\n%s", unwanted, optDump)
		}
	}
	for _, want := range []string{
		"CONST Int 1267650600228229401496703205376",
		"CONST Int -2535301200456458802993406410752",
		"CONST Str \"xA\\ty\"",
		"CONST Float 5.562684646268003e-309",
		"CONST Float 1.0000000000000056e-100",
		"CONST Float 3.375",
	} {
		if !strings.Contains(optDump, want) {
			t.Errorf("optimised IR is missing %q:\n%s", want, optDump)
		}
	}
}

// TestInlineFixtureExercisesInlining proves the native_inline fixture changes
// the IR: the optimiser must remove call instructions from the small
// non-raising helpers while leaving its observable behaviour untouched (checked
// by TestOptimizedAndUnoptimizedNativeAgree).
func TestInlineFixtureExercisesInlining(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile(filepath.Join("testdata", "native_inline.py"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	driver := compiler.New()
	optimized, err := driver.Compile(context.Background(), compiler.Options{
		Filename: "native_inline.py",
		Source:   source,
	})
	if err != nil {
		t.Fatalf("optimised Compile: %v", err)
	}
	unoptimized, err := driver.Compile(context.Background(), compiler.Options{
		Filename:            "native_inline.py",
		Source:              source,
		DisableOptimization: true,
	})
	if err != nil {
		t.Fatalf("unoptimised Compile: %v", err)
	}
	if err := ir.Verify(optimized.IR); err != nil {
		t.Fatalf("optimised IR failed verification: %v", err)
	}
	optCalls := countIRCalls(optimized.IR)
	plainCalls := countIRCalls(unoptimized.IR)
	if optCalls >= plainCalls {
		t.Fatalf("optimised CALL count = %d, want fewer than unoptimised %d:\n%s",
			optCalls, plainCalls, ir.Sprint(optimized.IR))
	}
}

func countIRCalls(p *ir.Program) int {
	count := 0
	for _, fn := range p.Functions {
		for _, block := range fn.Blocks {
			for _, instr := range block.Instructions {
				if instr.Op == ir.OpCall {
					count++
				}
			}
		}
	}
	return count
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
