package command

import (
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"
	"golang.org/x/mod/semver"

	"github.com/cozybadgerde/cress/internal/console"
)

const (
	repositoryURL  = "https://github.com/cozybadgerde/cress"
	themesURL      = "https://github.com/cozybadgerde/cress-themes"
	issuesURL      = repositoryURL + "/issues"
	defaultDocsRef = "trunk"
	userGuide      = "docs/USER.md"
	themeGuide     = "docs/THEME-DEVELOPMENT.md"
	shellSafe      = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-./:@%+="
)

// docURL links to the documentation of a release, or of trunk for
// development, snapshot, and prerelease builds.
func docURL(version, document string) string {
	ref := defaultDocsRef
	tag := "v" + version
	if semver.IsValid(tag) && semver.Prerelease(tag) == "" && semver.Build(tag) == "" && semver.Canonical(tag) == tag {
		ref = tag
	}
	return repositoryURL + "/blob/" + ref + "/" + document
}

// projectLinks lists where to learn more, aligned for help and version output.
const projectLinks = `Project        ` + repositoryURL + `
More themes    ` + themesURL + `
Report issues  ` + issuesURL

// rootHelpTemplate adds project links to the end of the root help.
var rootHelpTemplate = cli.RootCommandHelpTemplate + "\nLEARN MORE:\n   " +
	strings.ReplaceAll(projectLinks, "\n", "\n   ") + "\n"

// shellQuote quotes argument for POSIX shells only when it needs quoting.
func shellQuote(argument string) string {
	if argument != "" && strings.Trim(argument, shellSafe) == "" {
		return argument
	}
	return "'" + strings.ReplaceAll(argument, "'", `'\''`) + "'"
}

// siteCommand shows a site command for directory, omitting the current one.
func siteCommand(subcommand, directory string) string {
	command := "cress site " + subcommand
	if filepath.Clean(directory) == "." {
		return command
	}
	return command + " " + shellQuote(directory)
}

// sitePath shows a path inside the site directory as the user typed it.
func sitePath(directory string, elements ...string) string {
	return filepath.Join(append([]string{directory}, elements...)...)
}

type nextStep struct {
	command, description string
}

func printNextSteps(out *console.Printer, steps []nextStep) error {
	width := 0
	for _, step := range steps {
		width = max(width, len(step.command))
	}
	if err := out.Line("\nNext steps:"); err != nil {
		return err
	}
	for _, step := range steps {
		padding := strings.Repeat(" ", width-len(step.command)+3)
		if err := out.Line("  %s%s%s", out.Bold(step.command), padding, step.description); err != nil {
			return err
		}
	}
	return nil
}
