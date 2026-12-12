#!/bin/sh
# Install or update the Cress executable from a GitHub release.
#
#   curl -sSfL https://raw.githubusercontent.com/cozybadgerde/cress/trunk/scripts/install.sh | sh
#
# Options (or environment variables):
#   -b DIR   install directory (CRESS_BINDIR, default ~/.local/bin)
#   -t TAG   release tag, e.g. v1.1.0 (CRESS_VERSION, default latest stable)
#
# The script always verifies the SHA-256 checksum. When cosign is installed,
# it also verifies the release signature. See docs/INSTALL.md.

set -eu

repo=cozybadgerde/cress
base="https://github.com/${repo}"
api="https://api.github.com/repos/${repo}"
issuer="https://token.actions.githubusercontent.com"

bindir="${CRESS_BINDIR:-${HOME}/.local/bin}"
tag="${CRESS_VERSION:-}"

log() { printf 'cress-install: %s\n' "$*" >&2; }
die() {
	log "error: $*"
	exit 1
}

usage() {
	cat >&2 <<EOF
Install or update Cress.

usage: install.sh [-b DIR] [-t TAG]
  -b DIR   install directory (default ${bindir}; env CRESS_BINDIR)
  -t TAG   release tag to install (default latest stable; env CRESS_VERSION)
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
	-b)
		[ $# -ge 2 ] || die "-b needs a directory"
		bindir="$2"
		shift 2
		;;
	-t)
		[ $# -ge 2 ] || die "-t needs a release tag"
		tag="$2"
		shift 2
		;;
	-h | --help)
		usage
		exit 0
		;;
	*) die "unknown argument: $1 (try -h)" ;;
	esac
done

if command -v curl >/dev/null 2>&1; then
	fetch() { curl -sSfL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -qO "$2" "$1"; }
else
	die "need curl or wget"
fi
command -v tar >/dev/null 2>&1 || die "need tar"
if command -v sha256sum >/dev/null 2>&1; then
	digest() { sha256sum "$1" | awk '{print $1}'; }
elif command -v shasum >/dev/null 2>&1; then
	digest() { shasum -a 256 "$1" | awk '{print $1}'; }
else
	die "need sha256sum or shasum"
fi

os=$(uname -s)
arch=$(uname -m)
# A shell running under Rosetta reports x86_64 on Apple silicon.
if [ "$os" = Darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
	arch=arm64
fi
case "${os}/${arch}" in
Darwin/arm64) platform=darwin_arm64 ;;
Linux/x86_64 | Linux/amd64) platform=linux_amd64 ;;
Linux/aarch64 | Linux/arm64) platform=linux_arm64 ;;
*) die "no release for ${os} ${arch}; Cress ships for Apple silicon macOS and 64-bit Linux. See ${base}/blob/trunk/docs/INSTALL.md to build from source" ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

if [ -z "$tag" ]; then
	fetch "${api}/releases/latest" "${tmp}/latest.json" || die "could not look up the latest release; pass -t TAG"
	tag=$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "${tmp}/latest.json" | head -n 1)
fi
case "$tag" in
v[0-9]*.[0-9]*.[0-9]*) ;;
*) die "invalid release tag: ${tag:-none}" ;;
esac
version=${tag#v}

installed=""
if [ -x "${bindir}/cress" ]; then
	installed=$("${bindir}/cress" --version 2>/dev/null | awk '{print $3}') || installed=""
fi
if [ "$installed" = "$version" ]; then
	log "cress ${version} is already installed in ${bindir}"
	exit 0
fi

archive="cress_${version}_${platform}.tar.gz"
download="${base}/releases/download/${tag}"
log "downloading ${archive}"
fetch "${download}/${archive}" "${tmp}/${archive}" || die "download failed: ${download}/${archive}"
fetch "${download}/checksums.txt" "${tmp}/checksums.txt" || die "download failed: ${download}/checksums.txt"

if command -v cosign >/dev/null 2>&1; then
	fetch "${download}/checksums.txt.sigstore.json" "${tmp}/checksums.txt.sigstore.json" ||
		die "download failed: ${download}/checksums.txt.sigstore.json"
	cosign verify-blob \
		--certificate-identity "${base}/.github/workflows/release.yml@refs/tags/${tag}" \
		--certificate-oidc-issuer "$issuer" \
		--bundle "${tmp}/checksums.txt.sigstore.json" "${tmp}/checksums.txt" >/dev/null 2>&1 ||
		die "release signature verification failed"
	log "verified release signature"
else
	log "cosign not found; skipped the signature check (install cosign to enable it)"
fi

want=$(awk -v name="$archive" '$2 == name {print $1}' "${tmp}/checksums.txt")
[ -n "$want" ] || die "no checksum for ${archive}"
[ "$(digest "${tmp}/${archive}")" = "$want" ] || die "checksum mismatch for ${archive}"
log "verified checksum"

tar -xzf "${tmp}/${archive}" -C "$tmp" cress || die "could not extract cress from ${archive}"

mkdir -p "$bindir" || die "cannot create ${bindir}"
[ -w "$bindir" ] || die "cannot write to ${bindir}; choose another directory with -b"
# Replace by rename so a running cress keeps working during an update.
{ cp "${tmp}/cress" "${bindir}/.cress.new" &&
	chmod 0755 "${bindir}/.cress.new" &&
	mv -f "${bindir}/.cress.new" "${bindir}/cress"; } ||
	die "could not install to ${bindir}"

if [ -n "$installed" ]; then
	log "updated cress ${installed} to ${version} in ${bindir}"
else
	log "installed cress ${version} in ${bindir}"
fi
case ":${PATH}:" in
*":${bindir}:"*)
	found=$(command -v cress || true)
	if [ "$found" != "${bindir}/cress" ]; then
		log "note: ${found} comes first on your PATH"
	fi
	;;
*) log "note: add ${bindir} to your PATH" ;;
esac
