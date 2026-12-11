# ADR-0104: Əl ilə verilən sənəd də ödəniş günündən başlayır

- Status: Qəbul edilib
- Tarix: 2026-12-11
- Miqrasiya: yoxdur
- Əsas: [ADR-0097](0097-auto-issue-documents.md) (qayda ilə sənəd), [ADR-0098](0098-document-output-name-issued.md)
  (`start_on`: ödəniş günü + 1 ay)

## Kontekst

İstifadəçi qərarı (2026-12-11): etibarnamənin qüvvədə olduğu tarix müştərinin **ödəniş etdiyi gündən bir ay**
sonra olmalıdır.

ADR-0098 bunu yalnız qayda ilə yaradılan sənəd üçün həll edirdi. Kartdakı düymə ilə əl ilə verilən sənəd isə
həmişə **bu gündən** başlayırdı. Nümunə: müştəri 07.12-də ödəyib ("Ödədi" işarələnib), etibarnaməni 10.12-də əl
ilə veriblər, sənəddə "10.01.2027-dək" yazılıb, "07.01.2027-dək" əvəzinə.

Prod-da MAH qaydası da yalnız status "Tamamlandı" olanda işə düşürdü və `start_on` ayarı yox idi, ona görə ödəniş
işarələnəndə sənəd yaranmırdı. Qayda audit olunan store ilə dəyişdirildi (kod deyil, konfiqurasiya): indi
"Ödədi" işarələnəndə işə düşür, `start_on: paid` ilə.

## Qərar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Əl ilə verəndə şablonun **aktiv** `issue_document` qaydalarına baxılır: `match` (məs. NV nömrəsi) və `start_on` (məs. "Ödədi") olan qayda varsa, sənəd mənbə ilə eyni `match` dəyəri olan qeydlərdə həmin sahənin **son dəfə işarələndiyi gündən** başlayır | Əl ilə və avtomatik verilən sənəd eyni tarixi alır, ayrıca ayar lazım olmur | Şablona yeni "ödəniş layihəsi/sahəsi" ayarı: eyni məlumat iki yerdə saxlanır və ayrı-ayrı dəyişə bilər |
| Bu gün yalnız o halda götürülür ki, həmin günün sənədi bu gün hələ qüvvədə olsun (gün + `valid_months` ≥ bu gün) və gün gələcəkdə olmasın. Bir neçə qayda varsa, ən son gün götürülür | Köhnə ödəniş artıq bitmiş sənəd yaratmasın | Həmişə ödəniş günü: iki ay əvvəlki ödəniş bitmiş sənəd verərdi |
| Qayda söndürülübsə və ya uyğun ödəniş yoxdursa, əvvəlki kimi bu gündən başlayır | Davranış yalnız qaydası olan şablonlarda dəyişir | — |

## Nəticələr

- Qaydası olmayan şablonlar dəyişmir. "Yenilə" düyməsi də dəyişmir: yeni sənəd köhnənin bitdiyi günün ertəsindən
  başlayır.
- "Ödədi" səhvən işarələnib geri götürülsə, gün yenə də həmin işarələnmədən götürülür (audit hadisəsi qalır).
  Sonra yenidən işarələnsə, son gün götürülür.
- Gün audit hadisələrindən hesablanır. `events` cədvəlində `entity_id` indeksi istifadə olunur, `match` dəyəri ilə
  süzülən qeydlər bir müştərinin bir neçə ödənişidir.
