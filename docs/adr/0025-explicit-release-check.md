# Check for Cress releases explicitly

Status: accepted.

This decision is superseded by
[ADR 0028](0028-install-script-updates.md). Cress no longer checks for
releases; the install script installs and updates it.

Date: 2026-12-11.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context and problem statement

Maintainers need to find out when a newer Cress release is available. Updating
an executable in place would require platform-specific replacement and
verification logic.

## Decision drivers

- Keep generation and preview offline.
- Make network access an explicit choice.
- Let maintainers verify and install releases using the existing workflow.

## Considered options

- Explicit online release check without installation.
- Automatic checks during other commands.
- Download and replace the executable.

## Decision outcome

Use an explicit online check without installation. `cress version --check`
queries published Cress releases on GitHub and reports the highest stable
semantic version and its release link. It compares that version with the
running executable when the latter has a valid full semantic version.
Prereleases may be compared, but are not selected as the latest stable
release. Build metadata does not affect precedence. A development version
that cannot be compared is identified instead of being called current.

`cress --version` and `cress version` remain offline. The check needs no
terminal, does not download artifacts, and does not change software. Failure
to obtain or interpret release information is an error. An available update
is not an error. Generation, preview, and unrelated commands never perform
this check.

Theme release checks and theme provenance are separate future decisions.

## Consequences

- Good, because network access does not occur during generation or preview.
- Good, because release verification and installation stay with the user.
- Bad, because users must choose to run the check.
- Bad, because GitHub availability and API limits can prevent a check.

## Confirmation

Test offline version reporting, stable release selection across pages,
development and prerelease versions, errors, and the absence of installation
behavior.
