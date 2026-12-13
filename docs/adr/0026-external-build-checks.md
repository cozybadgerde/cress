# Keep build checks external

Status: accepted.

Date: 2026-12-11.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context and problem statement

Site maintainers may want to check source content or generated files before
deployment. Different sites need different checks and deployment tools.
Running site-configured commands inside Cress would make those tools part of
the generation workflow.

## Decision drivers

- Keep generation offline and focused on producing static files.
- Let maintainers choose checks and deployment tools for each site.
- Make the order and failure behavior of external commands explicit.
- Avoid executing site-configured commands as part of generation.

## Considered options

- Run checks and deployment externally around a Cress build.
- Add site-configured commands that Cress runs before or after a build.
- Implement content and output checking tools in Cress.

## Decision outcome

Run checks and deployment externally. Maintainers can use a script or task
runner to check sources, run `cress site build`, check the output, and deploy
only after required steps succeed. Cress does not execute site-configured build
hooks or provide these external tools.

Cress completes and publishes its local output before an external post-build
check runs. A failed post-build check can stop deployment, but it does not
roll back `public/`. External tools run with their own permissions and can
modify files or use the network independently of Cress.

## Consequences

- Good, because checks and deployment can change without changes to Cress.
- Good, because generation does not execute site-configured commands.
- Bad, because maintainers must install and configure their chosen tools.
- Bad, because a post-build failure leaves the new local output in place.

## Confirmation

Document a copyable workflow that stops before deployment on a failed build or
required check. Explain the local output behavior after a post-build failure.

## More information

See [offline generation and deployment](0002-offline-generation-and-deployment-boundary.md),
[output ownership and recovery](0010-staged-output-and-ownership.md), and
the [hosting guide](../HOSTING.md#check-before-deploying).
