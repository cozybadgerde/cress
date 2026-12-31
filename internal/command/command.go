package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/cozybadgerde/cress/internal/console"
	"github.com/cozybadgerde/cress/internal/generator"
	"github.com/cozybadgerde/cress/internal/preview"
	"github.com/cozybadgerde/cress/internal/scaffold"
	"github.com/cozybadgerde/cress/internal/theme"
)

const directoryArgsUsage = "[directory]"
const developmentCompatibilityEnv = "CRESS_DEV_COMPAT_VERSION"

// Deps supplies version information and command I/O.
type Deps struct {
	Version string
	Input   io.Reader
	Output  io.Writer
	Errors  io.Writer
}

// NewCommand creates the scope-first Cress CLI.
func NewCommand(deps Deps) *cli.Command {
	if deps.Input == nil {
		deps.Input = os.Stdin
	}
	defaults := scaffold.DefaultOptions()
	root := &cli.Command{
		Name:                            "cress",
		Usage:                           "Generate small static sites offline",
		Version:                         deps.Version,
		CustomRootCommandHelpTemplate:   rootHelpTemplate,
		Writer:                          deps.Output,
		ErrWriter:                       deps.Errors,
		Action:                          showScopeHelp,
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: configureCompletion,
		Commands: []*cli.Command{
			{
				Name:  "version",
				Usage: "Show the version",
				Action: func(_ context.Context, command *cli.Command) error {
					return showVersion(command, deps)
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
							&cli.BoolFlag{Name: "include-drafts", Aliases: []string{"drafts"}, Usage: "Include drafts in this preview session"},
							&cli.BoolFlag{Name: "include-snippets", Aliases: []string{"snippets"}, Usage: "Include configured site snippets in this preview session"},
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
				},
			},
		},
	}
	setUsageErrorHandler(root)
	return root
}

func showScopeHelp(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() != 0 {
		return unknownCommand(command, command.Args().First())
	}
	if command.Root() == command {
		return cli.ShowRootCommandHelp(command)
	}
	return cli.ShowSubcommandHelp(command)
}

func initSite(ctx context.Context, command *cli.Command, input io.Reader) error {
	if command.Args().Len() > 1 {
		return usageError(command, "site init accepts at most one directory")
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
		if err := promptSiteOptions(command, input, directory, &options); err != nil {
			return err
		}
	}
	warnings, initErr := scaffold.Init(ctx, directory, options)
	if err := console.New(command.Root().ErrWriter).Warnings(warnings); err != nil || initErr != nil {
		return errors.Join(initErr, err)
	}
	out := console.New(command.Root().Writer)
	if err := errors.Join(
		out.Success("Created site in %s.", out.Bold(directory)),
		printNextSteps(out, []nextStep{
			{siteCommand("preview", directory), "Preview while you edit"},
			{siteCommand("build", directory), "Build into " + sitePath(directory, "public") + "/"},
		}),
		out.Line("\nEdit %s and %s. User guide: %s",
			out.Bold(sitePath(directory, "cress.toml")), out.Bold(sitePath(directory, "content")+"/"),
			docURL(command.Root().Version, userGuide)),
	); err != nil {
		return fmt.Errorf("report site initialization: %w", err)
	}
	return nil
}

func previewSite(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return usageError(command, "site preview accepts at most one directory")
	}
	directory := "."
	if command.Args().Present() {
		directory = command.Args().First()
	}
	override, err := readDevelopmentCompatibilityOverride(command.Root().Version)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return preview.Run(ctx, preview.Options{
		Directory: directory, Version: command.Root().Version, Drafts: command.Bool("include-drafts"),
		DevelopmentCompatibilityOverride: override,
		IncludeSnippets:                  command.Bool("include-snippets"),
		Port:                             command.Int("port"), Output: command.Root().Writer, Errors: command.Root().ErrWriter,
	})
}

func initTheme(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 || command.Args().Len() > 2 {
		return usageError(command, "theme init requires a name and accepts an optional site directory")
	}
	directory := "."
	if command.Args().Len() == 2 {
		directory = command.Args().Get(1)
	}
	name := command.Args().First()
	if err := theme.Init(ctx, directory, name); err != nil {
		return err
	}
	out := console.New(command.Root().Writer)
	if err := errors.Join(
		out.Success("Created %s.", out.Bold(sitePath(directory, "themes", name)+"/")),
		out.Line("\nNext steps:"),
		out.Line("  Select it with %s in %s.", out.Bold(fmt.Sprintf("[theme] name = %q", name)), sitePath(directory, "cress.toml")),
		out.Line("  Theme guide: %s", docURL(command.Root().Version, themeGuide)),
	); err != nil {
		return fmt.Errorf("report theme initialization: %w", err)
	}
	return nil
}

func buildSite(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return usageError(command, "site build accepts at most one directory")
	}
	directory := "."
	if command.Args().Present() {
		directory = command.Args().First()
	}
	override, err := readDevelopmentCompatibilityOverride(command.Root().Version)
	if err != nil {
		return err
	}
	result, buildErr := generator.BuildWithOptions(ctx, directory, generator.BuildOptions{
		Version: command.Root().Version, DevelopmentCompatibilityOverride: override,
	})
	if err := console.New(command.Root().ErrWriter).Warnings(result.Warnings); err != nil {
		return errors.Join(buildErr, fmt.Errorf("report build warning: %w", err))
	}

	if buildErr != nil {
		return buildErr
	}
	warnings := ""
	if len(result.Warnings) > 0 {
		warnings = " (" + console.Count(len(result.Warnings), "warning", "warnings") + ")"
	}
	out := console.New(command.Root().Writer)
	pages := console.Count(result.Pages, "page", "pages")
	if err := out.Success("Built %s into %s%s.", pages, out.Bold(sitePath(directory, "public")+"/"), warnings); err != nil {
		return fmt.Errorf("report build result: %w", err)
	}
	return nil
}

func readDevelopmentCompatibilityOverride(version string) (*string, error) {
	if version != "dev" {
		return nil, nil
	}
	override, present := os.LookupEnv(developmentCompatibilityEnv)
	if !present {
		return nil, nil
	}
	if err := theme.ValidateDevelopmentCompatibilityOverride(override); err != nil {
		return nil, fmt.Errorf("%s: %w", developmentCompatibilityEnv, err)
	}
	return &override, nil
}
