// Package compiler drives the Scute compilation pipeline.
//
// The pipeline is:
//
//	source -> lexer -> parser -> AST -> semantic analysis -> IR -> optimizer
//	       -> code generator -> artifact
//
// [Driver] owns that sequence. Source loading, encoding validation, lexical
// analysis and parsing are implemented; later stages are services the driver
// calls as they land. Keeping the driver small and explicit makes the order of
// stages reviewable in one place.
package compiler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/ddosian/scute/internal/ast"
	"github.com/ddosian/scute/internal/ir"
	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/native"
	"github.com/ddosian/scute/internal/optimizer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/semantic"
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
	// DisableOptimization turns off the IR optimisation pipeline. Optimisation
	// is enabled by default; this flag exists for differential tests and for
	// inspecting unoptimised IR.
	DisableOptimization bool
	// DisableImportResolution lowers only the entry module and leaves import
	// statements as IR operations instead of loading local modules and
	// packages. Built-in module validation is skipped too. This is for
	// single-module acceptance scans such as the standard-library lowering
	// corpus.
	DisableImportResolution bool
	// OptimizerTrace, when non-nil, receives the optimiser's deterministic
	// per-pass trace during Compile, Build and Run. It is off by default and
	// unused when DisableOptimization is set.
	OptimizerTrace io.Writer
	// SearchPaths lists additional directories searched for imported local
	// modules after the main source file's directory, in order. The CLI sets
	// it from -I/--import-path and PYTHONPATH. The same cleaned, deduplicated
	// sequence is exposed to the compiled program as sys.path; mutating
	// sys.path at run time never changes compile-time resolution.
	SearchPaths []string
	// LibraryPaths lists explicit shared-library roots for native FFI binding
	// modules, in precedence order. The CLI sets it from --library-path and
	// SCUTE_LIBRARY_PATH. Roots are cleaned and deduplicated; non-empty roots
	// disable the runtime platform-default search so missing-library failures
	// can be forced deterministically. Libraries are opened only when the
	// compiled program imports an FFI-backed module at run time.
	LibraryPaths []string
	// Target selects the native executable target as GOOS/GOARCH for Build and
	// Run. Empty selects the host target.
	Target string
	// ProgramArgs are passed to the compiled program by Run as its command-line
	// arguments after the executable path.
	ProgramArgs []string
	// WorkingDir, when non-empty, runs the compiled program with that working
	// directory. Build ignores it.
	WorkingDir string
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
	// AST is the parsed module, or nil when parsing did not run or failed at
	// the source or lexical stage.
	AST *ast.Module
	// Semantic is the symbol table and semantic metadata, or nil when semantic
	// analysis did not run or reported errors.
	Semantic *semantic.Info
	// Diagnostics lists source-order diagnostics for the unit.
	Diagnostics []diagnostics.Diagnostic
	// IR is the lowered and verified program. Unless Options.DisableOptimization
	// is set it has also passed the deterministic optimiser pipeline.
	IR *ir.Program
	// ExitStatus is the program's exit status after Run; zero otherwise.
	ExitStatus int
	// OutputPath is the native executable written by Build.
	OutputPath string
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

// IsUnsupported reports whether err is an explicit native-backend feature gap.
func IsUnsupported(err error) bool {
	var unsupported *native.UnsupportedError
	return errors.As(err, &unsupported)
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

// Check runs the implemented frontend stages (source validation, lexing,
// parsing and semantic analysis) and reports their diagnostics. It produces no
// artifact.
func (d *Driver) Check(ctx context.Context, opts Options) (Result, error) {
	res, err := d.frontend(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	return res, nil
}

// Compile runs the frontend and lowering stages and returns verified IR.
// Producing an executable is Build's job.
func (d *Driver) Compile(ctx context.Context, opts Options) (Result, error) {
	res, err := d.frontend(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	if opts.DisableImportResolution {
		if err := d.lowerSingle(ctx, opts, &res); err != nil {
			return res, err
		}
		return res, nil
	}
	units, nativeBindings, nativeModules, importDiags, err := d.loadModuleGraph(ctx, opts, res)
	res.Diagnostics = append(res.Diagnostics, importDiags...)
	diagnostics.Sort(res.Diagnostics)
	if err != nil || res.HasErrors() {
		return res, err
	}
	if err := d.lower(ctx, opts, &res, moduleSources(units), nativeBindings); err != nil {
		return res, err
	}
	res.IR.NativeModules = nativeModules
	return res, nil
}

// Build compiles the unit to a native executable at output.
func (d *Driver) Build(ctx context.Context, opts Options, output string) (Result, error) {
	target, err := native.ParseTarget(opts.Target)
	if err != nil {
		return Result{}, err
	}
	res, err := d.Compile(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	artifact, err := native.Compile(ctx, res.IR, native.Options{Output: output, Target: target.String()})
	if err != nil {
		return res, err
	}
	res.OutputPath = artifact.Path
	return res, nil
}

// Run builds the unit to a temporary executable and runs it, forwarding
// standard streams and the program's exit status. Run only executes the host
// target.
func (d *Driver) Run(ctx context.Context, opts Options, stdin io.Reader, stdout, stderr io.Writer) (Result, error) {
	target, err := native.ParseTarget(opts.Target)
	if err != nil {
		return Result{}, err
	}
	host := native.HostTarget()
	if target != host {
		return Result{}, fmt.Errorf("compiler: cannot run %s target on %s host", target, host)
	}
	res, err := d.Compile(ctx, opts)
	if err != nil || res.HasErrors() {
		return res, err
	}
	artifact, err := native.Compile(ctx, res.IR, native.Options{Target: target.String()})
	if err != nil {
		return res, err
	}
	if artifact.TempDir != "" {
		defer os.RemoveAll(artifact.TempDir)
	}
	cmd := exec.CommandContext(ctx, artifact.Path, opts.ProgramArgs...)
	if opts.WorkingDir != "" {
		cmd.Dir = opts.WorkingDir
	}
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	runErr := cmd.Run()
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return res, runErr
		}
		res.ExitStatus = exitErr.ExitCode()
		return res, nil
	}
	res.ExitStatus = 0
	return res, nil
}

// lower lowers the frontend result to IR, optimises it and verifies the result.
func (d *Driver) lower(ctx context.Context, opts Options, res *Result, modules []moduleSource, nativeBindings []string) error {
	program, err := lowerProgramModules(modules)
	if err != nil {
		return err
	}
	program.NativeBindings = nativeBindings
	return d.finishLowering(ctx, opts, res, program)
}

// lowerSingle lowers only the entry module without resolving imports.
func (d *Driver) lowerSingle(ctx context.Context, opts Options, res *Result) error {
	program, err := lowerProgram(res.File, res.AST, res.Semantic)
	if err != nil {
		return fmt.Errorf("internal compiler error: %w", err)
	}
	return d.finishLowering(ctx, opts, res, program)
}

func (d *Driver) finishLowering(ctx context.Context, opts Options, res *Result, program *ir.Program) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Record the effective search path (entry directory first, then
	// Options.SearchPaths, cleaned and deduplicated) so the backend can expose
	// the exact module-resolution order as runtime sys.path.
	program.SearchPaths = moduleSearchPath(opts)
	program.LibraryPaths = librarySearchPaths(opts)
	if err := ir.Verify(program); err != nil {
		return fmt.Errorf("internal compiler error: generated IR failed verification: %w", err)
	}
	if !opts.DisableOptimization {
		if err := optimizer.OptimizeWithTrace(program, opts.OptimizerTrace); err != nil {
			return fmt.Errorf("internal compiler error: IR optimisation failed: %w", err)
		}
	}
	res.IR = program
	return nil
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
	if res.HasErrors() {
		return res, nil
	}

	parsed := parser.Parse(res.File, lexed.Tokens)
	res.AST = parsed.Module
	res.Diagnostics = append(res.Diagnostics, parsed.Diagnostics...)
	diagnostics.Sort(res.Diagnostics)
	if res.HasErrors() {
		return res, nil
	}

	analyzed := semantic.Analyze(res.File, res.AST)
	res.Semantic = analyzed.Info
	res.Diagnostics = append(res.Diagnostics, analyzed.Diagnostics...)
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
