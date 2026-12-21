# ماتریس پذیرش TANK Relay

تاریخ: ۲۱ دسامبر ۲۰۲۶

**PASS** یعنی شواهد مستقیم در محیط ذکرشده موجود است. **BLOCKED** یعنی آزمون
به وابستگی یا محیط در دسترس نیاز دارد. **NOT TESTED** یعنی اجرا نشده است.
**FAIL** یعنی بررسی اجرا شده و معیار آن برآورده نشده است.
هیچ خروجی مصنوعی به‌عنوان نتیجهٔ شبکهٔ واقعی ثبت نشده است.

## شواهد فاز ۳: manager و listenerها

| مورد پذیرش | وضعیت | شواهد و محدودیت |
|---|---|---|
| چند کشور در یک فرایند | PASS محلی | دو کنترلر و دو listener مستقل با fixture HTTP/2 محلی |
| جداسازی مسیر کشورها | PASS محلی | هر listener marker کشور خودش را از upstream مصنوعی گرفت |
| listener فقط روی loopback | PASS | bind صریح `127.0.0.1`؛ assertion در fixture و scan نصب WSL |
| پورت کشور غیرفعال بسته بماند | PASS | نصب بدون کشور و پس از `disable all` هیچ پورت 9080–9129 نداشت |
| نگاشت ثابت پورت‌ها | PASS | ۵۰ کد یکتا در بازهٔ 9080–9129؛ تست uniqueness |
| شکست کشور به کشور دیگر سرایت نکند | PASS مصنوعی | تست supervisor شکست DE و ادامهٔ US را با fixture بررسی کرد |
| listener پیش از آماده‌شدن شروع نشود | PASS محلی | fixture درخواست ProxyPass را معلق نگه داشت؛ پورت تا پایان/لغو دریافت مجوز بسته ماند |
| retry و جایگزینی listener معیوب | PASS محلی | supervisor شکست شروع DE را retry کرد، listener متوقف‌شده را جایگزین کرد و US را مستقل فعال نگه داشت |
| retry کشور ناموفق | PASS کدی | آزمون‌های supervisor؛ recovery به upstream واقعی جداگانه آزموده نشد |
| ذخیره و بازیابی انتخاب کشور | PASS | تست Go و WSL: انتخاب DE پس از restart باقی ماند؛ `disable all` فایل را خالی کرد |
| SOCKS5 username/password | PASS محلی | تست Core احراز هویت و رد client بدون اعتبارنامه را بررسی کرد |
| ترافیک هم‌زمان واقعی چند کشور | BLOCKED | حساب واقعی و دسترسی سرویس لازم است |
| بررسی exit IP و کشور | BLOCKED | هنوز درخواست account-backed اجرا نشده؛ هیچ IP/کشوری ادعا نمی‌شود |

## امنیت و داده

| مورد پذیرش | وضعیت | شواهد و محدودیت |
|---|---|---|
| access/refresh token در حالت رمز‌شده | PASS | AES-256-GCM و تست محتوای فایل |
| انتقال tokenهای legacy به حالت رمز‌شده | PASS | تست اولین read و نوشتن prefix رمز‌شده |
| password ذخیره‌شده plaintext نباشد | PASS | AES-256-GCM و prefix `v1:` در تست store |
| فایل کلید و account owner-only باشند | PASS در POSIX | تست‌های secure-file/store؛ نصب WSL هنوز account ندارد |
| کلید گم‌شده دادهٔ موجود را overwrite نکند | PASS | تست replacement با کلید حذف‌شده |
| رقابت account pool | PASS | تست هم‌زمان و race برای manager/accounts/proxy |
| داده و config روی Linux filesystem | PASS در WSL | `/etc/tank-relay` و `/var/lib/tank-relay` روی filesystem لینوکس |
| permission نصب مشاهده‌شده | PASS در WSL | config و data برابر `0700`، config و state برابر `0600`، log و run برابر `0700` |
| اجرای system service با کاربر محدود | PASS در WSL | کاربر `tank-relay`, shell برابر `/usr/sbin/nologin`, یک گروه اصلی |
| log redaction | PASS کدی | مسیرهای log از helperهای redaction Core استفاده می‌کنند؛ credential واقعی ثبت نشده |
| انتقال واقعی دادهٔ legacy | NOT TESTED | نصب حاضر دادهٔ manager قدیمی برای انتقال نداشت |

## نصب، systemd و build

| هدف | وضعیت | شواهد و محدودیت |
|---|---|---|
| نصب باینری واقعی از همین worktree | PASS در WSL | installer Core و manager را build و در مسیرهای نصب‌شده قرار داد |
| نصب تکراری | PASS در WSL | دو اجرای پیاپی موفق؛ سرویس پس از هر اجرا active بود و state خالی حفظ شد |
| `tankrelay update` | PASS در WSL | بازسازی از مسیر ثبت‌شده با Go در PATH؛ نشانگر مسیر و دایرکتوری والد برای کاربر سرویس قابل‌نوشتن نیستند |
| پوشش کامل health check پورت‌ها | PASS در WSL | listenerهای آزمایشی روی 9080، 9099، 9100 و 9129 تشخیص داده شدند؛ پس از بسته‌شدن آن‌ها بررسی موفق بود |
| unit واقعی با `systemd-analyze verify` | PASS در WSL | فایل نصب‌شدهٔ `/etc/systemd/system/tank-relay-proxy.service` بدون override بررسی شد |
| systemd stop/start/restart | PASS در WSL | stop به inactive و start/restart به active رسید |
| خروج از منوی CLI بدون توقف سرویس | PASS در WSL | ورودی `0` برگشت؛ سرویس active باقی ماند |
| Ubuntu 24.04.5 WSL2 AMD64 | PASS | systemd فعال؛ نصب، permission، پورت و lifecycle بررسی شدند |
| Go full suite | PASS با overlay محیطی | تمام packageها پاس شدند؛ overlay موقت فقط alias تست IPv6 را در WSL به `ip6-localhost` تغییر داد |
| race برای manager/accounts/proxy | PASS | `go test -race` روی هر سه package موفق شد |
| `go vet ./...` | PASS | با همان overlay و PATH لینوکسی اجرا شد |
| Linux AMD64 build | PASS | manager و Core CLI؛ ELF x86-64 |
| Linux ARM64 build | PASS به‌عنوان cross-build | manager و Core CLI؛ ELF aarch64، بدون اجرای native |
| Ubuntu Server 22.04/24.04/26.04 | NOT TESTED | WSL جایگزین Ubuntu Server نیست |
| سخت‌افزار ARM64 native | NOT TESTED | فقط cross-compilation انجام شد |
| boot واقعی، قطع SSH و recovery روی سرور | NOT TESTED | محیط سرور در دسترس نبود |

## کارایی و حالت‌های مسدود

| مورد | وضعیت | شواهد و محدودیت |
|---|---|---|
| اندازه‌گیری نصب‌شدهٔ zero-country | PASS در WSL | پس از build نهایی، ۱۰ ثانیه: CPU برابر 0.000%، RSS برابر 9,928 KiB، یک process، ۸ thread، cgroup برابر 2,285,568 bytes |
| goroutineهای باینری نصب‌شده | NOT TESTED | سرویس endpoint تشخیصی runtime ندارد؛ شمارش fixture در گزارش عملکرد جداست |
| اندازه‌گیری fixture محلی برای ۰، ۱، ۲ و ۴ کشور | PASS محلی | اعداد و محدودیت test harness در `PERFORMANCE-REPORT.md` هستند |
| کارایی account-backed و شبکهٔ Mozilla | BLOCKED | به ورود تعاملی محلی و مسیر واقعی نیاز دارد |
| Firefox Account sign-in | BLOCKED | هیچ حسابی در نصب WSL ثبت نشده است |

موارد بالا شواهد فاز ۳ هستند. وضعیت تغییرات فاز ۴، مانع OAuth و محدودیت‌های
باقی‌مانده در [گزارش فاز ۴](reports/PHASE4-REPORT.md) ثبت می‌شوند؛ نتایج قبلی
به‌معنای پذیرش پورتال جدید نیستند.

## فاز ۴

این بخش سابقهٔ فاز ۴ است؛ رفتار جاری `accounts add` در فاز ۵ تغییر کرده است.

- **PASS:** تنظیم IP با حفظ داده، فرمان‌های حساب‌های موجود و تست‌های mock؛
  suite کامل با overlay محیطی، vet، cross-buildهای AMD64/ARM64 و race متمرکز
  روی تغییرات فاز ۴.
- **FAIL:** race کامل suite؛ race detector در تست‌های WARP موجود گزارش داد.
  جزئیات در گزارش فاز ۴ آمده است.
- **BLOCKED:** ورود redirect-only به HTTP روی VPS؛ callback ثبت‌شدهٔ کلاینت
  Firefox فقط WebChannel است. `accounts add` سرور شروع نمی‌کند.
- **NOT TESTED:** lifecycle و منابع پورتال، NAT/public reachability و ورود
  واقعی؛ پورتال هنوز پیاده‌سازی نشده است.
- آزمون و حذف حساب هنگام فعال‌بودن manager رد می‌شوند. مدیریت زندهٔ حساب‌ها
  و تکمیل پورتال جزو خروجی تحویل‌شدهٔ این مرحله نیستند.

## فاز ۵

وضعیت فعلی bridge، تست‌های synthetic، buildها و موارد انجام‌نشده در
[گزارش فاز ۵](reports/PHASE5-REPORT.md) ثبت می‌شود. نتایج تاریخی نصب فاز ۳/۴
اثبات نصب bridge یا ورود واقعی نیستند. افزودن حساب اکنون پورتال موقت و reload
زنده دارد؛ آزمون و حذف هنوز به توقف دستی manager نیاز دارند.

- **PASS مصنوعی:** انتقال، lifecycle پورتال، import بومی با refresh/Guardian
  mock، حفظ داده‌ها، reload بدون تعویض دو listener فعال و race متمرکز نهایی.
- **PASS:** `go vet`، syntax و تست CLI ایزوله، cross-build دو باینری برای سه
  target و ثبت SHA-256؛ suite کامل Go با overlay محیطی IPv6 در اجرای نهایی؛
  نمونهٔ منابع ۲۰ثانیه‌ای مصنوعی نیز ثبت شده است.
- **FAIL:** race کامل در تست‌های موجود service/tunservice/warp؛ فهرست دقیق
  در گزارش فاز ۵ است. یک اجرای قبلی suite معمولی در تست desktop شکست خورد؛
  تکرار نهایی بدون تغییر آن تست پاس شد.
- **NOT TESTED:** Flutter Windows build/analyze و GUI، ورود واقعی Mozilla،
  انتقال واقعی Windows به VPS، فایروال/NAT بیرونی، نصب فاز ۵ و اجرای native ARM64.

## فاز ۵.۱ — Windows Relay Login

این بخش نتیجه‌های به‌روز ورود portable را ثبت می‌کند. گزارش‌های
[اعتبارسنجی فاز ۵.۱](reports/PHASE5.1-REPORT.md) و
[E2E ویندوز](reports/PHASE5.1-E2E.md) جزئیات و مرز ادعاها را نگه می‌دارند؛
پذیرش مصنوعی یا launch smoke test جای ورود Mozilla و انتقال از اینترنت را
نمی‌گیرد.

| مورد پذیرش | وضعیت | شواهد و محدودیت |
|---|---|---|
| Go suite کامل | PASS | اجرای کامل تازه، همهٔ packageها |
| Go race suite کامل | PASS | اجرای کامل تازه، همهٔ packageها |
| `go vet ./...` | PASS | Go 1.27.5 در WSL |
| Linux AMD64 و ARM64 برای Core و manager | PASS به‌عنوان cross-build | ELF x86-64 و aarch64؛ اجرای native ARM64 انجام نشده |
| Dart format/analyze و تست‌های ورود متمرکز | PASS | تست فرم، پاک‌سازی و WebChannel |
| Flutter suite کامل | PASS | `flutter test --no-pub`: هر ۲۶۶ تست پاس شد؛ teardown ذخیرهٔ تنظیمات اکنون منتظر writeهای صف‌شده می‌ماند |
| Flutter/C++ Windows build، portable ZIP و SHA-256 | PASS | ZIP برابر 22,247,012 bytes؛ SHA-256 و ۹۹ فایل manifest داخلی بررسی شدند؛ جزئیات در گزارش فاز ۵.۱ |
| اجرای بستهٔ استخراج‌شده، بستن GUI و cleanup | PASS محلی | عنوان پنجره تأیید شد؛ خروج عادی با کد ۰؛ Core آغاز نشد و پوشهٔ موقت برنامه باقی نماند |
| Windows idle resource sample | PASS محلی، محدود به فرم خالی | ۲۰٫۰۳ ثانیه: CPU ثبت‌شده ۰ ثانیه؛ RSS برابر ۱۰۸٬۶۶۸/۱۰۸٬۴۳۲ KiB و private bytes برابر ۱۰۳٬۴۲۴/۱۰۳٬۱۸۸ KiB در آغاز/پایان؛ جزئیات در `PERFORMANCE-REPORT.md` |
| WebView2 Runtime روی میزبان build | PASS | Edge WebView Runtime نصب‌شده؛ نیاز دستگاه تمیز همچنان باید رعایت شود |
| متن فرم انگلیسی/LTR | PASS در تست Flutter | اجرای desktop فرم تست شده؛ مرورگر Mozilla با حساب واقعی باز/آزموده نشده است |
| ورود واقعی Mozilla، CAPTCHA و Guardian | NOT TESTED | fixture و WebChannel unit test جای ورود واقعی نیستند |
| دسترسی عمومی Windows → VPS، import واقعی و حساب دوم | NOT TESTED | VPS، firewall/NAT و دو حساب واقعی بررسی نشده‌اند |
| restart VPS، حفظ حساب‌ها و listenerهای فعال پس از import | NOT TESTED | به سرور و دو حساب عملیاتی نیاز دارد |
| crash/خروج اجباری Windows و پاک‌شدن امن داده | NOT TESTED / secure erase خارج از تضمین | cleanup عادی بررسی می‌شود؛ پاک‌شدن امن ادعا نمی‌شود |

## فاز ۶ — بسته‌های Ubuntu و منوی مدیریت

تاریخ به‌روزرسانی: ۲۱ دسامبر ۲۰۲۶. این نتایج مربوط به worktree فعلی و
آزمون‌های staging در Ubuntu 24.04.5/WSL2 AMD64 هستند.

| مورد پذیرش | وضعیت | شواهد و محدودیت |
|---|---|---|
| gate نسخه‌های Ubuntu | PASS در staging | `22.04`، `24.04` و `26.04` پذیرفته؛ `20.04` و `27.04` رد شدند؛ پیش از رد، فایل نصب‌شده‌ای ساخته نشد |
| معماری و checksum بسته | PASS | installer هر دو ELF و checksumهای داخل بسته را بررسی می‌کند؛ archiveهای AMD64/ARM64 در گزارش build جداگانه ثبت می‌شوند |
| lifecycle نصب بسته | PASS در staging | نصب در مسیرهای موقت، ایجاد فایل‌های executable/config و modeهای خصوصی بررسی شد؛ `systemctl` stub بود |
| uninstall بسته | PASS در staging | لغو نصب، حفظ state با `UNINSTALL`، لغو purge و purge با دو prompt بررسی شد |
| uninstall source installer | PASS ایزوله | مسیرهای hard-coded به temp map شدند؛ لغو، حفظ داده، لغو purge و حذف نهایی آزمایش شد |
| menu و ورودی تعاملی | PASS ایزوله | انتخاب نامعتبر/خالی، بازگشت به منو، حساب، کشور، SOCKS5، service، update، repair و uninstall بررسی شدند |
| SOCKS5 egress حقیقی در VPS | BLOCKED | مسیر واقعی به حساب و upstream فعال نیاز دارد؛ تست مصنوعی منو IP نمونه چاپ کرد و به‌عنوان شبکهٔ حقیقی شمرده نمی‌شود |
| Go suite | PASS | `go test -mod=readonly ./...` روی WSL Ubuntu AMD64 |
| Go race suite | PASS | `go test -mod=readonly -race ./...` روی WSL Ubuntu AMD64 |
| `go vet` | PASS | `go vet -mod=readonly ./...` |
| Linux AMD64/ARM64 package build | PASS به‌عنوان build | ARM64 با cross-compilation ساخته و ELF آن بررسی می‌شود؛ اجرای native ادعا نمی‌شود |
| سبک‌بودن منو | PASS محلی، محدود | ۱۰ ثانیه idle: یک thread، RSS برابر ۴٬۲۵۲ KiB، CPU ثبت‌شده ۰؛ نمونه فقط Bash منتظر ورودی است |
| account portal synthetic resource sample | PASS محلی | idle بیست‌ثانیه‌ای: CPU برابر ۰٫۰۰۱۹٪؛ انتقال مصنوعی ۱ MiB؛ بدون credential یا شبکهٔ عمومی |
| Ubuntu Server 22.04/24.04/26.04 native | NOT TESTED | اجرای gate در staging جای boot/install واقعی Server نیست |
| Ubuntu 22.04 ARM64 native | BLOCKED | هنوز میزبان ARM64 امن و مجاز در دسترس نیست؛ نتیجه cross-build جای آن نیست |
| Firefox sign-in، انتقال Windows→VPS و کشور خروجی | NOT TESTED | VPS، دسترسی عمومی و حساب واقعی استفاده نشدند |

نسخهٔ release، SHA-256 آرشیوها و محدودیت‌های اعتبارسنجی در
[گزارش فاز ۶](reports/PHASE6-REPORT.md) ثبت شده‌اند.
