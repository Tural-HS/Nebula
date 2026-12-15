# ADR-0134: Hər müştərinin öz etibarnamə müddəti

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: 00090
- Əsas: [ADR-0092](0092-document-templates.md) (şablondan sənəd), [ADR-0097](0097-auto-issue-documents.md) (qayda ilə
  sənəd), [ADR-0099](0099-driver-documents.md) (sürücülər), [ADR-0103](0103-document-direct-sign.md) (təsdiqsiz imza),
  [ADR-0104](0104-manual-issue-payment-day.md) (əl ilə vermə), [ADR-0106](0106-document-payment-schedule.md) (ödəniş
  qrafiki), [ADR-0120](0120-late-grace-and-risk-project.md) (RSK), [ADR-0069](0069-date-reminders-ahead-and-month-counters.md) (tarix
  xatırlatması)

## Kontekst

İndiyə qədər hər etibarnamə şablonun sabit `valid_months = 1` müddəti ilə verilirdi və hər aylıq ödənişdə ("Ödədi")
yenisi buraxılırdı. FinTez müştəriyə görə 1, 3 və ya 6 aylıq etibarnamə vermək istəyir.

İstifadəçi qərarları (2026-12-15, "tövsiyənlə et"):

1. Müddət **müştərinin lizinq kartında** seçilir: "Etibarnamə müddəti" — 1 ay / 3 ay / 6 ay / 12 ay, default 1 ay.
   Sürücülərin etibarnaməsi müştərinin müddəti ilə gedir.
2. Əl ilə verəndə dialoq: başlanğıc tarixi, bitmə tarixini qoyan "1 ay / 3 ay / 6 ay / 12 ay" düymələri və istənilən
   bitmə tarixi üçün təqvim.
3. Etibarnamə hələ qüvvədədirsə, aylıq ödəniş **yenisini buraxmır** (təkrar sənəd və boşa gedən nömrə olmasın; ETB
   nömrələri məktub reyestri ilə ortaq sayğacdadır).
4. Uzun etibarnaməsi olan müştəri RSK-ya düşəndə **yalnız xəbərdarlıq** gəlsin: "etibarnamə DD.MM.YYYY tarixinə qədər
   qüvvədədir". Avtomatik ləğv yoxdur.
5. Bitməyə bir neçə gün qalmış, yenisi verilməyibsə, xatırlatma.
6. Mövcud etibarnamələr dəyişmir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Şablonda yeni ayar **`months_field`**: mənbə qeydin (lizinqin) sahəsi. `number` sahəsi ayı birbaşa saxlayır; `select` sahəsinin hər seçiminin adı ayların sayı ilə **başlamalıdır** ("3 ay", "12 ay", 1–120). Dəyər boşdursa və ya oxunmursa, `valid_months` (fallback) işləyir. `months_field` yalnız `valid_months` ilə | Müddət müştərinin xassəsidir, kartda görünür, adi sahə kimi dəyişir və audit olunur. Seçim siyahısı səhv dəyəri qeyri-mümkün edir | Hər müddət üçün ayrı şablon: nömrə, qayda və şablon faylı təkrarlanardı. Seçim id-sinə ay yazmaq: id-lər təsadüfidir, admin görmür |
| Seçim adı sonradan dəyişdirilsə ("3 ay" → "Üç ay"), həmin müştəri fallback-ə (1 ay) düşür. Şablon saxlananda bütün aktiv seçimlər yoxlanılır | Sadəlik: sahə redaktəsi şablondan xəbərsizdir | Sahə redaktəsini şablona görə bloklamaq: iki modul arasında gizli asılılıq |
| Müddət **hər sənəd verilişində** mənbədən oxunur: yeni müqavilə qaydası (`start_from: loan_date`), aylıq ödəniş qaydası (`start_from: due_date`), əl ilə vermə, "Növbəti dövr üçün yenilə". ADR-0106-nın qrafik hesabı (`scheduleStart`) müştərinin ayları ilə addımlayır | Hər yol eyni nəticə verir | — |
| **Təkrar vermə yoxdur:** ödəniş qrafikinə bağlı qayda (`start_from`) sahibin (müştəri və ya sürücü) seriyasında (şablon + mənbə + sahib) ləğv edilməmiş, canlı sənədlərin ən gec bitmə tarixi **ödənilən dövrün sonuna** (növbəti ödəniş tarixinə) çatırsa, heç nə buraxmır və nömrə xərcləmir. Çatmırsa, yeni sənəd ödəniş tarixindən müştərinin ayları qədər verilir | 3 aylıq müştəri 1-ci və 2-ci ödənişdə yeni sənəd almır, 3-cü ödənişdə (köhnəsi növbəti dövrü əhatə etmir) 3 aylıq yenisini alır. Aylıq müştəri üçün davranış dəyişmir | Ayrı "atla" bayrağı: hər ödəniş qaydasına əlavə ayar, unudulsa təkrar sənəd. Avtomatik ləğv edib yenidən vermək: nömrə itkisi |
| Əl ilə vermədə dialoq: başlanğıc server tərəfindən hesablanır (ADR-0104/0106 ilə eyni, sənədlər panelinin cavabında `start`, `months`), bitmə tarixini düymələr (1/3/6/12) və ya təqvim qoyur; API `POST …/documents` isteğə bağlı `end` qəbul edir: başlanğıcdan sonra, ən çox 120 ay | İnsan xüsusi hal üçün istənilən müddəti seçə bilər; başlanğıc qaydalarla eyni qalır | Başlanğıcı da seçdirmək: qrafikdən ayrılan tarixlər, ADR-0106 ilə ziddiyyət |
| Sonradan əlavə olunan sürücü (`holders: trigger`) müştərinin cari etibarnaməsinin həm başlanğıcını, həm **bitməsini** götürür | Sürücü müştəri ilə eyni gündə bitir, müddət nə olursa olsun | Başlanğıc + müştərinin ayları: əl ilə xüsusi bitmə tarixi seçiləndə ayrılardı |
| Yeni avtomatlaşdırma əməliyyatı **`warn_documents`** ("Qüvvədə olan sənəd xəbərdarlığı"): `template_id`, `match` (issue_document kimi), `project` (isteğə bağlı). Tətiklər: `item.late`, `item.overdue`, `item.updated`. Mənbənin (lizinqin, sürücülər daxil) şablon üzrə **qüvvədə olan** (imzalı və ya yüklənmiş statusda, bitmə tarixi bu gün və ya sonra) sənədləri varsa, `project`-də tətikləyici qeydə bağlı canlı qeydlərə (yoxsa tətikləyicinin özünə) xəbərdarlıq yazılır. `create_linked`-dən sonra işləyir, ona görə yeni RSK qeydi onu alır | RSK qaydası ("MAH: güzəşt bitəndə → Risk") artıq var; əməliyyat ona əlavə olunur. Heç nə ləğv edilmir (istifadəçi qərarı) | Avtomatik ləğv: istifadəçi rədd etdi. Ayrı planlayıcı: `item.late` artıq düzgün anı verir |
| Xəbərdarlığın kanalları: (1) kartda **sistem şərhi** (müəllifsiz, UI-də "Nebula (avtomatik)"): tarix və sənədlərin siyahısı; (2) `document.valid_warning` hadisəsi → layihə üzvlərinə (qonaqlar xaric) yeni bildiriş növü **`document_valid`**; (3) bu hadisəyə abunə olan webhook-lar (Mattermost sətri); (4) layihənin xatırlatma ünvanına (`remind_email`) mail, tarix xatırlatmaları ilə eyni iş | Tarix kartda qalır, bildiriş yalnız RSK-nı görənlərə gedir, kanallar mövcud ayarlardır | Bildirişə mətn əlavə etmək: bildiriş cədvəli yalnız növ saxlayır |
| Xəbərdarlıq hər hədəf qeyd + şablon + bitmə tarixi üçün **bir dəfə** (`date_reminder_runs`, açar `doc_valid:<şablon>`) | Təkrar "Ödədi" işarəsi və ya iş təkrarı spam etmir; yeni etibarnamə (yeni tarix) yenidən xəbər verir | — |
| **Bitmə xatırlatması** mövcud tarix xatırlatmasıdır (ADR-0069/0124: sahə, gün sayı, iş günü — konfiqurasiya olunur). Yeni: verilmiş sənəd **ləğv edilibsə** və ya eyni seriyada **daha yeni** canlı sənəd varsa, xatırlatma göndərilmir | Yenisi verilibsə, köhnənin bitməsi xəbər deyil. FinTez-də ETB layihəsində `poa_valid_until`, 5 iş günü | Yeni xatırlatma mexanizmi: mövcudu artıq mail, Mattermost və in-app verir |
| Mövcud etibarnamələr toxunulmur; mövcud lizinqlər üçün sahə "1 ay" ilə doldurulur (deploy-dan sonra birdəfəlik alət, audit olunan store ilə) | İstifadəçi qərarı 6 | — |

## Nəticələr

- Miqrasiya 00090: `document_templates.months_field` (default `''`, metadata) və `CHECK (months_field = '' OR
  valid_months IS NOT NULL)`; `notifications.kind`-ə `document_valid` (CHECK cədvəli bir dəfə yoxlayır).
- API: şablonda `months_field`; `POST …/items/{n}/documents` gövdəsində `end` (YYYY-MM-DD); sənədlər panelində
  `templates[].start`, `templates[].months`; şərhdə `system`; qaydada `warn_documents`.
- Şablon yeniləməsi (`PATCH /document-templates/{id}`) tam əvəzləmədir: `months_field` göndərilməsə silinir.
- Prod konfiqurasiyası (deploy-dan sonra, audit olunan store ilə, əvvəl dry-run):
  - REY-də `poa_months` "Etibarnamə müddəti" (select: 1 ay / 3 ay / 6 ay / 12 ay), `lizinq` tipinə bağlı; mövcud
    lizinqlərdə "1 ay";
  - etibarnamə şablonunda `months_field = poa_months`;
  - "MAH: güzəşt bitəndə → Risk" qaydasına `warn_documents` (`match: nv_number`, `project: RSK`);
  - ETB xatırlatması `poa_valid_until`: 5 iş günü;
  - Mattermost webhook-u `document.valid_warning` hadisəsini almırsa, əlavə olunur.
- Bilinən məhdudiyyətlər: qaralama (təsdiqlənməmiş) sənəd "qüvvədə" sayılmır; 3 aylıq müştəri gec ödəyəndə köhnə
  etibarnamə bitib yenisi ödənişə qədər verilmir (aylıq müştərilərdə olduğu kimi); qrafikə bağlı olmayan qaydalarda
  (`start_from`-suz) "təkrar vermə yoxdur" yoxlaması işləmir.
