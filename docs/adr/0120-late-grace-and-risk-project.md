# ADR-0120: Gecikmə güzəşti (3 gün) və gecikən müştərilərin Risk layihəsinə düşməsi

- Status: Qəbul edilib; təkrar "Ödədi" işarəsi üçün ADR-0125 ilə dəqiqləşdirilib
- Tarix: 2026-12-14
- Miqrasiya: 00078
- Əsas: [ADR-0089](0089-linked-overdue-risk.md) (bağlı gecikmə, risk sütunu), [ADR-0102](0102-cumulative-link-lateness.md)
  (kumulyativ risk), [ADR-0055](0055-cycle-due-dates.md) (dövrün "ödənib" sahəsi), [ADR-0079](0079-create-linked-items.md)
  (`create_linked`), [ADR-0061](0061-project-rules.md) (layihə qaydaları), [ADR-0105](0105-card-badges.md) ("Ödədi" günü)

## Kontekst

İstifadəçi qərarları (2026-12-14):

1. Ödəniş günündən sonra **3 gün** ərzində "Ödədi" işarələnməyibsə, risk dəyişmir (0 idisə 0 qalır). Bu 3 gündə
   ödəyən müştəri risksiz qalır. 3 gün keçib hələ ödəməyibsə, gecikmə **son tarixdən** sayılır: 4-cü gün risk 4 olur,
   güzəşt günləri "pulsuz" deyil.
2. Güzəşt bitəndə (yəni REY-in risk pillələrində **sarı** və ya **qırmızı**, 4+ gün) gecikən MAH müştərisi avtomatik
   **Risk (RSK)** layihəsinə düşür, MAH-da da qalır. RSK cədvəli MAH ilə eynidir, üstəlik "Qeyd" sütunu var.
3. Müştəri ödəyəndə ("Ödədi" işarələnəndə) RSK-dakı qeyd **silinir**. Yenidən gecikəndə yeni, boş qeydlə yaranır.
   (Əvvəlki "RSK tarixçə kimi qalsın" fikri bu qərarla əvəz olundu; tarixçə audit jurnalında və risk rəqəmindədir.)

Əvvəlki qaydada (ADR-0102) gecikmə yalnız status "done" olanda bitirdi. FinTez-də "Tamamlandı" üçün "Ödədi" **və**
"Portal" lazımdır, ona görə vaxtında ödəyib portal qeydi gec qoyulan müştəri gecikmiş görünürdü.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Güzəşt **mənbə layihənin** ayarıdır: `project_rules.grace_days` (0–60, boş = **3**). Ayarlar → Layihə → Qaydalar-da "Gecikmə güzəşti (gün)" | Gecikmə MAH-ın ödənişlərinə aiddir; həm risk düsturu, həm `item.late` eyni rəqəmi oxuyur. Mövcud layihə qaydaları ekranı, audit hadisəsi `project_rules.updated` | Düsturun `link`-ində: RSK tətiyi ayrı yerdən oxuyardı, iki rəqəm ayrıla bilərdi. Workspace ayarı: başqa layihələrə də təsir edərdi |
| Güzəşt **daxilində** heç nə sayılmır; güzəşt **keçəndə** bütün günlər son tarixdən sayılır. Həm `@link_overdue`, həm `@link_late_total` üçün; dövr güzəşt daxilində bitibsə (`days_late ≤ grace`) cəmə düşmür | İstifadəçinin sözü ilə eyni; iki daxili dəyər eyni qaydaya tabedir | Güzəşti çıxmaq (4-cü gün = 1): istifadəçi açıq şəkildə rədd etdi |
| Gün sərhədi workspace-in saat qurşağındadır (`(now() AT TIME ZONE w.timezone)::date`), mövcud qaydalarla eyni | Baku vaxtı ilə gecə yarısı | — |
| **"Ödədi" dövrü bitirir.** Ödənib sahəsi = layihənin aylıq dövrünün `paid_field`-i (ADR-0055, MAH-da `paid`). Açıq, ödənməmiş, son tarixi keçmiş kart "Ödədi" alanda gecikmə günləri **o gün** yazılır; sonrakı "Tamamlandı" heç nə əlavə etmir. Ödənmiş açıq kart "indi gecikir" sayılmır | Risk ödənişlə ölçülür, portal qeydi ilə yox. Sahə artıq dövr ayarındadır: ikinci ayar lazım deyil | Yeni `paid_field` ayarı: eyni məna iki yerdə. Audit hadisələrindən hər dəfə hesablamaq (ADR-0105 kimi): risk sorğusunu bahalaşdırardı |
| "Ödədi" səhvən geri alınsa, kart yenidən gecikmiş sayılır (eyni dövr, böyük rəqəm qalır) | Səhv işarə riski gizlətməməlidir | — |
| Yazan yer yenə DB trigger-idir (`items_late_period`), indi sahə dəyişikliyində də işləyir; `nebula.computed_only` yazmalarına baxmır | ADR-0102 ilə eyni səbəb: bütün yazma yollarını tutan tək yer | — |
| Keçmiş: miqrasiya ödənib sahəsi olan layihələrin `item_late_periods` sətirlərini yeni qayda ilə **audit hadisələrindən yenidən qurur** (dəyişikliklərdə `fields.paid`). Test trigger ilə doldurmanın eyni olduğunu yoxlayır | Portal qeydi gec qoyulan keçmiş aylar düzəlir | Köhnə sətirləri saxlamaq: 1–3 gün gec, amma portal ilə 4+ yazılan aylar riskdə qalardı |
| Yeni tətik **`item.late`** ("Güzəşt bitəndə"): planlayıcı hər dəqiqə, açıq, ödənməmiş, gecikməsi güzəştdən böyük kart üçün **kart + son tarix başına bir dəfə** yaradır (`item_late_marks`). Dövr bitəndə (ödəniş, done, dövrün növbəti tarixi) işarə silinir: ödənib geri alınan kart yenidən `item.late` verir | Avtomatlaşdırma mühərriki artıq hər şeyi bilir (şərtlər, audit, after_automation); `item.overdue` 1-ci gün işləməyə davam edir ("Gecikir" statusu, Mattermost) | `item.overdue`-ni 3 gün gecikdirmək: işçilərin 1-ci gün zəngi və mövcud qaydalar dəyişərdi |
| `item.late` yalnız aktiv `item.late` qaydası olan workspace-lər üçün yaranır | Hadisə qaydalar üçündür; qayda sonra saxlansa belə, o an güzəşti keçmiş bütün kartlar növbəti dəqiqə gəlir (keçmişin "doldurulması" özü-özünə) | Hamı üçün: hər gecikən kartda əlavə hadisə, yeni qayda isə köhnələri görməzdi |
| RSK-ya düşmə mövcud **`create_linked`** ilə: indi `item.late` tətiyində də işləyir və sabit sahəsiz ola bilər (`key` boş: "layihədə bu karta bağlı bir canlı qeyd"). Qeyd MAH kartının adı, seçilmiş sahələri ilə yaranır, "əlaqəlidir" linki ilə bağlanır | Təkrar yaratmaz (advisory kilid + yoxlama), link artıq var, audit olunur | `copy_fields create`: link qurmur, `nv_number` ilə uyğunlaşır (eyni müştərinin bir neçə MAH kartı ola bilər) |
| Yeni əməliyyat **`delete_linked`** ("Əlaqəli tapşırığı sil"): `project` — həmin layihədə mənbəyə bağlı canlı qeydlər (ən çox 20) adi silmə ilə silinir (`item.deleted`, `link.removed`, mənbə `automation`). `item.created` tətiyində qadağandır; ciddi layihə və ya təsdiq gözləyən qeyd silinmir, logda yazılır | Yalnız **linklə** bağlı qeydlər silinir — uyğunlaşdırma dəyəri ilə yox, ona görə səhv geniş silmə mümkün deyil. Aylıq bağlanış (`cycle`) yazmaları silmə etmir | Status ilə gizlətmək: istifadəçi "tam sil" seçdi (Qeyd də gedir; auditdə qalır) |
| Avtomatlaşdırmanın yaratdığı qeydin tipi: boş layihədə layihənin **"Yeni işin növü"** (ADR-0087), yoxsa workspace default | RSK boşdur; MAH tipi orada default seçilir. Əvvəl boş layihədə həmişə workspace default götürülürdü (səhv idi) | — |
| Təkrar gecikmə: hər dövr üçün **yeni** RSK qeydi (köhnəsi ödənişdə silinib) | İstifadəçi qərarı (tam sil) | Eyni qeydi bərpa etmək: silinmiş qeyd bərpa olunmur |

### Nümunə (güzəşt 3)

| Son tarix | Bu gün | "Ödədi" | Risk (cari dövr) | RSK |
|---|---|---|---|---|
| 10.12 | 13.12 | yox | 0 | yox |
| 10.12 | 14.12 | yox | 4 | **düşür** |
| 10.12 | 12.12-də işarələnib | bəli | 0 (2 gün ≤ 3) | yox |
| 10.12 | 16.12-də işarələnib | bəli | 6 (qalır, kumulyativ) | **silinir** |

### Bilinən məhdudiyyətlər

- RSK qeydinin son tarixi yoxdur (yalnız sahələr köçürülür): RSK öz gecikmə bildirişlərini vermir. Gecikmə günü REY
  riskində və MAH kartındadır.
- Ödənib sahəsi aylıq dövrü olmayan layihədə yoxdur: orada dövr yalnız "done" ilə bitir (ADR-0102 kimi).
- `item.late` güzəşt dəyişəndə artıq işarələnmiş kartlar üçün təkrar gəlmir; yeni güzəşt növbəti kartlara aiddir.
- "Gecikmə rəngi" sütunları və son tarix nişanı (ADR-0057) 1-ci gündən rənglənir: güzəşt yalnız riskə və `item.late`-ə aiddir.

## Nəticələr

- Miqrasiya 00078: `project_rules.grace_days`, `item_late_marks`, `automation_rules` tətik CHECK-inə `item.late`,
  trigger funksiyasının yeni versiyası və ödənib sahəli layihələrin tarixçəsinin yenidən qurulması. Geri qayıdanda
  köhnə trigger qayıdır, ayar və işarələr silinir, `item.late` qaydaları qalır (işləmir).
- API: `GET/PUT …/projects/{p}/rules` — `grace_days`; qaydalarda tətik `item.late`, `create_linked` `key`-siz,
  yeni `delete_linked`.
- Veb: layihə qaydalarında güzəşt sahəsi; avtomatlaşdırmada yeni tətik və əməliyyat; fəaliyyət lentində
  "3 günlük güzəşt bitdi (N gün gecikir)". 4 dil.
- FinTez (deploydan sonra, audit olunan API ilə, `risk-setup.py`): RSK-nın "Yeni işin növü" = MAH-ın tipi; "Qeyd"
  sahəsi; RSK görünüşü (MAH sütunları + Qeyd); iki qayda — "MAH: güzəşt bitəndə → Risk" (`item.late`, `create_linked`)
  və "MAH: ödəyəndə → Riskdən sil" (`item.updated`, `fields.paid` dəyişib və `true`, `delete_linked`); MAH güzəşti 3.
  Qayda saxlanandan sonrakı dəqiqə hazırda güzəşti keçmiş bütün ödənməmiş MAH kartları RSK-ya düşür.
