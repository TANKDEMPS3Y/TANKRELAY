#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 6 ] || [ "$#" -gt 7 ]; then
  echo "usage: migrate-legacy-manager.sh OLD_DATA NEW_DATA CONFIG_DIR BACKUP_DIR USER GROUP [staging]" >&2
  exit 2
fi

old_data="$1"
new_data="$2"
config_dir="$3"
backup_dir="$4"
service_user="$5"
service_group="$6"
staging="${7:-}"

[ -d "$old_data" ] || exit 0

apply_owner() {
  local path="$1"
  [ "$staging" = staging ] || chown -R "$service_user:$service_group" "$path"
}

if [ -e "$new_data" ] && [ -n "$(find "$new_data" -mindepth 1 -maxdepth 1 -print -quit 2>/dev/null)" ]; then
  printf 'TANK Relay migration: legacy data and destination data both exist; preserving both without overwrite.\n'
else
  stamp="$(date -u +%Y%m%dT%H%M%SZ)"
  backup="$backup_dir/arman-proxy-manager-$stamp"
  if [ "$staging" = staging ]; then
    install -d -m 0700 "$backup"
  else
    install -d -m 0700 -o root -g root "$backup"
  fi
  cp -a "$old_data/." "$backup/"
  chmod -R go-rwx "$backup"
  if [ "$staging" = staging ]; then
    install -d -m 0700 "$new_data"
  else
    install -d -m 0700 -o "$service_user" -g "$service_group" "$new_data"
  fi
  cp -a "$old_data/." "$new_data/"
  printf 'TANK Relay migration: copied legacy state to %s; backup: %s\n' "$new_data" "$backup"
fi

if [ -f "$old_data/config.json" ] && [ ! -e "$config_dir/config.json" ]; then
  if [ "$staging" = staging ]; then
    install -m 0600 "$old_data/config.json" "$config_dir/config.json"
  else
    install -m 0600 -o "$service_user" -g root "$old_data/config.json" "$config_dir/config.json"
  fi
  printf 'TANK Relay migration: copied the legacy config to %s/config.json\n' "$config_dir"
fi

if [ -d "$new_data" ]; then
  apply_owner "$new_data"
  chmod 0700 "$new_data"
fi
