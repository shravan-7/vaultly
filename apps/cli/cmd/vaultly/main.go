// Command vaultly reads Vaultly secrets from a terminal or a script
// (Slice 8.2, ADR-066).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/shravan-7/vaultly/apps/cli/internal/cli"
)

// version is set at release: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	app, err := cli.DefaultApp(version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "vaultly: %s\n", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := app.Run(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}
