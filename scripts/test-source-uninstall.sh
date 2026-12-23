#!/usr/bin/env bash
# Run source-installer uninstall flows against temporary paths only.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
mkdir -p "$WORK/bin" "$WORK/install" "$WORK/data/accounts" "$WORK/config" "$WORK/log" "$WORK/backups"
cat >"$WORK/bin/id" <<'EOF'
#!/usr/bin/env bash
echo 0
EOF
cat >"$WORK/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
printf 'systemctl %s\n' "$*" >>"$TANK_TEST_CALLS"
if [ "${TANK_TEST_FAIL_STOP:-0}" = 1 ] && [ "${1:-} ${2:-}" = 'disable --now' ]; then
  exit 1
fi
EOF
chmod 0700 "$WORK/bin/"*
export PATH="$WORK/bin:$PATH" TANK_TEST_CALLS="$WORK/calls"
: >"$TANK_TEST_CALLS"

sed \
  -e "s|^INSTALL_DIR=.*|INSTALL_DIR=\"$WORK/install\"|" \
  -e "s|^SOURCE_MARKER=.*|SOURCE_MARKER=\"$WORK/install/source-dir\"|" \
  -e "s|^MANAGER_BIN=.*|MANAGER_BIN=\"$WORK/install/tank-relay\"|" \
  -e "s|^CORE_BIN=.*|CORE_BIN=\"$WORK/install/arman-vpn-core\"|" \
  -e "s|^CLI_BIN=.*|CLI_BIN=\"$WORK/tankrelay\"|" \
  -e "s|^UNIT_FILE=.*|UNIT_FILE=\"$WORK/tank-relay-proxy.service\"|" \
  -e "s|^LEGACY_UNIT=.*|LEGACY_UNIT=\"$WORK/tank-relay.service\"|" \
  -e "s|^CONFIG_DIR=.*|CONFIG_DIR=\"$WORK/config\"|" \
  -e "s|^DATA_DIR=.*|DATA_DIR=\"$WORK/data\"|" \
  -e "s|^LOG_DIR=.*|LOG_DIR=\"$WORK/log\"|" \
  -e "s|^BACKUP_DIR=.*|BACKUP_DIR=\"$WORK/backups\"|" \
  "$ROOT/scripts/install-from-source.sh" >"$WORK/install.sh"
chmod 0700 "$WORK/install.sh"
touch "$WORK/install/tank-relay" "$WORK/install/arman-vpn-core" "$WORK/tankrelay" "$WORK/tank-relay-proxy.service"
printf '[Service]\nExecStart=/usr/bin/other-service\n' >"$WORK/tank-relay.service"
printf 'key fixture\n' >"$WORK/data/accounts/secret.key"
printf 'config fixture\n' >"$WORK/config/config.json"

printf 'NO\n' | bash "$WORK/install.sh" uninstall >"$WORK/cancel.out"
grep -q 'uninstall cancelled' "$WORK/cancel.out"
test -f "$WORK/data/accounts/secret.key"
test -f "$WORK/config/config.json"

if printf 'UNINSTALL\n' | TANK_TEST_FAIL_STOP=1 bash "$WORK/install.sh" uninstall >"$WORK/stop-fail.out" 2>&1; then
  echo 'FAIL: source uninstaller removed files after a service stop failure' >&2
  exit 1
fi
grep -q 'could not stop and disable tank-relay-proxy.service' "$WORK/stop-fail.out"
test -f "$WORK/data/accounts/secret.key"
test -f "$WORK/config/config.json"
test -e "$WORK/tank-relay-proxy.service"

printf 'UNINSTALL\n' | bash "$WORK/install.sh" uninstall >"$WORK/preserve.out"
grep -q 'preserved' "$WORK/preserve.out"
test -f "$WORK/data/accounts/secret.key"
test -f "$WORK/config/config.json"
test -f "$WORK/tank-relay.service"
test ! -e "$WORK/tankrelay"

mkdir -p "$WORK/install"
touch "$WORK/install/tank-relay" "$WORK/install/arman-vpn-core" "$WORK/tankrelay" "$WORK/tank-relay-proxy.service"
printf 'UNINSTALL\nNO\n' | bash "$WORK/install.sh" uninstall --purge >"$WORK/purge-cancel.out"
grep -q 'purge cancelled; uninstall cancelled' "$WORK/purge-cancel.out"
test -f "$WORK/data/accounts/secret.key"

printf 'UNINSTALL\nPURGE\n' | bash "$WORK/install.sh" uninstall --purge >"$WORK/purge.out"
grep -q 'purged its runtime data' "$WORK/purge.out"
test ! -e "$WORK/data"
test ! -e "$WORK/config"
test ! -e "$WORK/install"
if grep -Eq '^(userdel|groupdel) ' "$TANK_TEST_CALLS"; then
  echo 'FAIL: uninstall tried to remove a user or group' >&2
  exit 1
fi
test -f "$WORK/tank-relay.service"

echo 'PASS: source uninstall cancellation, default state preservation, purge cancellation, and separately confirmed purge'
