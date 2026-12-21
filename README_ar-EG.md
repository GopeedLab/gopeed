# [![](_docs/img/banner.svg)](https://gopeed.com)

[![Test Status](https://github.com/GopeedLab/gopeed/workflows/test/badge.svg)](https://github.com/GopeedLab/gopeed/actions?query=workflow%3Atest)
[![Codecov](https://codecov.io/gh/GopeedLab/gopeed/branch/main/graph/badge.svg)](https://codecov.io/gh/GopeedLab/gopeed)
[![Release](https://img.shields.io/github/release/GopeedLab/gopeed.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Download](https://img.shields.io/github/downloads/GopeedLab/gopeed/total.svg)](https://github.com/GopeedLab/gopeed/releases)
[![Donate](https://img.shields.io/badge/%24-donate-ff69b4.svg)](https://gopeed.com/docs/donate)
[![WeChat](https://img.shields.io/badge/WeChat%20Official%20Account-07C160?logo=wechat&logoColor=white)](https://raw.githubusercontent.com/GopeedLab/gopeed/main/_docs/img/weixin.png)
[![Discord](https://img.shields.io/discord/1037992631881449472?label=Discord&logo=discord&style=social)](https://discord.gg/ZUJqJrwCGB)

<a href="https://trendshift.io/repositories/7953" target="_blank"><img src="https://trendshift.io/api/badge/repositories/7953" alt="GopeedLab%2Fgopeed | Trendshift" style="width: 250px; height: 55px;" width="250" height="55"/></a>

[الموقع&nbsp;الرسمي](https://gopeed.com)&nbsp;· [متجر&nbsp;الإضافات](https://gopeed.com/store)&nbsp;· [تنزيل](https://gopeed.com/#downloads)&nbsp;|&ensp;[English](/README.md)&nbsp;· [中文](/README_zh-CN.md)&nbsp;· [日本語](/README_ja-JP.md)&nbsp;· [正體中文](/README_zh-TW.md)&nbsp;· [Tiếng&nbsp;Việt](/README_vi-VN.md)&nbsp;· **العربية**

## الرعاة

<table>
  <thead>
    <tr>
      <th scope="col">الشعار</th>
      <th scope="col">الوصف</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td align="center" valign="middle" width="200">
        <a href="https://www.swiftproxy.net/?ref=gopeed"><img src="_docs/img/sponsors/swiftproxy.png" width="180" alt="Swiftproxy"></a>
      </td>
      <td valign="middle">
        تقدّم Swiftproxy أكثر من 90 مليون عنوان IP سكني نظيف في أكثر من 220 موقعًا، مع خوادم وكيلة (proxy) متناوبة وثابتة للتنزيل عبر المناطق والوصول إلى المحتوى المقيّد جغرافيًا. وتدعم الاستهداف الجغرافي المرن، والجلسات الثابتة (sticky sessions)، وبروتوكولَي HTTP(S)/SOCKS5. حركة البيانات لا تنتهي صلاحيتها، والتجربة مجانية، ويمكنك الحصول على خصم 10% بالرمز PROXY90.<br>
        <a href="https://www.swiftproxy.net/?ref=gopeed">تعرّف على Swiftproxy ←</a>
      </td>
    </tr>
  </tbody>
</table>

[Become a sponsor](SPONSORSHIP.md)

## 🚀 مقدمة

**يُعدّ Gopeed مدير تنزيلات حديثًا وعالي السرعة لسطح المكتب والهواتف المحمولة والويب.** وهو مجاني ومفتوح المصدر، ويدعم **HTTP وFTP وHLS وملفات BitTorrent والروابط المغناطيسية (magnet links) وed2k**.

![لقطة شاشة للتطبيق](_docs/img/ui-concept-en.webp)

## ✨ المزايا

- ⚡ **تنزيلات عالية السرعة** — يجمع بين المهام المتزامنة، ونقل HTTP عبر اتصالات متعددة، وتنزيلات BitTorrent من نظير إلى نظير (peer-to-peer) للاستفادة القصوى من سعة اتصالك.
- 🧲 **بروتوكولات متعددة** — نزّل عبر HTTP/HTTPS وFTP/FTPS/FTPES وHLS وBitTorrent والروابط المغناطيسية وed2k. يدعم FTP الملفات والمجلدات. وتدمج تنزيلات HLS مقاطع `.m3u8` حسب الطلب (on-demand) في ملف واحد قابل للتشغيل.
- 🌱 **دعم BitTorrent كامل الميزات** — اكتشاف الأنداد (peers) عبر DHT، والنقل عبر uTP، وWeb Seeds، وتنزيل ملفات مختارة، وإدارة المتتبّعات (trackers) بما فيها متتبّعات WebTorrent، وإحصاءات الأنداد والأجزاء (pieces)، وحدود للبذر (seeding) حسب النسبة أو المدة.
- 📋 **إدارة مهام مرنة** — أوقف المهام مؤقتًا واستأنفها وأعِد المحاولة، ونفّذ عمليات مجمّعة، وابحث، وصفِّ حسب الحالة، ونظّمها في فئات، واستعِدها بعد إعادة التشغيل.
- 🪶 **تجربة أصلية خفيفة الوزن** — تُرسم الواجهة الرئيسية رسمًا أصليًا (native) باستخدام Flutter. بلا Electron، وبلا غلاف WebView. حجم أصغر، واستهلاك أقل للموارد، وأداء سريع الاستجابة.
- 💻 **متعدد المنصات** — متاح لأنظمة Windows وmacOS وLinux وAndroid وiOS وللويب، مع خيارات للنشر عبر Docker وQNAP.
- 🎨 **مظهر قابل للتخصيص** — اتبع سمة نظامك أو اختر الوضع الفاتح أو الداكن، مع ثمانية ألوان تمييز (accent colors).
- 📐 **واجهة متجاوبة** — تتكيّف قوائم المهام والتنقل والإعدادات وشاشات التفاصيل مع الهواتف والأجهزة اللوحية ونوافذ سطح المكتب القابلة لتغيير الحجم.
- 🗣️ **متوفر بأكثر من 20 لغة** — منها الإنجليزية والصينية المبسّطة والتقليدية واليابانية والكورية ولغات أخرى كثيرة.
- 🌐 **التكامل مع المتصفح** — أرسل التنزيلات من Chrome وEdge وFirefox وغيرها من المتصفحات المتوافقة إلى Gopeed مباشرة.
- 🧩 **إضافات JavaScript** — أضِف دعمًا لمنصات الفيديو، ومستودعات نماذج الذكاء الاصطناعي (AI model hubs)، وخدمات التخزين السحابي، ومصادر تنزيل أخرى.
- 🎬 **أداة FFmpeg مدمجة** — تستطيع إضافات JavaScript استخدام بيئة تشغيل WebAssembly المضمّنة لدمج مسارَي الفيديو والصوت المنفصلين دون إعادة ترميز.
- 🤖 **التكامل مع الذكاء الاصطناعي** — استخدم نقطة النهاية (endpoint) الخاصة بـ MCP في Gopeed لربط وكلاء الذكاء الاصطناعي (AI agents) المتوافقين، وإنشاء التنزيلات وفحصها وإدارتها باللغة الطبيعية.
- 🔌 **جاهز للأتمتة** — تكامل مع Gopeed عبر REST API وواجهة سطر الأوامر (CLI) وواجهة ويب محمية بالمصادقة وخطافات الويب (webhooks) والسكربتات التي تعمل بعد التنزيل.
- 🛠️ **أساسيات مدمجة** — خصّص الترويسات (headers) وUser-Agent، واستخدم الخوادم الوكيلة ومرايا GitHub، وتلقَّ الإشعارات، وفكّ ضغط الأرشيفات تلقائيًا.

## 🤖 التكامل مع الذكاء الاصطناعي

اربط Gopeed بوكيل ذكاء اصطناعي وأدِر التنزيلات باللغة الطبيعية. لكل عنوان URL أو URI مدعوم، يجب أن يستدعي الوكيل `resolve_task` أولًا؛ فهو يشغّل الإضافات المفعّلة المطابقة. ثم يُنشئ المهام حسب شكل النتيجة المُعادة:

- **إذا أُعيد معرّف مورد `id`:** مرّره بوصفه `rid` إلى `create_task`. ولموارد BitTorrent متعددة الملفات، مرّر الفهارس الأصلية للملفات المختارة في `opts.selectFiles`.
- **إذا أُعيدت ملفات مستقلة في `res.files` بلا `id`:** دع المستخدم يختار الملفات، ثم استدعِ `create_task` مرة لكل ملف مختار مع `file.req` كاملًا و`opts: { name: file.name }`. حافِظ على `file.req` كما هو تمامًا، بما فيه `labels` والترويسات وسائر الحقول. فقد تشترك ملفات مختلفة من الإضافة في عنوان URL نفسه وتعتمد على التسميات (labels) لاختيار مسار معالجتها؛ فلا تُعِد بناء الطلب من عنوان URL أبدًا.

أما عملاء REST فيرسلون الملفات المستقلة المختارة معًا عبر `POST /api/v1/tasks/batch` في `reqs`. ابنِ كل عنصر من طلب الإضافة الكامل:

```js
const reqs = selectedFiles.map((file) => ({
  req: file.req, // preserve labels and every other field
  opts: { name: file.name },
}));
await fetch(`${baseUrl}/api/v1/tasks/batch`, {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ reqs }),
});
```

تستخدم المهام القائمة على معرّف المورد الصيغة `{ rid: result.id, opts: { selectFiles: [...] } }`. لا تستدعِ `create_task` بعنوان URL خام أنشأته للتو قبل تحليله (resolve)، لأن ذلك يتخطى الإضافات التي تطابق عناوين URL.

مثال: قد تُعيد إضافة YouTube موردَين منفصلين للفيديو والترجمة النصية، وقد تتطابق عناوين URL لطلبَيهما. مرّر كل `file.req` مختار دون تغيير، لتُخبر تسمياته الإضافةَ بطريقة معالجته.

| الأداة | الوصف |
| --- | --- |
| `resolve_task` | حلّل دائمًا عنوان URL أو URI المدعوم أولًا؛ يشغّل الإضافات المطابقة ويُعيد معرّف مورد أو ملفات مستقلة. |
| `create_task` | يُنشئ مهمة من `rid` ناتج عن التحليل، أو من `file.req` كما قدّمته الإضافة تمامًا مع الحفاظ على تسمياته. |
| `list_tasks` | يعرض المهام، مع إمكانية تصفيتها حسب المعرّف أو الحالة. |
| `get_task` | يجلب الطلب والمورد والخيارات والتقدّم الحالي لمهمة واحدة. |
| `get_task_status` | يجلب حالة تشغيل مختصرة وتقدّم كل ملف لمهمة واحدة. |
| `get_task_stats` | يجلب إحصاءات خاصة بالبروتوكول، منها اتصالات HTTP أو أنداد BitTorrent وبيانات البذر. |
| `pause_task` | يوقف مهمة مؤقتًا. |
| `continue_task` | يستأنف مهمة متوقفة مؤقتًا أو فاشلة. |
| `delete_task` | يحذف مهمة، مع إمكانية حذف ملفاتها المنزّلة. |
| `list_extensions`, `get_extension` | يعرض الإضافات المثبّتة وإصداراتها وحالة تفعيلها والإعدادات المعلنة فيها. |
| `install_extension` | يثبّت إضافة من عنوان URL لمستودع Git (مع `#subdirectory` اختياريًا) أو من مسار مطلق لمجلد تطوير على مضيف Gopeed. |
| `set_extension_enabled`, `update_extension_settings` | يفعّل إضافة أو يعطّلها، أو يغيّر إعدادات مفردة من ملف البيان (manifest). |
| `check_extension_update`, `update_extension` | يتحقق من وجود تحديث في المستودع المذكور في ملف البيان ويثبّته. |
| `uninstall_extension` | يزيل الإضافة وبياناتها المخزّنة. ولا تُحذف مجلدات المصدر الخاصة بالتطوير. |

للتثبيت المحلي أثناء التطوير، ابنِ الإضافة عند الحاجة، ثم استدعِ `install_extension` مع المسار المطلق لمجلد المشروع كما يراه Gopeed. مثلًا، مرّر `{"path":"/work/gopeed-extension-album"}`. ولإضافة موجودة في مستودع Git، مرّر `{"url":"https://github.com/owner/repository#extensions/album"}`.

بعد التثبيت، استخدم المعرّف (identity) المُعاد مع `get_extension`. ولإضافة تحليل الروابط (resolver)، استدعِ `resolve_task` على عنوان URL تجريبي وتحقق من الملفات المتوقعة.

## ⬇️ التنزيل

- [التنزيل الرسمي](https://gopeed.com)
- [إصدارات GitHub](https://github.com/GopeedLab/gopeed/releases/latest)

### 🛠️ أداة سطر الأوامر

نزّل الملف `gopeed-cli-v<version>-<platform>-<arch>.zip` المناسب لمنصتك، وشغّل `gopeed` (أو `gopeed.exe` على Windows) داخل المجلد المستخرج. أجهزة Mac بمعالجات Intel تستخدم `macos-amd64`، وأجهزة Apple Silicon تستخدم `macos-arm64`.

استخدم `--webview-provider rpc` لربط إضافة بخدمة WebView خارجية.

```sh
gopeed -D ./downloads https://example.com/demo.zip
gopeed resolve --extension ./my-extension https://example.com/page
gopeed --extension ./my-extension -D ./downloads --format json https://example.com/page
gopeed ext eval -e 'gopeed.host.env.version'
```

افتراضيًا، يُحدَّث شريط التقدم في مكانه على stdout أثناء التنزيل. ويعرض السطر الأخير مجلد الحفظ عند النجاح أو السبب عند الفشل. استخدم `resolve` لمعاينة أسماء الملفات وأحجامها. ومرّر المجلد الذي يحتوي على ملف البيان إلى `--extension` لتحميل الإضافة لاستدعاء واحد فقط. وتحفظ التنزيلات كل الملفات التي تُعيدها الإضافة في الجلسة نفسها.

تقبل الأوامر الثلاثة كلها `--format json`. يكتب التنزيل الناجح كائنًا واحدًا إلى stdout، مثلًا `{"status":"completed","files":[{"path":"/downloads/demo.zip","relativePath":"demo.zip","size":1024}]}`. استخدم المسار المطلق `path` لقراءة الملف المحفوظ، و`size` لمعرفة حجمه بالبايت. وللملفات داخل مجلد الإخراج، يعطي `relativePath` الاسم الفعلي المحفوظ والمجلدات الفرعية بالفاصل `/` على كل المنصات. يُعيد resolve المورد بعد تحليله، ويُعيد eval قيمة السكربت. وتُعيد العملية الفاشلة `{"status":"failed","error":"…"}` وتنتهي برمز خروج غير صفري. في وضع JSON تُكتب السجلات إلى stderr. أضف `--verbose` لرؤية شريط التقدم على stderr أثناء التنزيل.

مرّر `--proxy http://127.0.0.1:7890` لتوجيه التحليل وطلبات الإضافات والتنزيلات عبر الخادم الوكيل نفسه. وشغّل `gopeed --help` لعرض الإعدادات والتسميات وخيارات WebView RPC.

## 🔌 إضافة المتصفح

استخدم إضافة Gopeed للمتصفح لإرسال التنزيلات من Chrome وEdge وFirefox وغيرها من المتصفحات المتوافقة إلى Gopeed مباشرة: [GopeedLab/browser-extension](https://github.com/GopeedLab/browser-extension)

## 📱 الحساب الرسمي على WeChat

تابع حساب Gopeed الرسمي على WeChat لمعرفة التحديثات والأخبار.

<img src="_docs/img/weixin.png" width="200" />

## 💝 التبرع

إذا كان Gopeed مفيدًا لك، فنرجو أن تفكر في [دعم تطويره](https://gopeed.com/docs/donate). شكرًا لك!

## 👨‍💻 التطوير

يوجد تطبيق Flutter في `ui/flutter`. على Windows وmacOS وLinux يستدعي التطبيق نواة Go عبر Dart FFI. ويستخدم Android وiOS قنوات المنصة (platform channels) وgomobile. أما Flutter Web فيستخدم REST API الخاص بنواة Go، ويمكن للتطبيقات الأصلية أيضًا تفعيله للتكامل مع أدوات خارجية.

### 🌍 البيئة

1. Go 1.27.4
2. Flutter 3.41.6

### 📋 استنساخ المستودع

```bash
git clone git@github.com:GopeedLab/gopeed.git
```

### 🤝 المساهمة

انظر [CONTRIBUTING.md](/CONTRIBUTING.md).

### 🏗️ البناء

#### سطح المكتب

جهّز بيئة تطوير Flutter لسطح المكتب باتباع [دليل Flutter الرسمي لسطح المكتب](https://docs.flutter.dev/development/platform-integration/desktop)، وتأكد من توفر سلسلة أدوات (toolchain) عاملة للغة C من أجل cgo. ثم شغّل أوامر منصتك.

الأوامر:

- Windows

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/windows/libgopeed.dll github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build windows
```

- macOS

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/macos/Frameworks/libgopeed.dylib github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build macos
```

- Linux

```bash
go build -tags nosqlite -ldflags="-w -s" -buildmode=c-shared -o ui/flutter/linux/bundle/lib/libgopeed.so github.com/GopeedLab/gopeed/bind/desktop
cd ui/flutter
flutter build linux
```

#### الهواتف المحمولة

يتطلب البناء للهواتف المحمولة أيضًا سلسلة أدوات cgo عاملة. ثبّت `gomobile` وهيّئه:

```bash
go install golang.org/x/mobile/cmd/gomobile@latest
go get golang.org/x/mobile/bind
gomobile init
```

الأوامر:

- Android

```bash
gomobile bind -tags nosqlite -ldflags="-w -s -checklinkname=0" -o ui/flutter/android/app/libs/libgopeed.aar -target=android -androidapi 21 -javapkg="com.gopeed" github.com/GopeedLab/gopeed/bind/mobile
cd ui/flutter
flutter build apk
```

- iOS

```bash
gomobile bind -tags nosqlite -ldflags="-w -s" -o ui/flutter/ios/Frameworks/Libgopeed.xcframework -target=ios github.com/GopeedLab/gopeed/bind/mobile
cd ui/flutter
flutter build ios --no-codesign
```

#### الويب

ابنِ تطبيق الويب والخادم:

```bash
cd ui/flutter
flutter build web
cd ../../
rm -rf cmd/web/dist
cp -r ui/flutter/build/web cmd/web/dist
CGO_ENABLED=0 go build -tags nosqlite,web -ldflags="-s -w" -o bin/ github.com/GopeedLab/gopeed/cmd/web
```

## ❤️ شكر وتقدير

### 👥 المساهمون

<a href="https://github.com/GopeedLab/gopeed/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=GopeedLab/gopeed" />
</a>

### 🏢 JetBrains

[![goland](_docs/img/goland.svg)](https://www.jetbrains.com/?from=gopeed)

## 📄 الترخيص

[GPLv3](LICENSE)
