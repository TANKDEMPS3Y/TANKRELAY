# TANK Relay installation

## Release package installation

### Recommended: one command, no server-side build

```sh
sudo bash -c 'f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/TANKDEMPS3Y/TANKRELAY/main/install.sh -o "$f" && bash "$f"; rc=$?; rm -f "$f"; exit "$rc"'
```

Run `sudo tankrelay` afterwards. If curl is absent, first install it with
`sudo apt-get update && sudo apt-get install -y curl ca-certificates`.
Review the script before running it as root if desired. The public installer
detects AMD64/ARM64, resolves a release tag, downloads that tag's ready-built
archive and SHA256SUMS.txt over HTTPS, checks SHA-256 and archive paths,
and runs the packaged installer. Missing runtime utilities are installed through
apt. It never installs Go, clones source, compiles, or falls back to a build.
SHA-256 checks detect corruption; the release publisher remains trusted.

To select a specific release, download install.sh and run
`sudo env TANK_RELAY_VERSION=v1.0.26 bash install.sh`.
`bash install.sh --verify-only` downloads and checks without installing.
If using a previously cloned worktree, update its install.sh first; old copies
still contain the former source installer.

### Manual / offline package installation

Use the archive matching the server architecture. The package installer accepts
Ubuntu Server 22.04, 24.04, and 26.04 when its checked runtime requirements are
present. It requires systemd and Ubuntu packages `systemd`, `ca-certificates`,
`passwd`, `util-linux`, `coreutils`, `gawk`, `grep`, `iproute2`, and `tar`.
`curl` or `wget` is additionally needed for online update checks and downloads.

```sh
tar -xzf tank-relay-linux-amd64.tar.gz
cd tank-relay-linux-amd64
sudo ./install.sh
sudo tankrelay
```

On ARM64, extract `tank-relay-linux-arm64.tar.gz`. The installer checks
`/etc/os-release`, `uname -m`, both ELF machine IDs, package checksums, required
commands, trusted CA certificates, systemd unit syntax, private file modes,
and service health. It does not install shared glibc or OpenSSL dependencies:
the Go executables are built with `CGO_ENABLED=0` and are statically linked.

The former Ubuntu 22.04 failure came from a version gate hard-coded to accept
only `VERSION_ID=24.04`. That gate now accepts exactly `22.04`, `24.04`, and
`26.04`; unsupported distributions and Ubuntu versions still fail early.

## Maintainers only: source builds (not the public install path)

Build ready-to-upload AMD64 and ARM64 archives on your own build machine:

```sh
GO_BIN=/path/to/go bash packaging/linux/build-release.sh
```

Outputs: `dist/release/tank-relay-linux-amd64.tar.gz`,
`dist/release/tank-relay-linux-arm64.tar.gz`, and `dist/release/SHA256SUMS.txt`.
Upload all three to the same GitHub Release. This requires Go and Python only
on the maintainer's build machine, never on users' servers.
The old source installer is retained explicitly at
`scripts/install-from-source.sh` for development only.

## Installed layout

| Purpose | Path | Owner and mode |
|---|---|---|
| Operator CLI | `/usr/local/bin/tankrelay` | `root:root`, `0755` |
| Manager | `/usr/local/libexec/tank-relay/tank-relay` | `root:root`, `0755` |
| Core | `/usr/local/libexec/tank-relay/arman-vpn-core` | `root:root`, `0755` |
| Update source pointer | `/usr/local/libexec/tank-relay/source-dir` | `root:root`, `0644` in a root-owned `0755` directory |
| Service unit | `/etc/systemd/system/tank-relay-proxy.service` | `root:root`, `0644` |
| Config directory | `/etc/tank-relay/` | root:`root`, `0700` |
| Config file | `/etc/tank-relay/config.json` | root:`root`, `0600` |
| Runtime data | `/var/lib/tank-relay/` | root:`root`, `0700` |
| Log directory | `/var/log/tank-relay/` | root:`root`, `0700` |

The account store creates `/var/lib/tank-relay/accounts/secret.key` when
credentials are first stored. The key is mode `0600`; encrypted account
records are mode `0600` in owner-only directories.

## Service identity

The service runs as root, the administrator identity used for installation.
Installers do not create a separate service user or group. Upgrades preserve
config, account records, the matching encryption key, enabled countries, logs,
and migration backups while setting the runtime directories to root ownership.

## First start

نصب تازه با صفر کشور فعال شروع می‌شود و در این حالت listener کشور ندارد.
فرمان افزودن حساب در فاز ۵ یک پورتال موقتِ تک‌انتقال روی TCP/8080 باز می‌کند؛
ورود Mozilla در برنامهٔ ویندوز و انتقال رمز‌شدهٔ حساب از آن برنامه انجام می‌شود.
ترمینال را باز نگه دارید؛ مهلت session حداکثر ۱۵ دقیقه است.

```sh
sudo tankrelay
```

Choose **1. Add Firefox Account**. The same operation is available directly as
`sudo tankrelay accounts add`.

نصب تعاملی، اگر IP ذخیره‌شده‌ای موجود نباشد، IP عمومی VPS را می‌پرسد. ورودی
خالی یا نصب غیرتعاملی اجازه می‌دهد آن را بعداً تنظیم کنید. نصب مجدد مقدار
موجود را حفظ می‌کند. این تنظیم به‌تنهایی دسترسی ورودی فایروال/NAT را فراهم نمی‌کند.

```sh
sudo tankrelay config set public-ip YOUR_VPS_PUBLIC_IP
sudo tankrelay config get public-ip
```

نسخه‌های هماهنگ Core و manager روی Linux و برنامه و Core محلی روی Windows
لازم‌اند. برای Windows از بستهٔ مستقل portable استفاده کنید؛ برنامه به
Microsoft Edge WebView2 Runtime نیاز دارد. مراحل و محدودیت فایروال/NAT در
[WINDOWS-LOGIN.md](WINDOWS-LOGIN.md) و [ACCOUNTS.md](ACCOUNTS.md) هستند.
پذیرش واقعی Mozilla/CAPTCHA و انتقال از اینترنت عمومی جدا از تست‌های build و
GUI است و هنوز انجام نشده؛ وضعیت در
[گزارش فاز ۵.۱](reports/PHASE5.1-REPORT.md) ثبت می‌شود.

## Service verification

```sh
command -v tankrelay
test -x /usr/local/bin/tankrelay
test -x /usr/local/libexec/tank-relay/tank-relay
test -x /usr/local/libexec/tank-relay/arman-vpn-core
getent passwd tankrelay || getent passwd tank-relay
systemctl is-active tank-relay-proxy.service
systemctl is-enabled tank-relay-proxy.service
systemctl status tank-relay-proxy.service
systemctl cat tank-relay-proxy.service
systemd-analyze verify /etc/systemd/system/tank-relay-proxy.service
```

## Repeat installation

Running the public installer again downloads and replaces prebuilt binaries, refreshes the unit
and CLI, repairs directory modes, initializes only missing state, and
restarts the service. It retains account directories, encryption keys,
configuration, and country selection.

## Migration

The installer recognizes a legacy `arman-proxy-manager.service` only if its
unit refers to `/usr/local/libexec/arman-proxy-manager` or
`/var/lib/arman-proxy-manager`. It stops and disables that service before
copying state. Legacy data is backed up under `/var/backups/tank-relay/`. If
the destination data directory is empty, the legacy data is copied there. If the
destination already contains data, the copy is skipped and both trees are
preserved. Old data is retained after migration for verification.

An existing config at `/etc/tank-relay/config.json` is never overwritten. If
legacy and destination data conflict, both are kept and the installer reports
the conflict. It does not delete old account data or old keys.

The upstream Core installer also used `/opt/arman-vpn/user-data` and
`arman-vpn.service`. These paths are identified as upstream Core installations
and are not automatically removed by the manager installer. Inspect them
before manually migrating that service's account store; do not copy only
`accounts/` without its matching `accounts/secret.key`.

## Uninstall

Default uninstall requires typing `UNINSTALL`, stops and removes TANK Relay
executables, CLI, and unit, and preserves configuration, account records,
`accounts/secret.key`, country state, logs, and migration backups:

```sh
sudo tankrelay uninstall
```

To also erase TANK Relay state, use the explicit purge command and confirm the
`PURGE` prompt:

```sh
sudo tankrelay uninstall --purge
```

## WSL validation boundary

Ubuntu 24.04.5 under WSL2 on AMD64 has real local package/service lifecycle
evidence. The installer acceptance test also checks synthetic `os-release`
inputs for all three accepted Ubuntu version strings. This does not validate
native Ubuntu Server 22.04/26.04 or a native ARM64 install. The ARM64 archives
were cross-compiled and inspected on AMD64; their execution still needs a native
Ubuntu 22.04 ARM64 test host.
The historical Phase 4 rebuild and installed CLI smoke check are recorded in
[reports/PHASE4-REPORT.md](reports/PHASE4-REPORT.md). That installed-binary
evidence predates the bridge and does not validate Phase 5. Current source,
synthetic checks and remaining deployment limits are recorded in
[reports/PHASE5.1-REPORT.md](reports/PHASE5.1-REPORT.md) and
[reports/PHASE5.1-E2E.md](reports/PHASE5.1-E2E.md).
