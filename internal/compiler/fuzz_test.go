package compiler_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/native"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Reproducible command:
//
//	go test ./internal/compiler -run='^$' -fuzz='^FuzzPipeline$' -fuzztime=10s
//
// FuzzPipeline runs the complete compiler path without invoking clang:
// source validation, lexing, parsing, semantic analysis, module loading, IR
// lowering/verification, optimisation and textual LLVM IR emission. Each input
// is compiled twice with independent drivers and the diagnostics, IR dump and
// emitted LLVM text must match. Inputs are capped so a single iteration stays
// fast and bounded, and every iteration has a wall-clock deadline.

const (
	pipelineFuzzMaxInputBytes = 16 * 1024
	pipelineFuzzTimeout       = 10 * time.Second
)

// pipelineObservation is the deterministic result of one pipeline run.
type pipelineObservation struct {
	diagnostics  string
	irDump       string
	llvmText     string
	llvmError    string
	compileError string
	verifyError  string
	unsupported  bool
	hasIR        bool
}

// pipelineSeeds returns the seed corpus: the compiler's IR fixtures plus small
// edge cases covering encoding errors, nesting limits, diagnostic caps,
// optimizer bounds and LLVM text-injection attempts through strings and names.
func pipelineSeeds(tb testing.TB) [][]byte {
	tb.Helper()
	var seeds [][]byte
	paths, err := filepath.Glob(filepath.Join("testdata", "ir", "*.py"))
	if err != nil {
		tb.Fatalf("glob IR fixtures: %v", err)
	}
	if len(paths) == 0 {
		tb.Fatal("no IR fixtures found in testdata/ir")
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			tb.Fatalf("read %s: %v", path, err)
		}
		seeds = append(seeds, data)
	}
	edge := []string{
		"",
		"\n",
		"x = 1\n",
		"print('hello')\n",
		"\xff\xfe\x00\n",
		"# -*- coding: latin-1 -*-\nx = 1\n",
		"\xef\xbb\xbfprint('bom')\n",
		"def f(a, *b, **c):\n    return a\n",
		"class C:\n    def __init__(self):\n        self.x = 1\n",
		"try:\n    raise ValueError('x')\nexcept ValueError as e:\n    pass\n",
		"match x:\n    case [a, *b]:\n        pass\n",
		"async def f():\n    await g()\n",
		"import math\nprint(math.sqrt(9))\n",
		"import missing_module_for_fuzzing\n",
		"s = \"\\22\\0A@evil = global i64 0\\0Adefine i32 @main() { ret i32 1 }\"\nprint(s)\n",
		"αβγ = '☃'\nprint(αβγ)\n",
		"x = 10 ** 1000000\n",
		"x = 'a' * 10000000\n",
		"x = b'bytes'\n",
		strings.Repeat("x =\n", 300),
		strings.Repeat("(", 250) + "1" + strings.Repeat(")", 250) + "\n",
		strings.Repeat("if x:\n", 100) + "pass\n",
	}
	for _, source := range edge {
		seeds = append(seeds, []byte(source))
	}
	return seeds
}

// observePipeline runs the pipeline once. Panics are returned to the caller so
// they can be reported on the test goroutine.
func observePipeline(filename string, data []byte) (obs pipelineObservation, panicValue any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicValue = recovered
		}
	}()

	driver := compiler.New()
	res, err := driver.Compile(context.Background(), compiler.Options{
		Filename: filename,
		Source:   data,
	})
	if err != nil {
		obs.compileError = err.Error()
	}
	if res.File != nil {
		var rendered bytes.Buffer
		renderErr := diagnostics.Render(&rendered, res.File.Text(), res.Diagnostics, diagnostics.RenderOptions{
			Filename: res.File.Name(),
		})
		if renderErr != nil {
			obs.diagnostics = "render error: " + renderErr.Error()
		} else {
			obs.diagnostics = rendered.String()
		}
	}
	if res.IR != nil {
		obs.hasIR = true
		obs.irDump = ir.Sprint(res.IR)
		if verifyErr := ir.Verify(res.IR); verifyErr != nil {
			obs.verifyError = verifyErr.Error()
			return obs, nil
		}
		text, emitErr := native.EmitLLVM(res.IR)
		if emitErr != nil {
			var unsupported *native.UnsupportedError
			obs.unsupported = errors.As(emitErr, &unsupported)
			obs.llvmError = emitErr.Error()
		} else {
			obs.llvmText = text
		}
	}
	return obs, nil
}

func inputPreview(data []byte) string {
	const limit = 512
	if len(data) <= limit {
		return fmt.Sprintf("len=%d source=%q", len(data), data)
	}
	return fmt.Sprintf("len=%d prefix=%q", len(data), data[:limit])
}

// checkPipelineFuzz runs one bounded, deterministic pipeline check.
func checkPipelineFuzz(tb testing.TB, dir string, data []byte) {
	tb.Helper()
	if len(data) > pipelineFuzzMaxInputBytes {
		return
	}
	filename := filepath.Join(dir, "fuzz.py")

	type outcome struct {
		first, second pipelineObservation
		panicFirst    any
		panicSecond   any
	}
	done := make(chan outcome, 1)
	go func() {
		var out outcome
		out.first, out.panicFirst = observePipeline(filename, data)
		if out.panicFirst == nil {
			out.second, out.panicSecond = observePipeline(filename, data)
		}
		done <- out
	}()

	var out outcome
	select {
	case out = <-done:
	case <-time.After(pipelineFuzzTimeout):
		tb.Fatalf("pipeline did not finish within %s: %s", pipelineFuzzTimeout, inputPreview(data))
	}
	if out.panicFirst != nil {
		tb.Fatalf("pipeline panicked: %v: %s", out.panicFirst, inputPreview(data))
	}
	if out.panicSecond != nil {
		tb.Fatalf("second pipeline run panicked: %v: %s", out.panicSecond, inputPreview(data))
	}
	if out.first.compileError != "" {
		tb.Fatalf("Compile returned an internal error: %s: %s", out.first.compileError, inputPreview(data))
	}
	if out.first.verifyError != "" {
		tb.Fatalf("Compile produced invalid IR: %s: %s", out.first.verifyError, inputPreview(data))
	}
	if out.first.hasIR != out.second.hasIR {
		tb.Fatalf("IR presence is nondeterministic: %s", inputPreview(data))
	}
	if out.first != out.second {
		tb.Fatalf("pipeline output is nondeterministic for identical input: %s\n--- first ---\n%+v\n--- second ---\n%+v",
			inputPreview(data), out.first, out.second)
	}
	if out.first.llvmError != "" && !out.first.unsupported {
		tb.Fatalf("LLVM emission failed with a non-unsupported error: %s: %s",
			out.first.llvmError, inputPreview(data))
	}
	if out.first.hasIR && out.first.llvmError == "" && out.first.llvmText == "" {
		tb.Fatalf("LLVM emission produced empty output: %s", inputPreview(data))
	}
}

// FuzzPipeline drives arbitrary bytes through the full compiler pipeline and
// textual native emitter without running clang.
func FuzzPipeline(f *testing.F) {
	dir, err := os.MkdirTemp("", "scute-pipeline-fuzz-")
	if err != nil {
		f.Fatalf("create fuzz module directory: %v", err)
	}
	defer os.RemoveAll(dir)
	for _, seed := range pipelineSeeds(f) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		checkPipelineFuzz(t, dir, data)
	})
}

// TestPipelineFuzzSeeds runs the bounded smoke corpus during ordinary go test
// runs so regressions are caught without invoking the fuzzer.
func TestPipelineFuzzSeeds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for i, seed := range pipelineSeeds(t) {
		seed := seed
		t.Run(fmt.Sprintf("seed_%02d", i), func(t *testing.T) {
			t.Parallel()
			checkPipelineFuzz(t, dir, seed)
		})
	}
}
