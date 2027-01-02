# Architecture document

The [PRD](PRD.md) explains the product's purpose and scope. This document
describes its architecture; the ADRs below record decision rationale.

## System context

Cress is a single executable. Generation uses local inputs and embedded
themes, so builds and previews work without network access. The executable
makes no network requests. Installing and updating Cress, theme downloads,
deployment, and hosting stay outside Cress.

```text
                 site project
    configuration, content, assets, local themes
                       |
                       v
  maintainer --> cress executable --> deployable output --> external deployment
                 (built-in themes,
                  skeleton embedded)
                       |
                       v
               private preview output --> local browser
```

| Actor or system | Relationship |
|-----------------|--------------|
| Maintainer | Runs `cress site` and `cress theme` commands and owns the site project. |
| Business owner | Supplies Markdown content through the maintainer. |
| Theme author | Builds a local theme package against the theme contract. |
| Deployment tooling | Copies deployable output to a host. Not part of Cress. |
| Site visitor | Uses the deployed static site. |

Generation reads only local inputs and embedded themes. It never uploads,
fetches referenced resources, or executes embedded code. See
[ADR 0002](adr/0002-offline-generation-and-deployment-boundary.md).

## Responsibilities

Cress is one generator with four responsibilities. They describe ownership
and test boundaries, not required packages or interfaces
([ADR 0008](adr/0008-rendering-and-template-trust-boundary.md)).

| Responsibility | Owns | Does not own |
|----------------|------|--------------|
| Generator | Coordinates a build or preview, collects diagnostics, and propagates failures. | Content rules, template logic, or filesystem replacement rules. |
| Content preparation | Loading and validating configuration and frontmatter, metadata resolution, drafts, routes, URLs, navigation, lists, Markdown-to-HTML conversion, captions, and asset ownership. | Page layouts or presentation. |
| Page renderer | Selecting templates by resolved page type and composing the render model with theme templates into page HTML. | Discovering, filtering, or reordering content. |
| Output handling | Staging, collision checks, ownership checks, writer locking, complete replacement, recovery, and preview session cleanup. | Deciding what content exists. |

Two supporting areas serve these responsibilities:

- **Theme integration** resolves the selected theme package, checks its
  manifest and runtime compatibility, and loads its templates, public
  assets, and labels ([ADR 0007](adr/0007-theme-packages-and-integration.md)).
- **CLI** maps `cress <scope> <action>` commands onto the generator and
  reports outcomes and exit status
  ([ADR 0009](adr/0009-workflow-cli.md)).

### Render model

The render model is the only data a theme sees. It holds prepared site
data, resolved navigation, the current page's metadata and rendered body,
list entries, title-image captions, theme labels, and the open theme
customizations. All URLs in it are already resolved for the deployment
path.

Themes do not receive raw configuration, the content tree, or generator
internals. Rendered HTML stays distinct from plain values, which keep
contextual escaping. The render model is a documented theme contract and
follows the [compatibility policy](adr/0004-shared-contract-policy.md).

## Build flow

A build runs these stages in order. Preparation failures leave previous
output untouched. Publication failures restore verified output where possible;
cleanup errors after confirmed publication leave the new result in place.

1. **Acquire.** Take the site-wide OS advisory writer lock and recover only
   verified interrupted transactions. Hold ownership for the whole build.
2. **Load.** Read the site configuration, Markdown files, page assets,
   shared static files, and configured snippets. Parse TOML configuration
   and frontmatter.
3. **Validate.** Reject malformed input and invalid known fields. Warn
   about unknown fields. Keep open theme customizations as custom data.
4. **Resolve.** Apply site metadata defaults and explicit page overrides,
   page types, and draft visibility. Derive directory-index routes and
   resolve generator-owned URLs beneath the deployment path.
5. **Prepare.** Convert Markdown to HTML, resolve Markdown links and
   images, highlight code, render captions, build list entries, and
   prepare navigation and publication metadata.
6. **Select theme.** Use a same-name local package when one exists, and
   a built-in theme only when it is absent. An invalid local package
   fails. Check compatibility, required page-type support, and labels
   before rendering.
7. **Render.** Compose each page from the render model and theme
   templates.
8. **Stage.** Write pages, `404.html`, sitemap, `robots.txt`, page assets,
   shared static files, and public theme assets into a staging area. Reject
   destination collisions and name the competing sources.
9. **Publish.** Verify ownership of the target and replace the previous
   output as a complete result. Restore it on
   failure where possible.

Current content preparation first inventories pages and designated assets,
then resolves visible sources through a complete source-to-public-URL map.
Excluded drafts and their assets never enter that map. Explicit
draft-inclusive preview prepares included drafts normally.
Only after resolution and
Markdown preparation does the generator compose pages and submit all page
and asset destinations to the output collision checker.

List preparation selects logical direct children from visible ordinary
pages after image and caption URLs are resolved. It supplies metadata-only
entries in their final order. Publication preparation creates canonical
URLs and XML sitemap/robots files without inspecting filesystem clocks;
generated files share the same collision checker as local assets. Redirect
pages for the `aliases` of visible pages are prepared the same way, without
theme templates, and stay out of the sitemap.

Content preparation can run and be tested without templates. The renderer
can be tested with a hand-built render model.

### Output transaction

`internal/output.Writer` binds to one confined output target at construction.
A separate private site-lock owner holds an OS `flock` on the persistent
`.cress/writer.lock` file. Normal builds retain that lock with their writer;
preview attempts retain it separately while writing to their session target.
Canonical site aliases share that inode.
Theme initialization takes the same lock without preparing generated output,
so builds never read a partly created theme.
A private versioned record pairs the current output token with
`public/.cress-output.json`; the marker's path is reserved by the collision
checker. New and empty destinations need no previous ownership token.

Before staging, the record names a new random token, the previous token,
and whether a public directory exists. A complete stage advances from
`staging` to `ready`. Publication moves previous output to the recorded
backup and the stage to `public/`. Verified promotion advances to
`published` before backup cleanup. Each state update writes an exclusive
`output.next` and renames it over `output.json`.

Recovery checks real directories, regular marker files, matching tokens,
and allowed path combinations. It restores interrupted previous output or
retains confirmed new output, never promotes a merely staged directory.
Unexpected paths or an uncommitted next record stop with preserved
evidence. Cleanup failure remains an error without rolling back published
output. The [build and preview document](OUTPUT.md#output-protection) owns migration and
manual-recovery guidance.

## Preview flow

Preview reuses the full build flow for every rebuild.

- `cress site preview` fixes draft visibility for the running session.
  Configured site snippets stay out unless `--include-snippets` is set.
  Native fsnotify events cover the configuration, source trees, and configured
  snippet directories, not deployable output or private writer state.
- Each session owns a private temporary output directory and a fixed
  draft and snippet choice. Sessions never share output or touch deployable
  output.
- The session serves its last verified output. A failed rebuild keeps
  that output and reports the failure.
- Source edits schedule a rebuild. Edits during a rebuild schedule
  another one, so the latest source is never lost. Output changes never
  trigger rebuilds.
- A rebuild blocked by another writer stays pending and retries. Other
  failures do not retry.
- If no verified output remains, the session stops serving and exits
  unsuccessfully with recovery guidance.
- Orderly shutdown removes the session's output. Output that no longer
  verifies is kept for inspection. Interrupted sessions leave their
  directory for manual or operating-system cleanup.

See [ADR 0010](adr/0010-staged-output-and-ownership.md) and the
[build and preview document](OUTPUT.md).

### Preview implementation

`internal/output.Session` creates one owner-only directory per session in
OS temporary storage with a random name. Preview prints its path at startup.
`Close` removes it when its output verifies or nothing was published, and
otherwise keeps it and reports the path.

A preview build takes the same site writer lock as a normal build, but
opens only its session's output state, not deployable recovery state.
Generation prepares the same pages, assets, and templates, with explicit
draft visibility and snippet inclusion. Writer outcomes include a verified
output token so a failed attempt can distinguish restored or confirmed output
from an unusable target. Output errors remain errors even when a token is
usable.

`internal/preview` owns loopback HTTP serving, watcher lifetime, and rebuild
scheduling. Directory watches detect atomic saves and are updated when
source directories are created, moved, or removed. A buffered dirty signal
retains changes during a synchronous build. Debouncing coalesces edits;
busy writers schedule timed retries, while other failures await an edit.
Watcher failure stops rather than silently losing edits.

An HTTP read gate prevents requests from using output while publication
or restoration runs. Serving holds no site writer lock. A changed output
token reopens the verified root; restored output retains the old root.
Serving honors the configured deployment prefix, hides the ownership
marker, and disables directory listings. Signal cancellation stops the
watcher and server before verified session cleanup.

## Failure and trust boundaries

| Boundary | Rule | Source |
|----------|------|--------|
| Inputs | Malformed input and invalid known fields fail. Unknown fields warn. | [ADR 0004](adr/0004-shared-contract-policy.md) |
| Output ownership | Never replace nonempty output that Cress cannot prove it owns. Refuse symlinks and non-directories. | [ADR 0010](adr/0010-staged-output-and-ownership.md) |
| Writers | One writer per site through OS advisory locking. Explicit builds and preview startup fail fast. | [ADR 0010](adr/0010-staged-output-and-ownership.md) |
| Recovery | Restore verified output or stop with guidance. Never guess destructive repairs. | [ADR 0010](adr/0010-staged-output-and-ownership.md) |
| Drafts | Draft visibility is per build or session and never leaks into deployable output. | [ADR 0010](adr/0010-staged-output-and-ownership.md) |
| Themes | Templates are trusted, not sandboxed. Helpers expose no filesystem, network, environment, or shell access. | [ADR 0008](adr/0008-rendering-and-template-trust-boundary.md) |
| Theme installation | Maintainers download and extract themes outside Cress. Cress never fetches or replaces local themes. | [ADR 0027](adr/0027-manual-theme-installation.md) |
| Authored content | Markdown and raw HTML are trusted and not sanitized. Authored HTML URLs pass through unchanged. | [ADR 0015](adr/0015-trusted-markdown-and-raw-html.md) |
| Publication | Only page output, generated metadata, assets, and designated public theme assets are published. | [ADR 0003](adr/0003-content-tree-and-routes.md) |

Failures are reported with an unsuccessful exit status. Cress does not
hide failures or substitute silent fallbacks.

## Development structure

The executable entry point is `cmd/cress`. Current implementation packages
follow the responsibilities above:

| Package | Responsibility |
|---------|----------------|
| `internal/command` | urfave/cli command definitions and terminal reporting. |
| `internal/console` | Labeled terminal messages, with styling only for terminals. |
| `internal/generator` | Build coordination. |
| `internal/content` | Site/frontmatter validation, metadata, navigation, source and asset discovery, routes, draft exclusion, URL resolution, captions, and Markdown highlighting. |
| `internal/page` | Prepared page data shared by content preparation and rendering. |
| `internal/render` | Theme-template parsing and page composition. |
| `internal/theme` | Package discovery, manifests, compatibility, labels, public assets, and offline initialization. |
| `internal/output` | Destination checks, confined staging, ownership, OS writer locking, replacement, and verified recovery. |
| `internal/preview` | Loopback serving, native source watching, serialized rebuilds, retries, and preview lifecycle coordination. |
| `internal/scaffold` | Non-overwriting site initialization from embedded example sources. |

Dependencies point from the CLI and generator toward content preparation,
rendering, and output handling. The renderer depends only on the render
model, not on content preparation internals. Interfaces appear at a real
test seam or a second implementation.

Prefer the Go standard library, including `html/template` for rendering.
The theme skeleton, all three complete built-in packages, and site scaffold are
embedded in the executable. The [user](USER.md) and [content](CONTENT.md) guides and the
[build and preview document](OUTPUT.md) describe usage, and the [theme developer guide](THEME-DEVELOPMENT.md) owns the render-model
fields.
See the [developer guide](DEVELOPER.md) for commands and layout.

Release hooks use go-licenses to generate CSV dependency-license reports
and notice text. Outputs are release artifacts, not checked-in catalogues
or application code. Cosign signs the checksum manifest covering archives
and reports.
See the [release guide](RELEASE.md).

## Architecture decision records

ADRs use a lightweight Nygard-style format:

- A title naming the decision.
- Status and original decision date, followed by the decision-maker and
  dated amendment or supersession notes where relevant.
- **Context:** the problem, constraints, and alternatives considered.
- **Decision:** the chosen approach and why it was chosen.
- **Consequences:** benefits, costs, and limitations of that choice.

Records describe decisions, not current implementation or task progress.
Commands, configuration examples, layouts, and test checklists belong in
the guides or implementation documentation. Product requirements belong in
the PRD.

Preserve original dates and decision history. Mark a replaced decision as
superseded; for a partial replacement, identify which part changed and which
remains accepted. Do not rewrite an earlier choice as if it were the later
decision.

ADRs do not link to guides, the PRD, architecture documentation, or code.
Those documents link to the records instead. Keep ADR-to-ADR links where
they explain decision relationships or history, and external references
only where they support the rationale. Avoid general reading lists.

The following index includes accepted and superseded decisions:

- [0001: Implementation language](adr/0001-go-implementation-language.md).
- [0002: Offline generation and deployment boundary](adr/0002-offline-generation-and-deployment-boundary.md).
- [0003: Free-form content and directory-index routes](adr/0003-content-tree-and-routes.md).
- [0004: Shared contract policy](adr/0004-shared-contract-policy.md).
- [0005: Authoring formats](adr/0005-toml-authoring-formats.md).
- [0006: Configuration and metadata model](adr/0006-configuration-and-metadata-model.md).
- [0007: Theme packages and integration](adr/0007-theme-packages-and-integration.md)
  (bundled-theme count superseded by 0020).
- [0008: Generation pipeline and page renderer](adr/0008-rendering-and-template-trust-boundary.md).
- [0009: Scope-first CLI commands](adr/0009-workflow-cli.md).
- [0010: Complete output, ownership, and recovery](adr/0010-staged-output-and-ownership.md).
- [0011: BSD-3-Clause and license review](adr/0011-bsd-3-clause-license.md).
- [0012: Signed releases with GoReleaser](adr/0012-release-artifacts.md)
  (bundled-theme count superseded by 0020).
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
- [0023: Theme discovery and installation](adr/0023-external-theme-distribution.md)
  (installation command superseded by 0027).
- [0024: Interactive site initialization](adr/0024-interactive-site-initialization.md).
- [0025: Explicit release check](adr/0025-explicit-release-check.md)
  (superseded by 0028).
- [0026: External build checks](adr/0026-external-build-checks.md).
- [0027: Manual theme installation](adr/0027-manual-theme-installation.md).
- [0028: Install and update with a script](adr/0028-install-script-updates.md).
- [0029: Redirect moved pages with aliases](adr/0029-page-aliases.md).

## Next steps

- [Developer guide](DEVELOPER.md): set up the source and make a change.
- [Theme developer guide](THEME-DEVELOPMENT.md): the render model that
  themes receive.
- [Product requirements](PRD.md): what Cress should do and why.
