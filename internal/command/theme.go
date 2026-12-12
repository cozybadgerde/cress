package command

import (
	"context"
	"fmt"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/cozybadgerde/cress/internal/content"
	"github.com/cozybadgerde/cress/internal/theme"
)

func listThemes(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return fmt.Errorf("theme list accepts at most one site directory")
	}
	directory := "."
	if command.Args().Present() {
		directory = command.Args().First()
	}
	config, warnings, err := content.LoadConfig(ctx, directory)
	if err != nil {
		return err
	}
	if err := reportThemeWarnings(command.Root().ErrWriter, warnings); err != nil {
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
	if _, err := fmt.Fprintf(command.Root().Writer, "Selected theme: %s\nAvailable themes:\n", selected); err != nil {
		return fmt.Errorf("report selected theme: %w", err)
	}
	for _, available := range themes {
		marker := " "
		if available.Name == selected {
			marker = "*"
		}
		source := "local"
		if available.Builtin && available.Local {
			source = "built-in, local override"
		} else if available.Builtin {
			source = "built-in"
		}
		if _, err := fmt.Fprintf(command.Root().Writer, "%s %s (%s)\n", marker, available.Name, source); err != nil {
			return fmt.Errorf("report available themes: %w", err)
		}
	}
	return nil
}

func reportThemeWarnings(output io.Writer, warnings []string) error {
	for _, warning := range warnings {
		if _, err := fmt.Fprintf(output, "warning: %s\n", warning); err != nil {
			return fmt.Errorf("report theme warning: %w", err)
		}
	}
	return nil
}
