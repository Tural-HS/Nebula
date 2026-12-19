# ADR-0144: Bağlanmış müqaviləyə etibarnamə verilmir

- Status: Qəbul edilib
- Tarix: 2026-12-19
- Miqrasiya: yoxdur
- Əsas: [ADR-0141](0141-poa-only-on-completed-payment.md), [ADR-0142](0142-poa-payment-day.md)

## Kontekst

Eyni avtomobil (eyni NV nömrəsi) əvvəl bir müştəriyə, sonra başqasına lizinqə verilə bilər. Köhnə müqavilə REY-də
"Bağlanıb" olur. MAH qaydası müştərini NV nömrəsinə görə axtarırdı və bağlanmış müqaviləni də tapırdı. Nəticədə yeni
müştərinin ödənişi "Tamamlandı" olanda köhnə müştəriyə də etibarnamə verildi (19.12, sonra əl ilə silindi).
İstifadəçi: "Bağlandı statusu verilən müştərilərə etibarnamə yaranmamalıdır".

## Qərar

| Qərar | Səbəb |
|---|---|
| `issue_document` qaydası `match` ilə mənbə axtaranda statusu bağlanmış (done) və ya ləğv olunmuş (canceled) qeydləri keçir | Köhnə müqavilə yeni müştərinin ödənişi ilə sənəd almasın |
| Qaydanın (`exclusive`) verdiyi şablonu bağlanmış müqavilə üçün heç kim (admin də) əl ilə vermir və yeniləmir: müştəriyə də, sürücülərə də (409 `document_source_closed`) | Bağlanmış müqavilənin etibarnaməsi olmur |
| Başqa şablonlar (məs. məktub blankı) bu yoxlamadan keçmir | Onlar müqavilənin statusundan asılı deyil |
| Müqavilə "Bağlanıb"/"Çıxarılıb" olanda onun açıq sığorta kartları (SIG) planlayıcı ilə "Bitib" olur | İstifadəçi: "o müştəri ilə artıq işimiz bitir" |

## Nəticələr

- Bağlanmış müştərilər REY-in "Reyestr" görünüşündə görünmür (görünüş yalnız "Aktiv" statusunu göstərir). Onları "Hamısı"
  və ya status filtri ilə tapmaq olar. Növbəti ilin sığortası da onlar üçün başlamır (ADR-0143). İlk işə düşəndə 9 bağlanmış müqavilənin 18 açıq SIG kartı
  "Bitib" olacaq.
