package theme

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareAndInstallThemeArchive_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	archivePath := writeThemeArchive(t, site, validThemeArchive())
	prepared, warnings, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "1.2.0", Language: "en",
	})
	if err != nil || len(warnings) != 0 {
		t.Fatalf("warnings=%v error=%v", warnings, err)
	}
	if prepared.Name() != "demo" {
		t.Fatalf("prepared name = %q", prepared.Name())
	}
	if err := Install(context.Background(), prepared, InstallOptions{Site: site}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"theme.json":            validManifest,
		"templates/page.gohtml": "Page",
		"public/site.css":       "body {}",
		"locales/en.toml":       "not_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
	} {
		data, err := os.ReadFile(filepath.Join(site, "themes", "demo", filepath.FromSlash(name)))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, error=%v; want %q", name, data, err, want)
		}
	}
}

func TestInstallRequiresConfirmationAndReplacesWholeTheme_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	old := filepath.Join(site, "themes", "demo")
	if err := os.MkdirAll(filepath.Join(old, "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(old, "old", "keep.txt")
	if err := os.WriteFile(oldFile, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	prepared := prepareValidTheme(t, site)
	if err := Install(context.Background(), prepared, InstallOptions{Site: site}); err == nil ||
		!strings.Contains(err.Error(), "requires interactive confirmation") {
		t.Fatalf("replacement without confirmation returned %v", err)
	}
	if data, err := os.ReadFile(oldFile); err != nil || string(data) != "old" {
		t.Fatalf("unconfirmed replacement changed existing theme: %q, %v", data, err)
	}

	if err := Install(context.Background(), prepared, InstallOptions{
		Site: site,
		ConfirmOverwrite: func(name string) (bool, error) {
			if name != "demo" {
				t.Fatalf("confirmation requested for %q", name)
			}
			return false, nil
		},
	}); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("declined replacement returned %v", err)
	}
	if data, err := os.ReadFile(oldFile); err != nil || string(data) != "old" {
		t.Fatalf("declined replacement changed existing theme: %q, %v", data, err)
	}

	if err := Install(context.Background(), prepared, InstallOptions{
		Site: site, ConfirmOverwrite: func(string) (bool, error) { return true, nil },
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("replacement merged old files: %v", err)
	}
	if _, err := os.Stat(filepath.Join(site, "themes", "demo", "theme.json")); err != nil {
		t.Fatalf("replacement package missing: %v", err)
	}
}

func TestPrepareInstallRejectsUnsafeZipEntry_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	entries := validThemeArchive()
	entries["../outside"] = "unsafe"
	archivePath := writeThemeArchive(t, t.TempDir(), entries)
	if _, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "1.2.0", Language: "en",
	}); err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("unsafe ZIP entry returned %v", err)
	}
}

func TestPrepareInstallRejectsIncompatibleThemeVersion(t *testing.T) {
	archivePath := writeThemeArchive(t, t.TempDir(), validThemeArchive())
	if _, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "0.9.0", Language: "en",
	}); err == nil || !strings.Contains(err.Error(), "requires Cress major") {
		t.Fatalf("incompatible theme returned %v", err)
	}
}

func TestPrepareInstallDownloadsHTTPSArchive_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping HTTPS integration test")
	}
	data := zipThemeArchive(t, validThemeArchive())
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(data)
	}))
	defer server.Close()
	prepared, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: server.URL, Version: "1.2.0", Language: "en",
		Transport: server.Client().Transport,
	})
	if err != nil || prepared.Name() != "demo" {
		t.Fatalf("prepared=%q error=%v", prepared.Name(), err)
	}
}

func TestPrepareInstallRejectsNonHTTPSURL(t *testing.T) {
	if _, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: "http://example.test/theme.zip", Version: "1.2.0",
	}); err == nil || !strings.Contains(err.Error(), "must use HTTPS") {
		t.Fatalf("HTTP URL returned %v", err)
	}
}

func TestParseThemeURL(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		isURL  bool
		err    string
	}{
		{name: "relative path", source: "themes/demo.zip"},
		{name: "absolute path", source: "/tmp/demo.zip"},
		{name: "HTTPS", source: "https://example.test/demo.zip", isURL: true},
		{name: "HTTP", source: "http://example.test/demo.zip", err: "must use HTTPS"},
		{name: "other scheme", source: "ftp://example.test/demo.zip", err: "must use HTTPS"},
		{name: "credentials", source: (&url.URL{
			Scheme: "https", User: url.User("user"), Host: "example.test", Path: "/demo.zip",
		}).String(), err: "credentials"},
		{name: "fragment", source: "https://example.test/demo.zip#part", err: "fragment"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, isURL, err := parseThemeURL(test.source)
			if (err != nil) != (test.err != "") || (err != nil && !strings.Contains(err.Error(), test.err)) ||
				isURL != test.isURL {
				t.Fatalf("isURL=%v error=%v", isURL, err)
			}
		})
	}
}

func TestPrepareInstallRejectsRedirectAwayFromHTTPS_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping HTTPS integration test")
	}
	httpServer := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer httpServer.Close()
	httpsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, httpServer.URL, http.StatusFound)
	}))
	defer httpsServer.Close()
	_, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: httpsServer.URL, Version: "1.2.0", Language: "en",
		Transport: httpsServer.Client().Transport,
	})
	if err == nil || !strings.Contains(err.Error(), "redirects must remain on HTTPS") {
		t.Fatalf("HTTP redirect returned %v", err)
	}
}

func TestReadThemeZipRejectsDuplicateAndSymlinkEntries(t *testing.T) {
	for _, test := range []struct {
		name string
		make func(*testing.T, *zip.Writer)
		want string
	}{
		{
			name: "duplicate path",
			make: func(t *testing.T, writer *zip.Writer) {
				for range 2 {
					file, err := writer.Create("demo/theme.json")
					if err != nil {
						t.Fatal(err)
					}
					if _, err := file.Write([]byte(validManifest)); err != nil {
						t.Fatal(err)
					}
				}
			},
			want: "duplicate path",
		},
		{
			name: "symlink",
			make: func(t *testing.T, writer *zip.Writer) {
				header := &zip.FileHeader{Name: "demo/link"}
				header.SetMode(os.ModeSymlink | 0o777)
				file, err := writer.CreateHeader(header)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.Write([]byte("target")); err != nil {
					t.Fatal(err)
				}
			},
			want: "not a regular file or directory",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var data bytes.Buffer
			writer := zip.NewWriter(&data)
			test.make(t, writer)
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := readThemeZip(context.Background(), data.Bytes()); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("archive returned %v", err)
			}
		})
	}
}

func TestListThemesShowsNamesWithoutValidatingPackages_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	for _, name := range []string{"poppy", "custom", "invalid name"} {
		if err := os.MkdirAll(filepath.Join(site, "themes", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	themes, err := List(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) != 5 {
		t.Fatalf("themes = %+v", themes)
	}
	if themes[0] != (Available{Name: "anemone", Builtin: true}) ||
		themes[1] != (Available{Name: "clover", Builtin: true}) ||
		themes[2] != (Available{Name: "custom", Local: true}) ||
		themes[3] != (Available{Name: "invalid name", Local: true}) ||
		themes[4] != (Available{Name: "poppy", Builtin: true, Local: true}) {
		t.Fatalf("themes = %+v", themes)
	}
}

func TestListThemesRejectsThemeDirectorySymlink_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(site, "themes")); err != nil {
		t.Fatal(err)
	}
	if _, err := List(context.Background(), site); err == nil {
		t.Fatal("themes symlink accepted")
	}
}

func prepareValidTheme(t *testing.T, directory string) PreparedInstall {
	t.Helper()
	archivePath := writeThemeArchive(t, directory, validThemeArchive())
	prepared, _, err := PrepareInstall(context.Background(), InstallRequest{
		Source: archivePath, Version: "1.2.0", Language: "en",
	})
	if err != nil {
		t.Fatal(err)
	}
	return prepared
}

func writeThemeArchive(t *testing.T, directory string, entries map[string]string) string {
	t.Helper()
	name := filepath.Join(directory, "theme.zip")
	if err := os.WriteFile(name, zipThemeArchive(t, entries), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func zipThemeArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for name, content := range entries {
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

func validThemeArchive() map[string]string {
	return map[string]string{
		"demo/theme.json":               validManifest,
		"demo/templates/page.gohtml":    "Page",
		"demo/templates/landing.gohtml": "Landing",
		"demo/templates/list.gohtml":    "List",
		"demo/templates/404.gohtml":     "Not found",
		"demo/locales/en.toml":          "not_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
		"demo/public/site.css":          "body {}",
	}
}
