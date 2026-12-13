# Installation guide

Install the `cress` executable on your computer, check it, and keep it up to
date.

## Before you install

Cress ships for Apple Silicon macOS (`darwin_arm64`), Linux ARM64
(`linux_arm64`), and Linux Intel/AMD 64-bit (`linux_amd64`). Windows, Intel
macOS, and 32-bit ARM are not supported targets. On other platforms, follow
[local source setup](DEVELOPER.md#local-setup) and
[build the executable](DEVELOPER.md#building). The source build writes
`bin/cress`. Add that directory to your `PATH` or use the executable's full
path in place of `cress` in the guides.

You need a terminal with `curl` and `tar`. The executable embeds its themes
and needs no Go toolchain or separate runtime theme files.

## Install with the script

Run:

```sh
curl -sSfL https://raw.githubusercontent.com/cozybadgerde/cress/trunk/scripts/install.sh | sh
```

The script downloads the latest stable release for your platform, checks it
against the release's `checksums.txt`, and installs `cress` into
`$HOME/.local/bin`. If [Cosign](https://docs.sigstore.dev/cosign/system_config/installation/)
is installed, the script first verifies the release signature. Otherwise it
reports that it skipped the signature check. Install Cosign to verify that
the release comes from the Cress release workflow.

Pass options after `sh -s --`. Use `-b` for another directory and `-t` for a
specific release tag:

```sh
curl -sSfL https://raw.githubusercontent.com/cozybadgerde/cress/trunk/scripts/install.sh | sh -s -- -b /usr/local/bin -t v1.1.0
```

The `CRESS_BINDIR` and `CRESS_VERSION` environment variables set the same
options. Add the install directory to your shell's `PATH` if the script
reports that it is missing, then check the installation:

```sh
cress --version
```

## Install manually

Use these steps if you'd rather not run the script.

### Select an archive

Download from <https://github.com/cozybadgerde/cress/releases>.
Download the archive for your platform, its `.licenses.csv`, `checksums.txt`,
and `checksums.txt.sigstore.json` from the same release.

### Verify before extracting

Install Cosign using
<https://docs.sigstore.dev/cosign/system_config/installation/>.
Use a shell in the download directory. Enter the exact release tag,
including its leading `v`, at the prompt:

```sh
printf 'Release tag: '
IFS= read -r tag
cosign verify-blob \
  --certificate-identity "https://github.com/cozybadgerde/cress/.github/workflows/release.yml@refs/tags/$tag" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --bundle checksums.txt.sigstore.json checksums.txt
```

Enter the tag of the release you downloaded. Keep the identity and issuer
exactly as shown: a signature from anyone else doesn't count.

Only after signature verification succeeds, check the archive and report
digests. With GNU coreutils:

```sh
sha256sum --check --ignore-missing checksums.txt
```

Confirm both downloaded filenames appear with `OK`. On macOS, the bundled
Perl utility can verify the manifest instead:

```sh
shasum -a 256 --check checksums.txt
```

This command also reports the files you didn't download as missing. Look
for `OK` next to both of yours. Stop if the signature, identity, or any
digest doesn't match.

### Extract and install

Extract only the verified archive. Enter its exact filename at the prompt:

```sh
printf 'Verified archive filename: '
IFS= read -r archive
tar -xzf "$archive"
mkdir -p "$HOME/.local/bin"
install -m 755 cress "$HOME/.local/bin/cress"
```

Add `$HOME/.local/bin` to your shell's `PATH` if needed. Keep `LICENSE`,
`THIRD-PARTY-NOTICES.txt`, and this guide when redistributing the archive.

```sh
cress --version
```

Cress isn't notarized by Apple, so macOS may warn about it. Don't turn off
system-wide protections to install it.

## Update Cress

If you installed with the script, run the same command again. It installs
the latest stable release, reports the old and new versions, and does
nothing if that release is already installed. If you installed manually,
repeat the manual steps with the newer release.

New releases are listed on the
[releases page](https://github.com/cozybadgerde/cress/releases). After an
update, regenerate any saved
[shell completion](USER.md#enable-shell-completion) script.

## Next steps

- [User guide](USER.md#create-your-site): create your first site.
- [Shell completion](USER.md#enable-shell-completion): complete commands and
  flags in your shell.
