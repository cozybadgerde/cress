package main

import (
	"context"
	"os"

	"github.com/cozybadgerde/cress/internal/command"
	"github.com/cozybadgerde/cress/internal/console"
)

var version = "dev"

func main() {
	cmd := command.NewCommand(command.Deps{
		Version: version,
		Output:  os.Stdout,
		Errors:  os.Stderr,
	})
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		_ = console.New(os.Stderr).Error(err)
		os.Exit(1)
	}
}
