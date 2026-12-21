# Install TANK Relay on Ubuntu Server

Choose the release archive that matches the server's CPU architecture:

- `tank-relay-linux-amd64.tar.gz` for `x86_64`
- `tank-relay-linux-arm64.tar.gz` for `aarch64`

The archive contains the manager, Arman VPN Core, a systemd service, the
`tankrelay` operator command, the default Core config, and the country/port
map. The installed service does not require Go.

Verify the downloaded archive against `dist/release/SHA256SUMS.txt`, then:

```sh
tar -xzf tank-relay-linux-amd64.tar.gz
cd tank-relay-linux-amd64
sudo ./install.sh
sudo systemctl status tank-relay-proxy.service
sudo tankrelay status
```

Use the `arm64` archive and directory on ARM64. The installer checks that both
ELF binaries match the running host before changing the service.

The installer accepts exactly Ubuntu 22.04, 24.04, and 26.04 with systemd. It
checks for the Ubuntu `systemd`, `ca-certificates`, `passwd`, `util-linux`,
`coreutils`, `gawk`, `grep`, `iproute2`, and `tar` runtime packages. The 22.04
failure was an installer version gate that previously admitted only 24.04; the
gate and its staged tests now cover all three requested versions. Package
lifecycle ran on Ubuntu 24.04.5 under WSL2 AMD64, not native Ubuntu Server.
ARM64 archives were cross-compiled and inspected on AMD64; native ARM64
installation and runtime testing have not been performed. See
`BUILD-REPORT.md` for the validation scope.

## First start

The service runs as root, matching the administrator identity used for
installation; no separate service account is created. It creates
private directories at `/etc/tank-relay`, `/var/lib/tank-relay`, and
`/var/log/tank-relay`. All countries start disabled. No port from 9080 through
9129 should listen until a country has been enabled and its account pass is
ready. Country listeners bind to loopback.

The temporary one-use transfer portal remains off. Run
`sudo tankrelay accounts add` in the foreground only when transferring an
account; it opens the temporary TCP/8080 listener for at most 15 minutes.
Review `ACCOUNTS.md` and `SECURITY.md` before using it.

Set the intended public server address when preparing an account transfer:

```sh
sudo tankrelay config set public-ip YOUR_SERVER_IP
```

This setting does not open a firewall or provider security-group rule.

## Upgrade

Extract the replacement architecture-matched archive and run `sudo ./install.sh`
from its directory. Existing config, account records, `accounts/secret.key`,
country selection, and logs are retained. Existing runtime data is changed to
root ownership for the root service. If legacy
`/var/lib/arman-proxy-manager` data exists and the TANK Relay data directory is
empty, the installer makes a root-only backup before copying it.

Package installations update by installing a new archive; `tankrelay update`
does not build source code.

## Remove

```sh
sudo ./uninstall.sh
```

This asks for the exact word `UNINSTALL`, then disables the service and removes
its executables and unit while retaining config, account data, keys, country
state, logs, and backups. For complete data removal, use the explicit command
`sudo ./uninstall.sh --purge`, confirm `UNINSTALL`, then separately confirm
`PURGE`.
