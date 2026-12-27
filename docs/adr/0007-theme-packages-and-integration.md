# Integrate complete local theme packages with explicit compatibility

Status: accepted; bundled-theme count superseded by
[ADR 0020](0020-third-bundled-theme.md).

Date: 2026-10-15.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Cress needs curated built-in themes and third-party themes that work
offline. Package selection must be predictable, and public assets must
remain distinct from private sources.

Themes also need explicit runtime compatibility and labels for the site's
configured language. These are theme integration concerns, not shared
schema policy or template execution mechanics.

Considered options:

- Complete local theme packages with separate sources and public assets.
- Only built-in themes with fixed presentation.
- Remote themes downloaded during generation.
- Copy entire theme packages into public output.

## Decision

Chosen option: "Complete local theme packages with separate sources and
public assets", because it supports offline customization without
accidental source publication.

Embed the two built-in themes and a minimal renderable theme skeleton in
the executable. Built-in rendering and theme initialization need no
separate runtime files or downloads. The skeleton is developer scaffolding,
not another selectable built-in theme.

Use a consistent package contract for built-in themes, local themes, and
the skeleton. Separate the JSON manifest, templates, designated public
assets, and theme-owned TOML translations.
Publish only public assets in a theme-specific namespace, subject to
the same collision checks as other output.

A bundled theme remains a named presentation package, with the same
responsibilities as a third-party theme. Embedding changes how the package
is distributed, not its role or access to generator internals.
[The rendering boundary](0008-rendering-and-template-trust-boundary.md)
defines generator and presentation ownership.

Themes own styling, including responsive layout and overflow behavior.
Content preparation supplies semantic HTML and useful class hooks without
prescribing presentation or injecting styles. Structural wrappers may
provide keyboard access; themes decide how to present them.

Ordinary site and brand settings remain separate from the open theme
customization area established by the shared contract policy.
Built-in themes use the brand color as their accent so operators can
rebrand without copying a theme. Cress warns about inadequate contrast
without failing generation.
Themes explicitly consume and document the custom values they support.

Resolve the selected name locally before using a built-in theme.
A same-name local package replaces the complete built-in package.
Do not merge packages or inherit missing files.

Use a built-in theme only when the local package is absent. Invalid,
incompatible, incomplete, or unreadable local packages fail without
fallback. A lookup error is not evidence of absence.

Maintainers obtain and update local packages separately. Cress does not
download them or update them with built-in theme releases.

Each theme declares a minimum Cress version and one supported major.
A stable runtime must match that major and meet the minimum version.
The minimum must belong to the declared major; arbitrary compatibility
ranges are not part of this model.

Validate compatibility before rendering. Missing, invalid, or incompatible
declarations fail with actionable diagnostics.
A manifest's schema release identity does not replace the theme's runtime
compatibility declaration.

Use the theme's plain-text label map for the configured site language.
When a requested label is missing, warn and use its English value. If that
is missing too, show a visible placeholder. Treat blank required 404 labels
as missing, while preserving explicitly empty optional labels. Invalid
locale files remain errors. Themes own their label keys; no universal
catalog is required.

## Consequences

- Good, because local customization remains complete and predictable.
- Good, because source files stay separate from public output.
- Good, because compatibility failures occur before rendering.
- Good, because missing translations are visible without blocking a site.
- Bad, because maintainers manage third-party packages separately.
- Bad, because unschematized custom values rely on theme documentation.
- Bad, because missing translations can produce mixed-language output.
