# TANK Relay command reference

The primary command is `tankrelay`. Run it with no arguments for the
monochrome terminal menu. Closing the menu returns to the shell and leaves the
systemd service running.

## Commands

```sh
sudo tankrelay status
sudo tankrelay version
sudo tankrelay accounts
sudo tankrelay accounts list
sudo tankrelay accounts add
sudo tankrelay config get public-ip
sudo tankrelay config set public-ip YOUR_VPS_PUBLIC_IP
sudo tankrelay countries
sudo tankrelay country-manager
sudo tankrelay country-accounts list
sudo tankrelay country-accounts free
sudo tankrelay country-accounts assigned DE
sudo tankrelay country-accounts assign DE ID1,ID2
sudo tankrelay country-accounts unassign DE ID2
sudo tankrelay enable germany
sudo tankrelay enable US ID3,ID4
sudo tankrelay test germany
sudo tankrelay disable germany
sudo tankrelay disable all
sudo tankrelay logs
sudo tankrelay restart
sudo tankrelay update
sudo tankrelay repair
sudo tankrelay uninstall
```

`tankrelay test COUNTRY` first checks the loopback listener, then makes a real
HTTPS request through it and reports the observed exit IP and country. It
requires a valid account, working upstream, Internet access, CA certificates,
and `ipinfo.io` availability. An open local port alone is not reported as a
successful proxy test.

## Dedicated country accounts

Menu **6** lists free enabled accounts. Enter a comma-separated list of
numbers, **A** to import and refresh, or **0** to cancel. Existing assignments
can be reused with Enter. Use **22** to add or release accounts, including for
disabled countries. A country must retain at least one enabled account while
enabled. Disable it first to release its last account. Release keeps the
stored credentials. Disable preserves all assignments.

In scripts, pass actual IDs from `country-accounts free` instead of menu
numbers. The columns are ID, display name, country or `free`, account status,
and enabled flag, separated by tabs. The order of assigned IDs sets failover
priority. A non-interactive `enable COUNTRY` reuses saved assignments and
fails when there is no enabled account for that country.

## Service operations

`accounts add` opens a foreground, single-use encrypted upload portal on
TCP/8080 for at most 15 minutes. Keep the terminal open and use its complete
address and temporary password in the Windows or Android app's TANK Relay account
transfer screen. Ctrl+C cancels it. The portal does not receive Firefox
passwords, modify firewall rules, or restart the service. Import success is
reported after server verification, native storage and live account reload.
See [ACCOUNTS.md](ACCOUNTS.md) for setup, failures and validation limits.

Stop the manager manually for `accounts test ID|EMAIL`. `accounts remove ID`
requires an exact ID confirmation and rejects assigned accounts. Confirmed
deletion and country changes temporarily stop and restore an active service,
interrupting all listeners. A stopped service stays stopped. If a restart
fails, check saved assignments and service logs before retrying.

```sh
sudo systemctl start tank-relay-proxy.service
sudo systemctl stop tank-relay-proxy.service
sudo systemctl restart tank-relay-proxy.service
sudo systemctl status tank-relay-proxy.service
sudo journalctl -u tank-relay-proxy.service -f
```

Country choices are stored in `/var/lib/tank-relay/enabled-countries` and
restored after service restart. `disable all` persists an empty selection.

For release-package installs, `update` downloads the latest architecture-
matched Linux package and release checksum from GitHub, verifies SHA-256, then
runs the package installer. If a matching archive is in the current directory
or `dist/release/`, include a matching `SHA256SUMS.txt` beside it. `repair`
reinstalls a local package or downloads the latest one. Both commands check
the archive and extracted files before installation and require no compiler.

## SOCKS5 endpoints

All endpoints bind to `127.0.0.1`. Country-to-port mapping is fixed and
documented in [COUNTRIES-AND-PORTS.md](COUNTRIES-AND-PORTS.md). If SOCKS
username/password values are configured in `/etc/tank-relay/config.json`,
clients must use them. Country listeners are not bound to a public interface.

For remote DNS, send hostnames through SOCKS5, e.g.
`curl --proxy socks5h://127.0.0.1:9080 https://example.com/`. Disable automatic
direct connections in the client. Port 53 is refused. See [SECURITY.md](SECURITY.md)
for supported TCP and UDP ports.

The default `proxy.upstream_connections` is `1`. When two tunnels overlap on
HTTP/2, a second session can be opened for subsequent requests. The relay
releases it after 90 seconds of inactivity. To keep a single connection, set
`proxy.disable_relay_burst` to `true` in `/etc/tank-relay/config.json` and
restart the service. Values of `upstream_connections` above one select a fixed
pool per country and use additional memory and sockets even when idle.

## Menu

```text
ACCOUNT MANAGEMENT: 1 Add, 2 List, 3 Remove, 4 Check status
COUNTRY MANAGEMENT: 5 List, 6 Enable, 7 Disable, 8 Disable all, 22 Country Manager
SOCKS5 MANAGEMENT: 9 Active proxies, 10 Test exit, 11 Proxy information
SERVICE MANAGEMENT: 12 Status, 13 Start, 14 Stop, 15 Restart, 16 Logs
APPLICATION MANAGEMENT: 17 Check updates, 18 Update, 19 Repair, 20 Uninstall
                        21 Change account portal IP
0 Exit
```

Menu actions are numbered, monochrome, and use normal line input; there are no
terminal-size, graphical, or animation requirements. Invalid and empty choices
are reported. After an operation or ordinary error the menu remains open.
Ctrl+C cancels the foreground operation and returns to the manager. Exiting the
manager exits only the CLI process; systemd keeps the proxies independent of
the SSH session. Active-country status is based on currently listening
loopback ports. An enabled country can have no listener while account or
upstream recovery is in progress.

Uninstall through menu item 20 or `sudo tankrelay uninstall` requires typing
`UNINSTALL`; configuration, account records, the matching encryption key,
country state, and logs remain. Purging also requires an explicit
`sudo tankrelay uninstall --purge` request and a separate `PURGE` confirmation.
