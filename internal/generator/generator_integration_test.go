package generator_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/content"
	"github.com/cozybadgerde/cress/internal/generator"
	"github.com/cozybadgerde/cress/internal/output"
)

func createSite(t *testing.T, sources map[string]string) string {
	t.Helper()
	site := t.TempDir()
	if err := os.Mkdir(filepath.Join(site, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range sources {
		filename := filepath.Join(site, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return site
}

func TestBuildSite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"content/index.md":       "+++\ntitle = '<Home>'\nextra = 'warn'\n+++\nWelcome",
		"content/about.md":       "+++\ndraft = true\n+++\nPrivate duplicate",
		"content/about/index.md": "+++\ntitle = 'About'\n+++\n**About us**",
		"content/blog/first.md":  "+++\ntitle = 'First'\n+++\n<script>trusted()</script>",
		"content/draft.md":       "+++\ndraft = true\n+++\nPrivate body",
		"content/ignored.MD":     "Not a lowercase Markdown file",
		"content/photo.jpg":      "Private outside an asset directory",
		"cress.toml":             "[theme.custom]\nprivate = 'configuration'",
		"themes/private.gohtml":  "private template",
		"static/shared.txt":      "shared static file",
	})
	result, err := generator.Build(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	if result.Pages != 4 || len(result.Warnings) != 3 ||
		!strings.Contains(result.Warnings[0], `unknown frontmatter field "extra"`) ||
		!strings.Contains(result.Warnings[2], "development runtime") {
		t.Fatalf("unexpected result: %+v", result)
	}
	var published []string
	err = filepath.WalkDir(filepath.Join(site, "public"), func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			relative, err := filepath.Rel(filepath.Join(site, "public"), name)
			if err != nil {
				return err
			}
			published = append(published, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(published)
	if !slices.Equal(published, []string{".cress-output.json", "404.html", "about/index.html", "blog/first/index.html", "index.html", "robots.txt", "shared.txt", "themes/poppy/site.css"}) {
		t.Fatalf("unexpected published files: %v", published)
	}
	notFound, err := os.ReadFile(filepath.Join(site, "public", "404.html"))
	if err != nil || !strings.Contains(string(notFound), `<html lang="en">`) ||
		!strings.Contains(string(notFound), "<h1>Page not found</h1>") {
		t.Fatalf("unexpected not-found page: %s, %v", notFound, err)
	}
	home, err := os.ReadFile(filepath.Join(site, "public", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(home), "<h1>&lt;Home&gt;</h1>") ||
		!strings.Contains(string(home), "<p>Welcome</p>") {
		t.Fatalf("unexpected home output:\n%s", home)
	}
	first, err := os.ReadFile(filepath.Join(site, "public", "blog", "first", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "<script>trusted()</script>") {
		t.Fatal("trusted HTML was not preserved")
	}
}

func TestBuildSiteSnippets(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"content/index.md":   "+++\ntitle = 'Home'\n+++\nWelcome",
		"snippets/head.html": `<meta name="site-snippet">`,
		"snippets/end.html":  `<script>finish()</script>`,
		"cress.toml": `[snippets]
head = ["snippets/head.html"]
body_end = ["snippets/end.html"]
`,
	})
	if _, err := generator.Build(context.Background(), site); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "404.html"} {
		document, err := os.ReadFile(filepath.Join(site, "public", name))
		if err != nil {
			t.Fatal(err)
		}
		html := string(document)
		headEnd := strings.Index(html, "</head>")
		bodyEnd := strings.Index(html, "</body>")
		headSnippet := strings.Index(html, `<meta name="site-snippet">`)
		endSnippet := strings.Index(html, "<script>finish()</script>")
		if headSnippet < 0 || headSnippet >= headEnd || endSnippet < 0 || endSnippet >= bodyEnd {
			t.Fatalf("%s missing snippets in required locations:\n%s", name, html)
		}
	}
	for _, name := range []string{"snippets/head.html", "snippets/end.html"} {
		if _, err := os.Lstat(filepath.Join(site, "public", name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("snippet source %s was separately published: %v", name, err)
		}
	}
}

func TestBuildAndPreviewPreserveComplexSnippets(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	head := `<!-- analytics --><script>const text = "</head>";</script>`
	style := `<style>.example::after { content: "</head>"; }</style>`
	footer := `<!-- footer --><script>const text = "</body>";</script>`
	site := createSite(t, map[string]string{
		"content/index.md":         "+++\ntitle = 'Home'\n+++",
		"snippets/head.html":       head,
		"snippets/style.html":      style,
		"snippets/footer.html":     footer,
		"static/css/overrides.css": "body { color: black; }",
		"cress.toml": `[site]
host = "https://example.org"
[snippets]
head = ["snippets/head.html", "snippets/style.html"]
body_end = ["snippets/footer.html"]
[styles]
custom = ["static/css/overrides.css"]
`,
	})
	if _, err := generator.BuildVersion(context.Background(), site, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	checkOutput := func(root string) {
		t.Helper()
		for _, name := range []string{"index.html", "404.html"} {
			data, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			document := string(data)
			first, second, last := strings.Index(document, head), strings.Index(document, style), strings.Index(document, footer)
			if first < 0 || second <= first || last <= second ||
				!strings.Contains(document, `href="/css/overrides.css"`) {
				t.Fatalf("%s changed or misplaced snippets and stylesheet:\n%s", name, document)
			}
		}
	}
	checkOutput(filepath.Join(site, "public"))

	session, err := output.NewSession(site)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := generator.BuildPreview(context.Background(), generator.PreviewRequest{
		Version: "1.2.0", IncludeSnippets: true, Session: session,
	}); err != nil {
		t.Fatal(err)
	}
	checkOutput(filepath.Join(session.Directory(), "public"))
}

func TestBuildSiteCustomStylesheets(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"content/index.md": "+++\ntitle = 'Home'\n+++\nWelcome",
		"cress.toml": `[site]
path = '/company/'
[brand]
color = '#000000'
[styles]
custom = ['static/css/syntax.css', 'static/css/overrides.css']
`,
		"static/css/syntax.css":    "code { color: red; }\n",
		"static/css/overrides.css": "body { margin: 0; }\n",
	})
	if _, err := generator.Build(context.Background(), site); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "404.html"} {
		document, err := os.ReadFile(filepath.Join(site, "public", name))
		if err != nil {
			t.Fatal(err)
		}
		html := string(document)
		themeStylesheet := strings.Index(html, `href="/company/themes/poppy/site.css"`)
		brandStyleEnd := strings.Index(html, "</style>")
		first := strings.Index(html, `href="/company/css/syntax.css"`)
		second := strings.Index(html, `href="/company/css/overrides.css"`)
		headEnd := strings.Index(html, "</head>")
		if themeStylesheet < 0 || brandStyleEnd < themeStylesheet ||
			first <= brandStyleEnd || second <= first || second >= headEnd {
			t.Fatalf("%s stylesheets are missing or out of order:\n%s", name, html)
		}
	}
	for name, want := range map[string]string{
		"syntax.css":    "code { color: red; }\n",
		"overrides.css": "body { margin: 0; }\n",
	} {
		data, err := os.ReadFile(filepath.Join(site, "public", "css", name))
		if err != nil || string(data) != want {
			t.Fatalf("published stylesheet %s = %q, %v", name, data, err)
		}
	}
}

func TestBuildMissingCustomStylesheet(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"cress.toml":       "[styles]\ncustom = ['static/css/missing.css']",
		"content/index.md": "+++\ntitle = 'Home'\n+++",
	})
	if _, err := generator.Build(context.Background(), site); err == nil ||
		!strings.Contains(err.Error(), "styles.custom[0]") ||
		!strings.Contains(err.Error(), "static/css/missing.css") {
		t.Fatalf("missing stylesheet error = %v", err)
	}
}

func TestBuildErrorsDoNotCreateOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, source := range []string{
		"Body without a title",
		"+++\ntitle = [\n+++",
		"+++\ntitle = 1\ndraft = true\n+++",
	} {
		t.Run(source, func(t *testing.T) {
			site := createSite(t, map[string]string{
				"content/a-valid.md": "+++\ntitle = 'Valid'\n+++\nPrepared first",
				"content/z-error.md": source,
			})
			if _, err := generator.Build(context.Background(), site); err == nil {
				t.Fatal("invalid source accepted")
			}
			if _, err := os.Lstat(filepath.Join(site, "public")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("output created despite invalid source: %v", err)
			}
		})
	}
}

func TestBuildRejectsNonSites(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	parent := t.TempDir()
	if err := os.WriteFile(filepath.Join(parent, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(parent, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, directory, want string
	}{
		{"missing directory", "missing", `site directory "missing" does not exist`},
		{"file", "file", `"file" is not a directory`},
		{"no content folder", "empty", `"empty" is not a Cress site (no content/ folder)`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(parent)
			_, err := generator.Build(context.Background(), tc.directory)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if _, err := os.Lstat(filepath.Join(parent, "empty", ".cress")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("rejected site has writer state: %v", err)
			}
		})
	}
}

func TestBuildReportsAllFileErrors(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"content/b-frontmatter.md":           "+++\ntitle = [\n+++",
		"content/b-frontmatter.assets/a.txt": "asset of an invalid page",
		"content/a-link.md":                  "+++\ntitle = 'Link'\n+++\n[Broken](missing.md)",
		"content/c-valid.md":                 "+++\ntitle = 'Valid'\n+++\n[Invalid page](b-frontmatter.md)",
		"content/posts/d-title.md":           "Body without a title",
	})
	_, err := generator.Build(context.Background(), site)
	var fileErrs content.FileErrors
	if !errors.As(err, &fileErrs) {
		t.Fatalf("error = %v, want content.FileErrors", err)
	}
	var sources []string
	for _, fileErr := range fileErrs {
		sources = append(sources, fileErr.Source)
	}
	want := []string{"content/a-link.md", "content/b-frontmatter.md", "content/posts/d-title.md"}
	if !slices.Equal(sources, want) {
		t.Fatalf("sources = %q, want %q\n%v", sources, want, err)
	}
	if !strings.HasPrefix(err.Error(), "3 content files have errors\n") {
		t.Fatalf("message = %q", err)
	}
}

func TestBuildErrorsPreservePreviousOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"content/index.md":  "+++\ntitle = 123\n+++",
		"public/index.html": "previous successful output",
	})
	if _, err := generator.Build(context.Background(), site); err == nil {
		t.Fatal("invalid input accepted")
	}
	previous, err := os.ReadFile(filepath.Join(site, "public", "index.html"))
	if err != nil || string(previous) != "previous successful output" {
		t.Fatalf("previous output changed: %q, %v", previous, err)
	}
}

func TestBuildCollisions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, pair := range [][2]string{
		{"about.md", "about/index.md"},
		{"About.md", "about/index.md"},
		{"café.md", "cafe\u0301/index.md"},
		{"index.md", "index.html.md"},
	} {
		t.Run(strings.Join(pair[:], " and "), func(t *testing.T) {
			site := createSite(t, map[string]string{
				"content/" + pair[0]: "+++\ntitle = 'First'\n+++",
				"content/" + pair[1]: "+++\ntitle = 'Second'\n+++",
			})
			_, err := generator.Build(context.Background(), site)
			if err == nil || !strings.Contains(err.Error(), "collision") ||
				!strings.Contains(err.Error(), "content/"+pair[0]) ||
				!strings.Contains(err.Error(), "content/"+pair[1]) {
				t.Fatalf("error = %v, want collision with both sources", err)
			}
			if _, err := os.Lstat(filepath.Join(site, "public")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("output created despite collision: %v", err)
			}
		})
	}
}

func TestBuildNotFoundPageCollision(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{
		"content/index.md": "+++\ntitle = 'Home'\n+++\nWelcome",
		"static/404.html":  "site-owned file",
	})
	_, err := generator.Build(context.Background(), site)
	if err == nil || !strings.Contains(err.Error(), "collision") ||
		!strings.Contains(err.Error(), "generated 404.html") ||
		!strings.Contains(err.Error(), "static/404.html") {
		t.Fatalf("error = %v, want collision between generated and site-owned files", err)
	}
	if _, err := os.Lstat(filepath.Join(site, "public")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("output created despite collision: %v", err)
	}
}

func TestBuildRefusesContentSymlinks(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, kind := range []string{"root", "file", "directory", "dangling"} {
		t.Run(kind, func(t *testing.T) {
			site := t.TempDir()
			outside := createSite(t, map[string]string{"content/secret.md": "+++\ntitle = 'Secret'\n+++"}) // #nosec G101 -- fixture text, not a credential
			if kind == "root" {
				if err := os.Symlink(filepath.Join(outside, "content"), filepath.Join(site, "content")); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(filepath.Join(site, "content"), 0o755); err != nil {
					t.Fatal(err)
				}
				target := filepath.Join(outside, "content", "secret.md")
				switch kind {
				case "directory":
					target = filepath.Join(outside, "content")
				case "dangling":
					target = filepath.Join(outside, "absent")
				}
				if err := os.Symlink(target, filepath.Join(site, "content", "link.md")); err != nil {
					t.Fatal(err)
				}
			}
			_, err := generator.Build(context.Background(), site)
			if err == nil || !strings.Contains(err.Error(), "symlink") {
				t.Fatalf("error = %v, want explicit symlink refusal", err)
			}
			if _, err := os.Lstat(filepath.Join(site, "public")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("output created despite unsafe content: %v", err)
			}
		})
	}
}

func TestBuildMissingContentAndCancellation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	if _, err := generator.Build(context.Background(), t.TempDir()); err == nil {
		t.Fatal("missing content directory accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	site := createSite(t, nil)
	if _, err := generator.Build(ctx, site); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want cancellation", err)
	}
	if _, err := os.Lstat(filepath.Join(site, "public")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("output created despite cancellation: %v", err)
	}
}

func TestBuildWithNoPublishedPages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	for _, drafts := range []bool{false, true} {
		name := "empty content"
		var sources map[string]string
		if drafts {
			name = "draft-only content"
			sources = map[string]string{"content/private.md": "+++\ndraft = true\n+++\nPrivate"}
		}
		t.Run(name, func(t *testing.T) {
			site := createSite(t, sources)
			result, err := generator.Build(context.Background(), site)
			if err != nil || result.Pages != 1 {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			entries, err := os.ReadDir(filepath.Join(site, "public"))
			if err != nil || len(entries) != 4 ||
				entries[0].Name() != ".cress-output.json" || entries[1].Name() != "404.html" ||
				entries[2].Name() != "robots.txt" || entries[3].Name() != "themes" {
				t.Fatalf("unpublished output = %v, error = %v", entries, err)
			}
			notFound, err := os.ReadFile(filepath.Join(site, "public", "404.html"))
			if err != nil || !strings.Contains(string(notFound), "<h1>Page not found</h1>") {
				t.Fatalf("not-found page missing from empty site: %s, %v", notFound, err)
			}
		})
	}
}

func TestRebuildPreservesOwnedOutputOnInvalidInput(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := createSite(t, map[string]string{"content/index.md": "+++\ntitle = 'Home'\n+++\nOriginal"})
	if _, err := generator.Build(context.Background(), site); err != nil {
		t.Fatal(err)
	}
	previous, err := os.ReadFile(filepath.Join(site, "public/index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(site, "content/index.md"), []byte("invalid without title"), 0o644); err != nil {
		t.Fatal(err)
	}
	writer, err := output.Acquire(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	_, buildErr := generator.Build(context.Background(), site)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(buildErr, output.ErrBusy) {
		t.Fatalf("build did not lock before loading invalid inputs: %v", buildErr)
	}
	if _, err := generator.Build(context.Background(), site); err == nil || !strings.Contains(err.Error(), "title") {
		t.Fatalf("invalid input not reported after lock release: %v", err)
	}
	current, err := os.ReadFile(filepath.Join(site, "public/index.html"))
	if err != nil || !bytes.Equal(current, previous) {
		t.Fatalf("owned output changed on generation error: %q, %v", current, err)
	}
}
