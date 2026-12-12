# Product requirements document

Status: approved.

Target release: 1.0.0.

Product owner: Daniel Schier (Cozy Badger).

Date: 2026-11-08.

## Motivation

Static site generators such as Jekyll, Hugo, and MkDocs can produce websites,
but some focus on specific use cases while others bring complex, opinionated
workflows. Hugo, for example, documents build pipelines for CSS, images,
JavaScript, Sass, and Tailwind CSS. For small-business sites with pages for
services, menus, opening hours, contact details, and occasional articles, that
machinery can add setup and decisions beyond the site's needs. Cress focuses
on generating those sites from local content, configuration, and a theme.

## Product purpose

Cress is an open-source static site generator for small-business websites.
It turns local content, configuration, and a theme into deployable static
files. It does not deploy those files.

The primary maintainer is a technical person at Cozy Badger or an
open-source enthusiast. The website serves a solopreneur or small business,
such as a restaurant, coach, photographer, or freelance consultant.
Open-source project sites and other general-purpose sites can use Cress
as well. When needs conflict, small-business requirements guide decisions.

Business owners can prepare Markdown in their preferred editor and send it
to the maintainer. The maintainer builds locally or through continuous
integration and continuous delivery (CI/CD).

The [ADRs](adr/) provide architectural guidance and guardrails. Agreed field
names and observable behavior are part of the product contract. Implementation
and its documentation define the remaining authoring syntax, package layouts,
algorithms, and setup instructions.

## Product principles

- Prefer predictable, documented behavior over implicit conventions.
- Keep the initial site structure and central configuration easy to grasp.
- Provide curated themes suited to small businesses.
- Keep content separate from presentation and deployment.
- Report mistakes rather than silently changing the author's intent.
- Build what small businesses need today, and keep the rest simple.

## Users and use cases

| User | Need |
|------|------|
| Technical maintainer | Initialize, customize, preview, and generate a site reliably |
| Business owner | Supply Markdown content without learning a template language |
| Theme author | Build and test a theme against a documented contract |
| Site visitor | Access usable, responsive, accessible business information |

The first release supports company pages, services or menus, opening hours,
contact information, and occasional articles. Images support lightweight
photographic content.

## Scope

### Required in 1.0

- Ordinary content pages, landing pages, and explicit list pages.
- Main and footer navigation.
- Opening hours, contact information, menus, and services as page content.
- Site identity, brand settings, and page metadata.
- Basic search engine optimization (SEO), a sitemap, and `robots.txt`.
- Link previews for shared pages and structured profile details.
- A not-found page.
- Web feeds and pagination for list pages.
- Title images and inline images, without image transformation.
- Optional captions for inline images, title images, and fenced code blocks.
- One configured language per site.
- Three built-in themes and locally supplied third-party themes.
- Site initialization, static generation, and local preview.
- Theme initialization for theme development.
- Version information and usage help.
- Machine-readable schemas and human-readable authoring references.

## Authoring and content

Authors use Markdown with TOML frontmatter and one central TOML site
configuration. Site identity, brand values, theme customizations, navigation,
and Markdown rendering options remain distinct concerns.

Content organization is free-form rather than divided into mandatory page
and article trees. Page behavior is explicit, not inferred from business
directory names. Landing and list types are not restricted to section
index files.

Support page titles, descriptions, title images, draft status, and page
types. Site-wide defaults apply only to documented inheritable metadata;
explicit page values override them. There is no directory-level metadata
inheritance. Page type and draft status remain page-specific.

`published_at` records an optional reader-facing publication date;
`updated_at` records an optional last-update date. Dates do not schedule
publication; draft visibility remains separate.

Support an optional, page-specific `excerpt` frontmatter field as plain
text, escaped like ordinary metadata. It is separate from the page
description. If absent, provide no excerpt: do not extract body text or
fall back to the description.

Main and footer navigation are explicitly configured, flat, and ordered.
Each theme renders populated groups and omits empty groups.
Support internal page links and external HTTP/HTTPS links. Invalid known
values are errors.

Markdown tables are required. Menus and opening hours on pages are ordinary
tables or prose.

Expose a neutral structural hook for Markdown paragraphs containing only
one direct link. It applies independently of page type and position.
Content preparation does not designate a primary action or choose link
presentation; themes may use the hook with their own layout rules.
Authored HTML remains unchanged.

Support strikethrough and static task lists through Goldmark's individual
built-in extensions, without enabling the whole GitHub Flavored Markdown
(GFM) bundle. Strikethrough produces semantic deletion markup. Publishers
must explain important changes in words rather than rely on visual
strikethrough or its announcement by assistive technology.

Task lists display the completion state authored in Markdown using native
disabled checkboxes associated with their item's first paragraph. Preserve
inline formatting, links, ordered and unordered lists, and nested items.
Task lists are not forms: visitors cannot change or save completion state.
Publishers supply meaningful task text. No configuration or browser
JavaScript is required.

Treat publisher-authored Markdown bodies as trusted content. Allow inline
and block raw HTML without sanitization in builds and local previews.
Publishers must review imported, contributed, or copied HTML; local files
and previews are not a browser-content security boundary.

Pass authored HTML URLs through unchanged. Their correctness and
suitability for the deployment path are the author's responsibility.

Metadata, plain-text labels, and ordinary customization values remain
escaped. HTML in code spans and fenced blocks remains literal example
text. Generation does not execute embedded code or fetch resources
referenced by authored HTML; browsers may execute or load that content.

Syntax highlighting is enabled by default through `syntax.highlight` and can
be disabled. Themes receive the resolved setting and respect it: disabled
means no syntax coloring or alternative highlighter activation, while ordinary
code-block styling remains theme-owned. Recognized
code languages receive build-time highlighting without browser JavaScript.
Untagged and unrecognized languages remain plain code.

### Heading links

Every Markdown heading has an automatic link target unless the author
supplies an explicit ID. Explicit IDs take priority over automatic IDs
throughout the page. Duplicate explicit IDs are errors; repeated automatic
IDs receive numeric suffixes.

Use Goldmark's built-in automatic ID rules, including their non-ASCII
limitations. Authors can supply stable IDs when wording changes or an
automatic ID is unsuitable. Explain the syntax in the content guide.

Reserve `main`, `page-title`, and `cress-*` for theme and generated markup.
Automatic heading IDs avoid these names; explicit heading IDs using them
fail clearly. Themes must not introduce IDs that collide with content
headings. Authored raw HTML is unchanged; publishers remain responsible
for its IDs and collisions.

### Captions, attribution, and disclosures

Provide optional first-class captions for inline images, title images,
and fenced code blocks without requiring authors to write raw HTML.
Display provided captions with their associated image or code block.
Captions contain author-provided text and links for explanations, creator
credits, disclosures, or a combination of these uses.
Disclosures can include AI-generation notices where applicable.

Keep captions distinct from image alternatives and hover titles.
Caption text and link labels remain escaped; caption links follow the
existing URL policy. Captions do not change code escaping or syntax
highlighting.

Publishers decide when captions or disclosures are needed and supply their
wording. Cress does not infer creators, licenses, or AI generation.

### List pages

An explicit list page can be a section index or another page; its filename
does not restrict its type. Render its Markdown body as optional
introductory content before the generated entries. An empty collection is
valid: preserve the introduction and let the theme present the empty list
without an error or prescribed empty-state wording.

Select ordinary pages that are logical direct children of the list's
containing section. Exclude that section's own root page, the list itself,
and all landing and list pages. Do not recurse into deeper descendants.
Selection follows the page hierarchy, not physical Markdown-file depth.

For example, a list in `blog/list.md` can include `/blog/article/` from
either `blog/article.md` or `blog/article/index.md` as alternative source
layouts. `/blog/archive/article/` is outside that list's scope.

Apply the current build or preview's draft visibility before constructing
the collection. Themes receive the resulting entries, not hidden drafts.

| Ordering mode | Default direction |
|---------------|-------------------|
| Publication date, the default mode | Newest `published_at` first. |
| Resolved page title | A-Z. |

When dates or titles are equal, sort by published route in ascending order.
Reversing either mode reverses the complete included sequence.
`updated_at` does not affect ordering.

In chronological mode, warn about each otherwise eligible visible page
without `published_at` and omit it from the list. The page itself remains
generated normally. Do not invent a date; invalid known values still
follow the normal error policy. Alphabetical lists include undated pages
without missing-date warnings.

Entries contain prepared page metadata, including `excerpt` when provided,
not full article bodies or automatically generated excerpts. Themes choose
how to present the available metadata without changing membership or order.
Manual collections are ordinary Markdown links.

Split long lists into numbered pages. `[list] per_page` in `cress.toml`
sets the page size, 10 by default, and a list page's frontmatter overrides
it. `0` keeps every entry on one page. The first page keeps the list's
route; later pages use `<route>2/`, `<route>3/`, and so on. Every numbered
page repeats the introduction and title image, has its own canonical URL
and sitemap entry, and gives themes the page number, the total, and links
to the previous, next, and all pages.

Every list page publishes an Atom feed at `<route>feed.xml`, so readers can
follow it in a feed reader. The feed holds the 20 newest entries by
`published_at`, whatever the list's order, with the full rendered body and
the excerpt as summary. Feeds need the public origin, like the sitemap.
Warn about each undated entry and leave it out of the feed. A list without
dated entries has no feed. Themes receive the feed URL to advertise it.

## Routes and assets

Generate portable directory-index routes that do not depend on
hosting-specific extensionless-file rewrites.

Support deployment at both a domain root and beneath a URL prefix.
Cress-resolved navigation, page and asset URLs, canonical URLs, and sitemap
entries must resolve correctly in both cases. Authored HTML URLs remain
author-controlled.

The deployment path defaults to `/`; non-root publication requires an
explicitly configured path. A public origin is recommended for publication
metadata, but not required for ordinary browsing. Generator-owned internal
browsing links remain independent of that hostname.

Resolve site-root Markdown links and images beneath the configured
deployment path, and source-relative Markdown links and images to their
published destinations. External URLs remain unchanged.

Support page-owned assets and shared static files without transforming
their contents. Preserve asset ownership and relative organization without
confusing assets with content sections.

Reject conflicting output destinations rather than silently choosing a
source by precedence or build order. Report the conflicting sources.
Do not publish private configuration or theme sources, or allow paths to
escape their intended boundaries.

## Themes

Provide three built-in themes:

- A coach/freelancer theme.
- A more corporate small-business theme.
- A paper/Scandi editorial theme for makers, independent shops, cafes, and
  creative businesses, structurally distinct and useful without photographs.

All support the required content capabilities, responsive layouts, and
the accessibility target. Names and presentation contracts belong to the
[user guide](USER.md#choosing-a-theme) and
[third-theme decision](adr/0020-third-bundled-theme.md).

A theme is a named presentation package. Bundled and third-party themes
have the same role and follow the same integration contract. Bundling
changes delivery, not architectural ownership.

Built-in themes work without separate runtime files or downloads.
Provide an offline, minimal renderable theme skeleton for theme
initialization. It is developer scaffolding, not a selectable built-in theme.

Support trusted local third-party themes. A selected local theme takes
priority over a same-name built-in theme as a complete package, without
implicit merging or fallback from an invalid local package.

Themes present prepared content and metadata; changing a theme must not
redefine content selection, URLs, inheritance, or draft visibility.
Support ordinary, landing, and list rendering without silently substituting
another page type when required support is missing.

Cress prepares list membership, visibility, order, and entry data.
Each theme renders the introduction and prepared entry sequence without
discovering, filtering, or reordering source pages.

Cress renders inline-image and code-block captions as content and prepares
title-image caption data. Each theme renders provided title-image captions
and styles captioned content without dropping its text or links.
These responsibilities apply equally to bundled and third-party themes.

Brand settings help site owners carry their identity across themes. Let them
choose distinct typefaces for headings and body text alongside their existing
brand elements. Bundled themes apply configured typefaces and keep readable
fallbacks. Fonts come from the site project, not a remote service. Keep brand
identity distinct from theme-specific presentation. Themes document the
custom settings they consume.

Theme labels use the configured site language when available. Missing
translations produce warnings and use English labels or visible placeholders.

Reject incompatible themes before rendering, with actionable diagnostics.
Only designated public theme assets appear in generated output.

## Maintainer workflow

The CLI groups operations by scope, with site work under `cress site`
and theme development under `cress theme`. Version information and common
help remain accessible at the root. Site initialization produces a
ready-to-build site; theme initialization produces a renderable local
package. Neither silently overwrites user files.

Version information is offline. Cress itself never contacts the network; a
separate install script installs and updates it.

Generation works offline with local inputs and available themes, produces
deployable static files, and does not deploy them.

Normal builds exclude drafts. Preview includes drafts only when explicitly
requested for that session, not inherited from site configuration.
Rebuilding preserves that choice. Communicate draft visibility clearly.

Each preview session generates and serves its own output without requiring
or modifying deployable output. A session must not overwrite another
session's output or change its draft choice.

Preview is for trusted single-user machines. It listens on loopback but does
not authenticate local clients; isolation between users on shared hosts is
outside scope.

Source edits trigger automatic rebuilding. Invalid source edits report
actionable errors while the last successful preview remains available and
the server keeps running. The latest source changes must not be lost,
including edits that arrive during a rebuild. Generated output must not
trigger rebuilds.

If replacing preview output fails but previous output is successfully
restored, keep serving that verified output and watching for edits.
If replacement succeeds but cleanup fails, retain and serve the verified
new output.
Report either failure without claiming a successful rebuild.

If replacement or recovery leaves no verified usable output, stop serving
and exit unsuccessfully. Preserve recoverable content and evidence, and
provide actionable recovery guidance rather than speculative repairs.

An established preview keeps an automatic rebuild pending if another
writer blocks it, and retries when writer ownership becomes available.
Each running session must catch up to the latest source when generation
can succeed, without another edit or restart. Report the blocked rebuild
and pending retry without claiming success. This retry behavior applies
only to a busy writer, not other failures. Explicit builds and initial
preview startup fail immediately if another writer holds ownership.

Report rebuild outcomes in the terminal. Browser refresh is manual, and
preview serves the same pages a build produces.

Store preview output in private temporary session directories. Remove a
session's directory when it stops, and keep output that no longer verifies.
Show the directory so maintainers can remove leftovers after a crash.
Cleanup failures must be visible.

Build and preview-startup errors have an unsuccessful exit status suitable
for CI. Established previews report rebuild failures without presenting
incomplete output as successful. Unknown-key warnings alone do not fail an
otherwise valid build.

## Output safety

Cress replaces its generated output as a complete result, removing stale
files. Manual additions to recognized generated output are not preserved.

Validation, rendering, or copying failures must leave previous successful
output untouched. Do not overwrite unrelated directories or follow unsafe
output paths merely because they use an expected name.
Verify Cress ownership before replacing nonempty output. Refuse
unrecognized nonempty directories, symlinks, and non-directory targets
without changing them.

Output replacement and interruption handling must preserve recoverable output,
report failures, and avoid guessed destructive recovery. Ambiguous states
require actionable guidance rather than automatic deletion.

Coordinate competing writers so they cannot corrupt a site's output or
recovery state. Read-only preview serving must not prevent generation.
Replacement may interrupt readers; it is not guaranteed to look like one
instantaneous switch. Cress does not guarantee that output or recovery
state survives power loss.

## Contracts and validation

Publish JSON schemas and human-readable references for site configuration,
frontmatter, and theme manifests. Schemas describe the same contract as the
corresponding Cress release.

Malformed configuration, frontmatter, or theme manifests are errors.
Known fields used incorrectly are errors. Unknown fields produce warnings.
Keys inside the documented open theme-customization area are custom data,
not unknown core fields.

Make published schemas usable by compatible external validation tools,
without prescribing an editor or workflow. Schemas describe parsed data;
tools must parse TOML or extract frontmatter from Markdown as needed.
Schema checks cover parsed field structure and values. They do not replace
generation-time checks such as theme compatibility and output safety.

For supported site and theme contracts, preserve documented fields,
interfaces, behavior, and defaults across Cress 1.x minor and patch
releases. Breaking these contracts requires a new major release.
Older executables need not support new features.

Outside the documented open theme-customization area, unknown fields are
tolerated, not supported extensions. They have no stable-major
compatibility guarantee. Minor releases may recognize them and apply new
validation and behavior, even if previously warning-only inputs then fail
or change their output. Patch releases do not introduce newly recognized
fields.

New fields must preserve documented behavior and defaults when absent.
Within a stable major, Cress must not claim keys inside the documented
open customization area as core fields. Announce newly recognized fields
and their validation rules in release notes, with matching release schemas
and authoring references.

## Quality and distribution

### Accessibility

Cress owns the markup it generates directly from Markdown and preservation
of author-supplied accessibility information. Each theme owns its page
structure, navigation markup, styling, focus presentation, contrast, and
responsive behavior, whether bundled or third-party. Publishers own content
structure, image alternatives, and the effects of custom HTML and styles.

Default pages from each shipped theme follow accessibility best practices,
with Web Content Accessibility Guidelines (WCAG) 2.2 Level AA as a reference.
Focus on keyboard use, visible focus, meaningful structure, contrast,
resizing, and narrow screens.

Use linters and continuous integration (CI), with unit tests as the default
and integration tests where boundary coverage adds meaningful confidence.
A short human accessibility review happens before 1.0 and after relevant
markup or theme changes.

Document author responsibilities for image alternatives and content
structure, and the limits of custom colors, raw HTML, and third-party themes.

### Search engine optimization

Support page titles, descriptions, site defaults, canonical URLs, title
images, a sitemap, and `robots.txt`.

Pages carry link-preview metadata (Open Graph) from their title,
description, and title image, so shared links show a useful preview.
Publishers can describe who is behind the site once in its `[profile]`
configuration: a business, organization, club, or person. It holds a
schema.org type, name, address, contact details, and opening hours. Cress
publishes these details on the home page as structured data that search
engines understand.

Generate `404.html` at the output root with each theme's `404.gohtml`
template and translated labels. Common static hosts show it for unknown
addresses.

Without a public origin, generation succeeds with an actionable warning
and omits metadata that requires that origin. Do not invent a hostname or
advertise an omitted sitemap. Ordinary content and browsing remain usable.

### Platforms and releases

Support Linux for CI/build environments and Linux/macOS for development.
Release targets are macOS Apple Silicon, Linux ARM64, and Linux
Intel/AMD 64-bit. Generated files are independent of the generator's operating system.

Distribute versioned releases under BSD-3-Clause through GitHub Releases.
Provide downloadable archives with the executable, required licenses and
notices, and installation and verification instructions. Provide a
one-command install that verifies the download and also updates an existing
installation.

Users must be able to verify release authenticity and artifact integrity,
including the identity of the expected release publisher.
Publish a release-specific machine-readable software bill of materials
(SBOM) covering bundled code and assets, protected by release verification.

Review direct and transitive dependencies and non-code assets under their
own licenses. Dependency approval applies to license types, not individual
component approval records. Release checks reject unknown or unapproved
dependency licenses; bundled non-code assets need separate rights review.
The project license does not grant rights to third-party assets
or Cozy Badger trademarks.

macOS releases are not Apple-notarized; document the resulting trust
warning.

## Acceptance criteria for 1.0

1. An initialized site builds offline using each of the three built-in themes.
2. All three themes render ordinary, landing, and list pages, contact information,
   opening hours, menu tables, images, and ordered main/footer navigation.
3. Free-form content organization produces portable directory-index routes.
   Cress-resolved links and assets work at a domain root and beneath a URL
   prefix; authored HTML URLs are not rewritten.
4. Page-owned and shared assets are copied without transformation. Private
   sources stay private, and output collisions identify the sources.
5. A local third-party theme builds offline. Invalid or incompatible themes
   fail clearly without silent fallback.
6. Invalid known settings fail generation; unknown keys warn. Schemas agree
   with runtime validation and support external validation of parsed site
   configuration, frontmatter, and theme manifests without a required editor.
   Within a stable major, only minor releases may introduce newly recognized
   fields, with documented validation and behavior; formerly warning-only
   inputs may then fail.
   Preserve documented contracts and open theme customizations.
7. Normal builds exclude drafts. Draft-inclusive and draft-free previews
   are isolated from one another and from deployable output.
8. Preview starts without existing deployable output and rebuilds after
   source edits. Invalid edits retain the last successful preview and report
   errors. Recoverable publication or cleanup failures keep verified output
   available; unverifiable output stops serving and ends the session
   unsuccessfully with recovery guidance. Automatic rebuilds retry writer
   contention so competing sessions catch up without another edit or restart;
   explicit builds and initial preview startup remain fail-fast.
   Manual refresh shows successful changes.
9. Preview cleanup protects active sessions, unrelated files, and ambiguous
   recovery evidence, and reports failures.
10. Successful builds remove stale output. Generation failures preserve
    previous output; publication and interruption failures preserve
    recoverable state and refuse unsafe or ambiguous destructive actions.
    Competing writers cannot corrupt output.
11. Site and theme initialization work offline without silent overwrites.
    Version information, usage help, and maintainer workflows are documented.
12. Default pages produced with shipped themes pass automated checks and a
    human accessibility review, with fixes for barriers found. Author
    responsibilities are documented.
13. Releases cover the supported targets and work without separate built-in
    theme files. Authenticity and integrity verification accepts genuine
    artifacts and rejects tampering or unexpected publisher identities.
14. Release SBOMs cover bundled components and their license reviews.
    Required licenses and notices are supplied, and unknown or unapproved
    dependency licenses fail release checks. Bundled non-code assets have
    separately reviewed distribution rights.
15. Titles, descriptions, title images, canonical URLs, link previews,
    sitemap entries, and `robots.txt` reflect the documented metadata and
    deployment location.
    Without a public origin, generation warns and omits origin-dependent
    metadata while preserving ordinary browsing.
16. Syntax highlighting works without browser JavaScript, can be disabled,
    and leaves untagged or unrecognized code languages plain.
17. Metadata uses documented site defaults and explicit page overrides,
    without directory-level inheritance of metadata or page behavior.
18. Themes preserve required page-type behavior. Missing rendering support
    fails clearly; missing translations produce warnings and visible fallbacks.
19. Publisher-authored raw HTML renders without sanitization in builds and
    previews. HTML examples remain literal, ordinary values stay escaped,
    and generation neither executes embedded code nor fetches resources
    referenced by authored HTML. Authored HTML URLs pass through unchanged.
20. Optional captions for inline images, title images, and fenced code blocks
    display author-provided text and links with the associated content in
    all shipped themes. Keep image alternatives separate and preserve code
    escaping and syntax highlighting.
21. List pages select eligible logical direct children, apply current draft
    visibility, and provide reversible publication/title ordering with
    deterministic route ties. Chronological lists omit undated entries with
    warnings; alphabetical lists retain them. Introductions and empty lists
    render normally. Explicit plain-text excerpts are optional, with no
    automatic extraction or description fallback.
22. Markdown headings have deterministic link targets with optional explicit
    IDs, numeric suffixes for automatic collisions, explicit-ID priority,
    and clear errors for duplicate or reserved explicit IDs. Raw HTML
    remains unchanged and all shipped themes preserve heading targets.
23. Strikethrough renders as semantic deletion markup. Static task lists
    preserve authored completion state with labeled, disabled checkboxes
    and usable item links, including nested and ordered lists. All shipped
    themes render these features without scripts or new configuration.
24. Pages carry link-preview metadata, and configured profile details
    appear as structured data. Both use the public origin and follow the
    documented site defaults and page overrides.
25. Every shipped theme generates a `404.html` page with its `404.gohtml`
    template and labels, using the configured language where available.
26. Long list pages split into numbered pages with links between them, and
    each list page publishes an Atom feed of its newest dated entries.

## Decision records

Accepted ADRs record architectural decisions and their rationale.

- [0001: Implementation language](adr/0001-go-implementation-language.md).
- [0002: Offline generation and deployment boundary](adr/0002-offline-generation-and-deployment-boundary.md).
- [0003: Free-form content and directory-index routes](adr/0003-content-tree-and-routes.md).
- [0004: Shared contract policy](adr/0004-shared-contract-policy.md).
- [0005: Authoring formats](adr/0005-toml-authoring-formats.md).
- [0006: Configuration and metadata model](adr/0006-configuration-and-metadata-model.md).
- [0007: Theme packages and integration](adr/0007-theme-packages-and-integration.md).
- [0008: Generation pipeline and page renderer](adr/0008-rendering-and-template-trust-boundary.md).
- [0009: Scope-first CLI commands](adr/0009-workflow-cli.md).
- [0010: Complete output, ownership, and recovery](adr/0010-staged-output-and-ownership.md).
- [0011: BSD-3-Clause and license review](adr/0011-bsd-3-clause-license.md).
- [0012: Signed releases with GoReleaser](adr/0012-release-artifacts.md).
- [0013: Explicit site navigation](adr/0013-explicit-site-navigation.md).
- [0014: Public origin and deployment path](adr/0014-public-origin-and-deployment-path.md).
- [0015: Trusted Markdown and raw HTML](adr/0015-trusted-markdown-and-raw-html.md).
- [0016: Accessibility best practices](adr/0016-accessibility-baseline-and-assessment.md).
- [0017: Markdown heading targets](adr/0017-markdown-heading-targets.md).
- [0018: Strikethrough and static task lists](adr/0018-strikethrough-and-static-task-lists.md).
- [0019: Neutral standalone-link markup](adr/0019-neutral-standalone-link-markup.md).
- [0020: Third bundled theme](adr/0020-third-bundled-theme.md).
- [0021: Markdown captions](adr/0021-markdown-captions.md).
- [0022: Build-time syntax highlighting](adr/0022-build-time-syntax-highlighting.md).
- [0023: Theme discovery and installation](adr/0023-external-theme-distribution.md).
- [0024: Interactive site initialization](adr/0024-interactive-site-initialization.md).
- [0025: Explicit release check](adr/0025-explicit-release-check.md)
  (superseded by 0028).
- [0026: External build checks](adr/0026-external-build-checks.md).
- [0027: Manual theme installation](adr/0027-manual-theme-installation.md).
- [0028: Install and update with a script](adr/0028-install-script-updates.md).
