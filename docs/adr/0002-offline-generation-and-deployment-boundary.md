# Generate sites offline and keep deployment external

Status: accepted.

Date: 2026-10-06.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Users want to build websites locally or through continuous integration and
continuous delivery (CI/CD), then publish them to different hosting targets.
Cress needs a clear responsibility boundary between generating a website
and delivering it to a host.

Supporting the complete workflow raises the question of whether Cress
should also manage uploads, deployment protocols, and hosting integrations.

Considered options:

- Generate local static output with deployment handled externally.
- Combine generation with built-in deployment through upload protocols,
  such as FTP or SCP, and hosting-provider integrations.

## Decision

Chosen option: "Generate local static output with deployment handled
externally", because it keeps Cress focused on generation and avoids owning
a growing deployment compatibility and maintenance surface.

Protocol support and hosting integrations would require ongoing work
beyond generating websites. Specialized deployment tools already address
that responsibility and can be composed with Cress locally or in CI/CD.
Building another deployment manager does not provide enough product value
to justify that scope now.

Generation produces local static files. It does not upload, deploy, or
provision hosting. Themes and other build inputs must already be available
locally; generation does not download them.

This boundary does not prohibit downloading Cress or using network
services to publish Cress releases. It does not select the implementation
language, CPU targets, or release packaging.

## Consequences

- Good, because deployment credentials and provider APIs stay outside Cress.
- Good, because maintenance remains focused on website generation rather
  than a growing set of deployment targets.
- Good, because local and CI builds share the same generation boundary.
- Good, because maintainers can choose specialized deployment tools and
  change hosting targets independently of Cress.
- Bad, because maintainers need another mechanism to deploy sites.
