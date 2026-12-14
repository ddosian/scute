package compiler_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/pkg/diagnostics"
)

func TestCheckValidSourceSucceeds(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	res, err := d.Check(context.Background(), compiler.Options{
		Filename: "ok.py",
		Source:   []byte("print('hello')\n"),
	})
	if err != nil {
		t.Fatalf("Check returned error %v for a syntactically valid file", err)
	}
	if res.File == nil {
		t.Error("Result.File is nil")
	}
	if res.AST == nil {
		t.Error("Result.AST is nil")
	}
	if res.Semantic == nil {
		t.Error("Result.Semantic is nil")
	}
	if res.HasErrors() {
		t.Errorf("valid source produced diagnostics: %v", res.Diagnostics)
	}
}

func TestCheckReportsEncodingErrors(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	res, err := d.Check(context.Background(), compiler.Options{
		Filename: "bad.py",
		Source:   []byte("x = \xff\n"),
	})
	if err != nil {
		t.Fatalf("Check returned operational error %v, want diagnostics only", err)
	}
	if !res.HasErrors() {
		t.Fatal("HasErrors = false, want true")
	}
	if len(res.Diagnostics) != 1 {
		t.Fatalf("got %d diagnostics, want 1", len(res.Diagnostics))
	}
	if got := res.Diagnostics[0].Span.Start; got.Line != 1 || got.Column != 5 {
		t.Errorf("diagnostic position = %v, want 1:5", got)
	}
}

func TestCheckReportsLexicalDiagnostics(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	res, err := d.Check(context.Background(), compiler.Options{
		Filename: "bad.py",
		Source:   []byte("x = \"unterminated\n"),
	})
	if err != nil {
		t.Fatalf("Check returned operational error %v, want diagnostics only", err)
	}
	if !res.HasErrors() {
		t.Fatal("HasErrors = false, want true")
	}
	if compiler.IsUnimplemented(err) {
		t.Fatal("lexical failure must not report a missing stage")
	}
	if len(res.Diagnostics) == 0 || res.Diagnostics[0].Code != "LEX002" {
		t.Fatalf("diagnostics = %+v, want a LEX002 diagnostic", res.Diagnostics)
	}
}

func TestCheckReportsParseDiagnostics(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	res, err := d.Check(context.Background(), compiler.Options{
		Filename: "bad.py",
		Source:   []byte("x =\n"),
	})
	if err != nil {
		t.Fatalf("Check returned operational error %v, want diagnostics only", err)
	}
	if !res.HasErrors() {
		t.Fatal("HasErrors = false, want true")
	}
	if compiler.IsUnimplemented(err) {
		t.Fatal("parse failure must not report a missing stage")
	}
	if res.Diagnostics[0].Code == "" || res.Diagnostics[0].Code[0] != 'P' {
		t.Fatalf("diagnostics = %+v, want a PAR diagnostic", res.Diagnostics)
	}
}

func TestCheckReportsSemanticDiagnostics(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	res, err := d.Check(context.Background(), compiler.Options{
		Filename: "bad.py",
		Source:   []byte("def f(a, a):\n    pass\n"),
	})
	if err != nil {
		t.Fatalf("Check returned operational error %v, want diagnostics only", err)
	}
	if !res.HasErrors() {
		t.Fatal("HasErrors = false, want true")
	}
	if compiler.IsUnimplemented(err) {
		t.Fatal("semantic failure must not report a missing stage")
	}
	if len(res.Diagnostics) == 0 || !strings.HasPrefix(string(res.Diagnostics[0].Code), "SEM") {
		t.Fatalf("diagnostics = %+v, want a SEM diagnostic", res.Diagnostics)
	}
}

func TestCheckCapsEncodingDiagnostics(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	src := bytes.Repeat([]byte{0xff}, diagnostics.DefaultLimit+25)
	res, err := d.Check(context.Background(), compiler.Options{Filename: "noisy.py", Source: src})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !res.HasErrors() {
		t.Fatal("HasErrors = false")
	}
	if got, want := len(res.Diagnostics), diagnostics.DefaultLimit+1; got != want {
		t.Errorf("diagnostics = %d, want %d (limit plus truncation note)", got, want)
	}
	last := res.Diagnostics[len(res.Diagnostics)-1]
	if !strings.Contains(last.Message, "too many diagnostics") {
		t.Errorf("last diagnostic = %q, want the truncation note", last.Message)
	}
}

func TestCheckRequiresFilename(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	if _, err := d.Check(context.Background(), compiler.Options{Source: []byte("x")}); err == nil {
		t.Fatal("Check accepted an empty filename")
	}
}

func TestCheckHonoursCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := compiler.New()
	_, err := d.Check(ctx, compiler.Options{Filename: "x.py", Source: []byte("x = 1\n")})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestCompileProducesVerifiedIR(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	opts := compiler.Options{Filename: "ok.py", Source: []byte("x = 1\n")}

	res, err := d.Compile(context.Background(), opts)
	if err != nil {
		t.Fatalf("Compile = %v", err)
	}
	if res.IR == nil {
		t.Fatal("Compile did not produce verified IR")
	}
	if err := ir.Verify(res.IR); err != nil {
		t.Errorf("Compile produced invalid IR: %v", err)
	}
}

func TestCompileOptimizesConstantsByDefault(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	src := []byte("print(1 + 2 * 3)\n")

	res, err := d.Compile(context.Background(), compiler.Options{Filename: "fold.py", Source: src})
	if err != nil {
		t.Fatalf("Compile = %v", err)
	}
	dump := ir.Sprint(res.IR)
	if !strings.Contains(dump, "CONST Int 7") {
		t.Errorf("optimised IR does not contain the folded constant 7:\n%s", dump)
	}
	if strings.Contains(dump, "BINARY") {
		t.Errorf("optimised IR still contains arithmetic:\n%s", dump)
	}
}

func TestCompileCanDisableOptimization(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	src := []byte("print(1 + 2 * 3)\n")

	res, err := d.Compile(context.Background(), compiler.Options{
		Filename:            "fold.py",
		Source:              src,
		DisableOptimization: true,
	})
	if err != nil {
		t.Fatalf("Compile = %v", err)
	}
	dump := ir.Sprint(res.IR)
	if !strings.Contains(dump, "BINARY add") || !strings.Contains(dump, "BINARY mult") {
		t.Errorf("unoptimised IR is missing the arithmetic:\n%s", dump)
	}
	if strings.Contains(dump, "CONST Int 7") {
		t.Errorf("unoptimised IR was folded:\n%s", dump)
	}
}

func TestCompileCanTraceOptimizerPasses(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	src := []byte("print(1 + 2 * 3)\n")
	var trace strings.Builder
	res, err := d.Compile(context.Background(), compiler.Options{
		Filename:       "fold.py",
		Source:         src,
		OptimizerTrace: &trace,
	})
	if err != nil {
		t.Fatalf("Compile = %v", err)
	}
	if err := ir.Verify(res.IR); err != nil {
		t.Fatalf("optimised IR failed verification: %v", err)
	}
	out := trace.String()
	if out == "" {
		t.Fatal("OptimizerTrace received no output")
	}
	for _, want := range []string{
		"round 1\n",
		"pass constant-fold changes=2\n",
		"--- ir begin ---\n",
		"--- ir end ---\n",
		"fixed point reached in ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("trace is missing %q:\n%s", want, out)
		}
	}
}

func TestCompileWithoutOptimizerTraceIsSilent(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	src := []byte("print(1 + 2 * 3)\n")
	var trace strings.Builder
	if _, err := d.Compile(context.Background(), compiler.Options{
		Filename:            "fold.py",
		Source:              src,
		DisableOptimization: true,
		OptimizerTrace:      &trace,
	}); err != nil {
		t.Fatalf("Compile = %v", err)
	}
	if trace.Len() != 0 {
		t.Errorf("trace written while optimisation was disabled: %q", trace.String())
	}
}

func TestCompileOptimizationPreservesVerification(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	src := []byte(`def f(x):
    y = 2 + 3
    if y:
        return x + y
    return 0
print(f(4))
`)
	res, err := d.Compile(context.Background(), compiler.Options{Filename: "flow.py", Source: src})
	if err != nil {
		t.Fatalf("Compile = %v", err)
	}
	if err := ir.Verify(res.IR); err != nil {
		t.Fatalf("optimised IR failed verification: %v", err)
	}
}

func TestRunExecutesModule(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	opts := compiler.Options{Filename: "ok.py", Source: []byte("print('hi')\n")}

	var stdout, stderr strings.Builder
	res, err := d.Run(context.Background(), opts, strings.NewReader(""), &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run = %v", err)
	}
	if res.ExitStatus != 0 {
		t.Errorf("ExitStatus = %d, want 0", res.ExitStatus)
	}
	if got, want := stdout.String(), "hi\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunRejectsUnsupportedNativeFeature(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	opts := compiler.Options{
		Filename: "boom.py",
		Source:   []byte("async def f(items):\n    return (x async for x in items)\n"),
	}

	var stdout, stderr strings.Builder
	_, err := d.Run(context.Background(), opts, strings.NewReader(""), &stdout, &stderr)
	if err == nil {
		t.Fatal("Run accepted a feature the native backend does not support")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Errorf("error = %v, want an explicit native-backend diagnostic", err)
	}
}

func TestBuildProducesExecutable(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	output := filepath.Join(t.TempDir(), "hello")
	wantOutput := output
	if runtime.GOOS == "windows" {
		wantOutput += ".exe"
	}
	res, err := d.Build(context.Background(), compiler.Options{
		Filename: "hello.py",
		Source:   []byte("print('native')\n"),
	}, output)
	if err != nil {
		t.Fatalf("Build = %v", err)
	}
	if res.OutputPath != wantOutput {
		t.Errorf("OutputPath = %q, want %q", res.OutputPath, wantOutput)
	}
	info, err := os.Stat(res.OutputPath)
	if err != nil {
		t.Fatalf("stat executable: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("output mode %v is not executable", info.Mode())
	}
	cmd := exec.Command(res.OutputPath)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("running executable: %v", err)
	}
	if string(out) != "native\n" {
		t.Errorf("stdout = %q", out)
	}
}

func TestRunRejectsNonHostTarget(t *testing.T) {
	t.Parallel()

	var foreign compiler.Target
	for _, target := range compiler.SupportedTargets() {
		if target != compiler.HostTarget() {
			foreign = target
			break
		}
	}
	if foreign.String() == "/" {
		t.Fatal("no non-host target available")
	}
	var stdout, stderr bytes.Buffer
	_, err := compiler.New().Run(context.Background(), compiler.Options{
		Filename: "x.py",
		Source:   []byte("print('x')\n"),
		Target:   foreign.String(),
	}, strings.NewReader(""), &stdout, &stderr)
	if err == nil {
		t.Fatal("Run accepted a non-host target")
	}
	if !strings.Contains(err.Error(), "cannot run") {
		t.Errorf("error = %v, want a cannot-run diagnostic", err)
	}
}

func TestUnimplementedErrorMessage(t *testing.T) {
	t.Parallel()
	e := &compiler.UnimplementedError{Phase: compiler.PhaseParse}
	if got, want := e.Error(), "the parse stage is not implemented yet"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
