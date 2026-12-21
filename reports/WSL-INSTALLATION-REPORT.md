# گزارش نصب TANK Relay در WSL

تاریخ: ۲۰ دسامبر ۲۰۲۶

## محیط

- Ubuntu 24.04.5 LTS زیر WSL2
- معماری `x86_64` (AMD64)
- systemd: وضعیت `running`
- Go: نسخهٔ 1.27.5 از مسیر نصب محلی کاربر WSL
- سورس: worktree روی `/mnt/d`
- داده و config نصب: مسیرهای Linux در `/var/lib/tank-relay` و
  `/etc/tank-relay`

این نتیجه فقط پذیرش WSL را پوشش می‌دهد و به‌تنهایی سازگاری Ubuntu Server را
اثبات نمی‌کند.

## نصب و سرویس

installer دو بار پیاپی از همان worktree اجرا شد. هر دو بار Core و manager را
از سورس build کرد، فایل‌های نصب را جایگزین کرد، unit را بارگذاری کرد و سرویس
را فعال نگه داشت. پس از اصلاح فهرست Active SOCKS5 در CLI نیز یک نصب نهایی
موفق شد. نصب تکراری انتخاب صفرکشور را حفظ کرد.

در بررسی نهایی، الگوی ناقص بازهٔ پورت اصلاح شد و مسیر منبع update به
`/usr/local/libexec/tank-relay/source-dir` منتقل شد. نصب و سپس
`tankrelay update` با Go در PATH دوباره موفق شدند. فایل CLI و unit نصب‌شده
با نسخهٔ worktree یکسان بودند. پس از تغییر ترتیب راه‌اندازی listener نیز
نصب نهایی از سورس موفق شد و سرویس active ماند.

| بررسی | نتیجه | مشاهده |
|---|---|---|
| باینری Core | PASS | `/usr/local/libexec/tank-relay/arman-vpn-core` اجرایی است |
| باینری manager | PASS | `/usr/local/libexec/tank-relay/tank-relay` اجرایی است |
| operator CLI | PASS | `/usr/local/bin/tankrelay` اجرا شد |
| unit نصب‌شده | PASS | `systemd-analyze verify /etc/systemd/system/tank-relay-proxy.service` با exit code صفر |
| سرویس پس از نصب | PASS | enabled و active |
| service account | PASS | `tank-relay`, shell برابر `/usr/sbin/nologin`, فقط گروه اصلی `tank-relay` |
| وضعیت شروع | PASS | صفر کشور فعال، صفر کشور انتخاب‌شده، صفر account |
| مسیر منبع update | PASS | فایل `0644` و دایرکتوری والد `0755`، هر دو `root:root`؛ کاربر سرویس اجازهٔ نوشتن یا جایگزینی ندارد |

### مجوزهای مشاهده‌شده

| مسیر | Owner:group | Mode |
|---|---|---:|
| `/etc/tank-relay` | `tank-relay:root` | `0700` |
| `/etc/tank-relay/config.json` | `tank-relay:root` | `0600` |
| `/var/lib/tank-relay` | `tank-relay:tank-relay` | `0700` |
| `/var/lib/tank-relay/enabled-countries` | `tank-relay:tank-relay` | `0600` |
| `/var/log/tank-relay` | `tank-relay:root` | `0700` |
| `/run/tank-relay` | `tank-relay:tank-relay` | `0700` |

فایل‌های account و `secret.key` هنوز ساخته نشده‌اند، چون هیچ accountای اضافه
نشده است. installer و Core آن‌ها را هنگام ساخت account با permission خصوصی
می‌سازند.

## رفتار systemd و CLI

- `systemctl stop tank-relay-proxy.service` به `inactive` رسید.
- `systemctl start tank-relay-proxy.service` به `active` رسید.
- `systemctl restart tank-relay-proxy.service` به `active` رسید.
- `tankrelay enable DE` انتخاب `DE` را ذخیره کرد؛ پس از restart دستی مقدار
  `DE` باقی ماند.
- هنگام انتخاب DE، هیچ listener روی پورت 9080–9129 دیده نشد. این نصب account
  ندارد، پس مسیر احراز هویت واقعی قابل آزمایش نبود.
- `tankrelay disable all` فایل انتخاب کشور را خالی کرد و scan پورت‌های
  9080–9129 نتیجه‌ای نداشت.
- خروج از منو با ورودی `0`، سرویس را فعال نگه داشت.
- گزینهٔ **Active SOCKS5 Proxies** در منو، وقتی listener فعالی نبود، پیام
  `No active country listeners` را نشان داد.
- `tankrelay accounts` پیام TANK Relay را نشان داد و گزارش کرد حسابی ثبت
  نشده است.

برای بررسی اصلاح بازهٔ پورت، listenerهای TCP آزمایشی و موقت فقط روی
`127.0.0.1`، به‌ترتیب در پورت‌های 9080، 9099، 9100 و 9129 باز شدند.
health check هر چهار مورد را رد کرد و پس از بسته‌شدنشان موفق شد. این‌ها
fixture محلی بودند، نه پراکسی متصل به Mozilla. سپس جدول‌های IPv4 و IPv6 در
`/proc/net/tcp` و `/proc/net/tcp6` مستقل از فیلتر installer خوانده شدند:
در کل بازهٔ 9080–9129 روی هیچ آدرسی listener نبود؛ این بررسی پس از
`disable all` نیز موفق بود.

آزمون خروج از منو داخل همان جلسهٔ WSL انجام شد. اجرای سرویس systemd به‌تنهایی
WSL را روشن نگه نمی‌دارد؛ خاموش‌شدن توزیع یا Windows نیز سرویس را متوقف می‌کند.
این آزمون تضمین ماندگاری سرویس پس از خروج از WSL یا قطع SSH نیست.

نمونهٔ journal شامل start/stop تمیز systemd و یک خط INFO مربوط به تنظیم DNS
بود. چون هیچ credential واقعی وارد نشد، این اجرا مدرکی برای redaction یک
credential واقعی محسوب نمی‌شود.

## سنجش idle پس از disable all

پس از نصب تکراری، سرویس بدون account و بدون country listener برای ۱۰ ثانیه
نمونه‌برداری شد:

| سنجه | مقدار |
|---|---:|
| process سرویس | ۱ |
| RSS پیش و پس از نمونه | 9,928 KiB |
| threadهای OS | ۸ |
| CPU مصرف‌شده در بازه | 0.000% |
| حافظهٔ cgroup systemd | 2,285,568 bytes |
| taskهای cgroup | ۸ |
| شمار goroutine باینری نصب‌شده | NOT TESTED؛ endpoint تشخیصی ندارد |

این نمونه، مصرف مسیر صفرکشور را در همین WSL نشان می‌دهد. این اندازه‌گیری
throughput، مصرف مسیر فعال یا سربار شبکهٔ Mozilla را نمی‌سنجد.

## بررسی‌های کد و build

| بررسی | نتیجه |
|---|---|
| `bash -n install.sh` و `bash -n scripts/tankrelay` | PASS |
| `go test ./...` | PASS با overlay موقت برای تفاوت IPv6 localhost در WSL |
| تست‌های نهایی startup و recovery در manager | PASS | listener هنگام معلق‌بودن درخواست pass بسته ماند؛ لغو startup و retry/replacement مستقل DE در کنار US بررسی شد |
| `go test -race` برای manager, accounts و proxy | PASS | پس از تغییر ترتیب بازشدن listener، race تست manager دوباره اجرا شد و پاس شد؛ نتایج accounts و proxy نیز از اجرای قبلی موجود است |
| `go vet ./...` | PASS |
| manager و Core برای Linux AMD64 | PASS؛ ELF x86-64 |
| manager و Core برای Linux ARM64 | PASS به‌عنوان cross-build؛ ELF aarch64 |

پس از افزودن تست‌های startup، کل suite دوباره اجرا شد و با همان overlay
محیطی IPv6 پاس شد. `go vet ./...` و race تست manager نیز تکرار شدند. manager
نهایی جداگانه برای AMD64 و ARM64 cross-build شد؛ اجرای ARM64 روی سخت‌افزار
native انجام نشده است.

overlay فقط تست موجود `TestDialUpstreamFollowsIPVersion` را از نام `localhost`
به alias موجود `ip6-localhost` هدایت کرد؛ فایل سورس تغییر نکرد. PATH تست به
ابزارهای Linux محدود شد تا WSL از `curl.exe` ویندوز استفاده نکند.

## وضعیت باقی‌مانده

**BLOCKED:** ورود تعاملی Firefox Account، ترافیک واقعی، دو خروجی کشور هم‌زمان،
و بررسی exit IP/country. در این نصب هیچ credential وارد نشده و حسابی وجود
ندارد.

**NOT TESTED:** Ubuntu Server 22.04/24.04/26.04، راه‌اندازی و recovery روی
سرور واقعی، اجرای native ARM64، و کارایی مسیرهای account-backed.
