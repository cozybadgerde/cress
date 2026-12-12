package command_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/command"
)

func TestVersion(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr bool
	}{
		{"root version stays one line", []string{"--version"}, "cress version dev\n", false},
		{"version with links", []string{"version"}, "cress version dev\n\n" +
			"Project        https://github.com/cozybadgerde/cress\n" +
			"More themes    https://github.com/cozybadgerde/cress-themes\n" +
			"Report issues  https://github.com/cozybadgerde/cress/issues\n", false},
		{"extra argument", []string{"version", "extra"}, "accepts no arguments", true},
		{"removed check flag", []string{"version", "--check"}, "unknown flag --check for cress version. See cress version --help", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			cmd := command.NewCommand(command.Deps{Version: "dev", Output: &output, Errors: &output})
			err := cmd.Run(context.Background(), append([]string{"cress"}, test.args...))
			if test.wantErr {
				if err == nil || !strings.Contains(err.Error(), test.want) || output.Len() != 0 {
					t.Fatalf("error = %v; output = %q", err, output.String())
				}
			} else if err != nil || output.String() != test.want {
				t.Fatalf("error = %v; output = %q", err, output.String())
			}
		})
	}
}
