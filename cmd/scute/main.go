// Command scute compiles and runs Python programs.
//
// The command only wires process concerns (arguments, standard streams,
// signals, exit status) into package cli, where behaviour lives and is tested.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/ddosian/scute/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	env := cli.Env{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Color:  cli.ColorSupported(os.Stderr),
	}
	os.Exit(cli.Run(ctx, env, os.Args[1:]))
}
