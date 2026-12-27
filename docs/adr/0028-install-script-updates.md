# Install and update Cress with a script

Status: accepted.

Date: 2026-12-18.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

This decision supersedes [ADR 0025](0025-explicit-release-check.md).

## Context

`cress version --check` reports a newer release but leaves the user with the
manual download, verification, and installation steps. It was the only
network code in the executable and needed its own HTTP client, release
parsing, and version comparison. Users need one short command to install
Cress and the same command to update it.

Considered options:

- Keep `cress version --check` and the manual installation steps.
- Add a self-update command to the executable.
- Provide a POSIX install script that also updates.

## Decision

Provide a POSIX install script and remove release checks from the executable.
The script installs or updates from the latest stable release or an explicit
tag for the current platform. It verifies the archive checksum and allows
the installation directory to be chosen. When Cosign is installed, it
verifies the checksum signature first. Otherwise it reports that the signature
check was skipped.

Updating means running the script again. It reports the installed and new
versions and does nothing when the version is already installed.
`cress --version` and `cress version` stay offline. Manual installation remains
available for users who do not want to run the script.

## Consequences

- Good, because the executable makes no network requests.
- Good, because installing and updating use the same command.
- Good, because the script uses the release asset layout established by
  [ADR 0012](0012-release-artifacts.md).
- Bad, because users who don't run the script learn about releases from the
  releases page instead of from Cress.
- Bad, because signature verification is skipped when Cosign isn't
  installed. The checksum still protects against corrupt downloads, but not
  against a tampered release.
- Bad, because the script depends on the release asset names and the GitHub
  API and must change with them.
