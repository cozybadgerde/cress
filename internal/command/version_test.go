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
		{"root version", []string{"--version"}, "cress version dev", false},
		{"version", []string{"version"}, "cress version dev", false},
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
			} else if err != nil || !strings.Contains(output.String(), test.want) {
				t.Fatalf("error = %v; output = %q", err, output.String())
			}
		})
	}
}
