# Highlight code at build time with theme-owned colors

Status: accepted.

Date: 2026-10-20.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Business sites sometimes show code, such as configuration or embed
snippets. Highlighting helps readers, but Cress sites ship no JavaScript,
and colors must fit each theme and its contrast.

Considered options:

- Highlight at build time with Chroma and CSS classes.
- Highlight at build time with Chroma and inline styles.
- Leave highlighting to a client-side script.

## Decision

Chosen option: "Highlight at build time with Chroma and CSS classes",
because it needs no JavaScript and leaves colors to the theme.

[Chroma](https://github.com/alecthomas/chroma) highlights a fenced code
block only when its info string names a known language or alias exactly.
Other blocks stay plain and escaped. Highlighting is configurable; themes
respect the setting while retaining ordinary code-block styling.

## Consequences

- Good, because pages stay static and work without JavaScript.
- Good, because each theme controls highlight colors and contrast.
- Good, because wrong guesses cannot mislabel code.
- Bad, because themes must style the highlight classes.
- Bad, because unlabeled code blocks stay plain.
