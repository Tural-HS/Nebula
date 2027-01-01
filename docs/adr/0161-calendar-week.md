# ADR-0161: Təqvimdə detallı həftə, bağlanmış aylar saxlanmış məlumatdan

- Status: qəbul edilib
- Tarix: 2027-01-01
- Miqrasiya: yoxdur
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md) (təqvim), [ADR-0051](0051-monthly-period-close.md) (ayın bağlanması),
  [ADR-0148](0148-next-payment-days-in-the-calendar.md) (növbəti ödənişlər), [ADR-0159](0159-balance-of-the-current-month-and-arrears.md)

## Kontekst

Ay görünüşündə hər müştəri bir sətirdir: ad və məbləğ. Keçmiş ayda isə demək olar heç kim görünmür, çünki ay bağlananda kartlar
növbəti aya keçir. İstifadəçi göstərilən nümunələrdən detallı həftəni seçdi.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Təqvimdə "Ay" və "Həftə" düymələri; həftə URL-də `week=YYYY-MM-DD` | Link paylaşılır, geri düyməsi işləyir | — |
| Kartda ödəniş (aylıq, ödəyib, qalıq, cəmi borc) və görünüşün bütün sütunları | Nə görünəcəyini istifadəçi sütunlarla seçir, ayrıca ayar yoxdur | Sabit sahə siyahısı: hər layihədə başqadır |
| Gündə ilk 2 müştəri tam, qalanları qısa; "Hamısını aç" hamısını açır. Telefonda hamısı tamdır | Ödəməyənlər əvvəl gəlir, sıx gün ekranı doldurmur | — |
| Bağlanmış ayın günləri yalnız `period_snapshots`-dan oxunur | Kartların özü artıq növbəti aydadır | Hadisə tarixçəsindən bərpa etmək: yavaş və dəqiq deyil |
| Bağlanmış ayda filtr işləmir və bu yazılır | Saxlanmış sətirlər serverdə filtrlənmir | Səssizcə hamını göstərmək: aldadıcıdır |
| Həftədə kart sürüşdürülmür | Kart hündürdür, tarix kartın içində dəyişir | — |

## Nəticələr

- Bağlanmış ay bağlandığı andakı kimidir: sonradan verilən pul orada görünmür.
- Nebula-dan əvvəlki və ya bağlanmamış keçmiş ay üçün "məlumat yoxdur" yazılır.
