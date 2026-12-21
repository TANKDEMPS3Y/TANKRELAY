#!/usr/bin/env bash
# Sample the idle main menu process without modifying service or account state.
set -euo pipefail
ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
DURATION="${TANK_MENU_SAMPLE_SECONDS:-10}"
WORK="$(mktemp -d)"
trap 'if [ -n "${MENU_PID:-}" ] && kill -0 "$MENU_PID" 2>/dev/null; then printf "0\n" >&3 2>/dev/null || true; wait "$MENU_PID" 2>/dev/null || true; fi; rm -rf -- "$WORK"' EXIT
[[ "$DURATION" =~ ^[1-9][0-9]*$ ]] || { echo 'TANK_MENU_SAMPLE_SECONDS must be a positive integer' >&2; exit 2; }
mkfifo "$WORK/input"
bash "$ROOT/scripts/tankrelay" <"$WORK/input" >"$WORK/menu.out" 2>&1 &
MENU_PID=$!
exec 3>"$WORK/input"

python3 - "$MENU_PID" "$DURATION" <<'PY'
import os
import sys
import time

pid = int(sys.argv[1])
duration = int(sys.argv[2])
clock_ticks = os.sysconf("SC_CLK_TCK")
page_size = os.sysconf("SC_PAGE_SIZE")

def sample():
    with open(f"/proc/{pid}/stat", encoding="ascii") as source:
        fields = source.read().rsplit(") ", 1)[1].split()
    cpu_seconds = (int(fields[11]) + int(fields[12])) / clock_ticks
    with open(f"/proc/{pid}/status", encoding="ascii") as source:
        status = source.read().splitlines()
    rss_kib = int(next(line.split()[1] for line in status if line.startswith("VmRSS:")))
    threads = int(next(line.split()[1] for line in status if line.startswith("Threads:")))
    return cpu_seconds, rss_kib, threads

time.sleep(1)
before = sample()
time.sleep(duration)
after = sample()
cpu = after[0] - before[0]
print(f"sample_seconds={duration}")
print(f"cpu_seconds={cpu:.6f}")
print(f"cpu_percent={cpu / duration * 100:.4f}")
print(f"rss_kib_before={before[1]}")
print(f"rss_kib_after={after[1]}")
print(f"threads_before={before[2]}")
print(f"threads_after={after[2]}")
PY

printf '0\n' >&3
exec 3>&-
wait "$MENU_PID"
unset MENU_PID
grep -q 'Select an option:' "$WORK/menu.out"
echo 'The menu exited normally; the systemd service was not stopped or restarted.'
