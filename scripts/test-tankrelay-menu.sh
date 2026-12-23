#!/usr/bin/env bash
# Install the release in a private staging root. Exercise the shipped wrapper,
# menu, manager, and Core. Only system services and online operations are faked.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
trap 'echo "Menu check failed at line $LINENO: $BASH_COMMAND" >&2' ERR
RELEASE_DIR="${TANK_RELAY_RELEASE_DIR:-$ROOT/dist/release}"
export TANK_TEST_RELEASE_ARCHIVE="$RELEASE_DIR/tank-relay-linux-amd64.tar.gz"
export TANK_TEST_RELEASE_SUMS="$RELEASE_DIR/SHA256SUMS.txt"
export TANK_TEST_HOME="$WORK"
mkdir -p "$WORK/bin" "$WORK/stage"
tar -xzf "$TANK_TEST_RELEASE_ARCHIVE" -C "$WORK"
cat >"$WORK/new-account" <<'EOF'
#!/usr/bin/env bash
set -eu
dir="$TANK_TEST_HOME/data/accounts/$1"
mkdir -p "$dir"
printf '{"id":"%s","email":"%s@example.invalid","added_at":"2026-01-%02dT00:00:00Z","status":"ready"}\n' "$1" "$1" "$2" >"$dir/account.json"
EOF
cat >"$WORK/core" <<'EOF'
#!/usr/bin/env bash
set -eu
printf '%s\n' "$*" >>"$TANK_TEST_HOME/calls"
case " $* " in
  *-account-portal*)
    if [ -n "${TANK_TEST_IMPORT:-}" ]; then "$TANK_TEST_HOME/new-account" "$TANK_TEST_IMPORT" 5; fi
    echo 'Temporary encrypted account portal finished.' ;;
  *-test-account*) echo 'Account test passed: fixture@example.invalid' ;;
  *-check-socks5*) echo 'SOCKS5 request succeeded; Exit IP: 198.51.100.8; Exit country: DE' ;;
  *) exec "$TANK_TEST_HOME/installed/arman-vpn-core" "$@" ;;
esac
EOF
chmod 0700 "$WORK/core" "$WORK/new-account"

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
  is-active) [ "${2:-}" = --quiet ] || echo "${TANK_TEST_STATE:-active}" ;;
  stop) exit "${TANK_TEST_STOP_STATUS:-0}" ;;
  start) exit "${TANK_TEST_START_STATUS:-0}" ;;
  is-enabled) echo enabled ;;
  status) echo 'tank-relay-proxy.service active' ;;
  show) echo 1234 ;;
  *) exit 0 ;;
esac
EOF
cat >"$WORK/bin/ss" <<'EOF'
#!/usr/bin/env bash
if [ -f "$TANK_TEST_HOME/data/enabled-countries" ] && grep -Eq '(^|,)DE(,|$)' "$TANK_TEST_HOME/data/enabled-countries"; then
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
stage="$WORK/stage"
export TANK_RELAY_STAGING_ROOT="$stage" TANK_RELAY_SYSTEMCTL="$WORK/bin/systemctl"
"$WORK/tank-relay-linux-amd64/install.sh" </dev/null >"$WORK/install.out"
ln -s "$stage/usr/local/libexec/tank-relay" "$WORK/installed"
ln -s "$stage/etc/systemd/system" "$WORK/unit"
ln -s "$stage/var/lib/tank-relay" "$WORK/data"
ln -s "$stage/etc/tank-relay" "$WORK/config"
printf '[Service]\nExecStart=/usr/bin/other-service\n' >"$WORK/unit/tank-relay.service"
stage_cli() {
  cmp "$ROOT/scripts/tankrelay" "$WORK/installed/tankrelay-cli"
  sed -i -E -e "s|^([A-Z_]+=\")/|\1$stage/|" -e "s|^CORE=.*|CORE=\"$WORK/core\"|" "$WORK/installed/tankrelay-cli"
  sed -i "s|^exec /|exec $stage/|" "$stage/usr/local/bin/tankrelay"
}
stage_cli
ln -s "$stage/usr/local/bin/tankrelay" "$WORK/cli"
test "$("$WORK/cli" --version)" = 1.0.28
"$WORK/cli" config set public-ip 192.168.1.113 >"$WORK/initial-ip"

run_menu() {
  local input="$1" output="$2"
  (cd "$WORK" && printf '%s' "$input" | TERM=dumb bash "$WORK/cli") >"$output" 2>&1
}

run_menu $'6\n1\n0\n\n0\n' "$WORK/empty.out"
grep -Fq 'TANK Relay 1.0.28' "$WORK/empty.out"
grep -Fq 'A. Add a new Firefox account' "$WORK/empty.out"
test ! -s "$WORK/data/enabled-countries"
"$WORK/new-account" fixture 1
"$WORK/new-account" spare 2
"$WORK/new-account" third 3
"$WORK/new-account" disposable 4
printf 'fixture-key\n' >"$WORK/data/accounts/secret.key"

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
run_menu $'2\n\n3\ndisposable\ndisposable\n\n4\nfixture\n\n0\n' "$WORK/accounts.out"
grep -q -- '-list-accounts' "$WORK/calls"
grep -q -- '-remove-account disposable' "$WORK/calls"
test ! -e "$WORK/data/accounts/disposable"
grep -q -- '-test-account fixture' "$WORK/calls"
test "$(grep -c 'Select an option:' "$WORK/accounts.out")" -ge 4

run_menu $'6\n1\n\n0\n\n0\n' "$WORK/cancel.out"
grep -q 'Choose one or more numbers' "$WORK/cancel.out"
test ! -e "$WORK/data/country-accounts.json"
run_menu $'6\n1\n1,1\n4\n1, 2\n\n9\n\n10\n1\n\n11\n\n7\n1\n\n8\nCANCEL\n\n0\n' "$WORK/countries.out"
test "$(grep -c 'Unknown or duplicate' "$WORK/countries.out")" = 2
grep -q 'Enabled Germany on 127.0.0.1:9080' "$WORK/countries.out"
grep -q 'SOCKS5: 127.0.0.1:9080' "$WORK/countries.out"
grep -q -- '-check-socks5 127.0.0.1:9080' "$WORK/calls"
grep -q 'Exit IP: 198.51.100.8' "$WORK/countries.out"
grep -q 'Disabled Germany' "$WORK/countries.out"
grep -q 'Cancelled.' "$WORK/countries.out"
test -z "$(tr -d '[:space:]' <"$WORK/data/enabled-countries")"
test "$("$WORK/cli" country-accounts assigned DE | cut -f1 | paste -sd, -)" = fixture,spare
test "$("$WORK/cli" country-accounts free | cut -f1)" = third
run_menu $'6\n1\n\n\n0\n' "$WORK/reenabled.out"
grep -q 'Enter: use the existing assignment' "$WORK/reenabled.out"
grep -Fxq DE "$WORK/data/enabled-countries"
TANK_TEST_IMPORT=imported run_menu $'6\n3\na\n2\n\n0\n' "$WORK/import.out"
grep -q 'imported@example.invalid' "$WORK/import.out"
if grep -Eq '(fixture|spare)@example.invalid' "$WORK/import.out"; then exit 1; fi
test "$("$WORK/cli" country-accounts assigned US | cut -f1)" = imported
grep -Fxq DE,US "$WORK/data/enabled-countries"
run_menu $'22\n1\n1\n1\n2\n2,3\n2\n1\n0\n\n0\n' "$WORK/manage.out"
test "$(grep -c 'Assignments updated for DE' "$WORK/manage.out")" = 2
grep -q 'needs at least one enabled dedicated account' "$WORK/manage.out"
test "$("$WORK/cli" country-accounts assigned DE | cut -f1)" = fixture
run_menu $'3\nfixture\nfixture\n\n0\n' "$WORK/remove-owned.out"
grep -q 'release it in Country Manager' "$WORK/remove-owned.out"
test -f "$WORK/data/accounts/fixture/account.json"
: >"$WORK/calls"
if "$WORK/cli" enable FR third,fixture >"$WORK/shared.out" 2>&1; then exit 1; fi
grep -q 'belongs to DE' "$WORK/shared.out"
grep -q 'systemctl start tank-relay-proxy.service' "$WORK/calls"
test -z "$("$WORK/cli" country-accounts assigned FR)"
TANK_TEST_STOP_STATUS=1 run_menu $'6\n4\n1\n\n0\n' "$WORK/failed-stop.out"
grep -q 'no state was changed' "$WORK/failed-stop.out"
if grep -q 'Enabled France' "$WORK/failed-stop.out"; then exit 1; fi
grep -Fxq DE,US "$WORK/data/enabled-countries"
TANK_TEST_START_STATUS=1 run_menu $'6\n4\n1\n\n0\n' "$WORK/failed-start.out"
grep -q 'could not restore' "$WORK/failed-start.out"
if grep -q 'Enabled France' "$WORK/failed-start.out"; then exit 1; fi
grep -Fxq DE,US,FR "$WORK/data/enabled-countries"
: >"$WORK/calls"
TANK_TEST_STATE=inactive "$WORK/cli" disable all >"$WORK/disable-all.out"
if grep -Eq '^systemctl (start|stop) ' "$WORK/calls"; then exit 1; fi
test -z "$(tr -d '[:space:]' <"$WORK/data/enabled-countries")"
run_menu $'22\n1\n2\n1\n0\n\n0\n' "$WORK/release.out"
test -z "$("$WORK/cli" country-accounts assigned DE)"
"$WORK/cli" enable US fixture >"$WORK/reassign.out"
test "$("$WORK/cli" country-accounts assigned US | cut -f1 | paste -sd, -)" = imported,fixture
test "$("$WORK/cli" country-accounts assigned FR | cut -f1)" = spare
test "$("$WORK/cli" country-accounts free | cut -f1)" = third

: >"$WORK/calls"
run_menu $'12\n\n13\n\n14\n\n15\n\n16\n\n0\n' "$WORK/service.out"
grep -q 'systemctl start tank-relay-proxy.service' "$WORK/calls"
grep -q 'systemctl stop tank-relay-proxy.service' "$WORK/calls"
grep -q 'systemctl restart tank-relay-proxy.service' "$WORK/calls"
grep -q 'fixture service log' "$WORK/service.out"
test "$(grep -c 'Select an option:' "$WORK/service.out")" -ge 6

run_menu $'17\n\n0\n' "$WORK/check-updates.out"
grep -q 'Latest release:' "$WORK/check-updates.out"

run_menu $'21\n192.168.1.114\n\n0\n' "$WORK/set-portal-address.out"
grep -q 'Current account portal address: 192.168.1.113' "$WORK/set-portal-address.out"
grep -q -- '-set-public-ip 192.168.1.114' "$WORK/calls"
test "$("$WORK/cli" config get public-ip)" = public_ip=192.168.1.114

# Use the published layout for a local update, then restore a missing manager
# via the download path with the same complete package and real installer.
mkdir -p "$WORK/data/countries/US" "$WORK/data/countries/FR"
printf '%s\n' '{"active_account":"fixture"}' >"$WORK/data/countries/US/account-state.json"
printf '%s\n' '{"active_account":"spare"}' >"$WORK/data/countries/FR/account-state.json"
printf '%s\n' '{"addr":"us.example.invalid:443","country_code":"US"}' >"$WORK/data/countries/US/selection.json"
printf '%s\n' '{"fixture":true}' >"$WORK/data/accounts/fixture/credentials.json"
sha256sum "$WORK/data/country-accounts.json" "$WORK/data/enabled-countries" \
  "$WORK/data/countries/"*/*.json "$WORK/data/accounts/fixture/credentials.json" \
  "$WORK/config/config.json" "$WORK/data/accounts/secret.key" "$WORK/data/accounts/"*/account.json >"$WORK/state.sha256"
if flock "$WORK/data/.cli.lock" "$WORK/cli" enable DE third >"$WORK/locked.out" 2>&1; then exit 1; fi
grep -q 'another management operation is running' "$WORK/locked.out"
sha256sum --check --quiet "$WORK/state.sha256"
for operation in update repair; do
  if [ "$operation" = update ]; then
    directory="$RELEASE_DIR"
  else
    rm "$WORK/installed/tank-relay"
    directory="$WORK"
  fi
  : >"$WORK/calls"
  (cd "$directory" && "$WORK/cli" "$operation") </dev/null >"$WORK/real-$operation.out"
  grep -q 'installed TANK Relay package' "$WORK/real-$operation.out"
  grep -q 'systemctl restart tank-relay-proxy.service' "$WORK/calls"
  sha256sum --check --quiet "$WORK/state.sha256"
  stage_cli
  test "$("$WORK/cli" country-accounts assigned US | cut -f1 | paste -sd, -)" = imported,fixture
  test "$("$WORK/cli" country-accounts assigned FR | cut -f1)" = spare
  test "$("$WORK/cli" country-accounts free | cut -f1)" = third
  test "$(stat -c '%a' "$WORK/data/country-accounts.json")" = 600
done

mkdir -p "$WORK/package/tank-relay-linux-amd64"
cat >"$WORK/package/tank-relay-linux-amd64/package-manifest.json" <<'EOF'
{"release_version":"1.0.28","target":{"architecture":"amd64"}}
EOF
cat >"$WORK/package/tank-relay-linux-amd64/install.sh" <<'EOF'
#!/usr/bin/env bash
echo "$PWD" >>"$TANK_TEST_HOME/installer-runs"
EOF
chmod 0700 "$WORK/package/tank-relay-linux-amd64/install.sh"
(cd "$WORK/package/tank-relay-linux-amd64" && sha256sum install.sh package-manifest.json >SHA256SUMS.txt)
tar -czf "$WORK/tank-relay-linux-amd64.tar.gz" -C "$WORK/package" tank-relay-linux-amd64
run_menu $'18\n\n0\n' "$WORK/no-checksum.out"
grep -q 'Missing, duplicate or incorrect SHA-256' "$WORK/no-checksum.out"
test ! -e "$WORK/installer-runs"
(cd "$WORK" && sha256sum tank-relay-linux-amd64.tar.gz >SHA256SUMS.txt)
run_menu $'18\n\n19\n\n0\n' "$WORK/update-repair.out"
test "$(wc -l <"$WORK/installer-runs")" -eq 2
grep -q 'Using local package ' "$WORK/update-repair.out"
grep -q 'Reinstalling the current or latest package' "$WORK/update-repair.out" || { cat "$WORK/update-repair.out" >&2; exit 1; }
printf 'bad data' >>"$WORK/tank-relay-linux-amd64.tar.gz"
run_menu $'19\n\n0\n' "$WORK/bad-archive.out"
grep -q 'Missing, duplicate or incorrect SHA-256' "$WORK/bad-archive.out"
printf '\n# changed after checksumming\n' >>"$WORK/package/tank-relay-linux-amd64/install.sh"
tar -czf "$WORK/tank-relay-linux-amd64.tar.gz" -C "$WORK/package" tank-relay-linux-amd64
(cd "$WORK" && sha256sum tank-relay-linux-amd64.tar.gz >SHA256SUMS.txt)
run_menu $'18\n\n0\n' "$WORK/bad-payload.out"
grep -q 'Package file checksum mismatch' "$WORK/bad-payload.out"
test "$(wc -l <"$WORK/installer-runs")" -eq 2

rm -rf "$WORK/package/tank-relay-linux-amd64"
mkdir -p "$WORK/package/tank-relay-linux-amd64"
cat >"$WORK/package/tank-relay-linux-amd64/package-manifest.json" <<'EOF'
{"release_version":"1.0.28","target":{"architecture":"amd64"}}
EOF
cat >"$WORK/package/tank-relay-linux-amd64/install.sh" <<'EOF'
#!/usr/bin/env bash
echo 'unsafe installer ran' >>"$TANK_TEST_HOME/installer-runs"
EOF
chmod 0700 "$WORK/package/tank-relay-linux-amd64/install.sh"
ln -s /tmp "$WORK/package/tank-relay-linux-amd64/escape"
tar -czf "$WORK/tank-relay-linux-amd64.tar.gz" -C "$WORK/package" tank-relay-linux-amd64
(cd "$WORK" && sha256sum tank-relay-linux-amd64.tar.gz >SHA256SUMS.txt)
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
sha256sum --check --quiet "$WORK/state.sha256"
grep -q 'systemctl disable --now tank-relay-proxy.service' "$WORK/calls"
test -f "$WORK/unit/tank-relay.service"
if grep -q 'systemctl disable --now tank-relay.service' "$WORK/calls"; then
  echo 'FAIL: uninstall stopped an unrelated service' >&2
  exit 1
fi

echo 'PASS: staged CLI, real manager and Core, dedicated accounts, add/refresh, selection, service errors, package update, repair, integrity checks, uninstall and data preservation'
