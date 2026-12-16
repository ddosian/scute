package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ddosian/scute/internal/compiler"
)

// check runs the frontend without producing an executable.
func (a *App) check(ctx context.Context, args []string) int {
	file, opts, exit, ok := a.loadSingle("check", args)
	if !ok {
		return exit
	}

	res, err := a.driver.Check(ctx, compiler.Options{
		Filename:     file.Name(),
		Source:       file.Text(),
		SearchPaths:  a.importSearchPaths(opts.SearchPaths),
		LibraryPaths: a.librarySearchPaths(opts.LibraryPaths),
	})
	a.render(file, res.Diagnostics, opts.JSON)
	return a.finish("check", res, err)
}

// compile builds a native executable.
func (a *App) compile(ctx context.Context, args []string) int {
	return a.build("compile", ctx, args)
}

// build builds a native executable.
func (a *App) build(cmd string, ctx context.Context, args []string) int {
	rest, opts, exit, done := a.parseFlags(cmd, args, true)
	if done {
		return exit
	}
	if len(rest) != 1 {
		if len(rest) == 0 {
			fmt.Fprintf(a.env.Stderr, "scute: %s: missing FILE\n", cmd)
		} else {
			fmt.Fprintf(a.env.Stderr, "scute: %s: expected one FILE, got %d arguments\n", cmd, len(rest))
		}
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return ExitUsage
	}

	name, data, err := readInput(rest[0], a.env.Stdin)
	if err != nil {
		fmt.Fprintf(a.env.Stderr, "scute: %s: %v\n", cmd, err)
		return ExitFailure
	}
	if opts.TargetSet && opts.Target == "" {
		fmt.Fprintf(a.env.Stderr, "scute: %s: --target requires a non-empty target\n", cmd)
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return ExitUsage
	}
	target, err := compiler.ParseTarget(opts.Target)
	if err != nil {
		fmt.Fprintf(a.env.Stderr, "scute: %s: %v\n", cmd, err)
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return ExitUsage
	}
	output := opts.Output
	if output == "" {
		if name == "<stdin>" {
			fmt.Fprintf(a.env.Stderr, "scute: %s: -o is required when reading standard input\n", cmd)
			fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
			return ExitUsage
		}
		output = defaultOutputPath(name, target.GOOS)
	}
	searchPaths := a.importSearchPaths(opts.SearchPaths)
	res, err := a.driver.Build(ctx, compiler.Options{
		Filename:     name,
		Source:       data,
		SearchPaths:  searchPaths,
		LibraryPaths: a.librarySearchPaths(opts.LibraryPaths),
		Target:       target.String(),
	}, output)
	if res.File != nil {
		a.render(res.File, res.Diagnostics, opts.JSON)
	}
	return a.finish(cmd, res, err)
}

// runProgram builds and executes the unit.
func (a *App) runProgram(ctx context.Context, args []string) int {
	file, programArgs, opts, exit, done := a.parseRunFlags(args)
	if done {
		return exit
	}
	if file == "" {
		fmt.Fprintln(a.env.Stderr, "scute: run: missing FILE")
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage("run"))
		return ExitUsage
	}
	name, data, err := readInput(file, a.env.Stdin)
	if err != nil {
		fmt.Fprintf(a.env.Stderr, "scute: run: %v\n", err)
		return ExitFailure
	}

	searchPaths := a.importSearchPaths(opts.SearchPaths)
	res, err := a.driver.Run(ctx, compiler.Options{
		Filename:     name,
		Source:       data,
		SearchPaths:  searchPaths,
		LibraryPaths: a.librarySearchPaths(opts.LibraryPaths),
		ProgramArgs:  programArgs,
	}, a.env.Stdin, a.env.Stdout, a.env.Stderr)
	if res.File != nil {
		a.render(res.File, res.Diagnostics, opts.JSON)
	}
	if code := a.finish("run", res, err); code != 0 {
		return code
	}
	return res.ExitStatus
}

func defaultOutputPath(source, targetOS string) string {
	base := strings.TrimSuffix(source, ".py")
	if base == "" || base == source {
		base = source + ".out"
	}
	if filepath.Base(base) == "." || filepath.Base(base) == string(filepath.Separator) {
		base = "a.out"
	}
	if targetOS == "windows" && !strings.HasSuffix(strings.ToLower(base), ".exe") {
		base += ".exe"
	}
	return base
}
