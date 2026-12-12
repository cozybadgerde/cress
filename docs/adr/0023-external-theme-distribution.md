# Discover and install external themes

Status: accepted.

The installation command is superseded by
[ADR 0027](0027-manual-theme-installation.md). The `theme list` decision
remains unchanged.

Date: 2026-12-11.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context and problem statement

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

## Decision drivers

- Keep generation and preview offline.
- Keep installation simple for non-technical maintainers.
- Fetch remote archives only after an explicit install command. Do not add a
  remote catalogue or automatic updates.
- Require confirmation before installing or replacing a local theme.
- Don't suggest that Cress vouches for code it installs.

## Considered options

- Document the collection and publish one archive per theme.
- Add commands that inventory built-in and local theme names and install a
  ZIP archive from a local path or HTTPS URL.
- Add an install command that downloads a named theme from a Cozy Badger
  index and verifies its checksum.

## Decision outcome

Chosen option: "Add commands that inventory themes and install a ZIP
archive", because maintainers can install complete packages without
extracting and copying files by hand.

`cress theme list [site-directory]` lists built-in theme names and local
theme directory names. It shows the selected theme and identifies local
themes that override built-in names. Listing is an inventory, not package
validation.

`cress theme install <URL-or-path> [site-directory]` accepts a local ZIP
archive path or an HTTPS URL. The archive contains one complete theme
package, optionally inside a single top-level directory. Cress rejects unsafe
entries and validates the package and Cress compatibility before installing.
It replaces the complete theme directory rather than merging files.
Archives are limited to 64 MiB, 4,096 entries, and 64 MiB of expanded
content.

Cress shows the full destination path and requires interactive confirmation
for every installation. If it cannot prompt, it refuses to install. When a
local theme with the same name already exists, installation replaces its
entire directory. Installation does not change the selected theme. A local
theme can override a built-in theme with the same name.
After confirmation, Cress rechecks the site language and refuses publication
if it changed since package validation. The maintainer can retry.

Installation shares the site writer lock with builds, preview attempts, and
theme initialization. It records a replacement before moving the old
directory. Once the new theme and old backup are verified, Cress commits the
replacement before deleting the backup. The next build, preview attempt,
theme initialization, or installation restores the previous theme before
commit, or keeps the committed new theme and removes a verified backup.
Ambiguous evidence is preserved for inspection.

Only the explicit install command may fetch a theme archive. Generation and
preview use local inputs and remain offline. The collection owns its
catalogue and releases; Cress does not query a remote catalogue or update
themes automatically.

The [user guide](../USER.md#choosing-a-theme) documents installation and
reviewing a downloaded archive. Package validation does not make trusted
theme templates safe.

### Consequences

- Good, because Cress has no remote catalogue or automatic update service.
- Good, because the collection can release themes independently of Cress.
- Good, because installation validates package compatibility before use.
- Good, because every installation requires an explicit confirmation.
- Bad, because an explicit install command adds a small network and archive
  handling surface to Cress.
- Bad, because the catalogue lives outside Cress, so maintainers must follow
  a link to find it.

## Confirmation

Confirm that listing does not validate or download themes, installation
rejects unsafe archives and incompatible packages, every installation
requires confirmation, and builds and previews do not access the network.

## More information

See [theme packages](0007-theme-packages-and-integration.md),
[offline generation](0002-offline-generation-and-deployment-boundary.md),
and [the CLI structure](0009-workflow-cli.md).
