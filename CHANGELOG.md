# Changelog

## TANK Relay 1.0.28 — Dedicated country accounts and Arman Core performance

- Menu **6** shows only free enabled accounts and accepts multiple numbers or
  **A** to import one. **22. Country Manager** shows assignments in priority
  order and supports adding, releasing and moving accounts between countries.
- Isolated pass acquisition, quota failover and active-account state per country.
  Disabling preserves ownership. Release an account before deleting it. On
  upgrade, previously shared accounts are distributed in order across enabled
  countries; countries left without an enabled account are disabled.
- Added bounded same-country HTTP/2 CONNECT measurements, a 30-minute selection
  cache and reuse of the winning connection. Overlapping SOCKS5 transfers can
  use a temporary second session. Upload buffers are allocated on first write.
- Limited country TCP and UDP to supported upstream ports. A failed request
  stays closed. Use remote DNS in the client (`socks5h`).
- Checked local and downloaded update/repair archives and their extracted files
  before execution. Public server installs use prebuilt AMD64 or ARM64 binaries.
  The 1.0.26 Windows and Android sign-in apps remain compatible.

## TANK Relay 1.0.27 — Local preview

- Gave each country exclusive ownership of its assigned accounts, with a
  Country Manager for assigning, removing, and adding accounts.
- Added a regression check that a country SOCKS5 listener fails closed when
  its upstream rejects a tunnel instead of opening a direct connection.
- Kept public VPS installation and updates on verified prebuilt packages; the
  installer does not compile on the server.

## TANK Relay Phase 6 — Ubuntu packages and terminal manager

- Added AMD64 and ARM64 Linux release packages for Ubuntu 22.04, 24.04, and
  26.04, with architecture and package checksum validation.
- Replaced the short command menu with a numbered monochrome manager for
  account, country, SOCKS5, service, update, repair, and uninstall operations.
- Added a real HTTPS-through-SOCKS5 check that reports the observed exit IP and
  country, and kept listeners restricted to loopback.
- Added confirmed data-preserving uninstall and a separate confirmed purge for
  release-package and source installs.
- Recorded Go, menu, installer gate, and staged package lifecycle evidence.
  Native Ubuntu Server and native ARM64 runtime validation remain pending.

## TANK Relay Phase 5.1 — Windows Relay Login

- Added a focused Windows 10/11 AMD64 portable Flutter application with four
  fields and one login-and-transfer action.
- Added a login-only Core mode with a random authenticated loopback API and
  parent-stdin lifetime; it does not start VPN or desktop system hooks.
- Reused the Mozilla WebChannel browser flow, with a temporary WebView2 profile
  and password fill restricted to trusted top-level Mozilla account origins.
- Added account transfer through the existing encrypted one-account Arman ZIP,
  plus native retry cleanup and a portable build/manifest validation script.
- See `WINDOWS-LOGIN.md`, `reports/PHASE5.1-REPORT.md` and
  `reports/PHASE5.1-E2E.md` for build evidence and genuine-network limitations.

## TANK Relay Phase 5 — Account Bridge (synthetic validation)

- Replaced the blocked add command with a foreground, single-use TCP/8080
  encrypted upload portal, with cancellation and a maximum 15-minute session.
- Added the English Windows bridge screen using Mozilla's existing local
  browser/WebChannel flow; no Firefox password is sent to the Linux portal.
- Exported one account using the native Arman ZIP layout, excluding its
  password, client key and settings; added bounded ZIP validation.
- Added HKDF-SHA256/AES-256-GCM transfer and challenge/result proofs through
  established Go libraries, with synthetic protocol and lifecycle tests.
- Added server token refresh/Guardian verification, native encrypted storage
  and live account-pool reload without restarting country listeners.
- Recorded validation and outstanding Windows GUI, real-auth and public-VPS
  checks in `reports/PHASE5-REPORT.md`. Earlier phase evidence remains historical.

## TANK Relay Phase 4 — بخش‌های مستقل؛ ورود BLOCKED

- ذخیرهٔ IP عمومی در نصب و فرمان‌های `config get/set public-ip` با حفظ فیلدهای دیگر.
- فهرست حساب‌ها همراه ID، حذف هدفمند و آزمون refresh/ProxyPass حساب‌های موجود.
- قفل بین‌فرایندی برای جداسازی نگهداری حساب از manager؛ آزمون و حذف نیازمند
  توقف قبلی سرویس‌اند و خودشان restart انجام نمی‌دهند.
- تست‌های mock برای حفظ حساب دوم، refresh و بازیابی، رمزگذاری، لغو/timeout،
  قفل و عدم بازنویسی تنظیمات؛ شواهد در `reports/PHASE4-REPORT.md`.
- تأیید callback رسمی WebChannel کلاینت Firefox؛ `accounts add` وضعیت BLOCKED
  را گزارش می‌کند. پورتال HTTP، callback وب و سنجش منابع آن پیاده‌سازی نشده‌اند.

## TANK Relay Phase 3

- Rebranded the server product, installer, operator CLI, systemd unit, and
  installation documents as TANK Relay.
- Added an idempotent source installer that builds the actual Core and
  multi-country manager binaries.
- Added the restricted `tank-relay` system account and
  `tank-relay-proxy.service` with hardened filesystem and capability settings.
- Split `/etc/tank-relay/config.json` from private account and runtime data in
  `/var/lib/tank-relay`.
- Added local `tankrelay` commands and a monochrome terminal menu.
- Corrected the installer health check to cover all ports 9080–9129 and
  placed the administrative update source pointer in a root-owned directory.
- Delayed country listener creation until account pass acquisition and Core
  controller initialization succeed; added startup-cancellation and independent
  supervisor recovery fixtures.
- Added a backup-first, no-overwrite migration path for the former
  `arman-proxy-manager` installation.
- Added WSL installation validation, service lifecycle, and installed-binary
  performance evidence.
- Kept the existing fixed country port mapping, per-country supervisors,
  encrypted account store, and upstream Core module paths.

## TANK Relay Phase 2

- Added the multi-country manager, independent country retries, local fixture
  integration tests, resource profiling, and account-store encryption.
