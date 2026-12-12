package render

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/cozybadgerde/cress/internal/page"
	"github.com/cozybadgerde/cress/internal/render/templatecheck"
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
	parsed, notFoundTitle, err := templatecheck.Parse(templatecheck.Source{
		Name: pkg.Manifest.Name, Templates: pkg.Templates, Required: theme.RequiredTemplateNames(),
		Asset: pkg.AssetURL, Label: pkg.Label,
	})
	if err != nil {
		return nil, err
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
