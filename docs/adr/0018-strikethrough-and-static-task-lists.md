# Use built-in Markdown extensions for strikethrough and static task lists

Status: accepted.

Date: 2026-10-30.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

Authors need familiar syntax for deleted text and checklists without raw
HTML. Goldmark already provides both features, but its task-list renderer
does not associate each checkbox with the item's text.

Considered options:

- Enable individual extensions and label the native task-list checkboxes.
- Enable the whole GFM bundle, including bare-URL linkification.
- Render custom checkbox controls or interactive task lists.

## Decision

Chosen option: "Enable individual extensions and label the native task-list
checkboxes", because it meets the authoring need without unrelated parsing
changes or interactive behavior.

Enable Goldmark's strikethrough and task-list extensions individually.
Preserve its semantic `<del>` output and native disabled checkboxes.
Associate each checkbox with its item's first paragraph without including
nested lists or later paragraphs. Themes preserve the native controls and
their labels. Raw HTML remains publisher-controlled under
[the content trust policy](0015-trusted-markdown-and-raw-html.md).

## Consequences

- Good, because authors get familiar syntax without another dependency.
- Good, because native checkboxes expose completion state and their labels.
- Good, because links remain ordinary links without task-state persistence.
- Bad, because disabled checkbox presentation varies between browsers.
- Bad, because strikethrough announcement and checkbox reading behavior
  still require the documented human accessibility assessment.
