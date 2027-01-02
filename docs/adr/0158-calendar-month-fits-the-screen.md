# ADR-0158: Təqvimdə bir ay ekrana tam sığır

- Status: əvəz olunub: [ADR-0163](0163-everyone-of-a-day-in-detail.md)
- Tarix: 2027-01-01
- Əsas: [ADR-0023](0023-calendar-bulk-inline.md) (təqvim), [ADR-0057](0057-overdue-bands.md) (gecikmə zolaqları),
  [ADR-0148](0148-next-payment-days-in-the-calendar.md) (növbəti ödəniş)

## Kontekst

Bir günün xanası üç qrupun hər birindən üç kart və üç "+N" düyməsi göstərə bilirdi, kartlar iki sətirli idi. Gecikən müştərilər hər gün
təkrarlandığı üçün bütün xanalar uzanırdı: 1440×900 ekranda ay görünən hündürlüyün təxminən iki qatını tuturdu. İstifadəçi: "1 ay ekrana tam
yerləşmir, gərək aşağı-yuxarı edək". Görünüş və rənglər qalmalıdır.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Həftələr pəncərənin hündürlüyünü bərabər bölüşür, xana məzmuna görə uzanmır | Ay həmişə bütöv görünür | Xananın içində sürüşmə: nəyin gizləndiyi bilinmir |
| Hər qeyd bir sətirdir: ad, məbləğ və ya nişan; zolaqda gecikmə günü | Eyni yerə iki dəfə çox ad sığır | Yalnız say göstərmək: adlar itir |
| Sətir sayı xananın ölçülmüş hündürlüyündən hesablanır | Böyük ekranda çox, kiçikdə az ad görünür | Sabit say: ya boş yer qalır, ya sığmır |
| Gün üçün bir "+N" düyməsi; sıra: açıq kartlar, bağlanmış kartlar, növbəti ödənişlər, gecikmə zolaqları | Ödənilməmiş kart gizlənmir | Hər qrupa ayrı düymə: üç sətir gedirdi |
| Dar xanada "· 2 ay" yazılmır; üstünə gələndə ay-ay izah qalır (ADR-0157) | Ada yer qalır | — |
| Tarixsiz siyahı boşdursa, 36 px zolaqdır; sürükləyib buraxmaq işləyir | Günlər təxminən 30 px enlənir | Tam gizlətmək: son tarixi silmək üçün hədəf itər |

## Nəticələr

- Xananın ən az hündürlüyü 4.25 rem-dir; pəncərə bundan alçaqdırsa (və ya səhifə çox böyüdülübsə), təqvim yenə sürüşür.
- Kiçik noutbukda altı həftəlik ayda gündə bir ad və "+N" qala bilər.
- Telefon siyahısı dəyişmir.
