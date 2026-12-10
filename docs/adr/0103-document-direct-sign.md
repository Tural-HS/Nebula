# ADR-0103: Sənədin təsdiqsiz imzalanması və dialoqun fona kliklə bağlanması

- Status: Qəbul edilib
- Tarix: 2026-12-10
- Miqrasiya: `00071_document_template_direct_sign.sql`
- Əsas: [ADR-0092](0092-document-templates.md) (imza təsdiqin arxasında durur), [ADR-0097](0097-auto-issue-documents.md)
  (qayda ilə sənəd), [ADR-0099](0099-driver-documents.md) (sürücülər), [ADR-0100](0100-template-auto-approve.md)
  (şablonun avtomatik təsdiqi), [ADR-0034](0034-approval-inbox-reapproval-deadlines.md) (yenidən təsdiq)

## Kontekst

İstifadəçi qərarları (2026-12-10):

- REY-ə müştəri əlavə olunanda etibarnamə müştəri və **bütün əlavə sürücüləri** üçün avtomatik yaradılsın, hazır
  (imzalı) olsun.
- **Təsdiq mexanizmi olmasın.**

ADR-0100-ün avtomatik təsdiqi bunu həll etmirdi. Sənəd yaradılanda təsdiqlənirdi, amma sonra sahələrdən biri
dəyişəndə yenidən təsdiq (ADR-0034) işə düşürdü. Sənəd "Hazırlanır"-a qayıdır, Elmarın təsdiqini gözləyir, status
kilidlənir, sənəd silinə də bilmir.

Ayarla söndürmək mümkün deyildi. İmzalı render (`signedAllowed`) imzalı statusda təsdiq siyasəti, statusu gətirən
təsdiq və bütün şablon sahələrini əhatə edən yenidən təsdiq tələb edirdi. Siyasəti silmək imzalı sənədi tam
bağlayırdı.

Prod-da (yalnız oxuma ilə yoxlanıb) REY-də yeni qeyd üçün `issue_document` qaydası da yox idi. Sürücü üçün
(`holders: "trigger"`) qayda da yox idi, ona görə sürücülərin etibarnaməsi heç yaranmırdı.

Eyni gün istifadəçi ayrıca bunu da istədi: dialoqlardan yalnız Esc ilə çıxmaq olur, ekranın başqa yerinə klik edəndə
də bağlanmalıdır. Bu, bütün dialoqlara aiddir.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Şablona `direct_sign` ayarı (default `false`). Açıq olanda imzalı status təsdiq siyasəti olmadan da qəbul edilir | İstifadəçi təsdiq istəmir. Ayar şablon səviyyəsindədir, başqa şablonların qorunması dəyişmir | Təsdiq yoxlamasını hər yerdə ləğv etmək: başqa iş axınlarında da imza qorunmasız qalardı |
| Ayarı açan admin `direct_sign_by` kimi yazılır, klient başqasını göstərə bilməz (400). Admin artıq admin deyilsə, sənədlər insanı gözləyir | Direktorun imzası ilə çıxan sənədin arxasında məsul şəxs qalır | Heç kimi yazmamaq: auditdə cavabdeh görünməzdi |
| `direct_sign` və `auto_approve` birlikdə açıla bilməz (422) | İkisi eyni suala iki fərqli cavabdır: imzanın arxasında kim durur | İkisinə icazə vermək: davranış qarışıq olardı |
| Sənəd əvvəl ilkin statusda yaranır, sonra **adi status dəyişikliyi** ilə imzalı statusa keçir. Seçilən status iş axınında təsdiq tələb etməyən ilk imzalı statusdur | `item.updated` hadisəsi yazılır, ona görə ETB qaydası (MAH-da Etibarnamə işarəsi, REY-də bitmə tarixi) əvvəlki kimi işləyir. ETL-n nömrəsi dəyişmir, çünki yaradılanda verilir | Sənədi birbaşa imzalı statusda yaratmaq: `item.updated` olmazdı, ETB qaydası işləməzdi |
| Bu keçid əl ilə buraxılanda buraxan şəxsin adına, qayda ilə buraxılanda sistemin adına yazılır. Payload-da `direct_sign: {template, by, rule}` olur, sonra `document.ready` bildirişi gəlir | Kim etdi və nə ilə etdi auditdə görünür | — |
| Admin imzalı statusa yenidən təsdiq qoysa, `direct_sign` açıq qalsa da sənəd insan təsdiqini gözləyir | Siyasəti qoymaq təsdiq istəmək deməkdir, o qalib gəlir | Siyasətə məhəl qoymamaq: adminin açıq qərarını pozardı |
| İmzalı render: status imzalıdır, siyasət yoxdur və `direct_sign` açıqdırsa, icazə var. Açıq təsdiq sorğusu varsa, icazə yoxdur | Siyasət olmayanda yenidən təsdiq də işləmir (ADR-0034-də artıq belədir), ona görə redaktə sənədi geri qaytarmır | — |
| Qayda ilə buraxılan sənəddə qaydanın `approve` ayarı nəzərə alınmır | Təsdiq ediləsi bir şey yoxdur | — |
| Mattermost mətni: "… təsdiqsiz imzalandı, imzalı sənəd yüklənə bilər" | Sənədin necə imzalandığı aydın görünür | — |
| `Dialog` komponenti fona klik edəndə bağlanır. Basma da, buraxma da fonda olmalıdır. Hər dialoqda "Bağla" düyməsi var (əvvəl yalnız mobil "sheet"-də idi) | Bütün dialoqlar bu ortaq komponentdən istifadə edir. İçəridə mətn seçib kursoru kənarda buraxanda dialoq bağlanmır | Hər dialoqu ayrıca düzəltmək: təkrar iş olardı, biri unudulardı. Panel, axtarış, bildirişlər və sütun menyusu artıq kənara kliklə bağlanırdı |

## Nəticələr

- Risk: `direct_sign` açıq olanda ETB layihəsinə yaza bilən hər kəs direktorun imzası ilə sənəd çıxara bilər.
  İkinci baxış yoxdur. ETB-yə yazma hüququ yalnız lazım olan şəxslərdə olmalıdır. Audit izi qalır: kim buraxdı,
  kim dəyişdi, kim yüklədi.
- Formada doldurulan məlumat fona təsadüfi kliklə itə bilər. İstifadəçi bunu açıq istədi.
- FinTez konfiqurasiyası (deploy-dan sonra, audit olunan UI/API ilə, birbaşa SQL yox):
  1. ETB-11, ETB-16 və ETB-17-dəki açıq təsdiq sorğuları ləğv edilir ("Sorğunu ləğv et"). Açıq sorğu sənədin
     silinməsinə mane olur. ETB-11 çıxarılmış sürücünündür (REY-83): sorğu ləğv olunandan sonra sənəd də ləğv edilir.
  2. "Etibarnamə" iş axınında "Təsdiqləndi" statusunun təsdiq siyasəti silinir.
  3. Şablon: `auto_approve: false`, `direct_sign: true`. Şablon tam əvəz olunur, ona görə `number_prefix` də
     göndərilir.
  4. Qayda "REY: yeni müqavilə → etibarnamə": `item.created`, layihə = REY, tip = `lizinq`, `issue_document`,
     `holders: source`.
  5. Qayda "REY: sürücü əlavə olunanda → etibarnamə": `item.created`, layihə = REY, tip = `surucu`,
     `issue_document`, `holders: trigger`.
  6. MAH qaydasında `approve: true` qala bilər, nəzərə alınmır. Növbəti redaktədə yadda saxlamaq üçün söndürülməlidir,
     çünki təsdiq tələb etməyən statusla `approve` qəbul edilmir.
- Əvvəl yaradılmış sürücülər üçün (#84, #86) qaydalar geriyə işləmir. Onların etibarnaməsi "Sürücülər" blokundan
  bir dəfə əl ilə buraxılır.
