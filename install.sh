#!/usr/bin/env bash
# Public installer: downloads prebuilt release files. Never builds on the VPS.
set -euo pipefail
REPOSITORY="TANKDEMPS3Y/TANKRELAY"
RELEASE_TAG="${TANK_RELAY_VERSION:-latest}"
WORK=""
VERIFY_ONLY=0
die() { printf 'TANK Relay: error: %s\n' "$*" >&2; exit 1; }
log() { printf 'TANK Relay: %s\n' "$*"; }
cleanup() { [ -z "$WORK" ] || rm -rf -- "$WORK"; }
trap cleanup EXIT

case "${1:-install}" in
  install) [ "$#" -le 1 ] || die 'usage: bash install.sh [install|--verify-only]' ;;
  --verify-only) VERIFY_ONLY=1 ;;
  -h|--help) echo 'Usage: sudo bash install.sh [install]'; echo '       bash install.sh --verify-only'; exit 0 ;;
  *) die 'usage: bash install.sh [install|--verify-only]; use tankrelay uninstall to remove an installation' ;;
esac
[ "$(uname -s)" = Linux ] || die 'Linux is required'
[ -r /etc/os-release ] || die 'cannot identify the operating system'
. /etc/os-release
[ "${ID:-}" = ubuntu ] || die 'Ubuntu Server 22.04, 24.04 or 26.04 is required'
case "${VERSION_ID:-}" in 22.04|24.04|26.04) ;; *) die "unsupported Ubuntu version: ${VERSION_ID:-unknown}" ;; esac
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac
if [ "$VERIFY_ONLY" = 0 ]; then
  [ "$(id -u)" = 0 ] || die 'run this installer as root (sudo bash install.sh)'
  [ -d /run/systemd/system ] || die 'systemd must be running on this server'
fi

# Only small runtime utilities are installed if missing; no compiler/toolchain.
missing=0
for tool in curl tar gzip sha256sum awk grep sed od systemctl systemd-analyze ss install stat find mktemp flock; do
  command -v "$tool" >/dev/null 2>&1 || missing=1
done
if [ "$missing" = 1 ] || [ ! -r /etc/ssl/certs/ca-certificates.crt ]; then
  [ "$VERIFY_ONLY" = 0 ] || die 'install curl ca-certificates tar gzip coreutils gawk grep sed systemd iproute2 findutils util-linux first'
  command -v apt-get >/dev/null 2>&1 || die 'apt-get is needed to install missing runtime utilities'
  log 'Installing missing runtime prerequisites (no Go or compiler).'
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends curl ca-certificates tar gzip coreutils gawk grep sed systemd iproute2 findutils passwd util-linux
fi
download() {
  curl --proto '=https' --proto-redir '=https' --fail --location --silent --show-error \
    --connect-timeout 15 --max-time 300 --retry 2 --output "$2" "$1"
}
WORK="$(mktemp -d)"
if [ "$RELEASE_TAG" = latest ]; then
  download "https://api.github.com/repos/$REPOSITORY/releases/latest" "$WORK/release.json" || die 'could not resolve latest release; retry or set TANK_RELAY_VERSION=v1.0.28'
  RELEASE_TAG="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$WORK/release.json")"
fi
[[ "$RELEASE_TAG" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || die 'invalid release tag'
ROOT="tank-relay-linux-$ARCH"
ARCHIVE="$ROOT.tar.gz"
BASE="https://github.com/$REPOSITORY/releases/download/$RELEASE_TAG"
log "Downloading $RELEASE_TAG for $ARCH (prebuilt; no compilation)."
download "$BASE/$ARCHIVE" "$WORK/$ARCHIVE" || die "missing release asset $ARCHIVE; no build fallback will be attempted"
download "$BASE/SHA256SUMS.txt" "$WORK/SHA256SUMS.txt" || die 'release checksum file is missing'
awk -v file="$ARCHIVE" 'length($1)==64 && $1 !~ /[^0-9a-fA-F]/ && ($2==file || $2=="*"file) {print $1 "  " file; n++} END {if(n!=1) exit 1}' \
  "$WORK/SHA256SUMS.txt" >"$WORK/selected.sha256" || die 'missing or duplicate archive checksum'
(cd "$WORK" && sha256sum --check --status selected.sha256) || die 'archive SHA-256 mismatch; nothing installed'
tar -tzf "$WORK/$ARCHIVE" >"$WORK/entries" || die 'invalid release archive'
tar -tvzf "$WORK/$ARCHIVE" >"$WORK/types" || die 'invalid release archive metadata'
while IFS= read -r entry; do
  case "$entry" in /*|../*|*/../*|*/..) die 'unsafe archive path' ;; esac
  case "$entry" in "$ROOT"|"$ROOT/"*) ;; *) die 'unexpected archive root' ;; esac
done <"$WORK/entries"
while IFS= read -r entry; do
  case "${entry:0:1}" in d|-) ;; *) die 'archive links and special files are not allowed' ;; esac
done <"$WORK/types"
tar -xzf "$WORK/$ARCHIVE" --no-same-owner --no-same-permissions -C "$WORK"
[ -f "$WORK/$ROOT/install.sh" ] || die 'package installer is missing'
(cd "$WORK/$ROOT" && sha256sum --check --quiet SHA256SUMS.txt) || die 'package file checksum mismatch'
if [ "$VERIFY_ONLY" = 1 ]; then
  log 'Release download, archive safety and package checksums verified; nothing installed.'
  exit 0
fi
bash "$WORK/$ROOT/install.sh"
log 'Installation complete. Open the management menu with: sudo tankrelay'
