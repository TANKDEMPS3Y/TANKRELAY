#!/usr/bin/env bash
# Isolated dispatch tests. No installed account data or service is touched.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf -- "$WORK"' EXIT
export TANK_TEST_CALLS="$WORK/calls"
mkdir "$WORK/bin" "$WORK/data" "$WORK/config"
touch "$TANK_TEST_CALLS"
cat >"$WORK/core" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >>"$TANK_TEST_CALLS"
case " $* " in *-get-public-ip*) echo 'public_ip=203.0.113.8' ;; esac
EOF
chmod 0700 "$WORK/core"
sed -e "s|^CORE=.*|CORE=\"$WORK/core\"|" -e "s|^DATA_DIR=.*|DATA_DIR=\"$WORK/data\"|" \
  -e "s|^CONFIG_DIR=.*|CONFIG_DIR=\"$WORK/config\"|" "$ROOT/scripts/tankrelay" >"$WORK/cli"
cat >"$WORK/bin/id" <<'EOF'
#!/usr/bin/env bash
echo 0
EOF
cat >"$WORK/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
if [ "$1" = is-active ]; then echo inactive; exit 3; fi
echo unexpected-systemctl >>"$TANK_TEST_CALLS"
exit 1
EOF
chmod 0700 "$WORK/bin/"*
export PATH="$WORK/bin:$PATH"
if ! bash "$WORK/cli" accounts add >"$WORK/output" 2>&1; then
  echo 'FAIL: account portal dispatch failed' >&2
  exit 1
fi
grep -q 'Starting the one-time account upload portal' "$WORK/output"
grep -Fxq -- -get-public-ip "$TANK_TEST_CALLS"
grep -Fxq -- -account-portal "$TANK_TEST_CALLS"
grep -Fxq -- -data-dir "$TANK_TEST_CALLS"
grep -Fxq -- "$WORK/data" "$TANK_TEST_CALLS"
grep -Fxq -- -config-dir "$TANK_TEST_CALLS"
grep -Fxq -- "$WORK/config" "$TANK_TEST_CALLS"
: >"$TANK_TEST_CALLS"
bash "$WORK/cli" config set public-ip 2001:4860:4860::8888
grep -Fxq -- -set-public-ip "$TANK_TEST_CALLS"
grep -Fxq -- 2001:4860:4860::8888 "$TANK_TEST_CALLS"
: >"$TANK_TEST_CALLS"
bash "$WORK/cli" config get public-ip
grep -Fxq -- -get-public-ip "$TANK_TEST_CALLS"
: >"$TANK_TEST_CALLS"
printf 'wrong-id\n' | bash "$WORK/cli" accounts remove fixture >"$WORK/output"
test ! -s "$TANK_TEST_CALLS"
printf 'fixture\n' | bash "$WORK/cli" accounts remove fixture >"$WORK/output"
grep -Fxq -- -remove-account "$TANK_TEST_CALLS"
if grep -q unexpected-systemctl "$TANK_TEST_CALLS"; then
  echo 'FAIL: account command changed service lifecycle' >&2
  exit 1
fi
echo 'PASS: portal dispatch, config dispatch, removal cancellation, no service restart'
