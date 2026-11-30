# ADR-0071: Tarix xatırlatmalarında görülmə statusu

- Status: Qəbul edilib
- Tarix: 2026-11-30
- Əsas: [ADR-0069](0069-date-reminders-ahead-and-month-counters.md), [ADR-0070](0070-reminder-mail-to-one-address.md)

## Kontekst

KASKO və İcbari bitmə xatırlatması (ADR-0069) hər tarix üçün bir dəfə gəlirdi və yenilənmənin edilib-edilmədiyi
heç yerdə görünmürdü. FinTez istədi ki, hər icarədə KASKO və İcbari üçün **görülmə statusu** olsun və
xatırlatma "Görüldü" seçilənə qədər **hər gün** təkrarlansın.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Xatırlatma qaydasına istəyə bağlı `status_field` (select sahəsi), `pending` və `done` seçimləri | Status işin öz sahəsidir: cədvəldə, filtrdə, tarixçədə görünür | Ayrıca tapşırıq işi: ikinci siyahı, daha ağır; bəli/xeyr işarəsi: avtomatik sıfırlanmır |
| Statuslu qayda: tarix `days` gün qalandan başlayaraq **hər gün** xatırladır, tarix keçsə də, status `done` olana və ya iş bağlanana (done/canceled) qədər | Yenilənmə unudulmur | Bir dəfə: unudula bilir |
| Hər xatırlatma statusu `pending` edir (sistem dəyişikliyi: `item.updated` hadisəsi, tarixçə) | Kim nəyin gözlədiyini görür | — |
| Tarix ilk dəfə pəncərəyə düşəndə status `done` olsa da xatırladır və `pending` edir | Köhnə `done` əvvəlki tarixə aiddir; yenilənəndə yeni bitmə tarixi yazılır | `done`-a baxmaq: köhnə status yeni tarixi gizlədərdi |
| Status yazıla bilmirsə (məs. iş təsdiq gözləyir), xatırlatma yenə gedir, status dəyişmir (savepoint) | Bir iş bütün dövrü dayandırmır | — |
| Statussuz qayda əvvəlki kimidir: hər tarix üçün bir dəfə | Geriyə uyğunluq | — |
| Mesajlarda keçmiş tarix "N gün keçib"; mail başlığı "Tarix xatırlatmaları:"; tətbiqdaxili bildiriş "⏳ Tarix xatırlatması" | Keçmiş tarix "yaxınlaşır" deyil | — |

## Nəticələr

- Miqrasiya 00052: `date_reminder_runs.day` açara əlavə olunur (statuslu qayda üçün dövr günü; statussuz qayda
  və köhnə sətirlər üçün susmaya görə `-infinity`, ona görə köhnə image də işləməyə davam edir).
- Ayarlar → layihə qaydaları → Tarix xatırlatmaları: "Status sahəsi", "Gözləyir seçimi", "Görüldü seçimi".
- İş qaydası: yeniləyən **yeni bitmə tarixini yazır və "Görüldü" seçir**. Yalnız "Görüldü" seçilib tarix
  dəyişməsə, gələn il eyni tarix yenidən pəncərəyə düşmür, amma yeni tarix yazılmayıbsa növbəti xatırlatma da olmur.
- Bir dövrdə ən çox 200 xatırlatma (`maxRemindersPerDay`), əvvəlki kimi.
