# ADR-0119: "Tələblərim"-dən iş yoldaşına tələb (tapşırıq və ya status sualı)

- Status: Qəbul edilib
- Tarix: 2026-12-14
- Əsas: [ADR-0017](0017-in-app-notifications.md) (bildiriş mərkəzi), [ADR-0032](0032-intake-forms.md) ("Tələblərim"),
  [ADR-0096](0096-direct-mail.md) (birbaşa mail), [ADR-0097](0097-auto-issue-documents.md) (gələn bildirişin səsi və toast-u)

## Kontekst

"Tələblərim" indiyədək yalnız formalarla göndərilən müraciətləri göstərirdi (ADR-0032). FinTez istəyi: direktor
kiməsə yeni tapşırıq verir və ya bir işin statusunu soruşur; bunu "Tələblərim"-də yaradıb həmin adama göndərir.
Alan şəxs bunu digər bildirişlərdən **fərqli görünən** və **fərqli səslə** gələn bildiriş kimi alır.

Bildirişlər indiyədək yalnız tapşırığa (item) bağlı idi (`project_id`, `item_id` məcburi). İki yol var idi:
tələbi ayrıca "Tələblər" layihəsində adi tapşırıq etmək (şərh, fayl, tarixçə hazır, amma layihəni görən hər kəs
bütün tələbləri görür) və ya yalnız iki nəfərin gördüyü yüngül tələb. İstifadəçi (2026-12-14) **iki nəfərlik
tələbi** və alana **dərhal birbaşa maili** seçdi.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Yeni `member_requests` cədvəli (miqrasiya 00076): iş yeri, göndərən, alan, mətn (1–4000 simvol), istəyə bağlı tapşırıq, status (`open`/`done`), bir cavab (dəyişdirilə bilər), oxunma vaxtları | Tələb iki nəfərin arasındadır; tapşırığın iş axını, sahələri, təsdiqləri lazım deyil | "Tələblər" layihəsində tapşırıq: layihəni görən hər kəs (adminlər daxil) bütün tələbləri oxuyar; gizli layihə də hər üzvünə hamısını göstərir |
| Tələbi **yalnız göndərən və alan** oxuyur; adminlər və sahib də yox. Başqası üçün hər əməliyyat 404-dür | Direktorun şəxsi sualı şöbəyə açılmamalıdır; mövcudluğu da bilinməsin | Adminlərə göstərmək (ADR-0013 modeli): istifadəçi "iki nəfərlik" seçdi |
| Mətn heç vaxt hadisə (event) payload-una yazılmır; hadisədə yalnız `recipient_id` (və cavabda `replied`) var | Audit jurnalı, sübut ixracı (ADR-0029) və webhook-lar "kim kimə nə vaxt" görür, "nə" görmür. Yoxluq (absence) qeydi ilə eyni qayda | Mətni payload-a yazmaq: adminin audit jurnalında görünərdi |
| `member_request` hadisələri heç bir webhook-a (`*` abunəsi daxil) və avtomatlaşdırmaya getmir | Mattermost kanalı şəxsi sualı görməməlidir | Webhook-un özü süzsün: hər kanal ayrı-ayrı konfiqurasiya, sızma riski |
| Göndərən: iş yerinin üzvü (qonaq yox). Alan: başqa aktiv üzv (qonaq yox, özü yox). Servis token-ləri göndərə bilmir | Tələb insandan insanadır; qonaq yalnız oxuyur | Qonağa tələb: cavab yaza bilməz |
| Tapşırıq bağlantısı açarla (`MAH-31`): göndərən onu görməlidir (görmədiyi tapşırıq "yoxdur" kimi rədd olunur). Oxuyanda tapşırıq yalnız **oxuyanın** görə bildiyi layihədədirsə göstərilir | Gizli layihənin (ADR-0013) adı və başlığı tələb vasitəsilə sızmamalıdır | Bağlantını hamıya göstərmək: gizli başlıq sızar |
| Cavab yalnız alandan: mətn cavabı, "Bitdi", ya ikisi birlikdə. "Bitdi" bir dəfədir (təkrarı heç nə dəyişmir). Göndərən tələbi **geri götürə** bilər (silinir, bildirişləri də) | Sadə həyat dövrü: "soruşdu → cavab verdi → bitdi" | Söhbət zənciri: v1 üçün artıqdır, lazım olsa tapşırığa çevrilə bilər |
| Bir göndərənin bir iş yerində ən çox 200 açıq tələbi; göndərmə dəqiqədə ~12 (burst 10) ilə limitlidir | Səhv işləyən klient iş yoldaşının qutusunu doldurmasın | Limitsiz: spam |
| Üzv iş yerindən çıxanda onun göndərdiyi və aldığı tələblər silinir (FK `CASCADE`); tapşırıq silinəndə yalnız bağlantı düşür | Bildirişlərlə eyni tenant modeli (ADR-0017) | Tələbləri saxlamaq: artıq üzv olmayan adama aid məlumat |
| Bildirişlər cədvəli üçüncü hədəf alır: `request_id` (CASCADE), `project_id`/`item_id` boş ola bilər, CHECK: ya tapşırıq, ya tələb. Növlər: `request` (alana), `request_replied`, `request_done` (göndərənə) | Bir zəng düyməsi, bir sayğac, bir saxlama qaydası; mövcud outbox (`notifications.create` işi) və idempotentlik olduğu kimi | Ayrı "tələb bildirişləri" sistemi: ikinci sayğac, ikinci polling |
| Tələb bildirişi tələb mövcud olduqca görünür (öz alıcısınındır); geri götürüləndə CASCADE ilə silinir | Layihə gizliliyi yoxlaması tələbə aid deyil | — |
| Yeni tələb alana **dərhal birbaşa mail** ilə gedir (ADR-0096 `direct`): bildiriş ünvanını və gündəlik toplu maili keçir; dedupe açarı `mrq:<event id>`. Cavab və "Bitdi" mail göndərmir (tətbiqdaxili bildiriş) | İstifadəçi seçimi; tələb cavab gözləyir, səhərə qalmamalıdır | Gündəlik toplu mail (`bizeyaz@`): şəxsi sual ortaq qutuya düşərdi |
| Mattermost/chat-a göndərilmir | Kanal ortaqdır; tələb iki nəfərlikdir. Fərdi chat bildirişi Nebula-da hələ yoxdur | — |
| Veb: "Tələblərim" üç tab — **Mənə gələnlər**, **Göndərdiklərim**, **Formalar** (köhnə siyahı); `?tab` olmadan yeni xəbər olan ilk tab açılır (yoxdursa "Mənə gələnlər") — formaya cavab gözləyən müraciətçi xəbəri boş tabda itirmir; "Yeni tələb yarat" dialoqu (iş yeri bir neçədirsə seçim, üzv, mətn, istəyə bağlı tapşırıq açarı); `/requests/m/:id` səhifəsində cavab, "Bitdi", geri götür | Bir yer: həm formalar, həm üzvlər arası tələblər "Tələblərim"-dədir | Ayrıca səhifə: başlıqda daha bir düymə |
| Fərqli görünüş: zəng siyahısında kəhrəba (amber) sol zolaq, 📨 və "Tələb" nişanı, mətnin əvvəli; toast da kəhrəba, 📨, "Aç" düyməsi ilə, 30 s qalır | Digər bildirişlərdən baxmadan seçilir | Yalnız ikon: siyahıda kifayət qədər seçilmir |
| Fərqli səs: Web Audio ilə yaradılan qısa "tık-tık + qalxan iki not" (üçbucaq dalğa, < 1 s); adi bildiriş iki yumşaq sinus notudur. Fayl, CDN, lisenziya yoxdur. Bildiriş panelindəki mövcud səs düyməsi (🔊/🔇) hər ikisini söndürür. Brauzerin autoplay qaydası: istifadəçi səhifəyə toxunmayıbsa səs sakitcə buraxılır, məcbur edilmir | Kodla yaradılan səs: yüklənmir, keşlənmir, lisenziya sualı yoxdur. Bir sorğuda bir səs: tələb varsa tələbin səsi | Audio fayl: lisenziya və yükləmə; ayrıca səs ayarı: iki düymə çaşdırır |
| Başlıqdakı "Tələblərim" nişanı: formaların yenilikləri + açılmamış gələn tələblər + oxunmamış cavablar | Tələb gəldiyini zəngdən başqa yerdə də görmək | — |

## Nəticələr

- Miqrasiya 00076: yeni cədvəl; `notifications`-da `DROP NOT NULL` və sütun əlavəsi yalnız metadata-dır, iki CHECK
  cədvəli bir dəfə yoxlayır (180 günlük saxlama ilə kiçikdir). Geri qaytarmada tələb bildirişləri silinir.
- Köhnə image tələb bildirişlərini oxumur: geri qayıdanda əvvəl miqrasiya geri qaytarılmalıdır (`down`), yoxsa
  `project_id` boş sətirlər köhnə sorğularda düşür (JOIN) — xəta yox, sadəcə görünmür.
- Adminlər tələbin mətnini görmür; audit jurnalında `request.created/replied/done/deleted` hadisələri (kim, kimə,
  nə vaxt) qalır.
- Tələblərin saxlama müddəti yoxdur (bildirişlərdən fərqli); lazım olsa ayrıca qərar.
- Söhbət zənciri, fayl, son tarix və tələbi tapşırığa çevirmək gələcək işdir.
- Səs yalnız tab açıqdırsa və polling-də (30 s, ADR-0017) gəlir; tab gizli olanda polling dayanır, səs tab fokus
  alanda çalınır.
