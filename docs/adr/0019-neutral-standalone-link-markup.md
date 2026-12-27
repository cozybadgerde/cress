# Expose standalone links as structure, not presentation

Status: accepted.

Date: 2026-10-30.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Poppy and Clover style the link-only paragraph after a landing page's
introduction as a primary action. CSS cannot distinguish that paragraph
from one containing a link with surrounding text: `:only-child` counts
elements, not text nodes.

Fixing this must preserve the boundary between prepared content and theme
presentation without introducing a generator-owned button convention.

Considered options:

- Add a neutral structural class to standalone-link paragraphs.
- Mark primary actions in content preparation.
- Require theme-specific HTML or browser JavaScript.

## Decision

Chosen option: "Add a neutral structural class to standalone-link
paragraphs", because content preparation can reliably identify structure
while each theme retains control over presentation.

Expose standalone-link paragraphs through a neutral structural class,
regardless of page type, position, or theme. Content preparation identifies
the structure; each theme chooses whether and how to style it.

Poppy and Clover consume the class only in their existing landing-page
position. Other themes may use it differently or ignore it entirely.
Do not add primary-action metadata, change link semantics, inject styles,
or interpret authored HTML.

## Consequences

- Good, because themes can distinguish standalone links without interpreting
  surrounding text in CSS or JavaScript.
- Good, because content preparation does not designate a primary action.
- Bad, because themes must consume the structural hook to use it.
