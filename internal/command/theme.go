package command

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/cozybadgerde/cress/internal/content"
	"github.com/cozybadgerde/cress/internal/output"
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

func installTheme(ctx context.Context, command *cli.Command, deps Deps) error {
	if command.Args().Len() < 1 || command.Args().Len() > 2 {
		return fmt.Errorf("theme install requires a ZIP URL or path and accepts an optional site directory")
	}
	directory := "."
	if command.Args().Len() == 2 {
		directory = command.Args().Get(1)
	}
	if err := recoverThemeInstallation(ctx, directory); err != nil {
		return err
	}
	config, configWarnings, err := content.LoadConfig(ctx, directory)
	if err != nil {
		return err
	}
	if err := reportThemeWarnings(command.Root().ErrWriter, configWarnings); err != nil {
		return err
	}
	prepared, warnings, err := theme.PrepareInstall(ctx, theme.InstallRequest{
		Source: command.Args().First(), Version: command.Root().Version,
		Language: config.Site.Language, Transport: deps.ThemeInstallTransport,
	})
	if reportErr := reportThemeWarnings(command.Root().ErrWriter, warnings); reportErr != nil || err != nil {
		return errors.Join(err, reportErr)
	}
	if err := theme.Install(ctx, prepared, theme.InstallOptions{
		Site: directory,
		Confirm: func(destination string, existing bool) (bool, error) {
			site := filepath.Dir(filepath.Dir(destination))
			return confirmThemeInstall(ctx, site, config.Site.Language, func() (bool, error) {
				return promptThemeInstall(deps.Input, command.Root().Writer, destination, existing)
			})
		},
	}); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(command.Root().Writer, "Installed theme %s in themes/%s/.\n",
		prepared.Name(), prepared.Name()); err != nil {
		return fmt.Errorf("report theme installation: %w", err)
	}
	return nil
}

func confirmThemeInstall(ctx context.Context, site, expected string, confirm func() (bool, error)) (bool, error) {
	confirmed, err := confirm()
	if err != nil || !confirmed {
		return confirmed, err
	}
	if err := checkInstallLanguage(ctx, site, expected); err != nil {
		return false, err
	}
	return true, nil
}

func checkInstallLanguage(ctx context.Context, site, expected string) error {
	config, _, err := content.LoadConfig(ctx, site)
	if err != nil {
		return fmt.Errorf("recheck site configuration before theme installation: %w", err)
	}
	if config.Site.Language != expected {
		return fmt.Errorf("site language changed from %q to %q during theme installation; retry",
			expected, config.Site.Language)
	}
	return nil
}

func recoverThemeInstallation(ctx context.Context, site string) (recoverErr error) {
	lock, err := output.AcquireSiteLock(ctx, site)
	if err != nil {
		return err
	}
	defer func() { recoverErr = errors.Join(recoverErr, lock.Close()) }()
	return theme.RecoverInstall(lock.Site())
}

func promptThemeInstall(input io.Reader, output io.Writer, destination string, existing bool) (bool, error) {
	in, inOK := input.(*os.File)
	out, outOK := output.(*os.File)
	if !inOK || !outOK || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return false, fmt.Errorf("installing theme at %s requires terminal input and output", destination)
	}
	return readThemeInstallConfirmation(input, output, destination, existing)
}

func readThemeInstallConfirmation(input io.Reader, output io.Writer, destination string, existing bool) (bool, error) {
	action := "Install theme at"
	if existing {
		action = "Replace existing theme at"
	}
	if _, err := fmt.Fprintf(output, "%s %s? [y/N]: ", action, destination); err != nil {
		return false, fmt.Errorf("write theme installation prompt: %w", err)
	}
	answer, err := bufio.NewReader(input).ReadString('\n')
	if err != nil {
		return false, fmt.Errorf("read theme installation confirmation: %w", err)
	}
	answer = strings.TrimSpace(answer)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes"), nil
}

func reportThemeWarnings(output io.Writer, warnings []string) error {
	for _, warning := range warnings {
		if _, err := fmt.Fprintf(output, "warning: %s\n", warning); err != nil {
			return fmt.Errorf("report theme warning: %w", err)
		}
	}
	return nil
}
