package content

import (
	"bytes"
	"fmt"
	"html/template"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extensionast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type markup struct {
	ast.BaseInline
	value string
}

var markupKind = ast.NewNodeKind("PreparedMarkup")

func (node *markup) Kind() ast.NodeKind { return markupKind }
func (node *markup) Dump(source []byte, level int) {
	ast.DumpHelper(node, source, level, nil, nil)
}

type markupRenderer struct{}

type preparedMarkdown struct {
	markdown   goldmark.Markdown
	document   ast.Node
	codeBlocks []*ast.FencedCodeBlock
	tables     []*extensionast.Table
}

func (markupRenderer) RegisterFuncs(register renderer.NodeRendererFuncRegisterer) {
	register.Register(markupKind, func(writer util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, err := writer.WriteString(node.(*markup).value)
			return ast.WalkSkipChildren, err
		}
		return ast.WalkContinue, nil
	})
}

func renderContent(prepared *Page, config Config, files map[string]reference) error {
	references := references{prefix: config.Site.URL, source: prepared.Source, files: files}
	if prepared.pageImage && prepared.Data.Image != nil {
		if err := resolvePageImage(prepared, references); err != nil {
			return err
		}
		prepared.Data.Image.Canonical = publicURL(config.Host, prepared.Data.Image.URL)
	}
	document, err := prepareMarkdownAST(prepared, config, references)
	if err != nil {
		return err
	}
	return renderPreparedMarkdown(prepared, document, config, references)
}

func prepareMarkdownAST(prepared *Page, config Config, references references) (preparedMarkdown, error) {
	captions := &imageCaptionParser{captions: make(map[*ast.Image]string)}
	markdown := newMarkdown(captions)
	document := markdown.Parser().Parse(text.NewReader(prepared.body))
	if captions.err != nil {
		return preparedMarkdown{}, fmt.Errorf("%s: %w", prepared.Source, captions.err)
	}
	if err := prepareHeadingIDs(document, prepared.body); err != nil {
		return preparedMarkdown{}, fmt.Errorf("%s: heading targets: %w", prepared.Source, err)
	}
	removeCaptionMarkers(captions.markers)
	nodes := markdownNodes{references: references}
	if err := ast.Walk(document, nodes.visit); err != nil {
		return preparedMarkdown{}, fmt.Errorf("%s: resolve Markdown: %w", prepared.Source, err)
	}
	if err := replaceCaptionedImages(prepared, markdown, nodes.images, captions.captions, references); err != nil {
		return preparedMarkdown{}, err
	}
	wrapTaskCheckBoxes(nodes.tasks)
	return preparedMarkdown{
		markdown: markdown, document: document, codeBlocks: nodes.codeBlocks, tables: nodes.tables,
	}, nil
}

func newMarkdown(captions *imageCaptionParser) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignNone)),
			extension.Strikethrough, extension.TaskList),
		goldmark.WithParserOptions(parser.WithHeadingAttribute(),
			parser.WithInlineParsers(util.Prioritized(captions, 50))),
		goldmark.WithRendererOptions(goldhtml.WithUnsafe(),
			renderer.WithNodeRenderers(util.Prioritized(markupRenderer{}, 50))),
	)
}

// markdownNodes resolves references and collects nodes that later steps
// replace, so the document is walked only once.
type markdownNodes struct {
	references references
	images     []*ast.Image
	codeBlocks []*ast.FencedCodeBlock
	tables     []*extensionast.Table
	tasks      []*extensionast.TaskCheckBox
}

func (nodes *markdownNodes) visit(node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	switch node := node.(type) {
	case *ast.Paragraph:
		markStandaloneLink(node)
	case *ast.Link:
		resolved, err := nodes.references.resolve(decodeDestination(node.Destination))
		if err != nil {
			return ast.WalkStop, err
		}
		node.Destination = util.EscapeHTML([]byte(resolved))
	case *ast.Image:
		resolved, err := nodes.references.resolveImage(decodeDestination(node.Destination))
		if err != nil {
			return ast.WalkStop, err
		}
		node.Destination = util.EscapeHTML([]byte(resolved))
		nodes.images = append(nodes.images, node)
	case *ast.FencedCodeBlock:
		nodes.codeBlocks = append(nodes.codeBlocks, node)
	case *extensionast.Table:
		nodes.tables = append(nodes.tables, node)
	case *extensionast.TableCell:
		if node.Alignment != extensionast.AlignNone {
			node.SetAttributeString("class", []byte("align-"+node.Alignment.String()))
		}
	case *extensionast.TaskCheckBox:
		nodes.tasks = append(nodes.tasks, node)
	}
	return ast.WalkContinue, nil
}

func markStandaloneLink(paragraph *ast.Paragraph) {
	if paragraph.ChildCount() != 1 {
		return
	}
	switch paragraph.FirstChild().(type) {
	case *ast.Link, *ast.AutoLink:
		paragraph.SetAttributeString("class", []byte("standalone-link"))
	}
}

func removeCaptionMarkers(markers []ast.Node) {
	for _, marker := range markers {
		if parent := marker.Parent(); parent != nil {
			parent.RemoveChild(parent, marker)
		}
	}
}

func wrapTaskCheckBoxes(tasks []*extensionast.TaskCheckBox) {
	for _, task := range tasks {
		parent := task.Parent()
		parent.InsertBefore(parent, task, &markup{value: "<label>"})
		parent.AppendChild(parent, &markup{value: "</label>"})
	}
}

func renderPreparedMarkdown(prepared *Page, staged preparedMarkdown, config Config, references references) error {
	for _, block := range staged.codeBlocks {
		rendered, err := renderCode(block, prepared.body, codeOptions{highlight: config.Site.Syntax.Highlight, references: references})
		if err != nil {
			return fmt.Errorf("%s: code block: %w", prepared.Source, err)
		}
		block.Parent().ReplaceChild(block.Parent(), block, &markup{value: rendered})
	}
	for _, table := range staged.tables {
		var rendered bytes.Buffer
		if err := staged.markdown.Renderer().Render(&rendered, prepared.body, table); err != nil {
			return fmt.Errorf("%s: render table: %w", prepared.Source, err)
		}
		table.Parent().ReplaceChild(table.Parent(), table, &markup{
			value: "<div class=\"table-wrapper\" tabindex=\"0\">\n" + rendered.String() + "</div>\n",
		})
	}
	var rendered bytes.Buffer
	if err := staged.markdown.Renderer().Render(&rendered, prepared.body, staged.document); err != nil {
		return fmt.Errorf("%s: render Markdown: %w", prepared.Source, err)
	}
	prepared.Data.Body = template.HTML(rendered.String()) // #nosec G203 -- publisher-authored Markdown and HTML are trusted (ADR 0015)
	return nil
}

func prepareHeadingIDs(document ast.Node, source []byte) error {
	ids := parser.NewContext().IDs()
	ids.Put([]byte("main"))
	ids.Put([]byte("page-title"))
	explicit := make(map[string]bool)
	var automatic []*ast.Heading
	err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		heading, ok := node.(*ast.Heading)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		for _, attribute := range heading.Attributes() {
			if string(attribute.Name) != "id" {
				return ast.WalkStop, fmt.Errorf("unsupported heading attribute %q; only id is supported", attribute.Name)
			}
		}
		value, exists := heading.AttributeString("id")
		if !exists {
			automatic = append(automatic, heading)
			return ast.WalkContinue, nil
		}
		id, ok := value.([]byte)
		if !ok || len(id) == 0 || bytes.ContainsAny(id, "\x00 \t\n\r\f\v") {
			return ast.WalkStop, fmt.Errorf("explicit heading ID must be nonempty text without ASCII whitespace or null characters")
		}
		name := string(id)
		if name == "main" || name == "page-title" || strings.HasPrefix(name, "cress-") {
			return ast.WalkStop, fmt.Errorf("explicit heading ID %q is reserved for theme or generated markup", name)
		}
		if explicit[name] {
			return ast.WalkStop, fmt.Errorf("duplicate explicit heading ID %q", name)
		}
		explicit[name] = true
		ids.Put(id)
		return ast.WalkContinue, nil
	})
	if err != nil {
		return err
	}
	// Reserve explicit IDs before allocating automatic IDs, even when the
	// explicit heading appears later in the source.
	for _, heading := range automatic {
		var line []byte
		if last := heading.Lines().Len() - 1; last >= 0 {
			segment := heading.Lines().At(last)
			line = segment.Value(source)
		}
		id := parser.NewContext().IDs().Generate(line, ast.KindHeading)
		if bytes.HasPrefix(id, []byte("cress-")) {
			id = append([]byte("heading-"), id...)
		}
		heading.SetAttributeString("id", ids.Generate(id, ast.KindHeading))
	}
	return nil
}

func resolvePageImage(prepared *Page, references references) error {
	image := prepared.Data.Image
	resolved, err := references.resolveImage(image.URL)
	if err != nil {
		return fmt.Errorf("%s: image.src: %w", prepared.Source, err)
	}
	image.URL = resolved
	for index := range image.Caption {
		if image.Caption[index].URL != "" {
			resolved, err := references.resolve(image.Caption[index].URL)
			if err != nil {
				return fmt.Errorf("%s: image.caption: %w", prepared.Source, err)
			}
			image.Caption[index].URL = resolved
		}
	}
	return nil
}

// replaceCaptionedImages keeps image indexes stable because inline caption
// IDs derive from them.
func replaceCaptionedImages(prepared *Page, markdown goldmark.Markdown, images []*ast.Image, captions map[*ast.Image]string, references references) error {
	for index, image := range images {
		caption, exists := captions[image]
		if !exists || caption == "" {
			continue
		}
		parts, err := parseCaption(caption, references.resolve)
		if err != nil {
			return fmt.Errorf("%s: image caption: %w", prepared.Source, err)
		}
		if len(parts) == 0 {
			continue
		}
		for ancestor := image.Parent(); ancestor != nil; ancestor = ancestor.Parent() {
			if ancestor.Kind() == ast.KindLink || ancestor.Kind() == ast.KindImage {
				return fmt.Errorf("%s: captioned images must not be nested inside links or image alternatives", prepared.Source)
			}
		}
		var rendered bytes.Buffer
		if err := markdown.Renderer().Render(&rendered, prepared.body, image); err != nil {
			return fmt.Errorf("%s: render image: %w", prepared.Source, err)
		}
		parent := image.Parent()
		if (parent.Kind() == ast.KindParagraph || parent.Kind() == ast.KindTextBlock) && parent.ChildCount() == 1 {
			parent.Parent().ReplaceChild(parent.Parent(), parent, &markup{
				value: "<figure>" + rendered.String() + "<figcaption>" + captionHTML(parts) + "</figcaption></figure>\n",
			})
		} else {
			id := "cress-caption-" + strconv.Itoa(index+1)
			parent.ReplaceChild(parent, image, &markup{
				value: `<span class="captioned-image" role="group" aria-describedby="` + id + `">` +
					rendered.String() + `<span id="` + id + `" class="image-caption">` + captionHTML(parts) + "</span></span>",
			})
		}
	}
	return nil
}
