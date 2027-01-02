# Hosting a Cress site

Cress builds static files; it does not deploy them. This guide shows ways to
publish a completed build using containers, a virtual machine (VM), GitHub
Pages, or a shared host. The commands and server settings below are examples:
adapt the domain, paths, accounts, and permissions to your host.

## Before you publish

You need a site that builds without errors, as described in the
[user guide](USER.md#build-and-publish), and access to the host you publish
to. Finish branding and content first; the
[customization guide](CUSTOMIZE.md) covers colors, fonts, and snippets.

## Prepare the build

Set `[site] host` in `cress.toml` to the public origin, such as
`https://example.com`. Set `[site] path` to `/` for a domain-root site or
the public prefix, such as `/mysite/`, for a site below that path. Cress
places the output directly in `public/` even for a non-root path. Your host
must map the prefix to those files.

Run `cress site build` and stop if it fails. Add any
[checks](#check-before-deploying) before deployment. A failed post-build
check does not restore the previous local `public/`.

Publish the contents of `public/`, not the containing folder. Never publish
the private `.cress/` directory, source files, or
`public/.cress-output.json`, the local ownership marker. Keep both local
ownership records unchanged. Include any other hidden files your site needs,
such as files under `.well-known/`, if your host supports them.

Check the home page, a nested page, and an asset after deployment. Request a
missing page and confirm the generated `404.html` is shown with HTTP status
404. Also check HTTPS, redirects, and any configured path prefix. Do not use
`cress site preview` as a production server.

### Redirect moved pages

Renaming or moving a page changes its address, so bookmarks and links from
other sites stop working. List the old addresses in the page's settings to
forward them. If you rename `content/team.md` to `content/about-us.md`, add
`aliases` to the renamed page:

```toml
+++
title = "About us"
aliases = ["/team/"]
+++
```

Write each address as it appeared after your domain, starting and ending with
`/`. Leave out the `[site] path` prefix. Use the readable form, such as
`/über-uns/`, not `%C3%BC`. Addresses ending in `.html` file names are not
supported.

Cress writes a small page at each old address that forwards visitors to the
current one. The build stops when an old address is already used by a page,
a file, or another alias. Try it in the sample site, where `content/tour.md`
forwards `/style-guide/`.

The redirect works on any static host without configuration. The host answers
with status 200, and the browser then follows an immediate meta refresh.
Search engines such as Google treat this as a permanent redirect, but other
tools may not. If your host supports permanent redirects (status 301 or 308),
prefer them and configure them at the host. Remove the matching alias so only
one of them applies.

### Control crawler access

Cress generates `robots.txt` with permission for all crawlers by default.
When `[site] host` is set, it also advertises the generated sitemap. To ask
specific crawlers not to crawl the site, list their product tokens:

```toml
[robots]
blocked_user_agents = ["GPTBot", "Google-Extended"]
```

Names may contain ASCII letters, hyphens, and underscores. Use `["*"]` alone
to request a block for all crawlers. An empty or omitted list allows all
crawlers. The disallow rule covers the configured `[site] path`.

Crawler rules are requests, not access controls. Some crawlers ignore them,
and blocked URLs may still appear in search results. A crawler must be able
to access a page to see a `noindex` directive; blocking it in `robots.txt`
can prevent that directive from working. Protect private staging sites with
host-level access controls instead.

Crawlers look for `robots.txt` at the host root, such as
`https://example.com/robots.txt`. If the site is deployed under `/mysite/`,
the generated file is normally served at `/mysite/robots.txt` and will not
be found there. Configure the host-root file separately, combining rules
with any other sites on the same host. Verify the public host-root file
after deployment.

### Check before deploying

A script or task runner can check source content, build the site, check the
generated output, and deploy only after the required steps succeed. For
example, save this script as `check-build.sh` in your site folder:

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

## Containers

The scaffold includes a `Dockerfile`, `nginx.conf`, and `.dockerignore` for
serving a completed build. Install Docker and start its daemon, then run these
commands from the site folder:

```sh
cress site build && docker build --pull -t my-site . &&
docker run --rm -p 127.0.0.1:8080:8080 my-site
```

Open `http://127.0.0.1:8080/` and stop the container with Ctrl-C. The image
uses `docker.io/nginx/nginx-unprivileged:stable-alpine` to serve HTTP on port
8080 as a non-root user. It serves directory indexes and the generated
`404.html` with HTTP status 404. It does not contain Cress, your source files,
private `.cress/` state, or the output ownership marker. Keep those local
files unchanged.

The scaffolded Nginx configuration sends `X-Content-Type-Options: nosniff`
and `Referrer-Policy: strict-origin-when-cross-origin` on all responses,
including errors. It also suppresses the Nginx version in response headers
and built-in error pages, but still identifies the server as `nginx`.
Keep the base image updated; hiding its version does not fix vulnerabilities.

`Cache-Control: no-cache` lets browsers and shared caches store responses,
but requires revalidation before reuse. Unchanged files can return
`304 Not Modified` without sending their contents again. This adds requests
but avoids long cache lifetimes for Cress's stable asset filenames. Do not
use long-lived or `immutable` caching unless asset URLs change with their
contents.

Keep these headers at server level. Adding any `add_header` directive to a
location normally replaces inherited headers, so preserve all three when
customizing locations. Configure HSTS at the public HTTPS endpoint. Tailor
Content Security Policy and frame-embedding restrictions to your site's
scripts, resources, and intended embedding rather than applying a generic
policy that could break them.

After editing the site, stop the old container, repeat the build commands,
and start a new container. Container builds may need network access; Cress
generation does not. Configure HTTPS and public exposure outside the
container.

### Add the container files to an existing site

Sites created with an older Cress version may lack the container files.
Create a separate example site with your installed Cress version and copy
its container files into your site folder:

```sh
cress site init ../cress-container-example
cp -i ../cress-container-example/Dockerfile \
  ../cress-container-example/nginx.conf \
  ../cress-container-example/.dockerignore .
```

Review any existing files before replacing them. If you already have a
`.dockerignore`, merge the rules instead of discarding your existing rules.
The example site is separate from your content and can be removed when no
longer needed.

### Use Caddy instead of Nginx

To serve the site directly with Caddy, replace the scaffolded `Dockerfile`
with:

```dockerfile
FROM caddy:2-alpine

COPY Caddyfile /etc/caddy/Caddyfile
COPY public/ /srv/site/
```

Create `Caddyfile` in the site folder:

```text
:8080 {
    root * /srv/site
    error /.cress-output.json 404
    file_server

    handle_errors 404 {
        rewrite * /404.html
        file_server
    }
}
```

Add `!Caddyfile` on a new line at the end of `.dockerignore` so Docker can
read the configuration. Keep the other rules: they exclude source files,
private state, and the output marker from the build context. Caddy does not
use `nginx.conf`; keep it if you want to switch back. Stop the old container,
then run the build and run commands above. Caddy serves the site
at `http://127.0.0.1:8080/`, including directory indexes and the generated
404 page. Unlike the scaffolded Nginx image, the standard Caddy image runs
as root by default.

To use Caddy's automatic HTTPS directly, replace `:8080` in the Caddyfile with
your public domain and set `[site] host` to its HTTPS origin. Point DNS to the
host, make TCP ports 80 and 443 reachable, and let Caddy contact its
certificate authority. Stop the old container, then rebuild and run it with
persistent Caddy data:

```sh
cress site build && docker build --pull -t my-site . &&
docker run --rm -p 80:80 -p 443:443 \
  -v caddy_data:/data -v caddy_config:/config my-site
```

Caddy stores certificates and private keys in `/data`. Back up that volume
securely and retain it across container replacements. See
[automatic HTTPS](https://caddyserver.com/docs/automatic-https) and the
[Caddy image documentation](https://hub.docker.com/_/caddy) for requirements
and persistent storage.

For either image, rebuild after each successful Cress build and replace the
running container. Keep a tagged previous image for rollback; replacement may
briefly interrupt requests. Base image tags can change, so use `--pull` for
updates or pin a digest when reproducibility matters. Both examples serve a
domain-root site. A non-root `[site] path` requires additional server or
proxy configuration to map the prefix and preserve it in redirects. For
reverse-proxy setups, see the
[Caddy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy) and
[Nginx](https://docs.nginx.com/nginx/admin-guide/web-server/reverse-proxy/)
documentation.

## Web server on a VM

Apache HTTP Server, Nginx, and Caddy can serve Cress's static output.
Configure your server's document root, directory indexes, HTTPS, and 404
handling to match your site and hosting environment. See the documentation
for [Apache](https://httpd.apache.org/docs/2.4/),
[Nginx](https://nginx.org/en/docs/), and
[Caddy](https://caddyserver.com/docs/).

## GitHub Pages

Enable GitHub Pages for the repository and choose **GitHub Actions** as the
publishing source. Repository visibility and plan requirements depend on
GitHub; see its [Pages documentation](https://docs.github.com/en/pages/getting-started-with-github-pages/what-is-github-pages).

For `https://OWNER.github.io/`, set `[site] host` to
`https://OWNER.github.io` and `[site] path` to `/`. For a project site at
`https://OWNER.github.io/REPOSITORY/`, use the same host and set the path
to `/REPOSITORY/`. Use the actual public origin and path for a custom domain.
GitHub documents [custom domains and HTTPS](https://docs.github.com/en/pages/configuring-a-custom-domain-for-your-github-pages-site).

The following workflow builds the site from the repository root and deploys
only after the build succeeds. Save it as `.github/workflows/pages.yml`.
Replace `main` if your publishing branch has another name. The example builds
Cress from its versioned Go source; choose a Cress version that supports your
site and update the Go version as required by that release.

```yaml
name: Publish site

on:
  workflow_dispatch:
  push:
    branches: [main]

permissions:
  contents: read
  pages: write
  id-token: write

concurrency:
  group: pages
  cancel-in-progress: false

jobs:
  deploy:
    runs-on: ubuntu-latest
    environment:
      name: github-pages
      url: ${{ steps.deployment.outputs.page_url }}
    steps:
      - uses: actions/checkout@v6
      - uses: actions/setup-go@v6
        with:
          go-version: "1.27.5"
          cache: false
      - name: Install Cress from source
        run: go install github.com/cozybadgerde/cress/cmd/cress@v1.1.0
      - name: Build site
        run: '"$(go env GOPATH)/bin/cress" site build'
      - uses: actions/upload-pages-artifact@v4
        with:
          path: public/
      - uses: actions/deploy-pages@v4
        id: deployment
```

The upload action's v4 archive excludes hidden files, including the ownership
marker. If your site needs hidden output such as `.well-known/`, use a custom
artifact workflow that includes the required files while excluding the
marker. See [GitHub's custom workflow instructions](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)
and the [artifact requirements](https://github.com/actions/upload-pages-artifact/tree/v4#artifact-validation).
Installing Go and Cress in the workflow uses the network; generation remains
offline.

GitHub Pages serves directory indexes and supports a
[custom 404 page](https://docs.github.com/en/pages/getting-started-with-github-pages/creating-a-custom-404-page-for-your-github-pages-site).
Check both for your site after deployment. Each successful deployment replaces
the Pages site; rebuild and redeploy a previous known-good source revision to
roll back. Preserve any external inputs needed to reproduce that revision.

## Shared hosting with SFTP

Get the provider's SFTP host, account, host key, document-root path, and
HTTPS setup instructions. Verify the host key before uploading. Set the
public origin and path in `cress.toml` to match the provider's domain or
subdirectory, then build and check the site locally.

Use an SFTP client to upload the contents of `public/` into a new, empty
release directory. Include needed hidden files but exclude the ownership
marker. Do not upload `.cress/` or the authoring sources. Upload outside the
active document root where the provider allows it, then use its supported
release or document-root switch after checking the complete upload.

Keep the previous release or a verified backup for rollback. Remove old
releases only after checking that they belong to this site and are no longer
needed. Avoid overwriting a live directory file by file: visitors can see a
mixture of releases, removed pages can remain accessible, and an interrupted
upload can leave an incomplete site. If the provider cannot switch complete
releases, ask about its backup, maintenance, stale-file cleanup, and restore
procedure before publishing.

Configure directory indexes, HTTPS, and `404.html` through the provider's
controls or its documented server configuration. Confirm the missing-page
response has status 404, not 200. Provider support for subdirectories,
custom domains, and atomic switches varies; check its documentation.

Public certificate issuance, GitHub Pages deployment, remote SFTP,
and provider-specific release switches must be verified on your own host.

## Next steps

- [Build and preview document](OUTPUT.md#output-protection): how Cress
  protects `public/` and what to do after an output error.
- [User guide](USER.md): keep writing and rebuild before each deployment.
