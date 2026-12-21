# گزارش فاز ۵ — TANK Relay Account Bridge

تاریخ: ۲۰ دسامبر ۲۰۲۶. **وضعیت: پیاده‌سازی سورس و بررسی مصنوعی؛ پذیرش واقعی
Windows → VPS هنوز تکمیل نشده است.** این گزارش جایگزین ادعای نصب، ورود واقعی
یا build رابط Flutter نیست. گزارش‌های فاز ۳ و ۴ به‌عنوان سابقه حفظ شده‌اند.

این گزارش snapshot فاز ۵ پیش از تکمیل بستهٔ مستقل Windows است. نتیجه‌های تازهٔ
Flutter، race suite و بسته‌بندی portable در
[گزارش فاز ۵.۱](PHASE5.1-REPORT.md) ثبت می‌شوند و برای وضعیت جاری ملاک هستند.

## خروجی پیاده‌سازی

- `sudo tankrelay accounts add` به Core جدید dispatch می‌شود و پورتال تک‌بارمصرف
  foreground روی TCP/8080 می‌سازد؛ session حداکثر ۱۵ دقیقه است. آدرس کامل و
  گذرواژهٔ تصادفی موقت در همان ترمینال نمایش داده می‌شوند.
- صفحهٔ **Send an account to TANK Relay** در منوی Accounts برنامهٔ Windows:
  آدرس سرور، گذرواژهٔ session، ایمیل اختیاری و **Sign in with Mozilla**؛ متن‌های
  bridge انگلیسی و جهت صفحه LTR است. مرورگر WebView2 و جریان WebChannel موجود
  Arman استفاده می‌شوند؛ callback عمومی OAuth جدید فرض نشده است.
- password و CAPTCHA فقط در صفحهٔ Mozilla وارد می‌شوند. توکن‌های OAuth برای
  کارکرد bridge به سرور منتقل می‌شوند، اما Firefox password، کلید Windows
  و تنظیمات محلی در ZIP نیستند. حساب در store محلی Windows نیز باقی می‌ماند.
- export دقیقاً یک حساب در layout بومی ZIP Arman است: `backup.json`، رکورد
  `account.json` و credentials همان حساب. Linux از primitiveهای import/store
  موجود استفاده می‌کند؛ schema حساب جایگزین ساخته نشده است.
- انتقال با HKDF-SHA256، AES-256-GCM و proofهای HMAC-SHA256 از کتابخانه‌های Go
  انجام می‌شود. مقایسهٔ proof ثابت‌زمان است. ورودی‌ها از نظر طول، انقضا، تکرار،
  تعداد حساب و حدهای استخراج ZIP کنترل می‌شوند. تست‌ها بررسی عملکرد هستند؛
  audit مستقل رمزنگاری یا اثبات رسمی امنیت پروتکل انجام نشده است.
- Linux پیش از persistence، refresh توکن Mozilla و دریافت Guardian proxy pass
  را انجام می‌دهد؛ حساب با `secret.key` خود سرور ذخیره می‌شود.
- manager فعال از طریق socket خصوصی `account-manager.sock` با mode `0600`
  pool را reload می‌کند. credentials cache قبلی حذف می‌شود؛ runtime کشورها و
  SOCKS listenerها restart نمی‌شوند. manager صفرکشور نیز socket را ارائه می‌دهد.
- success فقط پس از import و، در صورت فعال‌بودن manager، تأیید reload است.
  شکست تأیید reload با `manager_reload_failed` گزارش می‌شود حتی اگر حساب قبلاً
  روی دیسک ذخیره شده باشد.

## lifecycle و محدودیت‌های عملیاتی

listener پس از موفقیت، شکست import احراز‌شده، لغو یا انقضا بسته می‌شود. هنگام
انقضا، پذیرش اتصال قبل از اتمام cleanup importer متوقف می‌شود. handlerهای فعال
پیش از پاک‌کردن bufferهای session تخلیه می‌شوند. گذرواژهٔ اشتباه یا درخواست
نامعتبر session منتظر را مصرف نمی‌کند؛ هر انتقال احراز‌شده یک session می‌خواهد.

timeoutها: import دو دقیقه، انتقال/نوشتن پاسخ سه دقیقه، response header کلاینت
۱۶۵ ثانیه، دریافت challenge پانزده ثانیه و API محلی Flutter چهار دقیقه.

import کاملاً transactional نیست: خطای storage/config/reload، گم‌شدن پاسخ یا
لغو پس از آغاز persistence می‌تواند حساب ذخیره‌شده باقی بگذارد. قبل از retry
فهرست حساب‌ها بررسی شود. session تازه برای همان ایمیل، حساب موجود را update
می‌کند. priority/enabled قبلی حفظ می‌شود؛ حساب تازه در انتها enabled اضافه می‌شود.

HTTP عمومی **TLS نیست**؛ payload حساب در سطح برنامه رمز می‌شود، اما metadata،
مسیر session و فیلدهایی مانند ایمیل پاسخ پنهان نیستند. فایروال/NAT تغییر نمی‌کند.
ترجیحاً TCP/8080 فقط برای IP کلاینت مجاز باشد. دستور تنظیم `public_ip` به‌تنهایی
CGNAT یا نبود port forwarding ارائه‌دهنده را رفع نمی‌کند.

فایل‌های موقت import در مسیر خصوصی زیر data dir در خروج عادی حذف می‌شوند؛
پاک‌سازی دیسک secure erase نیست و crash می‌تواند فایل باقی بگذارد. پاک‌کردن
بعضی bufferهای plaintext بهترین‌تلاش است؛ نسخه‌های runtime/string/swap تضمین
پاک‌شدن ندارند. جزئیات: [SECURITY.md](../SECURITY.md).

## ماتریس اعتبارسنجی

محیط: Windows میزبان و Ubuntu 24.04.5 / WSL2 AMD64؛ Go 1.27.5، PATH ابزارهای
Linux جدا از Windows. تمام حساب‌ها، HTTP پاسخ‌ها و importerهای آزمون مصنوعی‌اند.

| بررسی | وضعیت | شواهد / محدودیت |
|---|---|---|
| transfer صحیح و acknowledgement احراز‌شده | PASS مصنوعی با race detector | HTTP loopback و importer ساختگی؛ نه ورود واقعی |
| درخواست تکراری/هم‌زمان، session منقضی، گذرواژهٔ اشتباه و تلاش مجدد صحیح | PASS مصنوعی | تست‌های `internal/accountbridge` |
| malformed/oversized، response نامعتبر و schema ورودی | PASS مصنوعی | تست‌های عملکرد پروتکل و validation |
| lifecycle واقعی listener: موفقیت/خطا/لغو/انقضا، upload ناقص و cleanup | PASS مصنوعی، با race detector | تست تازهٔ importer درحال cleanup، دو خطای معتبر `Canceled`/`DeadlineExceeded` را می‌پذیرد؛ بسته‌شدن listener و انتظار برای handler همچنان الزامی است |
| export فقط یک حساب و حذف password/key/settings | PASS مصنوعی | `TestAccountBackupContainsOnlyOneAccountAndNoLocalPasswordKey` |
| رد multi-account، ZIP مبهم، تعداد/اندازهٔ زیاد و مسیر نامعتبر | PASS مصنوعی | تست‌های `TestBridge…` در service |
| refresh/Guardian و import بومیِ تکراری | PASS mock | `TestBridgeImportVerifiesAndPreservesNativeServerData`؛ بازکردن مجدد store و بررسی credentials رمز‌شده |
| حفظ حساب دیگر، server key، extensionها/order تنظیمات و country state | PASS mock | همان تست persistence؛ مقایسهٔ قبل و بعد |
| verification ناموفق/لغوشده، حذف temp و ننوشتن حساب | PASS mock | `TestBridgeImportFailureAndCancellationLeaveNoAccount`؛ فقط قبل از مرز persistence |
| control socket، reload و credentials تازه در pool | PASS مصنوعی | تست socket و `TestAccountPoolReloadReadsUpdatedStoredCredentials` |
| دو listener فعال DE/US پیش و پس از reload | PASS مصنوعی | `TestAccountReloadPreservesTwoActiveCountryListeners`؛ ترافیک مصنوعی و حفظ هویت runtime/listener، نه exit واقعی کشور |
| syntax نصب/CLI و dispatch ایزوله | PASS | `bash -n` و `scripts/test-tankrelay-cli.sh`؛ خروجی `PASS: portal dispatch, config dispatch, removal cancellation, no service restart` |
| `go vet ./...` | PASS نهایی | خروج بدون diagnostic و exit code صفر |
| suite کامل Go | PASS نهایی با overlay محیطی | تمام packageها پاس شدند؛ اجرای قبلی در `TestAnotherCopysTUNMakesItBusy` از `internal/desktop` شکست خورد، ولی تکرار نهایی بدون تغییر آن تست پاس شد |
| race متمرکز bridge/import/reload | PASS نهایی | پنج package بدون race؛ package فرمان Core با فیلتر حاضر test matching ندارد. اجرای میانی فقط assertion نوع خطای cancellation در تست تازهٔ انقضا FAIL شد؛ اصلاح و تکرار پاس شد |
| race کامل | FAIL | race در تست‌های service، tunservice و warp خارج از تغییرات bridge؛ فهرست زیر. این اجرا قبل از آخرین اصلاح lifecycle شروع شده بود؛ اجرای متمرکز نهایی جداگانه PASS است |
| اندازه‌گیری منابع پورتال | PASS مصنوعی | یک نمونهٔ ۲۰ثانیه‌ای؛ جدول زیر و [گزارش عملکرد](../PERFORMANCE-REPORT.md) |
| cross-build Core و manager: Linux AMD64/ARM64 و Windows AMD64 | PASS | شش باینری با `-mod=readonly` و `CGO_ENABLED=0`؛ نوع ELF/PE و SHA-256 بررسی شد؛ شامل Flutter نیست و اجرای native ARM64 انجام نشده |
| Dart format/analyze و Flutter Windows build | NOT TESTED / ابزار موجود نیست | `flutter` و `dart` در مسیرهای بررسی‌شدهٔ Windows/WSL پیدا نشدند |
| GUI، WebView2 و جهت/نمایش واقعی Windows | NOT TESTED | فقط بازبینی دستی سورس؛ screenshot یا اجرای GUI ادعا نمی‌شود |
| ورود واقعی Mozilla/CAPTCHA و refresh/Guardian واقعی | NOT TESTED | credential واقعی استفاده نشده است |
| انتقال end-to-end حساب واقعی Windows → VPS عمومی | NOT TESTED | تست loopback/mock جایگزین این مسیر نیست |
| دسترسی از اینترنت، NAT و فایروال ارائه‌دهنده | NOT TESTED | VPS و مسیر بیرونی بررسی نشده است |
| نصب و smoke test باینری‌های فاز ۵، reboot و اجرای ARM64 | NOT TESTED | نصب فاز ۴ تاریخی است؛ سرویس نصب‌شده برای این مرحله restart نشده است |

یک overlay موقت و خارج از مخزن فقط alias تست IPv6 را از `localhost` به
`ip6-localhost` عوض می‌کند. تست بدون overlay در
`TestDialUpstreamFollowsIPVersion` با رفتار resolver این WSL سازگار نیست؛ سورس
آن تست تغییر داده نشده است. نتیجهٔ PASS نهایی با overlay باید با همین قید
خوانده شود. failure تست desktop در اجرای قبلی جدا از این مشکل IPv6 است.

race کامل در این اجرا در تست‌های زیر گزارش شد؛ این فایل‌های آزمون و کدهای
WARP/TUN/connect/network بخشی از تغییرات bridge نیستند و برای سبزکردن suite
دستکاری نشده‌اند:

- `internal/service`: `TestConnectRetriesBeforePublishingFailure`،
  `TestWatchNetworkSeesAChange`، `TestWarpStopsWhenTunnelEndsWhileOff`،
  `TestWarpStopsOnNetworkChangeWhileOff`، `TestWarpDirectCheckForgetsStrikes`،
  `TestWatchBlamesServerWhenWarpCarries`.
- `internal/tunservice`: `TestALostAdapterIsReported`.
- `internal/warp`: `TestPickGateways`، `TestCheckGateways`، `TestPickSNI`.

در اجرای نهایی race متمرکز، `accountbridge` در 7.466s، `service` در 7.781s،
`proxy` در 1.384s و `cmd/arman-proxy-manager` در 1.704s پاس شدند. فرمان Core
در فیلتر نام فعلی test matching نداشت؛ این ردیف PASS یک تست جدید Core نیست.
`gofmt -l` روی فایل‌های Go مربوط خروجی نداشت و `git diff --check` نیز پاس شد.
در suite معمولی نهایی، `accountbridge` در 1.022s، `desktop` در 1.059s و
`service` در 78.897s پاس شدند؛ تمام packageهای دیگر نیز موفق بودند. عبور از
تست desktop در تکرار، failure قبلی آن را حذف یا علت قطعی آن را اثبات نمی‌کند.

## منابع: یک نمونهٔ مصنوعی

`TestPortalResourceFootprint` خود پورتال و client را روی loopback با importer
ساختگی اجرا کرد. مقادیر کل فرایند تست‌اند، نه باینری نصب‌شده یا Mozilla واقعی.
build/testهای دیگری هم‌زمان فعال بودند؛ نمونه benchmark کنترل‌شده نیست.

| مرحله | goroutine | HeapAlloc bytes | RSS KiB |
|---|---:|---:|---:|
| پیش از پورتال | ۲ | 243,040 | 9,376 |
| آغاز idle | ۴ | 214,696 | 10,668 |
| پایان idle | ۴ | 214,560 | 10,736 |
| پس از بسته‌شدن | ۲ | 245,456 | 15,484 |

- startup: **47.272 ms**.
- idle: **20.019 s**، CPU فرایند **0.000355 s ≈ 0.0018%**.
- انتقال مصنوعی **1 MiB** همراه بسته‌شدن: **123.718 ms**، CPU **0.136776 s**.
- listener پس از خروج قابل bind مجدد بود. RSS به مقدار اولیه برنگشت؛ peak RSS،
  shutdown مستقل، leak بلندمدت و مصرف ورود واقعی اندازه‌گیری نشده‌اند.

## بازتولید

در پوشهٔ `core`، با ابزارهای Linux:

```sh
go test -overlay /path/to/environment-overlay.json ./... -count=1
go vet ./...
go test -race ./internal/accountbridge ./internal/service ./internal/proxy \
  ./cmd/arman-vpn-core ./cmd/arman-proxy-manager \
  -run 'Test(Portal|Transfer|Bridge|AccountBackup|AccountPoolReload|AccountReload)' -count=1
go test -race -overlay /path/to/environment-overlay.json ./... -count=1
TANK_PORTAL_RESOURCE_SAMPLE=1 go test ./internal/accountbridge \
  -run TestPortalResourceFootprint -count=1 -v
```

برای هر target، `GOOS` و `GOARCH` مناسب و `CGO_ENABLED=0` تنظیم می‌شود:

```sh
go build -mod=readonly -o /path/to/target/ ./cmd/arman-vpn-core ./cmd/arman-proxy-manager
```

در ریشهٔ پروژه:

```sh
bash -n install.sh scripts/tankrelay scripts/test-tankrelay-cli.sh scripts/test-tankrelay-installed.sh
bash scripts/test-tankrelay-cli.sh
```

`scripts/test-tankrelay-installed.sh` در این مرحله اجرا نشده است. هیچ reset،
clean، discard، commit یا push انجام نشده؛ تغییرات قبلی حفظ شده‌اند.

## مسیر artifactها و ادامهٔ پذیرش

خروجی buildها در یک پوشهٔ محلی با زیرپوشه‌های `linux-amd64`، `linux-arm64` و
`windows-amd64` نگه‌داری شد. هر target شامل Core و manager
است؛ فایل Windows Core/manager، برنامهٔ Flutter نیست. Linuxها ELF static و
Windowsها PE32+ console x86-64 هستند. باینری‌ها debug info دارند و stripped
نیستند. آخرین تغییر پس از آغاز build فقط assertion تست و مستندات بود؛ سورس
اجرایی build با نسخهٔ نهایی این مرحله یکسان است.

فایل `SHA256SUMS.txt` کنار زیرپوشه‌های build ساخته شد. checksumها:

```text
bdd70744b6c474b5a591a70ac97687bedec9052c29134827419f23175dae3396  linux-amd64/arman-proxy-manager
71b4c9a2d8f8467300cd8833c3a6d4e255f597354178daae916797045d98866a  linux-amd64/arman-vpn-core
1ae4e5a93c226992ff0e67d883c2c7c23ca1760c5c439219c3ee6a0cb2ecadc9  linux-arm64/arman-proxy-manager
4b0aa6ca198e35a6e19d1e37e8dc36785a6f515fdcf7139d3ec08e53d4a30556  linux-arm64/arman-vpn-core
a0daa037b322b3ff6a7d600b14e056e05ff159042f31f205690fd9e2010b4f21  windows-amd64/arman-proxy-manager.exe
afe473678c679bcdba271c568f5fec2127840232f21842c4e937bf17084768b2  windows-amd64/arman-vpn-core.exe
```

اندازه‌ها به‌ترتیب جدول بالا: 17,812,001، 25,988,373، 16,566,742، 24,285,223،
17,848,320 و 22,256,640 bytes. buildها cross-compile هستند؛ نصب و اجرای تک‌تک
این artifactها در این مرحله ادعا نمی‌شود.

برای پذیرش نهایی لازم است: فراهم‌کردن Flutter/Dart و build/analyze Windows؛
اجرای GUI و ورود تعاملی Mozilla روی دستگاه خود کاربر؛ نصب هماهنگ نسخه‌ها و
انتقال واقعی از Windows به VPS با rule موقت TCP/8080؛ بررسی حساب، reload و
ترافیک پراکسی بدون restart؛ سپس بستن rule و بررسی cleanup. هیچ credential
واقعی نباید در گزارش، آرگومان، log یا repository قرار گیرد.
