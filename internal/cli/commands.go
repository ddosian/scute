package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ddosian/scute/internal/compiler"
)

// check runs the frontend without producing an executable.
func (a *App) check(ctx context.Context, args []string) int {
	file, opts, exit, ok := a.loadSingle("check", args)
	if !ok {
		return exit
	}

	res, err := a.driver.Check(ctx, compiler.Options{Filename: file.Name(), Source: file.Text()})
	a.render(file, res.Diagnostics, opts.JSON)
	return a.finish("check", res, err)
}

// compile builds a native executable.
func (a *App) compile(ctx context.Context, args []string) int {
	return a.build("compile", ctx, args)
}

// build builds a native executable.
func (a *App) build(cmd string, ctx context.Context, args []string) int {
	var output string
	var targetSpec string
	targetSet := false
	var files []string
	jsonOut := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(a.env.Stdout, commandHelp(mustCommand(cmd)))
			return ExitOK
		case arg == "--json":
			jsonOut = true
		case strings.HasPrefix(arg, "--json="):
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, "--json="))
			if err != nil {
				fmt.Fprintf(a.env.Stderr, "scute: %s: invalid value %q for --json\n", cmd, strings.TrimPrefix(arg, "--json="))
				fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
				return ExitUsage
			}
			jsonOut = value
		case arg == "-o" || arg == "--output":
			if i+1 >= len(args) {
				fmt.Fprintf(a.env.Stderr, "scute: %s: %s requires a path\n", cmd, arg)
				fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
				return ExitUsage
			}
			i++
			output = args[i]
		case strings.HasPrefix(arg, "-o="):
			output = strings.TrimPrefix(arg, "-o=")
		case strings.HasPrefix(arg, "--output="):
			output = strings.TrimPrefix(arg, "--output=")
		case arg == "--target":
			if i+1 >= len(args) {
				fmt.Fprintf(a.env.Stderr, "scute: %s: %s requires a target\n", cmd, arg)
				fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
				return ExitUsage
			}
			i++
			targetSet = true
			targetSpec = args[i]
		case strings.HasPrefix(arg, "--target="):
			targetSet = true
			targetSpec = strings.TrimPrefix(arg, "--target=")
		case arg == "-":
			files = append(files, arg)
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(a.env.Stderr, "scute: %s: unknown flag %s\n", cmd, arg)
			fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
			return ExitUsage
		default:
			files = append(files, arg)
		}
	}
	if len(files) != 1 {
		if len(files) == 0 {
			fmt.Fprintf(a.env.Stderr, "scute: %s: missing FILE\n", cmd)
		} else {
			fmt.Fprintf(a.env.Stderr, "scute: %s: expected one FILE, got %d arguments\n", cmd, len(files))
		}
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return ExitUsage
	}

	name, data, err := readInput(files[0], a.env.Stdin)
	if err != nil {
		fmt.Fprintf(a.env.Stderr, "scute: %s: %v\n", cmd, err)
		return ExitFailure
	}
	if targetSet && targetSpec == "" {
		fmt.Fprintf(a.env.Stderr, "scute: %s: --target requires a non-empty target\n", cmd)
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return ExitUsage
	}
	target, err := compiler.ParseTarget(targetSpec)
	if err != nil {
		fmt.Fprintf(a.env.Stderr, "scute: %s: %v\n", cmd, err)
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
		return ExitUsage
	}
	if output == "" {
		if name == "<stdin>" {
			fmt.Fprintf(a.env.Stderr, "scute: %s: -o is required when reading standard input\n", cmd)
			fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage(cmd))
			return ExitUsage
		}
		output = defaultOutputPath(name, target.GOOS)
	}
	res, err := a.driver.Build(ctx, compiler.Options{Filename: name, Source: data, Target: target.String()}, output)
	if res.File != nil {
		a.render(res.File, res.Diagnostics, jsonOut)
	}
	return a.finish(cmd, res, err)
}

// runProgram builds and executes the unit.
func (a *App) runProgram(ctx context.Context, args []string) int {
	rest, opts, exit, done := a.parseFlags("run", args)
	if done {
		return exit
	}
	if len(rest) != 1 {
		if len(rest) == 0 {
			fmt.Fprintln(a.env.Stderr, "scute: run: missing FILE")
		} else {
			fmt.Fprintf(a.env.Stderr, "scute: run: expected one FILE, got %d arguments\n", len(rest))
		}
		fmt.Fprintf(a.env.Stderr, "usage: %s\n", commandUsage("run"))
		return ExitUsage
	}
	name, data, err := readInput(rest[0], a.env.Stdin)
	if err != nil {
		fmt.Fprintf(a.env.Stderr, "scute: run: %v\n", err)
		return ExitFailure
	}

	res, err := a.driver.Run(ctx, compiler.Options{Filename: name, Source: data}, a.env.Stdin, a.env.Stdout, a.env.Stderr)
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
