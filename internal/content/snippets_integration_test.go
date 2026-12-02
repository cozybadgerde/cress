package content_test

import (
	"context"
	"html/template"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/content"
)

func TestLoadSnippets_integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping filesystem integration test")
	}
	site := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		filename := filepath.Join(site, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("content/index.md", "+++\ntitle = 'Home'\n+++\nWelcome")
	write("snippets/first.html", "<meta name=\"first\">")
	write("snippets/second.html", "<meta name=\"second\">")
	write("snippets/end.html", "<script>finish()</script>")
	config, _, err := content.ParseConfig([]byte(`
[snippets]
head = ["snippets/first.html", "snippets/second.html"]
body_end = ["snippets/end.html"]
`))
	if err != nil {
		t.Fatal(err)
	}
	prepared, _, err := content.Load(context.Background(), site, config)
	if err != nil {
		t.Fatal(err)
	}
	want := []template.HTML{"<meta name=\"first\">", "<meta name=\"second\">"}
	if !reflect.DeepEqual(prepared.Pages[0].Data.Site.Snippets.Head, want) ||
		!reflect.DeepEqual(prepared.Pages[0].Data.Site.Snippets.BodyEnd, []template.HTML{"<script>finish()</script>"}) {
		t.Fatalf("prepared snippets = %+v", prepared.Pages[0].Data.Site.Snippets)
	}
	for _, asset := range prepared.Assets {
		if strings.HasPrefix(asset.Source, "snippets/") {
			t.Fatalf("snippet source entered publishable assets: %+v", asset)
		}
	}

	config.IncludeSnippets = false
	prepared, _, err = content.Load(context.Background(), site, config)
	if err != nil {
		t.Fatalf("preview rejected valid snippets while omitting them: %v", err)
	}
	if len(prepared.Pages[0].Data.Site.Snippets.Head) != 0 ||
		len(prepared.Pages[0].Data.Site.Snippets.BodyEnd) != 0 {
		t.Fatalf("preview included snippets without opt-in: %+v", prepared.Pages[0].Data.Site.Snippets)
	}
	if err := os.Remove(filepath.Join(site, "snippets/first.html")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := content.Load(context.Background(), site, config); err == nil ||
		!strings.Contains(err.Error(), "snippets.head[0]") {
		t.Fatalf("missing source error = %v", err)
	}
}
