# ADR-0143: Növbəti il (KASKO, İcbari) bitməyə 7 gün qalmış özü başlayır

- Status: Qəbul edilib
- Tarix: 2026-12-18
- Miqrasiya: yoxdur
- Əsas: [ADR-0080](0080-row-feeds-period-items.md), [ADR-0086](0086-start-next-year-by-hand.md)

## Kontekst

Lizinq Reyestrində (REY) KASKO və İcbari xanaları il-il SIG kartlarından gəlir. Sətir əsas mənbədir (ADR-0080).
Növbəti ili başlatmaq üçün ya 2-ci il xanasına əl ilə yazılırdı (ADR-0086), ya da "Tamamlandı" seçilirdi
(ADR-0073). Bu zaman SIG xatırlatması "Gözləyir"i **cari** ilin kartına qoyurdu və bu xatırlatma 01.12-də söndürüldü.

İstifadəçi (2026-12-18): bitməyə yaxın "Gözləyir" **ikinci ilin** kartında olmalıdır. İkinci il də bitəndə 3-cü
il başlamalıdır və bu belə davam etməlidir. Kart eyni SIG cədvəlində olsun, üstəlik "Gözləyir" görünüşü olsun.
Bildiriş 1 həftə əvvəl gəlsin. Lizinq bağlananda təkrarlanma dayansın.

## Qərar

| Qərar | Səbəb |
|---|---|
| Sinxron dövr ayarında yeni `advance`: `{days, start, keep, status, pending}` | Mövcud dövr modelinə əlavə edilir, ayrıca mexanizm yaranmır |
| Planlayıcı hər dəqiqə yoxlayır: açıq (Bağlanıb/Çıxarılıb deyil), passiv olmayan sətrin bir qrupunun cari dövrü `days` gün ərzində bitirsə (və ya bitibsə) və hələ yenilənməyibsə, sətrin həmin qrup sahələri növbəti ilin dəyərlərini alır, varis SIG kartı yaranır | ADR-0086-dakı əl ilə başlatma ilə eynidir; sətir mənbə olaraq qalır, sonrakı sinxron heç nəyi dəyişmir |
| Yeni il: başlanğıc = köhnə bitmə, bitmə = köhnənin müddəti qədər sonra (1 il, 6 ay…); `keep` sahələri köçürülür (şirkət, məbləğ, françiza, müddət); `status` = `pending` ("Gözləyir"); qalanları (polis №, mükafat, ödəniş) boş | Yeni polis alınanda doldurulur, sonra "Tamamlandı" seçilir |
| Köhnə kart bitmə tarixi keçənə qədər açıq qalır, sonra planlayıcı onu bağlayır ("Bitib") | 7 gün ərzində polis hələ qüvvədədir |
| Hər dövr bir dəfə (`date_renewals` iddiası). Yaratmaq mümkün olmasa (məs. məcburi sahə), dövr iddia olunur və təkrarlanmır. Varisi silinən dövr yenidən yaranmır | Hər dəqiqə eyni xəta olmasın; qəsdən silmə hörmət görür |
| Bildiriş: SIG xatırlatması `policy_end` 7 gün, status sahəsi və `renew_from` OLMADAN (köhnə "Tamamlandı → yenilə" yolu açılmır) | 133 "Tamamlandı" kartı yenidən yenilənməsin |

## Nəticələr

- REY il tabında 2-ci il "Gözləyir" ilə görünür, SIG cədvəlində yeni sətir yaranır, "Gözləyir" görünüşü onları göstərir.
- Konfiqurasiya audit olunan store ilə qurulur: REY `periods.advance`, SIG xatırlatması, SIG "Gözləyir" görünüşü.
