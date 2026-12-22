#!/usr/bin/env bash
# TANK Relay source installer.
#
# Run from this worktree with:
#   sudo ./install.sh
#
# The installer builds the real Core and multi-country manager from the local
# source tree. It does not download or fabricate placeholder executables.
set -euo pipefail

PROJECT_NAME="TANK Relay"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
SOURCE_DIR="${SOURCE_DIR:-$(cd -- "$SCRIPT_DIR/.." && pwd)}"
SERVICE_NAME="tank-relay-proxy"
INSTALL_DIR="/usr/local/libexec/tank-relay"
SOURCE_MARKER="$INSTALL_DIR/source-dir"
MANAGER_BIN="$INSTALL_DIR/tank-relay"
CORE_BIN="$INSTALL_DIR/arman-vpn-core"
CLI_BIN="/usr/local/bin/tankrelay"
UNIT_FILE="/etc/systemd/system/$SERVICE_NAME.service"
LEGACY_SERVICE_NAME="tank-relay"
LEGACY_UNIT="/etc/systemd/system/$LEGACY_SERVICE_NAME.service"
CONFIG_DIR="/etc/tank-relay"
DATA_DIR="/var/lib/tank-relay"
LOG_DIR="/var/log/tank-relay"
BACKUP_DIR="/var/backups/tank-relay"
OLD_SERVICE_NAME="arman-proxy-manager"
OLD_UNIT="/etc/systemd/system/$OLD_SERVICE_NAME.service"
OLD_MANAGER_BIN="/usr/local/libexec/arman-proxy-manager"
OLD_DATA_DIR="/var/lib/arman-proxy-manager"
PURGE="${PURGE:-0}"
GO_BIN="${GO_BIN:-}"
BINARY_CORE="${BINARY_CORE:-}"
BINARY_MANAGER="${BINARY_MANAGER:-}"
BUILD_DIR=""

cleanup() {
  [ -z "$BUILD_DIR" ] || rm -rf -- "$BUILD_DIR"
}

trap cleanup EXIT

die() {
  printf 'TANK Relay installer: error: %s\n' "$*" >&2
  exit 1
}

log() { printf 'TANK Relay installer: %s\n' "$*"; }

need_root() {
  [ "$(id -u)" -eq 0 ] || die "run this installer with sudo or as root: sudo $SCRIPT_DIR/install.sh"
}

usage() {
  cat <<EOF
Usage: sudo $0 [install|uninstall]

Installs TANK Relay from this source tree. The install is idempotent and keeps
/var/lib/tank-relay unless uninstall is called with PURGE=1 or --purge.

Environment:
  SOURCE_DIR=DIR       source worktree (default: this script's directory)
  GO_BIN=PATH          Go executable, when it is not on PATH
  BINARY_CORE=PATH     use an already built Core binary instead of building it
  BINARY_MANAGER=PATH  use an already built manager binary instead of building it
  PURGE=1              delete runtime data on uninstall
EOF
}

check_dependencies() {
  local command_name
  for command_name in systemctl install; do
    command -v "$command_name" >/dev/null 2>&1 || die "required command is missing: $command_name"
  done
  [ -r /etc/ssl/certs/ca-certificates.crt ] || die "trusted TLS certificates are missing; install Ubuntu package ca-certificates"
  [ -f "$SOURCE_DIR/core/go.mod" ] || die "Core source not found at $SOURCE_DIR/core/go.mod"
  [ -d "$SOURCE_DIR/core/cmd/arman-vpn-core" ] || die "Core CLI source not found"
  [ -d "$SOURCE_DIR/core/cmd/arman-proxy-manager" ] || die "TANK Relay manager source not found"
  [ -f "$SOURCE_DIR/systemd/$SERVICE_NAME.service" ] || die "systemd/$SERVICE_NAME.service is missing"
  [ -f "$SOURCE_DIR/scripts/tankrelay" ] || die "scripts/tankrelay is missing"
  if [ -z "$GO_BIN" ]; then
    GO_BIN="$(command -v go || true)"
  fi
  [ -n "$GO_BIN" ] && [ -x "$GO_BIN" ] || die "Go is required to build TANK Relay; set GO_BIN=/path/to/go"
  "$GO_BIN" version >/dev/null || die "cannot execute Go at $GO_BIN"
}

announce_service_identity() {
  log "using root for the service; no separate service account is created"
}

prepare_directories() {
  # config.Save uses the same owner-only directory primitive as account data.
  # 0700 is stricter than the usual 0750 suggestion and keeps the dashboard
  # password hash inaccessible to every group member.
  install -d -m 0700 -o root -g root "$CONFIG_DIR"
  install -d -m 0700 -o root -g root "$DATA_DIR"
  install -d -m 0700 -o root -g root "$LOG_DIR"
  install -d -m 0700 -o root -g root "$BACKUP_DIR"
  install -d -m 0755 -o root -g root "$INSTALL_DIR"
  for directory in "$CONFIG_DIR" "$DATA_DIR" "$LOG_DIR"; do
    [ ! -L "$directory" ] || die "$directory is a symlink; refusing a recursive ownership change"
    chown -R root:root "$directory"
  done
}

backup_legacy_data() {
  local stamp backup
  stamp="$(date -u +%Y%m%dT%H%M%SZ)"
  backup="$BACKUP_DIR/arman-proxy-manager-$stamp"
  install -d -m 0700 -o root -g root "$backup"
  cp -a "$OLD_DATA_DIR/." "$backup/"
  chmod -R go-rwx "$backup"
  printf '%s\n' "$backup"
}

legacy_manager_service() {
  [ -f "$OLD_UNIT" ] || return 1
  grep -Eq '/usr/local/libexec/arman-proxy-manager|/var/lib/arman-proxy-manager' "$OLD_UNIT"
}

legacy_tank_relay_unit() {
  [ -f "$LEGACY_UNIT" ] || return 1
  grep -Eq '^ExecStart=.*(/usr/local/libexec/tank-relay/tank-relay|/usr/local/bin/tank-relay).*-data-dir[[:space:]]+/var/lib/tank-relay.*-config-dir[[:space:]]+/etc/tank-relay([[:space:]]|$)' "$LEGACY_UNIT"
}

migrate_legacy_data() {
  local backup
  if [ ! -e "$OLD_DATA_DIR" ]; then
    return 0
  fi
  if [ -e "$DATA_DIR" ] && [ "$(find "$DATA_DIR" -mindepth 1 -maxdepth 1 -print -quit 2>/dev/null)" ]; then
    log "legacy data found at $OLD_DATA_DIR, but $DATA_DIR already contains data; preserving both without overwrite"
  else
    backup="$(backup_legacy_data)"
    log "backed up legacy data to $backup"
    install -d -m 0700 -o root -g root "$DATA_DIR"
    cp -a "$OLD_DATA_DIR/." "$DATA_DIR/"
    log "migrated legacy account data and country state to $DATA_DIR"
  fi
  if [ -f "$OLD_DATA_DIR/config.json" ] && [ ! -e "$CONFIG_DIR/config.json" ]; then
    install -m 0600 -o root -g root "$OLD_DATA_DIR/config.json" "$CONFIG_DIR/config.json"
    log "migrated legacy config to $CONFIG_DIR/config.json"
  fi
  chown -R root:root "$DATA_DIR"
  chmod 0700 "$DATA_DIR"
}

stop_legacy_manager() {
  if legacy_tank_relay_unit; then
    log "stopping the legacy $LEGACY_SERVICE_NAME.service before enabling $SERVICE_NAME.service"
    systemctl disable --now "$LEGACY_SERVICE_NAME.service" >/dev/null 2>&1 ||
      die "could not stop and disable the legacy service; $SERVICE_NAME.service was not started"
  fi
  if legacy_manager_service; then
    log "stopping the legacy $OLD_SERVICE_NAME service before copying account state"
    systemctl disable --now "$OLD_SERVICE_NAME.service" >/dev/null 2>&1 ||
      die "could not stop the legacy manager; account data was not migrated"
  fi
}

build_binary() {
  local output="$1" package="$2" supplied="$3"
  if [ -n "$supplied" ]; then
    [ -f "$supplied" ] || die "binary does not exist: $supplied"
    [ -x "$supplied" ] || die "binary is not executable: $supplied"
    install -m 0755 "$supplied" "$output"
    return
  fi
  log "building $output from $SOURCE_DIR/core/$package"
  (cd "$SOURCE_DIR/core" && CGO_ENABLED=0 "$GO_BIN" build -mod=readonly -trimpath -o "$output" "$package") ||
    die "building $package failed; the source and Go toolchain were not changed"
  [ -x "$output" ] || die "Go build did not create executable $output"
}

write_source_marker() {
  local marker
  marker="$(mktemp)"
  printf '%s\n' "$SOURCE_DIR" >"$marker"
  install -m 0644 -o root -g root "$marker" "$SOURCE_MARKER"
  rm -f "$marker"
}

initialize_state() {
  if [ ! -e "$DATA_DIR/enabled-countries" ]; then
    install -m 0600 -o root -g root /dev/null "$DATA_DIR/enabled-countries"
  else
  chown root:root "$DATA_DIR/enabled-countries"
    chmod 0600 "$DATA_DIR/enabled-countries"
  fi
  # Initialize only an absent config; listing is read-only for existing data.
  if [ ! -e "$CONFIG_DIR/config.json" ]; then
    "$CORE_BIN" -set-public-ip "" -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR" >/dev/null ||
      die "could not initialize config"
  fi
  "$CORE_BIN" -list-accounts -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR" >/dev/null ||
    die "could not initialize config or account storage; inspect permissions under $CONFIG_DIR and $DATA_DIR"
  [ -f "$CONFIG_DIR/config.json" ] || die "Core did not create $CONFIG_DIR/config.json"
  chown root:root "$CONFIG_DIR/config.json"
  chmod 0600 "$CONFIG_DIR/config.json"
}

configure_public_ip() {
  local current value
  current="$("$CORE_BIN" -get-public-ip -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR")"
  current="${current#public_ip=}"
  if [ -n "$current" ]; then
    log "keeping configured portal public IP $current"
    return 0
  fi
  if [ ! -t 0 ]; then
    log "no terminal for the public IP prompt; configure it later with tankrelay config set public-ip IP"
    return 0
  fi
  log "browser login is currently BLOCKED by the Firefox OAuth callback registration; port 8080 remains closed"
  printf 'Public or LAN IP clients can use for the temporary account portal on port 8080 (blank to configure later): '
  IFS= read -r value || value=""
  if [ -z "$value" ]; then
    log "public IP left unset; configure it later with tankrelay config set public-ip IP"
    return 0
  fi
  "$CORE_BIN" -set-public-ip "$value" -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR" ||
    die "could not save the public IP; check that it is a public IPv4 or IPv6 address"
}

install_unit_and_cli() {
  install -m 0644 -o root -g root "$SOURCE_DIR/systemd/$SERVICE_NAME.service" "$UNIT_FILE"
  install -m 0755 -o root -g root "$SOURCE_DIR/scripts/tankrelay" "$CLI_BIN"
  install -m 0644 -o root -g root "$SOURCE_DIR/packaging/linux/share/countries-and-ports.tsv" "$INSTALL_DIR/countries-and-ports.tsv"
  write_source_marker
  systemctl daemon-reload
}

health_check() {
  local enabled
  test -x "$CLI_BIN" || die "health check: $CLI_BIN is not executable"
  test -x "$MANAGER_BIN" || die "health check: manager binary is not executable"
  test -x "$CORE_BIN" || die "health check: Core binary is not executable"
  test -d "$CONFIG_DIR" && test -d "$DATA_DIR" || die "health check: runtime directories are missing"
  test "$(stat -c '%a' "$DATA_DIR")" = 700 || die "health check: $DATA_DIR is not mode 0700"
  test "$(stat -c '%a' "$CONFIG_DIR")" = 700 || die "health check: $CONFIG_DIR is not mode 0700"
  test "$(stat -c '%a' "$CONFIG_DIR/config.json")" = 600 || die "health check: config.json is not mode 0600"
  systemctl is-enabled "$SERVICE_NAME.service" >/dev/null || die "health check: service is not enabled"
  systemctl is-active "$SERVICE_NAME.service" >/dev/null || {
    systemctl --no-pager --full status "$SERVICE_NAME.service" >&2 || true
    journalctl -u "$SERVICE_NAME.service" -n 30 --no-pager >&2 || true
    die "health check: service is not active"
  }
  test "$(stat -c '%a' "$LOG_DIR")" = 700 || die "health check: $LOG_DIR is not mode 0700"
  enabled="$(tr -d '[:space:]' <"$DATA_DIR/enabled-countries")"
  if [ -z "$enabled" ] && command -v ss >/dev/null 2>&1; then
    if ss -ltnH | awk '{print $4}' | grep -E ':(908[0-9]|909[0-9]|91[0-2][0-9])$' >/dev/null; then
      die "health check: a port in 9080-9129 is listening while no country is enabled"
    fi
  fi
}

install_tank_relay() {
  need_root
  check_dependencies
  announce_service_identity
  stop_legacy_manager
  prepare_directories
  migrate_legacy_data

  BUILD_DIR="$(mktemp -d /tmp/tank-relay-build.XXXXXX)"
  build_binary "$BUILD_DIR/arman-vpn-core" ./cmd/arman-vpn-core "$BINARY_CORE"
  build_binary "$BUILD_DIR/tank-relay" ./cmd/arman-proxy-manager "$BINARY_MANAGER"
  install -m 0755 -o root -g root "$BUILD_DIR/arman-vpn-core" "$CORE_BIN"
  install -m 0755 -o root -g root "$BUILD_DIR/tank-relay" "$MANAGER_BIN"
  initialize_state
  configure_public_ip
  install_unit_and_cli
  systemctl enable "$SERVICE_NAME.service" >/dev/null
  systemctl restart "$SERVICE_NAME.service"
  health_check

  # Once the new service is confirmed active, remove only the old manager's
  # unit and executable. Legacy data stays in place as a migration record.
  if legacy_manager_service; then
    rm -f "$OLD_UNIT" "$OLD_MANAGER_BIN"
    systemctl daemon-reload
  fi
  if legacy_tank_relay_unit; then
    rm -f "$LEGACY_UNIT"
    systemctl daemon-reload
    log "removed disabled legacy unit $LEGACY_SERVICE_NAME.service"
  fi
  log "installed $PROJECT_NAME"
  log "manager: $MANAGER_BIN"
  log "Core: $CORE_BIN"
  log "CLI: $CLI_BIN"
  log "service: $SERVICE_NAME.service (root)"
  log "data: $DATA_DIR; config: $CONFIG_DIR; logs: journalctl -u $SERVICE_NAME.service"
}

uninstall_tank_relay() {
  local confirmation purge_confirmation
  need_root
  if [ "$PURGE" = 1 ]; then
    printf 'Uninstall TANK Relay before purge? Type UNINSTALL: '
  else
    printf 'Uninstall TANK Relay and preserve data? Type UNINSTALL: '
  fi
  IFS= read -r confirmation || confirmation=''
  [ "$confirmation" = UNINSTALL ] || { log "uninstall cancelled"; return 0; }
  if [ "$PURGE" = 1 ]; then
    printf 'Permanently erase accounts, encryption keys, config, logs and backups? Type PURGE: '
    IFS= read -r purge_confirmation || purge_confirmation=''
    [ "$purge_confirmation" = PURGE ] || { log "purge cancelled; uninstall cancelled"; return 0; }
  fi
  systemctl disable --now "$SERVICE_NAME.service" >/dev/null 2>&1 ||
    die "could not stop and disable $SERVICE_NAME.service; no files were removed"
  if legacy_tank_relay_unit; then
    systemctl disable --now "$LEGACY_SERVICE_NAME.service" >/dev/null 2>&1 ||
      die "could not stop and disable the legacy $LEGACY_SERVICE_NAME.service; no files were removed"
  fi
  rm -f "$UNIT_FILE" "$CLI_BIN" "$MANAGER_BIN" "$CORE_BIN" "$SOURCE_MARKER" "$INSTALL_DIR/countries-and-ports.tsv"
  if legacy_tank_relay_unit; then rm -f "$LEGACY_UNIT"; fi
  systemctl daemon-reload
  if [ "$PURGE" = 1 ]; then
    rm -rf "$DATA_DIR" "$CONFIG_DIR" "$LOG_DIR" "$BACKUP_DIR" "$INSTALL_DIR"
    log "uninstalled $PROJECT_NAME and purged its runtime data"
  else
    log "uninstalled $PROJECT_NAME; preserved $DATA_DIR and $CONFIG_DIR"
  fi
}

case "${1:-install}" in
  install) install_tank_relay ;;
  uninstall|remove)
    [ "$#" -le 2 ] || die "usage: $0 uninstall [--purge]"
    case "${2:-}" in '' ) ;; --purge) PURGE=1 ;; *) die "usage: $0 uninstall [--purge]" ;; esac
    uninstall_tank_relay
    ;;
  --purge) PURGE=1; uninstall_tank_relay ;;
  -h|--help|help) usage ;;
  *) usage >&2; exit 2 ;;
esac
