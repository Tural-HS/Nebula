# ADR-0139: Ümumi ünvana gedən xatırlatmalar da gündəlik bir mail-də

- Status: Qəbul edilib
- Tarix: 2026-12-17
- Miqrasiya: yoxdur
- Əsas: [ADR-0078](0078-one-notification-address-and-birthdays.md) (bildiriş ünvanı), [ADR-0081](0081-one-notification-mail-a-day.md) (gündə bir
  mail), [ADR-0096](0096-direct-mail.md) (birbaşa mail), [ADR-0129](0129-project-mail-only.md) (layihənin öz ünvanı)

## Kontekst

İstifadəçi (2026-12-17): bizeyaz@ ünvanına mail-lər ayrı-ayrı gəlir, bütün məlumat bir mail-də olmalıdır.

Prod-da bizeyaz@ iş sahəsinin bildiriş ünvanıdır. Ora gedən adi mail-lər (ad günü, son tarixlər və s.) saxlanılır
və 09:45-də bir "📬 Nebula — N bildiriş" mail-i kimi gedir. ADR-0129-dan sonra isə layihələrin xatırlatma ünvanına
gedən mail-lər (REY sığorta tarixləri, REY aktivləşdirmə xatırlatması, ETB etibarnamə bitməsi) **birbaşa** göndərilir.
Bu layihələrdə xatırlatma ünvanı elə bizeyaz@-dır, ona görə həmin mail-lər gündəlik mail-dən yan keçib ayrıca gəlirdi.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Birbaşa mail-in **bütün alıcıları** iş sahəsinin bildiriş ünvanının özüdürsə (böyük-kiçik hərf və boşluq nəzərə alınmır), o, gündəlik birləşmiş mail-ə əlavə olunur | Həmin qutuya gündə bir mail gəlir, məlumat itmir | Xatırlatmaları birbaşa olmaqdan çıxarmaq: MD-nin öz ünvanı (e.aydinov@) kimi başqa ünvanlara dərhal getməsi pozulardı |
| Başqa ünvana gedən birbaşa mail (təsdiq sorğusu, MD xatırlatması, tələb mail-i) əvvəlki kimi dərhal gedir | Şəxsi mail gecikməməlidir | — |

## Nəticələr

- Səhər xatırlatmaları (09:30) həmin günün 09:45 mail-inə düşür.
- Gün ərzində yaranan xatırlatma (məs. REY-də işarə götürüləndə) ertəsi günün mail-inə düşür.
- Bildiriş ünvanı silinsə, davranış əvvəlki kimidir: birbaşa mail dərhal gedir.
