# Install external themes by hand

Status: accepted.

Date: 2026-12-12.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

Supersedes the installation command in
[ADR 0023](0023-external-theme-distribution.md).

## Context

[ADR 0023](0023-external-theme-distribution.md) added
`cress theme install`, which downloaded or read a ZIP archive, validated it,
and replaced a local theme after confirmation. Before release, the command
needed about 1,150 lines of production code and 1,850 lines of tests. Most
of that code made replacement recoverable after interruption. Every build,
preview attempt, and theme initialization ran that recovery. It also added a
second network path to Cress.

Standard tools cover the same workflow: download an archive, verify its
checksum, remove the old folder, and extract the new one.

Considered options:

- Keep `cress theme install` with transactional replacement and recovery.
- Remove the command and document a download, verify, and extract workflow.
- Remove the command and add a read-only `cress theme check` command.

## Decision

Chosen option: "Remove the command and document the workflow", because the
documented workflow uses common tools and removes the recovery code that
every build ran.

Cress does not download, extract, or replace themes. Maintainers use standard
tools to download, verify, and extract complete packages. Builds validate
the selected theme as before. Theme listing remains an offline inventory.

The command was never released, so sites need no migration.

This record predates [ADR 0028](0028-install-script-updates.md), which later
removed the remaining release-check network path.

## Consequences

- Good, because only the explicit release check accesses the network.
- Good, because builds no longer check for interrupted theme replacements.
- Good, because the theme package no longer needs platform-specific rename
  calls.
- Bad, because maintainers run several commands instead of one.
- Bad, because an interrupted manual replacement can leave a partial theme
  folder. The next build reports it, and extracting again repairs it.
- Bad, because Cress no longer checks a theme before it is placed in
  `themes/`; the build checks it instead.
