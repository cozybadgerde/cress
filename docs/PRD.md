# Product requirements document

## Purpose

Cress is an open-source static-site generator for small-business websites.
It turns locally maintained content and a theme into static files that can
be published on an ordinary web host.

Many businesses need a useful website without a content-management system
or a complex web-development pipeline. Cress focuses on that need: a
maintainer can create and update a site with ordinary text files, preview
changes locally, and publish the finished files with their preferred
hosting tools.

## People

The primary user is a technical maintainer, such as a Cozy Badger team member
or an open-source enthusiast. The maintainer sets up the site, chooses and
customizes a theme, checks content, and publishes completed builds.

The business owner may write content in Markdown and pass it to the
maintainer without learning templates or web development. The finished
site serves visitors looking for clear, accessible information. Theme
authors can create alternative presentations for maintainers to use.

Cress also suits personal and open-source project sites, but when needs
conflict, small businesses and solopreneurs guide product decisions.

## Product principles

- Keep creating and maintaining a site understandable and predictable.
- Favor explicit choices and actionable errors over hidden conventions.
- Separate content from presentation so sites can change themes.
- Work offline with local site content and available themes.
- Protect existing work and make failed operations visible.
- Support accessible, responsive pages without requiring browser scripts.
- Keep documented behavior stable across compatible releases.

## What a site can contain

Cress supports business information such as services, menus, opening
hours, contact details, and occasional articles. Authors write Markdown,
organize it to suit the business, and can include images, captions, links,
tables, and code. Drafts allow work to remain unpublished until it is ready.

Sites can have ordinary pages, landing pages, and lists of related content.
Maintainers choose navigation and site identity, including branding and
language. Cress provides built-in themes for different kinds of businesses
and supports locally supplied themes and customization.

Maintainers can publish a manually managed notice across a site. They can
forward the old addresses of moved pages without configuring a server
([ADR 0029](adr/0029-page-aliases.md)).

Published sites include the information needed for search engines, shared
links, and feed readers. Generated files can be served at a domain root or
under a path on a static host.

## Maintainer workflow

A maintainer starts with a sample site, edits its content and settings, and
previews changes locally. Drafts appear in preview only when explicitly
requested and stay out of normal builds. A build creates a complete set of
static files ready for publication.

Cress reports invalid input and build failures rather than presenting
incomplete output as successful. It protects previous successful output
and refuses to overwrite unrelated files. Preview is intended for a trusted
single-user machine, not as a public hosting service.

Maintainers can run Cress locally or in automated build workflows. They
choose how to check, deploy, and host the finished site; those activities
remain outside Cress. Theme downloads and Cress installation are also
separate from site generation.

## Trust and accessibility

Publishers control the content and themes used to build their sites.
Markdown can contain trusted HTML, including active browser content, so
publishers must review material from other sources. Cress does not
sanitize that content or execute it during generation.

Cress and its built-in themes follow accessibility best practices for
generated markup and presentation. Publishers remain responsible for their
content, image descriptions, custom styles, and third-party themes.

## Distribution

Cress is distributed as open-source software under the BSD 3-Clause license.
It provides release artifacts for supported Linux and macOS systems, with
instructions for installation and verification. Generated sites are not
dependent on the operating system used to build them.
