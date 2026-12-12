package templatecheck

import (
	"fmt"
	"html/template"
	"maps"
	"slices"
	"strings"
)

// Source supplies theme templates and the presentation-only helpers they use.
type Source struct {
	Name      string
	Templates map[string]string
	Required  []string
	Asset     func(string) (string, error)
	Label     func(string) (string, error)
}

// Parse checks the templates and required labels and returns the parsed set.
func Parse(source Source) (*template.Template, string, error) {
	parsed := template.New("theme").Option("missingkey=error").Funcs(template.FuncMap{
		"asset": source.Asset, "label": source.Label,
	})
	for _, name := range slices.Sorted(maps.Keys(source.Templates)) {
		if _, err := parsed.New(name).Parse(source.Templates[name]); err != nil {
			return nil, "", fmt.Errorf("parse theme %s template %s: %w", source.Name, name, err)
		}
	}
	for _, name := range source.Required {
		entry := parsed.Lookup(name)
		if entry == nil || entry.Tree == nil || strings.TrimSpace(entry.Tree.Root.String()) == "" {
			return nil, "", fmt.Errorf("theme %s: required template %s is missing or empty", source.Name, name)
		}
	}
	notFoundTitle, err := source.Label("not_found_title")
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(notFoundTitle) == "" {
		return nil, "", fmt.Errorf("theme %s: label %q must not be empty", source.Name, "not_found_title")
	}
	notFoundMessage, err := source.Label("not_found_message")
	if err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(notFoundMessage) == "" {
		return nil, "", fmt.Errorf("theme %s: label %q must not be empty", source.Name, "not_found_message")
	}
	return parsed, notFoundTitle, nil
}
