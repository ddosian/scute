package optimizer_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/native"
	"github.com/ddosian/scute/internal/optimizer"
)

// Reproducible commands:
//
//	go test ./internal/optimizer -run='^$' -fuzz='^FuzzOptimizer$' -fuzztime=10s
//	go test ./internal/optimizer -run='^$' -fuzz='^FuzzOptimizerPasses$' -fuzztime=10s
//
// The fuzz targets never invoke clang. Native equivalence for a deterministic
// corpus of generated executable programs runs in the ordinary unit tests:
//
//	go test ./internal/optimizer -run 'TestGeneratedProgram' -count=1

// optimizerFuzzSeeds returns the seed tape corpus for the optimizer fuzz
// targets. Each seed is a generation script for the structural IR generator;
// the seeds include straight-line arithmetic, branches, loops, exception
// regions, calls, strings and nested-function shapes plus malformed/edge tapes
// (empty, all-zero, all-ones, truncated).
func optimizerFuzzSeeds() [][]byte {
	seeds := [][]byte{
		nil,
		{},
		{0},
		{1},
		{2},
		{3},
		{4},
		{5},
		[]byte("optimizer"),
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
	}
	for shape := byte(0); shape < 6; shape++ {
		seeds = append(seeds,
			bytes.Repeat([]byte{shape}, 1),
			bytes.Repeat([]byte{shape, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, 4),
			bytes.Repeat([]byte{shape}, 48),
			bytes.Repeat([]byte{0xff, shape}, 24),
		)
	}
	return seeds
}

// checkGeneratedProgramInvariants applies the structural safety checks shared
// by the fuzz targets and the bounded unit tests:
//
//   - the generator deterministically produces the same IR for the same bytes;
//   - the generated IR passes ir.Verify before optimisation;
//   - optimization succeeds (the pipeline verifies after every pass) and the
//     result passes ir.Verify again;
//   - two independent runs produce byte-identical optimised dumps;
//   - re-optimising the result is a fixed point (idempotence).
func checkGeneratedProgramInvariants(t *testing.T, data []byte) {
	t.Helper()

	first := generateProgram(data)
	if err := ir.Verify(first); err != nil {
		t.Fatalf("generated IR failed verification: %v\ninput=%s\nIR:\n%s", err, inputSummary(data), ir.Sprint(first))
	}
	before := ir.Sprint(first)

	second := generateProgram(data)
	if got := ir.Sprint(second); got != before {
		t.Fatalf("generator is not deterministic for the same input\ninput=%s\n--- first ---\n%s\n--- second ---\n%s",
			inputSummary(data), before, got)
	}
	if err := ir.Verify(second); err != nil {
		t.Fatalf("second generated program failed verification: %v\ninput=%s", err, inputSummary(data))
	}

	if err := optimizer.Optimize(first); err != nil {
		t.Fatalf("Optimize failed on generated IR: %v\ninput=%s\nIR before:\n%s", err, inputSummary(data), before)
	}
	if err := ir.Verify(first); err != nil {
		t.Fatalf("optimised generated IR failed verification: %v\ninput=%s\nIR before:\n%s\nIR after:\n%s",
			err, inputSummary(data), before, ir.Sprint(first))
	}
	optimised := ir.Sprint(first)

	if err := optimizer.Optimize(second); err != nil {
		t.Fatalf("second Optimize failed: %v\ninput=%s\nIR before:\n%s", err, inputSummary(data), before)
	}
	if err := ir.Verify(second); err != nil {
		t.Fatalf("second optimised generated IR failed verification: %v\ninput=%s", err, inputSummary(data))
	}
	if got := ir.Sprint(second); got != optimised {
		t.Fatalf("optimizer is not deterministic on generated IR\ninput=%s\n--- first ---\n%s\n--- second ---\n%s",
			inputSummary(data), optimised, got)
	}

	if err := optimizer.Optimize(first); err != nil {
		t.Fatalf("re-optimising generated IR failed: %v\ninput=%s\nIR:\n%s", err, inputSummary(data), optimised)
	}
	if err := ir.Verify(first); err != nil {
		t.Fatalf("re-optimised generated IR failed verification: %v\ninput=%s", err, inputSummary(data))
	}
	if got := ir.Sprint(first); got != optimised {
		t.Fatalf("optimizer did not reach a fixed point on generated IR\ninput=%s\n--- once ---\n%s\n--- twice ---\n%s",
			inputSummary(data), optimised, got)
	}
}

func checkGeneratedPasses(t *testing.T, data []byte) {
	t.Helper()
	for _, pass := range optimizer.DefaultPasses() {
		program := generateProgram(data)
		if err := ir.Verify(program); err != nil {
			t.Fatalf("generated IR failed verification before pass %s: %v\ninput=%s\nIR:\n%s",
				pass.Name, err, inputSummary(data), ir.Sprint(program))
		}
		before := ir.Sprint(program)
		if _, err := pass.Run(program); err != nil {
			t.Fatalf("pass %s failed on generated IR: %v\ninput=%s\nIR before:\n%s",
				pass.Name, err, inputSummary(data), before)
		}
		if err := ir.Verify(program); err != nil {
			t.Fatalf("pass %s produced invalid IR: %v\ninput=%s\nIR before:\n%s\nIR after:\n%s",
				pass.Name, err, inputSummary(data), before, ir.Sprint(program))
		}
	}

	first := generateProgram(data)
	second := generateProgram(data)
	if err := ir.Verify(first); err != nil {
		t.Fatalf("generated IR failed verification before traced optimization: %v\ninput=%s", err, inputSummary(data))
	}
	if err := ir.Verify(second); err != nil {
		t.Fatalf("second generated IR failed verification before traced optimization: %v\ninput=%s", err, inputSummary(data))
	}
	var firstTrace, secondTrace strings.Builder
	if err := optimizer.OptimizeWithTrace(first, &firstTrace); err != nil {
		t.Fatalf("OptimizeWithTrace failed: %v\ninput=%s\nIR:\n%s", err, inputSummary(data), ir.Sprint(first))
	}
	if err := optimizer.OptimizeWithTrace(second, &secondTrace); err != nil {
		t.Fatalf("second OptimizeWithTrace failed: %v\ninput=%s", err, inputSummary(data))
	}
	if err := ir.Verify(first); err != nil {
		t.Fatalf("traced optimised IR failed verification: %v\ninput=%s", err, inputSummary(data))
	}
	if firstTrace.String() != secondTrace.String() {
		t.Fatalf("optimizer trace is not deterministic for the same input\ninput=%s\n--- first ---\n%s\n--- second ---\n%s",
			inputSummary(data), firstTrace.String(), secondTrace.String())
	}
	if !strings.Contains(firstTrace.String(), "fixed point reached") {
		t.Fatalf("optimizer trace has no fixed-point summary\ninput=%s", inputSummary(data))
	}
}

func inputSummary(data []byte) string {
	limit := len(data)
	if limit > 32 {
		limit = 32
	}
	if limit > 0 {
		return fmt.Sprintf("len=%d prefix=%x", len(data), data[:limit])
	}
	return "len=0"
}

// FuzzOptimizer feeds arbitrary bytes through the structural IR generator and
// checks verification, determinism, idempotence and fixed-point convergence of
// the optimiser pipeline. Optimize itself verifies after every pass; this
// target also verifies the program before and after the pipeline.
func FuzzOptimizer(f *testing.F) {
	for _, seed := range optimizerFuzzSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkGeneratedProgramInvariants(t, data)
	})
}

// FuzzOptimizerPasses exercises each default pass in isolation (fresh analysis
// cache, no shared pipeline state) and checks that traced optimisation is
// deterministic and reaches a fixed point. Every pass is verified before and
// after it runs.
func FuzzOptimizerPasses(f *testing.F) {
	for _, seed := range optimizerFuzzSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkGeneratedPasses(t, data)
	})
}

// generatedCorpusInputs returns the bounded deterministic corpus used by the
// regular unit tests: the handcrafted fuzz seeds plus pseudo-random tapes
// covering each shape and instruction family many times over.
func generatedCorpusInputs() [][]byte {
	inputs := optimizerFuzzSeeds()
	for i := 0; i < 96; i++ {
		size := 16 + i%17
		buf := make([]byte, size)
		state := uint32(i*2654435761 + 1)
		for j := range buf {
			state = state*1664525 + 1013904223
			buf[j] = byte(state >> 24)
		}
		// Spread the first byte evenly over the six shapes.
		buf[0] = byte(i % 6)
		inputs = append(inputs, buf)
	}
	return inputs
}

// TestGeneratedProgramOptimizerInvariants runs the structural fuzz invariants
// over a bounded, deterministic corpus during ordinary go test runs.
func TestGeneratedProgramOptimizerInvariants(t *testing.T) {
	t.Parallel()
	for i, data := range generatedCorpusInputs() {
		i, data := i, data
		t.Run(fmt.Sprintf("case_%03d", i), func(t *testing.T) {
			t.Parallel()
			checkGeneratedProgramInvariants(t, data)
		})
	}
}

// TestGeneratedProgramOversizedInputIsBounded proves a huge adversarial input
// still drives a small, verifier-accepted, deterministic program through the
// optimiser: only a bounded prefix and fixed structural limits are used.
func TestGeneratedProgramOversizedInputIsBounded(t *testing.T) {
	t.Parallel()
	data := bytes.Repeat([]byte{0xff, 0x01, 0x80, 0x7f}, (maxGeneratorInputBytes*2)/4)
	checkGeneratedProgramInvariants(t, data)
}

// TestGeneratedProgramPassesAndTrace checks isolated passes and deterministic
// traces on a representative subset of the bounded corpus.
func TestGeneratedProgramPassesAndTrace(t *testing.T) {
	t.Parallel()
	inputs := generatedCorpusInputs()
	if len(inputs) > 24 {
		inputs = inputs[:24]
	}
	for i, data := range inputs {
		i, data := i, data
		t.Run(fmt.Sprintf("case_%02d", i), func(t *testing.T) {
			t.Parallel()
			checkGeneratedPasses(t, data)
		})
	}
}

// TestGeneratedProgramCorpusCoversFeatures proves the generator corpus is not
// degenerate: before optimisation, the generated programs include the feature
// families the fuzz target is meant to exercise.
func TestGeneratedProgramCorpusCoversFeatures(t *testing.T) {
	t.Parallel()
	var all strings.Builder
	for _, data := range generatedCorpusInputs() {
		program := generateProgram(data)
		if err := ir.Verify(program); err != nil {
			t.Fatalf("generated IR failed verification: %v\ninput=%s", err, inputSummary(data))
		}
		all.WriteString(ir.Sprint(program))
		all.WriteByte('\n')
	}
	dump := all.String()
	required := []string{
		"CONST ",
		"LOAD_LOCAL ",
		"STORE_LOCAL ",
		"LOAD_CELL ",
		"LOAD_FREE ",
		"LOAD_GLOBAL ",
		"BINARY ",
		"UNARY ",
		"COMPARE ",
		"TRUTH ",
		"BUILD_STRING ",
		"CALL ",
		"MAKE_FUNCTION ",
		"BRANCH ",
		"JUMP ",
		"CATCH",
		"PUSH_EXCEPT ",
		"MATCH_EXCEPTION ",
		"region r",
		"function @f2",
	}
	for _, want := range required {
		if !strings.Contains(dump, want) {
			t.Errorf("generated corpus never contains %q", want)
		}
	}
}

func requireNativeOptimizerEquivalence(t *testing.T) {
	t.Helper()
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64", "darwin/amd64", "linux/arm64", "linux/amd64":
	default:
		t.Skipf("native runtime not supported on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	clang := os.Getenv("SCUTE_CLANG")
	if clang == "" {
		clang = "clang"
	}
	if _, err := exec.LookPath(clang); err != nil {
		t.Skipf("clang is unavailable: %v", err)
	}
}

func executableCorpusInputs() [][]byte {
	inputs := [][]byte{
		nil,
		{0, 1, 2, 3, 4, 5, 6, 7},
		{1, 8, 9, 10, 11, 12, 13, 14},
	}
	// Two deterministic tapes per executable shape (shape = first byte % 5).
	for shape := byte(0); shape < 5; shape++ {
		for variant := 0; variant < 2; variant++ {
			buf := make([]byte, 24)
			buf[0] = shape + byte(variant*5)
			state := uint32((int(shape)+1)*7919 + variant*104729 + 17)
			for j := 1; j < len(buf); j++ {
				state = state*1664525 + 1013904223
				buf[j] = byte(state >> 24)
			}
			inputs = append(inputs, buf)
		}
	}
	return inputs
}

type nativeProgramRun struct {
	stdout string
	stderr string
	status int
}

func runNativeProgram(t *testing.T, path string) nativeProgramRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	status := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running %s: %v", path, err)
		}
		status = exitErr.ExitCode()
	}
	return nativeProgramRun{stdout: stdout.String(), stderr: stderr.String(), status: status}
}

func compileNativeProgram(t *testing.T, program *ir.Program) native.Artifact {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	artifact, err := native.Compile(ctx, program, native.Options{})
	if err != nil {
		t.Fatalf("native.Compile: %v\nIR:\n%s", err, ir.Sprint(program))
	}
	if artifact.TempDir != "" {
		t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
	}
	return artifact
}

// TestGeneratedProgramNativeEquivalence compiles a deterministic corpus of
// generated executable programs twice — optimised and unoptimised — runs both
// native executables and compares stdout, stderr and exit status.
func TestGeneratedProgramNativeEquivalence(t *testing.T) {
	requireNativeOptimizerEquivalence(t)
	t.Parallel()

	var changed atomic.Bool
	for i, data := range executableCorpusInputs() {
		i, data := i, data
		t.Run(fmt.Sprintf("case_%02d", i), func(t *testing.T) {
			t.Parallel()
			optimised := generateExecutableProgram(data)
			plain := generateExecutableProgram(data)
			if err := ir.Verify(optimised); err != nil {
				t.Fatalf("generated executable IR failed verification: %v\ninput=%s\nIR:\n%s",
					err, inputSummary(data), ir.Sprint(optimised))
			}
			if err := ir.Verify(plain); err != nil {
				t.Fatalf("generated executable IR failed verification: %v\ninput=%s\nIR:\n%s",
					err, inputSummary(data), ir.Sprint(plain))
			}
			before := ir.Sprint(plain)
			if err := optimizer.Optimize(optimised); err != nil {
				t.Fatalf("Optimize: %v\ninput=%s\nIR:\n%s", err, inputSummary(data), before)
			}
			if err := ir.Verify(optimised); err != nil {
				t.Fatalf("optimised executable IR failed verification: %v\ninput=%s", err, inputSummary(data))
			}
			if ir.Sprint(optimised) != before {
				changed.Store(true)
			}

			optArtifact := compileNativeProgram(t, optimised)
			plainArtifact := compileNativeProgram(t, plain)
			optRun := runNativeProgram(t, optArtifact.Path)
			plainRun := runNativeProgram(t, plainArtifact.Path)

			if optRun.stdout != plainRun.stdout {
				t.Errorf("stdout differs\ninput=%s\n--- optimised ---\n%s\n--- unoptimised ---\n%s\n--- IR before ---\n%s\n--- IR after ---\n%s",
					inputSummary(data), optRun.stdout, plainRun.stdout, before, ir.Sprint(optimised))
			}
			if optRun.stderr != plainRun.stderr {
				t.Errorf("stderr differs\ninput=%s\n--- optimised ---\n%s\n--- unoptimised ---\n%s",
					inputSummary(data), optRun.stderr, plainRun.stderr)
			}
			if optRun.status != plainRun.status {
				t.Errorf("exit status differs: optimised %d, unoptimised %d\ninput=%s",
					optRun.status, plainRun.status, inputSummary(data))
			}
			if plainRun.status != 0 || plainRun.stderr != "" {
				t.Errorf("generated program failed natively: status=%d stderr=%q\ninput=%s\nIR:\n%s",
					plainRun.status, plainRun.stderr, inputSummary(data), before)
			}
		})
	}
	t.Cleanup(func() {
		if !changed.Load() {
			t.Errorf("generated executable corpus never changed through optimisation")
		}
	})
}
