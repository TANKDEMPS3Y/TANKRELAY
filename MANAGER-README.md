# TANK Relay manager

The manager is the multi-country process inside TANK Relay. It creates one
Arman Core controller and one loopback SOCKS5 listener for every enabled
country. The source package remains under `core/cmd/arman-proxy-manager` so
the upstream Go module layout stays intact; the installed product and binary
are named TANK Relay.

## Runtime layout

| Purpose | Path |
|---|---|
| Operator command | `/usr/local/bin/tankrelay` |
| Manager binary | `/usr/local/libexec/tank-relay/tank-relay` |
| Core binary | `/usr/local/libexec/tank-relay/arman-vpn-core` |
| Configuration | `/etc/tank-relay/config.json` |
| Accounts, key, country state | `/var/lib/tank-relay/` |
| Dedicated account assignments | `/var/lib/tank-relay/country-accounts.json` |
| systemd unit | `tank-relay-proxy.service` |
| Service user | `root` |

The configuration and data directories are on the Linux filesystem. The
Windows-mounted source directory is never used for runtime credentials or
encryption keys.

## Installation

From the worktree with the current public installer:

```sh
sudo bash install.sh
```

The installer verifies a prebuilt Linux package, installs the manager and
Core, enables the unit and checks the service. Upgrades retain account data,
the encryption key and country assignments. Read [the migration guide](INSTALLATION.md#migration)
before upgrading from a version that shared accounts across countries.

## Account sign-in

`sudo tankrelay accounts add` starts a foreground, single-use upload listener
on TCP/8080, for at most 15 minutes. The Windows app reuses the existing
Mozilla WebChannel sign-in and transfers one application-encrypted native
Arman backup. Linux refreshes the token, requests a Guardian pass and saves
the verified credentials with the server's existing storage key.

The manager exposes a private local `account-manager.sock` in the data
directory to reload the individual country pools. Country controllers and SOCKS
listeners are not restarted. Updated-account credential caches are discarded.
No permanent public administration endpoint is added. Matching updated
binaries are required; a failed reload is not reported as transfer success.
See [ACCOUNTS.md](ACCOUNTS.md), [WINDOWS-LOGIN.md](WINDOWS-LOGIN.md),
[SECURITY.md](SECURITY.md) and
[Phase 5.1 validation](reports/PHASE5.1-REPORT.md). Real Mozilla sign-in and
public-VPS transfer remain unverified. Stop the service for account testing.
The CLI stops and restores an active service for confirmed account removal.

## Countries and listeners

Use the operator CLI:

```sh
sudo tankrelay countries
sudo tankrelay country-accounts free
sudo tankrelay enable germany
sudo tankrelay country-manager
sudo tankrelay test germany
sudo tankrelay disable germany
sudo tankrelay disable all
```

Assign one or more free accounts from menu **6**. **22. Country Manager**
shows priority and lets you assign or release accounts. A disabled country
keeps its accounts until you explicitly release them. Country changes briefly
interrupt active listeners while the CLI restarts the service.

Each listener binds to `127.0.0.1`. The fixed port mapping is documented in
[COUNTRIES-AND-PORTS.md](COUNTRIES-AND-PORTS.md). A failed country has its own
retry supervisor and does not cancel other country supervisors.

## Operations

```sh
sudo tankrelay status
sudo tankrelay accounts
sudo tankrelay logs
sudo tankrelay restart
sudo tankrelay update
sudo tankrelay uninstall
```

The no-argument command opens a monochrome menu. Option 21 changes the public
or LAN address used by the temporary account portal. Exiting the menu does not
stop the systemd service.

## Verification

```sh
systemctl is-active tank-relay-proxy.service
systemctl status tank-relay-proxy.service
systemctl cat tank-relay-proxy.service
ss -ltn
```

With no enabled countries, ports `9080` through `9129` remain closed. With an
enabled country, the listener only appears after Core obtains a usable account
pass and initializes that country's controller and upstream session. The retry
supervisor restores the listener after a later startup or listener failure;
other country supervisors continue independently. The controller also checks
the upstream session in the background and redials Mozilla after its keepalive
detects a dead connection, without waiting for a SOCKS client to reconnect.
The systemd unit is enabled at install and disables start-rate limiting, so
saved country selections are retried after reboot and repeated process startup
failures.
