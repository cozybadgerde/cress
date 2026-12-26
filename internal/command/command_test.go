package command_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/command"
	"github.com/cozybadgerde/cress/internal/theme"
)

func TestCommands(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		want      string
		wantError bool
		errorText string
	}{
		{name: "root", want: "site"},
		{name: "root help", args: []string{"--help"}, want: "theme"},
		{name: "root help links", args: []string{"--help"}, want: "LEARN MORE:\n   Project        https://github.com/cozybadgerde/cress\n"},
		{name: "bare root help links", args: []string{}, want: "More themes    https://github.com/cozybadgerde/cress-themes"},
		{name: "version", args: []string{"--version"}, want: "cress version test-version"},
		{name: "site", args: []string{"site"}, want: "build"},
		{name: "site help", args: []string{"site", "--help"}, want: "build"},
		{name: "theme", args: []string{"theme"}, want: "Manage and develop themes"},
		{name: "theme help", args: []string{"theme", "--help"}, want: "list"},
		{name: "theme list help", args: []string{"theme", "list", "--help"}, want: "[site-directory]"},
		{name: "build help", args: []string{"site", "build", "--help"}, want: "[directory]"},
		{name: "preview help", args: []string{"site", "preview", "--help"}, want: "--include-drafts, --drafts"},
		{name: "preview snippet flag help", args: []string{"site", "preview", "--help"}, want: "--include-snippets, --snippets"},
		{name: "preview too many directories", args: []string{"site", "preview", "one", "two"}, wantError: true},
		{name: "preview invalid port", args: []string{"site", "preview", "--port", "-1"}, wantError: true},
		{name: "unknown root command", args: []string{"unknown"}, wantError: true, errorText: `unknown command "unknown" for cress. See cress --help`},
		{name: "mistyped root command", args: []string{"sit", "build"}, wantError: true, errorText: `unknown command "sit" for cress. Did you mean "site"? See cress --help`},
		{name: "unknown site command", args: []string{"site", "unknown"}, wantError: true},
		{name: "mistyped site command", args: []string{"site", "bild"}, wantError: true, errorText: `unknown command "bild" for cress site. Did you mean "build"? See cress site --help`},
		{name: "unknown theme command", args: []string{"theme", "unknown"}, wantError: true},
		{name: "site init help", args: []string{"site", "init", "--help"}, want: strings.Join(theme.BuiltinNames(), ", ")},
		{name: "invalid init theme", args: []string{"site", "init", "--theme", "unknown"}, wantError: true},
		{name: "unknown option", args: []string{"--unknown"}, wantError: true, errorText: "unknown flag --unknown for cress. See cress --help"},
		{name: "mistyped flag", args: []string{"site", "preview", "--draft"}, wantError: true, errorText: "unknown flag --draft for cress site preview. Did you mean --drafts? See cress site preview --help"},
		{name: "unrelated flag", args: []string{"site", "build", "--drafts"}, wantError: true, errorText: "unknown flag --drafts for cress site build. See cress site build --help"},
		{name: "too many directories", args: []string{"site", "build", "one", "two"}, wantError: true, errorText: "site build accepts at most one directory. See cress site build --help"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			cmd := command.NewCommand(command.Deps{
				Version: "test-version", Output: &stdout, Errors: &stderr,
			})
			err := cmd.Run(context.Background(), append([]string{"cress"}, test.args...))
			if (err != nil) != test.wantError {
				t.Fatalf("error = %v, want error %v; output %s", err, test.wantError, stdout.String())
			}
			if test.wantError && (stdout.Len() != 0 || stderr.Len() != 0) {
				t.Errorf("error printed usage output: %q %q", stdout.String(), stderr.String())
			}
			if test.errorText != "" && (err == nil || err.Error() != test.errorText) {
				t.Errorf("error = %v, want %q", err, test.errorText)
			}
			if test.want != "" && !strings.Contains(stdout.String(), test.want) {
				t.Errorf("output = %q, want %q", stdout.String(), test.want)
			}
		})
	}
}
