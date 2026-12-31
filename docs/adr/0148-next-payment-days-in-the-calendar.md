# ADR-0148: Gecikən müştərinin növbəti ödəniş günləri təqvimdə

- Status: qəbul edilib
- Tarix: 2026-12-22

## Kontekst

Aylıq dövr ödənilməmiş kartı köhnə son tarixində saxlayır (ADR-0055). Noyabrı ödəməyən müştərinin kartı 25 noyabrda qalır və
25 dekabrdakı ödəniş günü təqvimdə görünmür: işçi həmin gün ödəniş gözləndiyini bilmir.

## Qərar

- Təqvim gecikən və ödənilməmiş kartın son tarixindən sonrakı hər ay üçün, cari ay daxil olmaqla, ödəniş günündə solğun,
  qırıq çərçivəli kart göstərir: ad, "Növbəti ödəniş" və aylıq məbləğ. Üstünə gələndə köhnə ayın tarixi və qalığı yazılır.
- Gün dövrün öz qaydası ilə hesablanır: ödəniş günü sahəsi, boşdursa başlanğıc tarixi; ayın uzunluğuna görə qısaldılır.
- Bu yalnız görüntüdür: yeni kart yaranmır, son tarix, gecikmə, risk və cəmlər dəyişmir. Solğun kart sürüklənmir, klik əsl kartı açır.
- Gələcək aylar göstərilmir: digər müştərilər də orada yalnız ay bağlanandan sonra görünür.

## Nəticələr

- Telefondakı siyahıda da görünür. Qonaqlar dövr ayarlarını oxuya bilmədiyi üçün görmür.
- Buraxılmış ayların məbləği "Qalıq" sahəsinə əlavə olunmur; bu ayrıca qərardır.

## Əlavə (2026-12-22): adi kart görünüşü

Solğun, qırıq çərçivəli görünüş istifadəçi qərarı ilə götürüldü: kart təqvimin digər kartları kimi görünür, altında
"Növbəti ödəniş" və məbləğ yazılır. Davranış dəyişmir: sürüklənmir, klik əsl kartı açır.

## Əlavə (2026-12-22): günü keçəndə qırmızı

Növbəti ödəniş günü keçib ödəniş işarələnməyibsə, kart qırmızı olur; ödəniş günündə hələ adi qalır. Rəng pilləsi (sarı, narıncı)
yoxdur: bu müştəri artıq ikinci ayı gecikdirir. "Ödədi" işarələnəndə kart itir.

## Əlavə (2026-12-22): digər kartlarla eyni

"Növbəti ödəniş · məbləğ" sətri götürüldü, istifadəçi qərarı ilə: kart digər kartların eynisidir (ad, status nöqtəsi, etiketlər).
Növbəti ödəniş olduğu, məbləğ və ödənilməmiş ay kartın üstünə gələndə yazılır və ekran oxuyucusuna verilir.

## Əlavə (2026-12-22): məbləğ bütün ödənilməmiş kartlarda

Təqvimdə hər ödənilməmiş kart adın altında aylıq məbləği göstərir: hesabatın plan sahəsi. "Ödədi" işarələnmiş və ya bağlanmış
(tamamlanmış, silinmiş) kartda məbləğ yoxdur. Bu, dövrün "ödədi" sahəsi və hesabatın plan sahəsi olan layihələrdə işləyir.

## Əlavə (2026-12-22): gecikmə zolaqlarında məbləğ, tək seçimli sahələr

- Gecikmə zolaqları da ödənilməmiş aylıq məbləği göstərir.
- Yalnız bir seçimi olan siyahı sahəsi (məsələn, tək filial) təqvim kartında etiket olmur və "Kartda göstər" siyahısında yoxdur: hər
  kartda eyni söz heç nə demir. İkinci seçim yarananda özü qayıdır. Cədvəldə sütun qalır.

## Əlavə (2026-12-23): nöqtə gecikməni göstərir

Kartın adından əvvəlki nöqtə statusun rəngidir. İstifadəçi istəyi ilə gecikən kartda nöqtə gecikmənin rəngini alır (ADR-0057
pillələri): 1–15 gün sarı, 16–30 gün narıncı, 31 gün və daha çox qırmızı. Növbəti ödəniş kartında da belədir: kartın özü ödəniş gününədək
adi qalır, nöqtə isə müştərinin ödənilməmiş ən köhnə ayından neçə gün keçdiyini göstərir. Gecikməsi olmayan kartda nöqtə yenə status rəngidir.

## Əlavə (2026-12-23): gecikən kart bütöv rənglidir

Gecikən kartda yalnız sol kənar və yazı rəngli idi, altındakı gecikmə zolaqları isə bütöv rəngli. İstifadəçi qərarı ilə kartın fonu da
zolaqların rəngini alır (sarı, narıncı, qırmızı). Günü keçmiş növbəti ödəniş kartı da bütöv qırmızıdır. Günü çatmayan kart adi qalır.

## Əlavə (2026-12-30): növbəti 12 ay

"Gələcək aylar göstərilmir" qərarı istifadəçi istəyi ilə ləğv olunur: təqvim bütün ili göstərməlidir.

- Cari aydan sonrakı 12 ayda aylıq dövrün yeni aya keçirəcəyi hər kart ödəniş günündə məbləği ilə görünür: aktiv, silinməmiş, bağlı
  kartlar isə yalnız dövrün ayarı onları da götürürsə. Passiv kart görünmür.
- Bu ay ödəyən müştəri gələcək ayda ödənilməmiş görünür: kart dövrün onu sıfırlayacağı şəkildə çəkilir.
- Kartın üstünə gələndə "Gözlənilən ödəniş" və məbləğ yazılır. Bu yalnız görüntüdür: kart yaranmır, sürüklənmir, cəmlər dəyişmir.
- Müqavilənin bitmə tarixi saxlanmadığı üçün ödənişlər 12 ayın sonunadək göstərilir. Belə sahə əlavə olunsa, orada dayanmalıdır.
- Keçmiş aylar dəyişmir: kart yeni aya keçəndə köhnə günündə qalmır, ödəniş tarixçəsi kartdadır.

## Əlavə (2026-12-31, ADR-0157)

Gecikən kart və zolaqlarda aylıq ödəniş əvəzinə bu günə yığılan borc göstərilir. Müqaviləsi bağlanmış müştərinin bağlanma günündən
sonrakı ödənişləri təqvimdə görünmür.
