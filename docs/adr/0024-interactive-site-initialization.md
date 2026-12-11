# Interactive site initialization

Status: accepted.

Date: 2026-12-11.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context and problem statement

`cress site init` creates a ready-to-build sample site. The existing command
uses a positional target directory and a `--theme` flag. Maintainers using
terminals also need to set the site title, language, public origin, and
deployment path without editing `cress.toml` after initialization.

Scripts, CI, and redirected terminals need a predictable non-interactive
interface. Interactive prompting must not replace the existing invocation or
silently guess when terminal input is unavailable.

## Decision drivers

- Preserve the existing positional directory and non-interactive workflow.
- Offer all initialization choices as scriptable flags.
- Keep prompting optional and skippable.
- Validate every resolved option before creating site files.
- Preserve the sample pages and navigation regardless of setup choices.
- Keep generation and preview offline.

## Considered options

- Add prompts and flags directly to `cress site init`.
- Add a separate interactive setup command.
- Prompt during every initialization.
- Limit initialization to the existing positional directory and theme flag.

## Decision outcome

Chosen option: "Add prompts and flags directly to `cress site init`", because
it keeps one initialization workflow and makes interactive prompting an
optional presentation layer over the existing scaffold.

The complete interface is:

| Flag | Purpose | Default |
|---|---|---|
| `--title` | Site title | `Your name` |
| `--theme` | Built-in theme | `poppy` |
| `--language` | Site language and theme labels | `en` |
| `--host` | Public origin, such as `https://example.org` | Unset |
| `--path` | Deployment path, such as `/mysite/` | `/` |
| `--interactive`, `-i` | Prompt for initialization options | Off |

The existing invocation remains valid:

```sh
cress site init [directory]
cress site init --theme clover my-site
```

The directory remains optional and defaults to the current directory. The
command continues to refuse symlinks, files, and nonempty directories.

With `--interactive`, prompt for options not already supplied by flags. Ask
for them in this order:

1. Site title.
2. Built-in theme.
3. Site language.
4. Public host.
5. Deployment path.

Enter accepts the default. Skipping the host leaves `site.host` unset. Flags
take precedence over prompts, and no prompt runs for an explicitly supplied
option.

If interactive input is unavailable, fail before prompting or creating files.
The interface requires a terminal for standard input and standard output.
Redirected input, piped input, CI, and other non-terminal contexts do not
silently select defaults.

### Validation

Resolve flags and prompt answers into a complete scaffold configuration.
Before creating the target or sample files, validate:

- The title is a nonblank string.
- The theme is Poppy, Clover, or Anemone.
- The language is a valid BCP 47 language tag.
- The host, when set, is an HTTP or HTTPS origin without a path, query,
  fragment, or whitespace.
- The path starts and ends with `/`, contains no repeated slashes, escapes,
  queries, fragments, backslashes, or dot segments.
- The resulting options are valid for the built-in themes and labels.

Report invalid or unavailable interactive input and leave the target
untouched. Keep the target-empty and non-overwriting rules from the existing
scaffold.

### Scaffold behavior

Write the resolved values to the existing `[site]` and `[theme]` sections:

```toml
[site]
title = "Example"
language = "en"
host = "https://example.org"
path = "/mysite/"

[theme]
name = "poppy"
```

When `host` is skipped, omit `site.host` rather than writing an empty value.
When `path` is `/`, write `path = "/"` explicitly. Preserve the sample pages,
content, navigation, images, `.gitignore`, and other scaffold files.
Changing the language changes theme labels, not sample content.

Interactive setup changes initialization only. It does not schedule a build,
change preview draft visibility, download files, or deploy output.

## Consequences

- Good, because maintainers can set the most important site identity options
  during initialization.
- Good, because scripts can avoid prompts by supplying all relevant flags.
- Good, because redirected and automated runs report missing interaction
  instead of surprising maintainers with guessed values.
- Good, because the scaffold remains non-overwriting and stays offline.
- Bad, because this first interface must duplicate and share validation
  with the configuration parser instead of relying on prompt hints alone.
- Bad, because interactive setup requires terminal input, so terminals used
  for automation must pass flags explicitly.

Implementation remains outside the 1.2.0 milestone unless the milestone
decision changes. This ADR records the interface and scaffold contract for
that implementation.

## Confirmation

When implementation starts, verify flag-only initialization, interactive
initialization, skipped defaults, mixed flags and prompts, unavailable
terminal input, invalid values, nonempty targets, and preservation of the
existing sample scaffold.
