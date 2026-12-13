# User guide

Cress turns Markdown files into a static website. Generation runs locally
without an internet connection and writes plain HTML and CSS that any host
can serve.
Your site's `cress.toml` explains every setting. The
[content guide](CONTENT.md) explains how to write pages. The
[build and preview document](OUTPUT.md) explains output handling.

## Install Cress

Follow the [installation guide](INSTALL.md), then check that it works:

```sh
cress --version
```

## Update Cress

Run the install command from the [installation guide](INSTALL.md) again. It
installs the latest stable release, reports the old and new versions, and
does nothing if that release is already installed. New releases are listed
on the [releases page](https://github.com/cozybadgerde/cress/releases).

## Enable shell completion

Cress can complete commands and flags without network access. The following
commands enable completion for the current shell:

```bash
source /dev/stdin <<< "$(cress completion bash)"
```

```zsh
autoload -Uz compinit
compinit
source /dev/stdin <<< "$(cress completion zsh)"
```

```fish
cress completion fish | source
```

For persistent Bash or Zsh completion, save the script and add its `source`
line to your shell configuration. For Zsh, put the line after `compinit`.

```sh
mkdir -p "$HOME/.local/share/cress"
cress completion bash > "$HOME/.local/share/cress/completion.bash"
cress completion zsh > "$HOME/.local/share/cress/completion.zsh"
```

Add `source "$HOME/.local/share/cress/completion.bash"` to `~/.bashrc`, or
`source "$HOME/.local/share/cress/completion.zsh"` to `~/.zshrc`.

For Fish, save the script in its completions directory:

```fish
mkdir -p ~/.config/fish/completions
cress completion fish > ~/.config/fish/completions/cress.fish
```

Fish loads that file when needed. Cress does not edit shell configuration.
Regenerate a saved script when you update Cress.

## Read terminal output

Cress writes results to standard output, and warnings and errors to standard
error. Errors start with `error:` and make the command exit with status 1.
Warnings start with `warning:` and don't stop the command.

A failed build lists the errors in every content file, sorted by path, so you
can fix them all before you build again. Cress lists the first 20 errors and
says how many more there are. Problems that affect the whole site, such as an
invalid `cress.toml`, stop the build at the first error.

In a terminal, Cress uses color and marks results with `✓`. When output goes
to a file or another program, it stays plain text. Set `NO_COLOR=1` to get
plain text in the terminal too.

## Create your site

From the folder where you keep projects:

```sh
cress site init my-site
cd my-site
```

This creates sample pages, a `cress.toml` configuration file, placeholder
images, and a `.gitignore`. Cress never writes into a folder that already has
files in it, so your existing work is safe.

The site also includes files for serving a completed build in a container.

Poppy is the default theme. To start with another one, use
`cress site init --theme clover my-site` or
`cress site init --theme anemone my-site`.

### Initialization options

The following options are available to scripts and interactive setup:

| Flag | Purpose | Default |
|---|---|---|
| `--title` | Site title | `Your name` |
| `--theme` | Built-in theme; see [choosing a theme](#choosing-a-theme) | `poppy` |
| `--language` | Site language and theme labels | `en` |
| `--host` | Public origin, such as `https://example.org` | Unset |
| `--path` | Deployment path, such as `/mysite/` | `/` |
| `--interactive`, `-i` | Prompt for options not set by flags | Off |

The flags work without prompting. For example:

```sh
cress site init \
  --title "Example Business" \
  --theme clover \
  --language en \
  --host https://example.org \
  --path / \
  my-site
```

With `--interactive`, Cress prompts for title, theme, language, public host,
and deployment path in that order. It prompts only for options not supplied
as flags. Enter accepts the default. Skipping the host leaves it unset. Choose
a theme by its number or name. Cress checks each answer right away and asks
again if it's invalid. Before creating files, it shows a summary and asks
for confirmation. Answer `n` or press Ctrl-D to cancel without creating
files.

Interactive setup requires terminal input and output. It fails instead of
guessing when either is redirected or unavailable. Built-in themes support
the exact languages `en` and `de`. Other valid languages produce warnings
and use English labels or placeholders where translations are missing.
Invalid titles, themes, languages, hosts, and paths fail before Cress creates
site files.
The language changes theme labels, not the English sample content.

## Write your first page

Open `content/about.md` and replace the example:

```markdown
+++
title = "About us"
+++

## Work with people who care

We help small businesses build a useful presence online.
```

The block between the `+++` lines holds the page's settings. The theme shows
the `title` as the main heading, so start your own headings at level two.
This page appears at `/about/`. Add another `.md` file under `content/` for
each new page.

The sample site includes a content tour at `content/tour.md`. Open it next to
its preview to see examples of images, captions, code, tables, and task lists.

## Make the site yours

Open `cress.toml`. Every setting has a comment explaining what it does.

- Change `[site] title` to your name or your organization's name, and update
  the description.
- Adjust `[navigation]` when you add pages. Use published addresses such as
  `/about/`, not file names.
- Replace the placeholder logo and favicon in `static/images/`, or remove
  their settings from `[brand]`.
- Add optional local WOFF2 fonts under `static/fonts/` and set their roles in
  `[brand.fonts]`. Use variable fonts if you need multiple weights:

  ```toml
  [brand.fonts]
  heading = "static/fonts/signika.woff2"
  body = "static/fonts/poppins.woff2"
  ```

  All bundled themes use these fonts with readable fallbacks. Cress publishes
  them locally; remote font URLs are not supported.
- Prefer `[brand]` settings or documented theme options when they cover the
  change. For other CSS adjustments, list local stylesheets under
  `[styles].custom`:

  ```toml
  [styles]
  custom = [
    "static/css/syntax.css",
    "static/css/overrides.css",
  ]
  ```

  Cress links them in order after theme and brand styles. It publishes the
  files unchanged and adds the configured site path to their URLs. Overrides
  that depend on theme internals may need updating when you change themes.
- Set `[site] host` to your public address, such as `https://example.org`,
  before you publish. Until then, Cress reminds you that it can't create
  canonical URLs, link previews, structured data, feeds, or a sitemap.
- Describe who is behind the site in `[profile]`, such as your address and
  opening hours. Search engines can then show them in their results.
- Add trusted local HTML fragments in `[snippets]` when a site integration
  requires custom markup. Store the files outside `static/`, `themes/`,
  `public/`, and `.cress/`, such as in `snippets/`, and list them in `head` or
  `body_end` order. Cress inserts the fragments as written. They are not
  published as separate files.

  ```toml
  [snippets]
  head = ["snippets/consent.html", "snippets/analytics-head.html"]
  body_end = ["snippets/analytics-footer.html"]
  ```

  Snippets are trusted HTML. Cress does not run them during generation, but a
  visitor's browser may run scripts or contact services when loading the
  generated site.

## Preview your changes

```sh
cress site preview --port 0
```

Open the address Cress prints. Each time you save a file, Cress rebuilds the
site. Refresh the browser to see the change. If something is wrong, the last
working version stays visible and the terminal tells you what to fix. After
the first build, preview prints only new warnings and notes how many earlier
warnings a rebuild resolved.

To see draft pages too, stop preview with Ctrl-C and run:

```sh
cress site preview --drafts --port 0
```

Preview omits configured snippets by default. To include them, run:

```sh
cress site preview --include-snippets --port 0
```

Only include snippets when you want preview visitors' browsers to run them.
Preview never touches your published output.

## Build and publish

Stop preview with Ctrl-C, then build:

```sh
cress site build
```

Cress writes the finished site to `public/`. Before publishing, check your
content, contact details, and navigation, and remove the content tour once
you no longer need it. Fill in the sample legal notice and privacy pages,
or remove them if you don't need them. Then upload the contents of `public/` with your
hosting provider's tools.

Cress manages `public/` and the hidden `.cress/` folder for you. Don't edit
or delete them by hand. Read [keeping your output safe](#keeping-your-output-safe)
to learn why. For hosting and deployment options, see the
[hosting guide](HOSTING.md).

### Run external checks

You can use a script or task runner to check source content, build the site,
check the generated output, and deploy only after the required steps succeed.
For example, save this script as `check-build.sh` in your site folder:

```sh
#!/bin/sh
set -eu

# Add optional source checks here.
cress site build

# Add optional output checks here.
test -s public/index.html

# Add your deployment command here.
printf '%s\n' 'Build checks passed.'
```

Run it from the site folder with `sh check-build.sh`. The example stops when
the build or the output check fails. Add required checks and a deployment
command as separate commands so a failure stops the script before deployment.
The example checks only that the home page exists and is not empty.

For source checks, [markdownlint](https://github.com/DavidAnson/markdownlint)
can check Markdown and [cspell](https://cspell.org/) can check spelling.
Follow each tool's instructions to install and configure it. Neither tool is
a Cress dependency.

Cress does not run site-configured build hooks. External tools run separately
and may access the network or modify files. If a post-build check fails, the
script stops before deployment, but Cress has already replaced local `public/`.
The check does not restore the previous local output.

### Serve a build in a container

The scaffold includes a `Dockerfile`, `nginx.conf`, and `.dockerignore` for
serving a completed build. Install Docker and start its daemon, then run these
commands from the site folder:

```sh
cress site build && docker build --pull -t my-site . &&
docker run --rm -p 127.0.0.1:8080:8080 my-site
```

Open `http://127.0.0.1:8080/` and stop the container with Ctrl-C. The image
uses `nginx/nginx-unprivileged:stable-alpine` to serve HTTP on port 8080 as
a non-root user. It serves directory indexes and the generated `404.html`
with HTTP status 404. It does not contain Cress, your source files, private
`.cress/` state, or the output ownership marker. Keep those local files
unchanged.

After editing the site, stop the old container, repeat the build commands,
and start a new container. `--pull` checks for an updated base image. The
stable tag can change, so builds at different times can use different Nginx
versions. Container builds may need network access; Cress generation does not.

The container serves output at the domain root. If `[site] path` is not `/`,
configure a reverse proxy to strip that prefix before forwarding requests and
to preserve the public prefix in redirects. Configure HTTPS and public
exposure outside the container.

For an existing site, create a separate example site with your installed
Cress version and copy its container files into your site folder:

```sh
cress site init ../cress-container-example
cp -i ../cress-container-example/Dockerfile \
  ../cress-container-example/nginx.conf \
  ../cress-container-example/.dockerignore .
```

Review any existing files before replacing them. If you already have a
`.dockerignore`, merge the rules instead of discarding your existing rules.
The example site is separate from your content and can be removed when no
longer needed. The [hosting guide](HOSTING.md#use-caddy-instead-of-nginx)
also shows how to use Caddy instead.

## Choosing a theme

All three built-in themes work without JavaScript or external resources.
They support every page type and include English and German text.

- **Poppy** uses an off-white background, dark green accents, and a single
  reading column. It suits freelancers.
- **Clover** uses white and slate, dark blue accents, and a solid title
  block. It suits established small businesses.
- **Anemone** uses paper tones, serif headings, and framed photos that tilt
  slightly on wide screens. It suits makers, shops, and cafes.

Switch themes any time by changing `[theme] name` in `cress.toml`. To compare
them, create a separate test site for each. To build your own, see the
[theme developer guide](THEMES.md).

Run `cress theme list` to see built-in themes and local themes in the current
site. The command marks the selected theme and any local theme that overrides
a built-in name. It lists names only; it does not check whether a local
theme can build.

Missing theme labels warn during site initialization, build, and preview.
Cress uses the English label when available, or a visible placeholder
otherwise. Check the warnings and add translations before publishing if the
fallback is unsuitable.

Builds, preview attempts, and theme initialization share a site lock. Theme
initialization fails if another of these operations holds it; retry after
that operation finishes.

### Installing a theme

Cozy Badger maintains more themes in
[cress-themes](https://github.com/cozybadgerde/cress-themes). Its
[releases](https://github.com/cozybadgerde/cress-themes/releases) publish one
ZIP archive per theme and a `checksums.txt` file. Cress does not download
themes. Install one by hand from your site directory. This example installs
Fern:

```bash
curl -fLO https://github.com/cozybadgerde/cress-themes/releases/latest/download/fern.zip
curl -fLO https://github.com/cozybadgerde/cress-themes/releases/latest/download/checksums.txt
grep ' ./fern.zip$' checksums.txt | shasum -a 256 -c
rm -rf themes/fern
mkdir -p themes
unzip -q fern.zip -d themes
rm fern.zip checksums.txt
```

Stop if the checksum check fails. A matching checksum confirms the download
matches the published digest; it does not make the theme safe. Themes are
trusted code, so review any theme before you use it.

`rm -rf themes/fern` removes an older copy so its files don't mix with the
new version. Copy any changes you made to that theme first. If another
publisher's archive has no top-level theme folder, extract it with
`unzip -q theme.zip -d themes/<name>` instead.

Installing a theme doesn't select it. Set `[theme] name` in `cress.toml`,
then run `cress theme list` and `cress site build`. The build reports an
incomplete or incompatible theme. A local theme with a built-in name
replaces that built-in theme.

## Organizing your pages

Most sites need only ordinary pages. Two other page types help:

- A **landing page** greets visitors with a title image and a short
  introduction. The home page is usually one.
- A **list page** collects the pages in its folder, such as journal entries
  or projects, and shows them as linked entries with dates and images.

Set the type in the page settings with `type = "landing"` or
`type = "list"`. The sample site has one of each.

Keep a page's images next to it: `about.md` can use files in
`about.assets/`. Put shared files such as your logo in `static/`.
See [add images](CONTENT.md#add-images) for details.

## Writing good content

Use these practices to make your content easier to read and navigate:

- Use headings in order, and write link text that makes sense on its own.
- Describe every meaningful image with `alt` text. Use `alt = ""` for purely
  decorative images.
- Explain important changes in words, not just with strikethrough.
- Check that text is still easy to read after changing the brand color.

The [accessibility guide](ACCESSIBILITY.md) explains why these matter and
what Cress already takes care of.

Raw HTML in your Markdown is published as written. Only include HTML you
trust, and review anything copied from elsewhere.

## Keeping your output safe

Cress manages `public/` and replaces it completely on each build, including
removing manual additions. Keep everything you want to publish in `content/`
or `static/`.

To protect your other files, Cress refuses to write into a `public/` folder it
didn't create. Builds also happen in a separate staging area first, so a
failed build leaves your previous site untouched. If something goes wrong
halfway, the next build tidies up automatically when it safely can.

If Cress stops with an error about output, don't delete `.cress/` or edit
`public/` to get past it. Read the message and see
[output protection](OUTPUT.md#output-protection).

## Experiment safely

Try new ideas in a separate test site rather than your real one:

```sh
cress site init /tmp/cress-test
```

Never initialize over a real project or keep source files inside `public/`.

## Editor support

Editors that understand JSON Schema can check your settings as you type. The
schemas are in the `schemas/` folder of the Cress source, at the same version
as your `cress` executable:

- `site.schema.json` for `cress.toml`
- `frontmatter.schema.json` for page settings between the `+++` lines
- `theme.schema.json` for a theme's `theme.json`

Keep the three files together. Cress checks more than a schema can, such as
links and theme compatibility, so a build remains the final check.

## Getting help

Use `--help` to see available commands and flags:

```sh
cress --help
cress site preview --help
```

Site commands use the current folder unless you pass another one, as in
`cress site build my-site`.

`cress --help` and `cress version` also link to the project, the
[theme collection](https://github.com/cozybadgerde/cress-themes), and
[issue reporting](https://github.com/cozybadgerde/cress/issues).
