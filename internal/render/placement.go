package render

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/cozybadgerde/cress/internal/page"
)

const headEndTag = "</head>"

type placedItem struct {
	name     string
	fragment []byte
}

// verifyPlacement confirms that the theme rendered configured items in order.
// Head items must precede a later </head>; body_end items must follow it.
func verifyPlacement(document []byte, themeName string, site page.Site) error {
	stylesheets := make([]placedItem, 0, len(site.Stylesheets))
	for _, url := range site.Stylesheets {
		stylesheets = append(stylesheets, placedItem{
			name: "stylesheet " + url, fragment: []byte(template.HTMLEscapeString(url)),
		})
	}
	headSnippets := snippetItems("snippets.head", site.Snippets.Head)
	bodySnippets := snippetItems("snippets.body_end", site.Snippets.BodyEnd)
	if len(stylesheets) == 0 && len(headSnippets) == 0 && len(bodySnippets) == 0 {
		return nil
	}

	stylesheetsEnd, missing := findInOrder(document, 0, stylesheets)
	if missing != "" {
		return placementError(themeName, missing, "<head>")
	}
	snippetsEnd, missing := findInOrder(document, 0, headSnippets)
	if missing != "" {
		return placementError(themeName, missing, "<head>")
	}
	headItemsEnd := max(stylesheetsEnd, snippetsEnd)
	headEnd := indexHeadEnd(document, headItemsEnd)
	if headEnd < 0 {
		if len(stylesheets)+len(headSnippets) > 0 {
			return fmt.Errorf("theme %s: configured stylesheets and head snippets must be rendered inside <head>", themeName)
		}
		return fmt.Errorf("theme %s: configured body_end snippets must be rendered after </head>", themeName)
	}
	if _, missing := findInOrder(document, headEnd+len(headEndTag), bodySnippets); missing != "" {
		return placementError(themeName, missing, "<body>")
	}
	return nil
}

func indexHeadEnd(document []byte, start int) int {
	for index := start; index+len(headEndTag) <= len(document); index++ {
		if bytes.EqualFold(document[index:index+len(headEndTag)], []byte(headEndTag)) {
			return index
		}
	}
	return -1
}

func snippetItems(key string, fragments []template.HTML) []placedItem {
	items := make([]placedItem, 0, len(fragments))
	for index, fragment := range fragments {
		if len(fragment) > 0 {
			items = append(items, placedItem{
				name: fmt.Sprintf("snippet %s[%d]", key, index), fragment: []byte(fragment),
			})
		}
	}
	return items
}

func findInOrder(document []byte, start int, items []placedItem) (end int, missing string) {
	end = start
	for _, item := range items {
		index := bytes.Index(document[end:], item.fragment)
		if index < 0 {
			return end, item.name
		}
		end += index + len(item.fragment)
	}
	return end, ""
}

func placementError(themeName, item, section string) error {
	return fmt.Errorf("theme %s: configured %s is missing from %s or out of order", themeName, item, section)
}
