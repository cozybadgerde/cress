package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/cozybadgerde/cress/internal/generator"
	"github.com/cozybadgerde/cress/internal/preview"
	"github.com/cozybadgerde/cress/internal/scaffold"
	"github.com/cozybadgerde/cress/internal/theme"
)

const directoryArgsUsage = "[directory]"

// Deps supplies version information, command I/O, and injectable transports.
type Deps struct {
	Version               string
	Input                 io.Reader
	Output                io.Writer
	Errors                io.Writer
	VersionCheckTransport http.RoundTripper
	ThemeInstallTransport http.RoundTripper
}

// NewCommand creates the scope-first Cress CLI.
func NewCommand(deps Deps) *cli.Command {
	if deps.Input == nil {
		deps.Input = os.Stdin
	}
	defaults := scaffold.DefaultOptions()
	return &cli.Command{
		Name:                            "cress",
		Usage:                           "Generate small static sites offline",
		Version:                         deps.Version,
		Writer:                          deps.Output,
		ErrWriter:                       deps.Errors,
		Action:                          showScopeHelp,
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: configureCompletion,
		Commands: []*cli.Command{
			{
				Name:  "version",
				Usage: "Show the version or check for a stable release",
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "check", Usage: "Check GitHub for the latest stable Cress release"},
				},
				Action: func(ctx context.Context, command *cli.Command) error {
					return showVersion(ctx, command, deps)
				},
			},
			{
				Name:   "site",
				Usage:  "Initialize, build, and preview a site",
				Action: showScopeHelp,
				Commands: []*cli.Command{
					{
						Name: "init", Usage: "Create a new sample site in a new or empty directory",
						ArgsUsage: directoryArgsUsage,
						Action: func(ctx context.Context, command *cli.Command) error {
							return initSite(ctx, command, deps.Input)
						},
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "title", Value: defaults.Title, Usage: "Site title"},
							&cli.StringFlag{Name: "theme", Value: defaults.Theme, Usage: "Built-in theme: " + strings.Join(theme.BuiltinNames(), ", ")},
							&cli.StringFlag{Name: "language", Value: defaults.Language, Usage: "Site language and theme labels"},
							&cli.StringFlag{Name: "host", Usage: "Public HTTP or HTTPS origin"},
							&cli.StringFlag{Name: "path", Value: defaults.Path, Usage: "Deployment path"},
							&cli.BoolFlag{Name: "interactive", Aliases: []string{"i"}, Usage: "Prompt for options not supplied as flags"},
						},
					},
					{
						Name:      "build",
						Usage:     "Build pages into public",
						ArgsUsage: directoryArgsUsage,
						Action:    buildSite,
					},
					{
						Name: "preview", Usage: "Watch and preview an isolated local site",
						ArgsUsage: directoryArgsUsage, Action: previewSite,
						Flags: []cli.Flag{
							&cli.BoolFlag{Name: "drafts", Usage: "Include drafts in this preview session"},
							&cli.BoolFlag{Name: "include-snippets", Usage: "Include configured site snippets in this preview session"},
							&cli.IntFlag{Name: "port", Value: preview.DefaultPort, Usage: "Loopback port (0 chooses a free port)"},
						},
					},
				},
			},
			{
				Name:   "theme",
				Usage:  "Manage and develop themes",
				Action: showScopeHelp,
				Commands: []*cli.Command{
					{
						Name: "init", Usage: "Create a new local theme from the embedded skeleton",
						ArgsUsage: "<name> [site-directory]", Action: initTheme,
					},
					{
						Name: "list", Usage: "List built-in and local themes",
						ArgsUsage: "[site-directory]", Action: listThemes,
					},
					{
						Name: "install", Usage: "Install a theme from a local ZIP or HTTPS URL",
						ArgsUsage: "<HTTPS-URL-or-path> [site-directory]",
						Action: func(ctx context.Context, command *cli.Command) error {
							return installTheme(ctx, command, deps)
						},
					},
				},
			},
		},
	}
}

func showScopeHelp(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() != 0 {
		return fmt.Errorf("unknown command %q for %s", command.Args().First(), command.FullName())
	}
	return cli.ShowSubcommandHelp(command)
}

func initSite(ctx context.Context, command *cli.Command, input io.Reader) error {
	if command.Args().Len() > 1 {
		return fmt.Errorf("site init accepts at most one directory")
	}
	directory := "."
	if command.Args().Present() {
		directory = command.Args().First()
	}
	options := scaffold.Options{
		Title: command.String("title"), Theme: command.String("theme"),
		Language: command.String("language"), Path: command.String("path"),
	}
	if command.IsSet("host") {
		host := command.String("host")
		options.Host = &host
	}
	if command.Bool("interactive") {
		in, inOK := input.(*os.File)
		out, outOK := command.Root().Writer.(*os.File)
		if !inOK || !outOK || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
			return fmt.Errorf("interactive site initialization requires terminal input and output")
		}
		if err := promptSiteOptions(input, command.Root().Writer, command, &options); err != nil {
			return err
		}
	}
	warnings, initErr := scaffold.Init(ctx, directory, options)
	if err := reportThemeWarnings(command.Root().ErrWriter, warnings); err != nil || initErr != nil {
		return errors.Join(initErr, err)
	}
	if _, err := fmt.Fprintf(command.Root().Writer, "Created site in %s.\nEdit its cress.toml and content/, then run: cress site build %q\n", directory, directory); err != nil {
		return fmt.Errorf("report site initialization: %w", err)
	}
	return nil
}

func previewSite(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return fmt.Errorf("site preview accepts at most one directory")
	}
	directory := "."
	if command.Args().Present() {
		directory = command.Args().First()
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return preview.Run(ctx, preview.Options{
		Directory: directory, Version: command.Root().Version, Drafts: command.Bool("drafts"),
		IncludeSnippets: command.Bool("include-snippets"),
		Port:            command.Int("port"), Output: command.Root().Writer, Errors: command.Root().ErrWriter,
	})
}

func initTheme(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 || command.Args().Len() > 2 {
		return fmt.Errorf("theme init requires a name and accepts an optional site directory")
	}
	directory := "."
	if command.Args().Len() == 2 {
		directory = command.Args().Get(1)
	}
	name := command.Args().First()
	if err := theme.Init(ctx, directory, name); err != nil {
		return err
	}
	_, err := fmt.Fprintf(command.Root().Writer, "Created themes/%s/. Set [theme] name = %q in cress.toml to select it.\n", name, name)
	if err != nil {
		return fmt.Errorf("report theme initialization: %w", err)
	}
	return nil
}

func buildSite(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return fmt.Errorf("site build accepts at most one directory")
	}
	directory := "."
	if command.Args().Present() {
		directory = command.Args().First()
	}
	result, buildErr := generator.BuildVersion(ctx, directory, command.Root().Version)
	for _, warning := range result.Warnings {
		if _, err := fmt.Fprintf(command.Root().ErrWriter, "warning: %s\n", warning); err != nil {
			return errors.Join(buildErr, fmt.Errorf("report build warning: %w", err))
		}
	}
	if buildErr != nil {
		return buildErr
	}
	if _, err := fmt.Fprintf(command.Root().Writer, "Built %d page(s) into public/.\n", result.Pages); err != nil {
		return fmt.Errorf("report build result: %w", err)
	}
	return nil
}
