# ADR-0151: Telefona quraşdırılan veb tətbiq və cihaza bildiriş

- Status: Qəbul edilib
- Tarix: 2026-12-29
- Əvəz edir: [ADR-0019](0019-mobile-web-ui.md)-un "Mobil tətbiq yoxdur və olmayacaq" cümləsi. Onun interfeys qərarları qalır

## Kontekst

Komanda Nebula-nı telefonda da işlədir. İki şey çatmırdı: ana ekrandan bir toxunuşla açılmaq və tətbiq bağlı olanda bildiriş
almaq. Qiymət və qaydalar 2026-12-29-da mənbələrin özündən yoxlanılıb (siyahı sonda).

## Seçim

| | Quraşdırılan veb tətbiq (PWA) | Capacitor qabığı | React Native / native |
|---|---|---|---|
| Xərc | 0 | Apple 99 USD/il, Google 25 USD bir dəfə | Eyni haqlar + ikinci interfeysin yazılması |
| Mağaza riski | Yoxdur | Yüksək: Apple 4.2 "yenidən qablaşdırılmış sayt"ı rədd edir | Aşağı |
| Bildiriş | Web Push: Android, iOS 16.4+ (yalnız ana ekrandan) | APNs və FCM, Firebase layihəsi lazımdır | APNs və FCM |
| Giriş | Eyni Keycloak axını, dəyişiklik yoxdur | Sistem brauzeri + deep link, realm-da yeni client | Eyni ilə Capacitor |
| Yeniləmə | Hər deploy ilə dərhal | Qabıq dəyişəndə mağaza yoxlaması | Hər dəyişiklikdə mağaza yoxlaması |
| Baxım | Bir kod bazası | + Xcode, Android SDK, imza açarları, hər il yeni SDK tələbi | İki kod bazası |

**Qərar: PWA.** Daxili alət üçün mağaza yalnız "mağazadan tapmaq" üstünlüyü verir. Bunun əvəzi illik haqq, yoxlama və imza
açarlarıdır. Mağaza lazım olsa, bu işin hamısı orada da istifadə olunur.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Service worker yalnız adında hash olan `/assets/` fayllarını saxlayır. Səhifə, `/config.json` və `/api` ona heç vaxt düşmür | Müştəri məlumatı cihazda qalmır, köhnə səhifə göstərilmir | Offline rejim: məlumatın telefonda saxlanması deməkdir |
| Fayl siyahısı build zamanı yazılır. Yeni versiya dərhal işə düşür və köhnə faylları silir | Hər release təmiz yenilənir | Workbox: 20 sətirlik iş üçün asılılıq |
| Bildirişdə növ və kart nömrəsi var; başlıq, ad və mətn **yoxdur**. Mətni cihazın dilində service worker yazır | Kilid ekranını hamı görür, mesaj Apple/Google serverindən keçir (şifrəli) | Başlığı göstərmək: başlıqda müştəri adı olur |
| Hər cihaz ayrıca yandırır (zəng panelində "Bu cihazda bildiriş"). İcazə yalnız toxunuşdan sonra soruşulur | iOS başqa cür icazə vermir; soruşulmamış sual həmişəlik "yox" alır | Girişdə dərhal soruşmaq |
| Çıxışda cihaz əvvəlcə brauzerdə, sonra serverdə silinir (ən çox 3 saniyə gözləyir). Başqa istifadəçi girəndə əvvəlkinin abunəliyi silinir | Ortaq telefonda başqasının bildirişi görünməsin | — |
| Yalnız vaxtı bitən sessiya bildirişi söndürmür | Əks halda bildiriş 30 dəqiqədən sonra dayanardı. Mətndə məxfi məlumat yoxdur | — |
| 10 saniyənin hadisələri bir göndərişdir, 3-dən çox yeni bildiriş "N yeni bildiriş" kimi gəlir | Səhər xatırlatmaları telefonu 30 dəfə çaldırmasın | — |
| Gecə (22:00–08:00, workspace-in saat qurşağı) göndərilmir, 08:00-da gəlir. Oxunmuş bildiriş göndərilmir | Gecikmə yoxlaması gecəyarısı işləyir | — |
| VAPID açarı ilk istifadədə yaranır, bazada `NEBULA_ENCRYPTION_KEY` ilə şifrəli durur, `rotate-secrets` onu da yeniləyir | Operator üçün yeni addım və yeni sirr yoxdur | `.env`-də açar: əl işi, itəndə bütün cihazlar düşür |
| Şifrələmə (RFC 8291) və VAPID (RFC 8292) Go standart kitabxanası ilə, RFC-nin öz nümunəsi ilə yoxlanılır | Təxminən bir fayl, yeni asılılıq yoxdur | Üçüncü tərəf kitabxanası: təhlükəsizlik kodu üçün əlavə təchizat riski |
| Server yalnız Google, Apple, Mozilla və Microsoft push ünvanlarına göndərir, daxili ünvanlara çıxış bağlıdır | Ünvanı brauzer verir; SSRF-in qarşısı alınır | — |
| İstifadəçiyə ən çox 10 cihaz. 90 gün açılmayan və push xidmətinin tanımadığı (404/410) cihaz silinir | İtmiş telefonlar yığılmır | — |
| CSP-də `worker-src 'self'` açıq yazılır | Əvvəl `script-src`-dən miras qalırdı | — |

`NEBULA_PUBLIC_URL` boşdursa bildiriş söndürülüdür.

## Əlavə (2026-12-29): bildiriş standart olaraq aktivdir

İstifadəçinin qərarı: bildirişi axtarıb yandırmaq lazım olmasın. Brauzer icazəsiz yandırmağa imkan vermir və öz sualını yalnız
toxunuşdan sonra göstərir, ona görə:

- Telefonda və quraşdırılmış tətbiqdə açılışda "Bildirişləri aktiv edin" pəncərəsi özü çıxır. "Aktiv et" telefonun öz sualını açır.
  "İndi yox" bir həftə susdurur. Birbaşa telefonun sualını açmırıq: orada bir dəfə "yox" həmişəlikdir.
- İcazə artıq verilibsə, sual yoxdur: girişdən sonra bildiriş özü qoşulur, çıxışdan sonra yenidən girəndə də. Ortaq telefonda hər
  kəs yalnız öz bildirişini alır.
- "Söndür" seçən adama həmin cihazda nə təklif çıxır, nə də bildiriş özü qayıdır.
- iPhone-da brauzerdə təklif çıxmır, çünki orada bildiriş yalnız ana ekrandakı tətbiqə gəlir.

## Giriş: açıq qalan məsələ

Tokenlər yalnız yaddaşdadır, tətbiq hər açılışda Keycloak-a səssiz yönləndirmə edir. Bu, quraşdırılmış tətbiqdə də eyni kodla
işləyir. Fərqlər:

- iPhone-da ana ekran tətbiqinin kukiləri Safari-dən ayrıdır: ilk açılışda bir dəfə yenidən giriş lazımdır.
- Realm-da SSO sessiyası **30 dəqiqə** hərəkətsizlikdən sonra bitir (ən çox 10 saat), `rememberMe` söndürülüdür. Telefonda bu, demək
  olar hər açılışda şifrə və kod deməkdir. iOS tətbiqi yaddaşdan çıxaranda sessiya kukisi də itə bilər.

Bu, təhlükəsizlik qərarıdır və bu ADR onu **dəyişmir**. Yollar:

| Yol | Üstünlük | Risk |
|---|---|---|
| Olduğu kimi | İtmiş telefon 30 dəqiqəyə bağlanır | Telefonda narahat |
| Passkey (Face ID / barmaq izi) ilə giriş | Sürətli, fişinqə davamlı; sessiya qısa qalır | Keycloak axınının dəyişməsi, hər kəs bir dəfə qeydiyyat edir |
| "Məni xatırla" ilə uzun sessiya | Ən rahat | Kilidsiz və ya itmiş telefonda müştəri məlumatı açıq qalır |

Seçilən yol: passkey, [ADR-0152](0152-passkey-sign-in.md).

## Mağazalar: indi yox

App Store və Google Play-ə çıxmırıq (istifadəçinin qərarı, 2026-12-29): Nebula hər iki platformada mağazasız quraşdırılır, Android-də
brauzerdən, iPhone-da Safari-dən ana ekrana. Ehtiyac yaransa, ən ucuz yol Android üçün Trusted Web Activity, iPhone üçün Capacitor
qabığıdır. Onda Apple (99 USD/il) və Google (25 USD, bir dəfə) hesabları, imza açarları və ayrıca ADR lazım olacaq, qiymət və qaydalar
yenidən yoxlanmalıdır.

## Nəticələr

- Yeni cədvəllər: `push_subscriptions`, `push_keys` (miqrasiya 00094).
- Server ilk dəfə Google, Apple, Mozilla və Microsoft push serverlərinə 443 ilə çıxır. Onlar göndərmə vaxtını və cihazı görür,
  məzmunu yox.
- Android-də ilk yandırma bir neçə saniyə çəkə bilər.
- Köhnə versiyaya qayıtmaq zərərsizdir: səhifə həmişə serverdən gəlir, cədvəllər istifadəsiz qalır.
- **Real iPhone və Android-də hələ yoxlanılmayıb:** quraşdırma, giriş, bildiriş və safe-area. Yalnız masaüstü Chrome-da tam zəncir
  (Google push xidməti ilə) sınanıb.

## Mənbələr

- Apple: [hesab və haqq](https://developer.apple.com/programs/enroll/),
  [App Review qaydaları](https://developer.apple.com/app-store/review/guidelines/),
  [Web Push](https://developer.apple.com/documentation/usernotifications/sending-web-push-notifications-in-web-apps-and-browsers),
  [iOS 16.4](https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/)
- Google: [hesab və haqq](https://support.google.com/googleplay/android-developer/answer/6112435),
  [Trusted Web Activity](https://developer.chrome.com/docs/android/trusted-web-activity/)
- [Capacitor bildirişləri](https://capacitorjs.com/docs/apis/push-notifications)

## Əlavə (2026-12-30): ilk açılış və hesab menyusu

İlk açılışda service worker hələ qeydiyyatdan keçir; tətbiq bunu "dəstəklənmir" saymır, qeydiyyatın bitməsini gözləyir. "Bu cihazda
bildiriş" hesab menyusunda da var və dəstəklənməyən brauzerdə gizlənmir, səbəbi yazır. Sistem icazəsi istifadəçinin toxunuşunu
tələb edir (iOS və Android), ona görə tam avtomatik qoşulma mümkün deyil.
