// SPDX-License-Identifier: Apache-2.0

// Command burnlink creates and opens one time secret links from a terminal.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/ostendorf-cloud/burnlink/internal/cli"
)

// Set by the linker: -X main.version=... -X main.revision=...
var (
	version  = "dev"
	revision = "unknown"
)

func main() {
	os.Exit(run())
}

func run() int {
	// By default a write to a closed pipe on standard output ends the process. An opened secret
	// is gone from the server then, so the write has to return its error and the secret be saved.
	signal.Ignore(syscall.SIGPIPE)
	// The first signal ends what waits and restores the terminal. After it the default action is
	// back, so a second signal ends the process at once.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
	}()
	return cli.Run(ctx, os.Args[1:], cli.System(), version, revision)
}
