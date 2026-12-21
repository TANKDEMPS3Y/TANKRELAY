# TANK Relay command reference

The primary command is `tankrelay`. Run it with no arguments for the
monochrome terminal menu. Closing the menu returns to the shell and leaves the
systemd service running.

## Commands

```sh
sudo tankrelay status
sudo tankrelay accounts
sudo tankrelay accounts list
sudo tankrelay accounts add
sudo tankrelay config get public-ip
sudo tankrelay config set public-ip YOUR_VPS_PUBLIC_IP
sudo tankrelay countries
sudo tankrelay enable germany
sudo tankrelay disable germany
sudo tankrelay disable all
sudo tankrelay test germany
sudo tankrelay logs
sudo tankrelay restart
sudo tankrelay update
sudo tankrelay uninstall
```

`tankrelay test COUNTRY` first checks the loopback listener, then makes a real
HTTPS request through it and reports the observed exit IP and country. It
requires a valid account, working upstream, Internet access, CA certificates,
and `ipinfo.io` availability. An open local port alone is not reported as a
successful proxy test.

## Service operations

`accounts add` opens a foreground, single-use encrypted upload portal on
TCP/8080 for at most 15 minutes. Keep the terminal open and use its complete
address and temporary password in the Windows app's TANK Relay account
transfer screen. Ctrl+C cancels it. The portal does not receive Firefox
passwords, modify firewall rules, or restart the service. Import success is
reported after server verification, native storage and live account reload.
See [ACCOUNTS.md](ACCOUNTS.md) for setup, failures and validation limits.

`accounts test ID|EMAIL` and `accounts remove ID` still require manually
stopping the manager. They never stop/restart it themselves. Removal requires
an exact ID confirmation.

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
or `dist/release/`, it can be installed locally. `repair` reinstalls a local
matching package or downloads the latest one. Source installs rebuild from the
recorded worktree; Go must be on sudo's PATH:

```sh
sudo env GO_BIN=/path/to/go tankrelay update
```

## SOCKS5 endpoints

All endpoints bind to `127.0.0.1`. Country-to-port mapping is fixed and
documented in [COUNTRIES-AND-PORTS.md](COUNTRIES-AND-PORTS.md). If SOCKS
username/password values are configured in `/etc/tank-relay/config.json`,
clients must use them. Country listeners are not bound to a public interface.

## Menu

```text
ACCOUNT MANAGEMENT: 1 Add, 2 List, 3 Remove, 4 Check status
COUNTRY MANAGEMENT: 5 List, 6 Enable, 7 Disable, 8 Disable all
SOCKS5 MANAGEMENT: 9 Active proxies, 10 Test exit, 11 Proxy information
SERVICE MANAGEMENT: 12 Status, 13 Start, 14 Stop, 15 Restart, 16 Logs
APPLICATION MANAGEMENT: 17 Check updates, 18 Update, 19 Repair, 20 Uninstall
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
