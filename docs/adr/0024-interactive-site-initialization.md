# Interactive site initialization

Status: accepted.

Date: 2026-12-11.

Decision-maker: Daniel Schier, Product Owner of Cozy Badger.

## Context

`cress site init` creates a ready-to-build sample site. The existing command
uses a positional target directory and a `--theme` flag. Maintainers using
terminals also need to set the site title, language, public origin, and
deployment path without editing `cress.toml` after initialization.

Scripts, CI, and redirected terminals need a predictable non-interactive
interface. Interactive prompting must not replace the existing invocation or
silently guess when terminal input is unavailable.

Considered options:

- Add prompts and flags directly to `cress site init`.
- Add a separate interactive setup command.
- Prompt during every initialization.
- Limit initialization to the existing positional directory and theme flag.

## Decision

Chosen option: "Add prompts and flags directly to `cress site init`", because
it keeps one initialization workflow and makes interactive prompting an
optional presentation layer over the existing scaffold.

Expose site title, built-in theme, language, public origin, and deployment
path as scriptable options. Keep the existing optional target directory
and non-interactive defaults.

Interactive setup is explicit and prompts only for choices not supplied
as flags. Accepting defaults must remain possible, including leaving the
public origin unset. Flags take precedence over prompts.

If interactive input is unavailable, fail before prompting or creating files.
The interface requires a terminal for standard input and standard output.
Redirected input or output and other non-terminal contexts do not silently
select defaults.

Validate the resolved configuration before creating site files. Invalid
or unavailable input must not modify the target. Continue refusing symlinks,
files, and nonempty directories.

Preserve the existing sample content and navigation. The selected language
changes theme labels, not the sample content.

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
