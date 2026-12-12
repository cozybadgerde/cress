package command

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/cozybadgerde/cress/internal/console"
	"github.com/cozybadgerde/cress/internal/scaffold"
	"github.com/cozybadgerde/cress/internal/theme"
)

var errInitCanceled = errors.New("site initialization canceled; no files were created")

type prompter struct {
	reader *bufio.Reader
	out    *console.Printer
}

// promptSiteOptions asks for options not supplied as flags, checks each answer
// right away, and asks for confirmation before any file is created.
func promptSiteOptions(command *cli.Command, input io.Reader, directory string, options *scaffold.Options) error {
	if err := scaffold.Validate(*options); err != nil {
		return err
	}
	prompt := prompter{reader: bufio.NewReader(input), out: console.New(command.Root().Writer)}
	host := ""
	if options.Host != nil {
		host = *options.Host
	}
	fields := []struct {
		flag, label string
		value       *string
	}{
		{"title", "Site title", &options.Title},
		{"theme", "", &options.Theme},
		{"language", "Site language", &options.Language},
		{"host", "Public host (optional)", &host},
		{"path", "Deployment path", &options.Path},
	}
	for _, field := range fields {
		if command.IsSet(field.flag) {
			continue
		}
		var err error
		if field.flag == "theme" {
			err = prompt.chooseTheme(options)
		} else {
			err = prompt.askValid(field.flag, field.label, field.value, options)
		}
		if err != nil {
			return err
		}
		if field.flag == "host" && host != "" {
			options.Host = &host
		}
	}
	return prompt.confirm(directory, *options)
}

// askValid keeps the current value on an empty answer and asks again until
// the answer passes the site option rules.
func (prompt prompter) askValid(flag, label string, value *string, options *scaffold.Options) error {
	for {
		answer, err := prompt.ask(flag, label, *value)
		if err != nil || answer == "" {
			return err
		}
		previous := *value
		*value = answer
		checked := *options
		if flag == "host" {
			checked.Host = &answer
		}
		validErr := scaffold.Validate(checked)
		if validErr == nil {
			return nil
		}
		*value = previous
		if err := prompt.out.Hint(validErr.Error()); err != nil {
			return fmt.Errorf("write %s prompt: %w", flag, err)
		}
	}
}

func (prompt prompter) chooseTheme(options *scaffold.Options) error {
	names := theme.BuiltinNames()
	lines := []string{"Built-in themes:"}
	for index, name := range names {
		lines = append(lines, fmt.Sprintf("  %d  %s", index+1, name))
	}
	if err := prompt.out.Line("%s", strings.Join(lines, "\n")); err != nil {
		return fmt.Errorf("write theme prompt: %w", err)
	}
	for {
		answer, err := prompt.ask("theme", "Theme, number or name", options.Theme)
		if err != nil || answer == "" {
			return err
		}
		if number, err := strconv.Atoi(answer); err == nil && number >= 1 && number <= len(names) {
			answer = names[number-1]
		}
		if slices.Contains(names, answer) {
			options.Theme = answer
			return nil
		}
		hint := fmt.Sprintf("Choose a number from 1 to %d or a theme name.", len(names))
		if err := prompt.out.Hint(hint); err != nil {
			return fmt.Errorf("write theme prompt: %w", err)
		}
	}
}

func (prompt prompter) confirm(directory string, options scaffold.Options) error {
	host := "(none)"
	if options.Host != nil {
		host = *options.Host
	}
	summary := fmt.Sprintf("\n  Title     %s\n  Theme     %s\n  Language  %s\n  Host      %s\n  Path      %s\n",
		options.Title, options.Theme, options.Language, host, options.Path)
	if err := prompt.out.Line("%s", summary); err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	target := "the current folder"
	if filepath.Clean(directory) != "." {
		target = directory
	}
	for {
		answer, err := prompt.ask("confirmation", "Create site in "+target+"?", "Y/n")
		if err != nil {
			return err
		}
		switch strings.ToLower(answer) {
		case "", "y", "yes":
			return nil
		case "n", "no":
			return errInitCanceled
		}
		if err := prompt.out.Hint("Answer y or n."); err != nil {
			return fmt.Errorf("write confirmation prompt: %w", err)
		}
	}
}

// ask returns the trimmed answer; end of input cancels initialization.
func (prompt prompter) ask(name, label, current string) (string, error) {
	if err := prompt.out.Prompt(label, current); err != nil {
		return "", fmt.Errorf("write %s prompt: %w", name, err)
	}
	answer, err := prompt.reader.ReadString('\n')
	if errors.Is(err, io.EOF) {
		writeErr := prompt.out.Line("")
		return "", errors.Join(errInitCanceled, writeErr)
	}
	if err != nil {
		return "", fmt.Errorf("read %s prompt: %w", name, err)
	}
	return strings.TrimSpace(answer), nil
}
