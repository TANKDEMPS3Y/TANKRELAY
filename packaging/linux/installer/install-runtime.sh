#!/usr/bin/env bash
set -euo pipefail

PACKAGE_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
STAGING_ROOT="${TANK_RELAY_STAGING_ROOT:-}"
SERVICE_NAME="tank-relay-proxy"
LEGACY_SERVICE_NAME="tank-relay"
INSTALL_DIR="$(printf '%s%s' "$STAGING_ROOT" /usr/local/libexec/tank-relay)"
CLI_BIN="$(printf '%s%s' "$STAGING_ROOT" /usr/local/bin/tankrelay)"
UNIT_FILE="$(printf '%s%s' "$STAGING_ROOT" "/etc/systemd/system/$SERVICE_NAME.service")"
LEGACY_UNIT="$(printf '%s%s' "$STAGING_ROOT" "/etc/systemd/system/$LEGACY_SERVICE_NAME.service")"
CONFIG_DIR="$(printf '%s%s' "$STAGING_ROOT" /etc/tank-relay)"
DATA_DIR="$(printf '%s%s' "$STAGING_ROOT" /var/lib/tank-relay)"
LOG_DIR="$(printf '%s%s' "$STAGING_ROOT" /var/log/tank-relay)"
BACKUP_DIR="$(printf '%s%s' "$STAGING_ROOT" /var/backups/tank-relay)"
PURGE=0

die() { printf 'TANK Relay package installer: error: %s\n' "$*" >&2; exit 1; }
log() { printf 'TANK Relay package installer: %s\n' "$*"; }

systemctl_cmd() {
  if [ -n "$STAGING_ROOT" ]; then
    "${TANK_RELAY_SYSTEMCTL:?TANK_RELAY_SYSTEMCTL is required for staging}" "$@"
  else
    systemctl "$@"
  fi
}

install_owned() {
  local mode="$1" owner="$2" group="$3" source="$4" destination="$5"
  if [ -n "$STAGING_ROOT" ]; then
    install -m "$mode" "$source" "$destination"
  else
    install -m "$mode" -o "$owner" -g "$group" "$source" "$destination"
  fi
}

install_directory() {
  local mode="$1" owner="$2" group="$3" directory="$4"
  if [ -n "$STAGING_ROOT" ]; then
    install -d -m "$mode" "$directory"
  else
    install -d -m "$mode" -o "$owner" -g "$group" "$directory"
  fi
}

run_core() {
  "$INSTALL_DIR/arman-vpn-core" "$@"
}

need_root() {
  [ -n "$STAGING_ROOT" ] && return 0
  [ "$(id -u)" -eq 0 ] || die "run with sudo: sudo ./install.sh"
}

check_os() {
  local os_release=/etc/os-release
  if [ -n "$STAGING_ROOT" ] && [ -n "${TANK_RELAY_OS_RELEASE_FILE:-}" ]; then
    os_release="$TANK_RELAY_OS_RELEASE_FILE"
  fi
  [ -r "$os_release" ] || die "cannot identify the operating system"
  # shellcheck source=/etc/os-release
  . "$os_release"
  [ "${ID:-}" = ubuntu ] || die "only Ubuntu 22.04, 24.04, and 26.04 are supported"
  case "${VERSION_ID:-}" in 22.04|24.04|26.04) ;; *) die "unsupported Ubuntu version: ${VERSION_ID:-unknown}; Ubuntu 22.04, 24.04, or 26.04 is required" ;; esac
}

check_architecture() {
  local host expected manager_machine core_machine
  host="$(uname -m)"
  case "$host" in
    x86_64|amd64) expected=amd64 ;;
    aarch64|arm64) expected=arm64 ;;
    *) die "unsupported host architecture: $host" ;;
  esac
  grep -Eq '"architecture"[[:space:]]*:[[:space:]]*"'"$expected"'"' "$PACKAGE_ROOT/package-manifest.json" ||
    die "this package is not built for $host"
  for binary in tank-relay arman-vpn-core; do
    [ -x "$PACKAGE_ROOT/bin/$binary" ] || die "missing executable package binary: bin/$binary"
    [ "$(od -An -tx1 -N4 "$PACKAGE_ROOT/bin/$binary" | tr -d ' \n')" = 7f454c46 ] ||
      die "bin/$binary is not an ELF executable"
  done
  manager_machine="$(od -An -tu2 -j18 -N2 "$PACKAGE_ROOT/bin/tank-relay" | tr -d ' \n')"
  core_machine="$(od -An -tu2 -j18 -N2 "$PACKAGE_ROOT/bin/arman-vpn-core" | tr -d ' \n')"
  case "$expected:$manager_machine:$core_machine" in
    amd64:62:62|arm64:183:183) ;;
    *) die "package ELF architecture does not match $host (manager=$manager_machine core=$core_machine)" ;;
  esac
}

check_dependencies() {
  local command_name missing=()
  for command_name in systemctl systemd-analyze install stat awk grep find sha256sum od ss sed tr wc paste mktemp chown chmod mv journalctl tar flock; do
    command -v "$command_name" >/dev/null 2>&1 || missing+=("$command_name")
  done
  [ "${#missing[@]}" -eq 0 ] ||
    die "missing runtime commands: ${missing[*]}; install Ubuntu packages systemd passwd util-linux coreutils gawk grep iproute2 tar"
  [ -r /etc/ssl/certs/ca-certificates.crt ] ||
    die "trusted TLS certificates are missing; install Ubuntu package ca-certificates"
  (cd "$PACKAGE_ROOT" && sha256sum --check --quiet SHA256SUMS.txt) || die "package checksum verification failed"
}

ensure_service_identity() {
  log "using root for the service; no separate service account is created"
}

stop_previous_service() {
  if legacy_tank_relay_unit; then
    systemctl_cmd disable --now "$LEGACY_SERVICE_NAME.service" >/dev/null 2>&1 ||
      die "could not stop and disable the legacy $LEGACY_SERVICE_NAME.service; the new service was not started"
  fi
  [ -n "$STAGING_ROOT" ] && return 0
  if [ -e "$UNIT_FILE" ] && systemctl_cmd is-active --quiet "$SERVICE_NAME.service"; then
    systemctl_cmd stop "$SERVICE_NAME.service" || die "could not stop the existing TANK Relay service before upgrade"
  fi
}

legacy_tank_relay_unit() {
  [ -f "$LEGACY_UNIT" ] || return 1
  grep -Eq '^ExecStart=.*(/usr/local/libexec/tank-relay/tank-relay|/usr/local/bin/tank-relay).*-data-dir[[:space:]]+/var/lib/tank-relay.*-config-dir[[:space:]]+/etc/tank-relay([[:space:]]|$)' "$LEGACY_UNIT"
}

prepare_directories() {
  install_directory 0755 root root "$INSTALL_DIR"
  install_directory 0755 root root "$(dirname -- "$CLI_BIN")"
  install_directory 0755 root root "$(dirname -- "$UNIT_FILE")"
  install_directory 0700 root root "$CONFIG_DIR"
  install_directory 0700 root root "$DATA_DIR"
  install_directory 0700 root root "$LOG_DIR"
  chmod 0700 "$CONFIG_DIR" "$DATA_DIR" "$LOG_DIR"
  if [ -z "$STAGING_ROOT" ]; then
    for directory in "$CONFIG_DIR" "$DATA_DIR" "$LOG_DIR"; do
      [ ! -L "$directory" ] || die "$directory is a symlink; refusing a recursive ownership change"
      chown -R root:root "$directory"
    done
  fi
}

migrate_old_state() {
  local old_data
  old_data="$(printf '%s%s' "$STAGING_ROOT" /var/lib/arman-proxy-manager)"
  [ -x "$PACKAGE_ROOT/migrations/migrate-legacy-manager.sh" ] || die "legacy migration script is missing"
  if [ -n "$STAGING_ROOT" ]; then
    "$PACKAGE_ROOT/migrations/migrate-legacy-manager.sh" "$old_data" "$DATA_DIR" "$CONFIG_DIR" "$BACKUP_DIR" root root staging
  else
    "$PACKAGE_ROOT/migrations/migrate-legacy-manager.sh" "$old_data" "$DATA_DIR" "$CONFIG_DIR" "$BACKUP_DIR" root root
  fi
}

install_payload() {
  install_owned 0755 root root "$PACKAGE_ROOT/bin/tank-relay" "$INSTALL_DIR/tank-relay"
  install_owned 0755 root root "$PACKAGE_ROOT/bin/arman-vpn-core" "$INSTALL_DIR/arman-vpn-core"
  install_owned 0755 root root "$PACKAGE_ROOT/scripts/tankrelay" "$INSTALL_DIR/tankrelay-cli"
  install_owned 0755 root root "$PACKAGE_ROOT/installer/install-runtime.sh" "$INSTALL_DIR/installer-install-runtime.sh"
  install_owned 0755 root root "$PACKAGE_ROOT/migrations/migrate-legacy-manager.sh" "$INSTALL_DIR/migrate-legacy-manager.sh"
  install_owned 0644 root root "$PACKAGE_ROOT/package-manifest.json" "$INSTALL_DIR/package-manifest.json"
  install_owned 0644 root root "$PACKAGE_ROOT/config/config.json.template" "$INSTALL_DIR/config.json.template"
  install_owned 0644 root root "$PACKAGE_ROOT/share/countries-and-ports.tsv" "$INSTALL_DIR/countries-and-ports.tsv"
  install_owned 0644 root root "$PACKAGE_ROOT/systemd/$SERVICE_NAME.service" "$UNIT_FILE"
  if [ -n "$STAGING_ROOT" ]; then
    cat >"$CLI_BIN" <<'EOF'
#!/usr/bin/env bash
exec /usr/local/libexec/tank-relay/tankrelay-cli "$@"
EOF
    chmod 0755 "$CLI_BIN"
  else
    local wrapper_tmp
    wrapper_tmp="$(mktemp)"
    cat >"$wrapper_tmp" <<'EOF'
#!/usr/bin/env bash
exec /usr/local/libexec/tank-relay/tankrelay-cli "$@"
EOF
    install_owned 0755 root root "$wrapper_tmp" "$CLI_BIN"
    rm -f "$wrapper_tmp"
  fi
}

initialize_state() {
  local enabled
  if [ ! -e "$DATA_DIR/enabled-countries" ]; then
    install_owned 0600 root root /dev/null "$DATA_DIR/enabled-countries"
  else
    chmod 0600 "$DATA_DIR/enabled-countries"
    [ -n "$STAGING_ROOT" ] || chown root:root "$DATA_DIR/enabled-countries"
  fi
  if [ ! -e "$CONFIG_DIR/config.json" ]; then
    run_core -set-public-ip "" -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR" >/dev/null ||
      die "could not initialize the local config"
  fi
  run_core -list-accounts -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR" >/dev/null ||
    die "could not initialize or read account storage; existing state was left in place"
  [ -f "$CONFIG_DIR/config.json" ] || die "Core did not create $CONFIG_DIR/config.json"
  chmod 0600 "$CONFIG_DIR/config.json"
  [ -n "$STAGING_ROOT" ] || chown root:root "$CONFIG_DIR/config.json"
  enabled="$(tr -d '[:space:]' <"$DATA_DIR/enabled-countries")"
  if [ -z "$enabled" ]; then
    log "no countries are enabled; the package does not open country listeners"
  else
    log "preserving enabled country selection: $enabled"
  fi
}

configure_public_ip() {
  local current value
  current="$(run_core -get-public-ip -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR")"
  current="${current#public_ip=}"
  [ -n "$current" ] && { log "preserving configured public IP"; return 0; }
  if [ ! -t 0 ]; then
    log "public IP left unset; configure it with sudo tankrelay config set public-ip IP"
    return 0
  fi
  printf 'Public or LAN IPv4/IPv6 address clients can use for the temporary account-transfer portal (blank to configure later): '
  IFS= read -r value || value=""
  [ -z "$value" ] && { log "public IP left unset"; return 0; }
  run_core -set-public-ip "$value" -data-dir "$DATA_DIR" -config-dir "$CONFIG_DIR" ||
    die "could not save the public IP"
}

health_check() {
  local enabled main_pid children child comm
  [ -x "$CLI_BIN" ] || die "health check failed: CLI is not executable"
  [ -x "$INSTALL_DIR/tank-relay" ] || die "health check failed: manager is not executable"
  [ -x "$INSTALL_DIR/arman-vpn-core" ] || die "health check failed: Core is not executable"
  [ -f "$UNIT_FILE" ] || die "health check failed: systemd unit is missing"
  [ "$(stat -c '%a' "$CONFIG_DIR")" = 700 ] || die "health check failed: config directory mode is not 0700"
  [ "$(stat -c '%a' "$DATA_DIR")" = 700 ] || die "health check failed: data directory mode is not 0700"
  [ "$(stat -c '%a' "$LOG_DIR")" = 700 ] || die "health check failed: log directory mode is not 0700"
  [ "$(stat -c '%a' "$CONFIG_DIR/config.json")" = 600 ] || die "health check failed: config mode is not 0600"
  systemd-analyze verify "$UNIT_FILE" || die "systemd rejected the installed unit"
  systemctl_cmd is-enabled "$SERVICE_NAME.service" >/dev/null || die "service is not enabled"
  systemctl_cmd is-active "$SERVICE_NAME.service" >/dev/null || die "service is not active"
  enabled="$(tr -d '[:space:]' <"$DATA_DIR/enabled-countries")"
  if [ -z "$enabled" ]; then
    ss -ltnH | awk '{print $4}' | grep -E ':(908[0-9]|909[0-9]|91[0-2][0-9])$' >/dev/null &&
      die "a country SOCKS5 port is listening while no country is enabled"
    if [ -z "$STAGING_ROOT" ]; then
      main_pid="$(systemctl_cmd show -p MainPID --value "$SERVICE_NAME.service")"
      if [[ "$main_pid" =~ ^[1-9][0-9]*$ ]] && [ -r "/proc/$main_pid/task/$main_pid/children" ]; then
        children="$(cat "/proc/$main_pid/task/$main_pid/children")"
        for child in $children; do
          [ -r "/proc/$child/comm" ] || continue
          comm="$(cat "/proc/$child/comm")"
          [ "$comm" != arman-vpn-core ] || die "an unnecessary Core child is running with no country enabled"
        done
      fi
    fi
  fi
}

install_package() {
  check_os
  check_architecture
  check_dependencies
  need_root
  ensure_service_identity
  stop_previous_service
  prepare_directories
  migrate_old_state
  install_payload
  initialize_state
  configure_public_ip
  systemctl_cmd daemon-reload
  systemctl_cmd enable "$SERVICE_NAME.service" >/dev/null
  systemctl_cmd restart "$SERVICE_NAME.service"
  health_check
  if legacy_tank_relay_unit; then
    rm -f "$LEGACY_UNIT"
    [ -n "$STAGING_ROOT" ] || systemctl_cmd daemon-reload
    log "removed disabled legacy unit $LEGACY_SERVICE_NAME.service"
  fi
  rm -f "$INSTALL_DIR/source-dir"
  log "installed TANK Relay package for $(uname -m)"
  log "the account-transfer portal remains off until sudo tankrelay accounts add is run"
}

uninstall_package() {
  local confirmation purge_confirmation
  need_root
  if [ -z "$STAGING_ROOT" ] || [ "${TANK_RELAY_STAGING_CONFIRM:-0}" = 1 ]; then
    printf 'Uninstall TANK Relay? Config and account data will be preserved. Type UNINSTALL: '
    IFS= read -r confirmation || confirmation=''
    [ "$confirmation" = UNINSTALL ] || { log "uninstall cancelled"; return 0; }
    if [ "$PURGE" -eq 1 ]; then
      printf 'Permanently erase accounts, encryption keys, config, logs and backups? Type PURGE: '
      IFS= read -r purge_confirmation || purge_confirmation=''
      [ "$purge_confirmation" = PURGE ] || { log "purge cancelled; uninstall cancelled"; return 0; }
    fi
  fi
  systemctl_cmd disable --now "$SERVICE_NAME.service" >/dev/null 2>&1 ||
    die "could not stop and disable $SERVICE_NAME.service; no files were removed"
  if legacy_tank_relay_unit; then
    systemctl_cmd disable --now "$LEGACY_SERVICE_NAME.service" >/dev/null 2>&1 ||
      die "could not stop and disable the legacy $LEGACY_SERVICE_NAME.service; no files were removed"
  fi
  rm -f "$UNIT_FILE" "$CLI_BIN" "$INSTALL_DIR/tank-relay" "$INSTALL_DIR/arman-vpn-core" \
    "$INSTALL_DIR/tankrelay-cli" "$INSTALL_DIR/migrate-legacy-manager.sh" \
    "$INSTALL_DIR/package-manifest.json" "$INSTALL_DIR/config.json.template" \
    "$INSTALL_DIR/countries-and-ports.tsv" "$INSTALL_DIR/installer-install-runtime.sh" "$INSTALL_DIR/source-dir"
  if legacy_tank_relay_unit; then rm -f "$LEGACY_UNIT"; fi
  systemctl_cmd daemon-reload
  if [ "$PURGE" -eq 1 ]; then
    rm -rf "$DATA_DIR" "$CONFIG_DIR" "$LOG_DIR" "$BACKUP_DIR" "$INSTALL_DIR"
    log "uninstalled and purged TANK Relay state by explicit request"
  else
    log "uninstalled TANK Relay; configuration, account storage, keys, country state, and logs were preserved"
  fi
}

operation="${1:-install}"
if [ "$operation" = uninstall ] || [ "$operation" = remove ]; then
  [ "$#" -le 2 ] || die "usage: ./uninstall.sh [--purge]"
  case "${2:-}" in
    "") ;;
    --purge) PURGE=1 ;;
    *) die "usage: ./uninstall.sh [--purge]" ;;
  esac
  uninstall_package
elif [ "$operation" = install ]; then
  [ "$#" -le 1 ] || die "usage: ./install.sh"
  install_package
elif [ "$operation" = -h ] || [ "$operation" = --help ] || [ "$operation" = help ]; then
  printf 'Usage: sudo ./install.sh\n       sudo ./uninstall.sh [--purge]\n'
else
  die "unknown operation: $operation"
fi
