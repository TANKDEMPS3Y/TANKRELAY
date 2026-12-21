#!/usr/bin/env bash
# Read-only smoke checks for an already installed, running TANK Relay manager.
set -euo pipefail
[ "$(id -u)" -eq 0 ] || { echo 'Run as root' >&2; exit 1; }
SERVICE=tank-relay-proxy.service
CORE=/usr/local/libexec/tank-relay/arman-vpn-core
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
systemctl is-active --quiet "$SERVICE"
pid="$(systemctl show "$SERVICE" -p MainPID --value)"
sha256sum /etc/tank-relay/config.json /var/lib/tank-relay/enabled-countries >"$WORK/before"
if tankrelay accounts add extra >"$WORK/add" 2>&1; then
  echo 'FAIL: invalid account add arguments were accepted' >&2
  exit 1
fi
grep -q 'usage: tankrelay accounts add' "$WORK/add"
tankrelay accounts list >"$WORK/list"
tankrelay config get public-ip >"$WORK/ip"
if tankrelay config set public-ip 100.64.0.1 >"$WORK/invalid-ip" 2>&1; then
  echo 'FAIL: accepted a CGNAT address' >&2
  exit 1
fi
grep -q CGNAT "$WORK/invalid-ip"
if tankrelay accounts test __tank_smoke_nonexistent__ >"$WORK/busy" 2>&1; then
  echo 'FAIL: maintenance did not fail while service was running' >&2
  exit 1
fi
grep -q 'another process holds the lock' "$WORK/busy"
if "$CORE" -test-account= >"$WORK/empty-flag" 2>&1; then
  echo 'FAIL: empty account flag was accepted' >&2
  exit 1
fi
grep -q 'nonempty account' "$WORK/empty-flag"
test "$(systemctl show "$SERVICE" -p MainPID --value)" = "$pid"
systemctl is-active --quiet "$SERVICE"
sha256sum /etc/tank-relay/config.json /var/lib/tank-relay/enabled-countries >"$WORK/after"
cmp "$WORK/before" "$WORK/after"
echo "PASS: add usage validation, list, IP validation, maintenance exclusion; manager PID $pid unchanged; config/state unchanged"
