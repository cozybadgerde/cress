package scaffold

import (
	"strings"
	"testing"

	"github.com/cozybadgerde/cress/internal/content"
)

func TestSiteConfig(t *testing.T) {
	options := DefaultOptions()
	options.Title = "A \"quoted\" title\nSecond line"
	options.Theme = "clover"
	options.Language = "de"
	options.Path = "/company/"
	host := "https://example.org"
	options.Host = &host
	data, err := siteConfig(options)
	if err != nil {
		t.Fatal(err)
	}
	config, _, err := content.ParseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if config.Site.Title != options.Title || config.Theme != options.Theme ||
		config.Site.Language != options.Language || config.Site.URL != options.Path ||
		config.Host != host {
		t.Fatalf("configuration does not preserve options: %+v", config)
	}
	if !strings.Contains(string(data), "# Site settings.") {
		t.Fatal("scaffold comments lost")
	}
}

func TestSiteConfigRejectsInvalidValues(t *testing.T) {
	empty := ""
	tests := []struct {
		name   string
		change func(*Options)
	}{
		{"blank title", func(o *Options) { o.Title = "  " }},
		{"invalid UTF-8", func(o *Options) { o.Title = string([]byte{0xff}) }},
		{"invalid language", func(o *Options) { o.Language = "bad_tag" }},
		{"empty host", func(o *Options) { o.Host = &empty }},
		{"host with path", func(o *Options) { host := "https://example.org/a"; o.Host = &host }},
		{"invalid path", func(o *Options) { o.Path = "/a/../" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := DefaultOptions()
			test.change(&options)
			if _, err := siteConfig(options); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}
