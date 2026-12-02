package render

import (
	"html/template"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/page"
	"github.com/cozybadgerde/cress/internal/theme"
)

func TestNewPackageRendererRequiresNonemptyTemplates(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(map[string]string)
	}{
		{
			name: "missing",
			mutate: func(templates map[string]string) {
				delete(templates, "page.gohtml")
			},
		},
		{
			name: "empty",
			mutate: func(templates map[string]string) {
				templates["page.gohtml"] = " \n "
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			pkg, err := theme.Skeleton()
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(pkg.Templates)
			if _, err := NewPackageRenderer(pkg); err == nil ||
				!strings.Contains(err.Error(), "required template page.gohtml") {
				t.Fatalf("invalid required template accepted: %v", err)
			}
		})
	}
}

func TestRender(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderer.Render(page.Page{
		Type:  page.Ordinary,
		Site:  page.Site{Language: "en", URL: "/"},
		Title: `<script>title()</script>`,
		URL:   "/about/",
		Body:  template.HTML("<p>Prepared body</p>"),
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(output)
	for _, want := range []string{
		"<!doctype html>", `<html lang="en">`, `<meta name="viewport"`,
		"<title>&lt;script&gt;title()&lt;/script&gt;</title>",
		"<main>", "<h1>&lt;script&gt;title()&lt;/script&gt;</h1>",
		"<p>Prepared body</p>", "</html>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("output does not contain %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<script>title()</script>") {
		t.Fatal("metadata escaped its text context")
	}
}

func TestRenderSiteSnippets(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderer.Render(page.Page{
		Type: page.Ordinary,
		Site: page.Site{
			Snippets: page.Snippets{
				Head:    []template.HTML{"<meta name=\"first\">", "<meta name=\"second\">"},
				BodyEnd: []template.HTML{"<script>finish()</script>\n"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(output)
	headEnd := strings.Index(html, "</head>")
	bodyEnd := strings.Index(html, "</body>")
	firstHead := strings.Index(html, `<meta name="first">`)
	secondHead := strings.Index(html, `<meta name="second">`)
	endSnippet := strings.Index(html, "<script>finish()</script>")
	if firstHead < 0 || secondHead <= firstHead || secondHead >= headEnd ||
		endSnippet < 0 || endSnippet >= bodyEnd || strings.TrimSpace(html[endSnippet+len("<script>finish()</script>\n"):bodyEnd]) != "" {
		t.Fatalf("snippets were not rendered at their ordered positions:\n%s", html)
	}
}

func TestRenderSiteStylesheets(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderer.Render(page.Page{
		Type: page.Ordinary,
		Site: page.Site{Stylesheets: []string{"/company/css/first.css", "/company/css/second.css"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(output)
	brandStylesEnd := strings.Index(html, "</style>")
	first := strings.Index(html, `href="/company/css/first.css"`)
	second := strings.Index(html, `href="/company/css/second.css"`)
	if brandStylesEnd < 0 || first <= brandStylesEnd || second <= first {
		t.Fatalf("custom stylesheets were not linked in order after brand styles:\n%s", html)
	}
}

func TestRenderRequiresSnippetPlacement(t *testing.T) {
	renderer := &Renderer{
		template:  template.Must(template.New("page.gohtml").Parse("<html><head></head><body></body></html>")),
		themeName: "broken-theme",
	}
	_, err := renderer.Render(page.Page{
		Type: page.Ordinary,
		Site: page.Site{Snippets: page.Snippets{Head: []template.HTML{"<meta name=\"missing\">"}}},
	})
	if err == nil || !strings.Contains(err.Error(), "broken-theme") ||
		!strings.Contains(err.Error(), "inside <head>") {
		t.Fatalf("placement error = %v", err)
	}
}

func TestRenderRequiresStylesheetPlacement(t *testing.T) {
	for _, test := range []struct {
		name, source string
	}{
		{name: "missing", source: `<html><head></head><body></body></html>`},
		{name: "out of order", source: `<html><head><link rel="stylesheet" href="/second.css"><link rel="stylesheet" href="/first.css"></head><body></body></html>`},
		{name: "commented link", source: `<!-- <head><link rel="stylesheet" href="/first.css"></head> --><html><head></head><body></body></html>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			renderer := &Renderer{
				template:  template.Must(template.New("page.gohtml").Parse(test.source)),
				themeName: "broken-theme",
			}
			_, err := renderer.Render(page.Page{
				Type: page.Ordinary,
				Site: page.Site{Stylesheets: []string{"/first.css", "/second.css"}},
			})
			if err == nil || !strings.Contains(err.Error(), "broken-theme") ||
				!strings.Contains(err.Error(), "configured stylesheets") {
				t.Fatalf("placement error = %v", err)
			}
		})
	}
}

func TestRenderStylesheetLinkAttributeVariations(t *testing.T) {
	renderer := &Renderer{
		template: template.Must(template.New("page.gohtml").Parse(
			`<html><HEAD title="head > content"><LINK title='link > content' HREF='/first.css' REL='StyleSheet' media='screen'>` +
				"<!-- <link rel=\"stylesheet\" href=\"/comment.css\"> -->" +
				"<link\nREL=\"StyleSheet\"\nHREF=\"/second.css\"></HEAD><body></body></html>",
		)),
		themeName: "custom-theme",
	}
	_, err := renderer.Render(page.Page{
		Type: page.Ordinary,
		Site: page.Site{Stylesheets: []string{"/first.css", "/second.css"}},
	})
	if err != nil {
		t.Fatalf("valid stylesheet links were rejected: %v", err)
	}
}

func TestRenderRequiresSnippetOutsideHTMLComments(t *testing.T) {
	renderer := &Renderer{
		template: template.Must(template.New("page.gohtml").Parse(
			`<!-- <head><meta name="required"></head> --><html><head></head><body></body></html>`,
		)),
		themeName: "commented-theme",
	}
	_, err := renderer.Render(page.Page{
		Type: page.Ordinary,
		Site: page.Site{Snippets: page.Snippets{Head: []template.HTML{`<meta name="required">`}}},
	})
	if err == nil || !strings.Contains(err.Error(), "inside <head>") {
		t.Fatalf("commented snippet satisfied placement check: %v", err)
	}
}

func TestRenderRequiresSnippetsInOrder(t *testing.T) {
	renderer := &Renderer{
		template: template.Must(template.New("page.gohtml").Parse(
			`<html><head><meta name="second"><meta name="first"></head><body></body></html>`,
		)),
		themeName: "out-of-order-theme",
	}
	_, err := renderer.Render(page.Page{
		Type: page.Ordinary,
		Site: page.Site{Snippets: page.Snippets{
			Head: []template.HTML{`<meta name="first">`, `<meta name="second">`},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "rendered in order") {
		t.Fatalf("out-of-order snippets passed placement check: %v", err)
	}
}

func TestRenderNotFound(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	output, err := renderer.RenderNotFound(page.Site{
		Language: "en", URL: "/company/",
		Navigation: page.Navigation{Main: []page.Link{{Label: "Home", URL: "/company/"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(output)
	for _, want := range []string{
		`<html lang="en">`, "<title>Page not found</title>",
		`<main id="main"`, `aria-hidden="true">404</p>`,
		"<h1>Page not found</h1>",
		"The page you are looking for may have moved or no longer exists.",
		`<a href="/company/">Home</a>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("output does not contain %q:\n%s", want, html)
		}
	}
	if strings.Contains(html, `aria-current="page"`) {
		t.Fatalf("not-found page marked home as current: %s", html)
	}
}

func TestSyntaxHighlightingStyles(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{true, false} {
		output, err := renderer.Render(page.Page{
			Title: "Code", Type: page.Ordinary,
			Site: page.Site{Syntax: page.Syntax{Highlight: enabled}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(output), "pre .k,") != enabled {
			t.Fatalf("enabled=%v: skeleton ignored syntax setting: %s", enabled, output)
		}
		if !strings.Contains(string(output), "pre { padding:") {
			t.Fatal("ordinary code styling was removed")
		}
	}
}

func TestRenderFailure(t *testing.T) {
	renderer := &Renderer{
		template: template.Must(template.New("page.gohtml").Parse("{{.Missing}}")),
	}
	if _, err := renderer.Render(page.Page{Title: "Title", Type: page.Ordinary}); err == nil {
		t.Fatal("template failure was hidden")
	}
}

func TestPreparedMetadataAndPageTypes(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	model := page.Page{
		Title: "<Title>", Description: `A "description"`, Type: page.Ordinary,
		Image: &page.Image{URL: "/company/photo.jpg", Alt: "<Alternative>"},
		Body:  template.HTML("<p>Trusted body</p>"),
		Site: page.Site{
			Title: "<Business>", Copyright: "<Copyright>", Language: "de-CH", URL: "/company/",
			Navigation: page.Navigation{
				Main:   []page.Link{{Label: "<First>", URL: "/company/first/"}, {Label: "Second", URL: "https://example.net/"}},
				Footer: []page.Link{{Label: "<Footer>", URL: "/company/contact/"}},
			},
			Custom: map[string]any{"raw": "<script>custom()</script>"},
		},
	}
	for _, pageType := range []page.Type{page.Ordinary, page.Landing, page.List} {
		t.Run(string(pageType), func(t *testing.T) {
			model.Type = pageType
			output, err := renderer.Render(model)
			if err != nil {
				t.Fatal(err)
			}
			html := string(output)
			for _, expected := range []string{
				`<html lang="de-CH">`, `content="A &#34;description&#34;"`,
				`<img src="/company/photo.jpg" alt="&lt;Alternative&gt;">`,
				`href="/company/">&lt;Business&gt;</a>`, `>&lt;First&gt;</a>`,
				`href="https://example.net/"`, `>&lt;Footer&gt;</a>`,
				`<p>&lt;Copyright&gt;</p>`, `<p>Trusted body</p>`,
			} {
				if !strings.Contains(html, expected) {
					t.Errorf("missing %q:\n%s", expected, html)
				}
			}
			if (pageType == page.Landing) != strings.Contains(html, "<section>") {
				t.Errorf("page type did not select its own template:\n%s", html)
			}
			if strings.Count(html, "<html") != 1 || strings.Count(html, "<main>") != 1 ||
				strings.Contains(html, "<script>") {
				t.Errorf("invalid composition or active ordinary values:\n%s", html)
			}
		})
	}
	for _, invalidType := range []page.Type{"", "unknown"} {
		model.Type = invalidType
		if _, err := renderer.Render(model); err == nil {
			t.Fatalf("unsupported type %q rendered via fallback", invalidType)
		}
	}
}

func TestEmptyOptionalMarkup(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}

	output, err := renderer.Render(page.Page{
		Title: "Title", Type: page.Ordinary, Site: page.Site{Language: "en", URL: "/"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"<header>", "<footer>", "<nav", "<img", `name="description"`} {
		if strings.Contains(string(output), unwanted) {
			t.Errorf("empty optional markup %q was rendered", unwanted)
		}
	}
}

func TestTitleImageCaptionEscaping(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	model := page.Page{
		Title: "Title", Type: page.Ordinary, Site: page.Site{Language: "en", URL: "/"},
		Image: &page.Image{
			URL: "/team.jpg", Alt: "<Team>",
			Caption: []page.CaptionPart{
				{Text: "<script>not HTML</script> by "},
				{Text: "<Alex>", URL: "/credits/?q=1&view=full"},
			},
		},
	}
	output, err := renderer.Render(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<figure><img src="/team.jpg" alt="&lt;Team&gt;">`,
		`<figcaption>&lt;script&gt;not HTML&lt;/script&gt; by <a href="/credits/?q=1&amp;view=full">&lt;Alex&gt;</a></figcaption></figure>`,
	} {
		if !strings.Contains(string(output), want) {
			t.Errorf("missing %q in %s", want, output)
		}
	}
}

func TestPreparedListPresentation(t *testing.T) {
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	model := page.Page{
		Title: "Journal", Type: page.List, Site: page.Site{Language: "en", URL: "/"},
		Canonical: "https://example.org/journal/", Body: template.HTML("<p>Introduction</p>"),
		Entries: []page.Entry{
			{Title: "<First>", URL: "/first/", PublishedAt: "2026-10-20", UpdatedAt: "2026-10-21", Excerpt: "<Excerpt>"},
			{Title: "Second", URL: "/second/", Description: "Not an excerpt"},
		},
	}
	output, err := renderer.Render(model)
	if err != nil {
		t.Fatal(err)
	}
	html := string(output)
	for _, want := range []string{
		`<link rel="canonical" href="https://example.org/journal/">`,
		`<h2><a href="/first/">&lt;First&gt;</a></h2>`,
		`<time datetime="2026-10-20">2026-10-20</time>`,
		`<time datetime="2026-10-21">2026-10-21</time>`, `<p>&lt;Excerpt&gt;</p>`,
		`<h2><a href="/second/">Second</a></h2>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in %s", want, html)
		}
	}
	if strings.Index(html, "<p>Introduction</p>") > strings.Index(html, "<ul>") ||
		strings.Index(html, "&lt;First&gt;</a>") > strings.Index(html, ">Second</a>") ||
		strings.Contains(html, "<Excerpt>") || strings.Contains(html, "Not an excerpt") {
		t.Fatalf("list metadata, intro or prepared order changed: %s", html)
	}
	model.Entries = nil
	output, err = renderer.Render(model)
	if err != nil || !strings.Contains(string(output), "<p>Introduction</p>") ||
		strings.Contains(string(output), "<ul>") {
		t.Fatalf("empty list lost intro or added empty markup: %s, %v", output, err)
	}
}
