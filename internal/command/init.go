package command

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/cozybadgerde/cress/internal/scaffold"
	"github.com/cozybadgerde/cress/internal/theme"
)

var errInitCanceled = errors.New("site initialization canceled; no files were created")

func promptSiteOptions(input io.Reader, output io.Writer, command *cli.Command, options *scaffold.Options) error {
	host := ""
	prompts := []struct {
		flag, label string
		value       *string
	}{
		{"title", "Site title", &options.Title},
		{"theme", "Built-in theme (" + strings.Join(theme.BuiltinNames(), ", ") + ")", &options.Theme},
		{"language", "Site language", &options.Language},
		{"host", "Public host (optional)", &host},
		{"path", "Deployment path", &options.Path},
	}
	reader := bufio.NewReader(input)
	for _, prompt := range prompts {
		if command.IsSet(prompt.flag) {
			continue
		}
		if _, err := fmt.Fprintf(output, "%s [%s]: ", prompt.label, *prompt.value); err != nil {
			return fmt.Errorf("write %s prompt: %w", prompt.flag, err)
		}
		answer, err := reader.ReadString('\n')
		if errors.Is(err, io.EOF) {
			_, writeErr := fmt.Fprintln(output)
			return errors.Join(errInitCanceled, writeErr)
		}
		if err != nil {
			return fmt.Errorf("read %s prompt: %w", prompt.flag, err)
		}
		answer = strings.TrimSuffix(strings.TrimSuffix(answer, "\n"), "\r")
		if answer != "" {
			*prompt.value = answer
			if prompt.flag == "host" {
				options.Host = &host
			}
		}
	}
	return nil
}
