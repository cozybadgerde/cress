package content

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

func (input fields) readNotice(prefix string) (template.HTML, error) {
	if _, exists := input.values["notice"]; !exists {
		return "", nil
	}
	notice, err := input.readTable("notice")
	if err != nil {
		return "", err
	}
	notice.warnUnknown("message")
	message, err := notice.readNonblank("message", "")
	if err != nil {
		return "", err
	}
	if message == "" {
		return "", notice.invalidField("message", "is required")
	}
	rendered, err := renderNotice(message, prefix)
	if err != nil {
		return "", notice.invalidField("message", err.Error())
	}
	return rendered, nil
}

func renderNotice(message, prefix string) (template.HTML, error) {
	markdown := goldmark.New(
		goldmark.WithExtensions(extension.Strikethrough),
		goldmark.WithRendererOptions(goldhtml.WithUnsafe()),
	)
	source := []byte(message)
	document := markdown.Parser().Parse(text.NewReader(source))
	paragraph, ok := document.FirstChild().(*ast.Paragraph)
	if !ok || document.ChildCount() != 1 {
		return "", fmt.Errorf("must contain one paragraph of inline Markdown")
	}
	if err := ast.Walk(paragraph, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *ast.Image:
			return ast.WalkStop, fmt.Errorf("images are not supported in notice Markdown")
		case *ast.Link:
			resolved, err := ResolveURL(decodeDestination(node.Destination), prefix)
			if err != nil {
				return ast.WalkStop, fmt.Errorf("link: %w", err)
			}
			node.Destination = util.EscapeHTML([]byte(resolved))
		case *ast.AutoLink:
			if _, err := ResolveURL(string(node.URL(source)), prefix); err != nil {
				return ast.WalkStop, fmt.Errorf("link: %w", err)
			}
		}
		return ast.WalkContinue, nil
	}); err != nil {
		return "", err
	}
	var rendered bytes.Buffer
	for node := paragraph.FirstChild(); node != nil; node = node.NextSibling() {
		if err := markdown.Renderer().Render(&rendered, source, node); err != nil {
			return "", fmt.Errorf("render Markdown: %w", err)
		}
	}
	return template.HTML(rendered.String()), nil // #nosec G203 -- publisher-authored Markdown and HTML are trusted (ADR 0015)
}
