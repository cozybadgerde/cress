package content

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/cozybadgerde/cress/internal/page"
)

func (input fields) readSnippets() (SnippetSources, error) {
	var sources SnippetSources
	snippets, err := input.readTable("snippets")
	if err != nil {
		return sources, err
	}
	snippets.warnUnknown("head", "body_end")
	sources.Head, err = snippets.readSnippetPaths("head")
	if err != nil {
		return SnippetSources{}, err
	}
	sources.BodyEnd, err = snippets.readSnippetPaths("body_end")
	if err != nil {
		return SnippetSources{}, err
	}
	return sources, nil
}

func (input fields) readSnippetPaths(key string) ([]string, error) {
	value, exists := input.values[key]
	if !exists {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, input.invalidField(key, "must be an array of site-root-relative paths")
	}
	paths := make([]string, 0, len(items))
	for index, item := range items {
		source, ok := item.(string)
		if !ok {
			return nil, input.invalidField(fmt.Sprintf("%s[%d]", key, index), "must be a path string")
		}
		if !validSnippetPath(source) {
			return nil, input.invalidField(fmt.Sprintf("%s[%d]", key, index),
				"must be a site-root-relative path outside static/, themes/, public/, and .cress/")
		}
		paths = append(paths, source)
	}
	return paths, nil
}

func validSnippetPath(source string) bool {
	if !fs.ValidPath(source) || source == "." || strings.ContainsAny(source, `\\:#?`) {
		return false
	}
	switch strings.SplitN(source, "/", 2)[0] {
	case "static", "themes", "public", ".cress":
		return false
	default:
		return true
	}
}

func loadSnippets(
	ctx context.Context,
	root *os.Root,
	sources SnippetSources,
	published map[string]reference,
) (page.Snippets, error) {
	var prepared page.Snippets
	var err error
	prepared.Head, err = loadSnippetGroup(ctx, root, "head", sources.Head, published)
	if err != nil {
		return page.Snippets{}, err
	}
	prepared.BodyEnd, err = loadSnippetGroup(ctx, root, "body_end", sources.BodyEnd, published)
	if err != nil {
		return page.Snippets{}, err
	}
	return prepared, nil
}

func loadSnippetGroup(
	ctx context.Context,
	root *os.Root,
	group string,
	sources []string,
	published map[string]reference,
) ([]template.HTML, error) {
	prepared := make([]template.HTML, 0, len(sources))
	for index, source := range sources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, exists := published[source]; exists {
			return nil, fmt.Errorf("snippets.%s[%d]: %s is also a published content asset", group, index, source)
		}
		if err := checkSnippetSource(root, source); err != nil {
			return nil, fmt.Errorf("snippets.%s[%d]: %w", group, index, err)
		}
		data, err := root.ReadFile(source)
		if err != nil {
			return nil, fmt.Errorf("snippets.%s[%d]: read %s: %w", group, index, source, err)
		}
		if !utf8.Valid(data) {
			return nil, fmt.Errorf("snippets.%s[%d]: %s must be UTF-8", group, index, source)
		}
		prepared = append(prepared, template.HTML(data)) // #nosec G203 -- configured snippets are trusted publisher HTML
	}
	return prepared, nil
}

func checkSnippetSource(root *os.Root, source string) error {
	parts := strings.Split(source, "/")
	for index := range parts {
		current := path.Join(parts[:index+1]...)
		info, err := root.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s: source file does not exist", source)
		}
		if err != nil {
			return fmt.Errorf("inspect %s: %w", current, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: source symlinks are not supported", current)
		}
		if index < len(parts)-1 && !info.IsDir() {
			return fmt.Errorf("%s: parent must be a directory", current)
		}
		if index == len(parts)-1 && !info.Mode().IsRegular() {
			return fmt.Errorf("%s: source must be a regular file", current)
		}
	}
	return nil
}
