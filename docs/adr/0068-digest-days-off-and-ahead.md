# ADR-0068: İstirahət günlərində xülasə və qabaqcadan xəbərdarlıq

- Status: Qəbul edilib
- Tarix: 2026-11-28
- Əsas: [ADR-0027](0027-working-day-calendar.md) (iş təqvimi), [ADR-0051](0051-monthly-period-close.md) (bu gün son tarix), [ADR-0059](0059-chat-status-changes-and-digest-minute.md) (xülasənin dəqiqəsi)

## Kontekst

ADR-0027-yə görə səhər xülasəsi istirahət günlərində göndərilmir. FinTez istədi ki, xülasə **hər gün**
gəlsin (bazar və bayramlar daxil), amma **bazar gününə düşən ödəniş bir gün əvvəl** — şənbə — elan olunsun.
Təqvimi boşaltmaq (həftəsonu yox) birinci istəyi həll edir, ikincisini isə qeyri-mümkün edir: bazarın
istirahət günü olduğunu bilmək lazımdır.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| İş sahəsində `overdue_digest_days_off` (bool, default `false`): istirahət günlərində də xülasə | Təqvim olduğu kimi qalır (bazar, bayramlar), xülasə isə hər gün gəlir | Təqvimi boşaltmaq: qabaqcadan xəbərdarlıq üçün istirahət günü bilinmir |
| Xülasədə yeni siyahı **`ahead`**: bu gündən sonrakı ardıcıl istirahət günlərinə (növbəti iş gününə qədər, ən çox 14 gün) düşən açıq işlər; `ahead_dates`, `ahead_total`, `ahead_by_project` | Şənbə xülasəsi bazarın ödənişlərini, bayramdan əvvəlki gün bayramınkıları göstərir; ayar söndürülü olsa da işləyir | Yalnız bazar üçün sabit qayda: bayramları əhatə etmir |
| Mattermost/Slack mətnində ayrıca bölmə: "🗓️ İstirahət günündə son tarix (N)", hər sətirdə gün ("29 noy, bazar") və icraçı | Bu günkü siyahı ilə qarışmır | "Bu gün" siyahısına qatmaq: tarix çaşdırır |
| Layihəyə bağlı webhook `ahead`-i də öz layihələrinə görə süzür | ADR-0051 ilə eyni | — |
| İstirahət gününün özündə (ayar açıqdırsa) həmin günün işləri yenə "Bu gün" siyahısındadır | Bir gün əvvəl görülməyibsə, xatırlatma qalır | — |

## Nəticələr

- Miqrasiya 00049: `workspaces.overdue_digest_days_off boolean NOT NULL DEFAULT false` (yalnız metadata).
- Ayarlar → Ümumi: "İstirahət günləri və bayramlarda da göndər" (xülasə açıq olanda görünür).
- FinTez: həftəsonu yalnız bazar, bayramlar qalır, `overdue_digest_days_off = true` (xülasə bayramlarda da gəlir).
- Digest-in vaxtı ilə bağlı inteqrasiya testləri həftənin günündən asılı idi (şənbə yıxılırdı); indi testlərdə
  həftəsonu boşdur.
