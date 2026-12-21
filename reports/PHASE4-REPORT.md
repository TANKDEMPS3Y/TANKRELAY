# گزارش فاز ۴ TANK Relay

> این گزارش تاریخی است. فاز ۵ مسیر Windows Account Bridge را جایگزین طرح
> redirect-only کرده است؛ وضعیت فعلی در [گزارش فاز ۵](PHASE5-REPORT.md) است.
> مانع callback ثبت‌شده همچنان دربارهٔ طرح redirect-only صدق می‌کند.

تاریخ بررسی: ۲۰ دسامبر ۲۰۲۶ — **وضعیت کلی: BLOCKED؛ فاز ۴ کامل نشده است.**

## مانع قطعی در قرارداد فعلی OAuth

متادیتای عمومی رسمی Mozilla برای کلاینت مورد استفادهٔ Core:

```json
{"id":"5882386c6d801776","name":"Firefox","trusted":true,"image_uri":"","redirect_uri":"urn:ietf:wg:oauth:2.0:oob:oauth-redirect-webchannel"}
```

منبع: <https://oauth.accounts.firefox.com/v1/client/5882386c6d801776>

در کد رسمی سرور FxA، `validateClientDetails` مقدار `redirect_uri` را با URIهای
ثبت‌شده تطبیق دقیق می‌دهد. استثنای احتمالی loopback، که خود وابسته به تنظیمات
سرور است، اجازهٔ آدرس عمومی VPS را نمی‌دهد. نام این کلاینت **Firefox** است؛
رفتار کلاینت مجزای Mozilla VPN مدرک پذیرش callback برای این شناسه نیست.

- [کد authorization در Mozilla FxA](https://github.com/mozilla/fxa/blob/main/packages/fxa-auth-server/lib/routes/oauth/authorization.js)
- [قرارداد WebChannel](https://mozilla.github.io/ecosystem-platform/reference/webchannels)

ورود فعلی Arman در WebView تحت کنترل برنامه، پیام `fxaccounts:login` را
دریافت می‌کند و session را به Core می‌دهد. صفحهٔ عادی وب پس از رفتن به دامنهٔ
Mozilla نمی‌تواند این listener تزریق‌شده را نگه دارد یا پیام مرورگر را دریافت
کند. بنابراین redirect-only از `http://PUBLIC_IP:8080` با قرارداد ثبت‌شدهٔ فعلی
قابل تکمیل نیست. پورتال ظاهری یا callback فرضی ساخته نشده است.

پیش‌نیاز ادامه: قرارداد مورد تأیید Mozilla شامل client، redirect قابل استفاده
برای این محیط و مجوز scopeهای لازم VPN. داشتن IP عمومی یا یک client عمومی
معمولی به‌تنهایی کافی نیست. رمز یا CAPTCHA در TANK Relay دریافت/دور زده نمی‌شود.

## تغییرات انجام‌شده

- `public_ip` در config؛ سؤال نصب تعاملی فقط در صورت نبود مقدار قبلی؛
  `tankrelay config set public-ip IP` و `config get public-ip`.
- تغییر IP از طریق فایل موقت و rename امن Core؛ حفظ سایر فیلدها، اعداد بزرگ،
  ترتیب حساب‌ها و extensionهای ناشناخته؛ خطا روی config خراب بدون جایگزینی آن.
- `accounts list` همراه ID و بدون بازنویسی config یا token.
- `accounts remove ID` با تأیید دقیق CLI و حذف فقط هدف انتخاب‌شده.
- `accounts test ID|EMAIL` با refresh موجود Core، ذخیرهٔ رمز‌شده، درخواست
  ProxyPass و سهمیه؛ حفظ password، metadata و حساب‌های دیگر. توکن تازه حتی
  در صورت شکست مرحلهٔ بعدی نگه داشته می‌شود.
- قفل `.tank-accounts.lock` در data dir در طول عمر manager و نگهداری آفلاین؛
  قفل کوتاه `.tank-config.lock` برای startup و تغییرات تنظیمات. قفل‌ها با خروج
  فرایند آزاد می‌شوند؛ فایل قفل عمداً حذف نمی‌شود.
- `accounts add` با وضعیت BLOCKED و exit غیرصفر خاتمه می‌یابد. منو بعد از
  نمایش پیام قابل استفاده می‌ماند. هیچ HTTP listener شروع نمی‌شود.

آزمون و حذف هنگام اجرای manager رد می‌شوند. خود فرمان‌ها سرویس یا پراکسی‌ها
را متوقف/restart نمی‌کنند. نگهداری زندهٔ حساب‌ها پیاده‌سازی نشده است. این قفل‌ها
ابزارهای قدیمی یا Core مستقلی را که قفل را رعایت نمی‌کند هماهنگ نمی‌کنند؛ روی
data dir مشترک فقط نسخه‌های هماهنگ TANK Relay اجرا شوند.

## شبکه و استقرار

- IP موجود در `ip -brief address` می‌تواند نشانهٔ آدرس‌دهی مستقیم باشد؛ نبود
  IP عمومی روی NIC می‌تواند به NAT یک‌به‌یک یا NAT اشتراکی اشاره کند و به‌تنهایی
  تشخیص قطعی نیست. تأیید پنل/مستندات ارائه‌دهنده لازم است.
- در NAT، دسترسی ورودی `8080/TCP` به mapping مناسب ارائه‌دهنده یا روتر نیاز
  دارد. CGNAT معمولاً ورودی مستقیم نمی‌دهد؛ تنظیم آدرس `100.64.0.0/10` رد می‌شود.
- فایروال سیستم، security group و فایروال ارائه‌دهنده مستقل‌اند. هیچ‌کدام توسط
  این تغییرات اصلاح نمی‌شوند. تا رفع مانع OAuth listener پورتال وجود ندارد؛
  بسته‌بودن پورت `8080` در این نسخه خطای فایروال را ثابت نمی‌کند.
- اعتبارسنجی IP، مالکیت، route یا دسترسی واقعی اینترنت را ثابت نمی‌کند.
  تشخیص خودکار topology و آزمون مرورگر بیرونی انجام نشده است.
- نگاشت SOCKS5 روی `127.0.0.1:9080–9129` باقی است. HTTP مدیریتی دائمی، TLS،
  certificate، دامنه، reverse proxy و تونل SSH اضافه نشده‌اند.

## ماتریس بررسی این تغییرات

| بررسی | وضعیت | شواهد/محدودیت |
|---|---|---|
| متادیتای OAuth کلاینت فعلی | PASS | پاسخ واقعی endpoint عمومی Mozilla، بدون ورود یا credential |
| تست‌های متمرکز جدید | PASS | runlock، config management، CLI و CheckAccount در WSL |
| حفظ حساب دوم و metadata، توکن رمز‌شده، refresh چرخیده/ثابت | PASS mock | transport مصنوعی؛ بازکردن مجدد store و استفاده از AccountPool موجود |
| cancellation و timeout آزمون حساب و آزادشدن قفل | PASS mock | این‌ها تست پورتال نیستند |
| رد نگهداری هنگام اجرای manager و آزادشدن قفل پس از shutdown | PASS mock | `TestManagerExcludesAccountMaintenanceUntilShutdown`؛ تغییر IP بدون توقف runtime |
| حفظ تنظیمات ناشناخته و رد config خراب/قفل‌شده | PASS | مقایسهٔ فایل و round-trip |
| CLI افزودن مسدود، dispatch تنظیمات، لغو حذف و عدم restart | PASS mock | `bash scripts/test-tankrelay-cli.sh` |
| syntax اسکریپت نصب و CLI | PASS | `bash -n` |
| `go vet ./...` | PASS | روی کد فاز ۴ |
| build Core و manager برای Linux AMD64 و ARM64 | PASS | cross-build بدون CGO؛ اجرای native ARM64 انجام نشده |
| suite کامل | PASS با overlay محیطی | `go test -overlay /path/to/environment-overlay.json ./... -count=1`؛ همهٔ packageها پاس شدند |
| race کامل | FAIL | race detector در `internal/service` روی `TestWarpDirectCheckForgetsStrikes` و `TestWatchBlamesServerWhenWarpCarries` و در `internal/warp` روی `TestPickGateways` و `TestCheckGateways` race گزارش کرد. این تست‌ها و فایل‌های WARP تغییر فاز ۴ نیستند. |
| race متمرکز تغییرات فاز ۴ | PASS | `runlock`, `config`, `service` و CLI با الگوی نام تست‌های افزوده‌شده؛ هیچ race گزارش نشد |
| نصب فاز ۴ در WSL | PASS غیرتعاملی، دو بار | آخرین نصب مجدد باینری‌های واقعی buildشده از همین سورس؛ health check سرویس فعال را تأیید کرد؛ smoke test بعد از نصب، PID `14075` و checksum config و country state را بدون تغییر دید؛ پورت `8080` باز نبود |
| پورتال و callback واقعی، موفقیت و انقضای session ورود | BLOCKED | قرارداد redirect فعلی با VPS HTTP سازگار نیست؛ پیاده‌سازی نشده |
| ورود واقعی، CAPTCHA، account addition و ترافیک authenticated | BLOCKED | پورتال و حساب واقعی در دسترس نیست |
| mock lifecycle پورتال، persistence پس از ورود و چند ورود | NOT TESTED | پورتال ساخته نشده؛ تست ذخیره/refresh جایگزین آن نیست |
| startup، RSS، CPU، goroutine، shutdown و منابع پس از توقف پورتال | NOT TESTED | فرایند پورتال وجود ندارد؛ عدد صفر یا نتایج فاز ۳ به آن نسبت داده نمی‌شود |
| NAT، firewall ارائه‌دهنده و دسترسی مرورگر بیرونی | NOT TESTED | VPS/public IP واقعی و پورتال لازم است |
| سؤال تعاملی IP در نصب روی VPS | NOT TESTED | نصب حاضر stdin ترمینال نداشت؛ مسیر تنظیم و persistence در تست‌های Go بررسی شد |
| Ubuntu Server، reboot واقعی، ARM64 native | NOT TESTED | محیط فعلی WSL2 AMD64 است |

محیط: Ubuntu 24.04.5 زیر WSL2 و Go 1.27.5. نتیجهٔ mock به‌معنای پذیرش Mozilla
یا اتصال واقعی نیست. هیچ حساب واقعی وارد نشده و هیچ commit/push/reset/clean
انجام نشده است.

overlay فقط alias تست IPv6 را از `localhost` به `ip6-localhost` تغییر می‌دهد؛
سورس تست شبکه تغییر نکرده است. PATH به ابزارهای Linux محدود شد. اجرای نخست
suite به‌دلیل انتقال نادرست آرگومان `-overlay=...` از PowerShell اصلاً شروع
نشد؛ با فرم `-overlay PATH` اصلاح و suite کامل با موفقیت اجرا شد.

فرمان‌های بازتولید در پوشهٔ `core` (overlay فقط برای محیط WSL حاضر):

```sh
go test -overlay /path/to/environment-overlay.json ./... -count=1
go test -race -overlay /path/to/environment-overlay.json ./... -count=1
go vet ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /path/to/amd64/ ./cmd/arman-vpn-core ./cmd/arman-proxy-manager
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /path/to/arm64/ ./cmd/arman-vpn-core ./cmd/arman-proxy-manager
```

اجرای کامل race برای مشاهدهٔ raceهای ثبت‌شده:

```sh
go test -race -overlay /path/to/environment-overlay.json ./... -count=1
```

اجرای متمرکز race که پاس شد:

```sh
go test -race ./internal/runlock ./internal/config ./internal/service -run 'Test(LockAcrossProcessesAndExitRelease|Management|PublicIP|CheckAccount|ManagerExcludesAccountMaintenanceUntilShutdown)' -count=1
go test -race ./cmd/arman-vpn-core -run 'Test(AccountListReadOnlyAndRemovePreservesOtherAccount|RemoveAccountRefusesBusyRuntimeOrConfigBeforeDeleting|EmptyMaintenanceFlagsNeverStartDaemon)' -count=1
```

در ریشهٔ پروژه، `bash scripts/test-tankrelay-cli.sh` تست CLI ایزوله است؛
`sudo bash scripts/test-tankrelay-installed.sh` smoke test نصب فعال است و PID
سرویس و فایل‌های config/state را پیش و پس از فرمان‌ها مقایسه می‌کند.

در اجرای آخر، نصب مجدد با buildهای همان روز تمام شد و سپس smoke script این
خروجی را داد:

```text
PASS: blocked add/menu, list, IP validation, maintenance exclusion; manager PID 14075 unchanged; config/state unchanged; no listener on 8080
```
