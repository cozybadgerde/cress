# Prepare Markdown heading targets independently of themes

Status: accepted.

Date: 2026-10-30.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Business pages need links to individual services, menu sections, and FAQs.
These targets should work across themes without requiring raw HTML or
coupling content links to a theme's presentation.

Goldmark provides heading attributes and automatic ID generation, but its
default source-order allocation does not give later explicit IDs priority
or reserve IDs used by theme and generated markup.

Considered options:

- Built-in Goldmark ID generation with explicit-ID priority and reservations.
- A custom or third-party Unicode-aware slug generator.
- Only author-supplied raw HTML targets.

## Decision

Chosen option: "Built-in Goldmark ID generation with explicit-ID priority
and reservations", because it adds useful links with a small implementation
and no dependency or configuration growth.

Content preparation owns heading targets. Explicit IDs take priority
regardless of source order; duplicate explicit IDs and reserved names fail.
Use Goldmark's automatic ID rules for remaining headings, including their
non-ASCII limitations.

The reserved `main` and `page-title` IDs preserve existing theme targets.
The `cress-*` namespace protects generated captions and provides a namespace
for additional theme structure. Themes must not introduce IDs that collide
with prepared headings outside those reservations.

Keep authored HTML opaque under
[the content trust policy](0015-trusted-markdown-and-raw-html.md).
Publishers must prevent collisions involving its IDs; Cress does not parse
or rewrite HTML to guarantee complete-document uniqueness.

## Consequences

- Good, because heading links survive a theme change.
- Good, because explicit IDs stay stable and take priority regardless of order.
- Good, because no new dependency, field, or browser interaction is needed.
- Bad, because automatic IDs drop non-ASCII characters and depend on wording.
- Bad, because arbitrary theme and authored HTML IDs still require coordination.
