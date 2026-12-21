#!/usr/bin/env bash
# Interactive CLI tests use temporary paths and mocked system services.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
mkdir -p "$WORK/bin" "$WORK/lib" "$WORK/data/accounts/fixture" "$WORK/config" "$WORK/log" "$WORK/backups" "$WORK/unit" "$WORK/installed"
touch "$WORK/lib/tank-relay" "$WORK/lib/tankrelay-cli" "$WORK/installed/package-manifest.json" "$WORK/unit/tank-relay-proxy.service"
printf '[Service]\nExecStart=/usr/bin/other-service\n' >"$WORK/unit/tank-relay.service"
cat >"$WORK/lib/arman-vpn-core" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$TANK_TEST_HOME/calls"
case " $* " in
  *-get-public-ip*) echo 'public_ip=203.0.113.8' ;;
  *-set-public-ip*) echo 'Public IP saved.' ;;
  *-account-portal*) echo 'Temporary encrypted account portal finished.' ;;
  *-list-accounts*) echo 'TANK Relay accounts: fixture@example.invalid' ;;
  *-remove-account*) echo 'Account removed: fixture@example.invalid' ;;
  *-test-account*) echo 'Account test passed: fixture@example.invalid' ;;
  *-check-socks5*) echo 'SOCKS5 request succeeded; Exit IP: 198.51.100.8; Exit country: DE' ;;
esac
EOF
chmod 0700 "$WORK/lib/arman-vpn-core" "$WORK/lib/tank-relay" "$WORK/lib/tankrelay-cli"
cp "$ROOT/packaging/linux/share/countries-and-ports.tsv" "$WORK/installed/countries-and-ports.tsv"
printf 'fixture@example.invalid\n' >"$WORK/data/accounts/fixture/account.json"
printf 'fixture-key\n' >"$WORK/data/accounts/secret.key"
: >"$WORK/data/enabled-countries"
export TANK_TEST_HOME="$WORK"

sed \
  -e "s|^CORE=.*|CORE=\"$WORK/lib/arman-vpn-core\"|" \
  -e "s|^MANAGER=.*|MANAGER=\"$WORK/lib/tank-relay\"|" \
  -e "s|^CLI_IMPL=.*|CLI_IMPL=\"$WORK/lib/tankrelay-cli\"|" \
  -e "s|^DATA_DIR=.*|DATA_DIR=\"$WORK/data\"|" \
  -e "s|^CONFIG_DIR=.*|CONFIG_DIR=\"$WORK/config\"|" \
  -e "s|^INSTALL_DIR=.*|INSTALL_DIR=\"$WORK/installed\"|" \
  -e "s|^CLI_PATH=.*|CLI_PATH=\"$WORK/bin/tankrelay\"|" \
  -e "s|^UNIT_FILE=.*|UNIT_FILE=\"$WORK/unit/tank-relay-proxy.service\"|" \
  -e "s|^SERVICE=.*|SERVICE=\"tank-relay-proxy.service\"|" \
  -e "s|^LEGACY_UNIT=.*|LEGACY_UNIT=\"$WORK/unit/tank-relay.service\"|" \
  -e "s|^LOG_DIR=.*|LOG_DIR=\"$WORK/log\"|" \
  -e "s|^BACKUP_DIR=.*|BACKUP_DIR=\"$WORK/backups\"|" \
  -e "s|^SOURCE_MARKER=.*|SOURCE_MARKER=\"$WORK/installed/source-dir\"|" \
  -e "s|^PACKAGE_MARKER=.*|PACKAGE_MARKER=\"$WORK/installed/package-manifest.json\"|" \
  -e "s|^COUNTRY_MAP=.*|COUNTRY_MAP=\"$WORK/installed/countries-and-ports.tsv\"|" \
  "$ROOT/scripts/tankrelay" >"$WORK/cli"
chmod 0700 "$WORK/cli"

cat >"$WORK/bin/id" <<'EOF'
#!/usr/bin/env bash
echo 0
EOF
cat >"$WORK/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
printf 'systemctl %s\n' "$*" >>"$TANK_TEST_HOME/calls"
printf 'SYSTEMD_COLORS=%s NO_COLOR=%s\n' "${SYSTEMD_COLORS:-}" "${NO_COLOR:-}" >>"$TANK_TEST_HOME/calls"
if [ "${TANK_TEST_FAIL_STOP:-0}" = 1 ] && [ "${1:-} ${2:-}" = 'disable --now' ]; then
  exit 1
fi
case "${1:-}" in
  is-active) echo active ;;
  is-enabled) echo enabled ;;
  status) echo 'tank-relay-proxy.service active' ;;
  show) echo 1234 ;;
  *) exit 0 ;;
esac
EOF
cat >"$WORK/bin/ss" <<'EOF'
#!/usr/bin/env bash
if grep -Fxq DE "$TANK_TEST_HOME/data/enabled-countries"; then
  echo 'LISTEN 0 128 127.0.0.1:9080 0.0.0.0:*'
fi
EOF
cat >"$WORK/bin/chown" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
cat >"$WORK/bin/journalctl" <<'EOF'
#!/usr/bin/env bash
echo 'fixture service log'
EOF
cat >"$WORK/bin/curl" <<'EOF'
#!/usr/bin/env bash
output=''
url=''
while [ "$#" -gt 0 ]; do
  case "$1" in
    --output) output="$2"; shift 2 ;;
    --*) shift ;;
    *) url="$1"; shift ;;
  esac
done
case "$url" in
  *tank-relay-linux-amd64.tar.gz) cp "$TANK_TEST_RELEASE_ARCHIVE" "$output" ;;
  */SHA256SUMS.txt) cp "$TANK_TEST_RELEASE_SUMS" "$output" ;;
  *) exit 1 ;;
esac
EOF
chmod 0700 "$WORK/bin/"*
export PATH="$WORK/bin:$PATH"

run_menu() {
  local input="$1" output="$2"
  (cd "$WORK" && printf '%s' "$input" | TERM=dumb bash "$WORK/cli") >"$output" 2>&1
}

run_menu $'bad\n\n\n\n0\n' "$WORK/invalid.out"
grep -q 'Invalid menu selection: bad' "$WORK/invalid.out"
grep -q 'Empty input is not a selection' "$WORK/invalid.out"
grep -q 'APPLICATION MANAGEMENT' "$WORK/invalid.out"
grep -Fq 'SYSTEMD_COLORS=0 NO_COLOR=1' "$WORK/calls"

run_menu $'1\n\n0\n' "$WORK/add.out"
grep -q -- '-account-portal' "$WORK/calls"
grep -q 'Temporary encrypted account portal finished' "$WORK/add.out"
test "$(grep -c 'Select an option:' "$WORK/add.out")" -ge 2

: >"$WORK/calls"
run_menu $'2\n\n3\nfixture\nfixture\n\n4\nfixture\n\n0\n' "$WORK/accounts.out"
grep -q -- '-list-accounts' "$WORK/calls"
grep -q -- '-remove-account fixture' "$WORK/calls"
grep -q -- '-test-account fixture' "$WORK/calls"
test "$(grep -c 'Select an option:' "$WORK/accounts.out")" -ge 4

run_menu $'6\n1\n\n9\n\n10\n1\n\n11\n\n7\n1\n\n8\nCANCEL\n\n0\n' "$WORK/countries.out"
grep -q 'Enabled Germany on 127.0.0.1:9080' "$WORK/countries.out"
grep -q 'SOCKS5: 127.0.0.1:9080' "$WORK/countries.out"
grep -q -- '-check-socks5 127.0.0.1:9080' "$WORK/calls"
grep -q 'Exit IP: 198.51.100.8' "$WORK/countries.out"
grep -q 'Disabled Germany' "$WORK/countries.out"
grep -q 'Cancelled.' "$WORK/countries.out"
test -z "$(tr -d '[:space:]' <"$WORK/data/enabled-countries")"

: >"$WORK/calls"
run_menu $'12\n\n13\n\n14\n\n15\n\n16\n\n0\n' "$WORK/service.out"
grep -q 'systemctl start tank-relay-proxy.service' "$WORK/calls"
grep -q 'systemctl stop tank-relay-proxy.service' "$WORK/calls"
grep -q 'systemctl restart tank-relay-proxy.service' "$WORK/calls"
grep -q 'fixture service log' "$WORK/service.out"
test "$(grep -c 'Select an option:' "$WORK/service.out")" -ge 6

export TANK_TEST_RELEASE_ARCHIVE="$ROOT/dist/release/tank-relay-linux-amd64.tar.gz"
export TANK_TEST_RELEASE_SUMS="$ROOT/dist/release/SHA256SUMS.txt"
run_menu $'17\n\n0\n' "$WORK/check-updates.out"
grep -q 'Latest release:' "$WORK/check-updates.out"

run_menu $'21\n192.168.1.114\n\n0\n' "$WORK/set-portal-address.out"
grep -q 'Current account portal address: 203.0.113.8' "$WORK/set-portal-address.out"
grep -q -- '-set-public-ip 192.168.1.114' "$WORK/calls"
grep -q 'Public IP saved.' "$WORK/set-portal-address.out"

mkdir -p "$WORK/package/tank-relay-linux-amd64"
cat >"$WORK/package/tank-relay-linux-amd64/package-manifest.json" <<'EOF'
{"release_version":"1.0.25","target":{"architecture":"amd64"}}
EOF
cat >"$WORK/package/tank-relay-linux-amd64/install.sh" <<'EOF'
#!/usr/bin/env bash
echo "$PWD" >>"$TANK_TEST_HOME/installer-runs"
EOF
chmod 0700 "$WORK/package/tank-relay-linux-amd64/install.sh"
tar -czf "$WORK/tank-relay-linux-amd64.tar.gz" -C "$WORK/package" tank-relay-linux-amd64
run_menu $'18\n\n19\n\n0\n' "$WORK/update-repair.out"
test "$(wc -l <"$WORK/installer-runs")" -eq 2
grep -q 'Using local package ' "$WORK/update-repair.out"
grep -q 'Reinstalling the current or latest package' "$WORK/update-repair.out" || { cat "$WORK/update-repair.out" >&2; exit 1; }

rm -rf "$WORK/package/tank-relay-linux-amd64"
mkdir -p "$WORK/package/tank-relay-linux-amd64"
cat >"$WORK/package/tank-relay-linux-amd64/package-manifest.json" <<'EOF'
{"release_version":"1.0.26","target":{"architecture":"amd64"}}
EOF
cat >"$WORK/package/tank-relay-linux-amd64/install.sh" <<'EOF'
#!/usr/bin/env bash
echo 'unsafe installer ran' >>"$TANK_TEST_HOME/installer-runs"
EOF
chmod 0700 "$WORK/package/tank-relay-linux-amd64/install.sh"
ln -s /tmp "$WORK/package/tank-relay-linux-amd64/escape"
tar -czf "$WORK/tank-relay-linux-amd64.tar.gz" -C "$WORK/package" tank-relay-linux-amd64
run_menu $'18\n\n0\n' "$WORK/reject-unsafe-package.out"
grep -q 'Package archive contains invalid paths or more than one root' "$WORK/reject-unsafe-package.out"
test "$(wc -l <"$WORK/installer-runs")" -eq 2

run_menu $'20\nNO\n\n0\n' "$WORK/uninstall-cancel.out"
grep -q 'Uninstall cancelled.' "$WORK/uninstall-cancel.out"
test -f "$WORK/data/accounts/secret.key"
test -f "$WORK/data/accounts/fixture/account.json"

TANK_TEST_FAIL_STOP=1 run_menu $'20\nUNINSTALL\n\n0\n' "$WORK/uninstall-stop-fail.out"
grep -q 'could not stop and disable tank-relay-proxy.service' "$WORK/uninstall-stop-fail.out"
test -f "$WORK/data/accounts/secret.key"
test -f "$WORK/installed/package-manifest.json"

: >"$WORK/calls"
run_menu $'20\nUNINSTALL\n\n' "$WORK/uninstall-preserve.out"
grep -q 'runtime data preserved' "$WORK/uninstall-preserve.out"
test -f "$WORK/data/accounts/secret.key"
test -f "$WORK/data/accounts/fixture/account.json"
test -d "$WORK/config"
grep -q 'systemctl disable --now tank-relay-proxy.service' "$WORK/calls"
test -f "$WORK/unit/tank-relay.service"
! grep -q 'systemctl disable --now tank-relay.service' "$WORK/calls"

echo 'PASS: menu input, return navigation, account dispatch, country/proxy dispatch, service dispatch, update/repair dispatch, uninstall confirmation and data preservation'
