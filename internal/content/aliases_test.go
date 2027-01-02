package content

import (
	"strings"
	"testing"
)

func TestAliasValidation(t *testing.T) {
	config, _, err := ParseConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{
		`'/old/'`, `[1]`, `['']`, `['/']`, `['//']`, `['old/']`, `['/old']`, `['//host/']`,
		`['/./']`, `['/a/../b/']`, `['/old.HTML/']`, `['/a?b/']`, `['/a#b/']`, `['/a%20b/']`,
		`['/a\b/']`, `["/a\tb/"]`,
	} {
		_, _, err := Prepare("page.md", []byte("+++\ntitle = 'Page'\naliases = "+value+"\n+++\n"), config)
		if err == nil || !strings.Contains(err.Error(), "content/page.md: aliases") {
			t.Errorf("aliases = %s: error = %v", value, err)
		}
	}
	// Drafts are checked like other frontmatter, even when they stay unpublished.
	_, _, err = Prepare("page.md", []byte("+++\ndraft = true\naliases = ['old']\n+++\n"), config)
	if err == nil {
		t.Error("invalid draft alias accepted")
	}
}

func TestRedirects(t *testing.T) {
	config, _, err := ParseConfig([]byte("[site]\nhost = 'https://example.org'\npath = '/company/'"))
	if err != nil {
		t.Fatal(err)
	}
	item, warnings, err := Prepare("our team.md",
		[]byte("+++\ntitle = 'A <b> & \"C\"'\naliases = ['/team/', '/über uns/alt.v1/']\n+++\n"), config)
	if err != nil || len(warnings) != 0 {
		t.Fatal(warnings, err)
	}
	files, err := prepareRedirects([]Page{item}, config)
	if err != nil || len(files) != 2 || files[0].Destination != "team/index.html" ||
		files[1].Destination != "über uns/alt.v1/index.html" {
		t.Fatalf("files = %+v, error = %v", files, err)
	}
	document := string(files[0].Data)
	for _, want := range []string{
		`content="0; url=/company/our%20team/"`,
		`<link rel="canonical" href="https://example.org/company/our%20team/">`,
		`<a href="/company/our%20team/">A &lt;b&gt; &amp; &#34;C&#34;</a>`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("redirect lacks %q:\n%s", want, document)
		}
	}

	item.Draft = true
	if files, err := prepareRedirects([]Page{item}, config); err != nil || len(files) != 0 {
		t.Fatalf("draft redirects = %+v, error = %v", files, err)
	}
	config.IncludeDrafts = true
	if files, err := prepareRedirects([]Page{item}, config); err != nil || len(files) != 2 {
		t.Fatalf("previewed draft redirects = %+v, error = %v", files, err)
	}
}
