package command

import (
	"context"
	"embed"
	"fmt"

	"github.com/urfave/cli/v3"
)

//go:embed completions
var completionScripts embed.FS

func configureCompletion(command *cli.Command) {
	command.Hidden = false
	command.Usage = "Print shell completion for bash, zsh, or fish"
	command.Description = "Print a shell completion script to standard output."
	command.Action = func(_ context.Context, command *cli.Command) error {
		if command.Args().Present() {
			return usageError(command, fmt.Sprintf("unsupported shell %q: choose bash, zsh, or fish", command.Args().First()))
		}
		return cli.ShowSubcommandHelp(command)
	}
	shells := command.Commands[:0]
	for _, shell := range command.Commands {
		if shell.Name == "bash" || shell.Name == "zsh" || shell.Name == "fish" {
			shell.Action = printCompletion
			shells = append(shells, shell)
		}
	}
	command.Commands = shells
}

func printCompletion(_ context.Context, command *cli.Command) error {
	if command.Args().Present() {
		return fmt.Errorf("completion %s accepts no arguments", command.Name)
	}
	script, err := completionScripts.ReadFile("completions/" + command.Name)
	if err != nil {
		return fmt.Errorf("read %s completion: %w", command.Name, err)
	}
	if _, err := command.Root().Writer.Write(script); err != nil {
		return fmt.Errorf("write %s completion: %w", command.Name, err)
	}
	return nil
}
