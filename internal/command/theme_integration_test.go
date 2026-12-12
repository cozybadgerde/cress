package command_test

import (
	"archive/zip"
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

func TestThemeInstallCommandRefusesNoninteractiveNewTheme_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	archivePath := filepath.Join(t.TempDir(), "demo.zip")
	if err := os.WriteFile(archivePath, commandThemeArchive(t), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := command.NewCommand(command.Deps{Version: "1.2.0", Output: &stdout, Errors: &stderr})
	err := cmd.Run(context.Background(), []string{"cress", "theme", "install", archivePath, site})
	if err == nil || !strings.Contains(err.Error(), "requires terminal input and output") {
		t.Fatalf("non-interactive installation returned %v", err)
	}
	if strings.Contains(stdout.String(), "Installed") {
		t.Fatalf("refused installation reported success: %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(site, "themes", "demo")); !os.IsNotExist(err) {
		t.Fatalf("non-interactive installation created a theme: %v", err)
	}
}

func TestThemeInstallCommandReportsMissingLanguage_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	if err := os.WriteFile(filepath.Join(site, "cress.toml"), []byte("[site]\nlanguage = 'es'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "demo.zip")
	if err := os.WriteFile(archive, commandThemeArchive(t), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := command.NewCommand(command.Deps{Version: "1.2.0", Output: &stdout, Errors: &stderr})
	err := cmd.Run(context.Background(), []string{"cress", "theme", "install", archive, site})
	if err == nil || !strings.Contains(err.Error(), "requires terminal") ||
		!strings.Contains(stderr.String(), `language "es"; using English`) {
		t.Fatalf("error=%v warnings=%q", err, stderr.String())
	}
}

func TestThemeInstallCommandRefusesNoninteractiveOverwrite_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	existing := filepath.Join(site, "themes", "demo", "theme.json")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), "demo.zip")
	if err := os.WriteFile(archivePath, commandThemeArchive(t), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cmd := command.NewCommand(command.Deps{
		Version: "1.2.0", Input: strings.NewReader("yes\n"), Output: &stdout, Errors: &stderr,
	})
	err := cmd.Run(context.Background(), []string{"cress", "theme", "install", archivePath, site})
	if err == nil || !strings.Contains(err.Error(), "requires terminal input and output") {
		t.Fatalf("non-interactive replacement returned %v", err)
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "keep" {
		t.Fatalf("non-interactive replacement changed existing theme: %q, %v", data, err)
	}
	if strings.Contains(stdout.String(), "Installed") {
		t.Fatalf("refused replacement reported success: %q", stdout.String())
	}
}

func TestThemeInstallCommandRejectsInvalidTemplate_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	archivePath := filepath.Join(t.TempDir(), "demo.zip")
	if err := os.WriteFile(archivePath, commandThemeArchiveWithPage(t, "{{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := command.NewCommand(command.Deps{Version: "1.2.0"})
	if err := cmd.Run(context.Background(), []string{"cress", "theme", "install", archivePath, site}); err == nil {
		t.Fatal("invalid theme template accepted")
	}
	if _, err := os.Stat(filepath.Join(site, "themes")); !os.IsNotExist(err) {
		t.Fatalf("invalid theme created an installation directory: %v", err)
	}
}

func TestThemeInstallChecksRecoveryBeforeReadingArchive_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	if err := os.Mkdir(filepath.Join(site, "themes"), 0o755); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(site, "themes", ".cress-install-transaction.json")
	if err := os.WriteFile(record, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := command.NewCommand(command.Deps{Version: "1.2.0"})
	err := cmd.Run(context.Background(), []string{"cress", "theme", "install", "missing.zip", site})
	if err == nil || !strings.Contains(err.Error(), "evidence preserved") {
		t.Fatalf("installation with ambiguous recovery returned %v", err)
	}
	if data, err := os.ReadFile(record); err != nil || string(data) != "{" {
		t.Fatalf("recovery evidence changed: %q, %v", data, err)
	}
}

func commandThemeArchive(t *testing.T) []byte {
	t.Helper()
	return commandThemeArchiveWithPage(t, "Page")
}

func commandThemeArchiveWithPage(t *testing.T, pageTemplate string) []byte {
	t.Helper()
	files := map[string]string{
		"demo/theme.json":               `{"name":"demo","version":"1.0.0","cress":{"minimum":"1.0.0","major":1}}`,
		"demo/templates/page.gohtml":    pageTemplate,
		"demo/templates/landing.gohtml": "Landing",
		"demo/templates/list.gohtml":    "List",
		"demo/templates/404.gohtml":     "Not found",
		"demo/locales/en.toml":          "not_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
	}
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for name, content := range files {
		header := &zip.FileHeader{Name: name}
		header.SetMode(0o644)
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}
