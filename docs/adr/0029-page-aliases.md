# Redirect moved pages with aliases

Status: accepted.

Date: 2027-01-01.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Renaming or moving a page changes its address and breaks bookmarks and links
from other sites. Publishers often use static hosting where they cannot, or
do not know how to, configure server redirects.

Considered options:

- Document how to configure permanent redirects at the hosting provider.
- Let pages declare old addresses and generate redirect pages.
- Generate redirect rules for particular hosts.

## Decision

Pages declare their former addresses in an `aliases` frontmatter list. Cress
generates an HTML page at each address with an immediate meta refresh, a
fallback link, and a canonical link when the public origin is known. Aliases
follow draft visibility and output collision rules and stay out of the
sitemap. Cress does not generate host-specific redirect rules.

## Consequences

- Good, because redirects work on any static host and in preview.
- Good, because old addresses are kept with the page they belong to.
- Bad, because the host answers with status 200 instead of 301 or 308.
- Bad, because a site that already used an `aliases` field for something else
  can now fail to build.
