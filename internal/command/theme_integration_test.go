package command_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/command"
)

func TestThemeListCommand_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	for _, name := range []string{"poppy", "custom"} {
		if err := os.MkdirAll(filepath.Join(site, "themes", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(site, "cress.toml"), []byte("[theme]\nname = 'clover'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := command.NewCommand(command.Deps{Version: "1.2.0", Output: &stdout, Errors: &stderr})
	if err := cmd.Run(context.Background(), []string{"cress", "theme", "list", site}); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"Selected theme: clover",
		"* clover (built-in)",
		"poppy (built-in, local override)",
		"custom (local)",
	} {
		if !strings.Contains(stdout.String(), expected) {
			t.Errorf("output %q does not contain %q", stdout.String(), expected)
		}
	}
}
