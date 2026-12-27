# Add first-class captions to Markdown

Status: accepted.

Date: 2026-10-20.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Business sites need captions for photo credits, licenses, and disclosures.
CommonMark has no caption syntax, so publishers would otherwise write raw
HTML. That HTML is trusted and opaque, bypasses theme styling, and makes
accessible associations the author's task.

Considered options:

- A `caption` attribute on images, code fences, and title images.
- Use the image title as the caption.
- Leave captions to raw HTML.

## Decision

Chosen option: "A `caption` attribute on images, code fences, and title
images", because it covers the needs with one small, explicit syntax.
Image titles keep their tooltip meaning, and raw HTML stays opaque.

Captions use one-line Markdown limited to text and links. Cress rejects
other syntax with a source-aware error instead of dropping it.

Associate captions accessibly with standalone images, inline images, code
blocks, and title images. Content preparation owns captioned Markdown
markup and prepares title-image caption data for themes to render.

## Consequences

- Good, because publishers caption content without raw HTML.
- Good, because themes style one consistent caption structure.
- Good, because captions are associated accessibly by default.
- Bad, because the attribute syntax is specific to Cress.
- Bad, because captions do not support Markdown beyond text and links.
