package command

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/theme"
)

func TestInstallRechecksLanguageAfterConfirmation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, timing := range []string{"before confirmation", "during confirmation", "unchanged"} {
		t.Run(timing, func(t *testing.T) {
			site := t.TempDir()
			config := filepath.Join(site, "cress.toml")
			writeConfig := func(language string) {
				t.Helper()
				if err := os.WriteFile(config, []byte("[site]\nlanguage = '"+language+"'\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			writeConfig("en")
			destination := filepath.Join(site, "themes", "demo")
			if err := os.MkdirAll(destination, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(destination, "keep"), []byte("previous"), 0o644); err != nil {
				t.Fatal(err)
			}
			archive := filepath.Join(t.TempDir(), "theme.zip")
			file, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			zipWriter := zip.NewWriter(file)
			for name, content := range map[string]string{
				"theme.json":               `{"name":"demo","version":"1.0.0","cress":{"minimum":"1.0.0","major":1}}`,
				"templates/page.gohtml":    "page",
				"templates/landing.gohtml": "landing",
				"templates/list.gohtml":    "list",
				"templates/404.gohtml":     "404",
				"locales/en.toml":          "not_found_title = 'Not found'\nnot_found_message = 'Missing'\n",
			} {
				entry, err := zipWriter.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := entry.Write([]byte(content)); err != nil {
					t.Fatal(err)
				}
			}
			if err := zipWriter.Close(); err != nil {
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			prepared, _, err := theme.PrepareInstall(context.Background(), theme.InstallRequest{
				Source: archive, Language: "en", Version: "1.2.0",
			})
			if err != nil {
				t.Fatal(err)
			}
			if timing == "before confirmation" {
				writeConfig("es")
			}
			err = theme.Install(context.Background(), prepared, theme.InstallOptions{
				Site: site,
				Confirm: func(string, bool) (bool, error) {
					return confirmThemeInstall(context.Background(), site, "en", func() (bool, error) {
						if timing == "during confirmation" {
							writeConfig("es")
						}
						return true, nil
					})
				},
			})
			if timing == "unchanged" {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(destination, "theme.json")); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "site language changed") {
				t.Fatalf("changed language accepted: %v", err)
			}
			if data, err := os.ReadFile(filepath.Join(destination, "keep")); err != nil || string(data) != "previous" {
				t.Fatalf("previous theme changed: %q, %v", data, err)
			}
		})
	}
}
