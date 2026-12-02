package render

import (
	"bytes"
	"fmt"
	"html/template"
	"maps"
	"slices"
	"strings"

	"github.com/cozybadgerde/cress/internal/page"
	"github.com/cozybadgerde/cress/internal/theme"
)

// Renderer composes prepared pages with a complete theme package.
type Renderer struct {
	template      *template.Template
	themeName     string
	notFoundTitle string
}

// NewRenderer loads the embedded development templates.
func NewRenderer() (*Renderer, error) {
	pkg, err := theme.Skeleton()
	if err != nil {
		return nil, err
	}
	return NewPackageRenderer(pkg)
}

// NewPackageRenderer parses a complete theme snapshot with presentation-only helpers.
func NewPackageRenderer(pkg theme.Package) (*Renderer, error) {
	parsed := template.New("theme").Option("missingkey=error").Funcs(template.FuncMap{
		"asset": pkg.AssetURL, "label": pkg.Label,
	})
	for _, name := range slices.Sorted(maps.Keys(pkg.Templates)) {
		if _, err := parsed.New(name).Parse(pkg.Templates[name]); err != nil {
			return nil, fmt.Errorf("parse theme %s template %s: %w", pkg.Manifest.Name, name, err)
		}
	}
	for _, name := range []string{"page.gohtml", "landing.gohtml", "list.gohtml", "404.gohtml"} {
		entry := parsed.Lookup(name)
		if entry == nil || entry.Tree == nil || strings.TrimSpace(entry.Tree.Root.String()) == "" {
			return nil, fmt.Errorf("theme %s: required template %s is missing or empty", pkg.Manifest.Name, name)
		}
	}
	notFoundTitle, err := pkg.Label("not_found_title")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(notFoundTitle) == "" {
		return nil, fmt.Errorf("theme %s: label %q must not be empty", pkg.Manifest.Name, "not_found_title")
	}
	notFoundMessage, err := pkg.Label("not_found_message")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(notFoundMessage) == "" {
		return nil, fmt.Errorf("theme %s: label %q must not be empty", pkg.Manifest.Name, "not_found_message")
	}
	return &Renderer{
		template: parsed, themeName: pkg.Manifest.Name, notFoundTitle: notFoundTitle,
	}, nil
}

// Render produces a complete page without discovering or modifying content.
func (renderer *Renderer) Render(prepared page.Page) ([]byte, error) {
	var name string
	switch prepared.Type {
	case page.Ordinary:
		name = "page.gohtml"
	case page.Landing:
		name = "landing.gohtml"
	case page.List:
		name = "list.gohtml"
	default:
		return nil, fmt.Errorf("unsupported prepared page type %q", prepared.Type)
	}
	return renderer.render(name, prepared)
}

// RenderNotFound produces the theme's localized not-found page.
func (renderer *Renderer) RenderNotFound(site page.Site) ([]byte, error) {
	return renderer.render("404.gohtml", page.Page{
		Title: renderer.notFoundTitle, URL: site.URL + "404.html", Site: site,
	})
}

func (renderer *Renderer) render(name string, prepared page.Page) ([]byte, error) {
	var output bytes.Buffer
	if err := renderer.template.ExecuteTemplate(&output, name, prepared); err != nil {
		return nil, fmt.Errorf("render theme template %s: %w", name, err)
	}
	if err := verifyStylesheetPlacement(output.Bytes(), renderer.themeName, prepared.Site.Stylesheets); err != nil {
		return nil, err
	}
	if err := verifySnippetPlacement(output.Bytes(), renderer.themeName, prepared.Site.Snippets); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func verifyStylesheetPlacement(document []byte, themeName string, stylesheets []string) error {
	if len(stylesheets) == 0 {
		return nil
	}
	head, ok := htmlSection(document, "head")
	if !ok {
		return fmt.Errorf("theme %s: configured stylesheets must be linked in order inside <head>", themeName)
	}
	cursor := 0
	for _, stylesheet := range stylesheets {
		end, found := findStylesheetLink(head, stylesheet, cursor)
		if !found {
			return fmt.Errorf("theme %s: configured stylesheets must be linked in order inside <head>", themeName)
		}
		cursor = end
	}
	return nil
}

func findStylesheetLink(head []byte, stylesheet string, offset int) (int, bool) {
	lower := bytes.ToLower(head)
	for offset < len(head) {
		relative := bytes.Index(lower[offset:], []byte("<link"))
		if relative < 0 {
			return 0, false
		}
		start := offset + relative
		nameEnd := start + len("<link")
		if nameEnd < len(head) && !isHTMLWhitespace(head[nameEnd]) &&
			head[nameEnd] != '>' && head[nameEnd] != '/' {
			offset = nameEnd
			continue
		}
		relativeEnd := bytes.IndexByte(lower[nameEnd:], '>')
		if relativeEnd < 0 {
			return 0, false
		}
		end := nameEnd + relativeEnd + 1
		tag := head[start:end]
		rel, hasRel := htmlAttributeValue(tag, "rel")
		href, hasHref := htmlAttributeValue(tag, "href")
		if hasRel && hasHref && hasStylesheetRel(rel) &&
			href == template.HTMLEscapeString(stylesheet) {
			return end, true
		}
		offset = end
	}
	return 0, false
}

func htmlAttributeValue(tag []byte, name string) (string, bool) {
	cursor := 1
	for cursor < len(tag) && !isHTMLWhitespace(tag[cursor]) && tag[cursor] != '>' && tag[cursor] != '/' {
		cursor++
	}
	for cursor < len(tag) {
		for cursor < len(tag) && isHTMLWhitespace(tag[cursor]) {
			cursor++
		}
		if cursor >= len(tag) || tag[cursor] == '>' || tag[cursor] == '/' {
			return "", false
		}
		start := cursor
		for cursor < len(tag) && !isHTMLWhitespace(tag[cursor]) &&
			tag[cursor] != '=' && tag[cursor] != '>' && tag[cursor] != '/' {
			cursor++
		}
		attribute := strings.ToLower(string(tag[start:cursor]))
		for cursor < len(tag) && isHTMLWhitespace(tag[cursor]) {
			cursor++
		}
		if cursor >= len(tag) || tag[cursor] != '=' {
			continue
		}
		cursor++
		for cursor < len(tag) && isHTMLWhitespace(tag[cursor]) {
			cursor++
		}
		if cursor >= len(tag) {
			return "", false
		}
		quote := tag[cursor]
		if quote == '"' || quote == '\'' {
			cursor++
			start = cursor
			for cursor < len(tag) && tag[cursor] != quote {
				cursor++
			}
			if cursor >= len(tag) {
				return "", false
			}
			value := string(tag[start:cursor])
			cursor++
			if attribute == name {
				return value, true
			}
			continue
		}
		start = cursor
		for cursor < len(tag) && !isHTMLWhitespace(tag[cursor]) && tag[cursor] != '>' {
			cursor++
		}
		if attribute == name {
			return string(tag[start:cursor]), true
		}
	}
	return "", false
}

func hasStylesheetRel(value string) bool {
	for _, relation := range strings.Fields(value) {
		if strings.EqualFold(relation, "stylesheet") {
			return true
		}
	}
	return false
}

func verifySnippetPlacement(document []byte, themeName string, snippets page.Snippets) error {
	if hasFragments(snippets.Head) {
		head, ok := htmlSection(document, "head")
		if !ok || !containsInOrder(head, snippets.Head) {
			return fmt.Errorf("theme %s: configured head snippets must be rendered in order inside <head>", themeName)
		}
	}
	if hasFragments(snippets.BodyEnd) {
		body, ok := htmlSection(document, "body")
		if !ok || !endsWithFragments(body, snippets.BodyEnd) {
			return fmt.Errorf("theme %s: configured body_end snippets must end the <body> content in order", themeName)
		}
	}
	return nil
}

func htmlSection(document []byte, tag string) ([]byte, bool) {
	lower := bytes.ToLower(document)
	opening := []byte("<" + tag)
	start := bytes.Index(lower, opening)
	for start >= 0 {
		end := start + len(opening)
		if end < len(lower) && (lower[end] == '>' || lower[end] == '/' ||
			lower[end] == ' ' || lower[end] == '\n' || lower[end] == '\r' || lower[end] == '\t') {
			contentStart := bytes.IndexByte(lower[end:], '>')
			if contentStart < 0 {
				return nil, false
			}
			contentStart += end + 1
			closing := bytes.Index(lower[contentStart:], []byte("</"+tag+">"))
			if closing < 0 {
				return nil, false
			}
			return document[contentStart : contentStart+closing], true
		}
		next := bytes.Index(lower[end:], opening)
		if next < 0 {
			break
		}
		start = end + next
	}
	return nil, false
}

func hasFragments(fragments []template.HTML) bool {
	for _, fragment := range fragments {
		if len(fragment) > 0 {
			return true
		}
	}
	return false
}

func containsInOrder(section []byte, fragments []template.HTML) bool {
	for _, fragment := range fragments {
		if len(fragment) == 0 {
			continue
		}
		index := bytes.Index(section, []byte(fragment))
		if index < 0 {
			return false
		}
		section = section[index+len(fragment):]
	}
	return true
}

func endsWithFragments(section []byte, fragments []template.HTML) bool {
	remaining := section
	for index := len(fragments) - 1; index >= 0; index-- {
		fragment := []byte(fragments[index])
		if len(fragment) == 0 {
			continue
		}
		var found bool
		remaining, found = removeTrailingFragment(remaining, fragment)
		if !found {
			return false
		}
	}
	return true
}

func removeTrailingFragment(section, fragment []byte) ([]byte, bool) {
	for end := len(section); end >= len(fragment); end-- {
		if end < len(section) && !isHTMLWhitespace(section[end]) {
			return nil, false
		}
		if bytes.Equal(section[end-len(fragment):end], fragment) {
			return section[:end-len(fragment)], true
		}
	}
	return nil, false
}

func isHTMLWhitespace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r'
}
