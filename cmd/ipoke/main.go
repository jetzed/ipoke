// Command ipoke forces Google services over IPv6 on Windows, Linux, and macOS.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jetzed/ipoke/internal/app"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stat, err := os.Stdin.Stat()
	isTTY := err == nil && (stat.Mode()&os.ModeCharDevice) != 0

	if err := app.Run(ctx, os.Args[1:], app.Deps{IsTTY: isTTY}); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)

		return 1
	}

	return 0
}
