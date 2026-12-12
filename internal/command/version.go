package command

import (
	"fmt"

	"github.com/urfave/cli/v3"
)

func showVersion(cmd *cli.Command, deps Deps) error {
	if cmd.Args().Present() {
		return usageError(cmd, "version accepts no arguments")
	}
	if _, err := fmt.Fprintf(cmd.Root().Writer, "cress version %s\n\n%s\n", deps.Version, projectLinks); err != nil {
		return fmt.Errorf("report version: %w", err)
	}
	return nil
}
