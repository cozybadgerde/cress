package content

import (
	"bytes"
	"fmt"
	"html"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark/ast"
)

type codeOptions struct {
	highlight  bool
	references references
}

func renderCode(block *ast.FencedCodeBlock, source []byte, options codeOptions) (string, error) {
	var info string
	if block.Info != nil {
		info = strings.TrimSpace(string(block.Info.Value(source)))
	}
	language := string(block.Language(source))
	attribute := strings.TrimSpace(strings.TrimPrefix(info, language))
	if strings.HasPrefix(info, "caption=") {
		language = ""
		attribute = info
	}
	var caption string
	if strings.Contains(attribute, "caption") {
		value, consumed, err := readCaptionAttribute(attribute)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(attribute[consumed:]) != "" {
			return "", fmt.Errorf("unexpected text after code caption attribute")
		}
		caption = value
	}
	parts, err := parseCaption(caption, options.references.resolve)
	if err != nil {
		return "", err
	}
	var code bytes.Buffer
	for index := 0; index < block.Lines().Len(); index++ {
		segment := block.Lines().At(index)
		code.Write(segment.Value(source))
	}
	formatted := html.EscapeString(code.String())
	if options.highlight {
		formatted, err = highlightCode(code.String(), language)
		if err != nil {
			return "", err
		}
	}
	class := ""
	if language != "" {
		class = ` class="language-` + html.EscapeString(language) + `"`
	}
	result := "<pre><code" + class + ">" + formatted + "</code></pre>\n"
	if len(parts) != 0 {
		result = "<figure>" + result + "<figcaption>" + captionHTML(parts) + "</figcaption></figure>\n"
	}
	return result, nil
}

func highlightCode(code, language string) (string, error) {
	lexer := findLexer(language)
	if lexer == nil {
		return html.EscapeString(code), nil
	}
	tokens, err := chroma.Coalesce(lexer).Tokenise(&chroma.TokeniseOptions{State: "root"}, code)
	if err != nil {
		return "", fmt.Errorf("highlight %s: %w", language, err)
	}
	var output bytes.Buffer
	formatter := chromahtml.New(chromahtml.WithClasses(true), chromahtml.PreventSurroundingPre(true))
	if err := formatter.Format(&output, styles.Fallback, tokens); err != nil {
		return "", fmt.Errorf("format highlighted code: %w", err)
	}
	return output.String(), nil
}

func findLexer(language string) chroma.Lexer {
	if language == "" {
		return nil
	}
	lexer := lexers.Get(language)
	if lexer == nil {
		return nil
	}
	config := lexer.Config()
	if strings.EqualFold(config.Name, language) || slices.ContainsFunc(config.Aliases, func(alias string) bool {
		return strings.EqualFold(alias, language)
	}) {
		return lexer
	}
	return nil
}
