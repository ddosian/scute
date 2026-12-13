// Package compiler drives the Scute compilation pipeline.
//
// The pipeline is:
//
//	source -> lexer -> parser -> AST -> semantic analysis -> IR -> optimizer
//	       -> code generator -> artifact
//
// [Driver] owns that sequence. At the current stage of the project only source
// loading and encoding validation are implemented; the frontend stages are
// services that the driver will call as they land. Keeping the driver small and
// explicit makes the order of stages reviewable in one place.
package compiler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Phase identifies a pipeline stage. It is used in "not implemented" errors so
// users and tests can tell how far compilation got.
type Phase string

// Pipeline phases, in execution order.
const (
	PhaseSource   Phase = "source"
	PhaseLex      Phase = "lex"
	PhaseParse    Phase = "parse"
	PhaseSemantic Phase = "semantic analysis"
	PhaseLower    Phase = "IR lowering"
	PhaseOptimize Phase = "optimization"
	PhaseCodegen  Phase = "code generation"
)

// Options configures one compilation unit.
type Options struct {
	// Filename is the display name used in diagnostics. It should be the path
	// the user typed, or "<stdin>" for standard input.
	Filename string
	// Source is the Python source text. The driver copies it.
	Source []byte
}

// Result carries everything the driver produced.
//
// Diagnostics contains user-facing errors and warnings; it is reported even
// when compilation fails. The returned error from a Driver method means an
// operational or internal failure and is never used for a diagnostic that has
// already been recorded in Diagnostics.
type Result struct {
	// File is the loaded source, useful for rendering diagnostics.
	File *source.File
	// Diagnostics lists source-order diagnostics for the unit.
	Diagnostics []diagnostics.Diagnostic
	// Artifact holds backend output once code generation exists.
	Artifact []byte
}

// HasErrors reports whether the result contains an error diagnostic.
func (r *Result) HasErrors() bool { return diagnostics.HasErrors(r.Diagnostics) }

// UnimplementedError reports a pipeline stage that has not been built yet.
//
// It is returned instead of silently accepting input the compiler cannot
// handle, which keeps Scute's status honest.
type UnimplementedError struct {
	// Phase is the first stage that is missing.
	Phase Phase
	// Milestone names the ROADMAP.md milestone that will provide it.
	Milestone string
}

// Error implements the error interface.
func (e *UnimplementedError) Error() string {
	if e.Milestone == "" {
		return fmt.Sprintf("the %s stage is not implemented yet", e.Phase)
	}
	return fmt.Sprintf("the %s stage is not implemented yet (%s)", e.Phase, e.Milestone)
}

// IsUnimplemented reports whether err is an [*UnimplementedError].
func IsUnimplemented(err error) bool {
	var u *UnimplementedError
	return errors.As(err, &u)
}

// Driver executes compiler stages. It holds no per-unit state and is safe to
// reuse across units; each call works on its own source.File.
type Driver struct{}

// New returns a Driver.
func New() *Driver { return &Driver{} }

// Check runs the frontend (lexing, parsing, semantic analysis) and reports
// diagnostics. It produces no artifact.
func (d *Driver) Check(ctx context.Context, opts Options) (Result, error) {
	res, err := d.frontend(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	return res, missingStage()
}

// Compile runs the full pipeline and returns an artifact.
func (d *Driver) Compile(ctx context.Context, opts Options) (Result, error) {
	res, err := d.frontend(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	return res, missingStage()
}

// Run compiles the unit and executes it, writing program output to stdout and
// program errors to stderr.
func (d *Driver) Run(ctx context.Context, opts Options, stdout, stderr io.Writer) (Result, error) {
	res, err := d.frontend(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	return res, missingStage()
}

// frontend runs every implemented frontend stage in order and accumulates its
// diagnostics. It stops before the first stage that reports an error so later
// stages never have to reason about malformed input.
func (d *Driver) frontend(ctx context.Context, opts Options) (Result, error) {
	res, err := d.prepare(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}

	lexed := lexer.Lex(res.File)
	res.Diagnostics = append(res.Diagnostics, lexed.Diagnostics...)
	diagnostics.Sort(res.Diagnostics)
	return res, nil
}

// prepare loads and validates the source. It performs the work every driver
// method shares and is the only place that constructs the unit's source.File.
func (d *Driver) prepare(ctx context.Context, opts Options) (Result, error) {
	if strings.TrimSpace(opts.Filename) == "" {
		return Result{}, errors.New("compiler: Options.Filename is required")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	file := source.FromBytes(opts.Filename, opts.Source)

	// Source validation bounds its own output: arbitrary binary input has a
	// diagnostic-worthy byte at every offset.
	res := Result{File: file, Diagnostics: file.ValidateLimit(diagnostics.DefaultLimit)}
	return res, nil
}

// missingStage returns the error for the first pipeline stage that is not
// implemented yet.
func missingStage() error {
	return &UnimplementedError{
		Phase:     PhaseParse,
		Milestone: "ROADMAP.md Phase 2 - Parsing",
	}
}
