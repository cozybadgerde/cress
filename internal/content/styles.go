package content

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode"
)

func (input fields) readStylesheetSources() ([]string, error) {
	styles, err := input.readTable("styles")
	if err != nil {
		return nil, err
	}
	styles.warnUnknown("custom")
	value, exists := styles.values["custom"]
	if !exists {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, styles.invalidField("custom", "must be an array of site-root-relative CSS paths under static/")
	}
	sources := make([]string, 0, len(items))
	for index, item := range items {
		source, ok := item.(string)
		if !ok {
			return nil, styles.invalidField(fmt.Sprintf("custom[%d]", index), "must be a path string")
		}
		if !validStylesheetPath(source) {
			return nil, styles.invalidField(fmt.Sprintf("custom[%d]", index),
				"must be a site-root-relative .css path under static/")
		}
		sources = append(sources, source)
	}
	return sources, nil
}

func validStylesheetPath(source string) bool {
	return fs.ValidPath(source) && strings.HasPrefix(source, "static/") &&
		!strings.ContainsAny(source, `\?#`) && strings.IndexFunc(source, unicode.IsControl) < 0 &&
		path.Ext(source) == ".css"
}

func resolveCustomStylesheets(sources []string, files map[string]reference) ([]string, error) {
	resolved := make([]string, 0, len(sources))
	for index, source := range sources {
		asset, exists := files[source]
		if !exists {
			return nil, fmt.Errorf("cress.toml: styles.custom[%d]: %q is not a published file under static/",
				index, source)
		}
		resolved = append(resolved, asset.url)
	}
	return resolved, nil
}
