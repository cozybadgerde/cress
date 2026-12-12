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
)

func TestPromptSiteOptions(t *testing.T) {
	defaults := scaffold.DefaultOptions()
	clover := defaults
	clover.Theme = "clover"
	withHost := defaults
	withHost.Host = stringPointer("https://example.org")
	tests := []struct {
		name, input string
		flags       []string
		want        scaffold.Options
		output      string
		absent      string
		wantErr     error
		errText     string
	}{
		{name: "defaults", input: "\n\n\n\n\n\n", want: defaults, output: "  Host      (none)"},
		{
			name: "flag skips its prompt", flags: []string{"--theme", "clover"},
			input: "Shop\nde\nhttps://example.org\n/store/\ny\n",
			want: scaffold.Options{
				Title: "Shop", Theme: "clover", Language: "de",
				Host: stringPointer("https://example.org"), Path: "/store/",
			},
			output: "  Theme     clover", absent: "Built-in themes",
		},
		{name: "theme by number", input: "\n2\n\n\n\n\n", want: clover, output: "  2  clover\n"},
		{
			name: "invalid theme asks again", input: "\n9\nnope\nclover\n\n\n\n\n",
			want: clover, output: "Choose a number from 1 to 3 or a theme name.",
		},
		{
			name: "invalid host asks again", input: "\n\n\nexample.org\nhttps://example.org\n\n\n",
			want: withHost, output: "site.host must be an HTTP/HTTPS origin",
		},
		{name: "unclear confirmation asks again", input: "\n\n\n\n\nmaybe\nyes\n", want: defaults, output: "Answer y or n."},
		{name: "declined", input: "\n\n\n\n\nn\n", wantErr: errInitCanceled},
		{name: "incomplete input", input: "\n\n", wantErr: errInitCanceled},
		{name: "invalid flag", flags: []string{"--theme", "nope"}, errText: `got "nope"`, absent: "Site title"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			options := scaffold.DefaultOptions()
			cmd := &cli.Command{
				Writer: &output,
				Flags:  []cli.Flag{&cli.StringFlag{Name: "theme", Value: options.Theme}},
				Action: func(_ context.Context, cmd *cli.Command) error {
					options.Theme = cmd.String("theme")
					return promptSiteOptions(cmd, strings.NewReader(test.input), "my-site", &options)
				},
			}
			err := cmd.Run(context.Background(), append([]string{"test"}, test.flags...))
			switch {
			case test.wantErr != nil || test.errText != "":
				if err == nil || (test.wantErr != nil && !errors.Is(err, test.wantErr)) || !strings.Contains(err.Error(), test.errText) {
					t.Fatalf("error = %v, want %v %q", err, test.wantErr, test.errText)
				}
			case err != nil:
				t.Fatalf("unexpected error: %v", err)
			case options.Title != test.want.Title || options.Theme != test.want.Theme ||
				options.Language != test.want.Language || options.Path != test.want.Path ||
				(options.Host == nil) != (test.want.Host == nil) ||
				(options.Host != nil && *options.Host != *test.want.Host):
				t.Fatalf("options = %+v, want %+v", options, test.want)
			}
			if !strings.Contains(output.String(), test.output) {
				t.Fatalf("output lacks %q:\n%s", test.output, output.String())
			}
			if test.absent != "" && strings.Contains(output.String(), test.absent) {
				t.Fatalf("output has %q:\n%s", test.absent, output.String())
			}
		})
	}
}

func TestPromptSiteOptionsReportsOutputError(t *testing.T) {
	options := scaffold.DefaultOptions()
	err := promptSiteOptions(&cli.Command{Writer: errorWriter{}}, strings.NewReader("\n"), ".", &options)
	if err == nil || !strings.Contains(err.Error(), "prompt") {
		t.Fatalf("expected prompt error, got %v", err)
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func stringPointer(value string) *string { return &value }
