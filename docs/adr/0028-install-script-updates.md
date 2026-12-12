# Install and update Cress with a script

Status: accepted.

This decision supersedes [ADR 0025](0025-explicit-release-check.md).

Date: 2026-12-18.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context and problem statement

`cress version --check` reports a newer release but leaves the user with the
manual download, verification, and installation steps. It was the only
network code in the executable and needed its own HTTP client, release
parsing, and version comparison. Users need one short command to install
Cress and the same command to update it.

## Decision drivers

- Keep the executable free of network access.
- Let users install and update with a single command.
- Keep checksum and signature verification in the documented flow.
- Keep the maintenance surface small.

## Considered options

- Keep `cress version --check` and the manual installation steps.
- Add a self-update command to the executable.
- Provide a POSIX install script that also updates.

## Decision outcome

Provide `scripts/install.sh` and remove `cress version --check`. The script
downloads the latest stable release, or a given tag, for the current
platform. It verifies the archive against `checksums.txt` and installs the
executable into `~/.local/bin` unless another directory is given. When
Cosign is installed, the script verifies the checksum signature first.
Otherwise it reports that the signature check was skipped.

Updating means running the script again. It reports the installed and new
versions and does nothing when the version is already installed.
`cress --version` and `cress version` stay offline. The manual steps in the
installation guide remain for users who don't want to pipe a script into a
shell.

## Consequences

- Good, because the executable makes no network requests.
- Good, because installing and updating use the same command.
- Good, because the script follows the release asset layout from
  [ADR 0012](0012-release-artifacts.md), which already exists.
- Bad, because users who don't run the script learn about releases from the
  releases page instead of from Cress.
- Bad, because signature verification is skipped when Cosign isn't
  installed. The checksum still protects against corrupt downloads, but not
  against a tampered release.
- Bad, because the script depends on the release asset names and the GitHub
  API and must change with them.

## Confirmation

Confirm that the CLI has no `--check` flag and no network code. Run the
script for a fresh install, a repeated install, an update from an older
version, a pinned tag, and without Cosign.
