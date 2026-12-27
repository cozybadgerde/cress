# Working on Cress

## Start with the project sources

Before changing code or behavior, read:

- [Developer guide](docs/DEVELOPER.md) for setup, layout, and workflow.
- [Product requirements](docs/PRD.md) for product purpose and scope.
- [Architecture document](docs/ARCHITECTURE.md) for component ownership and
  data flow.
- [Architecture decision records](docs/ARCHITECTURE.md#architecture-decision-records)
  for decision rationale.
- [Open GitHub issues](https://github.com/cozybadgerde/cress/issues) for
  pending work.

Agreed behavior is not necessarily implemented. Check the code before
describing current behavior or making changes.

Use the sources for their intended purpose: product requirements belong in
the PRD, decision rationale in ADRs, and implementation tasks in GitHub
issues. Avoid duplicating those policies in other documents.

## Keep Cress within its boundaries

Cress is an offline static-site generator. Generation uses local inputs and
available themes. Deployment, hosting, and theme downloads stay outside
Cress. Do not add network access or deployment behavior to generation.

Keep component responsibilities clear:

- Content preparation validates input and prepares metadata, routes, URLs,
  draft visibility, navigation, lists, and rendered Markdown.
- The renderer selects templates for prepared page types and renders the
  prepared model. It does not discover, filter, or reorder content.
- Themes present prepared data. They do not define content selection,
  routing, inheritance, or draft visibility.
- Output handling owns staging, collision checks, writer locking, output
  ownership, replacement, recovery, and preview cleanup.

See the [architecture document](docs/ARCHITECTURE.md#responsibilities) for
package responsibilities and the [theme developer guide](docs/THEME-DEVELOPMENT.md)
for the render-model contract.

## Preserve safety and failure behavior

- Never overwrite nonempty output unless Cress can verify its ownership.
  Refuse symlinks, non-directory targets, and ambiguous recovery state.
- Keep generation failures from changing previous successful output. Preserve
  recoverable data and report actionable errors instead of guessing at
  destructive repairs.
- Keep drafts out of normal builds. Preview draft visibility is explicit and
  fixed for each session.
- Keep each preview session's output isolated from deployable output and
  other sessions. Failed rebuilds must not present incomplete output as
  successful.
- Report errors; do not hide failures or add silent fallbacks.

Themes and authored Markdown, including raw HTML, are trusted inputs, not
sandboxed or sanitized content. Preserve the documented trust boundary:
template helpers must not expose filesystem, network, environment, or shell
access. See [ADR 0008](docs/adr/0008-rendering-and-template-trust-boundary.md)
and [ADR 0015](docs/adr/0015-trusted-markdown-and-raw-html.md).

## Follow implementation conventions

- Agree on material user-facing interfaces before implementation. This
  includes CLI commands and flags, configuration and frontmatter fields,
  theme contracts, and user-facing messages. Record decisions in the owning
  document.
- Prefer the Go standard library when it fits. Otherwise use a focused,
  established library. Add dependencies only for a current need and review
  their licenses.
- Add interfaces at real test seams or when a second implementation exists.
  Keep packages, tools, and configuration small.
- Keep code comments to two lines or fewer unless more explanation is needed
  for correctness.
- Use the `context-cozy-badger` skill for company context,
  `convention-go` for Go, `convention-md` for Markdown, and `impeccable` for
  interface design when those skills are available.

## Work on themes and accessibility

Read the [theme developer guide](docs/THEME-DEVELOPMENT.md) before changing built-in
themes or the theme contract. Keep themes independent and compatible with the
documented render model. Do not move content-selection or routing rules into
theme templates.

Follow accessibility best practices in interfaces and themes. Do not present
the work as a legal audit or a claim of WCAG conformance.

## Validate changes

Use the tasks in [`mise.toml`](mise.toml) as the source of truth for
development checks. Run:

```sh
mise run check
mise run build
```

`mise run check` runs formatting, lint, spelling, license, TOML, and Go test
checks without editing files. `mise run build` builds the executable. Use
`mise run check:goreleaser` for release configuration changes. Checks are
read-only; `mise run fmt` applies formatting.

Prefer focused unit tests and add integration tests where filesystem or
process behavior needs coverage. Automated browser and end-to-end tests are
outside the initial scope. See the [developer guide](docs/DEVELOPER.md) for
setup, test sites, and task details.

## Track and publish work

Track implementation work in GitHub issues with `gh`, not in a local work
plan. Work through one task at a time. Keep changes scoped to the issue and
preserve unrelated work in the working tree.

Commits, pushes, tags, and publication require maintainer approval.
