package command

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/cozybadgerde/cress/internal/scaffold"
	"github.com/cozybadgerde/cress/internal/theme"
)

func TestPromptSiteOptions(t *testing.T) {
	tests := []struct {
		name, input string
		flags       []string
		want        scaffold.Options
		absent      string
		wantError   bool
	}{
		{
			name: "defaults", input: "\n\n\n\n\n",
			want: scaffold.DefaultOptions(),
		},
		{
			name: "flag overrides prompt", flags: []string{"--theme", "clover"},
			input: "Shop\nde\nhttps://example.org\n/store/\n",
			want: scaffold.Options{
				Title: "Shop", Theme: "clover", Language: "de",
				Host: stringPointer("https://example.org"), Path: "/store/",
			},
			absent: "Built-in theme",
		},
		{name: "incomplete input", input: "\n\n", wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			options := scaffold.DefaultOptions()
			cmd := &cli.Command{
				Flags: []cli.Flag{&cli.StringFlag{Name: "theme", Value: options.Theme}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					options.Theme = cmd.String("theme")
					return promptSiteOptions(strings.NewReader(test.input), &output, cmd, &options)
				},
			}
			err := cmd.Run(context.Background(), append([]string{"test"}, test.flags...))
			if (err != nil) != test.wantError {
				t.Fatalf("error = %v, want error %v", err, test.wantError)
			}
			if test.wantError {
				if !errors.Is(err, errInitCanceled) {
					t.Fatalf("error = %v, want cancellation", err)
				}
				return
			}
			if options.Title != test.want.Title || options.Theme != test.want.Theme ||
				options.Language != test.want.Language || options.Path != test.want.Path ||
				(options.Host == nil) != (test.want.Host == nil) ||
				(options.Host != nil && *options.Host != *test.want.Host) {
				t.Fatalf("options = %+v, want %+v", options, test.want)
			}
			if test.absent != "" && strings.Contains(output.String(), test.absent) {
				t.Fatalf("prompted for a supplied flag: %q", output.String())
			}
			if test.absent == "" && !strings.Contains(output.String(), strings.Join(theme.BuiltinNames(), ", ")) {
				t.Fatalf("theme prompt omitted built-in choices: %q", output.String())
			}
		})
	}
}

func TestPromptSiteOptionsReportsOutputError(t *testing.T) {
	options := scaffold.DefaultOptions()
	err := promptSiteOptions(strings.NewReader("\n"), errorWriter{}, &cli.Command{}, &options)
	if err == nil || !strings.Contains(err.Error(), "prompt") {
		t.Fatalf("expected prompt error, got %v", err)
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func stringPointer(value string) *string { return &value }
