// Command cutline is the all-in-one binary: CLI, MCP server and local HTTP
// server. main only hands the process's arguments and streams to run.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/iamNanak/cutline/pkg/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], streams{in: os.Stdin, out: os.Stdout, err: os.Stderr}, config.FromEnv())
	stop()
	os.Exit(code)
}
