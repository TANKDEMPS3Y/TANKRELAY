#!/usr/bin/env bash
# Verify release archive checksums, manifests, package contents, and ELF targets.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
RELEASE_DIR="${TANK_RELAY_RELEASE_DIR:-$ROOT/dist/release}"
VERSION="$(sed -n 's/^version:[[:space:]]*\([0-9][^+[:space:]]*\).*/\1/p' "$ROOT/app/pubspec.yaml" | head -n 1)"
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT

(
  cd "$RELEASE_DIR"
  sha256sum --check SHA256SUMS.txt
  sha256sum tank-relay-linux-amd64.tar.gz tank-relay-linux-arm64.tar.gz >"$WORK/servers.sha256"
  grep -Fxf "$WORK/servers.sha256" SHA256SUMS.txt | cmp - "$WORK/servers.sha256"
  if [ "${TANK_RELAY_INCLUDE_LOGIN:-0}" = 1 ]; then
    sha256sum --check --quiet "$ROOT/packaging/linux/login-1.0.26.sha256"
    grep -Fxf "$ROOT/packaging/linux/login-1.0.26.sha256" SHA256SUMS.txt | cmp - "$ROOT/packaging/linux/login-1.0.26.sha256"
  fi
)

smoke_test() {
  local data="$WORK/test-$arch" assigned
  local -a runner=("$@")
  test "$("${runner[@]}" "$root/bin/arman-vpn-core" -version)" = "$VERSION"
  mkdir -p "$data/accounts/fixture"
  printf '%s\n' '{"id":"fixture","email":"fixture@example.invalid","status":"ready"}' >"$data/accounts/fixture/account.json"
  local -a manager=("${runner[@]}" "$root/bin/tank-relay" -data-dir "$data" -country-accounts)
  "${manager[@]}" enable -country DE -account-ids fixture
  if "${manager[@]}" enable -country US -account-ids fixture 2>"$data/error"; then
    echo "FAIL: $arch manager allowed a shared account" >&2
    exit 1
  fi
  grep -q 'belongs to DE' "$data/error"
  assigned="$("${manager[@]}" assigned -country DE)"
  test "${assigned%%$'\t'*}" = fixture
  grep -Fxq DE "$data/enabled-countries"
  printf 'PASS: %s Core version, manager persistence and exclusivity (%s)\n' "$arch" "${runner[*]:-native}"
}

for arch in amd64 arm64; do
  package="tank-relay-linux-$arch"
  archive="$RELEASE_DIR/$package.tar.gz"
  test -s "$archive"
  tar -tzf "$archive" | awk -v root="$package" 'NR == 1 {if ($0 != root "/") exit 1} END {if (NR == 0) exit 1}'
  tar -xzf "$archive" -C "$WORK"
  root="$WORK/$package"
  (
    cd "$root"
    sha256sum --check --quiet SHA256SUMS.txt
  )
  grep -Eq '"release_version"[[:space:]]*:[[:space:]]*"'"$VERSION"'"' "$root/package-manifest.json"
  grep -Eq '"architecture"[[:space:]]*:[[:space:]]*"'"$arch"'"' "$root/package-manifest.json"
  grep -q 'Ubuntu 22.04, 24.04, or 26.04' "$root/package-manifest.json"
  cmp "$ROOT/scripts/tankrelay" "$root/scripts/tankrelay"
  if [ "$arch:$(uname -m)" = amd64:x86_64 ] || [ "$arch:$(uname -m)" = arm64:aarch64 ]; then
    smoke_test
  elif [ "$arch" = arm64 ] && [ -n "${TANK_RELAY_QEMU_ARM64:-}" ]; then
    smoke_test "$TANK_RELAY_QEMU_ARM64"
  fi
  for required in install.sh uninstall.sh installer/install-runtime.sh scripts/tankrelay \
    systemd/tank-relay-proxy.service share/countries-and-ports.tsv package-manifest.json \
    bin/tank-relay bin/arman-vpn-core; do
    test -f "$root/$required"
  done
  for binary in tank-relay arman-vpn-core; do
    path="$root/bin/$binary"
    test -x "$path"
    file "$path"
    case "$arch" in
      amd64) readelf -h "$path" | grep -q 'Machine:.*Advanced Micro Devices X86-64' ;;
      arm64) readelf -h "$path" | grep -q 'Machine:.*AArch64' ;;
    esac
    if readelf -l "$path" | grep -q 'Requesting program interpreter'; then
      echo "FAIL: $path has a dynamic ELF interpreter" >&2
      exit 1
    fi
  done
  printf '%s bytes  %s\n' "$(wc -c <"$archive" | tr -d '[:space:]')" "$(basename "$archive")"
done

echo 'PASS: release checksums, internal package checksums, version/architecture manifests, required contents, ELF machine IDs, and no dynamic ELF interpreter'
