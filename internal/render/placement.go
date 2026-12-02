package render

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"github.com/cozybadgerde/cress/internal/page"
)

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
	for offset < len(head) {
		start, end, comment, found := nextHTMLToken(head, offset)
		if !found {
			return 0, false
		}
		if comment {
			offset = end
			continue
		}
		name, closing, valid := htmlTagName(head[start:end])
		if valid && !closing && name == "link" {
			tag := head[start:end]
			rel, hasRel := htmlAttributeValue(tag, "rel")
			href, hasHref := htmlAttributeValue(tag, "href")
			if hasRel && hasHref && hasStylesheetRel(rel) &&
				href == template.HTMLEscapeString(stylesheet) {
				return end, true
			}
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
	contentStart := -1
	for offset := 0; offset < len(document); {
		start, end, comment, found := nextHTMLToken(document, offset)
		if !found {
			return nil, false
		}
		if !comment {
			name, closing, valid := htmlTagName(document[start:end])
			if valid && !closing && name == tag {
				contentStart = end
				break
			}
		}
		offset = end
	}
	if contentStart < 0 {
		return nil, false
	}
	for offset := contentStart; offset < len(document); {
		start, end, comment, found := nextHTMLToken(document, offset)
		if !found {
			return nil, false
		}
		if !comment {
			name, closing, valid := htmlTagName(document[start:end])
			if valid && closing && name == tag {
				return document[contentStart:start], true
			}
		}
		offset = end
	}
	return nil, false
}

func nextHTMLToken(source []byte, offset int) (int, int, bool, bool) {
	if offset >= len(source) {
		return 0, 0, false, false
	}
	relative := bytes.IndexByte(source[offset:], '<')
	if relative < 0 {
		return 0, 0, false, false
	}
	start := offset + relative
	if bytes.HasPrefix(source[start:], []byte("<!--")) {
		relativeEnd := bytes.Index(source[start+4:], []byte("-->"))
		if relativeEnd < 0 {
			return start, len(source), true, true
		}
		return start, start + 4 + relativeEnd + 3, true, true
	}
	if !isHTMLTokenStart(source, start) {
		return start, start + 1, false, true
	}
	end, found := htmlTagEnd(source, start)
	if !found {
		return 0, 0, false, false
	}
	return start, end, false, true
}

func isHTMLTokenStart(source []byte, start int) bool {
	if start+1 >= len(source) {
		return false
	}
	next := source[start+1]
	if next == '/' {
		return start+2 < len(source) && isHTMLLetter(source[start+2])
	}
	return next == '!' || next == '?' || isHTMLLetter(next)
}

func isHTMLLetter(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}

func htmlTagEnd(source []byte, start int) (int, bool) {
	var quote byte
	for index := start + 1; index < len(source); index++ {
		if quote != 0 {
			if source[index] == quote {
				quote = 0
			}
			continue
		}
		switch source[index] {
		case '"', '\'':
			quote = source[index]
		case '>':
			return index + 1, true
		}
	}
	return 0, false
}

func htmlTagName(tag []byte) (string, bool, bool) {
	if len(tag) < 3 || tag[0] != '<' {
		return "", false, false
	}
	cursor := 1
	closing := false
	if tag[cursor] == '/' {
		closing = true
		cursor++
	}
	start := cursor
	for cursor < len(tag) && !isHTMLWhitespace(tag[cursor]) &&
		tag[cursor] != '/' && tag[cursor] != '>' {
		cursor++
	}
	if cursor == start {
		return "", false, false
	}
	return strings.ToLower(string(tag[start:cursor])), closing, true
}

func htmlWithoutComments(source []byte) []byte {
	var result []byte
	contentStart := 0
	for offset := 0; offset < len(source); {
		start, end, comment, found := nextHTMLToken(source, offset)
		if !found {
			break
		}
		if comment {
			result = append(result, source[contentStart:start]...)
			contentStart = end
		}
		offset = end
	}
	return append(result, source[contentStart:]...)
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
	section = htmlWithoutComments(section)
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
	remaining := htmlWithoutComments(section)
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
