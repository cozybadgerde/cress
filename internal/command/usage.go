package command

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"
)

const (
	maxSuggestionDistance = 2
	undefinedFlagPrefix   = "flag provided but not defined: -"
)

// usageError explains a wrong invocation and points to the command's help.
func usageError(command *cli.Command, message string) error {
	if !strings.HasSuffix(message, "?") {
		message += "."
	}
	return fmt.Errorf("%s See %s --help", message, command.FullName())
}

func unknownCommand(command *cli.Command, name string) error {
	var names []string
	for _, subcommand := range command.Commands {
		names = append(names, subcommand.Names()...)
	}
	return usageError(command, withSuggestion(fmt.Sprintf("unknown command %q for %s", name, command.FullName()), names, name))
}

// handleUsageError replaces urfave/cli's usage text and help dump with one
// error that main reports like any other.
func handleUsageError(_ context.Context, command *cli.Command, err error, _ bool) error {
	name, undefined := strings.CutPrefix(err.Error(), undefinedFlagPrefix)
	if !undefined {
		return usageError(command, err.Error())
	}
	name = strings.TrimPrefix(name, "-")
	var names []string
	for _, flag := range command.Flags {
		names = append(names, flag.Names()...)
	}
	message := fmt.Sprintf("unknown flag %s for %s", flagName(name), command.FullName())
	if suggestion := closestName(names, name); suggestion != "" {
		message += fmt.Sprintf(". Did you mean %s?", flagName(suggestion))
	}
	return usageError(command, message)
}

func setUsageErrorHandler(command *cli.Command) {
	command.OnUsageError = handleUsageError
	for _, subcommand := range command.Commands {
		setUsageErrorHandler(subcommand)
	}
}

func withSuggestion(message string, names []string, provided string) string {
	if suggestion := closestName(names, provided); suggestion != "" {
		return fmt.Sprintf("%s. Did you mean %q?", message, suggestion)
	}
	return message
}

func flagName(name string) string {
	if len([]rune(name)) == 1 {
		return "-" + name
	}
	return "--" + name
}

// closestName returns the name within maxSuggestionDistance edits of
// provided, or "" when none is close enough to be a likely typo.
func closestName(names []string, provided string) string {
	best, bestDistance := "", maxSuggestionDistance+1
	for _, name := range names {
		if distance := editDistance(name, provided); distance < bestDistance && distance < len([]rune(provided)) {
			best, bestDistance = name, distance
		}
	}
	return best
}

func editDistance(a, b string) int {
	source, target := []rune(a), []rune(b)
	previous := make([]int, len(target)+1)
	current := make([]int, len(target)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(source); i++ {
		current[0] = i
		for j := 1; j <= len(target); j++ {
			cost := 1
			if source[i-1] == target[j-1] {
				cost = 0
			}
			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
		}
		previous, current = current, previous
	}
	return previous[len(target)]
}
