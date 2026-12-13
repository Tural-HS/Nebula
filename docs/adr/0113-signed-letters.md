# ADR-0113: İmzalı məktub blankı

- Status: Qəbul edilib
- Tarix: 2026-12-13
- Əsas: [ADR-0103](0103-document-direct-sign.md), [ADR-0111](0111-outgoing-letter-blank.md)

## Kontekst

ADR-0111-də məktub blankında imza və möhür şəkli qadağan idi: məktub çap olunub əl ilə imzalanırdı. İstifadəçi
(2026-12-13): yeni məktubda möhür və imza hazır olsun.

## Qərarlar

| Qərar | Səbəb | Alternativ və niyə yox |
|---|---|---|
| Məktub blankında `direct_sign` icazəlidir. Yalnız o yanılıdırsa blank imza/möhür şəkilləri (`nebula:signature`) saxlaya bilər | Etibarnamədəki birbaşa imza qaydası (ADR-0103): yandıran admin auditdə qeyd olunur | Şəkilləri marker olmadan "adi şəkil" kimi qoymaq: yoxlama və audit olmadan imza |
| Belə blankın bütün məktubları (DOCX, PDF, önizləmə) imzalı çıxır | Məktubun ayrıca təsdiq mərhələsi yoxdur; istifadəçi hazır imza istədi | Məktub üçün təsdiq: istifadəçi təsdiqi ləğv etdi (ADR-0103) |
| `direct_sign` söndürülsə, imzalı fayl qaldıqca blank saxlanmır; imzalı məktub `409 signing_not_allowed` | Səhvən imzalı məktub çıxmasın | — |

## Risk

RST-də məktub yarada bilən hər kəs şirkətin imza və möhürü olan məktub çıxara bilər. Hər render auditdə
(`document.rendered`, `signed: true`) qalır; ciddi ləğv (ADR-0110) silinən məktubu gizlədir, amma silmir.

## Nəticələr

- Miqrasiya yoxdur.
- Prod: "Gedən məktub" blankı imza və möhürlə yenidən yüklənir, `direct_sign` yandırılır.
- Testlər: `letters_integration_test.go`.
