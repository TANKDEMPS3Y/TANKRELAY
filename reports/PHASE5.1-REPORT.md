# گزارش فاز ۵.۱ — TANK Relay Login ویندوز

تاریخ: ۲۱ دسامبر ۲۰۲۶

## دامنه و وضعیت پذیرش

این فاز برنامهٔ مستقل portable برای Windows 10/11 AMD64، Core محدود به login،
ورود Mozilla با WebChannel و انتقال رمز‌شدهٔ یک حساب را به جریان قبلی اضافه
می‌کند. این گزارش build و تست محلی را از پذیرش Mozilla و VPS عمومی جدا می‌کند.
ورود واقعی، CAPTCHA، VPS عمومی، restart و انتقال دو حساب هنوز انجام نشده‌اند؛
جزئیات E2E در [گزارش پذیرش واقعی](PHASE5.1-E2E.md) آمده‌اند.

## پیاده‌سازی تحویل‌شده

- برنامهٔ Flutter با ورودی مستقل `lib/relay_main.dart` و چهار فیلد انگلیسی LTR:
  upload URL، گذرواژهٔ session، Firefox email و Firefox password؛ دکمهٔ اصلی
  **LOGIN AND TRANSFER ACCOUNT**.
- Core با آرگومان محدودکنندهٔ `-relay-login`، دادهٔ موقتِ مختص تلاش، API
  احرازشده روی loopback و خاموش‌شدن متصل به stdin والد. حالت login، VPN، TUN،
  WARP، updater یا hookهای desktop را آغاز نمی‌کند.
- حساب محلی این ابزار در Core profile موقت خود نگه‌داری می‌شود و در خروج عادی
  پاک‌سازی می‌شود؛ برای نگه‌داشتن حساب در store برنامهٔ کامل Windows باید از
  Accounts flow همان برنامه استفاده شود.
- Firefox password فقط در حافظهٔ تلاش نگه داشته می‌شود و script یک‌بارمصرف آن
  فقط روی صفحهٔ top-level و origin مجاز Mozilla اجرا می‌شود. ارسال و CAPTCHA را
  خود Mozilla انجام می‌دهد. password وارد payload انتقال یا سمت Linux نمی‌شود.
- WebView2 profile موقت است؛ هنگام بستن، cookie/cache پاک می‌شوند و پاک‌سازی
  پوشه پس از teardown موتور Flutter دوباره تلاش می‌شود. این secure erase نیست.
- انتقال از ZIP بومی Arman با یک حساب و رمزنگاری کاربردی موجود استفاده می‌کند؛
  Linux refresh/Guardian را انجام می‌دهد و با storage key خودش ذخیره می‌کند.
  manager pool را reload و cache اعتبارنامه را invalidate می‌کند، بدون restart
  کشورها یا SOCKS5 listenerها.
- اسکریپت Windows، Flutter/C++، Core ویندوز، directory، README کوتاه، manifestهای
  SHA-256 و ZIP را تولید می‌کند، سپس ZIP را در پوشهٔ تازه باز و hashها را
  اعتبارسنجی می‌کند. GUI smoke test فقط form را باز و عادی می‌بندد.

## ماتریس بررسی

| بررسی | وضعیت | مدرک و محدودیت |
|---|---|---|
| Go suite کامل | PASS | اجرای کامل تازه در محیط WSL طبق ثبت قبلی کار |
| Go race suite کامل | PASS | تمام packageها؛ برخلاف snapshot تاریخی قبل از اتمام lifecycle |
| `go vet ./...` | PASS | Go 1.27.5 |
| Core و manager برای Linux AMD64/ARM64 | PASS به‌صورت cross-build | ELF دو معماری؛ اجرای native ARM64 ادعا نمی‌شود |
| Core Windows AMD64 | PASS به‌صورت cross-build | PE برای bundle؛ پذیرش اجرای server روی Windows هدف نیست |
| Flutter format/analyze و تست‌های relay/WebChannel | PASS | اجرای متمرکز قبلی؛ جزئیات command در بخش بازتولید |
| Flutter suite کامل | PASS | `flutter test --no-pub`: هر ۲۶۶ تست پاس شد؛ تست تنظیمات پس از سه write پیاپی صریحاً منتظر پایان صف ذخیره‌سازی می‌ماند. |
| Flutter/C++ Windows build | PASS | آخرین خروجی مشاهده‌شده: `build\windows\x64\runner\Release`; دو اجرای build هم‌زمان قبلی با هم رقابت کردند، بنابراین تنها اجرای بسته‌بندی نهایی ملاک artifact است. |
| ZIP، manifest داخلی/خارجی و hashهای پس از استخراج | PASS | ZIP: 22,247,012 bytes؛ SHA-256: `1fe9f5b32ed62ac9e6511cee40fc79c1a2890ba0ea1f713bdfb761d889b87d10`؛ manifest داخلی: `19f5f63643f4e10bbf19b1d640161544bbc9d557d8b90777db38f2cf76191708`؛ ۹۹ فایل داخلی با SHA-256 برابر بودند. |
| اجرای GUI استخراج‌شده و خروج عادی | PASS محلی | عنوان پنجره `TANK Relay Login` دیده شد؛ خروج عادی با کد ۰؛ Core شروع نشد و temp تازه‌ای از برنامه باقی نماند. فقط فرم خالی اجرا شد؛ login یا transfer انجام نشد. |
| WebView2 Runtime روی میزبان build | PASS | مسیرهای نسخه‌دار Edge WebView در Program Files (x86) پیدا شدند؛ روی دستگاه تمیز باید Evergreen Runtime نصب باشد. |
| مصرف idle برنامهٔ Windows | PASS محلی، محدود به فرم خالی | نمونهٔ ۲۰٫۰۳ثانیه‌ای از process رابط کاربری در `PERFORMANCE-REPORT.md` ثبت شد؛ WebView2 login و Core در این نمونه شروع نشدند. |
| Mozilla واقعی، CAPTCHA و Guardian واقعی | NOT TESTED | هیچ حساب واقعی استفاده نشده است. |
| Windows به VPS عمومی، firewall/NAT و انتقال حساب | NOT TESTED | WSL/loopback/mock جایگزین مسیر عمومی نیست. |
| restart VPS، دو حساب و ترافیک listener حین reload | NOT TESTED | در [گزارش E2E](PHASE5.1-E2E.md) باز است. |

## بستهٔ portable

مسیر هدف: `dist/TANK-Relay-Login/` و
`dist/TANK-Relay-Login-Windows-x64.zip`. بسته شامل Flutter DLLها، pluginها،
assetها، Visual C++ runtimeهای همراه build، `core/arman-vpn-core.exe`،
`VERSION.txt`، `README.txt` و `SHA256SUMS.txt` است. Microsoft Edge WebView2
Runtime پیش‌نیاز Windows است و در ZIP کپی نمی‌شود.

خروجی نهایی اسکریپت با exit code صفر ساخته شد. ZIP برابر **22,247,012 bytes**
است و SHA-256 آن
`1fe9f5b32ed62ac9e6511cee40fc79c1a2890ba0ea1f713bdfb761d889b87d10` است.
SHA-256 فایل manifest داخلی `19f5f63643f4e10bbf19b1d640161544bbc9d557d8b90777db38f2cf76191708`
است. hash هر ۹۹ فایل فهرست‌شده، خود ZIP و manifest بیرونی دوباره بررسی شدند.

## بازتولید

روی Windows PowerShell 5.1 یا 7 با Flutter 3.50.3:

```powershell
# Set this to your Flutter SDK installation before running the build.
$env:FLUTTER_ROOT = 'C:\path\to\flutter'
$env:PATH = "$env:FLUTTER_ROOT\bin;$env:PATH"
# If Go is not on your WSL PATH, pass its WSL bin directory to the script.
.\scripts\build-relay-login.ps1 -SkipPub -WslGoBin '/path/to/go/bin'
```

`-SkipPub` فقط از dependencyهای ازقبل resolve‌شده استفاده می‌کند؛ build هنوز
Windows Release، Core ویندوز و بسته را می‌سازد. بدون `-SkipLaunchTest`، script
پوشهٔ استخراج‌شده را اجرا می‌کند، عنوان پنجره را بررسی می‌کند، نبود Core تازه
پیش از ارسال را می‌سنجد و خروج عادی و حذف tempهای ایجادشده در smoke test را
چک می‌کند.

## محدودیت امنیت و محصول

- listener Linux فقط یک بار، foreground روی TCP/8080 و حداکثر ۱۵ دقیقه است؛
  rule فایروال/NAT باید جداگانه و موقت باشد.
- transport عمومی TLS نیست؛ خود payload در سطح برنامه رمز می‌شود، اما email و
  metadata شبکه‌ای را نباید محرمانه فرض کرد.
- حساب ممکن است پیش از شکست reload یا قطع acknowledgement روی Linux ذخیره شود؛
  پیش از retry فهرست حساب‌ها بررسی شود.
- cleanup عادی best-effort است. crash، pagefile، runtime stringها یا رسانهٔ
  ذخیره‌سازی می‌توانند باقیمانده داشته باشند؛ secure erase ادعا نمی‌شود.

جزئیات سرویس و import در [گزارش فاز ۵](PHASE5-REPORT.md)، روش کار در
[راهنمای Windows](../WINDOWS-LOGIN.md)، و موارد واقعیِ باز در
[گزارش E2E](PHASE5.1-E2E.md) نگه‌داری می‌شوند.
