package content

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/text/language"

	"github.com/cozybadgerde/cress/internal/page"
	"github.com/cozybadgerde/cress/internal/theme"
)

// Config contains parsed site settings and shared presentation data.
type Config struct {
	Site              page.Site
	FontSources       FontSources
	StylesheetSources []string
	SnippetSources    SnippetSources
	BlockedUserAgents []string
	Description       string
	Image             *page.Image
	Profile           map[string]any
	ListPerPage       int
	Host              string
	Theme             string
	IncludeDrafts     bool
	IncludeSnippets   bool
}

// FontSources contains site-root-relative local font paths from site config.
type FontSources struct {
	Heading string
	Body    string
}

// SnippetSources contains site-root-relative trusted HTML fragment paths.
type SnippetSources struct {
	Head    []string
	BodyEnd []string
}

// ParseConfig validates TOML site configuration and resolves shared URLs.
func ParseConfig(source []byte) (Config, []string, error) {
	config := Config{
		Site:        page.Site{Language: "en", URL: "/", Syntax: page.Syntax{Highlight: true}},
		ListPerPage: 10, IncludeSnippets: true,
	}
	var warnings []string
	if !utf8.Valid(source) {
		return config, warnings, fmt.Errorf("cress.toml: configuration must be UTF-8")
	}
	var values map[string]any
	if err := toml.Unmarshal(source, &values); err != nil {
		return config, warnings, fmt.Errorf("cress.toml: parse configuration: %w", err)
	}
	input := fields{values: values, source: "cress.toml", kind: "configuration", warnings: &warnings}
	input.warnUnknown("site", "navigation", "theme", "syntax", "brand", "profile", "list", "snippets", "styles", "robots")
	var err error
	if err := input.readSite(&config); err != nil {
		return config, warnings, err
	}
	config.Site.Navigation, err = input.readNavigation(config.Site.URL)
	if err != nil {
		return config, warnings, err
	}
	if err := input.readTheme(&config); err != nil {
		return config, warnings, err
	}
	config.Site.Brand, config.FontSources, err = input.readBrand(config.Site.URL)
	if err != nil {
		return config, warnings, err
	}
	if err := input.readListSettings(&config); err != nil {
		return config, warnings, err
	}
	config.StylesheetSources, err = input.readStylesheetSources()
	if err != nil {
		return config, warnings, err
	}
	config.SnippetSources, err = input.readSnippets()
	if err != nil {
		return config, warnings, err
	}
	if err := input.readProfileSettings(&config); err != nil {
		return config, warnings, err
	}
	if err := input.readSyntax(&config); err != nil {
		return config, warnings, err
	}
	config.BlockedUserAgents, err = input.readBlockedUserAgents()
	if err != nil {
		return config, warnings, err
	}
	return config, warnings, nil
}

func (input fields) readSite(config *Config) error {
	site, err := input.readTable("site")
	if err != nil {
		return err
	}
	site.warnUnknown("title", "description", "copyright", "language", "host", "path", "image")
	config.Site.Title, err = site.readNonblank("title", "")
	if err != nil {
		return err
	}
	config.Description, err = site.readString("description", "")
	if err != nil {
		return err
	}
	config.Site.Copyright, err = site.readString("copyright", "")
	if err != nil {
		return err
	}
	config.Site.Language, err = site.readString("language", "en")
	if err != nil {
		return err
	}
	if config.Site.Language == "" || strings.Contains(config.Site.Language, "_") {
		return site.invalidField("language", "must be a valid BCP 47 language tag")
	}
	if _, err := language.Parse(config.Site.Language); err != nil {
		return site.invalidField("language", "must be a valid BCP 47 language tag")
	}
	prefix, err := site.readString("path", "/")
	if err != nil {
		return err
	}
	config.Site.URL, err = validatePath(prefix)
	if err != nil {
		return site.invalidField("path", err.Error())
	}
	if _, exists := site.values["host"]; exists {
		host, err := site.readString("host", "")
		if err != nil {
			return err
		}
		config.Host, err = validateOrigin(host)
		if err != nil {
			return site.invalidField("host", err.Error())
		}
	}
	config.Image, err = site.readImage(config.Site.URL)
	if err != nil {
		return err
	}
	if config.Image != nil {
		config.Image.Canonical = publicURL(config.Host, config.Image.URL)
	}
	return nil
}

func (input fields) readTheme(config *Config) error {
	themeFields, err := input.readTable("theme")
	if err != nil {
		return err
	}
	themeFields.warnUnknown("custom", "name")
	config.Theme, err = themeFields.readString("name", "")
	if err != nil {
		return err
	}
	if _, exists := themeFields.values["name"]; exists && !theme.ValidName(config.Theme) {
		return themeFields.invalidField("name", "must be a lowercase ASCII name with digits or hyphens, starting with a letter")
	}
	custom, err := themeFields.readTable("custom")
	if err != nil {
		return err
	}
	config.Site.Custom = custom.values
	return nil
}

func (input fields) readListSettings(config *Config) error {
	list, err := input.readTable("list")
	if err != nil {
		return err
	}
	list.warnUnknown("per_page")
	config.ListPerPage, err = list.readPerPage(config.ListPerPage)
	return err
}

func (input fields) readProfileSettings(config *Config) error {
	profile, err := input.readProfile(config.Site.Title)
	if err != nil {
		return err
	}
	if profile == nil || config.Host == "" {
		return nil
	}
	profile["url"] = config.Host + config.Site.URL
	if config.Description != "" {
		profile["description"] = config.Description
	}
	if logo := config.Site.Brand.Logo; logo != nil {
		profile["logo"] = publicURL(config.Host, logo.URL)
	}
	if config.Image != nil {
		profile["image"] = config.Image.Canonical
	}
	if len(config.Site.Navigation.Social) > 0 {
		urls := make([]string, 0, len(config.Site.Navigation.Social))
		for _, link := range config.Site.Navigation.Social {
			urls = append(urls, link.URL)
		}
		profile["sameAs"] = urls
	}
	config.Profile = profile
	return nil
}

func (input fields) readSyntax(config *Config) error {
	syntax, err := input.readTable("syntax")
	if err != nil {
		return err
	}
	syntax.warnUnknown("highlight")
	if value, exists := syntax.values["highlight"]; exists {
		enabled, ok := value.(bool)
		if !ok {
			return syntax.invalidField("highlight", "must be a boolean")
		}
		config.Site.Syntax.Highlight = enabled
	}
	return nil
}

func (input fields) readNavigation(prefix string) (page.Navigation, error) {
	var prepared page.Navigation
	navigation, err := input.readTable("navigation")
	if err != nil {
		return prepared, err
	}
	navigation.warnUnknown("main", "footer", "social")
	prepared.Main, err = navigation.readLinks("main", prefix)
	if err != nil {
		return prepared, err
	}
	prepared.Footer, err = navigation.readLinks("footer", prefix)
	if err != nil {
		return prepared, err
	}
	prepared.Social, err = navigation.readLinks("social", prefix)
	if err != nil {
		return prepared, err
	}
	for index, link := range prepared.Social {
		parsed, err := parseURL(link.URL)
		if err != nil || !parsed.IsAbs() {
			return prepared, navigation.invalidField(fmt.Sprintf("social[%d].url", index),
				"must be an absolute HTTP/HTTPS URL")
		}
	}
	return prepared, nil
}

func (input fields) readLinks(key, prefix string) ([]page.Link, error) {
	value, exists := input.values[key]
	if !exists {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, input.invalidField(key, "must be an array of tables")
	}
	var links []page.Link
	for index, item := range items {
		values, ok := item.(map[string]any)
		if !ok {
			return nil, input.invalidField(fmt.Sprintf("%s[%d]", key, index), "must be a table")
		}
		entry := fields{
			values: values, source: input.source, kind: input.kind,
			prefix: fmt.Sprintf("%s%s[%d].", input.prefix, key, index), warnings: input.warnings,
		}
		entry.warnUnknown("label", "url")
		label, err := entry.readNonblank("label", "")
		if err != nil {
			return nil, err
		}
		if label == "" {
			return nil, entry.invalidField("label", "is required")
		}
		destination, err := entry.readString("url", "")
		if err != nil {
			return nil, err
		}
		resolved, err := ResolveURL(destination, prefix)
		if err != nil {
			return nil, entry.invalidField("url", err.Error())
		}
		links = append(links, page.Link{Label: label, URL: resolved})
	}
	return links, nil
}

// LoadConfig loads optional cress.toml without treating read failures as absence.
func LoadConfig(ctx context.Context, directory string) (config Config, warnings []string, loadErr error) {
	if err := ctx.Err(); err != nil {
		return config, nil, err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return config, nil, fmt.Errorf("open site directory: %w", err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			loadErr = errors.Join(loadErr, fmt.Errorf("close site directory: %w", err))
		}
	}()
	info, err := root.Lstat("cress.toml")
	if errors.Is(err, fs.ErrNotExist) {
		return ParseConfig(nil)
	}
	if err != nil {
		return config, nil, fmt.Errorf("inspect cress.toml: %w", err)
	}
	if !info.Mode().IsRegular() {
		return config, nil, fmt.Errorf("cress.toml must be a regular file, not a symlink or directory")
	}
	source, err := root.ReadFile("cress.toml")
	if err != nil {
		return config, nil, fmt.Errorf("read cress.toml: %w", err)
	}
	return ParseConfig(source)
}
