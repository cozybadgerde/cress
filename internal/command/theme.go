package command

import (
	"context"
	"errors"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/cozybadgerde/cress/internal/console"
	"github.com/cozybadgerde/cress/internal/content"
	"github.com/cozybadgerde/cress/internal/theme"
)

func listThemes(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return usageError(command, "theme list accepts at most one site directory")
	}
	directory := "."
	if command.Args().Present() {
		directory = command.Args().First()
	}
	config, warnings, err := content.LoadConfig(ctx, directory)
	if err != nil {
		return err
	}
	if err := console.New(command.Root().ErrWriter).Warnings(warnings); err != nil {
		return err
	}
	themes, err := theme.List(ctx, directory)
	if err != nil {
		return err
	}
	selected := config.Theme
	if selected == "" {
		selected = theme.DefaultName
	}
	out := console.New(command.Root().Writer)
	if err := errors.Join(out.Line("Selected theme: %s", out.Bold(selected)), out.Line("Available themes:")); err != nil {
		return fmt.Errorf("report selected theme: %w", err)
	}
	for _, available := range themes {
		marker, name := " ", available.Name
		if name == selected {
			marker, name = "*", out.Bold(name)
		}
		source := "local"
		if available.Builtin && available.Local {
			source = "built-in, local override"
		} else if available.Builtin {
			source = "built-in"
		}
		if err := out.Line("%s %s %s", marker, name, out.Dim("("+source+")")); err != nil {
			return fmt.Errorf("report available themes: %w", err)
		}
	}
	return nil
}
