<!-- markdownlint-disable MD033 MD060 -->

<div dir="rtl" lang="ar">

<p align="center">
  <img src="internal/brand/logo.svg" alt="لمحة" width="200" />
</p>

<h1 align="center">لمحة — Lamha</h1>

<p align="center">
  <strong>جمّد الشاشة. حدّد ما يهم.</strong><br/>
  لقطة صامتة ثم طبقة لمحة للتحديد والتحرير —<br/>
  بلا منتقي جنوم أو كدي.<br/>
  <span dir="ltr">Go · GTK4 · Wayland</span>
</p>

<p align="center">
  <a href="https://github.com/Zyzto/Lamha/releases/latest"><img alt="release" src="https://img.shields.io/github/v/release/Zyzto/Lamha?style=flat-square&color=7C2AA8" /></a>
  <a href="https://github.com/Zyzto/Lamha"><img alt="repo" src="https://img.shields.io/badge/github-Zyzto%2FLamha-C0C0C0?style=flat-square" /></a>
  <img alt="go" src="https://img.shields.io/badge/Go-1.26-C0C0C0?style=flat-square&logo=go&logoColor=white" />
  <img alt="gtk" src="https://img.shields.io/badge/GTK-4-7C2AA8?style=flat-square" />
  <img alt="wayland" src="https://img.shields.io/badge/Wayland-GNOME%20%2B%20Plasma-7C2AA8?style=flat-square" />
  <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-AGPL--3.0-7C2AA8?style=flat-square" /></a>
</p>

<p align="center">
  <a href="#لقطات">لقطات</a>
  ·
  <a href="#ماذا-تقدّم">ماذا تقدّم؟</a>
  ·
  <a href="#التثبيت">التثبيت</a>
  ·
  <a href="#التطوير">التطوير</a>
  ·
  <a href="#البنية-باختصار">البنية</a>
  <br/>
  <a href="README.md"><span dir="ltr">English</span></a>
</p>

<p align="center">
  الاسم من العربية: <strong>لمحة</strong>
  (<span dir="ltr"><em>lamḥa</em></span>) — نظرة سريعة تلتقط الشاشة.<br/>
  والاسم اللاتيني <span dir="ltr"><strong>Lamha</strong></span> مأخوذ منه.
</p>

</div>

---

<div dir="rtl" lang="ar">

## لقطات

<div dir="ltr">
<p align="center">
  <img src="screenshots/Home_Light.png" alt="الرئيسية — السجل والمعاينة" width="640" />
</p>

<p align="center">
  <img src="screenshots/Annotate_Light.png" alt="التحرير — الأدوات والألوان وسمك الخط" width="640" />
</p>

<p align="center">
  <img src="screenshots/Toolbar.png" alt="شريط أدوات طبقة الالتقاط — الأدوات والألوان وسمك الخط" width="720" />
</p>
</div>

<p align="center">
  <sub>الرئيسية · التحرير · شريط الطبقة</sub>
</p>

<details>
<summary>السمة الداكنة</summary>
<div dir="ltr">
<p align="center">
  <img src="screenshots/Home_Dark.png" alt="الرئيسية — داكن" width="640" />
</p>
<p align="center">
  <img src="screenshots/Annotate_Dark.png" alt="التحرير — داكن" width="640" />
</p>
</div>
<p align="center">
  <sub>الرئيسية · التحرير</sub>
</p>
</details>

</div>

---

<div dir="rtl" lang="ar">

## ماذا تقدّم؟

| | |
|---|---|
| **التقاط صامت** | التقاط الشاشة عبر صدفة جنوم أو كوين أو Spectacle أو بوابة لقطات الشاشة. |
| **التحديد** | المنطقة والشاشة الكاملة في طبقة لمحة؛ النافذة عبر لقطة Wayland صامتة ثم اختيارها بالمؤشر داخل لمحة. |
| **التحرير** | قلم، سهم، مستطيل، شكل بيضاوي، تظليل، تمويه، خطوات مرقّمة، نص، محو سحري، محو منطقة. |
| **تحريك وتعديل** | اسحب العلامات، غيّر لونها، تراجع / إعادة، كرّر، احذف. |
| **العدسة** | عدسة دائرية تحت المؤشر. التمرير يغيّر الحجم، والإعدادات تضبط التكبير (2×–10×). |
| **في الخلفية** | أغلق النافذة لإخفائها. التقط من اللوحة أو اختصارات النظام أو `lamha --capture=`. |
| **السجل** | لقطات محلية، معاينة، نسخ، إعادة **التحرير**، ونسخ اختياري عند الحفظ. |
| **اللغات** | العربية (من اليمين لليسار) والإنجليزية. |

**أوضاع الالتقاط**

| الوضع | السلوك |
|--------|--------|
| **منطقة** | تجميد ثم سحب منطقة وتحريرها. |
| **نافذة** | وجّه المؤشر إلى نافذة وانقر عليها لتحريرها. يُطلب إذن لقطة Wayland عند الحاجة فقط. |
| **شاشة** | تجميد الشاشة كلها ثم تحريرها. |

يمكن الانتظار ثانية إلى عشر ثوانٍ حتى تظهر القوائم وحالات التمرير. يخفي التقاط
النافذة لمحة، يأخذ لقطة Wayland صامتة، ثم يتيح اختيار النافذة بالمؤشر داخل لمحة.
إذا لم يوفّر سطح المكتب هندسة النوافذ عبر AT-SPI، اسحب حدود النافذة كخيار بديل.

تعيدك اللقطات التي تبدأ من الاختصارات أو اللوحة أو `--capture` إلى سطح المكتب
دون إعادة فتح نافذة السجل. يُحفظ طلب واحد عند ضغط الاختصار أثناء حفظ لقطة،
ولا ينشئ تكرار الضغط أثناء التقاط الشاشة طبقات إضافية. يظهر حوار إذن لقطة
الشاشة عند رفض الوصول فقط، دون فتح نافذة السجل.

تُرسل الصور المنسوخة من طبقة التحرير إلى حافظة Wayland بنوع `image/png` قبل
إغلاق الطبقة، حتى لا تسجّل أدوات سجل الحافظة في جنوم بايتات PNG كنص. احذف يدويًا
العناصر القديمة التي سُجّلت بشكل تالف.

تُحفظ اللقطات في `~/Pictures/Screenshots` (أو في مجلد `Screenshots` داخل مجلد الصور المحدد في XDG). يمكنك تغيير مكان الحفظ واختيار PNG (دون فقدان الجودة، وهو الخيار الافتراضي) أو JPEG XL (دون فقدان الجودة) أو JPEG أو AVIF (ملفات أصغر مع فقدان بعض الجودة) من الإعدادات ← الالتقاط. تحتفظ اللقطات الحالية بصيغتها عند تحريرها. يتضمن التطبيق مرمّزَي JPEG XL وAVIF دون الحاجة إلى أدوات إضافية، ويدعم المعاينة والتحرير بالصيغ الأربع. تُنسخ صور JPEG XL وAVIF إلى الحافظة بصيغة PNG للتوافق.

### الخطوط واللغات

يتضمن التطبيق الخطوط العادية والعريضة من Noto Sans وNoto Sans Arabic وNoto Sans Mono
داخل الملف التنفيذي وAppImage. تُسجّل الخطوط بأسماء خاصة بعملية التطبيق، فلا تتأثر
الواجهة والتعليقات بخط النظام الافتراضي أو إصدار Noto المثبت. يبقى حجم خط سطح المكتب
وتكبيره محفوظين، مع استخدام خطوط النظام احتياطيًا للكتابات الأخرى.

يتضمن AppImage إعداد Fontconfig قابلًا للنقل، ويصلح مسارات الخطوط القديمة الموروثة
من تثبيت آخر. تُخزّن الخطوط مؤقتًا في `$XDG_CACHE_HOME/lamha/fonts`، ويُستخدم مجلد
مؤقت بديل إذا تعذر الوصول إليه. يُتحقق من الملفات المخزّنة قبل استخدامها.
تخضع الخطوط [لترخيص SIL Open Font License](internal/typography/fonts/OFL.txt).

### تقارير الأعطال

تحتفظ لمحة بسجل صغير وتقرير أعطال محليين في `$XDG_STATE_HOME/lamha` (عادةً
`~/.local/state/lamha`). إذا أُغلقت لمحة بشكل غير متوقع، تعرض التقرير عند التشغيل
التالي مع حقل مسار للقراءة فقط وأزرار النسخ والفتح ورابط بلاغ GitHub مُعبّأ مسبقًا؛
وتبقى مجموعة الأزرار إلى اليمين في الواجهة العربية. لا تُرفع أي بيانات تلقائيًا؛
راجع التقرير واحذف التفاصيل الخاصة قبل إرساله.

</div>

---

<div dir="rtl" lang="ar">

## التثبيت

### إصدارات GitHub

البناء الموسوم ينشر ثنائي لينكس وAppImage:

- [أحدث إصدار](https://github.com/Zyzto/Lamha/releases/latest)
- `lamha-YY.0M.MICRO-linux-x86_64` — ثنائي مستقل (يحتاج GTK 4.22+ وGLib 2.86+ على الجهاز)
- `Lamha-YY.0M.MICRO-x86_64.AppImage` — GTK 4 مضمّن؛ يحتاج glibc 2.35+ (أوبونتو 22.04 وفيدورا 36 وديبيان 12 وما بعد)

اجعل الـ AppImage قابلاً للتنفيذ ثم شغّله. يستطيع [AppImageUpdate](https://github.com/AppImage/AppImageUpdate) متابعة `https://github.com/Zyzto/Lamha/releases/latest`. الإصدارات تقويمية مثل الجَنَان: `YY.0M.MICRO` (كان أول إصدار في أغسطس 2026 هو `26.08.0`). يبدأ الوسم بـ `v` ويتبعُه الرقم الموجود في ملف `VERSION`.

### من المصدر

ضع `bin/lamha` في `PATH` ثم:

| الملف | الوجهة |
|------|--------|
| `data/io.github.lamha.Lamha.desktop` | `~/.local/share/applications/` |
| `data/icons/hicolor/scalable/apps/io.github.lamha.Lamha.svg` | `~/.local/share/icons/hicolor/scalable/apps/` |

في جنوم: الإعدادات ← لوحة المفاتيح، أو **الاختصارات** داخل لمحة. في بلازما: إعدادات النظام ← الاختصارات.

### AppImage

يحتاج Go وملفات تطوير GTK4 وPipeWire و`pkg-config` و`curl`:

```bash
make appimage
```

يسحب السكربت [linuxdeploy](https://github.com/linuxdeploy/linuxdeploy) ويكتب الحزمة تحت `dist/`. تجميع GTK4 أوثق على توزيعة FHS عادية (فيدورا، أوبونتو). على NixOS ابنِ الـ AppImage من حاوية أو نظام لينكس آخر إن تعذّر جمع مكتبات المضيف.

</div>

---

<div dir="rtl" lang="ar">

## التطوير

**المتطلبات:** Go `1.26.10` أو أحدث · GTK4 · PipeWire (`libpipewire-0.3`) · `pkg-config`

على NixOS (أو مع Nix):

```bash
nix develop
make run
```

أو ثبّت حزمة تطوير GTK4 و`pkg-config` وGo ثم:

```bash
go run ./cmd/lamha
```

التقاط دون فتح النافذة أولاً (يُمرَّر إلى النسخة العاملة):

```bash
lamha --capture=area
lamha --capture=window
lamha --capture=screen
```

يكتب مثال البوابة وPipeWire المستقل الإطار الذي تختاره في
`window_capture.png` (أو في مسار يُمرّر كوسيط أول)، ويستخدم منتقي النوافذ فقط
(`types=2`):

```bash
go run ./cmd/window-capture
```

```bash
make test
make build
make fmt
lamha --version
```

لنشر إصدار: حدّث `VERSION` (أو `bash scripts/ci/next_version.sh`) ثم:

```bash
git tag "v$(tr -d '[:space:]' < VERSION)"
git push origin master --follow-tags
```

Actions تختبر وتبني الثنائي والـ AppImage وترفقهما بإصدار GitHub.

</div>

---

<div dir="rtl" lang="ar">

## البنية باختصار

- **الواجهة** — GTK4 (gotk4)، طبقة والتقاط، عربية عبر `internal/i18n`
- **الالتقاط** — صدفة جنوم ← gnome-screenshot ← كوين ← Spectacle ← بوابة صامتة
- **اختيار النافذة** — لقطة Wayland صامتة ← هندسة النوافذ عبر AT-SPI ← تحديد بالمؤشر ← قصّ الإطار (مع السحب كخيار بديل عند غياب البيانات)
- **التحرير** — مستند `internal/annotate` (تراجع، اختبار إصابة، شبكة نقطية)
- **اللوحة** — StatusNotifierItem + DBusMenu
- **الإعدادات والاختصارات** — `~/.config/lamha/`

```text
اللوحة / سطر الأوامر / إجراءات سطح المكتب
        ↓
التقاط صامت (صدفة جنوم / كوين / Spectacle)
        ↓
طبقة لمحة (تحديد + تحرير)
        ↓
معاينة / حافظة / سجل محلي

يلزم التقاط النافذة أيضاً:

اللوحة / سطر الأوامر / إجراءات سطح المكتب
        ↓
لقطة Wayland صامتة (بوابة احتياطية)
        ↓
هندسة النوافذ عبر AT-SPI
        ↓
طبقة لمحة (تحديد النافذة بالمؤشر + تحرير)
```

هذه قاعدة التقاط متينة، وليست ادّعاءً لكل ميزات ShareX. الخطوات التالية المفيدة: وجهات الرفع والبحث في السجل.

</div>

---

<div dir="rtl" lang="ar">

## الرخصة

[AGPL-3.0](LICENSE) — استخدم وادرس وعدّل وأعد التوزيع بحرية؛ إن شغّلت نسخة
معدّلة كخدمة على الشبكة، يحق لمستخدميها الحصول على المصدر.

الاسم **لمحة** والكلمة اللاتينية <span dir="ltr">**Lamha**</span> والشعار ليست
مشمولة بتلك الرخصة. انسخ الشيفرة إن شئت، لكن أصدر الفرع باسم وأيقونة مختلفين.

</div>

---

<p align="center">
  من <a href="https://shenepoy.com"><strong>shenepoy</strong></a>
  ·
  <a href="https://github.com/Zyzto">GitHub</a>
</p>
