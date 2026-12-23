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
`sudo env TANK_RELAY_VERSION=v1.0.28 bash install.sh` once that tag is published.
`bash install.sh --verify-only` downloads and checks without installing.
If using a previously cloned worktree, update its install.sh first; old copies
still contain the former source installer.

### Manual / offline package installation

Use the archive matching the server architecture. The package installer accepts
Ubuntu Server 22.04, 24.04, and 26.04 when its checked runtime requirements are
present. It requires systemd and Ubuntu packages `systemd`, `ca-certificates`,
`passwd`, `util-linux`, `coreutils`, `gawk`, `grep`, `iproute2`, and `tar`.
`flock` is provided by `util-linux`. `curl` or `wget` is additionally needed
for online update checks and downloads. Obtain `SHA256SUMS.txt` from the same
trusted release and keep it beside the archive for local updates and repairs.

```sh
grep '  tank-relay-linux-amd64\.tar\.gz$' SHA256SUMS.txt | sha256sum -c - &&
  tar -xzf tank-relay-linux-amd64.tar.gz &&
  cd tank-relay-linux-amd64 &&
  sudo ./install.sh &&
  sudo tankrelay version &&
  sudo tankrelay
```

On ARM64, replace `amd64` with `arm64` throughout. The installer checks
`/etc/os-release`, `uname -m`, both ELF machine IDs, package checksums, required
commands, trusted CA certificates, systemd unit syntax, private file modes,
and service health. It does not install shared glibc or OpenSSL dependencies:
the Go executables are built with `CGO_ENABLED=0` and are statically linked.

The former Ubuntu 22.04 failure came from a version gate hard-coded to accept
only `VERSION_ID=24.04`. That gate now accepts exactly `22.04`, `24.04`, and
`26.04`; unsupported distributions and Ubuntu versions still fail early.

### Local upgrade from 1.0.26

Back up `/etc/tank-relay/` and `/var/lib/tank-relay/` together. Close the old
menu and run these commands in the directory containing the **1.0.28** archive
and its trusted `SHA256SUMS.txt`. The 1.0.26 CLI needs a separate checksum
check for local updates. On ARM64, replace `amd64` with `arm64` below.

```sh
grep '  tank-relay-linux-amd64\.tar\.gz$' SHA256SUMS.txt | sha256sum -c - &&
  sudo tankrelay update &&
  sudo tankrelay version &&
  sudo tankrelay country-accounts list
```

Check that the version reads `1.0.28` and reopen `sudo tankrelay` for the new
menu. Review the [migration rules](#migration) before enabling more countries.

## Maintainers only: source builds (not the public install path)

Build ready-to-upload AMD64 and ARM64 archives on your own build machine:

```sh
GO_BIN=/path/to/go bash packaging/linux/build-release.sh
```

Outputs: `dist/release/tank-relay-linux-amd64.tar.gz`,
`dist/release/tank-relay-linux-arm64.tar.gz`, and `dist/release/SHA256SUMS.txt`.
For the complete 1.0.28 set, put the Windows ZIP and Android APK from
[v1.0.26](https://github.com/TANKDEMPS3Y/TANKRELAY/releases/tag/v1.0.26)
in `dist/`. For each file the builder prefers a copy in `dist/release-upload/`
if present. Both files must match `packaging/linux/login-1.0.26.sha256`.
Run the following on the maintainer's build machine:

```sh
export TANK_RELAY_RELEASE_DIR="$PWD/dist/release-1.0.28" TANK_RELAY_INCLUDE_LOGIN=1
GO_BIN=/path/to/go bash packaging/linux/build-release.sh
bash scripts/validate-release.sh
```

To exercise the ARM64 binaries on AMD64, set `TANK_RELAY_QEMU_ARM64` to the
path to `qemu-aarch64-static` before validation. With the same release
directory exported, `bash scripts/test-tankrelay-menu.sh` tests the installed
menu, update and repair in a temporary root. Set `TANK_RELAY_PREVIOUS_RELEASE_DIR`
to the directory containing the trusted 1.0.26 archives and checksums when
running `bash scripts/test-tankrelay-package.sh` to include upgrade testing.

The builder checks both client hashes and includes them in the same release
checksum file as the two Linux packages. All five files belong together.
Go and Python are required only on the build machine.
The old source installer is retained explicitly at
`scripts/install-from-source.sh` for development only.

## Installed layout

| Purpose | Path | Owner and mode |
|---|---|---|
| Operator CLI | `/usr/local/bin/tankrelay` | `root:root`, `0755` |
| Manager | `/usr/local/libexec/tank-relay/tank-relay` | `root:root`, `0755` |
| Core | `/usr/local/libexec/tank-relay/arman-vpn-core` | `root:root`, `0755` |
| Package manifest | `/usr/local/libexec/tank-relay/package-manifest.json` | `root:root`, `0644` |
| Service unit | `/etc/systemd/system/tank-relay-proxy.service` | `root:root`, `0644` |
| Config directory | `/etc/tank-relay/` | root:`root`, `0700` |
| Config file | `/etc/tank-relay/config.json` | root:`root`, `0600` |
| Runtime data | `/var/lib/tank-relay/` | root:`root`, `0700` |
| Account assignments | `/var/lib/tank-relay/country-accounts.json` | `root:root`, `0600` once created |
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

Choose **6. Enable Country** and select one or more free accounts. **A**
starts a new transfer, also available from **1. Add Firefox Account** or
`sudo tankrelay accounts add`. Review assignments in **22. Country Manager**.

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

Back up `/var/lib/tank-relay/` and `/etc/tank-relay/` before upgrading. On the
first start with a legacy country list and no `country-accounts.json`, the
manager assigns enabled accounts in priority order to the previously enabled
countries in turn. With DE, US and three accounts, DE gets the first and third,
US the second. Countries without an enabled account are disabled. Check
`sudo tankrelay country-accounts list` and `sudo tankrelay countries` after
upgrading. Keep the assignments file with your backups. A damaged file stops
restoration until repaired; the relay never falls back to sharing accounts.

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
