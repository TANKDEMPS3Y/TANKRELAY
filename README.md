# TANK Relay

TANK Relay is a lightweight multi-country SOCKS5 relay manager. It runs one
independent controller and one loopback listener for each enabled country,
using a networking engine for Firefox Account and
Mozilla proxy integration.

TANK Relay is an independent project. Mozilla does not make, own, sponsor, or
endorse TANK Relay.

## Features

- One process with an independent supervisor for every country.
- Fixed ports `9080` through `9129` for the 50 supported country codes.
- SOCKS5 listeners bound only to `127.0.0.1`.
- Independent retry and recovery for country failures.
- Persistent country selection, including an explicit zero-country state.
- Shared account pool with serialized account acquisition.
- AES-256-GCM encryption for passwords and OAuth tokens.
- Legacy token migration and safe handling of a missing encryption key.
- Systemd service runs as root and uses private runtime directories; installers
  do not create a separate Linux service account.
- Monochrome terminal administration through `tankrelay`.
- A temporary, encrypted Windows-to-Linux account bridge using the existing
  Mozilla browser sign-in and native account backup/import format.
- A focused Windows 10/11 AMD64 portable **TANK Relay Login** for account
  transfer without starting the VPN client.

## Install on Ubuntu Linux

Release packages target AMD64 and ARM64 and are accepted by the installer on
Ubuntu Server 22.04, 24.04, and 26.04. They include statically linked Linux
Core and manager binaries, the interactive CLI, systemd unit, configuration,
country map, migration script, docs, and license notices. Ubuntu `systemd`,
`ca-certificates`, `passwd`, `util-linux`, `coreutils`, `gawk`, `grep`,
`iproute2`, and `tar` are required.

```sh
tar -xzf tank-relay-linux-amd64.tar.gz
cd tank-relay-linux-amd64
sudo ./install.sh
sudo tankrelay
```

Use `tank-relay-linux-arm64.tar.gz` on ARM64. The installer checks Ubuntu
version, host architecture, ELF machine IDs, package checksums, system
utilities, CA certificates, and the systemd unit. The initial 22.04 failure
was caused by an installer gate that accepted only Ubuntu 24.04; the gate now
accepts the three requested LTS releases. The binaries were built with
`CGO_ENABLED=0`; they have no glibc or OpenSSL shared-library dependency.
Ubuntu 22.04 ARM64 native installation is still awaiting a safe native test.
The source installer remains available as `sudo ./install.sh` from a complete
worktree with Go installed.

The installed files are:

| Item | Location |
|---|---|
| Operator CLI | `/usr/local/bin/tankrelay` |
| TANK Relay manager | `/usr/local/libexec/tank-relay/tank-relay` |
| Core executable | `/usr/local/libexec/tank-relay/arman-vpn-core` |
| systemd unit | `/etc/systemd/system/tank-relay-proxy.service` |
| Protected config | `/etc/tank-relay/` |
| Private runtime state and accounts | `/var/lib/tank-relay/` |
| Service journal | `journalctl -u tank-relay-proxy.service` |

See [INSTALLATION.md](INSTALLATION.md) for package installation, source builds,
migration, upgrade, uninstall, and tested platform limits.

## Terminal management

Typing `tankrelay` opens the numbered, monochrome menu. It covers accounts,
countries, SOCKS5, systemd, update, repair, and data-preserving uninstall. The
menu is an ordinary foreground CLI; the independent systemd service continues
running when the menu or SSH session closes.

```text
1-4.  Account add/list/remove/status
5-8.  Country list/enable/disable/disable all
9-11. Active proxies, real SOCKS5 egress test, proxy details
12-16. Service status/start/stop/restart/logs
17-20. Check updates/update/repair/uninstall
0. Exit
```

An empty or invalid selection is reported and the menu stays open. Each
operation returns to the menu. Closing the CLI leaves the service and active
proxies running.

## Account sign-in

Choose **Add Firefox Account** or run `sudo tankrelay accounts add` to start a
single-use TCP/8080 upload portal for
up to 15 minutes. The Windows client signs in through Mozilla's WebChannel
browser flow and sends one application-encrypted native account backup. Linux
verifies and imports the account with its own storage key, then reloads the
live manager pool without restarting country proxies.

The portable **TANK Relay Login** for Windows 10/11 AMD64 and the full Windows
app's Accounts flow are documented in [WINDOWS-LOGIN.md](WINDOWS-LOGIN.md).
The focused app requires Microsoft Edge WebView2 Runtime. Matching updated
client/server binaries are required. Real Mozilla/CAPTCHA sign-in and a public
VPS transfer remain unverified; see the [Phase 5.1 validation](reports/PHASE5.1-REPORT.md).
Account test/remove still require a manually stopped manager; add does not.

## Country ports

The complete mapping is in [COUNTRIES-AND-PORTS.md](COUNTRIES-AND-PORTS.md).
Inactive countries do not open listeners. An enabled country requires a valid
account and a usable upstream server before its SOCKS5 listener can carry
traffic. A SOCKS5 test makes an HTTPS request through the selected loopback
proxy and displays the observed exit IP and country; it can fail if the account,
upstream, Internet path, or IP information service is unavailable.

## Design and security

- [ARCHITECTURE.md](ARCHITECTURE.md)
- [SECURITY.md](SECURITY.md)
- [ACCOUNTS.md](ACCOUNTS.md)
- [WINDOWS-LOGIN.md](WINDOWS-LOGIN.md)
- [COUNTRIES-AND-PORTS.md](COUNTRIES-AND-PORTS.md)
- [CHANGELOG.md](CHANGELOG.md)
- [PERFORMANCE-REPORT.md](PERFORMANCE-REPORT.md)
- [ACCEPTANCE.md](ACCEPTANCE.md)
- [reports/PHASE6-REPORT.md](reports/PHASE6-REPORT.md)
- [FEASIBILITY.md](FEASIBILITY.md)
- [reports/WSL-INSTALLATION-REPORT.md](reports/WSL-INSTALLATION-REPORT.md)
- [reports/PHASE5.1-REPORT.md](reports/PHASE5.1-REPORT.md)
- [reports/PHASE5.1-E2E.md](reports/PHASE5.1-E2E.md)
- [MANAGER-README.md](MANAGER-README.md)

## Acknowledgements

Thanks to the Arman team for creating and maintaining **Arman Core**, the
networking engine used by TANK Relay.

## License

See [LICENSE](LICENSE).
