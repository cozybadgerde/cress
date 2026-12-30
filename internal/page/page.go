package page

import "html/template"

// Type identifies an explicitly resolved page behavior.
type Type string

const (
	// Ordinary is an ordinary content page.
	Ordinary Type = "ordinary"
	// Landing is a landing page with distinct template selection.
	Landing Type = "landing"
	// List is a page with a prepared collection.
	List Type = "list"
)

// Image holds a resolved image URL and its plain-text alternative.
type Image struct {
	URL string
	// Canonical is the full public URL, or "" without a configured host.
	Canonical string
	Alt       string
	Caption   []CaptionPart
	// Focus is "" or a crop keyword such as "top" or "bottom-left".
	Focus string
}

// CaptionPart is escaped caption text, optionally linked to a prepared URL.
type CaptionPart struct {
	Text string
	URL  string
}

// Link holds a resolved navigation destination and plain-text label.
type Link struct {
	Label string
	URL   string
}

// Navigation holds ordered, prepared main, footer, and social links.
type Navigation struct {
	Main   []Link
	Footer []Link
	Social []Link
}

// Site contains prepared site presentation data, not raw configuration.
type Site struct {
	Title       string
	Copyright   string
	Language    string
	URL         string
	Notice      template.HTML
	Navigation  Navigation
	Custom      map[string]any
	Brand       Brand
	Syntax      Syntax
	Snippets    Snippets
	Stylesheets []string
}

// Snippets contains trusted publisher HTML fragments for the document head
// and the end of the body.
type Snippets struct {
	Head    []template.HTML
	BodyEnd []template.HTML
}

// Syntax holds prepared syntax-presentation settings.
type Syntax struct {
	Highlight bool
}

// Brand holds optional presentation values with prepared asset URLs.
type Brand struct {
	Color   string
	Logo    *Image
	Favicon string
	Fonts   Fonts
}

// Fonts holds optional, prepared font asset URLs for each text role.
type Fonts struct {
	Heading string
	Body    string
}

// Page holds prepared page data, without source or generator access.
type Page struct {
	Title       string
	Description string
	Type        Type
	URL         string
	Image       *Image
	Body        template.HTML
	Site        Site
	Canonical   string
	// StructuredData is schema.org JSON-LD for the home page, or nil.
	StructuredData map[string]any
	PublishedAt    string
	UpdatedAt      string
	Excerpt        string
	Entries        []Entry
	// Pagination is nil unless the list is split into numbered pages.
	Pagination *Pagination
	// Feed is the list's Atom feed URL, or "" without a host or dated entries.
	Feed string
}

// Pagination holds prepared links between the numbered pages of a list.
type Pagination struct {
	Number   int
	Total    int
	Previous string
	Next     string
	Pages    []PageLink
}

// PageLink is one numbered page of a list.
type PageLink struct {
	Number  int
	URL     string
	Current bool
}

// Entry holds prepared list metadata without an article body or nested entries.
type Entry struct {
	Title       string
	URL         string
	Description string
	Image       *Image
	PublishedAt string
	UpdatedAt   string
	Excerpt     string
}
