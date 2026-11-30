# ADR-0069: Tarixlərə qabaqcadan xatırlatma və aylıq sayğaclar

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0054](0054-date-reminders.md) (ad günü xatırlatması), [ADR-0061](0061-project-rules.md) (layihə qaydaları), [ADR-0065](0065-project-counters-and-category-filter.md) (sayğaclar), [ADR-0068](0068-digest-days-off-and-ahead.md)

## Kontekst

FinTez iki şey istədi:

1. Reyestrdə (REY) KASKO və İcbari sığortanın bitmə tarixindən **7 gün əvvəl** xəbərdarlıq: həm Nebula-da
   (Mattermost kanalı, tətbiq), həm də mail ilə — aylıq hesabatı görən hər kəsə.
2. Aylıq hesabatda (MAH) cədvəlin üstündəki sayğaclar ("Hamısı", "Tamamlanmış"...) **həmin ay** üçün olsun:
   gələn aya keçmiş kartlar (ləğv edilmiş, qabaqcadan ödənmiş) sayılmasın.

Ad günü xatırlatması (ADR-0054) illik təkrardır, bir sahə və yalnız tətbiqdaxili bildirişdir; qabaqcadan
xəbər, bir neçə sahə və mail onun əhatəsindən kənardır.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Layihə qaydalarında `reminders`: `[{field, days}]` (ən çox 5 tarix sahəsi, 1–60 gün) və `remind_project` (kimin görənləri alsın; boş = layihənin özü) | Ayar qaydaların yanındadır; REY-in xəbərdarlığını MAH-ı görənlər alır | Avtomatlaşdırma qaydası: tetikləyicinin parametrləri yoxdur, planlayıcı yoxdur |
| Planlayıcı hər gün xülasə saatından sonra tarixi `[bu gün, bu gün + days]` aralığında olan işlər üçün **`item.date_reminder`** hadisəsi yaradır; `date_reminder_runs (item, field, date)` hər tarixi bir dəfə elan edir | Gecikmiş işə salma və ya buraxılmış gün xəbəri itirmir; tarix dəyişəndə (yenilənmə) yeni xəbər gəlir | Yalnız "düz 7 gün qalanda": bir gün buraxılsa xəbər itir |
| Hadisə: tətbiqdaxili bildiriş (`date_reminder`) və **hər alıcıya ayrıca mail** (bir məktubda ortaq siyahı yox), hər ikisi həm bildiriş layihəsini, həm də işin layihəsini görən üzvlərə (qonaqlar yox) | Mail görə bilmədiyi məlumatı sızdırmır; ünvanlar bir-birinə görünmür | Bütün adminlərə: istəyə uyğun deyil |
| Webhook-lar `item.date_reminder`-ə abunə olur; çat mətni: "⏳ REY-12 Ad — KASKO bitmə: 07.12.2026 (7 gün qalıb)" | Mattermost kanalı mövcud mexanizmlə | — |
| `queue_scope: "month"`: öz son tarix şərti olmayan sayğaclar (Hamısı, Tamamlanmış, Mənim...) yalnız bu ayın siyahısını sayır; klikləyəndə cədvələ də "Son tarix: Bu ay" düşür. Gecikən, Bu həftə, Bu ay bitir öz şərtini saxlayır | Sayğac və klik eyni siyahını göstərir | Həmişə aylıq: başqa layihələr üçün yanlışdır |
| Ayarlar formu saxlayanda formada olmayan sahələri (hesabat paneli) olduğu kimi göndərir | Əvvəl formu saxlamaq hesabat panelinin ayarını silirdi | — |

## Nəticələr

- Miqrasiya 00050: `project_rules.reminders`, `remind_project`, `queue_scope`; `date_reminder_runs`; bildiriş növü `date_reminder`.
- İlk işə salmada artıq 7 gün içində olan tarixlər dərhal elan olunur.
- FinTez: REY — KASKO bitmə və İcbari bitmə, 7 gün, alıcı MAH-ı görənlər; Tapşırıqlar webhook-u `item.date_reminder`
  alır və REY layihəsi ona əlavə olunur (REY-də status dəyişikliyi olmur, əlavə səs-küy yoxdur); MAH — `queue_scope: month`.
- Mail üçün iş sahəsinin SMTP ayarı (mail.fintez.az) işlədilir; SMTP sönükdürsə mail sakitcə atlanır.
