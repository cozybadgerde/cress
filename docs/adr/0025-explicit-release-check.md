# Check for Cress releases explicitly

Status: superseded by [ADR 0028](0028-install-script-updates.md).

Date: 2026-12-11.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

Originally accepted on the date above. The replacement removes release
checks from Cress and uses an install script for installation and updates.

## Context

Maintainers need to find out when a newer Cress release is available. Updating
an executable in place would require platform-specific replacement and
verification logic.

Considered options:

- Explicit online release check without installation.
- Automatic checks during other commands.
- Download and replace the executable.

## Decision

The original decision chose an explicit online release check without
installation. It compared the executable with the latest stable Cress
release on GitHub and reported a link, without downloading artifacts or
changing software. Ordinary version reporting remained offline.

Network access required an explicit command and no terminal. Failure to
obtain or interpret release information was an error; an available update
was not. Generation, preview, and unrelated commands never performed the
check.

This decision does not cover theme release checks or theme provenance.

## Consequences

- Good, because network access does not occur during generation or preview.
- Good, because release verification and installation stay with the user.
- Bad, because users must choose to run the check.
- Bad, because GitHub availability and API limits can prevent a check.
