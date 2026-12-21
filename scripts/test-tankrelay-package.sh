#!/usr/bin/env bash
# Staged package lifecycle and OS-gate checks. No host installation is changed.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
ARCHIVE="${TANK_RELAY_PACKAGE_ARCHIVE:-$ROOT/dist/release/tank-relay-linux-amd64.tar.gz}"
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
[ -f "$ARCHIVE" ] || { echo "Missing release archive: $ARCHIVE" >&2; exit 1; }
tar -xzf "$ARCHIVE" -C "$WORK"
PACKAGE="$WORK/tank-relay-linux-amd64"

cat >"$WORK/systemctl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$TANK_TEST_LOG"
if [ "${TANK_TEST_FAIL_STOP:-0}" = 1 ] && [ "${1:-} ${2:-}" = 'disable --now' ] && [ "${3:-}" = 'tank-relay-proxy.service' ]; then
  exit 1
fi
if [ "${TANK_TEST_FAIL_LEGACY_STOP:-0}" = 1 ] && [ "${1:-} ${2:-}" = 'disable --now' ] && [ "${3:-}" = 'tank-relay.service' ]; then
  exit 1
fi
case "${1:-}" in
  is-active|is-enabled) exit 0 ;;
  show) echo 1234 ;;
  *) exit 0 ;;
esac
EOF
chmod 0700 "$WORK/systemctl"
export TANK_TEST_LOG="$WORK/systemctl.log"
: >"$TANK_TEST_LOG"

make_os_release() {
  printf 'ID=ubuntu\nVERSION_ID="%s"\n' "$1" >"$2"
}

install_stage() {
  local version="$1" stage="$2" os_release="$WORK/os-$version"
  make_os_release "$version" "$os_release"
  TANK_RELAY_STAGING_ROOT="$stage" \
    TANK_RELAY_OS_RELEASE_FILE="$os_release" \
    TANK_RELAY_SYSTEMCTL="$WORK/systemctl" \
    "$PACKAGE/installer/install-runtime.sh" install >"$WORK/install-$version.out"
  grep -q "installed TANK Relay package" "$WORK/install-$version.out"
  test -x "$stage/usr/local/bin/tankrelay"
  test -x "$stage/usr/local/libexec/tank-relay/arman-vpn-core"
  test "$(stat -c '%a' "$stage/etc/tank-relay")" = 700
  test "$(stat -c '%a' "$stage/var/lib/tank-relay")" = 700
  test "$(stat -c '%a' "$stage/etc/tank-relay/config.json")" = 600
  ! grep -Eq '^(User|Group)=' "$stage/etc/systemd/system/tank-relay-proxy.service"
  grep -q '^StartLimitIntervalSec=0$' "$stage/etc/systemd/system/tank-relay-proxy.service"
  grep -q 'no separate service account is created' "$WORK/install-$version.out"
  grep -q 'daemon-reload' "$TANK_TEST_LOG"
}

for version in 22.04 24.04 26.04; do
  install_stage "$version" "$WORK/stage-$version"
done

for version in 20.04 27.04; do
  stage="$WORK/rejected-$version"
  os_release="$WORK/os-$version"
  mkdir -p "$stage"
  make_os_release "$version" "$os_release"
  if TANK_RELAY_STAGING_ROOT="$stage" \
    TANK_RELAY_OS_RELEASE_FILE="$os_release" \
    TANK_RELAY_SYSTEMCTL="$WORK/systemctl" \
    "$PACKAGE/installer/install-runtime.sh" install >"$WORK/rejected-$version.out" 2>&1; then
    echo "FAIL: Ubuntu $version unexpectedly passed the package OS gate" >&2
    exit 1
  fi
  grep -q 'unsupported Ubuntu version' "$WORK/rejected-$version.out"
  test ! -e "$stage/usr/local"
done

stage="$WORK/stage-legacy-migration"
mkdir -p "$stage/etc/systemd/system"
printf '[Service]\nExecStart=/usr/local/libexec/tank-relay/tank-relay -data-dir /var/lib/tank-relay -config-dir /etc/tank-relay -log-dir /var/log/tank-relay\n' >"$stage/etc/systemd/system/tank-relay.service"
install_stage 24.04 "$stage"
grep -q '^disable --now tank-relay.service$' "$TANK_TEST_LOG"
test -f "$stage/etc/systemd/system/tank-relay-proxy.service"
test ! -e "$stage/etc/systemd/system/tank-relay.service"

stage="$WORK/stage-unrelated-service"
mkdir -p "$stage/etc/systemd/system"
printf '[Service]\nExecStart=/usr/bin/other-service\n' >"$stage/etc/systemd/system/tank-relay.service"
: >"$TANK_TEST_LOG"
install_stage 24.04 "$stage"
test -f "$stage/etc/systemd/system/tank-relay.service"
if grep -q '^disable --now tank-relay.service$' "$TANK_TEST_LOG"; then
  echo 'FAIL: package installer stopped an unrelated service with the legacy unit name' >&2
  exit 1
fi

stage="$WORK/stage-legacy-stop-failure"
mkdir -p "$stage/etc/systemd/system"
printf '[Service]\nExecStart=/usr/local/libexec/tank-relay/tank-relay -data-dir /var/lib/tank-relay -config-dir /etc/tank-relay -log-dir /var/log/tank-relay\n' >"$stage/etc/systemd/system/tank-relay.service"
os_release="$WORK/os-legacy-stop-failure"
make_os_release 24.04 "$os_release"
if TANK_TEST_FAIL_LEGACY_STOP=1 TANK_RELAY_STAGING_ROOT="$stage" \
  TANK_RELAY_OS_RELEASE_FILE="$os_release" TANK_RELAY_SYSTEMCTL="$WORK/systemctl" \
  "$PACKAGE/installer/install-runtime.sh" install >"$WORK/legacy-stop-failure.out" 2>&1; then
  echo 'FAIL: package installer continued after legacy service stop failure' >&2
  exit 1
fi
grep -q 'could not stop and disable the legacy tank-relay.service' "$WORK/legacy-stop-failure.out"
test -e "$stage/etc/systemd/system/tank-relay.service"
test ! -e "$stage/etc/systemd/system/tank-relay-proxy.service"

stage="$WORK/stage-uninstall"
install_stage 24.04 "$stage"
mkdir -p "$stage/var/lib/tank-relay/accounts/fixture"
printf 'fixture account\n' >"$stage/var/lib/tank-relay/accounts/fixture/account.json"
printf 'fixture key\n' >"$stage/var/lib/tank-relay/accounts/secret.key"
printf '[Service]\nExecStart=/usr/bin/other-service\n' >"$stage/etc/systemd/system/tank-relay.service"

printf 'NO\n' | TANK_RELAY_STAGING_ROOT="$stage" TANK_RELAY_STAGING_CONFIRM=1 \
  TANK_RELAY_SYSTEMCTL="$WORK/systemctl" "$PACKAGE/installer/install-runtime.sh" uninstall >"$WORK/cancel.out"
grep -q 'uninstall cancelled' "$WORK/cancel.out"
test -f "$stage/var/lib/tank-relay/accounts/secret.key"
test -f "$stage/var/lib/tank-relay/accounts/fixture/account.json"

if printf 'UNINSTALL\n' | TANK_TEST_FAIL_STOP=1 TANK_RELAY_STAGING_ROOT="$stage" \
  TANK_RELAY_STAGING_CONFIRM=1 TANK_RELAY_SYSTEMCTL="$WORK/systemctl" \
  "$PACKAGE/installer/install-runtime.sh" uninstall >"$WORK/stop-fail.out" 2>&1; then
  echo 'FAIL: package uninstaller removed files after a service stop failure' >&2
  exit 1
fi
grep -q 'could not stop and disable tank-relay-proxy.service' "$WORK/stop-fail.out"
test -f "$stage/var/lib/tank-relay/accounts/secret.key"
test -f "$stage/usr/local/bin/tankrelay"
test -f "$stage/etc/systemd/system/tank-relay-proxy.service"

printf 'UNINSTALL\n' | TANK_RELAY_STAGING_ROOT="$stage" TANK_RELAY_STAGING_CONFIRM=1 \
  TANK_RELAY_SYSTEMCTL="$WORK/systemctl" "$PACKAGE/installer/install-runtime.sh" uninstall >"$WORK/preserve.out"
grep -q 'account storage, keys, country state' "$WORK/preserve.out"
test -f "$stage/var/lib/tank-relay/accounts/secret.key"
test -f "$stage/var/lib/tank-relay/accounts/fixture/account.json"
test -f "$stage/etc/tank-relay/config.json"
test ! -e "$stage/usr/local/bin/tankrelay"
test -f "$stage/etc/systemd/system/tank-relay.service"

stage="$WORK/stage-purge"
install_stage 24.04 "$stage"
mkdir -p "$stage/var/lib/tank-relay/accounts/fixture"
printf 'fixture account\n' >"$stage/var/lib/tank-relay/accounts/fixture/account.json"
printf 'fixture key\n' >"$stage/var/lib/tank-relay/accounts/secret.key"
printf 'UNINSTALL\nNO\n' | TANK_RELAY_STAGING_ROOT="$stage" TANK_RELAY_STAGING_CONFIRM=1 \
  TANK_RELAY_SYSTEMCTL="$WORK/systemctl" "$PACKAGE/installer/install-runtime.sh" uninstall --purge >"$WORK/purge-cancel.out"
grep -q 'purge cancelled; uninstall cancelled' "$WORK/purge-cancel.out"
test -f "$stage/var/lib/tank-relay/accounts/secret.key"

printf 'UNINSTALL\nPURGE\n' | TANK_RELAY_STAGING_ROOT="$stage" TANK_RELAY_STAGING_CONFIRM=1 \
  TANK_RELAY_SYSTEMCTL="$WORK/systemctl" "$PACKAGE/installer/install-runtime.sh" uninstall --purge >"$WORK/purge.out"
grep -q 'purged TANK Relay state' "$WORK/purge.out"
test ! -e "$stage/var/lib/tank-relay"
test ! -e "$stage/etc/tank-relay"
test ! -e "$stage/usr/local/libexec/tank-relay"

echo 'PASS: Ubuntu 22.04/24.04/26.04 gates, unsupported-version rejection, staged install, uninstall cancellation, state preservation, purge cancellation, and explicit purge'
