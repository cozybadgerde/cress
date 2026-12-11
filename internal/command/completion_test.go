package command_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/command"
)

func TestCompletionScripts(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: "dev", Output: &output, Errors: &output})
			if err := cmd.Run(context.Background(), []string{"cress", "completion", shell}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "--generate-shell-completion") ||
				!strings.Contains(output.String(), "cress") {
				t.Fatalf("invalid %s script: %q", shell, output.String())
			}
		})
	}
}

func TestCompletionErrors(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"completion", "powershell"}, `unsupported shell "powershell"`},
		{[]string{"completion", "bash", "extra"}, "accepts no arguments"},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: "dev", Output: &output, Errors: &output})
			err := cmd.Run(context.Background(), append([]string{"cress"}, test.args...))
			if err == nil || !strings.Contains(err.Error(), test.want) || output.Len() != 0 {
				t.Fatalf("error = %v, output = %q", err, output.String())
			}
		})
	}
}

func TestCompletionCandidates(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want []string
	}{
		{"root", []string{"--generate-shell-completion"}, []string{"site:", "theme:", "version:", "completion:"}},
		{"version flags", []string{"version", "--c", "--generate-shell-completion"}, []string{"--check:"}},
		{"site commands", []string{"site", "--generate-shell-completion"}, []string{"init:", "build:", "preview:"}},
		{"flags after value", []string{"site", "init", "--title", "A B", "--t", "--generate-shell-completion"}, []string{"--title:", "--theme:"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: "dev", Output: &output, Errors: &output})
			original := os.Args
			t.Cleanup(func() { os.Args = original })
			os.Args = append([]string{"cress"}, test.args...)
			if err := cmd.Run(context.Background(), os.Args); err != nil {
				t.Fatal(err)
			}
			for _, want := range test.want {
				if !strings.Contains(output.String(), want) {
					t.Errorf("missing %q in %q", want, output.String())
				}
			}
		})
	}
}
