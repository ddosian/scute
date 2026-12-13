package compiler_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/pkg/diagnostics"
)

func TestCheckValidSourceReportsMissingStage(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	res, err := d.Check(context.Background(), compiler.Options{
		Filename: "ok.py",
		Source:   []byte("print('hello')\n"),
	})
	if err == nil {
		t.Fatal("Check returned nil error for an unimplemented frontend")
	}
	if !compiler.IsUnimplemented(err) {
		t.Fatalf("error %v is not an UnimplementedError", err)
	}
	var u *compiler.UnimplementedError
	if !errors.As(err, &u) {
		t.Fatalf("errors.As failed for %v", err)
	}
	if u.Phase != compiler.PhaseParse {
		t.Errorf("Phase = %q, want %q", u.Phase, compiler.PhaseParse)
	}
	if !strings.Contains(err.Error(), "Phase 2") {
		t.Errorf("error %q does not name the roadmap milestone", err)
	}
	if res.File == nil {
		t.Error("Result.File is nil")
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

func TestCompileAndRunAreHonest(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	opts := compiler.Options{Filename: "ok.py", Source: []byte("x = 1\n")}

	res, err := d.Compile(context.Background(), opts)
	if !compiler.IsUnimplemented(err) {
		t.Errorf("Compile error = %v, want UnimplementedError", err)
	}
	if res.Artifact != nil {
		t.Errorf("Compile produced an artifact for an unimplemented backend: %q", res.Artifact)
	}

	var stdout, stderr strings.Builder
	res, err = d.Run(context.Background(), opts, &stdout, &stderr)
	if !compiler.IsUnimplemented(err) {
		t.Errorf("Run error = %v, want UnimplementedError", err)
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("Run wrote output without a runtime: %q, %q", stdout.String(), stderr.String())
	}
}

func TestCompileDoesNotRunWithoutRuntime(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	_, err := d.Compile(context.Background(), compiler.Options{
		Filename: "ok.py",
		Source:   []byte("print('hi')\n"),
	})
	if !compiler.IsUnimplemented(err) {
		t.Fatalf("Compile = %v, want unimplemented error", err)
	}
	if compiler.IsUnimplemented(errors.New("different error")) {
		t.Error("IsUnimplemented matched a plain error")
	}
}

func TestUnimplementedErrorMessage(t *testing.T) {
	t.Parallel()
	e := &compiler.UnimplementedError{Phase: compiler.PhaseParse}
	if got, want := e.Error(), "the parse stage is not implemented yet"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
