package generator_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/generator"
	"github.com/cozybadgerde/cress/internal/output"
	"github.com/cozybadgerde/cress/internal/theme"
)

func TestDevelopmentCompatibilityOverrideBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, themeName := range []string{"poppy", "demo"} {
		t.Run(themeName, func(t *testing.T) {
			site := createSite(t, map[string]string{
				"cress.toml":       "[site]\nhost = 'https://example.org'\n[theme]\nname = '" + themeName + "'\n",
				"content/index.md": "+++\ntitle = 'Home'\n+++\nOriginal",
			})
			if themeName == "demo" {
				if err := theme.Init(context.Background(), site, themeName); err != nil {
					t.Fatal(err)
				}
			}
			override := "1.3.0"
			options := generator.BuildOptions{Version: "dev", DevelopmentCompatibilityOverride: &override}
			result, err := generator.BuildWithOptions(context.Background(), site, options)
			if err != nil || len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "development compatibility override") {
				t.Fatalf("development build = %+v, %v", result, err)
			}
			outputPath := filepath.Join(site, "public", "index.html")
			previous, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}
			for _, override = range []string{"1.2.0", "invalid"} {
				if _, err := generator.BuildWithOptions(context.Background(), site, options); err == nil {
					t.Fatalf("development build accepted override %q", override)
				}
				current, err := os.ReadFile(outputPath)
				if err != nil || string(current) != string(previous) {
					t.Fatalf("override %q changed previous output: %v", override, err)
				}
				result, err := generator.BuildWithOptions(context.Background(), site, generator.BuildOptions{
					Version: "1.3.0", DevelopmentCompatibilityOverride: &override,
				})
				if err != nil || len(result.Warnings) != 0 {
					t.Fatalf("release build with override %q = %+v, %v", override, result, err)
				}
			}
		})
	}
}

func TestBuildInitializedTheme(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"cress.toml": "[site]\nhost = 'https://example.org'\npath = '/company/'\n[theme]\nname = 'demo'\n" +
			"[brand]\ncolor = '#123aBc'\nfavicon = '/favicon.svg'\n[brand.logo]\nsrc = '/logo.svg'\nalt = '<Logo>'\n" +
			"[notice]\nmessage = 'Closed. [Hours](/hours/)'\n" +
			"[navigation]\nsocial = [{label = 'Social', url = 'https://social.example/club'}]",
		"content/index.md":   "+++\ntitle = 'Home'\n+++\nBody",
		"content/landing.md": "+++\ntitle = 'Landing'\ntype = 'landing'\n+++",
		"content/list.md":    "+++\ntitle = 'List'\ntype = 'list'\n[list]\norder = 'title'\n+++",
	})
	if err := theme.Init(context.Background(), site, "demo"); err != nil {
		t.Fatal(err)
	}
	if err := theme.Init(context.Background(), site, "demo"); err == nil {
		t.Fatal("existing target overwritten")
	}
	result, err := generator.BuildVersion(context.Background(), site, "dev")
	if err != nil || len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "baseline") {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	data, err := os.ReadFile(filepath.Join(site, "public", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`href="/company/themes/demo/site.css"`, `name="theme-color" content="#123aBc"`,
		`rel="icon" href="/company/favicon.svg"`, `src="/company/logo.svg" alt="&lt;Logo&gt;"`,
		`<nav aria-label="Social media"><ul><li><a href="https://social.example/club">Social</a></li></ul></nav>`,
		`<div class="site-notice"><p>Closed. <a href="/company/hours/">Hours</a></p></div>`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q in %s", want, data)
		}
	}
	notFound, err := os.ReadFile(filepath.Join(site, "public", "404.html"))
	if err != nil || !strings.Contains(string(notFound), `<div class="site-notice"><p>Closed. <a href="/company/hours/">Hours</a></p></div>`) {
		t.Fatalf("notice missing from initialized theme's 404 page: %s, %v", notFound, err)
	}
	for _, private := range []string{
		"themes/demo/theme.json", "themes/demo/templates/page.gohtml",
		"themes/demo/templates/404.gohtml", "themes/demo/locales/en.toml",
	} {
		if _, err := os.Lstat(filepath.Join(site, "public", private)); !os.IsNotExist(err) {
			t.Errorf("private file published: %s %v", private, err)
		}
	}
	css, err := os.ReadFile(filepath.Join(site, "public", "themes", "demo", "site.css"))
	if err != nil || len(css) == 0 {
		t.Fatalf("public CSS missing: %v", err)
	}
}

func TestBuildSocialWithOlderTheme(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"cress.toml": "[site]\nhost = 'https://example.org'\n[profile]\nname = 'Club'\n" +
			"[notice]\nmessage = 'Closed for holidays.'\n" +
			"[theme]\nname = 'legacy'\n[navigation]\nsocial = [{label = 'Social', url = 'https://social.example/club'}]\n",
		"content/index.md":              "+++\ntitle = 'Home'\n+++",
		"themes/legacy/theme.json":      `{"name":"legacy","version":"1.0.0","cress":{"minimum":"1.2.0","major":1}}`,
		"themes/legacy/locales/en.toml": "not_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
		"themes/legacy/templates/page.gohtml": `{{with .StructuredData}}<script type="application/ld+json">{{.}}</script>{{end}}` +
			`<h1>{{.Title}}</h1>`,
		"themes/legacy/templates/landing.gohtml": "<h1>{{.Title}}</h1>",
		"themes/legacy/templates/list.gohtml":    "<h1>{{.Title}}</h1>",
		"themes/legacy/templates/404.gohtml":     "<h1>{{.Title}}</h1>",
	})
	if _, err := generator.Build(context.Background(), site); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(site, "public", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, `"name":"Club"`) || strings.Contains(html, `"sameAs"`) || strings.Contains(html, "Closed for holidays.") ||
		strings.Contains(html, `<a href="https://social.example/club"`) {
		t.Fatalf("older theme output = %s", html)
	}
}

func TestBuildAndPreviewReportLabelFallbacks(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"cress.toml":       "[site]\ntitle = 'unknown'\nhost = 'https://example.org'\nlanguage = 'es'\n[theme]\nname = 'demo'",
		"content/index.md": "+++\ntitle = 'Home'\n+++",
		"content/about.md": "+++\ntitle = 'About'\n+++",
	})
	if err := theme.Init(context.Background(), site, "demo"); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"locales/en.toml":       "more = 'More'\nnot_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
		"locales/es.toml":       "home = 'Inicio'\nnot_found_title = ' '\nempty_optional = ''\n",
		"templates/page.gohtml": `<p>{{label "more"}} {{label .Site.Title}} {{label "empty_optional"}}</p>`,
	} {
		if err := os.WriteFile(filepath.Join(site, "themes", "demo", name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result, err := generator.BuildVersion(context.Background(), site, "1.3.0")
	if err != nil {
		t.Fatal(err)
	}
	checkWarnings := func(warnings []string) {
		t.Helper()
		if len(warnings) != 4 {
			t.Fatalf("fallback warnings = %v", warnings)
		}
		for _, key := range []string{"more", "unknown", "not_found_title", "not_found_message"} {
			if strings.Count(strings.Join(warnings, "\n"), `label "`+key+`"`) != 1 {
				t.Errorf("missing or repeated warning for %q: %v", key, warnings)
			}
		}
	}
	checkWarnings(result.Warnings)
	checkPage := func(root string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, "index.html"))
		if err != nil || !strings.Contains(string(data), "More [missing label: unknown]") {
			t.Fatalf("fallback output = %s, %v", data, err)
		}
	}
	checkPage(filepath.Join(site, "public"))
	session, err := output.NewSession(site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()
	result, err = generator.BuildPreview(context.Background(), generator.PreviewRequest{Version: "1.3.0", Session: session})
	if err != nil {
		t.Fatal(err)
	}
	checkWarnings(result.Warnings)
	checkPage(filepath.Join(session.Directory(), "public"))

	page := filepath.Join(site, "themes", "demo", "templates", "page.gohtml")
	if err := os.WriteFile(page, []byte(`{{label .Site.Title}}{{asset "missing.css"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err = generator.BuildVersion(context.Background(), site, "1.3.0")
	if err == nil || !strings.Contains(strings.Join(result.Warnings, "\n"), `label "unknown"`) {
		t.Fatalf("failed build lost fallback warning: %+v, %v", result, err)
	}
	checkPage(filepath.Join(site, "public"))
}

func TestThemeErrorsPreserveOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, kind := range []string{
		"missing", "manifest", "incompatible", "name", "template", "locale",
		"asset", "symlink", "parent-symlink",
	} {
		t.Run(kind, func(t *testing.T) {
			site := createSite(t, map[string]string{
				"cress.toml":       "[site]\nhost = 'https://example.org'\nlanguage = 'en-US'\n[theme]\nname = 'demo'",
				"content/index.md": "+++\ntitle = 'Home'\n+++",
				"public/keep.txt":  "previous",
			})
			if kind != "missing" {
				if err := theme.Init(context.Background(), site, "demo"); err != nil {
					t.Fatal(err)
				}
				write := func(name, value string) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(site, "themes", "demo", name), []byte(value), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				switch kind {
				case "manifest":
					write("theme.json", `{"name":null}`)
				case "incompatible":
					write("theme.json", `{"name":"demo","version":"1.0.0","cress":{"minimum":"1.4.0","major":1}}`)
				case "name":
					write("theme.json", `{"name":"other","version":"1.0.0","cress":{"minimum":"1.0.0","major":1}}`)
				case "template":
					write("templates/list.gohtml", `{{missing}}`)
				case "locale":
					write("locales/en-US.toml", "not_found_title = [\n")
				case "asset":
					write("templates/page.gohtml", `{{asset "../theme.json"}}`)
				case "symlink":
					if err := os.Symlink("theme.json", filepath.Join(site, "themes", "demo", "private-link")); err != nil {
						t.Fatal(err)
					}
				case "parent-symlink":
					if err := os.Rename(filepath.Join(site, "themes"), filepath.Join(site, "real-themes")); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink("real-themes", filepath.Join(site, "themes")); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := generator.BuildVersion(context.Background(), site, "1.3.0"); err == nil {
				t.Fatal("invalid local theme accepted")
			}
			previous, err := os.ReadFile(filepath.Join(site, "public", "keep.txt"))
			if err != nil || string(previous) != "previous" {
				t.Fatalf("previous output changed: %s %v", previous, err)
			}
		})
	}
}

func TestExactThemeLabelsAndAssetCollisions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, collision := range []bool{false, true} {
		site := createSite(t, map[string]string{
			"cress.toml":       "[site]\nhost = 'https://example.org'\n[theme]\nname = 'demo'",
			"content/index.md": "+++\ntitle = 'Home'\n+++",
		})
		if err := theme.Init(context.Background(), site, "demo"); err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string]string{
			"locales/en.toml":       "more = '<More>'\nhome = 'Home'\nnot_found_title = 'Page not found'\nnot_found_message = 'Missing'\n",
			"templates/page.gohtml": `<p>{{label "more"}}</p>`,
		} {
			if err := os.WriteFile(filepath.Join(site, "themes", "demo", name), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if collision {
			if err := os.MkdirAll(filepath.Join(site, "static", "themes", "demo"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(site, "static", "themes", "demo", "site.css"), []byte("other"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		_, err := generator.BuildVersion(context.Background(), site, "1.3.0")
		if collision {
			if err == nil || !strings.Contains(err.Error(), "collision") || !strings.Contains(err.Error(), "theme demo/public/site.css") {
				t.Fatalf("collision=%v", err)
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(site, "public", "index.html"))
			if err != nil || string(data) != "<p>&lt;More&gt;</p>" {
				t.Fatalf("label not escaped: %s %v", data, err)
			}
		}
	}
}
