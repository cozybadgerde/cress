# Use a free-form content tree and directory-index routes

Status: accepted.

Date: 2026-10-15.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Small-business sites organize content around services, menus, information,
and occasional articles. Requiring separate pages and articles trees would
impose categories that do not describe every site's needs.

Clean public routes must work on static hosts without custom extensionless
file rewrites. Content assets also need an understandable ownership model.

Considered options:

- Require separate pages and articles trees.
- Use a free-form content tree with directory-index output.
- Generate sibling HTML files and depend on host URL rewriting.

## Decision

Chosen option: "Use a free-form content tree with directory-index output",
because it supports varied business sites while keeping portable routes.

Content organization guides routes without prescribing business categories.
Section index pages own their section's root route; other pages have
their own routes. A section index does not imply a landing-page type.
Explicit page metadata selects content behavior independently of folder
names.

List pages use logical direct children of their containing section, not a
filesystem-depth scan. Equivalent source layouts for a page must not change
its membership. List and landing types are not restricted to section index
files.

Keep page-owned assets identifiable and separate from content sections.
Publish them with their owning pages, preserving relative organization.
Shared static assets are copied without transformation and without
exposing a source-only directory prefix.

Resolve source-relative Markdown links and images to their published
destinations.
Generated links must work at both a domain root and a configured prefix.
[The URL policy](0014-public-origin-and-deployment-path.md) owns public
identity, deployment paths, and site-root reference semantics.

Reject duplicate destinations and file/directory conflicts across pages,
generated metadata, page assets, shared static files, and public theme
assets. Diagnostics identify the competing sources; precedence and build
order must not silently resolve collisions.

## Consequences

- Good, because business-relevant directories remain ordinary content.
- Good, because directory indexes avoid provider-specific rewrite rules.
- Good, because asset ownership is distinct from content organization.
- Good, because list membership follows page hierarchy rather than file
  layout.
- Bad, because sources can claim the same destination and need collision
  diagnostics.
