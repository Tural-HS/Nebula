# ADR-0159: Qalıq həmişə cari ayındır, köhnə ayların qalığı ayrıca saxlanılır

- Status: qəbul edilib
- Tarix: 2027-01-01
- Miqrasiya: 00097
- Əsas: [ADR-0055](0055-cycle-due-dates.md) (ödəniş tarixləri), [ADR-0135](0135-payment-undo-journal.md) (ödənişi geri alma),
  [ADR-0157](0157-debt-over-months-and-closed-leases.md) (yığılan borc; "Qalıq" xanası və borcun hesablanması haqqında iki qərarını əvəz edir)

## Kontekst

Ödənilməmiş kartın "Qalıq" sahəsi ilk ödənilməmiş ayın qalığı idi. Ay dəyişəndə dolmurdu, ona görə ayın ilk günü "Qalıq" cəmi
"Aylıq ödəniş" cəminə bərabər olmurdu. Əl ilə yeni ayın məbləği yazılanda isə köhnə ayın qismən qalığı itirdi və borc səhv çıxırdı.
İstifadəçinin qaydası: hər ayın ilk günü iki cəm bərabər olmalıdır.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| "Qalıq" həmişə **cari ayın** qalığıdır; ay bağlananda gecikən müştəridə də aylıq ödənişlə dolur | Cəmlər ayın ilk günü bərabər olur, sonra yalnız ödənişlə azalır | Borcun hamısını "Qalıq"a yazmaq: cəm plandan böyük olar |
| Bağlanan ayın qalığı `item_arrears`-ə yazılır: kart + ödəniş günü + məbləğ | Qismən ödəniş itmir, hər ay ayrıca düzəldilir | Snapshot-dan oxumaq: bağlanmış ayın tarixçəsi dəyişməz qalmalıdır |
| Kart ilk ödənilməmiş ayında qalır (`due_date`), ondan əvvəlki sətirlər ödənilmiş tarixçədir | Gecikmə günü, risk və xatırlatma dəyişmir; geri alma yalnız tarixi qaytarır | Sətirləri silmək: geri alma üçün ayrıca jurnal lazım olardı |
| Bir "Ödədi" **ən köhnə** ayı bağlayır. Gündəlik addım kartı növbəti ödənilməmiş aya, qalmayıbsa cari aya keçirir | Əvvəl bir işarə kartı cari aya keçirir, aradakı ay səssizcə itirdi | Bütün borcu bağlamaq: ödənilməyən ay ödənilmiş sayılardı |
| Köhnə ay bağlananda cari ayın qismən qalığı saxlanılır; qayda onu boşaldıbsa, ödəniş jurnalından oxunur | Bu ay verilən pul itməməlidir | — |
| Borcu server hesablayır və siyahıda, kartda `debt` kimi qaytarır | Cədvəl, telefon, təqvim eyni rəqəmi göstərir | Brauzerdə hesablamaq: köhnə ayların məbləği orada yoxdur |
| "Qalıq" xanasında cari ayın qalığı, yanında qırmızı nişan: bütün gecikən borc və ay sayı; üstünə gələndə aylar | Sütun cəmi ilə uyğun gəlir | — |
| Kartda hər köhnə ay ayrıca düzəldilir (audit ilə). Ən köhnə ay sıfır edilə bilməz: onu "Ödədi" bağlayır | Tarix, status və sənəd qaydaları "Ödədi"yə bağlıdır | — |
| `item.late` qaydası ilə yaradılan surətdə (Risk) "Qalıq" bütün borcdur və gündəlik addımda yenilənir | Surət bir dəfə yaradılırdı və köhnəlirdi | — |
| Sətri olmayan gecikən kart (bu dəyişiklikdən əvvəlkilər, tarixi əl ilə dəyişilənlər) üçün sətirlər gündəlik addımda yaranır | Miqrasiyada məlumat dəyişmir, hər şey audit-ə düşür | Miqrasiyada doldurmaq |
| Müqaviləsi bağlanmış müştəriyə yeni ay açılmır, qalan ayları bitməmiş kart passiv olmur | Borc itmir, yeni borc yaranmır | — |

## Nəticələr

- Hesabatda plan və qalıq sahəsi seçilməyibsə və dövr qalığı planla doldurmursa, heç nə dəyişmir.
- Ödəniş işarəsi götürüləndə "Qalıq"ı aylıq ödənişlə dolduran avtomatik qayda varsa, ona "Qalıq boşdur" şərti əlavə olunmalıdır:
  yoxsa qismən qalıq yenidən tam məbləğ olur.
- Miqrasiyanı geri qaytarmaq köhnə ayların qalığını silir.
