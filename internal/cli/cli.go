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
	"flag"
	"fmt"
	"io"
	"os"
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
	return env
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

// commands lists subcommands in help order.
var commands = []command{
	{
		name:    "check",
		summary: "check a Python source file",
		usage:   "scute check FILE [--json]",
		details: "Runs the implemented frontend: source validation, lexical analysis,\n" +
			"parsing and semantic analysis. No artifact is produced. Prints diagnostics\n" +
			"and exits non-zero if the file does not compile. Use \"-\" to read standard\n" +
			"input. With --json, diagnostics are emitted as a versioned JSON envelope on\n" +
			"standard error.",
	},
	{
		name:    "build",
		summary: "build a native executable from Python",
		usage:   "scute build FILE [-o PATH] [--target OS/ARCH] [--json]",
		details: "Compiles FILE to a native executable. The default output is FILE without\n" +
			"its .py suffix; use -o PATH to choose. --target selects the executable\n" +
			"target (for example linux/amd64 or windows/arm64); the default is the host.\n" +
			"Supported targets: " + targetList() + ". Cross-target builds need clang and\n" +
			"the LLVM lld linkers on PATH. Use \"-\" for standard input (requires -o). The\n" +
			"backend currently supports a subset of Python. With --json, diagnostics are\n" +
			"emitted as a versioned JSON envelope on standard error.",
	},
	{
		name:    "compile",
		summary: "compile a Python source file to a native executable",
		usage:   "scute compile FILE [-o PATH] [--target OS/ARCH] [--json]",
		details: "Alias for build: compiles FILE to a native executable. The default\n" +
			"output is FILE without its .py suffix; use -o PATH to choose. --target\n" +
			"selects the executable target (for example linux/amd64 or windows/arm64);\n" +
			"the default is the host. Cross-target builds need clang and the LLVM lld\n" +
			"linkers on PATH. With --json, diagnostics are emitted as a versioned JSON\n" +
			"envelope on standard error.",
	},
	{
		name:    "run",
		summary: "compile and execute a Python source file",
		usage:   "scute run FILE [--json]",
		details: "Builds FILE to a temporary native executable and runs it. The program's\n" +
			"standard streams and exit status pass through. Unsupported features fail\n" +
			"with an explicit backend diagnostic. With --json, compiler diagnostics are\n" +
			"emitted as a versioned JSON envelope on standard error.",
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

// flagOptions holds the common command flags parsed by [App.parseFlags].
type flagOptions struct {
	// JSON emits diagnostics as a machine-readable JSON envelope.
	JSON bool
}

// parseFlags parses the flags accepted by cmd and reports whether the command
// is already finished (help shown or usage error) along with the exit code to
// use.
func (a *App) parseFlags(cmd string, args []string) (rest []string, opts flagOptions, exit int, done bool) {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.BoolVar(&opts.JSON, "json", false, "emit diagnostics as JSON")
	if err := fs.Parse(reorderFlags(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(a.env.Stdout, commandHelp(mustCommand(cmd)))
			return nil, flagOptions{}, ExitOK, true
		}
		fmt.Fprintf(a.env.Stderr, "scute: %s: %v\n", cmd, err)
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return nil, flagOptions{}, ExitUsage, true
	}
	return fs.Args(), opts, ExitOK, false
}

// reorderFlags moves boolean flags before positional arguments so commands
// accept flags on either side of FILE, matching the hand-written build parser.
// The commands that use it have only boolean flags; "--" ends flag parsing.
func reorderFlags(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
		} else {
			positional = append(positional, arg)
		}
	}
	return append(flags, positional...)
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
	rest, opts, exit, done := a.parseFlags(cmd, args)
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
