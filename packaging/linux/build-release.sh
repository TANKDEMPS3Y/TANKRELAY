#!/usr/bin/env bash
set -euo pipefail

HERE="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd -- "$HERE/../.." && pwd)"
CORE_DIR="$ROOT/core"
RELEASE_DIR="${TANK_RELAY_RELEASE_DIR:-$ROOT/dist/release}"
GO_BIN="${GO_BIN:-$(command -v go || true)}"
VERSION="${TANK_RELAY_VERSION:-$(sed -n 's/^version:[[:space:]]*\([0-9][^+[:space:]]*\).*/\1/p' "$ROOT/app/pubspec.yaml" | head -n 1)}"
SOURCE_ID="${TANK_RELAY_SOURCE_COMMIT:-$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || true)}"
SOURCE_ID="${SOURCE_ID:-unknown}"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
SOURCE_EPOCH="${TANK_RELAY_SOURCE_EPOCH:-$(git -C "$ROOT" log -1 --format=%ct 2>/dev/null || date -u +%s)}"
SOURCE_DIRTY="${TANK_RELAY_SOURCE_DIRTY:-false}"
TEMP_ROOT=""

die() { printf 'TANK Relay release builder: error: %s\n' "$*" >&2; exit 1; }
log() { printf 'TANK Relay release builder: %s\n' "$*"; }
cleanup() { [ -z "$TEMP_ROOT" ] || rm -rf -- "$TEMP_ROOT"; }
trap cleanup EXIT

[ -n "$GO_BIN" ] && [ -x "$GO_BIN" ] || die "Go is required; set GO_BIN=/path/to/go"
[ -n "$VERSION" ] || die "could not read a release version from app/pubspec.yaml"
command -v python3 >/dev/null 2>&1 || die "python3 is required to write the build manifest"
command -v tar >/dev/null 2>&1 || die "tar is required"
command -v gzip >/dev/null 2>&1 || die "gzip is required"
command -v sha256sum >/dev/null 2>&1 || die "sha256sum is required"
mkdir -p "$RELEASE_DIR"
TEMP_ROOT="$(mktemp -d "$RELEASE_DIR/.tank-relay-release.XXXXXX")"

if [ -n "$(git -C "$ROOT" status --porcelain --untracked-files=all 2>/dev/null || true)" ]; then SOURCE_DIRTY=true; fi
GO_VERSION="$("$GO_BIN" version)"

make_license_inventory() {
  local target="$1" module_file="$2" module path version license_file safe found license_index
  local -a licenses
  mkdir -p "$target/THIRD-PARTY-LICENSES"
  printf 'Third-party Go module licenses bundled with this package.\n\n' >"$target/THIRD-PARTY-LICENSES/README.txt"
  printf 'Module versions are listed in MODULES.txt. License files are preserved from the module source cache.\n' >>"$target/THIRD-PARTY-LICENSES/README.txt"
  : >"$target/THIRD-PARTY-LICENSES/MODULES.txt"
  while IFS='|' read -r module path; do
    [ -n "$module" ] && [ -n "$path" ] || continue
    [ "$module" = github.com/armanlife/arman-vpn-client/core ] && continue
    version="$(cd "$CORE_DIR" && "$GO_BIN" list -mod=readonly -m -f '{{.Version}}' "$module")"
    printf '%s@%s\n' "$module" "$version" >>"$target/THIRD-PARTY-LICENSES/MODULES.txt"
    safe="$(printf '%s' "$module" | tr '/:@' '___' | tr -c '[:alnum:]_.!-' '_')"
    mapfile -t licenses < <(find "$path" -maxdepth 2 -type f \
      \( -iname 'license' -o -iname 'license.*' -o -iname 'copying' -o -iname 'copying.*' \
         -o -iname 'notice' -o -iname 'notice.*' -o -iname 'copyright' -o -iname 'copyright.*' \
         -o -iname 'patents' \) -print 2>/dev/null | sort)
    if [ "${#licenses[@]}" -eq 0 ]; then
      printf '%s: no license text file found in the Go module source cache\n' "$module@$version" >>"$target/THIRD-PARTY-LICENSES/README.txt"
      continue
    fi
    mkdir -p "$target/THIRD-PARTY-LICENSES/$safe"
    found=false
    license_index=0
    for license_file in "${licenses[@]}"; do
      license_index=$((license_index + 1))
      cp "$license_file" "$target/THIRD-PARTY-LICENSES/$safe/$license_index-$(basename "$license_file")"
      found=true
    done
    [ "$found" = true ] || true
  done <"$module_file"
  sort -u -o "$target/THIRD-PARTY-LICENSES/MODULES.txt" "$target/THIRD-PARTY-LICENSES/MODULES.txt"
}

build_one() {
  local arch="$1" package_name="$2"
  local package_root="$TEMP_ROOT/$package_name" deps_file="$TEMP_ROOT/$package_name.modules"
  local output_archive="$RELEASE_DIR/$package_name.tar.gz" modules_file="$TEMP_ROOT/$package_name.module-versions"
  local package_version="$VERSION" manager_source core_source

  log "building $arch Linux manager and Core with $GO_VERSION"
  mkdir -p "$package_root/bin" "$package_root/config" "$package_root/docs" "$package_root/installer" "$package_root/migrations" "$package_root/scripts" "$package_root/share" "$package_root/systemd"
  manager_source="$TEMP_ROOT/tank-relay-$arch"
  core_source="$TEMP_ROOT/arman-vpn-core-$arch"
  (
    cd "$CORE_DIR"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" "$GO_BIN" build -mod=readonly -trimpath -buildvcs=false \
      -ldflags "-s -w -buildid= -X github.com/armanlife/arman-vpn-client/core/internal/version.Current=$package_version" \
      -o "$manager_source" ./cmd/arman-proxy-manager
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" "$GO_BIN" build -mod=readonly -trimpath -buildvcs=false \
      -ldflags "-s -w -buildid= -X github.com/armanlife/arman-vpn-client/core/internal/version.Current=$package_version" \
      -o "$core_source" ./cmd/arman-vpn-core
  )
  install -m 0755 "$manager_source" "$package_root/bin/tank-relay"
  install -m 0755 "$core_source" "$package_root/bin/arman-vpn-core"

  install -m 0755 "$HERE/install.sh" "$package_root/install.sh"
  install -m 0755 "$HERE/uninstall.sh" "$package_root/uninstall.sh"
  install -m 0755 "$HERE/installer/install-runtime.sh" "$package_root/installer/install-runtime.sh"
  install -m 0755 "$HERE/migrations/migrate-legacy-manager.sh" "$package_root/migrations/migrate-legacy-manager.sh"
  install -m 0755 "$ROOT/scripts/tankrelay" "$package_root/scripts/tankrelay"
  install -m 0644 "$HERE/tank-relay-proxy.service" "$package_root/systemd/tank-relay-proxy.service"
  install -m 0644 "$HERE/share/countries-and-ports.tsv" "$package_root/share/countries-and-ports.tsv"
  install -m 0644 "$HERE/README.md" "$package_root/README.md"
  install -m 0644 "$HERE/docs/INSTALLATION.md" "$package_root/INSTALLATION.md"
  install -m 0644 "$HERE/docs/ACCOUNTS.md" "$package_root/ACCOUNTS.md"
  install -m 0644 "$HERE/docs/SECURITY.md" "$package_root/SECURITY.md"
  install -m 0644 "$ROOT/COUNTRIES-AND-PORTS.md" "$package_root/COUNTRIES-AND-PORTS.md"
  install -m 0644 "$ROOT/LICENSE" "$package_root/LICENSE"

  (
    cd "$CORE_DIR"
    "$GO_BIN" run -mod=readonly ./cmd/tankrelay-package-config
  ) >"$package_root/config/config.json.template"

  : >"$deps_file"
  for command_path in ./cmd/arman-proxy-manager ./cmd/arman-vpn-core; do
    (cd "$CORE_DIR" && "$GO_BIN" list -mod=readonly -deps -f '{{if .Module}}{{.Module.Path}}|{{.Module.Dir}}{{end}}' "$command_path") >>"$deps_file"
  done
  sort -u -o "$deps_file" "$deps_file"
  make_license_inventory "$package_root" "$deps_file"

  (
    cd "$CORE_DIR"
    "$GO_BIN" list -mod=readonly -m -f '{{if .Version}}{{.Path}}@{{.Version}}{{else}}{{.Path}} (main module){{end}}' all
  ) >"$modules_file"

  PACKAGE_VERSION="$package_version" BUILD_TIME="$BUILD_TIME" SOURCE_ID="$SOURCE_ID" \
    SOURCE_DIRTY="$SOURCE_DIRTY" GO_VERSION="$GO_VERSION" TARGET_ARCH="$arch" \
    MODULES_FILE="$modules_file" python3 - "$package_root/package-manifest.json" <<'PY'
import json
import os
import platform
import sys

manifest = {
    "product": "TANK Relay",
    "release_version": os.environ["PACKAGE_VERSION"],
    "target": {"os": "linux", "architecture": os.environ["TARGET_ARCH"]},
    "built_at_utc": os.environ["BUILD_TIME"],
    "source_commit": os.environ["SOURCE_ID"],
    "source_tree_dirty": os.environ["SOURCE_DIRTY"] == "true",
    "build_host": platform.platform(),
    "go_toolchain": os.environ["GO_VERSION"],
    "cgo_enabled": False,
    "service": {
        "unit": "tank-relay-proxy.service",
        "account": "root",
        "country_listeners_enabled_by_default": False,
        "temporary_account_portal_enabled_by_default": False,
    },
    "installer_os_gate": "Ubuntu 22.04, 24.04, or 26.04",
    "runtime_requirements": ["systemd", "ca-certificates", "passwd", "util-linux", "coreutils", "gawk", "grep", "iproute2", "tar"],
    "validation_host": "Ubuntu 24.04.5 LTS under WSL2 AMD64",
    "native_ubuntu_server_tested": False,
    "native_arm64_runtime_tested": False,
    "go_modules": [line.strip() for line in open(os.environ["MODULES_FILE"], encoding="utf-8") if line.strip()],
}
with open(sys.argv[1], "w", encoding="utf-8") as output:
    json.dump(manifest, output, indent=2, sort_keys=True)
    output.write("\n")
PY

  (
    cd "$package_root"
    find . -type f ! -name SHA256SUMS.txt -print0 | sort -z | xargs -0 sha256sum >SHA256SUMS.txt
  )
  tar --sort=name --mtime="@$SOURCE_EPOCH" --owner=0 --group=0 --numeric-owner -cf - \
    -C "$TEMP_ROOT" "$package_name" | gzip -n -9 >"$output_archive"
  log "created $output_archive"
}

build_one amd64 tank-relay-linux-amd64
build_one arm64 tank-relay-linux-arm64

assets=(tank-relay-linux-amd64.tar.gz tank-relay-linux-arm64.tar.gz)
if [ "${TANK_RELAY_INCLUDE_LOGIN:-0}" = 1 ]; then
  # These clients use the same account-transfer-v1 protocol as the new server.
  # Keep the original builds and version labels, and verify the actual copies.
  for client in TANK-Relay-Login-Windows-x64.zip TANK-Relay-Login-Android-1.0.26.apk; do
    # The portable ZIP has no version in its filename. Prefer the published
    # copy over a development build and verify both apps against v1.0.26.
    input="$ROOT/dist/$client"
    if [ -f "$ROOT/dist/release-upload/$client" ]; then
      input="$ROOT/dist/release-upload/$client"
    fi
    install -m 0644 "$input" "$TEMP_ROOT/$client"
    assets+=("$client")
  done
  (cd "$TEMP_ROOT" && sha256sum --check "$HERE/login-1.0.26.sha256")
  mv "$TEMP_ROOT"/TANK-Relay-Login-* "$RELEASE_DIR/"
fi
(
  cd "$RELEASE_DIR"
  sha256sum "${assets[@]}" >SHA256SUMS.txt
)

log "release archives and SHA256SUMS.txt are in $RELEASE_DIR"
