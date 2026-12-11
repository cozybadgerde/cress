package theme

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRejectsIncompatibleEmbeddedAndLocalThemes_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, test := range []struct {
		name      string
		themeName string
		version   string
		minimum   string
		local     bool
	}{
		{
			name:      "embedded theme below minimum",
			themeName: "poppy",
			version:   "1.0.0-rc.1",
			minimum:   "1.0.0",
		},
		{
			name:      "local theme below minimum",
			themeName: "custom",
			version:   "1.0.0",
			minimum:   "1.1.0",
			local:     true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			site := t.TempDir()
			if test.local {
				writeLocalTheme(t, site, test.themeName, test.minimum)
			}
			_, _, err := Load(context.Background(), Request{
				Site: site, Name: test.themeName, Language: "en", Prefix: "/", Version: test.version,
			})
			if err == nil || !strings.Contains(err.Error(), "minimum "+test.minimum) {
				t.Fatalf("incompatible theme accepted: %v", err)
			}
		})
	}
}

func TestInitializedThemeDeclaresTestedCompatibility_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	if err := Init(context.Background(), site, "custom"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(site, "themes", "custom", "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := ParseManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "custom" || manifest.Cress.Minimum != "1.1.0" {
		t.Fatalf("initialized theme manifest = %+v", manifest)
	}
	if _, err := CheckCompatibility(manifest, "1.0.0"); err == nil {
		t.Fatal("scaffold accepted an incompatible Cress version")
	}
	if _, err := CheckCompatibility(manifest, "1.1.0"); err != nil {
		t.Fatalf("scaffold rejected its tested Cress version: %v", err)
	}
}

func writeLocalTheme(t *testing.T, site, name, minimum string) {
	t.Helper()
	root := filepath.Join(site, "themes", name)
	for filename, content := range map[string]string{
		"theme.json":               `{"name":"` + name + `","version":"1.0.0","cress":{"minimum":"` + minimum + `","major":1}}`,
		"templates/page.gohtml":    "Page",
		"templates/landing.gohtml": "Landing",
		"templates/list.gohtml":    "List",
		"templates/404.gohtml":     "Not found",
	} {
		path := filepath.Join(root, filename)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
