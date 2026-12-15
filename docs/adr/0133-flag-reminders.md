# ADR-0133: İşarələnməyən qutucuqlar üçün gündəlik xatırlatma

- Status: Qəbul edilib
- Tarix: 2026-12-15
- Miqrasiya: 00089
- Əsas: [ADR-0069](0069-date-reminders-ahead-and-month-counters.md) (tarix xatırlatmaları),
  [ADR-0070](0070-reminder-mail-to-one-address.md) (layihənin xatırlatma ünvanı),
  [ADR-0071](0071-date-reminder-renewal-status.md) (işarələnənə qədər hər gün), [ADR-0129](0129-project-mail-only.md)

## Kontekst

Reyestrdə (REY) hər maliyyə icarəsi müqaviləsinin iki bir dəfəlik qutucuğu var: "SMS Radar" və "Portalda
qeydiyyat". İstək: bunlar aktivləşdirilməyən hər müştəri üçün Mattermost-a, bizeyaz@ mailinə və Nebula-da
bildiriş getsin — **aktivləşənə qədər**.

Mövcud mexanizmlərin heç biri bunu ayarla etmir:

- Tarix xatırlatmaları (ADR-0069/0071/0124) bir **tarix** sahəsinə bağlıdır; qutucuq tarix deyil.
- Avtomatlaşdırma qaydalarının (`item.created/updated/overdue/late`) gündəlik tetikləyicisi yoxdur; `item.created`
  bir dəfə işləyir, "işarələnənə qədər" yoxdur.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Layihə qaydalarına yeni ayar: `flag_reminder: {fields: [boolean sahələr, 1–5], notify: "assignee" \| "viewers"}` | Ayar tarix xatırlatmalarının yanındadır, audit olunur (`project_rules.updated`), başqa layihədə də işlənə bilər | REY-ə xüsusi kod: başqa qutucuq üçün yenə kod lazım olardı |
| Planlayıcı hər gün xülasə saatından sonra, **bazar və bayram da daxil**, sahələrdən ən azı biri işarələnməmiş hər açıq qeydi bir dəfə elan edir; hamısı işarələnəndə və ya qeyd bağlananda dayanır | İstifadəçinin seçimi: "hər gün, bazar da daxil" | Yalnız iş günləri: istək deyil |
| Yalnız **növü bu sahəni daşıyan** qeydlər yoxlanılır (`item_type_fields`) | REY-də "Sürücü" və "Tapşırıq" qeydləri də var; onlarda bu sahələr yoxdur və xatırlatma səs-küy olardı | Bütün qeydlər: sürücülər hər gün "aktivləşdirilməyib" görünərdi |
| Elan mövcud `item.date_reminder` hadisəsidir (`kind: "flags"`, işarələnməyən sahələrin adları) | REY-in Mattermost webhook-u artıq `item.date_reminder`-ə abunədir; tətbiqdaxili bildiriş növü `date_reminder` istifadə olunur — yeni bildiriş növü və CHECK dəyişikliyi lazım deyil (paralel miqrasiyalar həmin CHECK-i yenidən yazır) | Yeni hadisə/bildiriş növü: webhook abunəsi, CHECK və UI-də daha çox dəyişiklik, açıq PR-larla toqquşma |
| Mattermost: "⚠️ REY-12 Ad — aktivləşdirilməyib: SMS Radar, Portalda qeydiyyat" | Hansı qutucuğun qaldığı bir baxışda görünür | — |
| Mail: bir run-un bütün elanları layihənin xatırlatma ünvanına (`remind_email`, REY-də bizeyaz@) **bir mail** kimi, birbaşa (ADR-0129 qaydası) | Hər müştəri üçün ayrı mail gündə onlarla mail olardı | — |
| Tətbiqdaxili bildiriş `notify` ilə: `assignee` — yalnız qeydin icraçısı (icraçı yoxdursa heç kim); `viewers` — tarix xatırlatmaları kimi `remind_project`-i görənlər (qonaqlar yox) | İstifadəçinin seçimi REY üçün: kartın icraçısı | Həmişə görənlər: istək deyil |
| Gündəlik elanlar `date_reminder_runs`-da (`field_key '#flags'`, `due = day = bu gün`) qeyd olunur | Təkrar işə salınan tick eyni gün ikinci dəfə elan etmir; yeni cədvəl lazım deyil | — |
| Bildirişin başlığı bütün dillərdə ümumi "⏳ Xatırlatma" olur | Eyni növ artıq həm tarix, həm qutucuq xatırlatmasıdır; təfərrüat Mattermost və maildədir | — |

## Nəticələr

- Miqrasiya 00089: `project_rules.flag_reminder jsonb` (NULL = söndürülü). Yalnız metadata, millisaniyəlik kilid.
- Xülasə saatından sonra yaradılan qeyd növbəti tick-də (1 dəqiqə ərzində) elan olunur, sonra hər gün.
- Bir run-da ən çox 200 elan; qalanlar növbəti tick-də.
- FinTez REY: `{fields: [sms_radar, portal_registered], notify: assignee}`; `remind_email` = bizeyaz@ (artıq var).
  Yandırılanda prod-da 76 müqavilənin hamısı işarəli olduğundan heç bir elan getmir.
- Geri qaytarma: Down sütunu silir; əvvəlki image sütunu oxumur və gündəlik elan dayanır.
