# ADR-0162: Bağlanmış aylar təqvimin ay görünüşündə

- Status: qəbul edilib
- Tarix: 2027-01-01
- Miqrasiya: yoxdur
- Əsas: [ADR-0161](0161-calendar-week.md) (detallı həftə), [ADR-0158](0158-calendar-month-fits-the-screen.md) (ay ekrana sığır)

## Kontekst

ADR-0161 bağlanmış ayları yalnız həftədə göstərirdi. Ay görünüşündə keçmiş ay boş qalırdı və istifadəçi onu məlumatsız sayırdı.

## Qərar

| Qərar | Səbəb |
|---|---|
| Ay görünüşündə bağlanmış ayın hər günü `period_snapshots`-dan oxunur, telefonda da | İki görünüş eyni rəqəmi göstərir |
| Hər müştəri bir sətirdir: ad və məbləğ; ödəyib ✓, qismən ½, ödəməyib ! | Ay ekrana sığmağa davam edir, vəziyyət yalnız rəngdən asılı deyil |
| Ödəyəndə aylıq məbləğ, ödəməyəndə qalıq yazılır; ödəməyənlər əvvəl gəlir | Kimin borcu qaldığı dərhal görünür |
| Ayın başında plan, yığılan və qalıq | Ayın nəticəsi bir baxışda görünür |
| Ödəməyənin üstünə gələndə bu günə qədərki bütün borcu çıxır | Aydakı qalıqla cəmi borc qarışmır, izah itmir |
| Gecikmə zolaqları qalır | Onlar indiki borcu göstərir |

Saxlanmış məlumatı olmayan keçmiş ayda "məlumat yoxdur" yazılır.
