package cli

import (
	"context"

	"github.com/ddosian/scute/internal/compiler"
)

// check runs the frontend without producing an artifact.
func (a *App) check(ctx context.Context, args []string) int {
	file, exit, ok := a.loadSingle("check", args)
	if !ok {
		return exit
	}

	res, err := a.driver.Check(ctx, compiler.Options{Filename: file.Name(), Source: file.Text()})
	a.render(file, res.Diagnostics)
	return a.finish("check", res, err)
}

// compile runs the full pipeline and writes an artifact.
func (a *App) compile(ctx context.Context, args []string) int {
	file, exit, ok := a.loadSingle("compile", args)
	if !ok {
		return exit
	}

	res, err := a.driver.Compile(ctx, compiler.Options{Filename: file.Name(), Source: file.Text()})
	a.render(file, res.Diagnostics)
	return a.finish("compile", res, err)
}

// runProgram compiles and executes the unit on the Scute runtime.
func (a *App) runProgram(ctx context.Context, args []string) int {
	file, exit, ok := a.loadSingle("run", args)
	if !ok {
		return exit
	}

	res, err := a.driver.Run(ctx, compiler.Options{Filename: file.Name(), Source: file.Text()}, a.env.Stdout, a.env.Stderr)
	a.render(file, res.Diagnostics)
	return a.finish("run", res, err)
}
