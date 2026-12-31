package theme

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type privateFileFS struct {
	fs.FS
	private  map[string]bool
	openErr  error
	closeErr error
}

func (source privateFileFS) Open(name string) (fs.File, error) {
	if source.private[name] && source.openErr != nil {
		return nil, source.openErr
	}
	file, err := source.FS.Open(name)
	if err != nil || !source.private[name] {
		return file, err
	}
	return privateFile{File: file, closeErr: source.closeErr}, nil
}

type privateFile struct {
	fs.File
	closeErr error
}

func (file privateFile) Read([]byte) (int, error) {
	return 0, errors.New("private file body must not be read")
}

func (file privateFile) Close() error {
	return errors.Join(file.File.Close(), file.closeErr)
}

const validManifest = `{"name":"demo","version":"1.2.3","cress":{"minimum":"1.0.0","major":1}}`

func TestManifestAndCompatibility(t *testing.T) {
	t.Setenv("CRESS_DEV_COMPAT_VERSION", "invalid")
	manifest, warnings, err := ParseManifest([]byte(validManifest))
	if err != nil || len(warnings) != 0 {
		t.Fatalf("manifest=%+v warnings=%v err=%v", manifest, warnings, err)
	}
	for _, test := range []struct {
		version string
		valid   bool
	}{
		{"dev", true}, {"v1.0.0", true}, {"1.2.0", true}, {"1.0.0+build", true},
		{"1.0.0-rc.1", false}, {"2.0.0", false}, {"0.9.0", false}, {"junk", false},
	} {
		warnings, err := CheckCompatibility(manifest, test.version, nil)
		if (err == nil) != test.valid || (len(warnings) == 1) != (test.version == "dev") {
			t.Errorf("version=%s warnings=%v error=%v", test.version, warnings, err)
		}
	}
	manifest.Cress.Minimum = "1.3.0"
	if warnings, err := CheckCompatibility(manifest, "dev", nil); err != nil ||
		len(warnings) != 1 || !strings.Contains(warnings[0], "1.3.0") {
		t.Fatalf("development runtime rejected its compatibility baseline: %v, %v", warnings, err)
	}
	manifest.Cress.Minimum = "1.3.1"
	if _, err := CheckCompatibility(manifest, "dev", nil); err == nil {
		t.Fatal("development runtime accepted a theme newer than its compatibility baseline")
	}
	for _, source := range []string{
		`{`, `null`, `{}`, strings.Replace(validManifest, `"major":1`, `"major":2`, 1),
		strings.Replace(validManifest, `"1.2.3"`, `"01.2.3"`, 1),
		strings.Replace(validManifest, `"1.2.3"`, `"1.2.3-01"`, 1),
		strings.Replace(validManifest, `"demo"`, `"../demo"`, 1),
	} {
		if _, _, err := ParseManifest([]byte(source)); err == nil {
			t.Errorf("accepted %s", source)
		}
	}
	_, warnings, err = ParseManifest([]byte(strings.Replace(validManifest, `"major":1`, `"major":1,"future":true`, 1)))
	if err != nil || len(warnings) != 1 {
		t.Fatalf("unknown field warnings=%v err=%v", warnings, err)
	}
}

func TestDevelopmentCompatibilityOverride(t *testing.T) {
	manifest := Manifest{Name: "demo", Cress: Compatibility{Major: 1, Minimum: "1.3.0"}}
	for _, test := range []struct {
		name, override, runtime, wantWarning, wantError string
	}{
		{"matching", "1.3.0", "dev", "1.3.0 (development compatibility override)", ""},
		{"newer with metadata", "1.4.0+build", "dev", "1.4.0+build (development compatibility override)", ""},
		{"older", "1.2.0", "dev", "1.2.0 (development compatibility override)", "requires Cress"},
		{"prerelease", "1.3.0-rc.1", "dev", "1.3.0-rc.1 (development compatibility override)", "requires Cress"},
		{"other major", "2.0.0", "dev", "2.0.0 (development compatibility override)", "requires Cress"},
		{"empty", "", "dev", "", "development compatibility override"},
		{"invalid", "not-a-version", "dev", "", "development compatibility override"},
		{"short", "1.3", "dev", "", "development compatibility override"},
		{"prefix", "v1.3.0", "dev", "", "development compatibility override"},
		{"whitespace", " 1.3.0 ", "dev", "", "development compatibility override"},
		{"release ignores invalid", "invalid", "1.3.0", "", ""},
		{"release ignores empty", "", "1.3.0", "", ""},
		{"release ignores valid", "2.0.0", "1.3.0", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			warnings, err := CheckCompatibility(manifest, test.runtime, &test.override)
			if (err != nil) != (test.wantError != "") ||
				(err != nil && !strings.Contains(err.Error(), test.wantError)) {
				t.Fatalf("error = %v, want %q", err, test.wantError)
			}
			if test.wantWarning == "" {
				if len(warnings) != 0 {
					t.Fatalf("unexpected warnings: %v", warnings)
				}
			} else if len(warnings) != 1 || !strings.Contains(warnings[0], test.wantWarning) {
				t.Fatalf("warnings = %v, want %q", warnings, test.wantWarning)
			}
		})
	}
}

func TestManifestUnknownCaseVariantsDoNotOverrideKnownFields(t *testing.T) {
	source := `{"name":"demo","Name":"other","version":"1.2.3","Version":null,` +
		`"cress":{"minimum":"1.0.0","Minimum":null,"major":1,"Major":2}}`
	manifest, warnings, err := ParseManifest([]byte(source))
	if err != nil || len(warnings) != 4 || manifest.Name != "demo" ||
		manifest.Version != "1.2.3" || manifest.Cress.Minimum != "1.0.0" || manifest.Cress.Major != 1 {
		t.Fatalf("unknown fields affected known values: %+v, %v, %v", manifest, warnings, err)
	}
}

func TestLabelFallbacks(t *testing.T) {
	files := fstest.MapFS{
		"theme.json":               {Data: []byte(validManifest)},
		"templates/page.gohtml":    {Data: []byte("page")},
		"templates/landing.gohtml": {Data: []byte("landing")},
		"templates/list.gohtml":    {Data: []byte("list")},
		"templates/404.gohtml":     {Data: []byte("404")},
		"locales/en.toml": {Data: []byte(
			"translated = 'English'\nempty_optional = 'English'\nnot_found_title = 'Not found'\nnot_found_message = ''\n",
		)},
		"locales/es.toml": {Data: []byte(
			"translated = 'Espanol'\nempty_optional = ''\nnot_found_title = ' '\n",
		)},
	}
	pkg, _, err := loadPackage(context.Background(), files, Request{Name: "demo", Language: "es"})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		key, value string
	}{
		{"translated", "Espanol"},
		{"empty_optional", ""},
		{"not_found_title", "Not found"},
		{"not_found_message", "[missing label: not_found_message]"},
		{"unknown", "[missing label: unknown]"},
	} {
		value, err := pkg.Label(test.key)
		if err != nil || value != test.value {
			t.Errorf("label %q = %q, %v; want %q", test.key, value, err, test.value)
		}
	}
	if _, err := pkg.Label("unknown"); err != nil {
		t.Fatal(err)
	}
	warnings := strings.Join(pkg.Warnings(), "\n")
	if len(pkg.Warnings()) != 3 || !strings.Contains(warnings, `not_found_title`) ||
		!strings.Contains(warnings, "using English") || !strings.Contains(warnings, "using a placeholder") {
		t.Fatalf("fallback diagnostics: %s", warnings)
	}
	for _, name := range []string{"en", "es"} {
		t.Run("invalid "+name, func(t *testing.T) {
			original := files["locales/"+name+".toml"]
			files["locales/"+name+".toml"] = &fstest.MapFile{Data: []byte("broken = [")}
			defer func() { files["locales/"+name+".toml"] = original }()
			if _, _, err := loadPackage(context.Background(), files, Request{Language: "es"}); err == nil {
				t.Fatal("invalid locale accepted")
			}
		})
	}
}

func TestPackageHelpersAndBoundaries(t *testing.T) {
	files := fstest.MapFS{
		"theme.json":               {Data: []byte(validManifest)},
		"templates/page.gohtml":    {Data: []byte(`{{label "more"}}`)},
		"templates/landing.gohtml": {Data: []byte(`Landing`)},
		"templates/list.gohtml":    {Data: []byte(`List`)},
		"templates/404.gohtml":     {Data: []byte(`404`)},
		"public/css/site.css":      {Data: []byte("unchanged")},
		"private.txt":              {Data: []byte("private")},
		"locales/en.toml": {Data: []byte(
			"more = '<More>'\nnot_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
		)},
	}
	pkg, _, err := loadPackage(context.Background(), files, Request{Name: "demo", Language: "en", Prefix: "/company/"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.Assets) != 1 || string(pkg.Assets[0].Data) != "unchanged" ||
		pkg.Assets[0].Path != "themes/demo/css/site.css" {
		t.Fatalf("assets=%+v", pkg.Assets)
	}
	if value, err := pkg.AssetURL("css/site.css"); err != nil || value != "/company/themes/demo/css/site.css" {
		t.Fatalf("asset=%s err=%v", value, err)
	}
	if value, err := pkg.Label("more"); err != nil || value != "<More>" {
		t.Fatalf("label=%s err=%v", value, err)
	}
	for _, name := range []string{"../private.txt", "private.txt", "/css/site.css", `css\site.css`} {
		if _, err := pkg.AssetURL(name); err == nil {
			t.Errorf("private/invalid asset accepted: %s", name)
		}
	}
	if value, err := pkg.Label("missing"); err != nil || value != "[missing label: missing]" || len(pkg.Warnings()) != 1 {
		t.Fatalf("missing label: %q, warnings=%v, error=%v", value, pkg.Warnings(), err)
	}
	pkg, _, err = loadPackage(context.Background(), files, Request{Name: "demo", Language: "en-US", Prefix: "/"})
	if err != nil {
		t.Fatal(err)
	}
	if value, err := pkg.Label("more"); err != nil || value != "<More>" || len(pkg.Warnings()) != 1 {
		t.Fatalf("regional fallback: %q, warnings=%v, error=%v", value, pkg.Warnings(), err)
	}
	for _, value := range []string{`more = 1`, "[more]\ntext = 'nested'"} {
		files["locales/en-US.toml"] = &fstest.MapFile{Data: []byte(value)}
		if _, _, err := loadPackage(context.Background(), files, Request{Language: "en-US"}); err == nil {
			t.Errorf("accepted non-text labels: %s", value)
		}
	}
	delete(files, "locales/en-US.toml")
	delete(files, "templates/404.gohtml")
	if _, _, err := loadPackage(context.Background(), files, Request{}); err == nil {
		t.Fatal("theme without required 404 template accepted")
	}
	files["templates/404.gohtml"] = &fstest.MapFile{Data: []byte("404")}
	delete(files, "templates/list.gohtml")
	if _, _, err := loadPackage(context.Background(), files, Request{}); err == nil {
		t.Fatal("incomplete theme accepted")
	}
}

func TestPreparePackageBuildsDeterministicContentsFromSnapshot(t *testing.T) {
	request := Request{Name: "demo", Language: "en", Prefix: "/company/"}
	files := themeFiles{
		"theme.json":               []byte(validManifest),
		"templates/page.gohtml":    []byte("Page"),
		"templates/landing.gohtml": []byte("Landing"),
		"templates/list.gohtml":    []byte("List"),
		"templates/404.gohtml":     []byte("404"),
		"public/z.css":             []byte("z"),
		"public/a.css":             []byte("a"),
		"locales/en.toml":          []byte("more = 'More'"),
		"private/source.txt":       []byte("not published"),
	}
	pkg, warnings, err := preparePackage(files, request)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("warnings=%v err=%v", warnings, err)
	}
	if len(pkg.Templates) != 4 || len(pkg.Assets) != 2 ||
		pkg.Assets[0].Path != "themes/demo/a.css" || string(pkg.Assets[0].Data) != "a" ||
		pkg.Assets[1].Path != "themes/demo/z.css" || string(pkg.Assets[1].Data) != "z" {
		t.Fatalf("package contents are incomplete or unordered: %+v", pkg)
	}
	if value, err := pkg.AssetURL("a.css"); err != nil || value != "/company/themes/demo/a.css" {
		t.Fatalf("asset URL=%q err=%v", value, err)
	}
}

func TestPreparePackageRejectsSelectedNameMismatch(t *testing.T) {
	request := Request{Name: "selected"}
	files := themeFiles{
		"theme.json":               []byte(strings.Replace(validManifest, `"demo"`, `"other"`, 1)),
		"templates/page.gohtml":    []byte("Page"),
		"templates/landing.gohtml": []byte("Landing"),
		"templates/list.gohtml":    []byte("List"),
		"templates/404.gohtml":     []byte("404"),
	}
	if _, _, err := preparePackage(files, request); err == nil ||
		!strings.Contains(err.Error(), `does not match selected name "selected"`) {
		t.Fatalf("selected-theme identity mismatch accepted: %v", err)
	}
}

func TestPackageValidatesPrivateFilesWithoutReadingBodies(t *testing.T) {
	files := fstest.MapFS{
		"theme.json":               {Data: []byte(validManifest)},
		"templates/page.gohtml":    {Data: []byte("Page")},
		"templates/landing.gohtml": {Data: []byte("Landing")},
		"templates/list.gohtml":    {Data: []byte("List")},
		"templates/404.gohtml":     {Data: []byte("404")},
		"public/site.css":          {Data: []byte("unchanged")},
		"locales/en.toml":          {Data: []byte("more = 'More'\nnot_found_title = 'Page not found'\nnot_found_message = 'Missing'")},
		"locales/de.toml":          {Data: []byte("unused")},
		"templates/design.txt":     {Data: []byte("private")},
		"originals/image.png":      {Data: []byte("private")},
	}
	private := map[string]bool{
		"locales/de.toml": true, "templates/design.txt": true, "originals/image.png": true,
	}
	for _, test := range []struct {
		name     string
		openErr  error
		closeErr error
	}{
		{name: "unused bodies are not read"},
		{name: "unreadable private file", openErr: fs.ErrPermission},
		{name: "private close failure", closeErr: errors.New("close failed")},
	} {
		t.Run(test.name, func(t *testing.T) {
			pkg, _, err := loadPackage(context.Background(), privateFileFS{
				FS: files, private: private, openErr: test.openErr, closeErr: test.closeErr,
			}, Request{Name: "demo", Language: "en", Prefix: "/"})
			wantErr := errors.Join(test.openErr, test.closeErr)
			if wantErr != nil {
				if err == nil || !strings.Contains(err.Error(), "locales/de.toml") ||
					!strings.Contains(err.Error(), wantErr.Error()) {
					t.Fatalf("private file failure lost: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(pkg.Templates) != 4 || pkg.Templates["page.gohtml"] != "Page" ||
				len(pkg.Assets) != 1 || string(pkg.Assets[0].Data) != "unchanged" {
				t.Fatalf("generation inputs changed: %+v", pkg)
			}
			if label, err := pkg.Label("more"); err != nil || label != "More" {
				t.Fatalf("selected locale changed: %q, %v", label, err)
			}
		})
	}
}
