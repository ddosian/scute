// Package cli implements the scute command-line interface.
//
// The package is deliberately separate from cmd/scute so that command
// behaviour, exit codes and help text can be tested in-process without
// spawning a binary. cmd/scute only wires real standard streams and signals
// into [Run].
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/internal/version"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// Exit codes returned by [Run]. They are part of Scute's user-facing contract.
const (
	// ExitOK means the command succeeded.
	ExitOK = 0
	// ExitFailure means compilation failed, the input could not be read, or an
	// internal error occurred.
	ExitFailure = 1
	// ExitUsage means the command line was invalid.
	ExitUsage = 2
)

// Env supplies the process environment to the CLI. Nil streams are replaced
// with empty or discarded equivalents so tests can set only what they need.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Color enables ANSI colors in diagnostics.
	Color bool
	// LookupEnv looks up an environment variable such as PYTHONPATH. Nil
	// defaults to os.LookupEnv.
	LookupEnv func(string) (string, bool)
}

// App executes CLI commands. Use [Run] unless testing internals.
type App struct {
	env    Env
	driver *compiler.Driver
}

// Run executes args (without the program name) and returns the process exit
// code.
func Run(ctx context.Context, env Env, args []string) int {
	a := &App{env: normalize(env), driver: compiler.New()}
	return a.run(ctx, args)
}

func normalize(env Env) Env {
	if env.Stdin == nil {
		env.Stdin = strings.NewReader("")
	}
	if env.Stdout == nil {
		env.Stdout = io.Discard
	}
	if env.Stderr == nil {
		env.Stderr = io.Discard
	}
	if env.LookupEnv == nil {
		env.LookupEnv = os.LookupEnv
	}
	return env
}

// importSearchPaths returns the explicit import roots followed by entries from
// PYTHONPATH. The compiler always searches the entry source's directory first,
// before these roots.
func (a *App) importSearchPaths(explicit []string) []string {
	return resolveImportPaths(explicit, a.env.LookupEnv)
}

// resolveImportPaths appends non-empty PYTHONPATH components after the explicit
// roots. Explicit flags therefore take precedence over PYTHONPATH. Entries are
// cleaned and duplicate roots are dropped in first-seen order, matching the
// compiler's effective search path.
func resolveImportPaths(explicit []string, lookupEnv func(string) (string, bool)) []string {
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	var paths []string
	seen := make(map[string]bool)
	add := func(entry string) {
		if entry == "" {
			return
		}
		clean := filepath.Clean(entry)
		if seen[clean] {
			return
		}
		seen[clean] = true
		paths = append(paths, clean)
	}
	for _, entry := range explicit {
		add(entry)
	}
	if pythonPath, ok := lookupEnv("PYTHONPATH"); ok && pythonPath != "" {
		for _, entry := range strings.Split(pythonPath, string(os.PathListSeparator)) {
			add(entry)
		}
	}
	return paths
}

// librarySearchPaths returns explicit native FFI library roots from
// --library-path flags followed by SCUTE_LIBRARY_PATH path-list entries.
// Explicit flags take precedence; entries are cleaned and deduplicated in
// first-seen order. Missing or non-directory roots are preserved so the
// runtime loader reports them in a catchable ImportError (and so explicit
// roots disable the platform-default search).
func resolveLibraryPaths(explicit []string, lookupEnv func(string) (string, bool)) []string {
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	var paths []string
	seen := make(map[string]bool)
	add := func(entry string) {
		if entry == "" {
			return
		}
		clean := filepath.Clean(entry)
		if seen[clean] {
			return
		}
		seen[clean] = true
		paths = append(paths, clean)
	}
	for _, entry := range explicit {
		add(entry)
	}
	if libraryPath, ok := lookupEnv("SCUTE_LIBRARY_PATH"); ok && libraryPath != "" {
		for _, entry := range strings.Split(libraryPath, string(os.PathListSeparator)) {
			add(entry)
		}
	}
	return paths
}

func (a *App) librarySearchPaths(explicit []string) []string {
	return resolveLibraryPaths(explicit, a.env.LookupEnv)
}

func (a *App) run(ctx context.Context, args []string) int {
	if len(args) == 0 {
		a.printUsage(a.env.Stdout)
		return ExitOK
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		if len(rest) == 0 {
			a.printUsage(a.env.Stdout)
			return ExitOK
		}
		return a.help(rest[0])
	case "version", "--version":
		fmt.Fprint(a.env.Stdout, version.String())
		return ExitOK
	case "check":
		return a.check(ctx, rest)
	case "compile":
		return a.compile(ctx, rest)
	case "build":
		return a.build("build", ctx, rest)
	case "run":
		return a.runProgram(ctx, rest)
	default:
		fmt.Fprintf(a.env.Stderr, "scute: unknown command %q\n\n", cmd)
		a.printUsage(a.env.Stderr)
		return ExitUsage
	}
}

// command describes a subcommand for help output.
type command struct {
	name    string
	summary string
	usage   string
	details string
}

// importPathHelp documents the shared import search-path flags and precedence
// in every command help text.
const importPathHelp = "Import search paths: repeat -I DIR or --import-path DIR (also -I=DIR and\n" +
	"--import-path=DIR) to add directories in order. FILE's directory is searched\n" +
	"first, explicit flags next, then PYTHONPATH entries; empty PYTHONPATH\n" +
	"components are ignored, duplicate roots are cleaned and merged in order,\n" +
	"missing roots are tolerated, and empty directories are rejected."

// libraryPathHelp documents the shared native FFI library-root flags. Library
// roots are only consulted when the compiled program imports an FFI-backed
// native binding module at run time; scute check and builds never open them.
const libraryPathHelp = "Native library roots: repeat --library-path DIR (also\n" +
	"--library-path=DIR), then SCUTE_LIBRARY_PATH path-list entries. Explicit roots\n" +
	"are searched in order and disable the platform-default library search; when\n" +
	"no explicit roots are supplied, the documented platform default roots and\n" +
	"then the plain candidate library name are searched. Libraries are opened at\n" +
	"run time only, never by scute check or by building."

// commands lists subcommands in help order.
var commands = []command{
	{
		name:    "check",
		summary: "check a Python source file",
		usage:   "scute check FILE [-I DIR] [--import-path DIR] [--library-path DIR] [--json]",
		details: "Runs the implemented frontend: source validation, lexical analysis,\n" +
			"parsing and semantic analysis. No artifact is produced. Prints diagnostics\n" +
			"and exits non-zero if the file does not compile. Use \"-\" to read standard\n" +
			"input. With --json, diagnostics are emitted as a versioned JSON envelope on\n" +
			"standard error.\n" + importPathHelp + "\n" + libraryPathHelp,
	},
	{
		name:    "build",
		summary: "build a native executable from Python",
		usage:   "scute build FILE [-o PATH] [--target OS/ARCH] [-I DIR] [--import-path DIR] [--library-path DIR] [--json]",
		details: "Compiles FILE to a native executable. The default output is FILE without\n" +
			"its .py suffix; use -o PATH to choose. --target selects the executable\n" +
			"target (for example linux/amd64 or windows/arm64); the default is the host.\n" +
			"Supported targets: " + targetList() + ". Cross-target builds need clang and\n" +
			"the LLVM lld linkers on PATH. Use \"-\" for standard input (requires -o). The\n" +
			"backend currently supports a subset of Python. With --json, diagnostics are\n" +
			"emitted as a versioned JSON envelope on standard error.\n" + importPathHelp + "\n" + libraryPathHelp,
	},
	{
		name:    "compile",
		summary: "compile a Python source file to a native executable",
		usage:   "scute compile FILE [-o PATH] [--target OS/ARCH] [-I DIR] [--import-path DIR] [--library-path DIR] [--json]",
		details: "Alias for build: compiles FILE to a native executable. The default\n" +
			"output is FILE without its .py suffix; use -o PATH to choose. --target\n" +
			"selects the executable target (for example linux/amd64 or windows/arm64);\n" +
			"the default is the host. Cross-target builds need clang and the LLVM lld\n" +
			"linkers on PATH. With --json, diagnostics are emitted as a versioned JSON\n" +
			"envelope on standard error.\n" + importPathHelp + "\n" + libraryPathHelp,
	},
	{
		name:    "run",
		summary: "compile and execute a Python source file",
		usage:   "scute run FILE [ARG...] [-I DIR] [--import-path DIR] [--library-path DIR] [--json]",
		details: "Builds FILE to a temporary native executable and runs it. The program's\n" +
			"standard streams and exit status pass through. Arguments after FILE are\n" +
			"passed to the program and appear in sys.argv; option parsing stops at FILE\n" +
			"(use -- before FILE when the file name starts with a dash). Unsupported\n" +
			"features fail with an explicit backend diagnostic. With --json, compiler\n" +
			"diagnostics are emitted as a versioned JSON envelope on standard error.\n" + importPathHelp + "\n" + libraryPathHelp,
	},
	{
		name:    "version",
		summary: "print version information",
		usage:   "scute version",
		details: "Prints the Scute version, Git commit, build date and Go toolchain.",
	},
	{
		name:    "help",
		summary: "show help for scute or one command",
		usage:   "scute help [COMMAND]",
		details: "With no argument, prints the command overview.",
	},
}

func lookupCommand(name string) (command, bool) {
	for _, c := range commands {
		if c.name == name {
			return c, true
		}
	}
	return command{}, false
}

func (a *App) printUsage(w io.Writer) {
	fmt.Fprint(w, `Scute is a Python compiler written in Go.

Usage:

  scute <command> [arguments]

Commands:

`)
	for _, c := range commands {
		fmt.Fprintf(w, "  %-9s %s\n", c.name, c.summary)
	}
	fmt.Fprint(w, `
Use "-" as FILE to read from standard input.

Exit status:
  0  success
  1  compilation failed, input could not be read, or an internal error
  2  invalid command-line usage

Scute is under active development. Source validation, lexical analysis,
parsing, semantic analysis and IR lowering exist today, and the native backend
emits LLVM IR compiled with clang. The supported language subset is documented
in docs/LANGUAGE_SUPPORT.md; unsupported features fail explicitly.
`)
}

func (a *App) help(name string) int {
	c, ok := lookupCommand(name)
	if !ok {
		fmt.Fprintf(a.env.Stderr, "scute: no help for unknown command %q\n\n", name)
		a.printUsage(a.env.Stderr)
		return ExitUsage
	}
	fmt.Fprint(a.env.Stdout, commandHelp(c))
	return ExitOK
}

func commandHelp(c command) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Usage: %s\n\n%s\n\n%s\n", c.usage, c.summary, c.details)
	return b.String()
}

// flagOptions holds the command flags parsed by [App.parseFlags].
type flagOptions struct {
	// JSON emits diagnostics as a machine-readable JSON envelope.
	JSON bool
	// SearchPaths lists explicit import directories in command-line order.
	SearchPaths []string
	// LibraryPaths lists explicit native FFI library roots in command-line
	// order.
	LibraryPaths []string
	// Output is the -o/--output path for build and compile.
	Output string
	// Target is the --target specification for build and compile.
	Target string
	// TargetSet reports whether --target was supplied, even if empty.
	TargetSet bool
}

// parseFlags parses the flags accepted by cmd, in any position relative to
// FILE, and reports whether the command is already finished (help shown or
// usage error) along with the exit code to use. The build commands additionally
// accept -o/--output and --target.
func (a *App) parseFlags(cmd string, args []string, allowBuildFlags bool) (rest []string, opts flagOptions, exit int, done bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			rest = append(rest, args[i+1:]...)
			return rest, opts, ExitOK, false
		case arg == "-h" || arg == "--help" || arg == "-help":
			fmt.Fprint(a.env.Stdout, commandHelp(mustCommand(cmd)))
			return nil, opts, ExitOK, true
		case arg == "--json" || arg == "-json":
			opts.JSON = true
		case strings.HasPrefix(arg, "--json=") || strings.HasPrefix(arg, "-json="):
			value := arg[strings.IndexByte(arg, '=')+1:]
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return nil, opts, a.usageFailure(cmd, "invalid value %q for --json", value), true
			}
			opts.JSON = parsed
		case arg == "-I" || arg == "--import-path":
			if i+1 >= len(args) {
				return nil, opts, a.usageFailure(cmd, "%s requires a directory", arg), true
			}
			dir := args[i+1]
			if dir == "" {
				return nil, opts, a.usageFailure(cmd, "%s requires a non-empty directory", arg), true
			}
			if strings.HasPrefix(dir, "-") {
				return nil, opts, a.usageFailure(cmd, "%s requires a directory, got %q", arg, dir), true
			}
			i++
			opts.SearchPaths = append(opts.SearchPaths, dir)
		case strings.HasPrefix(arg, "-I=") || strings.HasPrefix(arg, "--import-path="):
			name, dir, _ := strings.Cut(arg, "=")
			if dir == "" {
				return nil, opts, a.usageFailure(cmd, "%s requires a non-empty directory", name), true
			}
			opts.SearchPaths = append(opts.SearchPaths, dir)
		case arg == "--library-path":
			if i+1 >= len(args) {
				return nil, opts, a.usageFailure(cmd, "%s requires a directory", arg), true
			}
			dir := args[i+1]
			if dir == "" {
				return nil, opts, a.usageFailure(cmd, "%s requires a non-empty directory", arg), true
			}
			if strings.HasPrefix(dir, "-") {
				return nil, opts, a.usageFailure(cmd, "%s requires a directory, got %q", arg, dir), true
			}
			i++
			opts.LibraryPaths = append(opts.LibraryPaths, dir)
		case strings.HasPrefix(arg, "--library-path="):
			name, dir, _ := strings.Cut(arg, "=")
			if dir == "" {
				return nil, opts, a.usageFailure(cmd, "%s requires a non-empty directory", name), true
			}
			opts.LibraryPaths = append(opts.LibraryPaths, dir)
		case allowBuildFlags && (arg == "-o" || arg == "--output"):
			if i+1 >= len(args) {
				return nil, opts, a.usageFailure(cmd, "%s requires a path", arg), true
			}
			i++
			opts.Output = args[i]
		case allowBuildFlags && strings.HasPrefix(arg, "-o="):
			opts.Output = strings.TrimPrefix(arg, "-o=")
		case allowBuildFlags && strings.HasPrefix(arg, "--output="):
			opts.Output = strings.TrimPrefix(arg, "--output=")
		case allowBuildFlags && arg == "--target":
			if i+1 >= len(args) {
				return nil, opts, a.usageFailure(cmd, "%s requires a target", arg), true
			}
			i++
			opts.TargetSet = true
			opts.Target = args[i]
		case allowBuildFlags && strings.HasPrefix(arg, "--target="):
			opts.TargetSet = true
			opts.Target = strings.TrimPrefix(arg, "--target=")
		case arg == "-":
			rest = append(rest, arg)
		case strings.HasPrefix(arg, "-"):
			return nil, opts, a.usageFailure(cmd, "unknown flag %s", arg), true
		default:
			rest = append(rest, arg)
		}
	}
	return rest, opts, ExitOK, false
}

// parseRunFlags parses run options up to the FILE argument. Everything after
// FILE is passed through verbatim as program arguments, even when it looks
// like a scute flag.
func (a *App) parseRunFlags(args []string) (file string, programArgs []string, opts flagOptions, exit int, done bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			rest := args[i+1:]
			if len(rest) > 0 {
				return rest[0], rest[1:], opts, ExitOK, false
			}
			return "", nil, opts, ExitOK, false
		case arg == "-h" || arg == "--help" || arg == "-help":
			fmt.Fprint(a.env.Stdout, commandHelp(mustCommand("run")))
			return "", nil, opts, ExitOK, true
		case arg == "--json" || arg == "-json":
			opts.JSON = true
		case strings.HasPrefix(arg, "--json=") || strings.HasPrefix(arg, "-json="):
			value := arg[strings.IndexByte(arg, '=')+1:]
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				return "", nil, opts, a.usageFailure("run", "invalid value %q for --json", value), true
			}
			opts.JSON = parsed
		case arg == "-I" || arg == "--import-path":
			if i+1 >= len(args) {
				return "", nil, opts, a.usageFailure("run", "%s requires a directory", arg), true
			}
			dir := args[i+1]
			if dir == "" {
				return "", nil, opts, a.usageFailure("run", "%s requires a non-empty directory", arg), true
			}
			if strings.HasPrefix(dir, "-") {
				return "", nil, opts, a.usageFailure("run", "%s requires a directory, got %q", arg, dir), true
			}
			i++
			opts.SearchPaths = append(opts.SearchPaths, dir)
		case strings.HasPrefix(arg, "-I=") || strings.HasPrefix(arg, "--import-path="):
			name, dir, _ := strings.Cut(arg, "=")
			if dir == "" {
				return "", nil, opts, a.usageFailure("run", "%s requires a non-empty directory", name), true
			}
			opts.SearchPaths = append(opts.SearchPaths, dir)
		case arg == "--library-path":
			if i+1 >= len(args) {
				return "", nil, opts, a.usageFailure("run", "%s requires a directory", arg), true
			}
			dir := args[i+1]
			if dir == "" {
				return "", nil, opts, a.usageFailure("run", "%s requires a non-empty directory", arg), true
			}
			if strings.HasPrefix(dir, "-") {
				return "", nil, opts, a.usageFailure("run", "%s requires a directory, got %q", arg, dir), true
			}
			i++
			opts.LibraryPaths = append(opts.LibraryPaths, dir)
		case strings.HasPrefix(arg, "--library-path="):
			name, dir, _ := strings.Cut(arg, "=")
			if dir == "" {
				return "", nil, opts, a.usageFailure("run", "%s requires a non-empty directory", name), true
			}
			opts.LibraryPaths = append(opts.LibraryPaths, dir)
		case arg == "-":
			return "-", args[i+1:], opts, ExitOK, false
		case strings.HasPrefix(arg, "-"):
			return "", nil, opts, a.usageFailure("run", "unknown flag %s", arg), true
		default:
			return arg, args[i+1:], opts, ExitOK, false
		}
	}
	return "", nil, opts, ExitOK, false
}

// usageFailure reports a command-line usage error with the command's usage
// line and returns the usage exit code.
func (a *App) usageFailure(cmd, format string, args ...any) int {
	fmt.Fprintf(a.env.Stderr, "scute: %s: ", cmd)
	fmt.Fprintf(a.env.Stderr, format, args...)
	fmt.Fprintln(a.env.Stderr)
	fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
	return ExitUsage
}

func commandUsage(name string) string {
	if c, ok := lookupCommand(name); ok {
		return c.usage
	}
	return "scute " + name
}

func targetList() string {
	targets := compiler.SupportedTargets()
	names := make([]string, len(targets))
	for i, target := range targets {
		names[i] = target.String()
	}
	return strings.Join(names, ", ")
}

// mustCommand returns the command with the given name. It panics only if a
// caller passes an unregistered command name, which is a programming error.
func mustCommand(name string) command {
	c, ok := lookupCommand(name)
	if !ok {
		panic("cli: unknown command " + name)
	}
	return c
}

// loadSingle resolves the single FILE argument of cmd and reads it.
func (a *App) loadSingle(cmd string, args []string) (*source.File, flagOptions, int, bool) {
	rest, opts, exit, done := a.parseFlags(cmd, args, false)
	if done {
		return nil, opts, exit, false
	}
	switch len(rest) {
	case 1:
		// continue below
	case 0:
		fmt.Fprintf(a.env.Stderr, "scute: %s: missing FILE\n", cmd)
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return nil, opts, ExitUsage, false
	default:
		fmt.Fprintf(a.env.Stderr, "scute: %s: expected one FILE, got %d arguments\n", cmd, len(rest))
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return nil, opts, ExitUsage, false
	}

	file, err := readSource(rest[0], a.env.Stdin)
	if err != nil {
		fmt.Fprintf(a.env.Stderr, "scute: %s: %v\n", cmd, err)
		return nil, opts, ExitFailure, false
	}
	return file, opts, ExitOK, true
}

// readInput reads raw bytes from path, or standard input when path is "-".
func readInput(path string, stdin io.Reader) (string, []byte, error) {
	if path == "-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", nil, fmt.Errorf("cannot read standard input: %w", err)
		}
		return "<stdin>", data, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	return path, data, nil
}

// readSource loads path, or standard input when path is "-".
func readSource(path string, stdin io.Reader) (*source.File, error) {
	if path == "-" {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("cannot read standard input: %w", err)
		}
		return source.FromBytes("<stdin>", data), nil
	}
	return source.Load(path)
}

// render writes diagnostics for file to stderr, either as human-readable
// output or as the JSON envelope when jsonOut is set. JSON output is always
// written, including for an empty diagnostic list, so consumers see a complete
// result for successful runs. Human output is silent when there is nothing to
// report. Imported-module diagnostics carry their own filename, so each
// diagnostic is rendered against its own source text; the entry file is the
// fallback when the diagnostic has none.
func (a *App) render(file *source.File, ds []diagnostics.Diagnostic, jsonOut bool) {
	filename := ""
	if file != nil {
		filename = file.Name()
	}
	if jsonOut {
		// A write error on stderr cannot be reported more usefully; the exit
		// code already signals failure.
		_ = diagnostics.RenderJSON(a.env.Stderr, ds, diagnostics.JSONOptions{Filename: filename})
		return
	}
	if len(ds) == 0 {
		return
	}
	opts := diagnostics.RenderOptions{Filename: filename, Color: a.env.Color}
	for i, d := range ds {
		if i > 0 {
			fmt.Fprintln(a.env.Stderr)
		}
		src := file.Text()
		if name := d.Filename; name != "" && name != file.Name() {
			if data, err := os.ReadFile(name); err == nil {
				src = data
			}
		}
		// A write error on stderr cannot be reported more usefully; the exit
		// code already signals failure.
		_ = diagnostics.Render(a.env.Stderr, src, []diagnostics.Diagnostic{d}, opts)
	}
}

// finish converts the outcome of a driver call into an exit code, reporting
// operational errors and missing stages.
func (a *App) finish(cmd string, res compiler.Result, err error) int {
	if res.HasErrors() {
		// Diagnostics were already rendered by the caller.
		return ExitFailure
	}
	if err == nil {
		return ExitOK
	}
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		fmt.Fprintf(a.env.Stderr, "scute: %s: interrupted\n", cmd)
	case compiler.IsUnimplemented(err), compiler.IsUnsupported(err):
		fmt.Fprintf(a.env.Stderr, "scute: %s: %v\n", cmd, err)

	default:
		fmt.Fprintf(a.env.Stderr, "scute: %s: internal error: %v\n", cmd, err)
	}
	return ExitFailure
}
