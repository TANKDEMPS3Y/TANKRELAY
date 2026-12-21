# TANK Relay Phase 6 — Ubuntu compatibility and terminal manager

Date: 2026-12-21

## Delivered

- Linux AMD64 and ARM64 release packages at version `1.0.25`.
- Package OS gate for Ubuntu 22.04, 24.04, or 26.04.
- Numbered monochrome `tankrelay` menu for accounts, countries, SOCKS5,
  service controls, update, repair, and uninstall.
- Menu option 21 displays and changes the account-transfer portal address; Enter
  cancels and `0` clears the configured address.
- Systemd unit renamed to `tank-relay-proxy.service`; installers disable the
  legacy `tank-relay.service` before starting the renamed unit and remove the
  old unit file only after the new service passes its health check.
- A SOCKS5 test that sends a real HTTPS request through the selected loopback
  listener and reports the observed exit IP and country.
- Confirmed uninstall for package and source installers. Normal uninstall keeps
  configuration, account records, the matching encryption key, country state,
  logs, and backups. Purge requires a separate explicit option and confirmation.
- The service runs as root; source and package installers create no separate
  Linux service user or group.
- Account transfer activates a Guardian account after HTTP 403 before retrying
  the proxy pass, matching the regular proxy account lifecycle.
- Local package support and architecture-matched, SHA-256-verified GitHub
  package download for update and repair operations.

## Validation evidence

Validation ran on Ubuntu 24.04.5 under WSL2 AMD64 with Go 1.27.5.

- Full Go test suite, full race suite, and `go vet` passed.
- CLI and interactive menu dispatch tests passed with mocked system commands.
- Staged package tests accepted Ubuntu version strings 22.04, 24.04, and
  26.04, rejected 20.04 and 27.04, checked install files and modes, and
  exercised legacy-unit migration and stop-failure handling, uninstall
  cancellation, preservation of an unrelated unit with the legacy name,
  absence of a separate service account, failed-stop preservation, state
  preservation, and confirmed purge.
- Source-installer uninstall tests mapped every modified path to a temporary
  directory and passed cancellation, preservation, and purge cases.
- Portal address validation accepts public addresses, all private IPv4 ranges,
  IPv6 ULA, and shared `100.64.0.0/10` addresses; it rejects loopback,
  multicast, unspecified, malformed, and scoped link-local addresses.
- Both package archives and internal file checksums passed. AMD64 files were
  x86-64 ELF; ARM64 files were AArch64 ELF. All four are statically linked and
  have no dynamic ELF interpreter.
- The menu idle sample used 4,252 KiB RSS, one thread, and no CPU ticks recorded
  during 10 seconds. The synthetic portal sample used 0.0019% process CPU while
  idle for 20 seconds and returned to two goroutines after a synthetic 1 MiB
  transfer. See `PERFORMANCE-REPORT.md` for conditions and limitations.

## Release artifacts

| Artifact | Bytes | SHA-256 |
|---|---:|---|
| `tank-relay-linux-amd64.tar.gz` | 12,023,884 | `e5d5d1ac0515f99ec3c98f886b93adab84d1a3c1682ecf2fc100c70d9e97af8f` |
| `tank-relay-linux-arm64.tar.gz` | 10,853,296 | `9a48d0c96bf94f0d52c9d718e7f408e9792fa54da9c49bb4791767b977e93d31` |

The package manifests record source commit
`d42be7573ae36d512dd178b54b61304174a53c3e` and `source_tree_dirty: true`.
The source commit is provenance metadata; the release was built from the
current dirty worktree.

## Limits still open

- Native Ubuntu Server installation has not been run on 22.04, 24.04, or 26.04.
- ARM64 was cross-compiled and statically inspected on AMD64, not run on native
  ARM64. The requested Ubuntu 22.04 ARM64 VPS install remains blocked pending a
  safe authorized test host.
- Real Firefox sign-in, Windows-to-public-VPS account transfer, provider
  firewall/NAT reachability, Guardian pass acquisition, and account-backed
  country egress were not tested.
- The package lifecycle test uses a staging root and systemctl stub, not a
  native server boot.

The recorded package hashes and validation boundaries are summarized above.
The local build report under `dist/release/` is ignored and is not part of the
public source tree.
