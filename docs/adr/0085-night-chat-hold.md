# ADR-0085: Gecə chat mesajlarını səhərə saxlamaq

- Status: Qəbul edilib
- Tarix: 2026-12-04
- Əsas: [ADR-0009](0009-due-dates-and-time-automation.md), [ADR-0010](0010-chat-notifications-and-trusted-proxies.md), [ADR-0081](0081-one-notification-mail-a-day.md)

## Kontekst

Son tarix gecə yarısı keçir. Bu zaman `item.overdue` hadisəsi yaranır, avtomatlaşdırma statusu dəyişir
(məs. "Görüləcək → Gecikir") və Mattermost-a mesaj gedir. Nəticədə kanala saat 00:00-da mesaj düşür.
FinTez istəyi: gecə baş verən dəyişikliklər kanala səhər, xülasə vaxtında (09:30) gəlsin.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| İş yeri ayarı `night_chat_hold` (standart: söndürülüb) | Davranış dəyişikliyi yalnız istəyən iş yerində olur | Hər kəs üçün: başqa iş yerləri gecə mesajını gözləyə bilər |
| Pəncərə: yerli 00:00-dan səhər xülasəsi vaxtına qədər. Xülasə söndürülübsə, saxlama yoxdur | Xülasə vaxtı iş gününün başlanğıcıdır və artıq ayarlanıb; yeni saat ayarı lazım deyil | Ayrıca "sakit saatlar" ayarı: iki saat ayarı, çaşqınlıq; 22:00-dan başlamaq: axşam işləyənlərin mesajı gecikir |
| Yalnız chat formatlı (Mattermost/Slack) webhook-lar saxlanır; Nebula formatlı (imzalı JSON) dərhal gedir | İnteqrasiyalar real vaxt gözləyir; insanlar üçün olan chat isə səhər oxunur | Hamısını saxlamaq: inteqrasiyaları pozur |
| Saxlama job-un `run_at` vaxtı ilə edilir: çatdırılma job-u xülasə vaxtına planlaşdırılır | Mövcud növbə, təkrar cəhd və dedupe olduğu kimi işləyir; yeni cədvəl yoxdur | Ayrı "gözləyən mesajlar" cədvəli və səhər toplu göndərmə: daha çox kod, eyni nəticə |
| Mesaj səhər hadisənin indiki vəziyyəti ilə yox, hadisənin özü ilə göstərilir (dəyişiklik "Görüləcək → Gecikir") | Kanal nə baş verdiyini görür | — |

## Nəticələr

- Miqrasiya `00057`: `workspaces.night_chat_hold boolean NOT NULL DEFAULT false` (yalnız metadata, kilid yoxdur).
- `FanOut` chat webhook-u üçün `nightHoldUntil` ilə `run_at` hesablayır; `enqueueJobAt`.
- Ümumi ayarlar səhifəsində, səhər xülasəsi qoşuludursa, "Gecə … chat mesajlarını səhər xülasəsi ilə göndər" seçimi.
- Səhər xülasə vaxtı bir neçə mesaj eyni anda gəlir. Nebula-nın özündə dəyişiklik gecə dərhal görünür.
- Saxlanmış mesajlar xülasə vaxtı dəyişəndə köhnə vaxtda gedir (artıq planlaşdırılıb).
