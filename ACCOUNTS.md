# TANK Relay accounts

TANK Relay uses the existing Arman Core Firefox Account browser flow on the
Windows client, then transfers one native Arman account backup to Linux. The
full Windows VPN app keeps the signed-in account in its local store. The
focused portable login uses an isolated temporary Core store and removes that
store on normal close.

## Phase 5.1: Windows account transfer

1. Build/install matching Core and manager binaries on Linux, and use either
   the portable Windows login app or a matching full Windows desktop app with
   its local Core. Older installed server binaries do not acquire the bridge
   merely by updating source files.
2. Set the server address with `sudo tankrelay config set public-ip IP`, or
   choose **Add Firefox Account** in `sudo tankrelay` and enter the address when
   asked. The CLI stores it in the existing Core config.
3. Choose **Add Firefox Account** or run `sudo tankrelay accounts add`, then
   leave the terminal open. It prints a
   complete `http://IP:8080/upload/SESSION_ID` address and a temporary session
   password. Do not share or log either value.
4. In the portable app, enter the complete address, session password, Firefox
   account email and password, then choose **LOGIN AND TRANSFER ACCOUNT**. The
   password is held locally for this attempt and filled only into a trusted,
   top-level `accounts.firefox.com` or `accounts.mozilla.org` page. Mozilla
   handles submission. CAPTCHA, email codes and confirmation stay in the
   browser. The full Windows VPN app also offers **Send an account to TANK
   Relay** from Accounts and uses its existing browser sign-in flow.
 5. Wait for the server result. Linux refreshes the Mozilla token, requests a
   Guardian proxy pass, imports into Arman's native encrypted store, and asks
   the running manager to reload accounts. Only then is success acknowledged.

The portal is foreground and single-use, with a maximum 15-minute session. The
manager asks for an address the Windows client can reach. Use the server's LAN
address (for example `192.168.1.114`) when both devices are on the same network,
or its public address when the client connects over the internet. Entering `0`
cancels without changing config. The operator menu itself does not depend on
the systemd service.
Success, an authenticated import failure, Ctrl+C/SIGTERM or expiry closes its
listener; active handlers are drained before session buffers are cleared.
Wrong passwords and malformed requests do not consume the waiting session.
Run the command again for each additional account or after a failed import.

The manager reloads each country's account pool without restarting controllers or
SOCKS listeners. Existing credentials cached for updated accounts are discarded.
Importing the same email in a new session updates that account rather than
creating a second record. Existing account priority/enabled flags remain; a
new account is appended enabled. The server's `secret.key`, unrelated config,
other accounts and country state are not replaced. New accounts are free until
assigned. Review ownership with `sudo tankrelay country-manager`.

The transfer ZIP has `backup.json`, one `account.json`, and its OAuth credentials
in the existing Arman backup layout. It excludes the Firefox password, the
Windows `secret.key`, and local settings. The complete ZIP is application-
encrypted in transit; this is **not HTTPS**. See [SECURITY.md](SECURITY.md).

If storage succeeds but manager reload or acknowledgement fails, the account
may already exist on Linux even though the client reports failure. Inspect
`accounts list` before retrying; a new session can update the same email. An
import is not a transactional rollback of every filesystem write. Cancellation
before the persistence boundary is tested; cancellation after persistence
starts can leave a stored account.

The Phase 4 redirect-only design remains incompatible with the registered
Firefox WebChannel callback. The bridge does not change that callback: it
reuses the local app's browser flow instead. Synthetic checks and outstanding
real-world validation are recorded in
[Phase 5.1](reports/PHASE5.1-REPORT.md). Real Mozilla sign-in and a
Windows-to-public-VPS transfer have not been verified.

## فهرست و نگهداری حساب‌های موجود

```sh
sudo tankrelay accounts list
```

فهرست شامل ID، نام، وضعیت و سهمیه است؛ credential چاپ نمی‌شود. خواندن فهرست
فایل تنظیمات یا توکن‌ها را بازنویسی نمی‌کند. `tankrelay accounts` همان فهرست است.

برای انتخاب حساب‌های آزاد از گزینهٔ ۶ استفاده کنید. گزینهٔ ۲۲ حساب‌های هر کشور
را به‌ترتیب اولویت نشان می‌دهد. یک حساب فقط می‌تواند به یک کشور اختصاص داشته
باشد. قبل از حذف، حساب را از همان کشور آزاد کنید؛ برای آخرین حساب فعال، ابتدا
یک جایگزین بدهید یا کشور را غیرفعال کنید. غیرفعال‌سازی به‌تنهایی حساب را آزاد نمی‌کند.

آزمون حساب نیاز به توقف دستی سرویس دارد. برای حذف تأییدشده و تغییرات کشور،
ابزار مدیریت سرویس فعال را موقتاً متوقف می‌کند و دوباره به راه می‌اندازد.
افزودن حساب از پورتال نیازی به توقف سرویس ندارد.

```sh
sudo systemctl stop tank-relay-proxy.service
sudo tankrelay accounts test ACCOUNT_ID
# فقط برای حذف عمدی یک حساب؛ تأیید با تکرار دقیق ID:
sudo tankrelay accounts remove ACCOUNT_ID
sudo systemctl start tank-relay-proxy.service
```

`test` ایمیل را نیز می‌پذیرد؛ تطبیق مبهم رد می‌شود. این فرمان refresh استاندارد
Core را انجام می‌دهد، توکن تازه را رمز‌شده ذخیره می‌کند و از Guardian یک
ProxyPass و سهمیه می‌خواهد. رمز ذخیره‌شده و حساب‌های دیگر حفظ می‌شوند.
حتی اگر دریافت ProxyPass پس از refresh شکست بخورد، توکن تازه برای از دست نرفتن
refresh چرخیده نگه داشته می‌شود. این آزمون، خروجی کشور یا ترافیک SOCKS5 را اثبات
نمی‌کند. Ctrl+C/SIGTERM و مهلت دو دقیقه‌ای درخواست‌ها را لغو و قفل را آزاد می‌کنند.

قفل‌ها advisory هستند و بین manager و فرمان‌های جدید TANK Relay مشترک‌اند؛
Core مستقل یا ابزار قدیمی که این قفل را رعایت نمی‌کند نباید روی همین data dir
هم‌زمان اجرا شود. باینری نصب‌شده باید به نسخهٔ جدید به‌روزرسانی شده باشد.

## IP عمومی

```sh
sudo tankrelay config set public-ip YOUR_VPS_PUBLIC_IP
sudo tankrelay config get public-ip
```

جای `YOUR_VPS_PUBLIC_IP` آدرس واقعی VPS را وارد کنید. مقدار در
`/etc/tank-relay/config.json` ذخیره می‌شود؛ تغییر این فیلد فیلدهای دیگر را حفظ
می‌کند و سرویس را restart نمی‌کند. آدرس عمومی یا آدرس شبکهٔ محلیِ قابل‌دسترسی
از دستگاه ورود را وارد کنید. اعتبارسنجی نشانی تضمین دسترسی از اینترنت نیست.

The main manager can collect and save this address as part of **Add Firefox
Account** when it is not set. Enter `0` to cancel that operation without
starting the transfer portal.

Only the temporary upload portal binds publicly on TCP/8080. The provider
firewall, security group and any NAT port mapping must allow the Windows
client to reach it; TANK Relay does not modify them. Prefer an inbound rule
limited to the client IP and remove it when finished. CGNAT or missing provider
forwarding cannot be fixed merely by setting `public_ip`. This address is for
the app's encrypted transfer, not a browser OAuth callback or a web dashboard.

## Storage and encryption

- Account records live under `/var/lib/tank-relay/accounts/`.
- OAuth access and refresh tokens are encrypted with AES-256-GCM.
- Optional saved Firefox Account passwords are encrypted with AES-256-GCM.
- The 32-byte key is stored in `accounts/secret.key`, mode `0600`.
- Account files are mode `0600` in mode `0700` directories.
- Daily log files are kept under `/var/log/tank-relay/`, whose directory is
  mode `0700` after the manager initializes logging.
- Root owns the key and encrypted records so they remain available after reboot.
- Legacy plaintext token values are encrypted when read and migrated.
- If encrypted credentials exist but the key is missing, the store returns an
  error and does not silently generate a replacement key over them.

The data directory is on the Linux filesystem at `/var/lib/tank-relay`. Do
not move secrets to `/mnt/d` or another Windows-mounted WSL path: displayed
DrvFS modes do not prove Linux owner-only access.

## Backup and migration

Back up the complete `accounts/` directory, including `secret.key`, together
with `config.json` and `enabled-countries`. Keep backups owner-only. Restoring
encrypted account records without their matching key makes saved credentials
unreadable.

The installer makes a root-only backup before copying its recognized legacy
manager data. It retains the original data after migration. Conflicting
destination files are not overwritten.

Uninstall from either the release package or source installer requires typing
`UNINSTALL` and preserves the account directory and matching key by default.
Purge requires an explicit `--purge` request followed by separate `UNINSTALL`
and `PURGE` confirmations. The interactive menu offers both choices with the
same two-step purge confirmation.
