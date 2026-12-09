# ADR-0098: Sənədin fayl adı və yaradılma tarixi

- Status: Qəbul edilib
- Tarix: 2026-12-09
- Miqrasiya: `00066_document_output_name.sql`
- Əsas: [ADR-0092](0092-document-templates.md) (sənəd şablonları), [ADR-0095](0095-document-pdf-gotenberg.md) (PDF)

## Kontekst

Etibarnamə üçün istifadəçinin istəkləri (2026-12-09):

- Nömrənin yanındakı tarix etibarnamənin **yaradıldığı gün** olsun. İndi şablon orada `{{field.poa_issue_date}}`-dən,
  yəni qüvvəyə minmə tarixindən istifadə edir. Seriya ilə yeniləmədə bu tarix köhnə bitmə tarixi + 1 gündür və
  yaradılma günündən sonraya düşə bilər. `{{today}}` də uyğun deyil: sənəd sonra yenidən hazırlansa, tarix dəyişər.
- Hazırlanan PDF və DOCX faylının adı müştərinin adı, soyadı, ata adı və etibarnamə nömrəsi olsun, məsələn
  "QÜDRƏT ƏLƏSGƏROV ELŞƏN OĞLU - EETL 515838075.pdf". İndi ad "<şablon> ETB-5 (imzalı).pdf" formatındadır.

## Qərar

1. **`{{issued}}` yer tutucusu.** Dəyəri sənəd qeydinin yaradıldığı gündür (iş sahəsinin saat qurşağında,
   `dd.mm.yyyy`). Sənəd neçə dəfə hazırlansa da tarix dəyişmir. `title`, `key` və `today` kimi daxili addır. Qeydin
   məzmunu olmadığı üçün təsdiq siyasətinin izlədiyi sahələrə aid deyil.
2. **Şablonda `output_name` ayarı.** Bu, hazırlanan sənədin fayl adının nümunəsidir. Sənədin mətnindəki kimi
   yer tutucularla yazılır: `{{title | upper}} - EETL {{field.phone | phone_local}}`.
   - Saxlananda yoxlanılır: ən çox 200 simvol, filtrlər məlumdur, sahələr mövcuddur. Səhv olarsa
     `422 output_name` qaytarılır.
   - Fayl adı üçün təmizlənir:
     - `/ \ : * ? " < > |` və idarəetmə simvolları çıxarılır;
     - boşluqlar birləşdirilir;
     - Azərbaycan hərfləri saxlanılır;
     - ad ən çox 150 simvol olur.
   - DOCX və PDF eyni adı alır, yalnız uzantı fərqlidir.
   - Nümunə boşdursa və ya doldurulandan sonra ad boş qalırsa, köhnə ad işlənir.
   - Server adı `Content-Disposition`-da UTF-8 `filename*` (RFC 2231/5987) kimi göndərir.

Şablon faylının özü (nömrə ilə tarixin eyni sətirdə səliqəli durması: sağa tab dayanacağı) kod deyil,
konfiqurasiyadır. O, API ilə yüklənir.

## Nəticələr

- Hər şablon öz fayl adını seçir. Ayar boş qalırsa, heç nə dəyişmir.
- Qaralama və imzalı sənəd eyni adı ala bilər. Onlar ayrı əlavələrdir və brauzer adın sonuna nömrə əlavə edir.
- Etibarnamənin "… tarixinədək qüvvədədir" tarixi (ödəniş günü) bu ADR-ə daxil deyil. İstifadəçinin cavabından
  sonra ayrıca həll ediləcək.
