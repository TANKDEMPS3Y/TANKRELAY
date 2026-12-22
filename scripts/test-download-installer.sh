#!/usr/bin/env bash
# Offline download-path tests. Never installs anything or contacts GitHub.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
mkdir -p "$WORK/mock" "$WORK/release"
export TANK_TEST_RELEASE="$WORK/release" TANK_TEST_ARCH=x86_64
cat >"$WORK/mock/curl" <<'EOF'
#!/usr/bin/env bash
set -eu
output=''
while [ "$#" -gt 0 ]; do
  case "$1" in --output) output="$2"; shift 2 ;; *) url="$1"; shift ;; esac
done
case "$url" in
  https://api.github.com/repos/TANKDEMPS3Y/TANKRELAY/releases/latest)
    printf '{"tag_name":"v1.0.26"}\n' >"$output" ;;
  https://github.com/TANKDEMPS3Y/TANKRELAY/releases/download/v1.0.26/*)
    cp "$TANK_TEST_RELEASE/${url##*/}" "$output" ;;
  *) echo "Unexpected download URL: $url" >&2; exit 1 ;;
esac
EOF
cat >"$WORK/mock/uname" <<'EOF'
#!/usr/bin/env bash
case "$1" in -s) echo Linux ;; -m) echo "$TANK_TEST_ARCH" ;; *) exit 1 ;; esac
EOF
chmod +x "$WORK/mock/"*
export PATH="$WORK/mock:$PATH"
make_fixture() {
  local arch="$1" root="tank-relay-linux-$1"
  mkdir -p "$WORK/payload/$root"
  printf '#!/bin/sh\nexit 99\n' >"$WORK/payload/$root/install.sh"
  (cd "$WORK/payload/$root" && sha256sum install.sh >SHA256SUMS.txt)
  tar -czf "$WORK/release/$root.tar.gz" -C "$WORK/payload" "$root"
  (cd "$WORK/release" && sha256sum "$root.tar.gz" >SHA256SUMS.txt)
}
expect_fail() {
  if bash "$ROOT/install.sh" --verify-only >"$WORK/result" 2>&1; then
    echo "FAIL: accepted $1" >&2; exit 1
  fi
  grep -q "$2" "$WORK/result"
}
make_fixture amd64
bash "$ROOT/install.sh" --verify-only >"$WORK/result"
grep -q 'nothing installed' "$WORK/result"
TANK_RELAY_VERSION=v1.0.26 bash "$ROOT/install.sh" --verify-only >"$WORK/result"
export TANK_TEST_ARCH=aarch64
make_fixture arm64
bash "$ROOT/install.sh" --verify-only >"$WORK/result"
export TANK_TEST_ARCH=riscv64
expect_fail 'unsupported architecture' 'unsupported architecture'
export TANK_TEST_ARCH=x86_64
make_fixture amd64
printf 'broken' >>"$WORK/release/tank-relay-linux-amd64.tar.gz"
expect_fail 'tampered archive' 'SHA-256 mismatch'
make_fixture amd64
: >"$WORK/release/SHA256SUMS.txt"
expect_fail 'missing checksum' 'missing or duplicate'
make_fixture amd64
cat "$WORK/release/SHA256SUMS.txt" >>"$WORK/duplicate"
cat "$WORK/duplicate" >>"$WORK/release/SHA256SUMS.txt"
expect_fail 'duplicate checksum' 'missing or duplicate'
make_fixture amd64
ln -s /etc/passwd "$WORK/payload/tank-relay-linux-amd64/link"
tar -czf "$WORK/release/tank-relay-linux-amd64.tar.gz" -C "$WORK/payload" tank-relay-linux-amd64
(cd "$WORK/release" && sha256sum tank-relay-linux-amd64.tar.gz >SHA256SUMS.txt)
expect_fail 'archive symlink' 'links and special files'
rm "$WORK/payload/tank-relay-linux-amd64/link"
printf 'tampered' >>"$WORK/payload/tank-relay-linux-amd64/install.sh"
tar -czf "$WORK/release/tank-relay-linux-amd64.tar.gz" -C "$WORK/payload" tank-relay-linux-amd64
(cd "$WORK/release" && sha256sum tank-relay-linux-amd64.tar.gz >SHA256SUMS.txt)
expect_fail 'bad inner checksum' 'package file checksum mismatch'
rm "$WORK/release/tank-relay-linux-amd64.tar.gz"
expect_fail 'missing release asset' 'no build fallback'
echo 'PASS: AMD64/ARM64, latest/pinned downloads, no install during verification, unsupported architecture, corruption, missing/duplicate checksums, symlink rejection, inner checksums, missing asset without build fallback'
