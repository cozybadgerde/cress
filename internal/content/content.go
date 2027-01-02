package content

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"

	"github.com/cozybadgerde/cress/internal/page"
)

// Page associates prepared data with its source and output destination.
type Page struct {
	Source      string
	Destination string
	Draft       bool
	Data        page.Page
	body        []byte
	pageImage   bool
	list        listOptions
	feed        []feedEntry
	aliases     []string
}

type parsedFrontmatter struct {
	title       string
	draft       bool
	description string
	pageType    page.Type
	publishedAt string
	updatedAt   string
	excerpt     string
	list        listOptions
	imageSet    bool
	image       *page.Image
	aliases     []string
	body        []byte
}

// Prepare validates a content-relative Markdown source and prepares its page.
func Prepare(name string, source []byte, config Config) (Page, []string, error) {
	prepared, warnings, err := prepareMetadata(name, source, config)
	if err != nil || (prepared.Draft && !config.IncludeDrafts) {
		return prepared, warnings, err
	}
	if err := renderContent(&prepared, config, nil); err != nil {
		return prepared, warnings, err
	}
	return prepared, warnings, nil
}

func prepareMetadata(name string, source []byte, config Config) (Page, []string, error) {
	prepared := Page{Source: path.Join("content", name)}
	destination, route, err := resolveRoute(name)
	if err != nil {
		return prepared, nil, fmt.Errorf("%s: %w", prepared.Source, err)
	}
	prepared.Destination = destination
	prepared.Data = page.Page{
		URL:         strings.TrimSuffix(config.Site.URL, "/") + route,
		Type:        page.Ordinary,
		Description: config.Description,
		Site:        config.Site,
	}

	metadata, warnings, err := parseFrontmatter(source, prepared.Source, config)
	prepared.Draft = metadata.draft
	prepared.Data.Title = metadata.title
	prepared.Data.Description = metadata.description
	prepared.Data.Type = metadata.pageType
	prepared.Data.PublishedAt = metadata.publishedAt
	prepared.Data.UpdatedAt = metadata.updatedAt
	prepared.Data.Excerpt = metadata.excerpt
	prepared.list = metadata.list
	prepared.aliases = metadata.aliases
	if metadata.pageType == page.Landing {
		prepared.Data.Image = config.Image
	}
	if metadata.imageSet {
		prepared.pageImage = true
		prepared.Data.Image = metadata.image
	}
	if err != nil {
		return prepared, warnings, err
	}
	if prepared.Draft && !config.IncludeDrafts {
		return prepared, warnings, nil
	}
	if prepared.Data.Title == "" {
		return prepared, warnings, fmt.Errorf("%s: published pages require a title", prepared.Source)
	}
	if config.Host != "" {
		prepared.Data.Canonical = config.Host + prepared.Data.URL
	}
	if prepared.Data.URL == config.Site.URL {
		prepared.Data.StructuredData = config.Profile
	}

	prepared.body = metadata.body
	return prepared, warnings, nil
}

func parseFrontmatter(source []byte, sourceName string, config Config) (parsedFrontmatter, []string, error) {
	metadata := parsedFrontmatter{
		description: config.Description,
		pageType:    page.Ordinary,
	}
	if !utf8.Valid(source) {
		return metadata, nil, fmt.Errorf("%s: content must be UTF-8", sourceName)
	}
	frontmatter, body, err := splitFrontmatter(source)
	if err != nil {
		return metadata, nil, fmt.Errorf("%s: %w", sourceName, err)
	}
	var values map[string]any
	if err := toml.Unmarshal(frontmatter, &values); err != nil {
		return metadata, nil, fmt.Errorf("%s: parse frontmatter: %w", sourceName, err)
	}

	var warnings []string
	input := fields{values: values, source: sourceName, kind: "frontmatter", warnings: &warnings}
	input.warnUnknown("title", "draft", "description", "type", "image",
		"published_at", "updated_at", "excerpt", "list", "aliases")

	if value, exists := values["draft"]; exists {
		draft, ok := value.(bool)
		if !ok {
			return metadata, warnings, fmt.Errorf("%s: draft must be a boolean", sourceName)
		}
		metadata.draft = draft
	}
	metadata.title, err = input.readNonblank("title", "")
	if err != nil {
		return metadata, warnings, err
	}
	metadata.description, err = input.readString("description", config.Description)
	if err != nil {
		return metadata, warnings, err
	}
	pageType, err := input.readString("type", string(page.Ordinary))
	if err != nil {
		return metadata, warnings, err
	}
	switch page.Type(pageType) {
	case page.Ordinary, page.Landing, page.List:
		metadata.pageType = page.Type(pageType)
	default:
		return metadata, warnings, input.invalidField("type", "must be ordinary, landing, or list")
	}
	metadata.publishedAt, err = input.readDate("published_at")
	if err != nil {
		return metadata, warnings, err
	}
	metadata.updatedAt, err = input.readDate("updated_at")
	if err != nil {
		return metadata, warnings, err
	}
	metadata.excerpt, err = input.readString("excerpt", "")
	if err != nil {
		return metadata, warnings, err
	}
	metadata.list, err = input.readList(metadata.pageType, config.ListPerPage)
	if err != nil {
		return metadata, warnings, err
	}
	metadata.aliases, err = input.readAliases()
	if err != nil {
		return metadata, warnings, err
	}
	if _, exists := values["image"]; exists {
		metadata.imageSet = true
		metadata.image, err = input.readImage("")
		if err != nil {
			return metadata, warnings, err
		}
	}

	metadata.body = body
	return metadata, warnings, nil
}

func splitFrontmatter(source []byte) ([]byte, []byte, error) {
	first, rest, _ := bytes.Cut(source, []byte("\n"))
	if string(bytes.TrimSuffix(first, []byte("\r"))) != "+++" {
		return nil, source, nil
	}
	offset := len(source) - len(rest)
	start := offset
	for {
		line, remaining, newline := bytes.Cut(source[offset:], []byte("\n"))
		if string(bytes.TrimSuffix(line, []byte("\r"))) == "+++" {
			return source[start:offset], remaining, nil
		}
		if !newline {
			return nil, nil, fmt.Errorf("frontmatter is missing its closing +++ delimiter")
		}
		offset += len(line) + 1
	}
}

func resolveRoute(name string) (string, string, error) {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00") || !utf8.ValidString(name) ||
		path.Ext(name) != ".md" {
		return "", "", fmt.Errorf("invalid Markdown source path %q", name)
	}
	section := path.Dir(name)
	stem := strings.TrimSuffix(path.Base(name), ".md")
	if stem == "" || stem == "." || stem == ".." {
		return "", "", fmt.Errorf("invalid page name %q", name)
	}
	if stem != "index" {
		section = path.Join(section, stem)
	}
	if section == "." {
		section = ""
	}
	destination := path.Join(section, "index.html")
	route := "/"
	if section != "" {
		route = (&url.URL{Path: "/" + section + "/"}).EscapedPath()
	}
	return destination, route, nil
}
