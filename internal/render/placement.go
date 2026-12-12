package render

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"golang.org/x/net/html"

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
	scanner := newHTMLScanner(head)
	next := 0
	for tokenType, _, _ := scanner.next(); tokenType != html.ErrorToken; tokenType, _, _ = scanner.next() {
		if tokenType != html.StartTagToken && tokenType != html.SelfClosingTagToken {
			continue
		}
		token := scanner.tokenizer.Token()
		if token.Data != "link" {
			continue
		}
		var rel, href string
		var hasRel, hasHref bool
		for _, attribute := range token.Attr {
			switch {
			case attribute.Key == "rel" && !hasRel:
				rel, hasRel = attribute.Val, true
			case attribute.Key == "href" && !hasHref:
				href, hasHref = attribute.Val, true
			}
		}
		if hasRel && hasHref && hasStylesheetRel(rel) && href == stylesheets[next] {
			next++
			if next == len(stylesheets) {
				return nil
			}
		}
	}
	return fmt.Errorf("theme %s: configured stylesheets must be linked in order inside <head>", themeName)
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

type htmlScanner struct {
	tokenizer *html.Tokenizer
	offset    int
}

func newHTMLScanner(source []byte) *htmlScanner {
	return &htmlScanner{tokenizer: html.NewTokenizer(bytes.NewReader(source))}
}

func (scanner *htmlScanner) next() (html.TokenType, int, int) {
	tokenType := scanner.tokenizer.Next()
	start := scanner.offset
	scanner.offset += len(scanner.tokenizer.Raw())
	return tokenType, start, scanner.offset
}

func (scanner *htmlScanner) tagName() string {
	name, _ := scanner.tokenizer.TagName()
	return string(name)
}

func htmlSection(document []byte, tag string) ([]byte, bool) {
	scanner := newHTMLScanner(document)
	contentStart := -1
	for tokenType, start, end := scanner.next(); tokenType != html.ErrorToken; tokenType, start, end = scanner.next() {
		if tokenType != html.StartTagToken && tokenType != html.EndTagToken {
			continue
		}
		if scanner.tagName() != tag {
			continue
		}
		if contentStart < 0 && tokenType == html.StartTagToken {
			contentStart = end
		} else if contentStart >= 0 && tokenType == html.EndTagToken {
			return document[contentStart:start], true
		}
	}
	return nil, false
}

type protectedSpan struct {
	start, end int
	comment    bool
}

func protectedSpans(section []byte) []protectedSpan {
	scanner := newHTMLScanner(section)
	var spans []protectedSpan
	rawText := false
	for tokenType, start, end := scanner.next(); tokenType != html.ErrorToken; tokenType, start, end = scanner.next() {
		switch tokenType {
		case html.CommentToken:
			spans = append(spans, protectedSpan{start: start, end: end, comment: true})
		case html.StartTagToken, html.SelfClosingTagToken:
			rawText = isRawTextElement(scanner.tagName())
		case html.TextToken:
			if rawText {
				spans = append(spans, protectedSpan{start: start, end: end})
			}
		case html.EndTagToken:
			rawText = false
		}
	}
	return spans
}

func isRawTextElement(name string) bool {
	switch name {
	case "iframe", "noembed", "noframes", "noscript", "plaintext", "script", "style", "textarea", "title", "xmp":
		return true
	default:
		return false
	}
}

func startsInsideProtectedSpan(start int, spans []protectedSpan) bool {
	for _, span := range spans {
		if start >= span.end {
			continue
		}
		if start < span.start {
			return false
		}
		return !span.comment || start > span.start
	}
	return false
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
	spans := protectedSpans(section)
	cursor := 0
	for _, fragment := range fragments {
		if len(fragment) == 0 {
			continue
		}
		for {
			index := bytes.Index(section[cursor:], []byte(fragment))
			if index < 0 {
				return false
			}
			start := cursor + index
			if !startsInsideProtectedSpan(start, spans) {
				cursor = start + len(fragment)
				break
			}
			cursor = start + 1
		}
	}
	return true
}

func endsWithFragments(section []byte, fragments []template.HTML) bool {
	spans := protectedSpans(section)
	end := len(section)
	for index := len(fragments) - 1; index >= 0; index-- {
		fragment := []byte(fragments[index])
		if len(fragment) == 0 {
			continue
		}
		var found bool
		end, found = findTrailingFragment(section, fragment, end, spans)
		if !found {
			return false
		}
	}
	return true
}

func findTrailingFragment(section, fragment []byte, end int, spans []protectedSpan) (int, bool) {
	for end >= len(fragment) {
		start := end - len(fragment)
		if bytes.Equal(section[start:end], fragment) && !startsInsideProtectedSpan(start, spans) {
			return start, true
		}
		if end > 0 && isHTMLWhitespace(section[end-1]) {
			end--
			continue
		}
		commentStart := trailingCommentStart(end, spans)
		if commentStart < 0 {
			return 0, false
		}
		end = commentStart
	}
	return 0, false
}

func trailingCommentStart(end int, spans []protectedSpan) int {
	for index := len(spans) - 1; index >= 0; index-- {
		span := spans[index]
		if span.end <= end {
			if span.comment && span.end == end {
				return span.start
			}
			break
		}
	}
	return -1
}

func isHTMLWhitespace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r'
}
