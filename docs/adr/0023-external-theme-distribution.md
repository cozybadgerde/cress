# Discover and install external themes

Status: accepted; installation command superseded by
[ADR 0027](0027-manual-theme-installation.md). The theme-list decision remains
accepted.

Date: 2026-12-11.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Cozy Badger maintains themes outside the executable in
[cress-themes](https://github.com/cozybadgerde/cress-themes). Maintainers
need to see which themes are available and install one into a site's
`themes/` folder.

Installing a theme by hand means downloading, extracting, and copying a
folder. This can leave incomplete packages, merge updates with old files, or
install a theme that is incompatible with the current Cress version.

[ADR 0007](0007-theme-packages-and-integration.md) defines complete local
packages and local-over-built-in resolution. [ADR 0008](0008-rendering-and-template-trust-boundary.md)
treats theme templates as trusted code.

Considered options:

- Document the collection and publish one archive per theme.
- Add commands that inventory built-in and local theme names and install a
  ZIP archive from a local path or HTTPS URL.
- Add an install command that downloads a named theme from a Cozy Badger
  index and verifies its checksum.

## Decision

Chosen option: "Add commands that inventory themes and install a ZIP
archive", because maintainers can install complete packages without
extracting and copying files by hand.

Provide an offline inventory of built-in and local theme names, showing the
selected theme and local overrides. Listing does not validate packages.

The original installation decision accepted local ZIP archives and HTTPS
URLs. It required package and compatibility validation, explicit interactive
confirmation, complete replacement rather than merging, and recoverable
installation coordinated with other site writers. Installation did not
change the selected theme. This part was later superseded by ADR 0027.

Only the explicit install command may fetch a theme archive. Generation and
preview use local inputs and remain offline. The collection owns its
catalogue and releases; Cress does not query a remote catalogue or update
themes automatically.

Package validation does not make trusted theme templates safe.

## Consequences

- Good, because Cress has no remote catalogue or automatic update service.
- Good, because the collection can release themes independently of Cress.
- Good, because installation validates package compatibility before use.
- Good, because every installation requires an explicit confirmation.
- Bad, because an explicit install command adds a small network and archive
  handling surface to Cress.
- Bad, because the catalogue lives outside Cress, so maintainers must follow
  a link to find it.
